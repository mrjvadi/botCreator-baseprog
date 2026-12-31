package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// biquoteWSAgent is this service's source for the instruments nobody else
// here carries: crude oil, the industrial metals, natural gas — the
// commodity half of config/market-symbols.yaml, which until now was
// priced by scraping tgju and therefore quoted in Toman by a site that
// never said what unit it meant.
//
// biquote.io publishes the same instruments in dollars, from an MT5 feed,
// with no API key and no account. Two things about it had to be checked
// rather than assumed, both verified live from this platform's network
// before any of this was wired in:
//
//   - The oil symbols are UKOIL (Brent) and USOIL (WTI). The obvious
//     names — BRENT, WTI — exist too, and are NYSE *equities*: oil
//     companies, not oil. Twelve Data has exactly the same trap with
//     exactly the same tickers, which is how it was noticed.
//   - Subscribing seeds. The hub answers a Subscribe with the last known
//     tick for every symbol in it, so a connection made while the market
//     is closed still yields prices; it does not sit silent until the
//     next trade. That is what makes a WebSocket usable here at all —
//     commodities trade on an exchange calendar, unlike crypto.
//
// The transport is SignalR, not a plain WebSocket, which is why this
// agent has a handshake the others don't:
//
//	POST <hub>/negotiate?negotiateVersion=1   -> {"connectionToken": "..."}
//	dial wss://<hub>?id=<connectionToken>
//	send {"protocol":"json","version":1}<RS>  -> {}<RS>
//	send {"type":1,"target":"Subscribe","arguments":[["UKOIL",...]]}<RS>
//	recv {"type":1,"target":"ReceiveTick","arguments":[{...}]}<RS>
//
// where <RS> is the 0x1e record separator SignalR terminates every frame
// with — and a single WebSocket message may carry several frames, so the
// read loop splits before decoding.
type biquoteWSAgent struct {
	hubURL   string   // e.g. "https://biquote.io/hubs/tick" — the HTTP form; negotiate needs it
	symbols  []string // biquote's own naming, e.g. ["UKOIL", "XAUUSD"]
	store    *Store
	publish  Publisher
	interval time.Duration
	health   *healthTracker
	quality  qualityConfig

	// http is the client the negotiate POST uses. Nil means a default one
	// with the dial timeout below — tests inject their own.
	http *http.Client

	// mu guards latest, which holds the most recent quote per key so the
	// reassert loop below can write them again. It outlives any one
	// connection: the agent is built once and Run is called again after
	// every disconnect.
	mu     sync.Mutex
	latest map[string]Quote
}

func (a *biquoteWSAgent) Name() string            { return "biquote-ws" }
func (a *biquoteWSAgent) Interval() time.Duration { return a.interval }

// biquoteRecordSeparator terminates every SignalR frame.
const biquoteRecordSeparator = '\x1e'

// biquoteKeepAlive is how often this client pings. SignalR's default
// server timeout is 30s; the reference clients ping at 15s and that is
// what this matches. The server's own pings (type 6) arrive independently
// and are simply dropped — receiving one is not something to answer, it
// is the server proving it's alive.
const biquoteKeepAlive = 15 * time.Second

// biquoteReassertInterval is how often the last known quote for every
// subscribed symbol is written to the store again.
//
// This is not a workaround for a lossy feed — it repairs a location. An
// unclaimed raw key lives under its own name in the store; the moment a
// catalog symbol claims it, the store starts looking for it inside that
// symbol's own hash instead, and the value written before the claim is
// left where nothing reads it. A live market hides this, because the next
// tick lands in the new place within seconds. Commodities have an exchange
// calendar: subscribe on a Friday evening, catalog the symbol a second
// later, and the correct value sits orphaned until Monday while the symbol
// serves its fallback source. Writing the last tick again on a timer
// closes that window whenever it opens, in either direction.
//
// It costs one round trip a minute and invents nothing: the store's upsert
// writes unconditionally but only reports a price that actually moved, so
// a re-asserted quote publishes no event and records no history point.
//
// This interval is also biquote's floor activity cadence, and the health
// tracker judges a source stale at three times the interval its registry
// entry declares — so config/currency-providers.yaml sets biquote's
// reconnect_delay to match this value. Leave the two in step: with the
// registry's usual 5s for a websocket source, a closed market made this
// provider look stale 45 seconds out of every 60, and priority
// aggregation quietly fell back to the very source it was meant to
// replace.
const biquoteReassertInterval = time.Minute

