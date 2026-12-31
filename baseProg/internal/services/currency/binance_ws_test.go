package currency

import (
	"context"
	"testing"
)

func TestBinanceHandleMessage(t *testing.T) {
	ctx := context.Background()

	t.Run("miniTicker update stores the close price", func(t *testing.T) {
		a := &binanceWSAgent{store: newTestStore(t), symbols: []string{"BTCUSDT", "ETHUSDT", "USDTTRY", "USDTBRL", "USDTZAR", "USDTAED"}}
		a.handleMessage(ctx, []byte(`{"stream":"btcusdt@miniTicker","data":{"e":"24hrMiniTicker","E":1700000000000,"s":"BTCUSDT","c":"67543.21000000","o":"66000.00000000","h":"68000.00000000","l":"65500.00000000","v":"12345.678","q":"830000000.00"}}`))
		q, ok, err := a.store.Get(ctx, "binance_btcusdt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected binance_btcusdt to be stored")
		}
		if q.Price != 67543.21 {
			t.Errorf("expected price 67543.21, got %v", q.Price)
		}
		if q.Currency != "USD" {
			t.Errorf("expected currency USD, got %q", q.Currency)
		}
	})

	t.Run("different symbol gets its own key", func(t *testing.T) {
		a := &binanceWSAgent{store: newTestStore(t), symbols: []string{"BTCUSDT", "ETHUSDT", "USDTTRY", "USDTBRL", "USDTZAR", "USDTAED"}}
		a.handleMessage(ctx, []byte(`{"stream":"ethusdt@miniTicker","data":{"s":"ETHUSDT","c":"3521.55"}}`))
		q, ok, err := a.store.Get(ctx, "binance_ethusdt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected binance_ethusdt to be stored")
		}
		if q.Price != 3521.55 {
			t.Errorf("expected price 3521.55, got %v", q.Price)
		}
	})

	t.Run("zero close price is ignored", func(t *testing.T) {
		a := &binanceWSAgent{store: newTestStore(t), symbols: []string{"BTCUSDT", "ETHUSDT", "USDTTRY", "USDTBRL", "USDTZAR", "USDTAED"}}
		a.handleMessage(ctx, []byte(`{"stream":"btcusdt@miniTicker","data":{"s":"BTCUSDT","c":"0"}}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for a zero close price")
		}
	})

	t.Run("malformed JSON does not panic", func(t *testing.T) {
		a := &binanceWSAgent{store: newTestStore(t), symbols: []string{"BTCUSDT", "ETHUSDT", "USDTTRY", "USDTBRL", "USDTZAR", "USDTAED"}}
		a.handleMessage(ctx, []byte(`not json`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for malformed JSON")
		}
	})
}

func TestBinanceKey(t *testing.T) {
	if got := binanceKey("BTCUSDT"); got != "binance_btcusdt" {
		t.Errorf("expected binance_btcusdt, got %q", got)
	}
}

func TestBinanceCurrencyForSymbol(t *testing.T) {
	cases := map[string]string{
		"BTCUSDT": "USD",
		"ethusdt": "USD",
		"USDTTRY": "TRY",
		"usdttry": "TRY",
		"USDTBRL": "BRL",
		"USDTZAR": "ZAR",
		"USDTAED": "AED",
	}
	for sym, want := range cases {
		if got := binanceCurrencyForSymbol(sym); got != want {
			t.Errorf("binanceCurrencyForSymbol(%q) = %q, want %q", sym, got, want)
		}
	}
}

func TestBinanceHandleMessageTagsUSDTTRYAsTRYNotUSD(t *testing.T) {
	store := newTestStore(t)
	a := &binanceWSAgent{store: store, symbols: []string{"USDTTRY"}, health: newHealthTracker(store.rdb, nil, nil)}
	raw := []byte(`{"stream":"usdttry@miniTicker","data":{"s":"USDTTRY","c":"48.62"}}`)
	a.handleMessage(context.Background(), raw)

	q, ok, err := store.Get(context.Background(), "binance_usdttry")
	if err != nil || !ok {
		t.Fatalf("Get binance_usdttry: ok=%v err=%v", ok, err)
	}
	if q.Currency != "TRY" {
		t.Fatalf("currency = %q, want TRY (tagging it USD would claim 1 USDTTRY-unit costs ~48 USD)", q.Currency)
	}
	if q.Price != 48.62 {
		t.Fatalf("price = %v, want 48.62", q.Price)
	}
}
