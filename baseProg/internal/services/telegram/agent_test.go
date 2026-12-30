package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// fakeSubscribe is a minimal in-process stand-in for main.go's real NATS
// Subscribe closure: it records the handler and lets the test invoke it
// directly, without a real NATS server.
type fakeSubscribe struct {
	mu           sync.Mutex
	subject      string
	handler      func([]byte)
	unsubscribed bool
}

func (f *fakeSubscribe) subscribe(subject string, handler func([]byte)) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subject = subject
	f.handler = handler
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.unsubscribed = true
	}, nil
}

func (f *fakeSubscribe) publish(t *testing.T, data []byte) {
	t.Helper()
	f.mu.Lock()
	h := f.handler
	f.mu.Unlock()
	if h == nil {
		t.Fatal("publish called before a handler was registered")
	}
	h(data)
}

func testBotServer(t *testing.T) (*botClient, chan sendMessageRequest) {
	t.Helper()
	received := make(chan sendMessageRequest, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body sendMessageRequest
		json.NewDecoder(r.Body).Decode(&body)
		received <- body
		w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	t.Cleanup(srv.Close)
	return &botClient{baseURL: srv.URL + "/botfake-token", chatID: "-100123", http: srv.Client()}, received
}

func testWatchedSymbols(symbols ...string) map[string]bool {
	m := make(map[string]bool, len(symbols))
	for _, s := range symbols {
		m[s] = true
	}
	return m
}

func TestAgentSubscribesToSymbolPriceChangedOnce(t *testing.T) {
	fs := &fakeSubscribe{}
	bot, _ := testBotServer(t)
	a := &notifyAgent{subscribe: fs.subscribe, bot: bot, symbols: testWatchedSymbols("usd")}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	waitFor(t, func() bool { fs.mu.Lock(); defer fs.mu.Unlock(); return fs.subject != "" })
	if fs.subject != "currency.symbol.price_changed.v1" {
		t.Fatalf("subscribed subject = %q, want currency.symbol.price_changed.v1", fs.subject)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run() after ctx cancel = %v, want nil", err)
	}
	if !fs.unsubscribed {
		t.Fatal("expected unsubscribe to be called when Run returns")
	}
}

func TestAgentSendsOnlyForWatchedSymbols(t *testing.T) {
	fs := &fakeSubscribe{}
	bot, received := testBotServer(t)
	a := &notifyAgent{subscribe: fs.subscribe, bot: bot, symbols: testWatchedSymbols("usd", "gold18")}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.Run(ctx)
	waitFor(t, func() bool { fs.mu.Lock(); defer fs.mu.Unlock(); return fs.handler != nil })

	// An event for a symbol this agent isn't watching must not trigger a send.
	unrelated, _ := json.Marshal(symbolPriceChangedEvent{Symbol: "eur", Label: "یورو", Price: 1, Currency: "IRT", Direction: "up"})
	fs.publish(t, unrelated)

	select {
	case body := <-received:
		t.Fatalf("unexpected send for an unwatched symbol: %+v", body)
	case <-time.After(100 * time.Millisecond):
	}

	// A watched symbol must send exactly one message, including price and label.
	relevant, _ := json.Marshal(symbolPriceChangedEvent{
		Symbol: "usd", Label: "دلار", Price: 187995, Currency: "IRT", Direction: "up", OccurredAt: time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC),
	})
	fs.publish(t, relevant)

	select {
	case body := <-received:
		if body.ChatID != "-100123" || !contains(body.Text, "187,995") || !contains(body.Text, "دلار") {
			t.Fatalf("sent message = %+v, want it to include the label and price", body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected a message to be sent for the watched symbol")
	}
}

func TestAgentMalformedEventDoesNotPanicOrBreakFutureEvents(t *testing.T) {
	fs := &fakeSubscribe{}
	bot, received := testBotServer(t)
	a := &notifyAgent{subscribe: fs.subscribe, bot: bot, symbols: testWatchedSymbols("usd")}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.Run(ctx)
	waitFor(t, func() bool { fs.mu.Lock(); defer fs.mu.Unlock(); return fs.handler != nil })

	fs.publish(t, []byte("not json"))

	good, _ := json.Marshal(symbolPriceChangedEvent{Symbol: "usd", Label: "دلار", Price: 100, Currency: "IRT", Direction: "up"})
	fs.publish(t, good)

	select {
	case <-received:
	case <-time.After(2 * time.Second):
		t.Fatal("a malformed event should not prevent a later valid one from being sent")
	}
}

func TestAgentRunErrorsWithoutSubscribe(t *testing.T) {
	a := &notifyAgent{symbols: testWatchedSymbols("usd")}
	if err := a.Run(context.Background()); err == nil {
		t.Fatal("expected an error when Subscribe is nil (NATS unavailable)")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition never became true")
}

func contains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return len(substr) == 0
}
