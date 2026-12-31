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

// binanceWSAgent is the "foreign" (international, USD-denominated)
// counterpart to Wallex/Tabdeal's Iranian, IRT-denominated feeds —
// verified against Binance's own docs and a live connection test from
// this platform's network: api.binance.com itself isn't reachable, but
// the market-data-only mirror is, both for REST and this WebSocket.
//
// Binance's "combined stream" mode puts every symbol directly in the
// connection URL (one dial, no subscribe message needed) — simpler than
// Wallex's Socket.IO handshake or Tabdeal's post-connect SUBSCRIBE:
//
//	wss://data-stream.binance.vision/stream?streams=btcusdt@miniTicker/ethusdt@miniTicker
//
// Each miniTicker push is `{"stream":"<symbol>@miniTicker","data":{"s":"BTCUSDT","c":"<close price>",...}}`
// — "c" (close) is the best available "current price" from this stream
// (Binance's docs: 24hr rolling mini-ticker, updated every 1000ms).
// USDT-quoted pairs are treated as USD-native, the same convention
// tgju's crypto entries and this repo's own Currency field already use.
//
// The WebSocket protocol-level ping Binance sends every 20s needs no
// handling here — gorilla/websocket auto-responds to PING frames with
// PONG unless a custom handler is installed, which none of this
// service's WS agents install (Tabdeal's agent relies on the same
// default).
type binanceWSAgent struct {
	url      string
	symbols  []string // e.g. ["btcusdt", "ethusdt"] — Binance's own lowercase stream naming
	store    *Store
	publish  Publisher
	interval time.Duration
	health   *healthTracker
	quality  qualityConfig

	// allMarket subscribes to every symbol Binance lists at once, instead
	// of naming them individually.
	//
	// The per-symbol form puts each stream in the dial URL, which is fine
	// for the handful of pairs this service used to curate and impossible
	// for the thousands it now catalogs — Binance caps a combined stream
	// and a URL has its own limits. !miniTicker@arr is the endpoint built
	// for exactly this: one subscription, one array per second, every
	// symbol in it.
	//
	// It matters more than convenience. These coins were priced by an
	// hourly poll, so their charts had nothing to draw and their prices
	// were up to an hour stale; a live feed fixes both at once.
	allMarket bool
}

// streams is what goes in the dial URL.
func (a *binanceWSAgent) streams() []string {
	if a.allMarket {
		return []string{"!miniTicker@arr"}
	}
	out := make([]string, len(a.symbols))
	for i, sym := range a.symbols {
		out[i] = strings.ToLower(sym) + "@miniTicker"
	}
	return out
}

func (a *binanceWSAgent) Name() string            { return "binance-ws" }
func (a *binanceWSAgent) Interval() time.Duration { return a.interval }

// See wallexWSAgent.Run's doc comment — same one-deferred-record-on-
// failure (skipped on a clean ctx-cancelled shutdown) shape.
func (a *binanceWSAgent) Run(ctx context.Context) (err error) {
	if len(a.symbols) == 0 && !a.allMarket {
		return nil
	}
	start := time.Now()
	defer func() {
		if err != nil && ctx.Err() == nil {
			a.health.record(ctx, "binance", false, time.Since(start), err.Error())
		}
	}()

	dialURL := a.url + "/stream?streams=" + strings.Join(a.streams(), "/")

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, dialURL, nil)
	if err != nil {
		return fmt.Errorf("binance-ws: dial: %w", err)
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

	a.health.record(ctx, "binance", true, time.Since(start), "")
	if a.allMarket {
		log.Printf("binance-ws: connected to the all-market ticker stream")
	} else {
		log.Printf("binance-ws: connected, subscribed to %d symbols", len(a.symbols))
	}

	for {
		_, raw, err := readWSMessage(conn)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("binance-ws: read: %w", err)
		}
		a.handleMessage(ctx, raw)
	}
}

type binanceMiniTicker struct {
	Symbol string `json:"s"`
	Close  string `json:"c"`
}

// binanceMiniTickerEvent covers both shapes this agent can receive: a
// single ticker (per-symbol streams) and an array of them (the all-market
// stream). Data is left raw so one decode can serve both rather than the
// caller having to know which mode it is in.
type binanceMiniTickerEvent struct {
	Stream string          `json:"stream"`
	Data   json.RawMessage `json:"data"`
}