func (a *biquoteWSAgent) Run(ctx context.Context) (err error) {
	if len(a.symbols) == 0 || a.hubURL == "" {
		return nil
	}
	start := time.Now()
	defer func() {
		if err != nil && ctx.Err() == nil {
			a.health.record(ctx, "biquote", false, time.Since(start), err.Error())
		}
	}()

	token, err := a.negotiate(ctx)
	if err != nil {
		return err
	}

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, biquoteSocketURL(a.hubURL, token), nil)
	if err != nil {
		return fmt.Errorf("biquote-ws: dial: %w", err)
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

	// One mutex around every write: the keep-alive goroutine below and
	// this goroutine both write, and gorilla/websocket permits exactly one
	// concurrent writer.
	var writeMu sync.Mutex
	send := func(v any) error {
		payload, err := json.Marshal(v)
		if err != nil {
			return err
		}
		payload = append(payload, biquoteRecordSeparator)
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteMessage(websocket.TextMessage, payload)
	}

	if err := send(map[string]any{"protocol": "json", "version": 1}); err != nil {
		return fmt.Errorf("biquote-ws: handshake: %w", err)
	}
	// The handshake reply is `{}` on success and `{"error":"..."}` on
	// failure — worth reading rather than assuming, because a rejected
	// handshake otherwise looks like a feed that simply never ticks.
	if _, raw, err := readWSMessage(conn); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("biquote-ws: handshake reply: %w", err)
	} else if msg := biquoteHandshakeError(raw); msg != "" {
		return fmt.Errorf("biquote-ws: handshake rejected: %s", msg)
	}

	if err := send(map[string]any{
		"type":      1,
		"target":    "Subscribe",
		"arguments": []any{a.symbols},
	}); err != nil {
		return fmt.Errorf("biquote-ws: subscribe: %w", err)
	}

	go func() {
		ticker := time.NewTicker(biquoteKeepAlive)
		defer ticker.Stop()
		for {
			select {
			case <-stopWatch:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := send(map[string]any{"type": 6}); err != nil {
					return // the read loop below reports the real failure
				}
			}
		}
	}()

	go a.reassert(ctx, stopWatch)

	a.health.record(ctx, "biquote", true, time.Since(start), "")
	log.Printf("biquote-ws: connected, subscribed to %d symbols", len(a.symbols))

	for {
		_, raw, err := readWSMessage(conn)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("biquote-ws: read: %w", err)
		}
		a.handleMessage(ctx, raw)
	}
}

