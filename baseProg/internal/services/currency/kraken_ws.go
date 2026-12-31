package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// krakenWSAgent is the other "foreign" (international, USD-denominated)
// source, alongside Binance. Verified against Kraken's own WebSocket v2
// docs and a live connection test: one connection, one JSON subscribe
// message covering every configured symbol (Kraken's own "BASE/QUOTE"
// naming, e.g. "BTC/USD") — unlike Binance's combined-stream URL, Kraken
// takes the symbol list in a post-connect message:
//
//	{"method":"subscribe","params":{"channel":"ticker","symbol":["BTC/USD","ETH/USD"]}}
//
// The server replies with one "snapshot" message per symbol, then
// "update" messages on every trade — both carry the same
// `{"channel":"ticker","data":[{"symbol":"BTC/USD","last":<price>,...}]}`
// shape, so this agent doesn't need to distinguish them, just read
// `data[].last`. Kraken's own heartbeat is a distinct
// `{"channel":"heartbeat"}` message, not a WS-protocol ping — silently
// ignored here since it carries no symbol/price and the type switch
// below only acts on `"channel":"ticker"`.
type krakenWSAgent struct {
	url      string
	symbols  []string // e.g. ["BTC/USD", "ETH/USD"] — Kraken's own "BASE/QUOTE" naming
	store    *Store
	publish  Publisher
	interval time.Duration
	health   *healthTracker
	quality  qualityConfig
}

func (a *krakenWSAgent) Name() string            { return "kraken-ws" }
func (a *krakenWSAgent) Interval() time.Duration { return a.interval }

func (a *krakenWSAgent) Run(ctx context.Context) (err error) {
	if len(a.symbols) == 0 {
		return nil
	}
	start := time.Now()
	defer func() {
		if err != nil && ctx.Err() == nil {
			a.health.record(ctx, "kraken", false, time.Since(start), err.Error())
		}
	}()

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, a.url, nil)
	if err != nil {
		return fmt.Errorf("kraken-ws: dial: %w", err)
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

	sub, err := json.Marshal(map[string]any{
		"method": "subscribe",
		"params": map[string]any{
			"channel": "ticker",
			"symbol":  a.symbols,
		},
	})
	if err != nil {
		return fmt.Errorf("kraken-ws: build subscribe: %w", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, sub); err != nil {
		return fmt.Errorf("kraken-ws: subscribe: %w", err)
	}

	a.health.record(ctx, "kraken", true, time.Since(start), "")
	log.Printf("kraken-ws: connected, subscribed to %d symbols", len(a.symbols))

	for {
		_, raw, err := readWSMessage(conn)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("kraken-ws: read: %w", err)
		}
		a.handleMessage(ctx, raw)
	}
}

type krakenTickerMessage struct {
	Channel string `json:"channel"`
	Data    []struct {
		Symbol string  `json:"symbol"`
		Last   float64 `json:"last"`
	} `json:"data"`
}

func (a *krakenWSAgent) handleMessage(ctx context.Context, raw []byte) {
	var msg krakenTickerMessage
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Channel != "ticker" {
		return // subscribe ack, heartbeat, or an unrecognized frame
	}
	next := make(map[string]Quote, len(msg.Data))
	allowed := subscribedSet(a.symbols)
	for _, d := range msg.Data {
		if d.Symbol == "" || d.Last == 0 || !isSubscribed(allowed, d.Symbol) || krakenCurrencyForSymbol(d.Symbol) == "" {
			continue
		}
		key := krakenKey(d.Symbol)
		next[key] = Quote{
			Key:       key,
			Price:     d.Last,
			UpdatedAt: time.Now().Format("2006-01-02 15:04:05"),
			Currency:  krakenCurrencyForSymbol(d.Symbol),
		}
	}
	if len(next) == 0 {
		return
	}
	next = applyQuality(ctx, a.store, "kraken", next, a.quality)
	changed, err := a.store.UpsertAll(ctx, next)
	if err != nil {
		a.health.record(ctx, "kraken", false, noLatency, err.Error())
		log.Printf("kraken-ws: store: %v", err)
		return
	}
	a.health.record(ctx, "kraken", true, noLatency, "")
	publishChanged(a.publish, changed)
	publishQuoteUpdatedV1(a.publish, changed)
}

// krakenKey turns "BTC/USD" into "kraken_btcusd".
func krakenKey(symbol string) string {
	return "kraken_" + strings.ToLower(strings.ReplaceAll(symbol, "/", ""))
}
