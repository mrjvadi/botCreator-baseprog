package apikeys

import (
	"context"
	"strings"
	"testing"
)

// Round 4 P2: a short safe-looking name no longer stays verbatim in
// the audit guard. Every user-controlled target without an indexed
// record is hashed at any length; only fixed internal names and a
// real indexed key_id stay.
func TestStoreAuditGuardHashesShortUserNames(t *testing.T) {
	rdb := newTestRedis(t)
	s := NewStore(rdb, nil)
	ctx := context.Background()
	op := "0123456789abcdef0123456789abcdef"

	userControlled := []string{
		"mysecret1", "short-key", "a", "currency/symbols",
		"currency/evil-secret", "unknownservice", "news/evil",
		strings.Repeat("safe-name-", 4), // 40 chars, safe-looking
		"mysecret1 op=" + op,
	}
	fixed := []string{
		"keys", "legacy", "generated", "currency",
		"currency/symbol-create", "currency/tgju-fetcher",
		"currency/chart-stats", "keys op=" + op,
	}
	for _, target := range append(append([]string{}, userControlled...), fixed...) {
		if err := s.Audit(ctx, "op-1", "admin.test", target, "requested"); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := s.AuditEntries(ctx, 100)
	if err != nil || len(entries) != len(userControlled)+len(fixed) {
		t.Fatalf("entries=%d err=%v", len(entries), err)
	}
	lines := map[string]bool{}
	for _, e := range entries {
		lines[e["target"].(string)] = true
	}
	for _, raw := range userControlled {
		core := strings.TrimSuffix(raw, " op="+op)
		if lines[core] || lines[core+" op="+op] {
			t.Fatalf("user-controlled target %q verbatim in audit: %v", raw, lines)
		}
		want := HashID(core)
		if strings.HasSuffix(raw, " op="+op) {
			want += " op=" + op
		}
		if !lines[want] {
			t.Fatalf("user-controlled target %q not hashed in audit: %v", raw, lines)
		}
	}
	for _, name := range fixed {
		if !lines[name] {
			t.Fatalf("fixed internal target %q not preserved: %v", name, lines)
		}
	}
}
