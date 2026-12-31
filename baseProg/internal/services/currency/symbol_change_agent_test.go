package currency

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/redis/go-redis/v9"
)

func newTestServiceWithRedis(t *testing.T, records ...SymbolRecord) (*Service, *redis.Client) {
	t.Helper()
	rdb := newTestRedis(t)
	store := NewStore(rdb, nil, records)
	svc := &Service{store: store, defaultCurrency: "IRT"}
	idx := newSymbolIndex(records)
	svc.symbolIdx.Store(&idx)
	return svc, rdb
}

func TestAffectedSymbols(t *testing.T) {
	idx := newSymbolIndex([]SymbolRecord{
		{Symbol: "usd", Sources: []SymbolSource{{Source: "tgju", Key: "price_dollar_rl"}, {Source: "wallex", Key: "wallex_usdttmn"}}},
		{Symbol: "tether", Sources: []SymbolSource{{Source: "wallex", Key: "wallex_usdttmn"}}},
		{Symbol: "gold", Sources: []SymbolSource{{Source: "tgju", Key: "price_gold"}}},
	})

	t.Run("a shared raw key affects every symbol that references it", func(t *testing.T) {
		changed := map[string]Quote{"wallex_usdttmn": {Price: 100}}
		got := affectedSymbols(idx, changed)
		gotSymbols := map[string]bool{}
		for _, s := range got {
			gotSymbols[s.Symbol] = true
		}
		if len(got) != 2 || !gotSymbols["usd"] || !gotSymbols["tether"] {
			t.Fatalf("expected exactly usd and tether, got %v", gotSymbols)
		}
	})

	t.Run("a symbol with multiple matching keys in one batch is returned only once", func(t *testing.T) {
		changed := map[string]Quote{
			"price_dollar_rl": {Price: 100},
			"wallex_usdttmn":  {Price: 100},
		}
		got := affectedSymbols(idx, changed)
		count := 0
		for _, s := range got {
			if s.Symbol == "usd" {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("expected usd exactly once, got %d times (in %v)", count, got)
		}
	})

	t.Run("an unrelated key affects nothing", func(t *testing.T) {
		changed := map[string]Quote{"unrelated_key": {Price: 1}}
		if got := affectedSymbols(idx, changed); len(got) != 0 {
			t.Fatalf("expected no affected symbols, got %v", got)
		}
	})
}

func TestSwapLastPrice(t *testing.T) {
	ctx := context.Background()
	a := &symbolChangeAgent{redis: newTestRedis(t)}

	prev, hadPrev, err := a.swapLastPrice(ctx, "bitcoin", 100)
	if err != nil {
		t.Fatalf("swapLastPrice: %v", err)
	}
	if hadPrev {
		t.Fatalf("expected no previous price on first observation, got %v", prev)
	}

	prev, hadPrev, err = a.swapLastPrice(ctx, "bitcoin", 105)
	if err != nil {
		t.Fatalf("swapLastPrice: %v", err)
	}
	if !hadPrev || prev != 100 {
		t.Fatalf("expected previous price 100, got %v (hadPrev=%v)", prev, hadPrev)
	}

	prev, hadPrev, err = a.swapLastPrice(ctx, "bitcoin", 105)
	if err != nil {
		t.Fatalf("swapLastPrice: %v", err)
	}
	if !hadPrev || prev != 105 {
		t.Fatalf("expected previous price 105 (unchanged from the last swap), got %v", prev)
	}

	// A different symbol has its own independent baseline.
	_, hadPrev, err = a.swapLastPrice(ctx, "ethereum", 1)
	if err != nil {
		t.Fatalf("swapLastPrice: %v", err)
	}
	if hadPrev {
		t.Fatal("expected no previous price for a different symbol's first observation")
	}
}

func testUSDOnlySymbol() SymbolRecord {
	return SymbolRecord{
		Symbol:  "usd",
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"دلار آمریکا"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"}},
	}
}

func TestEmitIfChanged(t *testing.T) {
	ctx := context.Background()
	sym := testUSDOnlySymbol()
	svc, rdb := newTestServiceWithRedis(t, sym)
	var subjects []string
	var payloads [][]byte
	a := &symbolChangeAgent{
		svc:   svc,
		redis: rdb,
		publish: func(subject string, data []byte) error {
			subjects = append(subjects, subject)
			payloads = append(payloads, data)
			return nil
		},
	}

	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 100000, Currency: "IRT", UpdatedAt: "2026-09-12 10:00:00"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	t.Run("first observation baselines silently", func(t *testing.T) {
		a.emitIfChanged(ctx, sym)
		if len(subjects) != 0 {
			t.Fatalf("expected no publish on first observation, got %v", subjects)
		}
	})

	t.Run("a real price increase publishes an up event", func(t *testing.T) {
		if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"price_dollar_rl": {Key: "price_dollar_rl", Price: 101000, Currency: "IRT", UpdatedAt: "2026-09-12 10:05:00"},
		}); err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		a.emitIfChanged(ctx, sym)
		if len(subjects) != 1 || subjects[0] != "currency.symbol.price_changed.v1" {
			t.Fatalf("expected exactly one publish to currency.symbol.price_changed.v1, got %v", subjects)
		}
		var evt symbolPriceChangedV1
		if err := json.Unmarshal(payloads[0], &evt); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if evt.Symbol != "usd" || evt.Price != 101000 || evt.PreviousPrice != 100000 || evt.Direction != "up" {
			t.Fatalf("unexpected event: %+v", evt)
		}
	})

	t.Run("an unchanged price publishes nothing", func(t *testing.T) {
		subjects = nil
		a.emitIfChanged(ctx, sym) // no new UpsertAll since the last call — aggregate recomputes to the same 101000
		if len(subjects) != 0 {
			t.Fatalf("expected no publish for an unchanged price, got %v", subjects)
		}
	})

	t.Run("a price decrease publishes a down event", func(t *testing.T) {
		if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"price_dollar_rl": {Key: "price_dollar_rl", Price: 99000, Currency: "IRT", UpdatedAt: "2026-09-12 10:10:00"},
		}); err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		subjects, payloads = nil, nil
		a.emitIfChanged(ctx, sym)
		if len(subjects) != 1 {
			t.Fatalf("expected exactly one publish, got %v", subjects)
		}
		var evt symbolPriceChangedV1
		if err := json.Unmarshal(payloads[0], &evt); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if evt.Direction != "down" || evt.Price != 99000 || evt.PreviousPrice != 101000 {
			t.Fatalf("unexpected event: %+v", evt)
		}
	})
}

