package traffic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Wire contract with the balance owner (CreatorBot), version 1.
// LAW-BASEPROG-TRAFFIC-14. The receiver side is NOT implemented in this
// repository and must not be assumed applied: see laws/PROPAGATION.md
// (CreatorBot traffic recipient = pending). Until it answers, reports
// stay queued in the outbox and measurement is shadow-only.
//
//	SubjectReport:  request Report JSON -> reply Ack JSON.
//	                Same report_id again -> Ack{status:"duplicate"} with
//	                the original deducted_bytes, no second deduction.
//	SubjectReserve: request ReserveRequest -> reply ReserveReply.
//	SubjectSettle:  request SettleRequest  -> reply ReserveReply.
//	SubjectRelease: request SettleRequest  -> reply ReserveReply.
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

type ReserveRequest struct {
	Owner string `json:"owner"`
	Bytes int64  `json:"bytes"`
}

type SettleRequest struct {
	ReservationID string `json:"reservation_id"`
	ActualBytes   int64  `json:"actual_bytes,omitempty"`
}

type ReserveReply struct {
	ReservationID string `json:"reservation_id,omitempty"`
	OK            bool   `json:"ok"`
	Insufficient  bool   `json:"insufficient,omitempty"`
	Error         string `json:"error,omitempty"`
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

func (r NATSReserver) Reserve(ctx context.Context, owner string, bytes int64) (string, error) {
	reply, err := r.call(ctx, SubjectReserve, ReserveRequest{Owner: owner, Bytes: bytes})
	if err != nil {
		return "", err
	}
	if reply.Insufficient {
		return "", ErrInsufficient
	}
	if !reply.OK || reply.ReservationID == "" {
		return "", fmt.Errorf("%w: %s", ErrReserveUnavailable, reply.Error)
	}
	return reply.ReservationID, nil
}

func (r NATSReserver) Settle(ctx context.Context, reservationID string, actualBytes int64) error {
	reply, err := r.call(ctx, SubjectSettle, SettleRequest{ReservationID: reservationID, ActualBytes: actualBytes})
	if err != nil {
		return err
	}
	if !reply.OK {
		return fmt.Errorf("%w: %s", ErrReserveUnavailable, reply.Error)
	}
	return nil
}

func (r NATSReserver) Release(ctx context.Context, reservationID string) error {
	reply, err := r.call(ctx, SubjectRelease, SettleRequest{ReservationID: reservationID})
	if err != nil {
		return err
	}
	if !reply.OK {
		return fmt.Errorf("%w: %s", ErrReserveUnavailable, reply.Error)
	}
	return nil
}
