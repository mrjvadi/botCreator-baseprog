package currency

import (
	"context"
	"errors"
	"testing"
)

func testRecord(id string) SymbolRecord {
	return SymbolRecord{
		Symbol:  id,
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{id + "-label"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: id + "_key", Currency: "IRR"}},
	}
}

func TestSymbolStoreCreateThenGet(t *testing.T) {
	ctx := context.Background()
	s := NewSymbolStore(newTestRedis(t))

	if err := s.Create(ctx, testRecord("bitcoin")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	rec, ok, err := s.Get(ctx, "bitcoin")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !ok {
		t.Fatal("Get: not found after Create")
	}
	if rec.Symbol != "bitcoin" || rec.Sources[0].Key != "bitcoin_key" {
		t.Fatalf("rec = %+v, unexpected", rec)
	}
	if rec.CreatedAt.IsZero() || rec.UpdatedAt.IsZero() {
		t.Fatalf("rec CreatedAt/UpdatedAt not populated: %+v", rec)
	}
}

func TestSymbolStoreCreateRejectsDuplicate(t *testing.T) {
	ctx := context.Background()
	s := NewSymbolStore(newTestRedis(t))
	if err := s.Create(ctx, testRecord("bitcoin")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	err := s.Create(ctx, testRecord("bitcoin"))
	if !errors.Is(err, ErrSymbolAlreadyExists) {
		t.Fatalf("second Create err = %v, want ErrSymbolAlreadyExists", err)
	}
}

func TestSymbolStoreUpdateOverwritesButKeepsCreatedAt(t *testing.T) {
	ctx := context.Background()
	s := NewSymbolStore(newTestRedis(t))
	if err := s.Create(ctx, testRecord("bitcoin")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	original, _, _ := s.Get(ctx, "bitcoin")

	updated := testRecord("bitcoin")
	updated.Aggregate = "max"
	updated.Version = original.Version // version is mandatory for a versioned record (B2-P1-05 round 2)
	if err := s.Update(ctx, updated); err != nil {
		t.Fatalf("Update: %v", err)
	}
	rec, ok, err := s.Get(ctx, "bitcoin")
	if err != nil || !ok {
		t.Fatalf("Get after Update: ok=%v err=%v", ok, err)
	}
	if rec.Aggregate != "max" {
		t.Fatalf("rec.Aggregate = %q, want \"max\" (update should have applied)", rec.Aggregate)
	}
	if !rec.CreatedAt.Equal(original.CreatedAt) {
		t.Fatalf("CreatedAt changed on Update: was %v, now %v", original.CreatedAt, rec.CreatedAt)
	}
}

func TestSymbolStoreUpdateRejectsUnknown(t *testing.T) {
	ctx := context.Background()
	s := NewSymbolStore(newTestRedis(t))
	err := s.Update(ctx, testRecord("nope"))
	if !errors.Is(err, ErrSymbolNotFound) {
		t.Fatalf("err = %v, want ErrSymbolNotFound", err)
	}
}

func TestSymbolStoreDeleteRemovesFromKeyAndIndex(t *testing.T) {
	ctx := context.Background()
	s := NewSymbolStore(newTestRedis(t))
	if err := s.Create(ctx, testRecord("bitcoin")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.Delete(ctx, "bitcoin"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok, err := s.Get(ctx, "bitcoin"); err != nil || ok {
		t.Fatalf("Get after Delete: ok=%v err=%v, want not found", ok, err)
	}
	list, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("List after Delete = %+v, want empty", list)
	}
}

func TestSymbolStoreGetUnknownNotFound(t *testing.T) {
	s := NewSymbolStore(newTestRedis(t))
	_, ok, err := s.Get(context.Background(), "nope")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if ok {
		t.Fatal("Get(nope) = found, want not found")
	}
}

func TestSymbolStoreListReflectsCreateAndDelete(t *testing.T) {
	ctx := context.Background()
	s := NewSymbolStore(newTestRedis(t))
	if err := s.Create(ctx, testRecord("bitcoin")); err != nil {
		t.Fatalf("Create bitcoin: %v", err)
	}
	if err := s.Create(ctx, testRecord("ethereum")); err != nil {
		t.Fatalf("Create ethereum: %v", err)
	}

	list, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("List = %+v, want 2 entries", list)
	}
	bySymbol := map[string]SymbolSummary{}
	for _, r := range list {
		bySymbol[r.Symbol] = r
	}
	if bySymbol["bitcoin"].Label != "bitcoin-label" {
		t.Fatalf("bitcoin summary = %+v, want Label \"bitcoin-label\"", bySymbol["bitcoin"])
	}
	if bySymbol["bitcoin"].SourceCount != 1 {
		t.Fatalf("bitcoin summary SourceCount = %d, want 1", bySymbol["bitcoin"].SourceCount)
	}

	if err := s.Delete(ctx, "ethereum"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	list, err = s.List(ctx)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if len(list) != 1 || list[0].Symbol != "bitcoin" {
		t.Fatalf("List after delete = %+v, want only bitcoin", list)
	}
}

func TestSymbolStoreLoadAllReturnsFullRecords(t *testing.T) {
	ctx := context.Background()
	s := NewSymbolStore(newTestRedis(t))
	if err := s.Create(ctx, testRecord("bitcoin")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	records, err := s.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("LoadAll = %+v, want 1 record", records)
	}
	if records[0].Sources[0].Key != "bitcoin_key" || len(records[0].Aliases) != 1 {
		t.Fatalf("LoadAll record missing full detail: %+v", records[0])
	}
}

func TestSymbolStoreNilRedisFailsClosed(t *testing.T) {
	s := NewSymbolStore(nil)
	ctx := context.Background()
	if err := s.Create(ctx, testRecord("bitcoin")); !errors.Is(err, ErrCatalogRedisUnavailable) {
		t.Fatalf("Create with nil redis: err = %v, want ErrCatalogRedisUnavailable", err)
	}
	if _, _, err := s.Get(ctx, "bitcoin"); !errors.Is(err, ErrCatalogRedisUnavailable) {
		t.Fatalf("Get with nil redis: err = %v, want ErrCatalogRedisUnavailable", err)
	}
	if _, err := s.List(ctx); !errors.Is(err, ErrCatalogRedisUnavailable) {
		t.Fatalf("List with nil redis: err = %v, want ErrCatalogRedisUnavailable", err)
	}
	if _, err := s.LoadAll(ctx); !errors.Is(err, ErrCatalogRedisUnavailable) {
		t.Fatalf("LoadAll with nil redis: err = %v, want ErrCatalogRedisUnavailable", err)
	}
}
