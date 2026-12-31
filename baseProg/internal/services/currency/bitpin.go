package currency

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// bitpinClient is the second Iranian crypto exchange source, alongside
// Wallex/Tabdeal/Nobitex — but REST-poll, not WebSocket: confirmed (not
// assumed) by inspecting the full file trees of both official third-party
// SDKs (amiwrpremium/go-bitpin, amiwrpremium/python-bitpin) via GitHub's
// tree API and finding no socket-related file in either. A deliberate,
// flagged exception to this service's otherwise-WebSocket-first sources.
//
// Reuses snapshotAgent (agent.go) rather than a bespoke Agent type — same
// shape as tgjuClient, just a different upstream: one GET, filter to the
// configured symbol list, build one Quote per matched pair.
type bitpinClient struct {
	url     string
	http    *http.Client
	symbols map[string]bool // configured pairs, e.g. "BTC_IRT" — filters the exchange's full ticker list down to what this service catalogs
}

type bitpinTicker struct {
	Symbol    string  `json:"symbol"`
	Price     string  `json:"price"`
	Timestamp float64 `json:"timestamp"` // Unix seconds (fractional) — verified live against a real ticker response
}

func (c *bitpinClient) fetchAll(ctx context.Context) (map[string]Quote, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bitpin: unexpected status %d", resp.StatusCode)
	}
	var tickers []bitpinTicker
	if err := decodeBoundedJSON(resp.Body, maxHTTPBodyBytes, &tickers); err != nil {
		return nil, fmt.Errorf("bitpin: decode: %w", err)
	}
	if len(tickers) > maxUpstreamTickers {
		return nil, fmt.Errorf("bitpin: %d tickers exceeds cap %d", len(tickers), maxUpstreamTickers)
	}
	quotes := make(map[string]Quote, len(c.symbols))
	for _, t := range tickers {
		if !c.symbols[t.Symbol] {
			continue
		}
		price, err := strconv.ParseFloat(t.Price, 64)
		if err != nil || price == 0 {
			continue
		}
		key := bitpinKey(t.Symbol)
		quotes[key] = Quote{
			Key:       key,
			Price:     price,
			Currency:  bitpinCurrencyForSymbol(t.Symbol),
			UpdatedAt: time.Unix(int64(t.Timestamp), 0).UTC().Format("2006-01-02 15:04:05"),
		}
	}
	return quotes, nil
}

// bitpinKey turns "BTC_IRT" into "bitpin_btc_irt" — the underscore is kept
// (unlike Binance/Kraken's keys) since Bitpin's own pair naming already
// uses it as the base/quote separator.
func bitpinKey(symbol string) string {
	return "bitpin_" + strings.ToLower(symbol)
}

// bitpinCurrencyForSymbol reads the pair's quote asset off its own suffix
// — Bitpin's symbols are literally "<BASE>_<QUOTE>", so this isn't a
// guess, just parsing the name Bitpin itself assigned. USDT is treated as
// USD-native, the same convention every other source in this service uses.
func bitpinCurrencyForSymbol(symbol string) string {
	switch {
	case strings.HasSuffix(symbol, "_IRT"):
		return "IRT"
	case strings.HasSuffix(symbol, "_USDT"):
		return "USD"
	default:
		return ""
	}
}

func bitpinSymbolSet(symbols []string) map[string]bool {
	set := make(map[string]bool, len(symbols))
	for _, s := range symbols {
		set[strings.ToUpper(s)] = true
	}
	return set
}
