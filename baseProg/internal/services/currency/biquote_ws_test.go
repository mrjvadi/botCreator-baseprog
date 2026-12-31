package currency

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBiquoteHandleMessage(t *testing.T) {
	ctx := context.Background()

	t.Run("a ReceiveTick invocation stores the symbol", func(t *testing.T) {
		a := &biquoteWSAgent{store: newTestStore(t), symbols: []string{"UKOIL", "USOIL", "XAUUSD", "XAGUSD", "NGAS", "EURUSD", "XCUUSD", "XNIUSD"}}
		a.handleMessage(ctx, []byte("{\"type\":1,\"target\":\"ReceiveTick\",\"arguments\":[{\"symbol\":\"UKOIL\",\"bid\":99.722,\"ask\":99.748,\"mid\":99.735,\"last\":0,\"description\":\"Crude Oil Brent\"}]}\x1e"))
		q, ok, err := a.store.Get(ctx, "biquote_ukoil")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !ok {
			t.Fatal("expected biquote_ukoil to be stored")
		}
		if q.Price != 99.735 {
			t.Errorf("price = %v, want the tick's mid 99.735", q.Price)
		}
		if q.Currency != "USD" {
			t.Errorf("currency = %q, want USD", q.Currency)
		}
	})

	t.Run("several frames in one message are all read", func(t *testing.T) {
		// A busy feed packs frames together; decoding the WebSocket
		// message whole would keep the first and drop the rest.
		a := &biquoteWSAgent{store: newTestStore(t), symbols: []string{"UKOIL", "USOIL", "XAUUSD", "XAGUSD", "NGAS", "EURUSD", "XCUUSD", "XNIUSD"}}
		a.handleMessage(ctx, []byte(
			"{\"type\":1,\"target\":\"ReceiveTick\",\"arguments\":[{\"symbol\":\"UKOIL\",\"mid\":99.7}]}\x1e"+
				"{\"type\":6}\x1e"+
				"{\"type\":1,\"target\":\"ReceiveTick\",\"arguments\":[{\"symbol\":\"USOIL\",\"mid\":95.25}]}\x1e"))
		for key, want := range map[string]float64{"biquote_ukoil": 99.7, "biquote_usoil": 95.25} {
			q, ok, _ := a.store.Get(ctx, key)
			if !ok {
				t.Fatalf("expected %s to be stored", key)
			}
			if q.Price != want {
				t.Errorf("%s price = %v, want %v", key, q.Price, want)
			}
		}
	})

	t.Run("mid is preferred but bid/ask carry it when mid is absent", func(t *testing.T) {
		a := &biquoteWSAgent{store: newTestStore(t), symbols: []string{"UKOIL", "USOIL", "XAUUSD", "XAGUSD", "NGAS", "EURUSD", "XCUUSD", "XNIUSD"}}
		a.handleMessage(ctx, []byte("{\"type\":1,\"target\":\"ReceiveTick\",\"arguments\":[{\"symbol\":\"XAUUSD\",\"bid\":4378.0,\"ask\":4378.4}]}\x1e"))
		q, _, _ := a.store.Get(ctx, "biquote_xauusd")
		if q.Price != 4378.2 {
			t.Errorf("price = %v, want the bid/ask midpoint 4378.2", q.Price)
		}
	})

	t.Run("a tick with no usable price stores nothing", func(t *testing.T) {
		// `last` is 0 on this feed for every symbol seen, so a zero
		// price is an ordinary shape, not an error — it just must not
		// overwrite a real one with zero.
		a := &biquoteWSAgent{store: newTestStore(t), symbols: []string{"UKOIL", "USOIL", "XAUUSD", "XAGUSD", "NGAS", "EURUSD", "XCUUSD", "XNIUSD"}}
		a.handleMessage(ctx, []byte("{\"type\":1,\"target\":\"ReceiveTick\",\"arguments\":[{\"symbol\":\"UKOIL\",\"last\":0}]}\x1e"))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatalf("expected nothing stored, got %v", keys)
		}
	})

	t.Run("pings, completions and subscription state store nothing", func(t *testing.T) {
		a := &biquoteWSAgent{store: newTestStore(t), symbols: []string{"UKOIL", "USOIL", "XAUUSD", "XAGUSD", "NGAS", "EURUSD", "XCUUSD", "XNIUSD"}}
		a.handleMessage(ctx, []byte("{\"type\":6}\x1e"))
		a.handleMessage(ctx, []byte("{\"type\":3,\"invocationId\":\"1\"}\x1e"))
		a.handleMessage(ctx, []byte("{\"type\":1,\"target\":\"ReceiveSubscriptionState\",\"arguments\":[[{\"symbol\":\"UKOIL\",\"state\":\"closed\",\"quoteAgeSeconds\":1275,\"seeded\":true}]]}\x1e"))
		a.handleMessage(ctx, []byte("not json"))
		keys, _ := a.store.Keys(ctx)
		if len(keys) != 0 {
			t.Fatalf("expected nothing stored, got %v", keys)
		}
	})

	t.Run("an array argument is accepted as well as a single tick", func(t *testing.T) {
		a := &biquoteWSAgent{store: newTestStore(t), symbols: []string{"UKOIL", "USOIL", "XAUUSD", "XAGUSD", "NGAS", "EURUSD", "XCUUSD", "XNIUSD"}}
		a.handleMessage(ctx, []byte("{\"type\":1,\"target\":\"ReceiveTick\",\"arguments\":[[{\"symbol\":\"XCUUSD\",\"mid\":14588.91},{\"symbol\":\"XNIUSD\",\"mid\":16259.78}]]}\x1e"))
		if q, ok, _ := a.store.Get(ctx, "biquote_xcuusd"); !ok || q.Price != 14588.91 {
			t.Errorf("copper = %v (stored: %v), want 14588.91", q.Price, ok)
		}
		if q, ok, _ := a.store.Get(ctx, "biquote_xniusd"); !ok || q.Price != 16259.78 {
			t.Errorf("nickel = %v (stored: %v), want 16259.78", q.Price, ok)
		}
	})
}

