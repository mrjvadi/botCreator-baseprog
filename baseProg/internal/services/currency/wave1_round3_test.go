package currency

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// B2-P1-05 round 3: the admin panel edit journey. The panel JS
// (baseprog-admin static/index.html) read a versioned record but its
// readEditorRecord payload carried no version, so with mandatory
// update version every panel edit of a versioned record was rejected
// as a concurrent change. The JS now keeps the version openSymbolEditor
// read, sends it in the edit payload (no version on create, 0 for a
// legacy record), and re-reads the record after a successful save so a
// second consecutive edit sends the fresh version.
//
// This test builds the exact payload shape that JS sends —
// {symbol, aggregate, default_currency, sources[{source,key,currency,
// change_to}], aliases[{language,labels}], version (edit only),
// reason, confirm} — and walks the whole journey through the
// symbol-create/-get/-update handlers: create without version, read
// the versioned record, edit with the read version, re-read after the
// save, edit again with the fresh version, and an explicit conflict
// for the now-stale version. The legacy version-0 record edits once
// with version 0 and is then versioned.
func panelEditorPayload(symbol, aggregate string, version *int64) []byte {
	rec := map[string]any{
		"symbol":           symbol,
		"aggregate":        aggregate,
		"default_currency": "IRT",
		"sources": []map[string]any{
			{"source": "tgju", "key": "panel_" + symbol + "_key", "currency": "IRT", "change_to": ""},
		},
		"aliases": []map[string]any{
			{"language": "fa", "labels": []string{"برچسب"}},
		},
		"reason":  "panel edit journey test",
		"confirm": true,
	}
	if version != nil {
		rec["version"] = *version
	}
	data, _ := json.Marshal(rec)
	return data
}

func panelReadVersion(t *testing.T, svc *Service, symbol string) (int64, string) {
	t.Helper()
	req, _ := json.Marshal(map[string]string{"symbol": symbol})
	res, err := svc.symbolGet(context.Background(), req)
	if err != nil {
		t.Fatalf("symbolGet(%s): %v", symbol, err)
	}
	var rec SymbolRecord
	if err := json.Unmarshal(res, &rec); err != nil {
		t.Fatalf("symbolGet(%s) decode: %v", symbol, err)
	}
	return rec.Version, rec.Aggregate
}

func TestRound3PanelEditJourneyCarriesVersion(t *testing.T) {
	ctx := context.Background()
	svc := testServiceWithCatalog(t)

	// Fresh create: the JS sends no version field at all.
	if _, err := svc.symbolCreate(ctx, panelEditorPayload("panelcoin", "average", nil)); err != nil {
		t.Fatalf("panel create without version: %v", err)
	}
	// The editor reads the versioned record (openSymbolEditor keeps it).
	version, _ := panelReadVersion(t, svc, "panelcoin")
	if version != 1 {
		t.Fatalf("created record version = %d, want 1", version)
	}
	// First panel edit carries the read version and succeeds.
	if _, err := svc.symbolUpdate(ctx, panelEditorPayload("panelcoin", "max", &version)); err != nil {
		t.Fatalf("panel edit with read version %d: %v", version, err)
	}
	// After the successful save the panel re-reads the record and
	// refreshes its version; the second consecutive edit sends the
	// fresh version and also succeeds.
	fresh, aggregate := panelReadVersion(t, svc, "panelcoin")
	if fresh != 2 || aggregate != "max" {
		t.Fatalf("after first edit version=%d aggregate=%q, want 2/max", fresh, aggregate)
	}
	if _, err := svc.symbolUpdate(ctx, panelEditorPayload("panelcoin", "min", &fresh)); err != nil {
		t.Fatalf("second panel edit with fresh version %d: %v", fresh, err)
	}
	// The stale version (a concurrent editor that never re-read) gets
	// the explicit conflict and the stored record is untouched.
	_, err := svc.symbolUpdate(ctx, panelEditorPayload("panelcoin", "priority", &fresh))
	if err == nil || !strings.Contains(err.Error(), "was changed concurrently") {
		t.Fatalf("stale panel edit err = %v, want explicit concurrent-change conflict", err)
	}
	version, aggregate = panelReadVersion(t, svc, "panelcoin")
	if version != 3 || aggregate != "min" {
		t.Fatalf("after stale edit version=%d aggregate=%q, want untouched 3/min", version, aggregate)
	}
	// And the old no-version payload (the round 2 defect) still
	// conflicts on this versioned record.
	if _, err := svc.symbolUpdate(ctx, panelEditorPayload("panelcoin", "average", nil)); err == nil {
		t.Fatal("panel edit without version on a versioned record must conflict")
	}
}

func TestRound3PanelEditJourneyLegacyZeroVersion(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	legacy := SymbolRecord{Symbol: "panelold",
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"قدیمی"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "panel_panelold_key", Currency: "IRT"}}}
	data, _ := json.Marshal(legacy)
	if err := rdb.Set(ctx, catalogKey("panelold"), data, 0).Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.SAdd(ctx, catalogIndexKey, "panelold").Err(); err != nil {
		t.Fatal(err)
	}
	svc := testServiceWithCatalog(t)
	svc.catalog = NewSymbolStore(rdb)
	if err := svc.refreshCatalog(ctx); err != nil {
		t.Fatal(err)
	}

	// The editor reads a legacy record: version 0, sent as 0 once.
	version, _ := panelReadVersion(t, svc, "panelold")
	if version != 0 {
		t.Fatalf("legacy record version = %d, want 0", version)
	}
	if _, err := svc.symbolUpdate(ctx, panelEditorPayload("panelold", "max", &version)); err != nil {
		t.Fatalf("legacy panel edit with version 0: %v", err)
	}
	// The post-save re-read gives the fresh version, so the second
	// consecutive panel edit succeeds too.
	fresh, aggregate := panelReadVersion(t, svc, "panelold")
	if fresh != 1 || aggregate != "max" {
		t.Fatalf("legacy after edit version=%d aggregate=%q, want 1/max", fresh, aggregate)
	}
	if _, err := svc.symbolUpdate(ctx, panelEditorPayload("panelold", "min", &fresh)); err != nil {
		t.Fatalf("legacy second panel edit with fresh version %d: %v", fresh, err)
	}
	// Version 0 no longer works once the record is versioned.
	zero := int64(0)
	if _, err := svc.symbolUpdate(ctx, panelEditorPayload("panelold", "average", &zero)); err == nil {
		t.Fatal("version 0 edit on a now-versioned record must conflict")
	}
}
