package traffic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Wire contract with the balance owner (CreatorBot), version 1.
// LAW-BASEPROG-TRAFFIC-14/15. The receiver side is NOT implemented in
// this repository and must not be assumed applied: see
// laws/PROPAGATION.md (CreatorBot traffic recipient = pending).
// Until it is built and proven, enforcement stays off, measurement
// is shadow-only (record + queue, nothing sent), and no customer
// balance is deducted.
//
// Binding (TRAFFIC-15): operation_id is minted before the first
// reservation and equals the single report's report_id. Every
// reserve/settle/release and the report carry operation_id,
// report_id and the credential owner; the report also carries every
// reservation_id it settles. DEDUCTION HAPPENS ONLY ON THE REPORT,
// deduped by report_id into the receiver's traffic_ledger: the same
// report_id again returns Ack{status:"duplicate"} with the original
// deducted_bytes and deducts nothing. Settle/release carry
// hold_only=true and only reconcile/free the reservation hold — a
// receiver must never deduct on settle or release, so reserve+settle
// plus report can never charge twice, and repeating any step has no
// second effect. A reservation whose report never arrives is freed
// by release/settle or receiver-side expiry with no deduction; an
// enforce-mode report without reservation_ids is rejected by the
// sender before sending and must be rejected/reconciled, never
// deducted bare, by the receiver.
//
//	SubjectReport:  request Report JSON -> reply Ack JSON echoing the
//	                exact report_id/operation_id/owner.
//	SubjectReserve: request ReserveRequest -> reply ReserveReply
//	                echoing the binding with a fresh reservation_id.
//	SubjectSettle:  request SettleRequest  -> reply ReserveReply
//	                echoing binding + reservation_id (hold only).
//	SubjectRelease: request SettleRequest  -> reply ReserveReply
//	                echoing binding + reservation_id (hold only).
const (
	SubjectReport  = "traffic.v1.usage.report"
	SubjectReserve = "traffic.v1.usage.reserve"
	SubjectSettle  = "traffic.v1.usage.settle"
	SubjectRelease = "traffic.v1.usage.release"
)

// Requester is one NATS request-reply round trip (satisfied in cmd/server
// by the real connection; faked in tests).
type Requester func(ctx context.Context, subject string, data []byte) ([]byte, error)

// NATSSender delivers reports over the contract subject.
type NATSSender struct{ Request Requester }

func (s NATSSender) Send(ctx context.Context, rep Report) (Ack, error) {
	if s.Request == nil {
		return Ack{}, errors.New("traffic: no transport to balance owner")
	}
	// Never send an unbound report for deduction (TRAFFIC-15).
	if rep.ReportID == "" || rep.OperationID != rep.ReportID ||
		len(rep.ReservationIDs) == 0 || rep.Owner == PlatformOwner {
		return Ack{}, fmt.Errorf("%w: report_id=%q operation_id=%q reservations=%d owner=%q",
			ErrReportWithoutReservation, rep.ReportID, rep.OperationID,
			len(rep.ReservationIDs), rep.Owner)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return Ack{}, err
	}
	out, err := s.Request(ctx, SubjectReport, raw)
	if err != nil {
		return Ack{}, err // disconnect/timeout: report stays pending
	}
	var ack Ack
	if err := json.Unmarshal(out, &ack); err != nil {
		return Ack{}, fmt.Errorf("traffic: bad ack: %w", err)
	}
	// The ack must echo the exact binding: empty or foreign
	// report_id/operation_id/owner is rejected, never accepted
	// (A2-P0-02).
	if ack.ReportID != rep.ReportID || ack.OperationID != rep.OperationID ||
		(ack.Owner != "" && ack.Owner != rep.Owner) {
		return Ack{}, fmt.Errorf("%w: ack report_id=%q operation_id=%q owner=%q",
			ErrBindingMismatch, ack.ReportID, ack.OperationID, ack.Owner)
	}
	if ack.Status != "applied" && ack.Status != "duplicate" {
		return Ack{}, fmt.Errorf("traffic: unexpected ack status %q", ack.Status)
	}
	// Deducted amount must match the report total exactly (duplicate
	// carries the original deducted_bytes) and insufficient is never
	// an ack: a mismatched reply leaves the report pending.
	if ack.Insufficient || ack.DeductedBytes != rep.TotalBytes() {
		return Ack{}, fmt.Errorf("traffic: ack mismatch deducted=%d want=%d insufficient=%v",
			ack.DeductedBytes, rep.TotalBytes(), ack.Insufficient)
	}
	return ack, nil
}