func TestBiquoteStoresEveryFieldTheTickCarries(t *testing.T) {
	ctx := context.Background()
	a := &biquoteWSAgent{store: newTestStore(t), symbols: []string{"UKOIL", "USOIL", "XAUUSD", "XAGUSD", "NGAS", "EURUSD", "XCUUSD", "XNIUSD"}}
	a.handleMessage(ctx, []byte("{\"type\":1,\"target\":\"ReceiveTick\",\"arguments\":[{\"symbol\":\"UKOIL\",\"mid\":99.735,\"high\":101.195,\"low\":98.681,\"dayDiffPercent\":-2.3474,\"direction\":\"UP\",\"spread\":0.026,\"description\":\"Crude Oil Brent\"}]}\x1e"))

	q, ok, err := a.store.Get(ctx, "biquote_ukoil")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !ok {
		t.Fatal("expected biquote_ukoil to be stored")
	}
	if q.High != 101.195 || q.Low != 98.681 {
		t.Errorf("high/low = %v/%v, want 101.195/98.681", q.High, q.Low)
	}
	if q.ChangePct != -2.3474 {
		t.Errorf("change_pct = %v, want -2.3474", q.ChangePct)
	}
	// Stored in the high/low wording every other source here uses, not
	// biquote's own UP/DOWN.
	if q.Direction != "high" {
		t.Errorf("direction = %q, want high", q.Direction)
	}
	// The feed gives a percentage; turning it back into an absolute move
	// would mean assuming which price it was taken against.
	if q.Change != 0 {
		t.Errorf("change = %v, want it left unset rather than inferred", q.Change)
	}
}

