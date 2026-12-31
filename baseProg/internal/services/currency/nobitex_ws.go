package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// nobitexWSAgent is a second Iranian crypto source, alongside
// Wallex/Tabdeal. Nobitex's public feed is Centrifugo (not raw WebSocket
// JSON like the others), verified against a live connection test (a
// captured real BTCIRT push, not just the docs):
//
//  1. connect: wss://ws.nobitex.ir/connection/websocket
//  2. send {"connect":{},"id":1}, read the connect reply
//  3. for each symbol, send {"id":N,"subscribe":{"channel":"public:orderbook-BTCIRT"}}
//     ("public:" channels need no auth token, unlike "private:" ones)
//  4. the server pushes {"push":{"channel":"...","pub":{"data":{"asks":
//     [...],"bids":[...],"lastTradePrice":"...","lastUpdate":...}}}} on
//     every orderbook change — pub.data is a nested JSON object, not a
//     double-encoded string (an earlier version of this file assumed the
//     latter from the docs alone and would have failed to parse a single
//     real message; corrected after capturing one live).
//  5. the server sends a bare "{}" ping periodically; a client that
//     doesn't reply "{}" within 25s gets disconnected
//
// handleMessage is deliberately shape-driven rather than trying to
// consume exactly one ack per subscribe in lockstep: pings, connect
// replies, subscribe acks, and price pushes are told apart by what they
// unmarshal into, not by careful message-count bookkeeping — simpler and
// more robust against messages arriving in a slightly different order
// than expected.
type nobitexWSAgent struct {
	url      string
	symbols  []string // e.g. ["BTCIRT", "ETHIRT"] — Nobitex's own market symbol naming
	store    *Store
	publish  Publisher
	interval time.Duration
	health   *healthTracker
	quality  qualityConfig
}

func (a *nobitexWSAgent) Name() string            { return "nobitex-ws" }
func (a *nobitexWSAgent) Interval() time.Duration { return a.interval }

func (a *nobitexWSAgent) Run(ctx context.Context) (err error) {
	if len(a.symbols) == 0 {
		return nil
	}
	start := time.Now()
	defer func() {
		if err != nil && ctx.Err() == nil {
			a.health.record(ctx, "nobitex", false, time.Since(start), err.Error())
		}
	}()

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, a.url, nil)
	if err != nil {
		return fmt.Errorf("nobitex-ws: dial: %w", err)
	}
	defer conn.Close()
	guardWSConn(conn)

	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-stopWatch:
		}
	}()

	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"connect":{},"id":1}`)); err != nil {
		return fmt.Errorf("nobitex-ws: connect: %w", err)
	}
	if _, _, err := readWSMessage(conn); err != nil { // connect reply
		return fmt.Errorf("nobitex-ws: connect reply: %w", err)
	}

	for i, sym := range a.symbols {
		sub, err := json.Marshal(map[string]any{
			"id": i + 2,
			"subscribe": map[string]string{
				"channel": "public:orderbook-" + strings.ToUpper(sym),
			},
		})
		if err != nil {
			return fmt.Errorf("nobitex-ws: build subscribe: %w", err)
		}
		if err := conn.WriteMessage(websocket.TextMessage, sub); err != nil {
			return fmt.Errorf("nobitex-ws: subscribe %s: %w", sym, err)
		}
	}

	a.health.record(ctx, "nobitex", true, time.Since(start), "")
	log.Printf("nobitex-ws: connected, subscribed to %d symbols", len(a.symbols))

	for {
		_, raw, err := readWSMessage(conn)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("nobitex-ws: read: %w", err)
		}
		if strings.TrimSpace(string(raw)) == "{}" { // Centrifugo ping — must pong within 25s or the server disconnects
			if err := conn.WriteMessage(websocket.TextMessage, []byte("{}")); err != nil {
				return fmt.Errorf("nobitex-ws: pong: %w", err)
			}
			continue
		}
		a.handleMessage(ctx, raw)
	}
}

type nobitexPushEnvelope struct {
	Push struct {
		Channel string `json:"channel"`
		Pub     struct {
			Data json.RawMessage `json:"data"` // a nested object, not a JSON-encoded string — see the package doc comment above
		} `json:"pub"`
	} `json:"push"`
}

type nobitexOrderbookData struct {
	LastTradePrice string `json:"lastTradePrice"`
}

func (a *nobitexWSAgent) handleMessage(ctx context.Context, raw []byte) {
	var env nobitexPushEnvelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Push.Channel == "" || len(env.Push.Pub.Data) == 0 {
		return // connect reply, subscribe ack, or an unrecognized frame
	}
	const prefix = "public:orderbook-"
	if !strings.HasPrefix(env.Push.Channel, prefix) {
		return
	}
	symbol := strings.TrimPrefix(env.Push.Channel, prefix)
	if !isSubscribed(subscribedSet(a.symbols), symbol) || iranianPairCurrency(symbol) == "" {
		return
	}

	var ob nobitexOrderbookData
	if err := json.Unmarshal(env.Push.Pub.Data, &ob); err != nil {
		return
	}
	price, err := strconv.ParseFloat(ob.LastTradePrice, 64)
	if err != nil || price == 0 {
		return
	}
	// Nobitex's own market symbol naming says "IRT" (e.g. "BTCIRT"), but
	// the raw lastTradePrice it sends is actually Rial-scaled, not
	// Toman-scaled — verified with a live cross-check, not assumed
	// either way: a captured real BTCIRT push (182,800,000,000) landed
	// within 0.2% of tgju's simultaneously-fetched crypto-bitcoin-irr
	// (183,133,941,000, tgju's own confirmed-Rial key for the same
	// asset), and dividing Nobitex's raw value by 10 produces a
	// USD/Toman rate (~236,365) matching tgju's live price_dollar_rl/10
	// (~235,975) to within 0.2% too. Divide by 10 so this source's
	// Currency:"IRT" tag is actually true.
	unit := iranianPairCurrency(symbol)
	if unit == "IRT" {
		price = price / 10 // raw Rial -> Toman, IRT pairs only
	}
	key := nobitexKey(symbol)
	next := map[string]Quote{key: {
		Key:       key,
		Price:     price,
		UpdatedAt: time.Now().Format("2006-01-02 15:04:05"),
		Currency:  unit,
	}}
	next = applyQuality(ctx, a.store, "nobitex", next, a.quality)
	changed, err := a.store.UpsertAll(ctx, next)
	if err != nil {
		a.health.record(ctx, "nobitex", false, noLatency, err.Error())
		log.Printf("nobitex-ws: store: %v", err)
		return
	}
	a.health.record(ctx, "nobitex", true, noLatency, "")
	publishChanged(a.publish, changed)
	publishQuoteUpdatedV1(a.publish, changed)
}

func nobitexKey(symbol string) string {
	return "nobitex_" + strings.ToLower(symbol)
}
