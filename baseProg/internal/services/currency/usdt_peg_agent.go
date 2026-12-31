package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"
)

// usdtUSDPegKey is Tether's live USD peg rate: Kraken's own "USDT/USD"
// market — verified live (not synthesized): a real, actively-traded
// pair, currently ~0.9997, confirmed via Kraken's public REST ticker
// before writing this agent. Stored under this key once "USDT/USD" is
// in KRAKEN_SYMBOLS (see defaults.go). A missing quote here means no
// derived quote is produced at all — never a guessed/assumed peg of 1.0.
const usdtUSDPegKey = "kraken_usdtusd"

// usdtPegAdjustAgent corrects Tether's own USD peg deviation before a
// Tether/Toman quote is trusted as a dollar-equivalent exchange rate.
// Tether doesn't always trade at exactly $1 (see usdtUSDPegKey), so "X
// Toman per Tether" and "X Toman per a real dollar" genuinely differ by
// that deviation — this agent computes the difference explicitly rather
// than letting it silently bias the "usd" symbol's price if a Tether
// source is ever added to it. Per the user's own framing: if Tether
// trades at $0.98, a raw 100,000 Toman/USDT quote becomes ~102,041
// Toman (÷ 0.98 — "add back the 0.02" it's short by).
//
// The set of raw keys to correct isn't hardcoded here — see
// tetherTomanKeys — it's read live from the "tether" canonical symbol's
// own cataloged sources, so this agent stays correct if those sources
// are ever added to, removed from, or renamed via the admin panel,
// without a code change. Each derived quote is stored under
// "<original key>_usdadj", meant to be added as an additional Source
// under the "usd" canonical symbol via the admin panel (a catalog/data
// change, same boundary as every other catalog edit in this service —
// this agent only produces the corrected data point, never touches the
// catalog itself).
type usdtPegAdjustAgent struct {
	svc            *Service
	store          *Store
	subscribe      Subscriber
	publish        Publisher
	reconnectDelay time.Duration
}

func (a *usdtPegAdjustAgent) Name() string            { return "usdt-peg-adjuster" }
func (a *usdtPegAdjustAgent) Interval() time.Duration { return a.reconnectDelay }

func (a *usdtPegAdjustAgent) Run(ctx context.Context) error {
	if a.subscribe == nil {
		return fmt.Errorf("currency: NATS unavailable, usdt-peg-adjuster cannot subscribe")
	}
	unsubscribe, err := a.subscribe(subjectRawUpdated, func(data []byte) {
		a.handleUpdate(ctx, data)
	})
	if err != nil {
		return fmt.Errorf("currency: usdt-peg-adjuster subscribe: %w", err)
	}
	defer unsubscribe()
	log.Printf("usdt-peg-adjuster: subscribed to %s", subjectRawUpdated)

	<-ctx.Done()
	return nil
}

// handleUpdate recomputes every tracked Tether/Toman key whenever either
// one of them, or the peg rate itself, ticked — a peg-only move still
// needs every derived quote refreshed even if no individual Tether/Toman
// price changed this round.
func (a *usdtPegAdjustAgent) handleUpdate(ctx context.Context, data []byte) {
	var changed map[string]Quote
	if err := json.Unmarshal(data, &changed); err != nil {
		log.Printf("usdt-peg-adjuster: decode %s: %v", subjectRawUpdated, err)
		return
	}
	if len(changed) == 0 {
		return
	}
	keys := a.tetherTomanKeys()
	if len(keys) == 0 {
		return
	}
	_, touched := changed[usdtUSDPegKey]
	for _, k := range keys {
		if _, ok := changed[k]; ok {
			touched = true
			break
		}
	}
	if !touched {
		return
	}

	peg, ok, err := a.store.Get(ctx, usdtUSDPegKey)
	if err != nil {
		log.Printf("usdt-peg-adjuster: read %s: %v", usdtUSDPegKey, err)
		return
	}
	if !ok || !finiteQuote(peg) {
		return // no live peg rate yet — never assume 1.0
	}

	derived := make(map[string]Quote, len(keys))
	for _, k := range keys {
		q, ok, err := a.store.Get(ctx, k)
		if err != nil || !ok || !finiteQuote(q) {
			continue
		}
		derivedKey := k + "_usdadj"
		// Apparent freshness (LAW-BASEPROG-CURRENCY-32): the derived
		// quote inherits the oldest confirmation of its two inputs —
		// recomputing it now does not make either input newer.
		seen := oldestConfirmation(q, peg)
		derived[derivedKey] = Quote{
			Key: derivedKey,
			// Toman is always a whole number in practice — see
			// convert.go's isWholeNumberCurrency — and dividing by a
			// peg rate like 0.9997 otherwise produces a long,
			// never-otherwise-seen fractional result even from a
			// clean integer input.
			Price:      math.Round(q.Price / peg.Price),
			Currency:   "IRT",
			UpdatedAt:  derivedUpdatedAt(seen),
			Source:     "usdt-peg-adjust",
			ReceivedAt: seen,
		}
	}
	if len(derived) == 0 {
		return
	}
	changedOut, err := a.store.UpsertPreserving(ctx, derived)
	if err != nil {
		log.Printf("usdt-peg-adjuster: store: %v", err)
		return
	}
	publishChanged(a.publish, changedOut)
}

// tetherTomanKeys returns every raw key currently cataloged as a
// Toman-native source of the "tether" canonical symbol.
func (a *usdtPegAdjustAgent) tetherTomanKeys() []string {
	sym, ok := a.svc.symbolIndexSnapshot().find("tether")
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(sym.Sources))
	for _, src := range sym.Sources {
		if src.Currency == "IRT" {
			keys = append(keys, src.Key)
		}
	}
	return keys
}
