package currency

import (
	"context"
	"testing"
)

func TestKrakenHandleMessage(t *testing.T) {
	ctx := context.Background()

	t.Run("snapshot stores every symbol in the batch", func(t *testing.T) {
		a := &krakenWSAgent{store: newTestStore(t), symbols: []string{"BTC/USD", "ETH/USD", "USDT/USD"}}
		a.handleMessage(ctx, []byte(`{"channel":"ticker","type":"snapshot","data":[{"symbol":"BTC/USD","bid":67500.1,"bid_qty":0.5,"ask":67501.2,"ask_qty":0.3,"last":67500.5,"volume":1234.5,"vwap":67400.0,"low":66000.0,"high":68000.0,"change":500.5,"change_pct":0.75}]}`))
		q, ok, err := a.store.Get(ctx, "kraken_btcusd")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected kraken_btcusd to be stored")
		}
		if q.Price != 67500.5 {
			t.Errorf("expected price 67500.5, got %v", q.Price)
		}
		if q.Currency != "USD" {
			t.Errorf("expected currency USD, got %q", q.Currency)
		}
	})

	t.Run("update message uses the same shape as snapshot", func(t *testing.T) {
		a := &krakenWSAgent{store: newTestStore(t), symbols: []string{"BTC/USD", "ETH/USD", "USDT/USD"}}
		a.handleMessage(ctx, []byte(`{"channel":"ticker","type":"update","data":[{"symbol":"ETH/USD","last":3520.75}]}`))
		q, ok, err := a.store.Get(ctx, "kraken_ethusd")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected kraken_ethusd to be stored")
		}
		if q.Price != 3520.75 {
			t.Errorf("expected price 3520.75, got %v", q.Price)
		}
	})

	t.Run("heartbeat is ignored", func(t *testing.T) {
		a := &krakenWSAgent{store: newTestStore(t), symbols: []string{"BTC/USD", "ETH/USD", "USDT/USD"}}
		a.handleMessage(ctx, []byte(`{"channel":"heartbeat"}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected the heartbeat to store nothing")
		}
	})

	t.Run("subscribe ack is ignored", func(t *testing.T) {
		a := &krakenWSAgent{store: newTestStore(t), symbols: []string{"BTC/USD", "ETH/USD", "USDT/USD"}}
		a.handleMessage(ctx, []byte(`{"method":"subscribe","result":{"channel":"ticker","symbol":"BTC/USD"},"success":true,"time_in":"2024-01-01T00:00:00.000000Z","time_out":"2024-01-01T00:00:00.000000Z"}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected the subscribe ack to store nothing")
		}
	})

	t.Run("zero last price is skipped", func(t *testing.T) {
		a := &krakenWSAgent{store: newTestStore(t), symbols: []string{"BTC/USD", "ETH/USD", "USDT/USD"}}
		a.handleMessage(ctx, []byte(`{"channel":"ticker","data":[{"symbol":"BTC/USD","last":0}]}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for a zero last price")
		}
	})

	t.Run("malformed JSON does not panic", func(t *testing.T) {
		a := &krakenWSAgent{store: newTestStore(t), symbols: []string{"BTC/USD", "ETH/USD", "USDT/USD"}}
		a.handleMessage(ctx, []byte(`not json`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for malformed JSON")
		}
	})
}

func TestKrakenKey(t *testing.T) {
	if got := krakenKey("BTC/USD"); got != "kraken_btcusd" {
		t.Errorf("expected kraken_btcusd, got %q", got)
	}
}
