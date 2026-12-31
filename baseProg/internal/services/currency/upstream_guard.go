package currency

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// Bounded external input (B2-P1-04): every upstream websocket message,
// HTTP body, item count and symbol/key shape is capped at the boundary.
// A poisoned or broken upstream can waste one connection, never memory
// or the catalog.
const (
	maxWSMessageBytes  = 8 << 20
	wsReadDeadline     = 90 * time.Second
	maxHTTPBodyBytes   = 8 << 20
	maxCMCBodyBytes    = 16 << 20
	maxUpstreamKeys    = 10000
	maxUpstreamTickers = 5000
	maxSymbolLen       = 32
)

// guardWSConn caps message size and arms the silent-connection read
// deadline; pong/ping frames extend it.
func guardWSConn(conn *websocket.Conn) {
	conn.SetReadLimit(maxWSMessageBytes)
	extend := func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsReadDeadline))
	}
	conn.SetPongHandler(extend)
	conn.SetPingHandler(func(appData string) error {
		_ = conn.SetReadDeadline(time.Now().Add(wsReadDeadline))
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(10*time.Second))
	})
	_ = conn.SetReadDeadline(time.Now().Add(wsReadDeadline))
}

// readWSMessage is ReadMessage with the deadline re-armed on every
// successful message: an active feed never trips it, a silent one
// reconnects instead of hanging forever.
func readWSMessage(conn *websocket.Conn) (int, []byte, error) {
	mt, raw, err := conn.ReadMessage()
	if err == nil {
		_ = conn.SetReadDeadline(time.Now().Add(wsReadDeadline))
	}
	return mt, raw, err
}

// decodeBoundedJSON decodes one JSON document from a capped body; an
// oversized body is an explicit error, never a truncated decode.
func decodeBoundedJSON(body io.Reader, limit int64, dst any) error {
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > limit {
		return fmt.Errorf("upstream body exceeds %d bytes", limit)
	}
	return json.Unmarshal(raw, dst)
}

var upstreamSymbolPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9/_-]{0,31}$`)
var upstreamKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

func validUpstreamSymbol(s string) bool {
	return len(s) <= maxSymbolLen && upstreamSymbolPattern.MatchString(s)
}

func validUpstreamKey(s string) bool {
	return upstreamKeyPattern.MatchString(s) && !strings.Contains(s, "..")
}

// subscribedSet is the allowlist of symbols this agent actually asked
// for (case-insensitive); anything else upstream sends is dropped.
func subscribedSet(symbols []string) map[string]bool {
	set := make(map[string]bool, len(symbols))
	for _, s := range symbols {
		set[strings.ToUpper(strings.TrimSpace(s))] = true
	}
	return set
}

func isSubscribed(set map[string]bool, symbol string) bool {
	if len(set) == 0 {
		return false
	}
	return set[strings.ToUpper(strings.TrimSpace(symbol))]
}

// iranianPairCurrency reads the unit off an Iranian-exchange pair name
// through an allowlist (B2-P1-02): IRT/TMN-quoted pairs are Toman,
// USDT-quoted pairs are USD, anything else is unknown ("") and must
// not be mislabeled.
func iranianPairCurrency(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	switch {
	case strings.HasSuffix(s, "IRT"), strings.HasSuffix(s, "TMN"):
		return "IRT"
	case strings.HasSuffix(s, "USDT"):
		return "USD"
	default:
		return ""
	}
}

// krakenCurrencyForSymbol uses kraken's explicit BASE/QUOTE naming:
// the quote asset is the unit, with USDT read as USD like every other
// source here. A malformed or non-ISO quote is unknown, never USD.
func krakenCurrencyForSymbol(symbol string) string {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(symbol)), "/")
	if len(parts) != 2 || parts[0] == "" {
		return ""
	}
	quote := parts[1]
	if quote == "USDT" {
		return "USD"
	}
	if currencyCodePattern.MatchString(quote) {
		return quote
	}
	return ""
}

// knownFXCodes bounds biquote's 6-letter FX names: both halves must be
// real currency/metal codes before the last three letters are trusted
// as the unit.
var knownFXCodes = map[string]bool{
	"USD": true, "EUR": true, "GBP": true, "JPY": true, "CHF": true,
	"CAD": true, "AUD": true, "NZD": true, "CNY": true, "TRY": true,
	"AED": true, "XAU": true, "XAG": true, "XPT": true, "XPD": true,
	"XCU": true, "XAL": true, "XNI": true, "XZN": true, "XPB": true,
	"XNG": true,
}

var biquoteDollarCommodities = map[string]bool{
	"UKOIL": true, "USOIL": true, "NGAS": true,
}
