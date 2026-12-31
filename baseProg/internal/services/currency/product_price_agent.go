package currency

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// productPriceAgent prices this platform's own services.
//
// Everything else in this package reads a price from somewhere. These are
// ours — nobody publishes them — but they are not fixed either: their cost
// is denominated in TON, so what they cost in Toman moves with TON's
// dollar price AND with the dollar's Toman price, and a change in either
// moves the number.
//
// Rather than compute that at display time, the agent writes each service
// as an ordinary raw quote, exactly like any exchange feed does. That is
// the whole trick: once a product is a quote in the store, every other
// capability this platform has — catalog lookup, currency conversion,
// recorded history, charts, inline search — works on it without knowing it
// is ours.
//
// The maths is anchored, not configured: the config records the dollar and
// TON rates that were true when the prices were set, and from those the
// agent derives each service's fixed TON quantity. The live price is that
// quantity at today's TON rate. Changing an anchor therefore redefines the
// prices, which is why the file says so in as many words.
type productPriceAgent struct {
	svc      *Service
	store    *Store
	publish  Publisher
	path     string
	interval time.Duration
}

func (a *productPriceAgent) Name() string { return "service-product-pricing" }

func (a *productPriceAgent) Interval() time.Duration {
	if a.interval <= 0 {
		return time.Minute
	}
	return a.interval
}

// productKeyPrefix namespaces these in the raw store, the same way each
// provider's own keys are namespaced. "internal" because that is exactly
// what distinguishes them: no upstream published this number.
const productKeyPrefix = "internal_"

type productAnchor struct {
	USDIRT    float64 `yaml:"usd_irt"`
	TONUSD    float64 `yaml:"ton_usd"`
	TONSymbol string  `yaml:"ton_symbol"`
}

type serviceProduct struct {
	Symbol   string  `yaml:"symbol"`
	Fa       string  `yaml:"fa"`
	En       string  `yaml:"en"`
	PriceIRT float64 `yaml:"price_irt"`
}

type productConfig struct {
	Anchor   productAnchor    `yaml:"anchor"`
	Products []serviceProduct `yaml:"products"`
}

// tonQuantity is what a product costs in TON — the fixed thing, from which
// every live price is derived.
//
// Returns 0 when the anchor cannot define one, which the caller treats as
// "this product cannot be priced" rather than as a free service.
func (c productConfig) tonQuantity(p serviceProduct) float64 {
	tonIRT := c.Anchor.TONUSD * c.Anchor.USDIRT
	if !(tonIRT > 0) || !(p.PriceIRT > 0) {
		return 0 // also rejects NaN anchors (B2-P1-07)
	}
	return p.PriceIRT / tonIRT
}

func loadProductConfig(path string) productConfig {
	if path == "" {
		return productConfig{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("currency: no service product list at %s (%v) — our own services stay unpriced", path, err)
		return productConfig{}
	}
	var cfg productConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		log.Printf("currency: service product list at %s is malformed (%v)", path, err)
		return productConfig{}
	}
	if cfg.Anchor.TONSymbol == "" {
		cfg.Anchor.TONSymbol = "gram"
	}
	return cfg
}

func (a *productPriceAgent) Run(ctx context.Context) error {
	cfg := loadProductConfig(a.path)
	if len(cfg.Products) == 0 {
		return nil
	}

	// Today's TON rate in Toman, through the platform's own conversion —
	// which is what makes both the dollar and TON move these prices,
	// without this agent knowing anything about either.
	conv := a.svc.converter()
	sym, ok := conv.symbols.find(cfg.Anchor.TONSymbol)
	if !ok {
		log.Printf("currency: service-product-pricing: no symbol %q to read the TON rate from", cfg.Anchor.TONSymbol)
		return nil
	}
	// Money path (LAW-BASEPROG-CURRENCY-31): a stale TON rate must not
	// reprice products; the previous prices stay in place instead.
	res, err := conv.aggregateAt(ctx, sym, "IRT", prioritySourceMaxAge, time.Now())
	if err != nil || res.Price <= 0 {
		log.Printf("currency: service-product-pricing: no TON rate yet (%v) — leaving the previous prices in place", err)
		return nil
	}

	// The product price is derived from the TON observation behind res,
	// so it inherits that observation's effective time — repricing
	// every minute must not make an ageing TON rate look fresh
	// (LAW-BASEPROG-CURRENCY-32). AgeSeconds is set on the gated path;
	// if it ever were not, the age stays unknown and money reads of
	// the product fail closed.
	var seen int64
	if res.AgeSeconds != nil {
		seen = time.Now().Unix() - *res.AgeSeconds
	}
	quotes := make(map[string]Quote, len(cfg.Products))
	for _, p := range cfg.Products {
		symbol := strings.ToLower(strings.TrimSpace(p.Symbol))
		qty := cfg.tonQuantity(p)
		if symbol == "" || qty == 0 {
			continue
		}
		key := productKeyPrefix + symbol
		quotes[key] = Quote{
			Key:        key,
			Price:      qty * res.Price,
			UpdatedAt:  derivedUpdatedAt(seen),
			Currency:   "IRT",
			ReceivedAt: seen,
		}
	}
	if len(quotes) == 0 {
		return nil
	}

	changed, err := a.store.UpsertPreserving(ctx, quotes)
	if err != nil {
		log.Printf("currency: service-product-pricing: store: %v", err)
		return nil
	}

	// Both subjects, exactly as every other price source publishes — and
	// the raw one is not optional. internal.currency.raw.updated is what
	// symbol-change-notifier listens on, and that agent is what records a
	// symbol's price into history and emits the consumer-facing
	// price_changed event.
	//
	// Publishing only the versioned envelope left these services priced
	// but historyless: their charts drew nothing because nothing was ever
	// recorded for them, and the chart service never heard their prices on
	// the stream at all.
	publishChanged(a.publish, changed)
	publishQuoteUpdatedV1(a.publish, changed)
	return nil
}
