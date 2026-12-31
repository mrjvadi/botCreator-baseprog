package apikeys

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// A2-P1-02 round 2: fully predictable keys with 12+ distinct
// characters (the inspector probes and variants) are rejected;
// generated bp_ keys and allowed-format strong keys pass (round 4 format).
func TestPredictableCustomerKeyRejected(t *testing.T) {
	weak := []string{
		"0123456789ab0123456789ab01234567",             // inspector probe
		"abcdefghijklabcdefghijklabcdefgh",             // inspector probe
		"0123456789abcdef0123456789abcdef",             // sequential hex repeat
		"abcdefghijklmnopqrstuvwxyzabcdef",             // alphabet walk
		"zyxwvutsrqponmlkjihgfedcbazyxwvu",             // reverse walk
		"qwertyuiopqwertyuiopqwertyuiopqw",             // keyboard walk
		"asdfghjklasdfghjklasdfghjklasdfg",             // keyboard row repeat
		"X9kQ2mZ7X9kQ2mZ7X9kQ2mZ7X9kQ2mZ7E7uI9oP2qW5e", // periodic block
		"Password123!Password123!Password12",           // repeated word block
		"abcabcabcabcabcabcabcabcabcabcab",             // short period
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",         // run
		"01234567890123456789012345678901",             // digit cycle
	}
	for _, k := range weak {
		if err := ValidateCustomerKey(k); err == nil {
			t.Errorf("predictable key %q accepted", k)
		}
	}
	strong := []string{
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcEE7uI9oP2qW5",
		"9f2c7a41b8e03d65f1a94c72e8b05d36a7f1c94e2b6085d3f7a1c9e4b25680d7f", // random-looking hex
		"bp_vK8mQ2zR7pL4wN9tY3sD6fG1hJ5kM8nB4cX7aS0dF3gH",
	}
	for _, k := range strong {
		if err := ValidateCustomerKey(k); err != nil {
			t.Errorf("strong key rejected: %v", err)
		}
	}
	for i := 0; i < 20; i++ {
		k, err := GenerateKey()
		if err != nil || !strings.HasPrefix(k, "bp_") || ValidateCustomerKey(k) != nil {
			t.Fatalf("generated key %q err=%v rejected by gate", k, err)
		}
	}
}

// A2-P1-02 round 2: 50 scattered failures through the shared bus
// identity must not lock out another customer's valid key, while
// guessing against one presented key is still braked.
func TestBrakeSharedIdentityDoesNotLockOtherCustomer(t *testing.T) {
	b := NewAuthBrake(newTestRedis(t))
	ctx := context.Background()
	for i := 0; i < 50; i++ {
		b.Fail(ctx, "creatorbot", fmt.Sprintf("wrong-key-%d", i))
	}
	if !b.Allowed(ctx, "creatorbot", "valid-customer-key") {
		t.Fatal("scattered failures locked out another customer's valid key")
	}
	if !b.Allowed(ctx, "", "valid-customer-key") {
		t.Fatal("valid key braked on empty source")
	}
	// Guessing one key: braked after MaxAuthFailures on any source.
	for i := 0; i < MaxAuthFailures; i++ {
		b.Fail(ctx, "", "guessed-key")
	}
	if b.Allowed(ctx, "", "guessed-key") || b.Allowed(ctx, "1.2.3.4", "guessed-key") {
		t.Fatal("guessing against one key not braked")
	}
	// Real source spray still trips the per-source counter.
	for i := 0; i < MaxAuthFailuresPerSource; i++ {
		b.Fail(ctx, "9.9.9.9", fmt.Sprintf("spray-%d", i))
	}
	if b.Allowed(ctx, "9.9.9.9", "another-key") {
		t.Fatal("per-source spray not braked")
	}
	if !b.Allowed(ctx, "8.8.8.8", "another-key") {
		t.Fatal("source brake leaked to another source")
	}
}

// A2-P2-03: sliding window — the minute boundary does not admit
// twice the limit.
func TestQuotaSlidingWindowBoundary(t *testing.T) {
	rdb := newTestRedis(t)
	ctx := context.Background()
	base := time.Unix(60*1000+59, 0) // last second of a minute
	for i := 0; i < 10; i++ {
		if err := ConsumeQuotaWithLimit(ctx, rdb, "keyhash", 10, base); err != nil {
			t.Fatalf("request %d in first window: %v", i, err)
		}
	}
	// 2 seconds later (next fixed window): fixed window would admit
	// 10 more; sliding estimate is 10*59/60 ~= 9.83, so at most 0-1.
	next := base.Add(2 * time.Second)
	admitted := 0
	for i := 0; i < 10; i++ {
		if err := ConsumeQuotaWithLimit(ctx, rdb, "keyhash", 10, next); err == nil {
			admitted++
		}
	}
	if admitted > 1 {
		t.Fatalf("boundary admitted %d extra, want <=1 (sliding window)", admitted)
	}
	// Retry-After is real and positive when exceeded.
	retry, err := ConsumeQuotaRetryAfter(ctx, rdb, "keyhash", 10, next)
	if err == nil || retry < 1 || retry > 60 {
		t.Fatalf("retry=%d err=%v, want 1..60 with quota error", retry, err)
	}
	// After a full minute the budget is back.
	if err := ConsumeQuotaWithLimit(ctx, rdb, "keyhash", 10, base.Add(61*time.Second)); err != nil {
		t.Fatalf("after window: %v", err)
	}
}

// A2-P2-14: list is capped/paginated and reports the total.
func TestListPageCapAndTotal(t *testing.T) {
	s := NewStore(newTestRedis(t), nil)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		key, err := GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateV2(ctx, CreateInput{Key: key, Owner: "proj-a",
			Plan: "free", Scopes: []string{"news"}}); err != nil {
			t.Fatal(err)
		}
	}
	page, total, err := s.ListPage(ctx, 0, 2)
	if err != nil || total != 5 || len(page) != 2 {
		t.Fatalf("page=%d total=%d err=%v, want 2/5", len(page), total, err)
	}
	page2, _, err := s.ListPage(ctx, 4, 10000) // limit clamped to cap
	if err != nil || len(page2) != 1 {
		t.Fatalf("last page=%d err=%v, want 1", len(page2), err)
	}
	if page[0].KeyID == page2[0].KeyID {
		t.Fatal("pages overlap")
	}
}
