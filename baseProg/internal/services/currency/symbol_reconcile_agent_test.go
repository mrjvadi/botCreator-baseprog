package currency

import (
	"context"
	"testing"
	"time"
)

func TestSymbolReconcileAgent(t *testing.T) {
	ctx := context.Background()

	newSvc := func(t *testing.T, rec SymbolRecord, key string, q Quote) (*Service, *symbolChangeAgent) {
		t.Helper()
		store := newTestStore(t)
		if _, err := store.UpsertAll(ctx, map[string]Quote{key: q}); err != nil {
			t.Fatalf("seeding quote: %v", err)
		}
		idx := newSymbolIndex([]SymbolRecord{rec})
		svc := &Service{store: store, defaultCurrency: "IRT"}
		svc.symbolIdx.Store(&idx)
		return svc, &symbolChangeAgent{svc: svc, redis: store.rdb}
	}

	rec := SymbolRecord{
		Symbol:          "gold18",
		DefaultCurrency: "IRT",
		Sources:         []SymbolSource{{Source: "tgju", Key: "geram18", Currency: "IRT"}},
	}

	t.Run("republishes a symbol whose published price has drifted", func(t *testing.T) {
		// Exactly the production failure: the raw quote is fresh, the
		// published value is days old, and no raw change is coming
		// because the price already settled at its new value.
		svc, notifier := newSvc(t, rec, "geram18", Quote{Key: "geram18", Price: 23363000, Currency: "IRT"})
		if err := svc.store.rdb.Set(ctx, "currency:symbol_events:last:gold18", "23363000", 0).Err(); err != nil {
			t.Fatalf("seeding last price: %v", err)
		}
		agent := &symbolReconcileAgent{svc: svc, emit: notifier}

		// First pass only records where the sources are.
		if err := agent.Run(ctx); err != nil {
			t.Fatalf("Run: %v", err)
		}

		// Now the source moves and no event is emitted for it — the
		// production failure exactly.
		if _, err := svc.store.UpsertAll(ctx, map[string]Quote{"geram18": {Key: "geram18", Price: 24284400, Currency: "IRT"}}); err != nil {
			t.Fatalf("moving the source: %v", err)
		}
		if err := agent.Run(ctx); err != nil {
			t.Fatalf("Run: %v", err)
		}

		got, err := svc.store.rdb.Get(ctx, "currency:symbol_events:last:gold18").Result()
		if err != nil {
			t.Fatalf("reading last price: %v", err)
		}
		if got != "24284400" {
			t.Errorf("last published = %q, want the drifted symbol republished at 24284400", got)
		}
	})

	t.Run("a symbol already in step publishes nothing", func(t *testing.T) {
		svc, notifier := newSvc(t, rec, "geram18", Quote{Key: "geram18", Price: 24284400, Currency: "IRT"})
		if err := svc.store.rdb.Set(ctx, "currency:symbol_events:last:gold18", "24284400", 0).Err(); err != nil {
			t.Fatalf("seeding last price: %v", err)
		}
		var published int
		notifier.publish = func(subject string, data []byte) error { published++; return nil }

		if err := (&symbolReconcileAgent{svc: svc, emit: notifier}).Run(ctx); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if published != 0 {
			t.Errorf("published %d events for an unchanged symbol, want 0 — a reconcile pass must be silent when nothing drifted", published)
		}
	})

	t.Run("a symbol with no data yet is skipped, not crashed on", func(t *testing.T) {
		store := newTestStore(t)
		idx := newSymbolIndex([]SymbolRecord{rec})
		svc := &Service{store: store, defaultCurrency: "IRT"}
		svc.symbolIdx.Store(&idx)
		notifier := &symbolChangeAgent{svc: svc, redis: store.rdb}
		if err := (&symbolReconcileAgent{svc: svc, emit: notifier}).Run(ctx); err != nil {
			t.Fatalf("Run: %v", err)
		}
	})

	t.Run("defaults to a five minute cadence", func(t *testing.T) {
		if got := (&symbolReconcileAgent{}).Interval(); got != 5*time.Minute {
			t.Errorf("Interval = %v, want 5m", got)
		}
		if got := (&symbolReconcileAgent{interval: time.Minute}).Interval(); got != time.Minute {
			t.Errorf("Interval = %v, want the configured 1m", got)
		}
	})
}

// TestSymbolReconcileIgnoresConversionOnlyMovement pins the mistake the
// first version of this agent made. A dollar-priced coin is converted to
// Toman on the way out, so its Toman price moves every time the dollar
// does, with nothing of its own having changed. Comparing converted
// prices flagged thousands of coins on every pass and republished the
// dollar's movement across the whole catalog.
func TestSymbolReconcileIgnoresConversionOnlyMovement(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)

	// A coin quoted in USD, plus the dollar itself so the conversion
	// resolves.
	seed := map[string]Quote{
		"cmc_stellar":     {Key: "cmc_stellar", Price: 0.1904539157251336, Currency: "USD"},
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 230744, Currency: "IRT"},
	}
	if _, err := store.UpsertAll(ctx, seed); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	coin := SymbolRecord{Symbol: "stellar", Sources: []SymbolSource{{Source: "coinmarketcap", Key: "cmc_stellar", Currency: "USD"}}}
	usd := SymbolRecord{Symbol: "usd", DefaultCurrency: "IRT", Sources: []SymbolSource{{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"}}}
	idx := newSymbolIndex([]SymbolRecord{coin, usd})
	svc := &Service{store: store, defaultCurrency: "IRT"}
	svc.symbolIdx.Store(&idx)

	notifier := &symbolChangeAgent{svc: svc, redis: store.rdb}
	agent := &symbolReconcileAgent{svc: svc, emit: notifier}
	if err := agent.Run(ctx); err != nil { // records where the sources are
		t.Fatalf("Run: %v", err)
	}

	// The dollar moves. The coin's own USD price does not.
	if _, err := store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 231900, Currency: "IRT"},
	}); err != nil {
		t.Fatalf("moving the dollar: %v", err)
	}

	var publishedFor []string
	notifier.publish = func(subject string, data []byte) error {
		publishedFor = append(publishedFor, subject)
		return nil
	}
	if err := agent.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	moved, err := agent.sourcesMoved(ctx, coin)
	if err != nil {
		t.Fatalf("sourcesMoved: %v", err)
	}
	if moved {
		t.Error("the coin's own sources did not move — a dollar tick must not count as one")
	}
	if len(publishedFor) > 1 {
		t.Errorf("published %d events for one dollar tick (%v); only the dollar itself should be republished", len(publishedFor), publishedFor)
	}
}
