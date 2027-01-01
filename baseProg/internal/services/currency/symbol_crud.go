package currency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"baseprog/internal/core"
)

// symbolCreate/symbolUpdate/symbolDelete/symbolGet are currency's write
// endpoints (svc.v1.currency.symbol-create/-update/-delete/-get) — the
// admin panel's full CRUD over the catalog, replacing the old add-only
// symbol-define. They are internal endpoints: natsapi admits only a
// signed admin-panel delegation with a non-readonly operator (the
// actor) and durable audit before/after (LAW-BASEPROG-INTERNAL-12).
// Every catalog write additionally requires an explicit reason and
// confirm=true in the body, and the record itself is size-capped by
// validateSymbol — no actor, no reason, no confirm, no write.
//
// Every write here does the same three things: validate, tell
// s.catalog (Redis) to do it, then synchronously refresh the in-memory
// index (Service.symbolIdx, Store.indexes) from a fresh LoadAll before
// replying — so the very next request already sees it, no restart
// needed. catalog_refresh_agent.go does the same refresh on a timer, for
// changes made by another process.

// catalogWriteBody is a catalog record plus the write guard fields.
// Reason/Confirm are not part of the stored record.
type catalogWriteBody struct {
	SymbolRecord
	Reason  string `json:"reason"`
	Confirm bool   `json:"confirm"`
}

func decodeCatalogWrite(req []byte) (SymbolRecord, error) {
	var body catalogWriteBody
	if err := json.Unmarshal(req, &body); err != nil {
		return SymbolRecord{}, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
	}
	if body.Reason == "" || !body.Confirm {
		return SymbolRecord{}, fmt.Errorf("%w: catalog write requires \"reason\" and \"confirm\":true", core.ErrBadRequest)
	}
	rec, err := validateSymbol(body.SymbolRecord)
	if err != nil {
		return SymbolRecord{}, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	}
	rec.Owner = "admin" // an admin write stamps ownership, whatever the body claimed
	return rec, nil
}

func (s *Service) symbolCreate(ctx context.Context, req []byte) ([]byte, error) {
	rec, err := decodeCatalogWrite(req)
	if err != nil {
		return nil, err
	}
	if err := s.checkKeyConflict(rec); err != nil {
		return nil, err
	}
	if err := s.catalog.Create(ctx, rec); err != nil {
		if errors.Is(err, ErrRawKeyConflict) {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		if errors.Is(err, ErrSymbolAlreadyExists) {
			return nil, fmt.Errorf("%w: symbol %q already exists", core.ErrBadRequest, rec.Symbol)
		}
		return nil, fmt.Errorf("create: %w", err)
	}
	if err := s.refreshCatalog(ctx); err != nil {
		return nil, fmt.Errorf("created, but refreshing the live index failed: %w", err)
	}
	return json.Marshal(map[string]any{"created": true, "symbol": rec.Symbol})
}

func (s *Service) symbolUpdate(ctx context.Context, req []byte) ([]byte, error) {
	rec, err := decodeCatalogWrite(req)
	if err != nil {
		return nil, err
	}
	if err := s.checkKeyConflict(rec); err != nil {
		return nil, err
	}
	if err := s.catalog.Update(ctx, rec); err != nil {
		if errors.Is(err, ErrRawKeyConflict) {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		if errors.Is(err, ErrSymbolConflict) {
			return nil, fmt.Errorf("%w: symbol %q was changed concurrently; reload and retry", core.ErrBadRequest, rec.Symbol)
		}
		if errors.Is(err, ErrSymbolNotFound) {
			return nil, fmt.Errorf("%w: symbol %q not found", core.ErrNotFound, rec.Symbol)
		}
		return nil, fmt.Errorf("update: %w", err)
	}
	if err := s.refreshCatalog(ctx); err != nil {
		return nil, fmt.Errorf("updated, but refreshing the live index failed: %w", err)
	}
	return json.Marshal(map[string]any{"updated": true, "symbol": rec.Symbol})
}

func (s *Service) symbolDelete(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Symbol  string `json:"symbol"`
		Reason  string `json:"reason"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(req, &body); err != nil || body.Symbol == "" || body.Reason == "" || !body.Confirm {
		return nil, fmt.Errorf("%w: body must be {\"symbol\":\"..\",\"reason\":\"..\",\"confirm\":true}", core.ErrBadRequest)
	}
	rec, ok := s.symbolIndexSnapshot().find(body.Symbol)
	if !ok {
		return nil, fmt.Errorf("%w: symbol %q not found", core.ErrNotFound, body.Symbol)
	}
	if err := s.catalog.Delete(ctx, rec.Symbol); err != nil {
		return nil, fmt.Errorf("delete: %w", err)
	}
	if err := s.refreshCatalog(ctx); err != nil {
		return nil, fmt.Errorf("deleted, but refreshing the live index failed: %w", err)
	}
	return json.Marshal(map[string]any{"deleted": true, "symbol": rec.Symbol})
}

// symbolGet returns one full record (sources + aliases) — the admin
// panel's edit view. Distinct from the public "symbol" endpoint
// (service.go), which resolves a live price, not raw catalog config.
func (s *Service) symbolGet(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Symbol string `json:"symbol"`
	}
	if err := json.Unmarshal(req, &body); err != nil || body.Symbol == "" {
		return nil, fmt.Errorf("%w: body must be {\"symbol\":\"..\"}", core.ErrBadRequest)
	}
	rec, ok := s.symbolIndexSnapshot().find(body.Symbol)
	if !ok {
		return nil, fmt.Errorf("%w: symbol %q not found", core.ErrNotFound, body.Symbol)
	}
	return json.Marshal(rec)
}

// refreshCatalog rebuilds the in-memory read-hot cache from Redis —
// called synchronously after every local write, and on a timer by
// catalog_refresh_agent.go for changes made elsewhere.
// checkKeyConflict is the friendly pre-check only: it rejects a
// catalog write whose raw source key the in-memory snapshot already
// shows under a different symbol, with a precise message. It is NOT
// the authority — the atomic Redis raw-key claim in SymbolStore
// create/update is, and it alone decides concurrent writes
// (B2-P1-05 round 2).
func (s *Service) checkKeyConflict(rec SymbolRecord) error {
	idx := s.symbolIndexSnapshot()
	// Carry-over: a key this record already had may stay even if a
	// legacy sharer also has it (existing sharing is preserved, new
	// sharing is refused — same rule as the atomic claim).
	ownKeys := map[string]bool{}
	if current, ok := idx.find(rec.Symbol); ok {
		for _, src := range current.Sources {
			ownKeys[src.Key] = true
		}
	}
	for _, other := range idx {
		if other.Symbol == rec.Symbol {
			continue
		}
		for _, osrc := range other.Sources {
			for _, src := range rec.Sources {
				if osrc.Key == src.Key && !ownKeys[src.Key] {
					return fmt.Errorf("%w: source key %q already belongs to symbol %q", core.ErrBadRequest, src.Key, other.Symbol)
				}
			}
		}
	}
	return nil
}

func (s *Service) refreshCatalog(ctx context.Context) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	records, err := s.catalog.LoadAll(ctx)
	if err != nil {
		return err
	}
	s.catalog.backfillRawKeyClaims(ctx, records)
	idx := newSymbolIndex(records)
	s.symbolIdx.Store(&idx)
	rev := buildReverseKeyIndex(records)
	s.reverseIdx.Store(&rev)
	s.store.updateIndexes(records)
	return nil
}
