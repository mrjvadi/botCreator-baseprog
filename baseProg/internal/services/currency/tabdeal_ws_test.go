package currency

import (
	"context"
	"testing"
)

func TestHandleMessage(t *testing.T) {
	ctx := context.Background()

	t.Run("both sides present", func(t *testing.T) {
		a := &tabdealWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "BTCUSDT", "ETHUSDT"}}
		a.handleMessage(ctx, []byte(`{"stream":"btcirt@depth@2000ms","data":{"e":"depthUpdate","E":123,"s":"BTCIRT","b":[["12090673558","0.0005"]],"a":[["12094074303","0.001"]]}}`))
		q, ok, err := a.store.Get(ctx, "tabdeal_btcirt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected tabdeal_btcirt to be stored")
		}
		if q.Low != 12090673558 {
			t.Errorf("expected Low (bid) 12090673558, got %v", q.Low)
		}
		if q.High != 12094074303 {
			t.Errorf("expected High (ask) 12094074303, got %v", q.High)
		}
		wantPrice := (12090673558.0 + 12094074303.0) / 2
		if q.Price != wantPrice {
			t.Errorf("expected mid price %v, got %v", wantPrice, q.Price)
		}
	})

	t.Run("bid only", func(t *testing.T) {
		a := &tabdealWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "BTCUSDT", "ETHUSDT"}}
		a.handleMessage(ctx, []byte(`{"stream":"btcirt@depth@2000ms","data":{"s":"BTCIRT","b":[["100","1"]],"a":[]}}`))
		q, ok, err := a.store.Get(ctx, "tabdeal_btcirt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected a quote to be stored")
		}
		if q.Price != 100 {
			t.Errorf("expected price to fall back to bid 100, got %v", q.Price)
		}
	})

	t.Run("ask only", func(t *testing.T) {
		a := &tabdealWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "BTCUSDT", "ETHUSDT"}}
		a.handleMessage(ctx, []byte(`{"stream":"btcirt@depth@2000ms","data":{"s":"BTCIRT","b":[],"a":[["200","1"]]}}`))
		q, ok, err := a.store.Get(ctx, "tabdeal_btcirt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected a quote to be stored")
		}
		if q.Price != 200 {
			t.Errorf("expected price to fall back to ask 200, got %v", q.Price)
		}
	})

	t.Run("both empty stores nothing", func(t *testing.T) {
		a := &tabdealWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "BTCUSDT", "ETHUSDT"}}
		a.handleMessage(ctx, []byte(`{"stream":"btcirt@depth@2000ms","data":{"s":"BTCIRT","b":[],"a":[]}}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored when both sides are empty")
		}
	})

	t.Run("subscribe ack is ignored", func(t *testing.T) {
		a := &tabdealWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "BTCUSDT", "ETHUSDT"}}
		a.handleMessage(ctx, []byte(`{"result":null,"id":1}`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected the subscribe ack to store nothing")
		}
	})

	t.Run("malformed JSON does not panic", func(t *testing.T) {
		a := &tabdealWSAgent{store: newTestStore(t), symbols: []string{"BTCIRT", "ETHIRT", "USDTIRT", "BTCUSDT", "ETHUSDT"}}
		a.handleMessage(ctx, []byte(`not json`))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for malformed JSON")
		}
	})
}
