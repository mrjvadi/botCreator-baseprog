package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"
)

// fiatRateAgent inverts each of Binance's USDT/<FIAT> pairs (see
// binance_ws.go's binanceUSDTFiatPairs) into a USD-per-<FIAT> figure —
// the unit each fiat's own catalog symbol (e.g. "try", "brl", "zar")
// needs as an additional Source, alongside whatever it already has
// (typically tgju's own Toman-denominated rate). Same small,
// single-purpose derivation shape as usdtPegAdjustAgent, minus that
// agent's peg correction (which corrects for Tether's own USD deviation;
// each pair's own small USDT/USD skew is not corrected for here, same as
// any other USDT-quoted pair in this service).
//
// The catalog edit itself — adding "binance_<fiat>_usd" as a Source under
// the matching fiat symbol — is separate, same boundary as every other
// catalog change in this service; this agent only produces the data
// point, never touches the catalog.
type fiatRateAgent struct {
	store          *Store
	subscribe      Subscriber
	publish        Publisher
	reconnectDelay time.Duration
}

func (a *fiatRateAgent) Name() string            { return "fiat-rate-adjuster" }
func (a *fiatRateAgent) Interval() time.Duration { return a.reconnectDelay }

func (a *fiatRateAgent) Run(ctx context.Context) error {
	if a.subscribe == nil {
		return fmt.Errorf("currency: NATS unavailable, fiat-rate-adjuster cannot subscribe")
	}
	unsubscribe, err := a.subscribe(subjectRawUpdated, func(data []byte) {
		a.handleUpdate(ctx, data)
	})
	if err != nil {
		return fmt.Errorf("currency: fiat-rate-adjuster subscribe: %w", err)
	}
	defer unsubscribe()
	log.Printf("fiat-rate-adjuster: subscribed to %s", subjectRawUpdated)

	<-ctx.Done()
	return nil
}

// fiatRateDerivedKey is where the inverted USD-per-fiat figure for a
// given ISO-4217 code is stored — meant to be added as a Source under
// that currency's own canonical symbol.
func fiatRateDerivedKey(fiat string) string {
	return "binance_" + strings.ToLower(fiat) + "_usd"
}

func (a *fiatRateAgent) handleUpdate(ctx context.Context, data []byte) {
	var changed map[string]Quote
	if err := json.Unmarshal(data, &changed); err != nil {
		log.Printf("fiat-rate-adjuster: decode %s: %v", subjectRawUpdated, err)
		return
	}
	if len(changed) == 0 {
		return
	}

	derived := make(map[string]Quote)
	for rawSymbol, fiat := range binanceUSDTFiatPairs {
		key := binanceKey(rawSymbol) // e.g. "binance_usdttry"
		if _, ok := changed[key]; !ok {
			continue
		}
		q, ok, err := a.store.Get(ctx, key)
		if err != nil {
			log.Printf("fiat-rate-adjuster: read %s: %v", key, err)
			continue
		}
		if !ok || !finiteQuote(q) {
			continue // never derive from a missing or non-finite rate
		}
		derivedKey := fiatRateDerivedKey(fiat)
		// Inverted, not re-observed: inherit the input's confirmation
		// (LAW-BASEPROG-CURRENCY-32).
		derived[derivedKey] = Quote{
			Key:        derivedKey,
			Price:      1 / q.Price,
			Currency:   "USD",
			UpdatedAt:  derivedUpdatedAt(q.ReceivedAt),
			Source:     "binance-fiat-rate",
			ReceivedAt: q.ReceivedAt,
		}
	}
	if len(derived) == 0 {
		return
	}
	changedOut, err := a.store.UpsertPreserving(ctx, derived)
	if err != nil {
		log.Printf("fiat-rate-adjuster: store: %v", err)
		return
	}
	publishChanged(a.publish, changedOut)
}