// negotiate performs SignalR's pre-flight POST. The connection token it
// returns goes in the WebSocket URL's `id` parameter; dialing without one
// is refused.
func (a *biquoteWSAgent) negotiate(ctx context.Context) (string, error) {
	client := a.http
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	url := strings.TrimSuffix(a.hubURL, "/") + "/negotiate?negotiateVersion=1"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return "", fmt.Errorf("biquote-ws: negotiate request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("biquote-ws: negotiate: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("biquote-ws: negotiate: unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return "", fmt.Errorf("biquote-ws: negotiate body: %w", err)
	}
	var out struct {
		ConnectionToken string `json:"connectionToken"`
		Error           string `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("biquote-ws: negotiate decode: %w", err)
	}
	if out.Error != "" {
		return "", fmt.Errorf("biquote-ws: negotiate refused: %s", out.Error)
	}
	if out.ConnectionToken == "" {
		return "", fmt.Errorf("biquote-ws: negotiate returned no connection token")
	}
	return out.ConnectionToken, nil
}

// biquoteSocketURL turns the hub's HTTP address into the WebSocket one the
// negotiated token belongs to.
func biquoteSocketURL(hubURL, token string) string {
	socket := strings.TrimSuffix(hubURL, "/")
	switch {
	case strings.HasPrefix(socket, "https://"):
		socket = "wss://" + strings.TrimPrefix(socket, "https://")
	case strings.HasPrefix(socket, "http://"):
		socket = "ws://" + strings.TrimPrefix(socket, "http://")
	}
	// Escaped: the token is a credential-shaped value in a URL, and an
	// unescaped one could also break out of the id parameter.
	return socket + "?id=" + url.QueryEscape(token)
}

// biquoteHandshakeError reports the reason a handshake was rejected, or ""
// when it was accepted.
func biquoteHandshakeError(raw []byte) string {
	for _, frame := range biquoteFrames(raw) {
		var out struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(frame, &out); err == nil {
			return out.Error
		}
	}
	return ""
}

// biquoteFrames splits one WebSocket message into the SignalR frames it
// carries. A busy feed regularly packs several ticks into one message, so
// decoding the message whole would silently drop all but the first.
func biquoteFrames(raw []byte) [][]byte {
	var out [][]byte
	for _, part := range strings.Split(string(raw), string(biquoteRecordSeparator)) {
		if strings.TrimSpace(part) == "" {
			continue
		}
		out = append(out, []byte(part))
	}
	return out
}

// biquoteTick is one ReceiveTick payload — every field of it this
// service's Quote has somewhere to put. The session high and low, the
// day's move and its direction are exactly what tgju already supplies for
// its own keys, so storing them keeps a biquote-backed symbol
// indistinguishable from a tgju-backed one to everything downstream
// rather than a thinner version of it.
//
// What is deliberately not carried over: `spread` and `description` (the
// store has no field for either, and the catalog already names the
// instrument far better than an MT5 broker string does), and `change` in
// absolute terms — the feed gives a percentage, and turning that back
// into an absolute move means assuming which price it was taken against.
// A percentage that is measured and an absolute that is inferred should
// not sit in the same record looking equally solid.
type biquoteTick struct {
	Symbol    string  `json:"symbol"`
	Bid       float64 `json:"bid"`
	Ask       float64 `json:"ask"`
	Mid       float64 `json:"mid"`
	Last      float64 `json:"last"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	DayDiff   float64 `json:"dayDiffPercent"`
	Direction string  `json:"direction"`
}

// direction translates biquote's UP/DOWN into the high/low wording every
// other quote in this store already uses.
func (t biquoteTick) direction() string {
	switch strings.ToUpper(strings.TrimSpace(t.Direction)) {
	case "UP":
		return "high"
	case "DOWN":
		return "low"
	}
	return ""
}

// price is the one number to store. Mid is what biquote itself computes
// from the two sides and is preferred; `last` is 0 on this feed for every
// symbol seen so far, so it is a last resort rather than a first choice.
func (t biquoteTick) price() float64 {
	switch {
	case t.Mid > 0:
		return t.Mid
	case t.Bid > 0 && t.Ask > 0:
		return (t.Bid + t.Ask) / 2
	case t.Last > 0:
		return t.Last
	case t.Bid > 0:
		return t.Bid
	}
	return 0
}

type biquoteInvocation struct {
	Type   int               `json:"type"`
	Target string            `json:"target"`
	Args   []json.RawMessage `json:"arguments"`
}

func (a *biquoteWSAgent) handleMessage(ctx context.Context, raw []byte) {
	next := make(map[string]Quote)
	nowTime := time.Now()
	now := nowTime.Format("2006-01-02 15:04:05")
	for _, frame := range biquoteFrames(raw) {
		var msg biquoteInvocation
		// Type 1 is an invocation; 3 (completion), 6 (ping) and 7 (close)
		// carry no ticks. ReceiveSubscriptionState is the hub reporting
		// each symbol's market hours — useful to a trading UI, nothing to
		// store here.
		if err := json.Unmarshal(frame, &msg); err != nil || msg.Type != 1 || msg.Target != "ReceiveTick" {
			continue
		}
		for _, arg := range msg.Args {
			for _, tick := range biquoteTicks(arg) {
				if tick.Symbol == "" || !isSubscribed(subscribedSet(a.symbols), tick.Symbol) || biquoteCurrencyForSymbol(tick.Symbol) == "" {
					continue
				}
				price := tick.price()
				if price == 0 {
					continue
				}
				key := biquoteKey(tick.Symbol)
				next[key] = Quote{
					Key:       key,
					Price:     price,
					High:      tick.High,
					Low:       tick.Low,
					ChangePct: tick.DayDiff,
					Direction: tick.direction(),
					// The tick's own timestamp is deliberately not used:
					// it is the exchange's last print, which on a closed
					// market is hours old, and every other agent here
					// stores wall-clock arrival time in this same
					// zone-less layout. Mixing the two would make
					// "which source is fresher" incomparable across
					// sources, which is exactly what priority
					// aggregation decides on.
					UpdatedAt: now,
					Currency:  biquoteCurrencyForSymbol(tick.Symbol),
					// The tick's real arrival confirmation. The
					// reassert loop rewrites this quote with this
					// same marker (UpsertPreserving), so a closed
					// market's last tick ages honestly instead of
					// looking freshly confirmed every minute
					// (LAW-BASEPROG-CURRENCY-32).
					ReceivedAt: nowTime.Unix(),
				}
			}
		}
	}
	if len(next) == 0 {
		return
	}
	a.remember(next)
	a.write(ctx, next, false)
}

// remember keeps the newest quote per key for the reassert loop.
func (a *biquoteWSAgent) remember(quotes map[string]Quote) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.latest == nil {
		a.latest = make(map[string]Quote, len(quotes))
	}
	for key, q := range quotes {
		a.latest[key] = q
	}
}

// reassert rewrites every remembered quote on a timer — see
// biquoteReassertInterval for why.
func (a *biquoteWSAgent) reassert(ctx context.Context, stop <-chan struct{}) {
	ticker := time.NewTicker(biquoteReassertInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.mu.Lock()
			quotes := make(map[string]Quote, len(a.latest))
			for key, q := range a.latest {
				quotes[key] = q
			}
			a.mu.Unlock()
			a.write(ctx, quotes, true) // reassert: preserve, never refresh
		}
	}
}

