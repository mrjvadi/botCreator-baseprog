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

// wallexWSAgent keeps a persistent connection to Wallex open and updates
// the store the instant a price changes, instead of polling GET
// /v1/markets on an interval. Wallex's public feed uses Socket.IO
// (Engine.IO v4) over WebSocket, not a raw WebSocket — verified against
// the live server:
//
//  1. connect to wss://.../socket.io/?EIO=4&transport=websocket
//  2. read the "0{...}" open packet
//  3. send "40" to join the default namespace, read the "40{...}" ack
//  4. send `42["subscribe",{"channel":"all@price"}]`
//  5. the server then streams one `42["Broadcaster","all@price",{...}]`
//     packet per price change, for every market, for as long as the
//     connection stays open — a single subscribe covers all symbols.
//
// The feed only carries symbol/price/24h change, not high/low — that's a
// real gap versus the old REST snapshot, accepted in exchange for
// instant, always-on updates instead of once-a-minute polling.
type wallexWSAgent struct {
	url      string
	store    *Store
	publish  Publisher
	interval time.Duration // reconnect delay if the connection drops
	health   *healthTracker
	quality  qualityConfig
}

func (a *wallexWSAgent) Name() string            { return "wallex-ws" }
func (a *wallexWSAgent) Interval() time.Duration { return a.interval }

// Run connects, subscribes, and blocks reading price updates until ctx is
// cancelled or the connection drops. On a drop it returns an error; the
// Scheduler calls Run again after Interval() — the existing agent/
// scheduler design already gives us "always on with reconnect" for free.
// Run records health once per invocation: a failure at any step up to
// and including subscribing is recorded via the deferred check below
// (single call site instead of repeating a.health.record at every
// return) — except when ctx was already cancelled, which means this is a
// clean shutdown/restart, not a provider failure, mirroring the read
// loop's own ctx.Err() check a few lines below. A successful subscribe
// records one success immediately (connection is up), and handleEvent
// records one success per successfully parsed message after that —
// keeping last_activity fresh for as long as the connection keeps
// producing usable data, not just at connect time.
func (a *wallexWSAgent) Run(ctx context.Context) (err error) {
	start := time.Now()
	defer func() {
		if err != nil && ctx.Err() == nil {
			a.health.record(ctx, "wallex", false, time.Since(start), err.Error())
		}
	}()

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, a.url, nil)
	if err != nil {
		return fmt.Errorf("wallex-ws: dial: %w", err)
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

	if _, _, err := readWSMessage(conn); err != nil { // "0{...}" open packet
		return fmt.Errorf("wallex-ws: open packet: %w", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, []byte("40")); err != nil {
		return fmt.Errorf("wallex-ws: connect: %w", err)
	}
	if _, _, err := readWSMessage(conn); err != nil { // "40{...}" connect ack
		return fmt.Errorf("wallex-ws: connect ack: %w", err)
	}
	sub := `42["subscribe",{"channel":"all@price"}]`
	if err := conn.WriteMessage(websocket.TextMessage, []byte(sub)); err != nil {
		return fmt.Errorf("wallex-ws: subscribe: %w", err)
	}
	a.health.record(ctx, "wallex", true, time.Since(start), "")
	log.Printf("wallex-ws: connected, subscribed to all@price")

	for {
		_, raw, err := readWSMessage(conn)
		if err != nil {
			if ctx.Err() != nil {
				return nil // clean shutdown, not a failure
			}
			return fmt.Errorf("wallex-ws: read: %w", err)
		}
		msg := string(raw)
		switch {
		case msg == "2": // Engine.IO ping — must pong within pingTimeout or the server drops us
			if err := conn.WriteMessage(websocket.TextMessage, []byte("3")); err != nil {
				return fmt.Errorf("wallex-ws: pong: %w", err)
			}
		case strings.HasPrefix(msg, "42"):
			a.handleEvent(ctx, msg[2:])
		}
	}
}

type wallexWSPrice struct {
	Symbol    string  `json:"symbol"`
	Price     string  `json:"price"`
	Change24h float64 `json:"24h_ch"`
}

// handleEvent parses one `["Broadcaster","all@price",{...}]` array and, if
// it's a usable price update, merges it into the store and publishes the
// change — the same upsert-then-publish shape every other agent in this
// service uses, just triggered per message instead of per cycle. Redis
// errors are logged, not returned — a single dropped update shouldn't
// tear down the whole WebSocket connection.
func (a *wallexWSAgent) handleEvent(ctx context.Context, jsonArray string) {
	var args []json.RawMessage
	if err := json.Unmarshal([]byte(jsonArray), &args); err != nil || len(args) < 3 {
		return
	}
	var event string
	if err := json.Unmarshal(args[0], &event); err != nil || event != "Broadcaster" {
		return
	}
	var p wallexWSPrice
	if err := json.Unmarshal(args[2], &p); err != nil {
		return
	}
	price, err := strconv.ParseFloat(p.Price, 64)
	if err != nil || price == 0 {
		return
	}
	var direction string
	switch {
	case p.Change24h > 0:
		direction = "high"
	case p.Change24h < 0:
		direction = "low"
	}
	if !validUpstreamSymbol(p.Symbol) || iranianPairCurrency(p.Symbol) == "" {
		return // unknown unit or malformed symbol: never mislabel IRT (B2-P1-02/04)
	}
	key := wallexKey(p.Symbol)
	next := map[string]Quote{key: {
		Key:       key,
		Price:     price,
		ChangePct: p.Change24h,
		Direction: direction,
		UpdatedAt: time.Now().Format("2006-01-02 15:04:05"),
		Currency:  iranianPairCurrency(p.Symbol), // TMN pairs Toman, USDT pairs USD — from the pair, not assumed
	}}
	next = applyQuality(ctx, a.store, "wallex", next, a.quality)
	changed, err := a.store.UpsertAll(ctx, next)
	if err != nil {
		a.health.record(ctx, "wallex", false, noLatency, err.Error())
		log.Printf("wallex-ws: store: %v", err)
		return
	}
	a.health.record(ctx, "wallex", true, noLatency, "")
	publishChanged(a.publish, changed)
	publishQuoteUpdatedV1(a.publish, changed)
}

func wallexKey(symbol string) string {
	return "wallex_" + strings.ToLower(symbol)
}
