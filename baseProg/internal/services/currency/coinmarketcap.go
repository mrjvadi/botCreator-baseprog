package currency

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// coinmarketcapClient is a broad-coverage global crypto source — "every
// currency", not just the handful this service already tracks — alongside
// Binance/Kraken's curated, real-time pairs. One REST call
// (cryptocurrency/listings/latest) returns up to 5000 assets ranked by
// market cap, each with a USD price; every returned asset becomes its own
// raw key (coinmarketcap_<slug>), same bulk-ingestion pattern as tgju and
// alanchand rather than a filtered subset.
//
// Requires a paid API key (X-CMC_PRO_API_KEY) — verified live before
// shipping: limit=5000 costs ~20 credits and takes 60+ seconds to return
// (a typical Basic-plan monthly budget is 15,000 credits), so the poll
// interval this agent runs on (see service.go/defaults.go's
// CoinMarketCapInterval) must stay coarse — this is supplementary market
// breadth, not a real-time feed; the symbols this service actively curates
// already get sub-minute updates from Binance/Kraken/Nobitex/Bitpin.
// coinmarketcapTimeout covers both the http.Client's own Timeout and the
// snapshotAgent's context deadline for this provider (agent.go's default
// 30s — and cfg.Timeout, this service's usual 30s HTTP client timeout —
// are both far too short for this specific call; see this file's own doc
// comment for the measured ~60s response time).
const coinmarketcapTimeout = 90 * time.Second

type coinmarketcapClient struct {
	url    string
	apiKey string
	http   *http.Client
	budget *providerBudget
	redis  *redis.Client // durable credit cap/breaker (B-3); nil = in-memory (tests)
}

type coinmarketcapResponse struct {
	Status struct {
		ErrorCode    int    `json:"error_code"`
		ErrorMessage string `json:"error_message"`
	} `json:"status"`
	Data []struct {
		Slug  string `json:"slug"`
		Quote struct {
			USD struct {
				Price       float64 `json:"price"`
				LastUpdated string  `json:"last_updated"`
			} `json:"USD"`
		} `json:"quote"`
	} `json:"data"`
}

// httpClient returns the configured client with a redirect policy that
// never carries the API key to another host: Go's default redirect
// handling copies custom headers (only Authorization/Cookie are
// stripped), so a redirect off the API host would leak
// X-CMC_PRO_API_KEY (B2-P1-09). Same-host redirects keep working,
// capped at 5.
func (c *coinmarketcapClient) httpClient() *http.Client {
	client := *c.http
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("coinmarketcap: too many redirects")
		}
		if req.URL.Host != via[0].URL.Host {
			req.Header.Del("X-CMC_PRO_API_KEY")
		}
		return nil
	}
	return &client
}

func (c *coinmarketcapClient) fetchAll(ctx context.Context) (map[string]Quote, error) {
	if c.budget == nil {
		budget, err := newProviderBudget("CURRENCY_CMC_MONTHLY_CREDIT_CAP", 12000, 20)
		if err != nil {
			// Invalid cap env is explicit, never a silent default (B-3).
			return nil, fmt.Errorf("coinmarketcap: %w", err)
		}
		c.budget = budget.withRedis(c.redis, "coinmarketcap")
	}
	if err := c.budget.reserve(); err != nil {
		return nil, fmt.Errorf("coinmarketcap: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-CMC_PRO_API_KEY", c.apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		c.budget.trip(time.Hour)
		return nil, fmt.Errorf("coinmarketcap: quota/rate limited (429), circuit open 1h")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("coinmarketcap: unexpected status %d", resp.StatusCode)
	}
	var body coinmarketcapResponse
	if err := decodeBoundedJSON(resp.Body, maxCMCBodyBytes, &body); err != nil {
		return nil, fmt.Errorf("coinmarketcap: decode: %w", err)
	}
	if body.Status.ErrorCode != 0 {
		if body.Status.ErrorCode == 1008 || body.Status.ErrorCode == 1009 || body.Status.ErrorCode == 1010 || body.Status.ErrorCode == 1011 {
			c.budget.trip(time.Hour)
		}
		msg := body.Status.ErrorMessage
		if c.apiKey != "" {
			msg = strings.ReplaceAll(msg, c.apiKey, "[redacted]")
		}
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("coinmarketcap: %s (code %d)", msg, body.Status.ErrorCode)
	}

	if len(body.Data) > maxUpstreamTickers {
		return nil, fmt.Errorf("coinmarketcap: %d items exceeds cap %d", len(body.Data), maxUpstreamTickers)
	}
	quotes := make(map[string]Quote, len(body.Data))
	for _, d := range body.Data {
		if d.Slug == "" || !validUpstreamKey(d.Slug) || d.Quote.USD.Price <= 0 {
			continue
		}
		key := "coinmarketcap_" + d.Slug
		quotes[key] = Quote{
			Key:       key,
			Price:     d.Quote.USD.Price,
			Currency:  "USD",
			UpdatedAt: coinmarketcapTimestamp(d.Quote.USD.LastUpdated),
		}
	}
	return quotes, nil
}

// coinmarketcapTimestamp reparses CoinMarketCap's own ISO-8601 timestamp
// into this service's usual "2006-01-02 15:04:05" wall-clock format.
// Malformed input returns "" rather than a guessed value — same contract
// as alanchandTimestamp, which convert.go's aggregate already relies on
// ("don't let a source's missing timestamp override a real one").
func coinmarketcapTimestamp(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}
