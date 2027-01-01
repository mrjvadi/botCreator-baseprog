package currency

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// B2-P1-03: baseline moves only after successful publish; first
// observation baselines without an event.
func TestWave2BaselineAfterPublish(t *testing.T) {
	ctx := context.Background()
	rec := SymbolRecord{Symbol: "usd", DefaultCurrency: "IRT",
		Sources: []SymbolSource{{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"}}}
	svc, rdb := newTestServiceWithRedis(t, rec)
	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 100, Currency: "IRT"},
	}); err != nil {
		t.Fatal(err)
	}
	fail := true
	var published int
	a := &symbolChangeAgent{svc: svc, redis: rdb, publish: func(string, []byte) error {
		if fail {
			return errors.New("bus down")
		}
		published++
		return nil
	}}
	if a.emitIfChanged(ctx, rec) {
		t.Fatal("first observation must not emit")
	}
	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 110, Currency: "IRT"},
	}); err != nil {
		t.Fatal(err)
	}
	if a.emitIfChanged(ctx, rec) {
		t.Fatal("failed publish must not report emitted")
	}
	prev, had, err := a.lastPrice(ctx, "usd")
	if err != nil || !had || prev != 100 {
		t.Fatalf("baseline after failed publish = %v had=%v err=%v, want 100", prev, had, err)
	}
	fail = false
	if !a.emitIfChanged(ctx, rec) || published != 1 {
		t.Fatalf("retry after publish recovery must emit once, published=%d", published)
	}
	prev, _, _ = a.lastPrice(ctx, "usd")
	if prev != 110 {
		t.Fatalf("baseline after successful publish = %v, want 110", prev)
	}
}

// B2-P1-03/B2-P1-13: conversion-only move reaches dependent symbols
// through the reverse index.
func TestWave2ReverseIndexConversion(t *testing.T) {
	records := []SymbolRecord{
		{Symbol: "usd", Sources: []SymbolSource{{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"}}},
		{Symbol: "bitcoin", DefaultCurrency: "IRT", Sources: []SymbolSource{{Source: "binance", Key: "binance_btcusdt", Currency: "USD"}}},
	}
	rev := buildReverseKeyIndex(records)
	got := map[string]bool{}
	for _, s := range rev["price_dollar_rl"] {
		got[s] = true
	}
	if !got["usd"] || !got["bitcoin"] {
		t.Fatalf("usd rate key must affect usd and bitcoin, got %v", got)
	}
}

// B2-P1-10: ambiguous name bridge is quarantined, never first-wins.
func TestWave2AmbiguousBridgeDropped(t *testing.T) {
	bitpin := []bitpinCurrency{
		{Code: "AAA", Title: "Same Coin", TitleFa: "الف"},
		{Code: "BBB", Title: "Same Coin", TitleFa: "ب"},
	}
	names := toPersianNames(bitpin)
	if _, ok := names["same coin"]; ok {
		t.Fatal("ambiguous Persian name must be dropped")
	}
	out := slugToBinanceKey(bitpin,
		map[string]string{"same coin": "same-coin"},
		map[string]bool{"binance_aaausdt": true, "binance_bbbusdt": true})
	if len(out) != 0 {
		t.Fatalf("ambiguous bridge must be dropped, got %v", out)
	}
}

// B2-P1-12: provider budget cap and circuit breaker.
func TestWave2ProviderBudget(t *testing.T) {
	b, err := newProviderBudget("CURRENCY_TEST_CAP_UNSET", 40, 20)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.reserve(); err != nil {
		t.Fatal(err)
	}
	if err := b.reserve(); err != nil {
		t.Fatal(err)
	}
	if err := b.reserve(); err == nil || !strings.Contains(err.Error(), "cap") {
		t.Fatalf("third call must hit cap, err=%v", err)
	}
	b2, err := newProviderBudget("CURRENCY_TEST_CAP_UNSET", 1000, 20)
	if err != nil {
		t.Fatal(err)
	}
	b2.trip(time.Hour)
	if err := b2.reserve(); err == nil {
		t.Fatal("open circuit must refuse")
	}
}

// B2-P1-11: pagination caps.
func TestWave2ParsePage(t *testing.T) {
	if _, _, err := parsePage([]byte(`{"limit":5001}`)); err == nil {
		t.Fatal("limit above cap must error")
	}
	if _, _, err := parsePage([]byte(`{"offset":-1}`)); err == nil {
		t.Fatal("negative offset must error")
	}
	limit, offset, err := parsePage([]byte(`{"limit":10,"offset":5}`))
	if err != nil || limit != 10 || offset != 5 {
		t.Fatalf("parsePage=%d,%d,%v", limit, offset, err)
	}
}

// B2-P2-01: future activity is degraded, not healthy.
func TestWave2HealthFutureDegraded(t *testing.T) {
	h := newHealthTracker(nil, nil, nil)
	snap := healthSnapshot{LastActivity: time.Now().Add(10 * time.Minute)}
	if got := h.deriveStatus("tgju", snap); got != "degraded" {
		t.Fatalf("future activity status=%q want degraded", got)
	}
}
