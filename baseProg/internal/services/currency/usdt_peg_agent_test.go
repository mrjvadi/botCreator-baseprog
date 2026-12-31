package currency

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func testTetherRecord() SymbolRecord {
	return SymbolRecord{
		Symbol:  "tether",
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"تتر"}}},
		Sources: []SymbolSource{
			{Source: "wallex", Key: "wallex_usdttmn", Currency: "IRT"},
			{Source: "tabdeal", Key: "tabdeal_usdtirt", Currency: "IRT"},
			{Source: "binance", Key: "binance_usdtusd", Currency: "USD"}, // not Toman-native — must be excluded
		},
	}
}

func TestTetherTomanKeys(t *testing.T) {
	svc, _ := newTestServiceWithRedis(t, testTetherRecord())
	a := &usdtPegAdjustAgent{svc: svc}
	got := a.tetherTomanKeys()
	want := map[string]bool{"wallex_usdttmn": true, "tabdeal_usdtirt": true}
	if len(got) != len(want) {
		t.Fatalf("expected %d keys, got %v", len(want), got)
	}
	for _, k := range got {
		if !want[k] {
			t.Errorf("unexpected key %q", k)
		}
	}
}

func TestTetherTomanKeysNoTetherSymbol(t *testing.T) {
	svc, _ := newTestServiceWithRedis(t, testUSDOnlySymbol())
	a := &usdtPegAdjustAgent{svc: svc}
	if got := a.tetherTomanKeys(); len(got) != 0 {
		t.Fatalf("expected no keys when \"tether\" isn't cataloged, got %v", got)
	}
}

func TestUSDTPegAdjustHandleUpdate(t *testing.T) {
	ctx := context.Background()
	svc, rdb := newTestServiceWithRedis(t, testTetherRecord())
	var published []map[string]Quote
	a := &usdtPegAdjustAgent{
		svc:   svc,
		store: svc.store,
		publish: func(subject string, data []byte) error {
			var m map[string]Quote
			if err := json.Unmarshal(data, &m); err == nil {
				published = append(published, m)
			}
			return nil
		},
	}
	_ = rdb

	t.Run("no peg quote yet produces nothing", func(t *testing.T) {
		if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"wallex_usdttmn": {Key: "wallex_usdttmn", Price: 100000, Currency: "IRT"},
		}); err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		batch, _ := json.Marshal(map[string]Quote{"wallex_usdttmn": {Price: 100000, Currency: "IRT"}})
		a.handleUpdate(ctx, batch)
		if len(published) != 0 {
			t.Fatalf("expected no publish without a live peg rate, got %v", published)
		}
	})

	t.Run("a Tether/Toman tick with a live peg produces a corrected derived quote", func(t *testing.T) {
		if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
			usdtUSDPegKey:     {Key: usdtUSDPegKey, Price: 0.98, Currency: "USD"},
			"wallex_usdttmn":  {Key: "wallex_usdttmn", Price: 100000, Currency: "IRT"},
			"tabdeal_usdtirt": {Key: "tabdeal_usdtirt", Price: 100500, Currency: "IRT"},
		}); err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		batch, _ := json.Marshal(map[string]Quote{"wallex_usdttmn": {Price: 100000, Currency: "IRT"}})
		a.handleUpdate(ctx, batch)
		if len(published) != 1 {
			t.Fatalf("expected exactly one publish, got %d", len(published))
		}
		changed := published[0]
		wallexAdj, ok := changed["wallex_usdttmn_usdadj"]
		if !ok {
			t.Fatal("expected wallex_usdttmn_usdadj in the derived batch")
		}
		wantWallex := math.Round(100000.0 / 0.98)
		if wallexAdj.Price != wantWallex {
			t.Errorf("wallex_usdttmn_usdadj price = %v, want %v (100000 ÷ 0.98, rounded — Toman is always whole)", wallexAdj.Price, wantWallex)
		}
		if wallexAdj.Currency != "IRT" {
			t.Errorf("expected currency IRT, got %q", wallexAdj.Currency)
		}
		tabdealAdj, ok := changed["tabdeal_usdtirt_usdadj"]
		if !ok {
			t.Fatal("expected tabdeal_usdtirt_usdadj in the derived batch")
		}
		wantTabdeal := math.Round(100500.0 / 0.98)
		if tabdealAdj.Price != wantTabdeal {
			t.Errorf("tabdeal_usdtirt_usdadj price = %v, want %v", tabdealAdj.Price, wantTabdeal)
		}
	})

	t.Run("a peg-only tick still refreshes every derived quote", func(t *testing.T) {
		published = nil
		if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
			usdtUSDPegKey: {Key: usdtUSDPegKey, Price: 0.99, Currency: "USD"},
		}); err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		batch, _ := json.Marshal(map[string]Quote{usdtUSDPegKey: {Price: 0.99, Currency: "USD"}})
		a.handleUpdate(ctx, batch)
		if len(published) != 1 {
			t.Fatalf("expected exactly one publish on a peg-only tick, got %d", len(published))
		}
		wallexAdj := published[0]["wallex_usdttmn_usdadj"]
		wantWallex := math.Round(100000.0 / 0.99)
		if wallexAdj.Price != wantWallex {
			t.Errorf("wallex_usdttmn_usdadj price after peg move = %v, want %v", wallexAdj.Price, wantWallex)
		}
	})

	t.Run("an unrelated key triggers nothing", func(t *testing.T) {
		published = nil
		batch, _ := json.Marshal(map[string]Quote{"some_unrelated_key": {Price: 1}})
		a.handleUpdate(ctx, batch)
		if len(published) != 0 {
			t.Fatalf("expected no publish for an unrelated key, got %v", published)
		}
	})

	t.Run("malformed JSON does not panic", func(t *testing.T) {
		published = nil
		a.handleUpdate(ctx, []byte("not json"))
		if len(published) != 0 {
			t.Fatalf("expected no publish for malformed JSON, got %v", published)
		}
	})
}
