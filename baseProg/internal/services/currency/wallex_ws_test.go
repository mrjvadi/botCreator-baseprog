package currency

import (
	"context"
	"testing"
)

func TestHandleEvent(t *testing.T) {
	ctx := context.Background()

	t.Run("valid event, positive change", func(t *testing.T) {
		a := &wallexWSAgent{store: newTestStore(t)}
		a.handleEvent(ctx, `["Broadcaster","all@price",{"symbol":"BTCUSDT","price":"64405.25","24h_ch":0.44}]`)
		q, ok, err := a.store.Get(ctx, "wallex_btcusdt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected wallex_btcusdt to be stored")
		}
		if q.Price != 64405.25 || q.ChangePct != 0.44 || q.Direction != "high" {
			t.Errorf("unexpected quote: %+v", q)
		}
	})

	t.Run("negative change sets direction low", func(t *testing.T) {
		a := &wallexWSAgent{store: newTestStore(t)}
		a.handleEvent(ctx, `["Broadcaster","all@price",{"symbol":"ETHUSDT","price":"1866.62","24h_ch":-1.2}]`)
		q, _, err := a.store.Get(ctx, "wallex_ethusdt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if q.Direction != "low" {
			t.Errorf("expected direction \"low\", got %q", q.Direction)
		}
	})

	t.Run("zero change sets no direction", func(t *testing.T) {
		a := &wallexWSAgent{store: newTestStore(t)}
		a.handleEvent(ctx, `["Broadcaster","all@price",{"symbol":"USDTTMN","price":"187392","24h_ch":0}]`)
		q, _, err := a.store.Get(ctx, "wallex_usdttmn")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if q.Direction != "" {
			t.Errorf("expected empty direction, got %q", q.Direction)
		}
	})

	t.Run("wrong event name is ignored", func(t *testing.T) {
		a := &wallexWSAgent{store: newTestStore(t)}
		a.handleEvent(ctx, `["SomethingElse","all@price",{"symbol":"BTCUSDT","price":"64405.25","24h_ch":0.44}]`)
		keys, err := a.store.Keys(ctx)
		if err != nil {
			t.Fatalf("Keys: %v", err)
		}
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for a non-Broadcaster event")
		}
	})

	t.Run("zero price is skipped", func(t *testing.T) {
		a := &wallexWSAgent{store: newTestStore(t)}
		a.handleEvent(ctx, `["Broadcaster","all@price",{"symbol":"GMTUSDT","price":"0","24h_ch":0}]`)
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected zero-price update to be skipped")
		}
	})

	t.Run("unparseable price is skipped", func(t *testing.T) {
		a := &wallexWSAgent{store: newTestStore(t)}
		a.handleEvent(ctx, `["Broadcaster","all@price",{"symbol":"GMTUSDT","price":"-","24h_ch":0}]`)
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected unparseable price to be skipped")
		}
	})

	t.Run("malformed JSON does not panic", func(t *testing.T) {
		a := &wallexWSAgent{store: newTestStore(t)}
		a.handleEvent(ctx, `not json`)
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatal("expected nothing stored for malformed JSON")
		}
	})

	t.Run("publish fires once on a real change, on both the legacy and versioned subjects", func(t *testing.T) {
		var subjects []string
		a := &wallexWSAgent{
			store: newTestStore(t),
			publish: func(subject string, data []byte) error {
				subjects = append(subjects, subject)
				return nil
			},
		}
		a.handleEvent(ctx, `["Broadcaster","all@price",{"symbol":"BTCUSDT","price":"64405.25","24h_ch":0.44}]`)
		want := map[string]bool{subjectRawUpdated: true, subjectRawQuoteV1: true}
		if len(subjects) != len(want) {
			t.Fatalf("expected exactly one publish to each of %v, got %v", want, subjects)
		}
		for _, s := range subjects {
			if !want[s] {
				t.Errorf("unexpected publish subject %q", s)
			}
		}
	})
}
