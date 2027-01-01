package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// alanchandClient scrapes alanchand.com's gold/coin price page — a
// second, independent Iranian gold/coin source alongside tgju, added
// specifically because tgju's own gold/coin figures were observed live
// to go stale for extended periods (frozen over a day) while this site
// keeps a fresh timestamp. No public API was found: api.alanchand.com
// exists but returns 401 on every path tried (needs a key we don't
// have) — checked live before deciding to scrape at all.
//
// Rather than parsing arbitrary HTML/CSS (fragile — breaks on any
// redesign), this reads the page's own schema.org ItemList/Product/Offer
// JSON-LD structured-data block: a stable, machine-readable format
// websites embed specifically to be parsed by something other than a
// browser, confirmed live to be server-side rendered (present in a
// plain HTTP GET, no JS execution needed).
type alanchandClient struct {
	url  string
	http *http.Client
	// lastFetch enforces a dedicated scrape rate cap (B2-P1-12):
	// at most one page fetch per 5 minutes from this client.
	mu        sync.Mutex
	lastFetch time.Time
}

// ldJSONBlock matches every <script type="application/ld+json"> block on
// the page — there are several (WebPage, BreadcrumbList, FAQPage, ...),
// so fetchAll picks out the one whose "@type" is "ItemList" rather than
// assuming a fixed position among them.
var ldJSONBlock = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

type alanchandItemList struct {
	Type            string `json:"@type"`
	ItemListElement []struct {
		Item struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			Offers struct {
				Price           string `json:"price"`
				PriceCurrency   string `json:"priceCurrency"`
				PriceValidUntil string `json:"priceValidUntil"`
			} `json:"offers"`
		} `json:"item"`
	} `json:"itemListElement"`
}

func (c *alanchandClient) fetchAll(ctx context.Context) (map[string]Quote, error) {
	c.mu.Lock()
	if time.Since(c.lastFetch) < 5*time.Minute && !c.lastFetch.IsZero() {
		c.mu.Unlock()
		return nil, fmt.Errorf("alanchand: scrape rate cap, next fetch after %s", c.lastFetch.Add(5*time.Minute).Format(time.RFC3339))
	}
	c.lastFetch = time.Now()
	c.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; baseprog/1.0)")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("alanchand: unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("alanchand: read body: %w", err)
	}
	if int64(len(body)) > maxHTTPBodyBytes {
		return nil, fmt.Errorf("alanchand: body exceeds %d bytes", maxHTTPBodyBytes)
	}

	var list *alanchandItemList
	for _, m := range ldJSONBlock.FindAllSubmatch(body, -1) {
		var candidate alanchandItemList
		if json.Unmarshal(m[1], &candidate) != nil {
			continue
		}
		if candidate.Type == "ItemList" {
			list = &candidate
			break
		}
	}
	if list == nil {
		return nil, fmt.Errorf("alanchand: no ItemList structured-data block found on the page")
	}

	if len(list.ItemListElement) > maxUpstreamTickers {
		return nil, fmt.Errorf("alanchand: %d items exceeds cap %d", len(list.ItemListElement), maxUpstreamTickers)
	}
	quotes := make(map[string]Quote, len(list.ItemListElement))
	for _, el := range list.ItemListElement {
		price, err := strconv.ParseFloat(el.Item.Offers.Price, 64)
		if err != nil || price == 0 {
			continue
		}
		slug := alanchandSlug(el.Item.URL)
		if slug == "" || !validUpstreamKey(slug) || !currencyCodePattern.MatchString(strings.ToUpper(el.Item.Offers.PriceCurrency)) {
			continue
		}
		key := "alanchand_" + slug
		q := Quote{
			Key:       key,
			Price:     price,
			Currency:  strings.ToUpper(el.Item.Offers.PriceCurrency),
			UpdatedAt: alanchandPriceTimestamp(el.Item.Offers.PriceValidUntil),
		}
		normalizeRialToToman(&q) // alanchand tags Rial prices "IRR", same convention as tgju
		quotes[key] = q
	}
	return quotes, nil
}

// alanchandSlug takes the item's own canonical URL
// ("https://alanchand.com/gold-price/18ayar") and returns its last path
// segment ("18ayar") as a stable key suffix — alanchand's own naming,
// not derived from the (translatable, redesignable) Persian display
// label.
func alanchandSlug(url string) string {
	parts := strings.Split(strings.TrimRight(url, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

// alanchandTimestamp reparses the page's own ISO-8601 timestamp (already
// Tehran-zoned, e.g. "2026-09-12T06:00:09+03:30") into this service's
// usual "2006-01-02 15:04:05" wall-clock format. Malformed input returns
// "" rather than a guessed value — see convert.go's aggregate, which
// already treats an empty UpdatedAt as "don't let this source's missing
// timestamp override a real one."
func alanchandPriceTimestamp(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil || time.Now().After(t) {
		return "" // expired or unreadable validity: no price time is claimed
	}
	// priceValidUntil is an expiry horizon, not the price time
	// (B2-P1-06): a still-valid offer is observed now.
	return time.Now().In(tehranLocation).Format("2006-01-02 15:04:05")
}
