package admin

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/nats-io/nats.go"
)

// SymbolAlias/SymbolSource/SymbolRecord/SymbolSummary mirror baseProg's
// internal/services/currency package types — this package can't import
// that type (no baseProg Go import at all, see the package doc
// comment), so these are structurally-matching copies, just for the
// JSON shape the symbol-* NATS endpoints use.
type SymbolAlias struct {
	Language string   `json:"language"`
	Labels   []string `json:"labels"`
}

type SymbolSource struct {
	Source   string `json:"source"`
	Key      string `json:"key"`
	Currency string `json:"currency,omitempty"`
	ChangeTo string `json:"change_to,omitempty"`
}

type SymbolRecord struct {
	Symbol          string         `json:"symbol"`
	Aliases         []SymbolAlias  `json:"aliases"`
	Aggregate       string         `json:"aggregate,omitempty"`
	DefaultCurrency string         `json:"default_currency,omitempty"`
	Sources         []SymbolSource `json:"sources"`
	Owner           string         `json:"owner,omitempty"`
	Version         int64          `json:"version,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	// Write guard fields for symbol-create/-update: currency requires
	// a reason and explicit confirm on every catalog write; they are
	// not part of the stored record.
	Reason  string `json:"reason,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
}

type SymbolSummary struct {
	Symbol      string   `json:"symbol"`
	Label       string   `json:"label"`
	Labels      []string `json:"labels,omitempty"` // every alias across every language — see baseProg's Service.symbols doc comment
	SourceCount int      `json:"source_count"`
}

// ListSymbols/GetSymbol/CreateSymbol/UpdateSymbol/DeleteSymbol call
// currency's own symbol-list/-get/-create/-update/-delete endpoints
// directly (svc.v1.currency.symbol-*) — not admin.* subjects, since
// these are normal write endpoints on one specific service, not a
// cross-cutting admin concern like trigger/pause/keys.
//
// svc.v1.* goes through natsapi's NATS-micro transport, which reports
// handler errors via reply HEADERS ("Nats-Service-Error"/"-Code"), not a
// JSON error field in the body — unlike this package's own admin.*
// subscriptions (see keys.go/status.go), which reply with {"error":".."}
// in the body. natsError extracts that header form.

func headerError(msg *nats.Msg) string {
	if msg.Header == nil {
		return ""
	}
	return msg.Header.Get("Nats-Service-Error")
}

func (c *Client) ListSymbols(operator, role string) ([]SymbolSummary, error) {
	msg, err := c.requestAs("svc.v1.currency.symbols", []byte("{}"), operator, role)
	if err != nil {
		return nil, err
	}
	if svcErr := headerError(msg); svcErr != "" {
		return nil, errors.New(svcErr)
	}
	var res struct {
		Symbols []SymbolSummary `json:"symbols"`
	}
	if err := json.Unmarshal(msg.Data, &res); err != nil {
		return nil, err
	}
	return res.Symbols, nil
}

func (c *Client) GetSymbol(operator, role, symbol string) (SymbolRecord, error) {
	payload, _ := json.Marshal(map[string]string{"symbol": symbol})
	msg, err := c.requestAs("svc.v1.currency.symbol-get", payload, operator, role)
	if err != nil {
		return SymbolRecord{}, err
	}
	if svcErr := headerError(msg); svcErr != "" {
		return SymbolRecord{}, errors.New(svcErr)
	}
	var rec SymbolRecord
	if err := json.Unmarshal(msg.Data, &rec); err != nil {
		return SymbolRecord{}, err
	}
	return rec, nil
}

func (c *Client) CreateSymbol(operator, role string, rec SymbolRecord) error {
	return c.symbolWrite(operator, role, "svc.v1.currency.symbol-create", rec)
}

func (c *Client) UpdateSymbol(operator, role string, rec SymbolRecord) error {
	return c.symbolWrite(operator, role, "svc.v1.currency.symbol-update", rec)
}

func (c *Client) DeleteSymbol(operator, role, symbol, reason string) error {
	payload, err := json.Marshal(map[string]any{"symbol": symbol, "reason": reason, "confirm": true})
	if err != nil {
		return err
	}
	msg, err := c.requestAs("svc.v1.currency.symbol-delete", payload, operator, role)
	if err != nil {
		return err
	}
	if svcErr := headerError(msg); svcErr != "" {
		return errors.New(svcErr)
	}
	return nil
}

func (c *Client) symbolWrite(operator, role, subject string, rec SymbolRecord) error {
	payload, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	msg, err := c.requestAs(subject, payload, operator, role)
	if err != nil {
		return err
	}
	if svcErr := headerError(msg); svcErr != "" {
		return errors.New(svcErr)
	}
	return nil
}
