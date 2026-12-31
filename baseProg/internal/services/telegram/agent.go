package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// Subscriber lets an agent react to a NATS subject instead of running on
// a timer — the counterpart to every other service's Publisher. Building
// the subscription (not just delivering messages) is the caller's job
// because *nats.Conn shouldn't leak into every service package; main.go
// owns the connection and hands each service only the narrow function it
// needs, same as Publisher already does for publishing.
type Subscriber func(subject string, handler func(data []byte)) (unsubscribe func(), err error)

// notifyAgent subscribes to currency.symbol.price_changed.v1 once and,
// for every event whose Symbol is in the watched set, posts one Telegram
// message. That event stream (see internal/services/currency's
// symbolChangeAgent) already does everything this package used to have
// to do itself: normalize to Toman, deduplicate against the last
// emitted price, and label the result — so this agent just watches a
// set of canonical symbol ids (dollar, gold, coins, ...) instead of one
// hardcoded raw currency key. A persistent subscription (not a poll
// timer), same shape as currency's own WebSocket agents: Run blocks
// until the subscription ends or ctx is cancelled, and the Scheduler
// restarts it after Interval() if it ever returns an error.
type notifyAgent struct {
	subscribe      Subscriber
	bot            *botClient
	symbols        map[string]bool
	reconnectDelay time.Duration

	mu       sync.Mutex
	seen     map[string]time.Time // event_id dedup, bounded
	lastSend time.Time
}

const (
	maxSeenEvents = 1024
	seenTTL       = time.Hour
	minSendGap    = 200 * time.Millisecond
)

// markSeen reports whether eventID was already handled.
func (a *notifyAgent) markSeen(eventID string) bool {
	if eventID == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.seen == nil {
		a.seen = map[string]time.Time{}
	}
	now := time.Now()
	for id, at := range a.seen {
		if now.Sub(at) > seenTTL {
			delete(a.seen, id)
		}
	}
	if _, ok := a.seen[eventID]; ok {
		return true
	}
	if len(a.seen) >= maxSeenEvents {
		for id := range a.seen {
			delete(a.seen, id)
			break
		}
	}
	a.seen[eventID] = now
	return false
}

func (a *notifyAgent) rateWait(ctx context.Context) {
	a.mu.Lock()
	wait := minSendGap - time.Since(a.lastSend)
	a.lastSend = time.Now()
	a.mu.Unlock()
	if wait > 0 {
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

func (a *notifyAgent) Name() string { return "price-notifier" }

// Interval is only the reconnect delay if the subscription ever drops —
// delivery itself is push-driven via NATS, not polled.
func (a *notifyAgent) Interval() time.Duration { return a.reconnectDelay }

func (a *notifyAgent) Run(ctx context.Context) error {
	if a.subscribe == nil {
		return fmt.Errorf("telegram: NATS unavailable, cannot subscribe to currency.symbol.price_changed.v1")
	}
	unsubscribe, err := a.subscribe("currency.symbol.price_changed.v1", func(data []byte) {
		a.handleEvent(ctx, data)
	})
	if err != nil {
		return fmt.Errorf("telegram: subscribe: %w", err)
	}
	defer unsubscribe()
	log.Printf("telegram: subscribed to currency.symbol.price_changed.v1, watching %d symbol(s)", len(a.symbols))

	<-ctx.Done()
	return nil
}

// handleEvent decodes one currency.symbol.price_changed.v1 event and,
// only if its Symbol is one this agent watches, sends a Telegram
// message. Errors are logged, never returned — one bad/unrelated event
// must not tear down the subscription for every future one.
func (a *notifyAgent) handleEvent(ctx context.Context, data []byte) {
	var evt symbolPriceChangedEvent
	if err := json.Unmarshal(data, &evt); err != nil {
		log.Printf("telegram: decode currency.symbol.price_changed.v1: %v", err)
		return
	}
	evt.Symbol = strings.ToLower(strings.TrimSpace(evt.Symbol))
	if !a.symbols[evt.Symbol] {
		return
	}
	if !validEvent(evt) {
		log.Printf("telegram: invalid price event for %s dropped", evt.Symbol)
		return
	}
	if a.markSeen(evt.EventID) {
		return // duplicate delivery, one message only
	}
	a.rateWait(ctx)
	if err := a.bot.SendMessage(ctx, formatMessage(evt)); err != nil {
		log.Printf("telegram: send message: %v", err)
		return
	}
	log.Printf("telegram: sent %s price update (%v %s, %s)", evt.Symbol, evt.Price, evt.Currency, evt.Direction)
}
