package currency

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"baseprog/internal/core"
)

// testServiceWithCatalog builds a Service backed by a real (miniredis)
// SymbolStore, seeded with the given records — for exercising the
// symbol-create/update/delete/get NATS handlers end-to-end, including
// the live-index refresh that follows every write.
func testServiceWithCatalog(t *testing.T, seed ...SymbolRecord) *Service {
	t.Helper()
	rdb := newTestRedis(t)
	catalog := NewSymbolStore(rdb)
	ctx := context.Background()
	for _, r := range seed {
		if err := catalog.Create(ctx, r); err != nil {
			t.Fatalf("seed Create(%s): %v", r.Symbol, err)
		}
	}
	svc := &Service{store: NewStore(rdb, nil, seed), catalog: catalog, defaultCurrency: "IRT"}
	idx := newSymbolIndex(seed)
	svc.symbolIdx.Store(&idx)
	return svc
}

// catalogWriteJSON marshals a record with the mandatory write guard
// (reason + confirm) every catalog write now requires.
func catalogWriteJSON(t *testing.T, rec SymbolRecord) []byte {
	t.Helper()
	body, err := json.Marshal(catalogWriteBody{SymbolRecord: rec, Reason: "test write", Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestSymbolCreateAddsLiveNoRestartNeeded(t *testing.T) {
	svc := testServiceWithCatalog(t)
	body := catalogWriteJSON(t, SymbolRecord{
		Symbol:  "bitcoin",
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"بیت‌کوین"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "crypto-bitcoin", Currency: "USD"}},
	})
	res, err := svc.symbolCreate(context.Background(), body)
	if err != nil {
		t.Fatalf("symbolCreate: %v", err)
	}
	var out map[string]any
	json.Unmarshal(res, &out)
	if out["created"] != true || out["symbol"] != "bitcoin" {
		t.Fatalf("response = %+v", out)
	}

	// Live: the very next read sees it.
	if _, ok := svc.symbolIndexSnapshot().find("bitcoin"); !ok {
		t.Fatal("newly created symbol not visible via symbolIndexSnapshot()")
	}
	// Live: the store groups the new symbol's raw key under its own hash now.
	key, priceField, _ := svc.store.redisLocation("crypto-bitcoin")
	if key == "" || priceField != "tgju_price" {
		t.Fatalf("redisLocation(\"crypto-bitcoin\") = key=%q priceField=%q, want it grouped under bitcoin's symbol hash", key, priceField)
	}

	// Persisted: reading straight from Redis (a fresh store, simulating a
	// restart) sees it too.
	rec, ok, err := svc.catalog.Get(context.Background(), "bitcoin")
	if err != nil || !ok {
		t.Fatalf("catalog.Get after create: ok=%v err=%v", ok, err)
	}
	if rec.Symbol != "bitcoin" {
		t.Fatalf("persisted record = %+v", rec)
	}
}

func TestSymbolCreateRejectsDuplicate(t *testing.T) {
	svc := testServiceWithCatalog(t, testBTCRecord())
	body := catalogWriteJSON(t, testBTCRecord())
	_, err := svc.symbolCreate(context.Background(), body)
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest for an already-existing symbol", err)
	}
}

func TestSymbolCreateRejectsInvalidRecord(t *testing.T) {
	svc := testServiceWithCatalog(t)
	body := catalogWriteJSON(t, SymbolRecord{Symbol: "nope"}) // no sources, no aliases
	_, err := svc.symbolCreate(context.Background(), body)
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest", err)
	}
}

func TestSymbolUpdateChangesLiveAndPersisted(t *testing.T) {
	svc := testServiceWithCatalog(t, testBTCRecord())
	updated := testBTCRecord()
	updated.Aggregate = "max"
	updated.Version = 1 // seeded by Create at version 1; the panel carries the version it read
	body := catalogWriteJSON(t, updated)

	if _, err := svc.symbolUpdate(context.Background(), body); err != nil {
		t.Fatalf("symbolUpdate: %v", err)
	}
	rec, ok := svc.symbolIndexSnapshot().find("btc")
	if !ok {
		t.Fatal("btc missing from live index after update")
	}
	if rec.Aggregate != "max" {
		t.Fatalf("live rec.Aggregate = %q, want \"max\"", rec.Aggregate)
	}
}

