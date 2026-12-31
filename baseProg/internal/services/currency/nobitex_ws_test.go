package currency

import (
	"context"
	"testing"
)

func TestNobitexHandleMessage(t *testing.T) {
	ctx := context.Background()

	t.Run("orderbook push stores the last trade price, converted Rial to Toman", func(t *testing.T) {
		a := &nobitexWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT"}}
		// This is a real captured push (BTCIRT, 2026-09-11) — push.pub.data
		// is a nested JSON object, not a double-encoded string. Nobitex's
		// own "IRT" market naming is misleading: lastTradePrice here is
		// Rial-scaled (verified live against tgju's crypto-bitcoin-irr at
		// the same moment, see the package/handleMessage doc comments), so
		// the stored price is this raw value ÷ 10.
		a.handleMessage(ctx, []byte(`{"push":{"channel":"public:orderbook-BTCIRT","pub":{"data":{"asks":[],"bids":[],"lastTradePrice":"182800000000","lastUpdate":1789156512491},"offset":835681}}}`))
		q, ok, err := a.store.Get(ctx, "nobitex_btcirt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected nobitex_btcirt to be stored")
		}
		if q.Price != 18280000000 {
			t.Errorf("expected price 18280000000 (raw ÷ 10), got %v", q.Price)
		}
		if q.Currency != "IRT" {
			t.Errorf("expected currency IRT, got %q", q.Currency)
		}
	})

	t.Run("connect reply is ignored", func(t *testing.T) {
		a := &nobitexWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT"}}
		a.handleMessage(ctx, []byte(`{"id":1,"connect":{"client":"abc123","version":"1.0.0"}}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected the connect reply to store nothing")
		}
	})

	t.Run("subscribe ack is ignored", func(t *testing.T) {
		a := &nobitexWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT"}}
		a.handleMessage(ctx, []byte(`{"id":2,"subscribe":{}}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected the subscribe ack to store nothing")
		}
	})

	t.Run("channel not matching orderbook prefix is ignored", func(t *testing.T) {
		a := &nobitexWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT"}}
		a.handleMessage(ctx, []byte(`{"push":{"channel":"public:trade-BTCIRT","pub":{"data":{"price":"123"}}}}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected a non-orderbook channel to store nothing")
		}
	})

	t.Run("inner data not valid JSON does not panic", func(t *testing.T) {
		a := &nobitexWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT"}}
		a.handleMessage(ctx, []byte(`{"push":{"channel":"public:orderbook-BTCIRT","pub":{"data":"not an object"}}}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected malformed inner data to store nothing")
		}
	})

	t.Run("zero last trade price is skipped", func(t *testing.T) {
		a := &nobitexWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT"}}
		a.handleMessage(ctx, []byte(`{"push":{"channel":"public:orderbook-BTCIRT","pub":{"data":{"lastTradePrice":"0"}}}}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for a zero last trade price")
		}
	})

	t.Run("malformed JSON does not panic", func(t *testing.T) {
		a := &nobitexWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT"}}
		a.handleMessage(ctx, []byte(`not json`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for malformed JSON")
		}
	})
}

func TestNobitexKey(t *testing.T) {
	if got := nobitexKey("BTCIRT"); got != "nobitex_btcirt" {
		t.Errorf("expected nobitex_btcirt, got %q", got)
	}
}