func TestBiquoteTickDirection(t *testing.T) {
	for raw, want := range map[string]string{"UP": "high", "DOWN": "low", "up": "high", "": "", "SIDEWAYS": ""} {
		if got := (biquoteTick{Direction: raw}).direction(); got != want {
			t.Errorf("direction(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestBiquoteCurrencyForSymbol(t *testing.T) {
	// The commodity names carry no pair and are dollar-denominated; the
	// FX-style ones name their own quote currency in the last three
	// letters, and assuming USD there would be wrong for any cross.
	for symbol, want := range map[string]string{
		"UKOIL":  "USD",
		"USOIL":  "USD",
		"NGAS":   "USD",
		"XAUUSD": "USD",
		"XCUUSD": "USD",
		"EURUSD": "USD",
		"EURJPY": "JPY",
		"GBPCHF": "CHF",
	} {
		if got := biquoteCurrencyForSymbol(symbol); got != want {
			t.Errorf("biquoteCurrencyForSymbol(%q) = %q, want %q", symbol, got, want)
		}
	}
}

func TestBiquoteSocketURL(t *testing.T) {
	// The negotiated token belongs to the WebSocket URL, and the hub is
	// configured by its HTTP address because negotiate needs that one.
	if got := biquoteSocketURL("https://biquote.io/hubs/tick", "tok"); got != "wss://biquote.io/hubs/tick?id=tok" {
		t.Errorf("got %q", got)
	}
	if got := biquoteSocketURL("http://localhost:5000/hubs/tick/", "tok"); got != "ws://localhost:5000/hubs/tick?id=tok" {
		t.Errorf("got %q", got)
	}
}

func TestBiquoteNegotiate(t *testing.T) {
	t.Run("returns the connection token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("method = %s, want POST", r.Method)
			}
			if r.URL.Path != "/hubs/tick/negotiate" {
				t.Errorf("path = %s", r.URL.Path)
			}
			if r.URL.Query().Get("negotiateVersion") != "1" {
				t.Errorf("negotiateVersion = %q", r.URL.Query().Get("negotiateVersion"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"connectionToken": "abc123", "negotiateVersion": 1})
		}))
		defer srv.Close()

		a := &biquoteWSAgent{hubURL: srv.URL + "/hubs/tick", http: srv.Client()}
		token, err := a.negotiate(context.Background())
		if err != nil {
			t.Fatalf("negotiate: %v", err)
		}
		if token != "abc123" {
			t.Errorf("token = %q, want abc123", token)
		}
	})

	t.Run("a tokenless response is an error, not an empty dial", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{}`))
		}))
		defer srv.Close()

		a := &biquoteWSAgent{hubURL: srv.URL + "/hubs/tick", http: srv.Client()}
		if _, err := a.negotiate(context.Background()); err == nil {
			t.Fatal("expected an error when no connection token comes back")
		}
	})
}

func TestBiquoteHandshakeError(t *testing.T) {
	// `{}` is success; anything with an error must not be mistaken for a
	// feed that simply never ticks.
	if msg := biquoteHandshakeError([]byte("{}\x1e")); msg != "" {
		t.Errorf("got %q, want no error", msg)
	}
	if msg := biquoteHandshakeError([]byte("{\"error\":\"unsupported protocol\"}\x1e")); msg != "unsupported protocol" {
		t.Errorf("got %q", msg)
	}
}

func TestBiquoteRemembersAndReasserts(t *testing.T) {
	ctx := context.Background()
	a := &biquoteWSAgent{store: newTestStore(t), symbols: []string{"UKOIL", "USOIL", "XAUUSD", "XAGUSD", "NGAS", "EURUSD", "XCUUSD", "XNIUSD"}}
	a.handleMessage(ctx, []byte("{\"type\":1,\"target\":\"ReceiveTick\",\"arguments\":[{\"symbol\":\"UKOIL\",\"mid\":99.735}]}\x1e"))

	a.mu.Lock()
	remembered, ok := a.latest["biquote_ukoil"]
	a.mu.Unlock()
	if !ok {
		t.Fatal("expected the tick to be remembered for the reassert loop")
	}
	if remembered.Price != 99.735 {
		t.Errorf("remembered price = %v, want 99.735", remembered.Price)
	}

	// The repair this exists for, reproduced exactly: a catalog symbol
	// claims the key, which moves where the store keeps it, and the tick
	// written a moment earlier is left where nothing reads it. On a live
	// market the next tick lands in the new place within seconds; on a
	// closed one there is no next tick, so without the reassert the
	// symbol serves its fallback source until the exchange reopens.
	a.store.updateIndexes([]SymbolRecord{{
		Symbol: "brent",
		Sources: []SymbolSource{
			{Source: "biquote", Key: "biquote_ukoil", Currency: "USD"},
			{Source: "tgju", Key: "oil_brent", Currency: "USD"},
		},
	}})
	if _, found, _ := a.store.Get(ctx, "biquote_ukoil"); found {
		t.Fatal("expected the quote to be orphaned by the claim — the test is not reproducing the bug")
	}

	a.mu.Lock()
	quotes := map[string]Quote{"biquote_ukoil": a.latest["biquote_ukoil"]}
	a.mu.Unlock()
	a.write(ctx, quotes, false)

	q, found, err := a.store.Get(ctx, "biquote_ukoil")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !found || q.Price != 99.735 {
		t.Errorf("after the reassert: found=%v price=%v, want 99.735", found, q.Price)
	}
}

func TestBiquoteRegistryCadenceMatchesTheReassertInterval(t *testing.T) {
	// The health tracker calls a websocket source stale at three times the
	// interval its registry entry declares. biquote's floor cadence is the
	// reassert, not a tick, so a registry entry faster than that makes the
	// source look dead between reasserts and sends priority aggregation
	// back to the fallback it was meant to replace. This is the check that
	// keeps the two values from drifting apart.
	providers, err := loadProviders("../../../config/currency-providers.yaml")
	if err != nil {
		t.Fatalf("loadProviders: %v", err)
	}
	p, ok := newProviderIndex(providers)["biquote"]
	if !ok {
		t.Fatal("biquote is missing from the provider registry")
	}
	if p.Interval() < biquoteReassertInterval {
		t.Errorf("registry interval %v is shorter than the reassert interval %v — the source will look stale between writes", p.Interval(), biquoteReassertInterval)
	}
}
