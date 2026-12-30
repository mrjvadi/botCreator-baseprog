package currency

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"baseprog/internal/core"
)

func testServiceWithProvidersAndHealth(t *testing.T, records []SymbolRecord, providers []Provider) *Service {
	t.Helper()
	idx := newProviderIndex(providers)
	svc := &Service{
		store:           newTestStore(t),
		providerIdx:     idx,
		health:          newHealthTracker(newTestRedis(t), idx, nil),
		defaultCurrency: "IRT",
	}
	symIdx := newSymbolIndex(records)
	svc.symbolIdx.Store(&symIdx)
	return svc
}

func handlerResponse(t *testing.T, raw []byte, err error) map[string]any {
	t.Helper()
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return out
}

func TestProvidersHandlerListsAllWithDerivedStatus(t *testing.T) {
	ctx := context.Background()
	svc := testServiceWithProvidersAndHealth(t, nil, []Provider{
		{ID: "tgju", Name: "TGJU", Kind: "poll", Enabled: true, PollInterval: time.Minute},
		{ID: "wallex", Name: "Wallex", Kind: "websocket", Enabled: true, ReconnectDelay: time.Minute},
	})
	svc.health.record(ctx, "tgju", true, 0, "")
	// wallex never recorded -> offline.

	raw, err := svc.providers(ctx, nil)
	out := handlerResponse(t, raw, err)
	if out["count"].(float64) != 2 {
		t.Fatalf("count = %v, want 2", out["count"])
	}
	list := out["providers"].([]any)
	byID := map[string]map[string]any{}
	for _, e := range list {
		m := e.(map[string]any)
		byID[m["id"].(string)] = m
	}
	if byID["tgju"]["status"] != "healthy" {
		t.Errorf("tgju status = %v, want healthy", byID["tgju"]["status"])
	}
	if byID["wallex"]["status"] != "offline" {
		t.Errorf("wallex status = %v, want offline", byID["wallex"]["status"])
	}
}

func TestProvidersHandlerFiltersByID(t *testing.T) {
	svc := testServiceWithProvidersAndHealth(t, nil, []Provider{
		{ID: "tgju", Kind: "poll", Enabled: true, PollInterval: time.Minute},
		{ID: "wallex", Kind: "websocket", Enabled: true, ReconnectDelay: time.Minute},
	})
	raw, err := svc.providers(context.Background(), []byte(`{"id":"tgju"}`))
	out := handlerResponse(t, raw, err)
	if out["count"].(float64) != 1 {
		t.Fatalf("count = %v, want 1", out["count"])
	}
}

func TestProvidersHandlerUnknownIDIsNotFound(t *testing.T) {
	svc := testServiceWithProvidersAndHealth(t, nil, nil)
	_, err := svc.providers(context.Background(), []byte(`{"id":"nope"}`))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound", err)
	}
}

func TestQualityHandlerByRawKey(t *testing.T) {
	ctx := context.Background()
	svc := testServiceWithProvidersAndHealth(t, nil, nil)
	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"k": {Key: "k", Price: 100, Quality: "warning", QualityReason: "jump_threshold_exceeded", UpdatedAt: "2026-01-01 00:00:00"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	raw, err := svc.quality(ctx, []byte(`{"key":"k"}`))
	out := handlerResponse(t, raw, err)
	if out["quality"] != "warning" || out["quality_reason"] != "jump_threshold_exceeded" {
		t.Errorf("unexpected response: %+v", out)
	}
}

func TestQualityHandlerUnknownKeyIsNotFound(t *testing.T) {
	svc := testServiceWithProvidersAndHealth(t, nil, nil)
	_, err := svc.quality(context.Background(), []byte(`{"key":"nope"}`))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound", err)
	}
}

func TestQualityHandlerBySymbolBreaksDownPerSource(t *testing.T) {
	ctx := context.Background()
	svc := testServiceWithProvidersAndHealth(t, []SymbolRecord{testBTCRecord()}, nil)
	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"crypto-bitcoin": {Key: "crypto-bitcoin", Price: 65000, Quality: "warning", QualityReason: "jump_threshold_exceeded"},
		"wallex_btctmn":  {Key: "wallex_btctmn", Price: 12057040133},
		// tabdeal_btcirt intentionally has no data yet.
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	raw, err := svc.quality(ctx, []byte(`{"symbol":"BTC"}`))
	out := handlerResponse(t, raw, err)
	sources := out["sources"].([]any)
	if len(sources) != 3 {
		t.Fatalf("expected 3 sources, got %d", len(sources))
	}
	bySource := map[string]map[string]any{}
	for _, e := range sources {
		m := e.(map[string]any)
		bySource[m["source"].(string)] = m
	}
	if bySource["tgju"]["quality"] != "warning" {
		t.Errorf("tgju quality = %v, want warning", bySource["tgju"]["quality"])
	}
	if bySource["wallex"]["quality"] != "" {
		t.Errorf("wallex quality = %v, want empty", bySource["wallex"]["quality"])
	}
	if bySource["tabdeal"]["quality"] != "invalid" || bySource["tabdeal"]["quality_reason"] != "no_data" {
		t.Errorf("tabdeal = %+v, want invalid/no_data", bySource["tabdeal"])
	}
}

func TestQualityHandlerRequiresKeyOrSymbol(t *testing.T) {
	svc := testServiceWithProvidersAndHealth(t, nil, nil)
	_, err := svc.quality(context.Background(), []byte(`{}`))
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest", err)
	}
}

func TestQualityHandlerUnknownSymbolIsNotFound(t *testing.T) {
	svc := testServiceWithProvidersAndHealth(t, nil, nil)
	_, err := svc.quality(context.Background(), []byte(`{"symbol":"NOPE"}`))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound", err)
	}
}