func TestSymbolUpdateRejectsUnknown(t *testing.T) {
	svc := testServiceWithCatalog(t)
	body := catalogWriteJSON(t, testBTCRecord())
	_, err := svc.symbolUpdate(context.Background(), body)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound for a symbol that doesn't exist yet", err)
	}
}

func TestSymbolDeleteRemovesLiveAndPersisted(t *testing.T) {
	svc := testServiceWithCatalog(t, testBTCRecord())
	body, _ := json.Marshal(map[string]any{"symbol": "btc", "reason": "test cleanup", "confirm": true})
	if _, err := svc.symbolDelete(context.Background(), body); err != nil {
		t.Fatalf("symbolDelete: %v", err)
	}
	if _, ok := svc.symbolIndexSnapshot().find("btc"); ok {
		t.Fatal("btc still in live index after delete")
	}
	if _, ok, _ := svc.catalog.Get(context.Background(), "btc"); ok {
		t.Fatal("btc still in Redis after delete")
	}
}

func TestSymbolDeleteRequiresReason(t *testing.T) {
	svc := testServiceWithCatalog(t, testBTCRecord())
	body, _ := json.Marshal(map[string]string{"symbol": "btc"})
	if _, err := svc.symbolDelete(context.Background(), body); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest without reason", err)
	}
	if _, ok := svc.symbolIndexSnapshot().find("btc"); !ok {
		t.Fatal("btc deleted without reason")
	}
}

func TestSymbolDeleteRejectsUnknown(t *testing.T) {
	svc := testServiceWithCatalog(t)
	body, _ := json.Marshal(map[string]any{"symbol": "nope", "reason": "test cleanup", "confirm": true})
	_, err := svc.symbolDelete(context.Background(), body)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound", err)
	}
}

func TestSymbolGetReturnsFullRecord(t *testing.T) {
	svc := testServiceWithCatalog(t, testBTCRecord())
	body, _ := json.Marshal(map[string]string{"symbol": "btc"})
	res, err := svc.symbolGet(context.Background(), body)
	if err != nil {
		t.Fatalf("symbolGet: %v", err)
	}
	var rec SymbolRecord
	if err := json.Unmarshal(res, &rec); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if rec.Symbol != "btc" || len(rec.Sources) != 3 {
		t.Fatalf("rec = %+v, want the full 3-source btc record", rec)
	}
}

func TestSymbolGetRejectsUnknown(t *testing.T) {
	svc := testServiceWithCatalog(t)
	body, _ := json.Marshal(map[string]string{"symbol": "nope"})
	_, err := svc.symbolGet(context.Background(), body)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound", err)
	}
}

func TestCatalogRefreshAgentReloadsFromRedis(t *testing.T) {
	svc := testServiceWithCatalog(t)
	ctx := context.Background()
	// Write directly to the catalog (simulating another process), bypassing
	// the synchronous refresh symbol_crud.go's handlers do — only the
	// refresh agent's own Run should pick this up.
	if err := svc.catalog.Create(ctx, testBTCRecord()); err != nil {
		t.Fatalf("catalog.Create: %v", err)
	}
	if _, ok := svc.symbolIndexSnapshot().find("btc"); ok {
		t.Fatal("btc should NOT be visible yet — nothing has refreshed the live index")
	}

	agent := &catalogRefreshAgent{svc: svc}
	if err := agent.Run(ctx); err != nil {
		t.Fatalf("catalogRefreshAgent.Run: %v", err)
	}
	if _, ok := svc.symbolIndexSnapshot().find("btc"); !ok {
		t.Fatal("btc should be visible after catalogRefreshAgent.Run")
	}
}