// tickers unpacks Data whichever way it arrived.
func (e binanceMiniTickerEvent) tickers() []binanceMiniTicker {
	if len(e.Data) == 0 {
		return nil
	}
	if e.Data[0] == '[' {
		var many []binanceMiniTicker
		if err := json.Unmarshal(e.Data, &many); err != nil {
			return nil
		}
		return many
	}
	var one binanceMiniTicker
	if err := json.Unmarshal(e.Data, &one); err != nil {
		return nil
	}
	return []binanceMiniTicker{one}
}

func (a *binanceWSAgent) handleMessage(ctx context.Context, raw []byte) {
	var ev binanceMiniTickerEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		return
	}
	tickers := ev.tickers()
	if len(tickers) == 0 || len(tickers) > maxUpstreamTickers {
		return
	}
	allowed := subscribedSet(a.symbols)
	// One store write per push, not one per symbol: the all-market stream
	// carries a couple of thousand tickers every second, and upserting
	// them individually would be that many Redis round trips a second for
	// a batch the store is built to take whole.
	now := time.Now().Format("2006-01-02 15:04:05")
	next := make(map[string]Quote, len(tickers))
	for _, t := range tickers {
		if t.Symbol == "" || !validUpstreamSymbol(t.Symbol) || (!a.allMarket && !isSubscribed(allowed, t.Symbol)) {
			continue
		}
		price, err := strconv.ParseFloat(t.Close, 64)
		if err != nil || price == 0 {
			continue
		}
		key := binanceKey(t.Symbol)
		next[key] = Quote{
			Key:       key,
			Price:     price,
			UpdatedAt: now,
			Currency:  binanceCurrencyForSymbol(t.Symbol),
		}
	}
	if len(next) == 0 {
		return
	}
	next = applyQuality(ctx, a.store, "binance", next, a.quality)
	changed, err := a.store.UpsertAll(ctx, next)
	if err != nil {
		a.health.record(ctx, "binance", false, noLatency, err.Error())
		log.Printf("binance-ws: store: %v", err)
		return
	}
	a.health.record(ctx, "binance", true, noLatency, "")
	publishChanged(a.publish, changed)
	publishQuoteUpdatedV1(a.publish, changed)
}

func binanceKey(symbol string) string {
	return "binance_" + strings.ToLower(symbol)
}

// binanceUSDTFiatPairs is every Binance market where USDT is the BASE
// asset (quoted directly in a fiat currency) — the mirror image of every
// other configured pair, where USDT is the QUOTE asset a coin is priced
// in. Verified live against Binance's own exchangeInfo (status TRADING,
// fetched from this platform's production server since api.binance.com
// isn't reachable from every network) before wiring any of this in, not
// guessed from a naming pattern: an 8-character symbol like "usdtzar"
// could otherwise be misparsed. Maps the raw Binance symbol (lowercase)
// to the ISO-4217 code its OWN price is actually quoted in — e.g.
// "usdttry" 's Close is how many TRY equal 1 USDT, not how many USD equal
// 1 unit of something, the way every "<COIN>USDT" pair's Close is. See
// fiat_rate_agent.go for how each of these gets inverted into an actual
// USD-per-<fiat> figure that fiat's own catalog symbol can use.
var binanceUSDTFiatPairs = map[string]string{
	"usdtaed": "AED",
	"usdtars": "ARS",
	"usdtbrl": "BRL",
	"usdtcop": "COP",
	"usdtidr": "IDR",
	"usdtkzt": "KZT",
	"usdtmxn": "MXN",
	"usdttry": "TRY",
	"usdtuah": "UAH",
	"usdtzar": "ZAR",
}

// binanceCurrencyForSymbol reports what unit Price is actually in.
func binanceCurrencyForSymbol(symbol string) string {
	if fiat, ok := binanceUSDTFiatPairs[strings.ToLower(symbol)]; ok {
		return fiat
	}
	// Only USDT-quoted pairs are USD here; BTCETH and friends are
	// unknown-unit, never mislabeled USD (B2-P1-02).
	if strings.HasSuffix(strings.ToUpper(symbol), "USDT") {
		return "USD"
	}
	return ""
}