// write stores a batch and announces whatever actually moved. A real
// tick batch (preserve=false) advances the confirmation marker; the
// reassert loop (preserve=true) rewrites the remembered quotes with
// their original marker so location repair never fakes freshness.
func (a *biquoteWSAgent) write(ctx context.Context, quotes map[string]Quote, preserve bool) {
	if len(quotes) == 0 {
		return
	}
	quotes = applyQuality(ctx, a.store, "biquote", quotes, a.quality)
	var changed map[string]Quote
	var err error
	if preserve {
		changed, err = a.store.UpsertPreserving(ctx, quotes)
	} else {
		changed, err = a.store.UpsertAll(ctx, quotes)
	}
	if err != nil {
		a.health.record(ctx, "biquote", false, noLatency, err.Error())
		log.Printf("biquote-ws: store: %v", err)
		return
	}
	a.health.record(ctx, "biquote", true, noLatency, "")
	publishChanged(a.publish, changed)
	publishQuoteUpdatedV1(a.publish, changed)
}

// biquoteTicks accepts both shapes an argument can take: a single tick
// (what ReceiveTick sends today) and an array of them, so a server-side
// change to batching doesn't silently stop this agent.
func biquoteTicks(arg json.RawMessage) []biquoteTick {
	trimmed := strings.TrimSpace(string(arg))
	if trimmed == "" {
		return nil
	}
	if trimmed[0] == '[' {
		var many []biquoteTick
		if err := json.Unmarshal(arg, &many); err != nil {
			return nil
		}
		return many
	}
	var one biquoteTick
	if err := json.Unmarshal(arg, &one); err != nil {
		return nil
	}
	return []biquoteTick{one}
}

func biquoteKey(symbol string) string {
	return "biquote_" + strings.ToLower(strings.TrimSpace(symbol))
}

// biquoteCurrencyForSymbol reads the unit off the symbol rather than
// assuming dollars everywhere. biquote's FX-style names put the quote
// currency last — XAUUSD is dollars per ounce, EURJPY is yen per euro —
// while its commodity names (UKOIL, USOIL, NGAS) carry no pair at all and
// are dollar-denominated. Guessing "USD" for everything would be right
// for every symbol this service subscribes to today and quietly wrong the
// first time a cross is added to the list.
func biquoteCurrencyForSymbol(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if biquoteDollarCommodities[s] {
		return "USD"
	}
	if len(s) == 6 && isBiquoteAlpha(s) && knownFXCodes[s[:3]] && knownFXCodes[s[3:]] {
		return s[3:]
	}
	return "" // unknown instrument: never guessed USD (B2-P1-02)
}

func isBiquoteAlpha(s string) bool {
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