// ReserveRequest reserves hold bytes under one operation binding.
// Owner is the credential owner; the receiver derives the account
// from it and must reject a binding whose owner does not match the
// reservation it later settles.
type ReserveRequest struct {
	Owner       string `json:"owner"`
	OperationID string `json:"operation_id"`
	ReportID    string `json:"report_id"`
	Bytes       int64  `json:"bytes"`
}

// SettleRequest reconciles (settle) or frees (release) one
// reservation hold under its binding. HoldOnly is always true:
// settle/release never deduct; only the bound report deducts.
type SettleRequest struct {
	Owner         string `json:"owner"`
	OperationID   string `json:"operation_id"`
	ReportID      string `json:"report_id"`
	ReservationID string `json:"reservation_id"`
	ActualBytes   int64  `json:"actual_bytes,omitempty"`
	HoldOnly      bool   `json:"hold_only"`
}

// ReserveReply echoes the binding it answers; a reply with an empty
// or foreign binding is rejected by the client.
type ReserveReply struct {
	Owner         string `json:"owner,omitempty"`
	OperationID   string `json:"operation_id,omitempty"`
	ReportID      string `json:"report_id,omitempty"`
	ReservationID string `json:"reservation_id,omitempty"`
	OK            bool   `json:"ok"`
	Insufficient  bool   `json:"insufficient,omitempty"`
	Error         string `json:"error,omitempty"`
}

func (r ReserveReply) checkBinding(b Binding, reservationID string) error {
	if r.OperationID != b.OperationID || r.ReportID != b.ReportID ||
		(r.Owner != "" && r.Owner != b.Owner) {
		return fmt.Errorf("%w: reply operation_id=%q report_id=%q owner=%q",
			ErrBindingMismatch, r.OperationID, r.ReportID, r.Owner)
	}
	if reservationID != "" && r.ReservationID != reservationID {
		return fmt.Errorf("%w: reply reservation_id=%q want %q",
			ErrBindingMismatch, r.ReservationID, reservationID)
	}
	return nil
}

// NATSReserver is the client side of the reserve/settle/release contract.
type NATSReserver struct{ Request Requester }

func (r NATSReserver) call(ctx context.Context, subject string, req any) (ReserveReply, error) {
	if r.Request == nil {
		return ReserveReply{}, ErrReserveUnavailable
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return ReserveReply{}, err
	}
	out, err := r.Request(ctx, subject, raw)
	if err != nil {
		return ReserveReply{}, err
	}
	var reply ReserveReply
	if err := json.Unmarshal(out, &reply); err != nil {
		return ReserveReply{}, fmt.Errorf("traffic: bad reserve reply: %w", err)
	}
	return reply, nil
}

func (r NATSReserver) Reserve(ctx context.Context, b Binding, bytes int64) (string, error) {
	if err := b.Validate(); err != nil {
		return "", err
	}
	reply, err := r.call(ctx, SubjectReserve, ReserveRequest{
		Owner: b.Owner, OperationID: b.OperationID, ReportID: b.ReportID, Bytes: bytes,
	})
	if err != nil {
		return "", err
	}
	if err := reply.checkBinding(b, ""); err != nil {
		return "", err
	}
	if reply.Insufficient {
		return "", ErrInsufficient
	}
	if !reply.OK || strings.TrimSpace(reply.ReservationID) == "" {
		return "", fmt.Errorf("%w: %s", ErrReserveUnavailable, reply.Error)
	}
	return reply.ReservationID, nil
}

func (r NATSReserver) settleRelease(ctx context.Context, subject string, b Binding, reservationID string, actualBytes int64) error {
	if err := b.Validate(); err != nil {
		return err
	}
	reply, err := r.call(ctx, subject, SettleRequest{
		Owner: b.Owner, OperationID: b.OperationID, ReportID: b.ReportID,
		ReservationID: reservationID, ActualBytes: actualBytes, HoldOnly: true,
	})
	if err != nil {
		return err
	}
	if err := reply.checkBinding(b, reservationID); err != nil {
		return err
	}
	if !reply.OK {
		return fmt.Errorf("%w: %s", ErrReserveUnavailable, reply.Error)
	}
	return nil
}

func (r NATSReserver) Settle(ctx context.Context, b Binding, reservationID string, actualBytes int64) error {
	return r.settleRelease(ctx, SubjectSettle, b, reservationID, actualBytes)
}

func (r NATSReserver) Release(ctx context.Context, b Binding, reservationID string) error {
	return r.settleRelease(ctx, SubjectRelease, b, reservationID, 0)
}