func TestEmitIfChangedIncludesHistory(t *testing.T) {
	ctx := context.Background()
	sym := testUSDOnlySymbol()
	rdb := newTestRedis(t)
	history := testMongoCollection(t)
	svc := &Service{store: NewStore(rdb, history, []SymbolRecord{sym}), defaultCurrency: "IRT"}
	idx := newSymbolIndex([]SymbolRecord{sym})
	svc.symbolIdx.Store(&idx)

	var payloads [][]byte
	a := &symbolChangeAgent{
		svc: svc, redis: rdb,
		publish: func(subject string, data []byte) error { payloads = append(payloads, data); return nil },
	}

	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 100000, Currency: "IRT", UpdatedAt: "2026-09-12 10:00:00"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	a.emitIfChanged(ctx, sym) // baseline, no publish

	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 101000, Currency: "IRT", UpdatedAt: "2026-09-12 10:05:00"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	a.emitIfChanged(ctx, sym)
	if len(payloads) != 1 {
		t.Fatalf("expected exactly one publish, got %d", len(payloads))
	}
	var evt symbolPriceChangedV1
	if err := json.Unmarshal(payloads[0], &evt); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(evt.History) == 0 {
		t.Fatal("expected a non-empty History on the event")
	}
	// Candles are oldest first, so the newest one closes at the price this
	// very event reports — both points were recorded inside the window.
	last := evt.History[len(evt.History)-1]
	if last.Close != evt.Price {
		t.Errorf("newest candle closes at %v, want the event's own price %v", last.Close, evt.Price)
	}
	if last.High < last.Low {
		t.Errorf("candle has high %v below low %v", last.High, last.Low)
	}
}

func TestHandleUpdate(t *testing.T) {
	ctx := context.Background()
	sym := testUSDOnlySymbol()
	svc, rdb := newTestServiceWithRedis(t, sym)
	var subjects []string
	a := &symbolChangeAgent{
		svc:   svc,
		redis: rdb,
		publish: func(subject string, data []byte) error {
			subjects = append(subjects, subject)
			return nil
		},
	}

	// Baseline.
	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 100000, Currency: "IRT"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	batch, _ := json.Marshal(map[string]Quote{"price_dollar_rl": {Price: 100000, Currency: "IRT"}})
	a.handleUpdate(ctx, batch)
	if len(subjects) != 0 {
		t.Fatalf("expected no publish on baseline, got %v", subjects)
	}

	t.Run("a real change publishes once", func(t *testing.T) {
		if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"price_dollar_rl": {Key: "price_dollar_rl", Price: 100500, Currency: "IRT"},
		}); err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		batch, _ := json.Marshal(map[string]Quote{"price_dollar_rl": {Price: 100500, Currency: "IRT"}})
		a.handleUpdate(ctx, batch)
		if len(subjects) != 1 {
			t.Fatalf("expected exactly one publish, got %v", subjects)
		}
	})

	t.Run("an unrelated key in the batch triggers nothing", func(t *testing.T) {
		subjects = nil
		batch, _ := json.Marshal(map[string]Quote{"some_unrelated_key": {Price: 1}})
		a.handleUpdate(ctx, batch)
		if len(subjects) != 0 {
			t.Fatalf("expected no publish for an unrelated key, got %v", subjects)
		}
	})

	t.Run("malformed JSON does not panic", func(t *testing.T) {
		subjects = nil
		a.handleUpdate(ctx, []byte("not json"))
		if len(subjects) != 0 {
			t.Fatalf("expected no publish for malformed JSON, got %v", subjects)
		}
	})

	t.Run("empty batch does nothing", func(t *testing.T) {
		subjects = nil
		a.handleUpdate(ctx, []byte(`{}`))
		if len(subjects) != 0 {
			t.Fatalf("expected no publish for an empty batch, got %v", subjects)
		}
	})
}
