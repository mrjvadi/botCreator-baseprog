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

// tabdealWSAgent keeps a persistent connection to Tabdeal's spot-market
// WebSocket open and updates the store as order book changes stream in,
// instead of polling REST every fetch cycle.
//
// Verified against the live server and against Tabdeal's own docs: the
// spot market websocket (wss://api1.tabdeal.org/stream/) only offers a
// per-symbol order-book stream ("<symbol>@depth@2000ms", pushed every 2s)
// — there is no all-market feed and no trade stream for spot symbols
// (Tabdeal's docs explicitly compare this to their separate margin/
// leverage websocket, which does have a real-time trade broadcast, but
// for a different market — margin pairs like "BTC_USDT" underscore-
// formatted, not our spot "btcirt"/"usdtirt" pairs). Tabdeal's own docs
// recommend batching under ~50 symbols into a single connection, which
// covers our whole configured list, so one SUBSCRIBE with every symbol
// replaces what used to be N separate REST polls per cycle.
//
// Without a trade feed, Price is the mid of best bid/ask rather than the
// last traded price the old REST client reported — the best available
// proxy given what the spot feed actually provides.
type tabdealWSAgent struct {
	url      string
	symbols  []string // e.g. ["BTCIRT", "ETHIRT", ...]
	store    *Store
	publish  Publisher
	interval time.Duration // reconnect delay if the connection drops
	health   *healthTracker
	quality  qualityConfig
}

func (a *tabdealWSAgent) Name() string            { return "tabdeal-ws" }
func (a *tabdealWSAgent) Interval() time.Duration { return a.interval }

// See wallexWSAgent.Run's doc comment — same one-deferred-record-on-
// failure (skipped on a clean ctx-cancelled shutdown), one-explicit-
// record-on-subscribe-success shape.
func (a *tabdealWSAgent) Run(ctx context.Context) (err error) {
	if len(a.symbols) == 0 {
		return nil // nothing configured to subscribe to
	}
	start := time.Now()
	defer func() {
		if err != nil && ctx.Err() == nil {
			a.health.record(ctx, "tabdeal", false, time.Since(start), err.Error())
		}
	}()

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, a.url, nil)
	if err != nil {
		return fmt.Errorf("tabdeal-ws: dial: %w", err)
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

	params := make([]string, len(a.symbols))
	for i, sym := range a.symbols {
		params[i] = strings.ToLower(sym) + "@depth@2000ms"
	}
	sub, err := json.Marshal(map[string]any{
		"method": "SUBSCRIBE",
		"params": params,
		"id":     1,
	})
	if err != nil {
		return fmt.Errorf("tabdeal-ws: build subscribe: %w", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, sub); err != nil {
		return fmt.Errorf("tabdeal-ws: subscribe: %w", err)
	}

	// Subscribe ack: {"result":null,"id":1}
	if _, _, err := readWSMessage(conn); err != nil {
		return fmt.Errorf("tabdeal-ws: subscribe ack: %w", err)
	}
	a.health.record(ctx, "tabdeal", true, time.Since(start), "")
	log.Printf("tabdeal-ws: connected, subscribed to %d symbols", len(a.symbols))

	for {
		_, raw, err := readWSMessage(conn)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("tabdeal-ws: read: %w", err)
		}
		a.handleMessage(ctx, raw)
	}
}

type tabdealDepthEvent struct {
	Stream string `json:"stream"`
	Data   struct {
		Symbol string      `json:"s"`
		Bids   [][2]string `json:"b"`
		Asks   [][2]string `json:"a"`
	} `json:"data"`
}

func (a *tabdealWSAgent) handleMessage(ctx context.Context, raw []byte) {
	var ev tabdealDepthEvent
	if err := json.Unmarshal(raw, &ev); err != nil || ev.Data.Symbol == "" {
		return // subscribe ack or an unrecognized frame
	}
	if !isSubscribed(subscribedSet(a.symbols), ev.Data.Symbol) || iranianPairCurrency(ev.Data.Symbol) == "" {
		return // unsubscribed or unknown-unit symbol is dropped, never stored (B2-P1-04)
	}
	var bid, ask float64
	if len(ev.Data.Bids) > 0 {
		bid, _ = strconv.ParseFloat(ev.Data.Bids[0][0], 64)
	}
	if len(ev.Data.Asks) > 0 {
		ask, _ = strconv.ParseFloat(ev.Data.Asks[0][0], 64)
	}
	if bid == 0 && ask == 0 {
		return
	}
	price := bid
	switch {
	case bid > 0 && ask > 0:
		price = (bid + ask) / 2
	case ask > 0:
		price = ask
	}
	key := tabdealKey(ev.Data.Symbol)
	next := map[string]Quote{key: {
		Key:       key,
		Price:     price,
		High:      ask,
		Low:       bid,
		UpdatedAt: time.Now().Format("2006-01-02 15:04:05"),
		Currency:  iranianPairCurrency(ev.Data.Symbol), // IRT pairs Toman, USDT pairs USD — from the pair
	}}
	next = applyQuality(ctx, a.store, "tabdeal", next, a.quality)
	changed, err := a.store.UpsertAll(ctx, next)
	if err != nil {
		a.health.record(ctx, "tabdeal", false, noLatency, err.Error())
		log.Printf("tabdeal-ws: store: %v", err)
		return
	}
	a.health.record(ctx, "tabdeal", true, noLatency, "")
	publishChanged(a.publish, changed)
	publishQuoteUpdatedV1(a.publish, changed)
}

func tabdealKey(symbol string) string {
	return "tabdeal_" + strings.ToLower(symbol)
}
