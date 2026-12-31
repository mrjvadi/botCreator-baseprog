package currency

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func TestFiatRateAgentInvertsEveryChangedPair(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.UpsertAll(ctx, map[string]Quote{
		"binance_usdttry": {Key: "binance_usdttry", Price: 48.62, Currency: "TRY"},
		"binance_usdtbrl": {Key: "binance_usdtbrl", Price: 5.16, Currency: "BRL"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	var published [][]byte
	a := &fiatRateAgent{store: store, publish: func(subject string, data []byte) error { published = append(published, data); return nil }}
	batch, _ := json.Marshal(map[string]Quote{
		"binance_usdttry": {Price: 48.62},
		"binance_usdtbrl": {Price: 5.16},
	})
	a.handleUpdate(ctx, batch)

	const epsilon = 1e-9

	tryQ, ok, err := store.Get(ctx, fiatRateDerivedKey("TRY"))
	if err != nil || !ok {
		t.Fatalf("Get %s: ok=%v err=%v", fiatRateDerivedKey("TRY"), ok, err)
	}
	if tryQ.Currency != "USD" || math.Abs(tryQ.Price-1/48.62) > epsilon {
		t.Errorf("TRY derived = %+v, want currency USD, price ~%v", tryQ, 1/48.62)
	}

	brlQ, ok, err := store.Get(ctx, fiatRateDerivedKey("BRL"))
	if err != nil || !ok {
		t.Fatalf("Get %s: ok=%v err=%v", fiatRateDerivedKey("BRL"), ok, err)
	}
	if brlQ.Currency != "USD" || math.Abs(brlQ.Price-1/5.16) > epsilon {
		t.Errorf("BRL derived = %+v, want currency USD, price ~%v", brlQ, 1/5.16)
	}

	if len(published) != 1 {
		t.Fatalf("expected exactly one publish (both derived quotes batched together), got %d", len(published))
	}
}

func TestFiatRateAgentOnlyDerivesThePairsThatActuallyChanged(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.UpsertAll(ctx, map[string]Quote{
		"binance_usdttry": {Key: "binance_usdttry", Price: 48.62, Currency: "TRY"},
		"binance_usdtbrl": {Key: "binance_usdtbrl", Price: 5.16, Currency: "BRL"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	a := &fiatRateAgent{store: store}
	batch, _ := json.Marshal(map[string]Quote{"binance_usdttry": {Price: 48.62}})
	a.handleUpdate(ctx, batch)

	if _, ok, _ := store.Get(ctx, fiatRateDerivedKey("TRY")); !ok {
		t.Error("expected TRY to be derived")
	}
	if _, ok, _ := store.Get(ctx, fiatRateDerivedKey("BRL")); ok {
		t.Error("BRL didn't change in this batch and must not be derived")
	}
}

func TestFiatRateAgentIgnoresUnrelatedChanges(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	var published [][]byte
	a := &fiatRateAgent{store: store, publish: func(subject string, data []byte) error { published = append(published, data); return nil }}

	batch, _ := json.Marshal(map[string]Quote{"some_other_key": {Price: 1}})
	a.handleUpdate(ctx, batch)
	if len(published) != 0 {
		t.Fatalf("expected no publish for an unrelated key, got %v", published)
	}
}

func TestFiatRateAgentSkipsAMissingOrZeroRate(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	var published [][]byte
	a := &fiatRateAgent{store: store, publish: func(subject string, data []byte) error { published = append(published, data); return nil }}

	// Mentioned in the batch but never actually stored — Get returns
	// ok=false, must not derive from it.
	batch, _ := json.Marshal(map[string]Quote{"binance_usdttry": {Price: 48.62}})
	a.handleUpdate(ctx, batch)
	if len(published) != 0 {
		t.Fatalf("expected no publish when the source rate isn't actually stored, got %v", published)
	}
}

func TestFiatRateAgentMalformedJSONDoesNotPanic(t *testing.T) {
	a := &fiatRateAgent{store: newTestStore(t)}
	a.handleUpdate(context.Background(), []byte("not json"))
}

func TestFiatRateDerivedKey(t *testing.T) {
	if got := fiatRateDerivedKey("TRY"); got != "binance_try_usd" {
		t.Errorf("fiatRateDerivedKey(TRY) = %q, want binance_try_usd", got)
	}
}
