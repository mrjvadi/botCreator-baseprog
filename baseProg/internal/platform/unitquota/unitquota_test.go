package unitquota

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
)

// Round 3 (checkpoint 106): refunding on a cancelled request
// context still returns the reservation instead of leaking it.
func TestRound3RefundOnCancelledContext(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	q := New(redis.NewClient(&redis.Options{Addr: mr.Addr()}))
	caller := core.Caller{Owner: "proj", KeyID: "key1"}
	ctx := context.Background()
	if _, err := q.Reserve(ctx, "links", caller, 1, 10); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	q.Refund(cancelled, "links", caller, 1)
	used, err := q.Used(ctx, "links", caller)
	if err != nil || used != 0 {
		t.Fatalf("used after cancelled refund = %d %v, want 0", used, err)
	}
}
