package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"baseprog/internal/platform/apikeys"
)

// A2-P1-13 round 2: a raw key mistakenly supplied as key_id never
// lands in audit; only its hash does.
func TestAuditTargetNeverRawKey(t *testing.T) {
	raw := "bp_X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2E7uI"
	ctx := context.Background()
	empty := &fakeAuditor{}
	if got := auditTarget(ctx, empty, raw); got == raw || strings.Contains(got, "bp_") {
		t.Fatalf("auditTarget(raw) = %q, want hash", got)
	}
	if got := auditKeyTarget(ctx, empty, raw, ""); got != apikeys.HashID(raw) {
		t.Fatalf("auditKeyTarget(raw) = %q, want hash", got)
	}
	id := apikeys.HashID(raw)
	// Round 3: a 64-hex value with no indexed record is hashed,
	// never trusted as a key_id on shape alone.
	if got := auditTarget(ctx, empty, id); got != apikeys.HashID(id) {
		t.Fatalf("unrecorded 64-hex kept verbatim: %q", got)
	}
	recorded := &fakeAuditor{recorded: map[string]bool{id: true}}
	if got := auditTarget(ctx, recorded, id); got != id {
		t.Fatalf("recorded key_id changed: %q", got)
	}
	a := &fakeAuditor{}
	if _, err := runAudited(a, "op-1", "admin.keys.revoke", raw, func() (any, error) {
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, call := range a.calls {
		if strings.Contains(call, raw) {
			t.Fatalf("raw key in audit call: %s", call)
		}
	}
}

// A2-P1-13 round 2: audit before/after share one operation id and
// the after entry carries the real created key_id, not "generated".
func TestAuditOperationIDAndRealKeyID(t *testing.T) {
	realID := apikeys.HashID("some-generated-key")
	a := &fakeAuditor{recorded: map[string]bool{realID: true}}
	if _, err := runAuditedOp(a, "op-1", "admin.keys.create", "generated",
		func() (any, string, error) { return "ok", realID, nil }); err != nil {
		t.Fatal(err)
	}
	if len(a.calls) != 2 {
		t.Fatalf("calls=%v", a.calls)
	}
	opOf := func(call string) string {
		i := strings.Index(call, "op=")
		if i < 0 {
			return ""
		}
		return call[i+3:]
	}
	if opOf(a.calls[0]) == "" || opOf(a.calls[0]) != opOf(a.calls[1]) {
		t.Fatalf("operation id not shared: %v", a.calls)
	}
	if !strings.Contains(a.calls[1], realID) || strings.Contains(a.calls[1], "generated") {
		t.Fatalf("audit-after target not real key_id: %s", a.calls[1])
	}
}

// A2-P1-13 round 2: audit-after uses a fresh context with its own
// deadline; an operation that outlives the audit-before deadline
// still gets its audit-after entry.
func TestAuditAfterFreshContext(t *testing.T) {
	old := adminOpTimeout
	adminOpTimeout = 50 * time.Millisecond
	defer func() { adminOpTimeout = old }()
	a := &ctxAuditor{recorded: map[string]bool{apikeys.HashID("k"): true}}
	if _, err := runAuditedOp(a, "op-1", "admin.keys.create", "generated",
		func() (any, string, error) {
			time.Sleep(150 * time.Millisecond) // beyond one deadline
			return "ok", apikeys.HashID("k"), nil
		}); err != nil {
		t.Fatalf("audit-after lost to context expiry: %v", err)
	}
	if a.calls != 2 {
		t.Fatalf("audit calls=%d, want 2", a.calls)
	}
}

type ctxAuditor struct {
	calls    int
	recorded map[string]bool
}

func (a *ctxAuditor) HasIndexedRecord(_ context.Context, id string) bool {
	return a.recorded[id]
}

func (a *ctxAuditor) Audit(ctx context.Context, operator, action, target, result string) error {
	a.calls++
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}

// A2-P1-13 round 2: audit-after failure is explicit and recoverable
// (operation id + real key_id), never success.
func TestAuditAfterFailureRecoverable(t *testing.T) {
	realID := apikeys.HashID("created-key")
	a := &fakeAuditor{failAt: 2, recorded: map[string]bool{realID: true}}
	_, err := runAuditedOp(a, "op-1", "admin.keys.create", "generated",
		func() (any, string, error) { return "ok", realID, nil })
	var aerr *auditAfterError
	if !errors.As(err, &aerr) {
		t.Fatalf("err=%v, want auditAfterError", err)
	}
	if aerr.opID == "" || aerr.keyID != realID {
		t.Fatalf("recoverable info = %+v, want op id + %s", aerr, realID)
	}
	if !errors.Is(err, errAuditUnavailable) {
		t.Fatal("auditAfterError must match errAuditUnavailable")
	}
}

// A2-P2-04 round 2: non-string secrets and slices inside maps are
// masked recursively; chat ids are masked too.
func TestFriendlyConfigJSONRedactsAllTypes(t *testing.T) {
	cfg := map[string]any{
		"api_key":   12345678,
		"tokens":    []any{"fake-token-a", "fake-token-b"},
		"nested":    map[string]any{"password": []string{"fake-pass"}, "plain": "visible"},
		"chat_id":   -1001234567890,
		"BotToken":  map[string]any{"value": "fake-bot-token"},
		"TokenEnv":  "BOT_TOKEN",
		"plain_num": 42,
	}
	out, err := friendlyConfigJSON(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, leak := range []string{"12345678", "fake-token-a", "fake-token-b", "fake-pass", "1001234567890", "fake-bot-token"} {
		if strings.Contains(s, leak) {
			t.Fatalf("secret %q leaked in snapshot: %s", leak, s)
		}
	}
	if !strings.Contains(s, "visible") || !strings.Contains(s, "BOT_TOKEN") || !strings.Contains(s, "42") {
		t.Fatalf("non-secret values lost: %s", s)
	}
	// Struct form with slice/map secret fields.
	cfg2 := struct {
		APIKeys []string
		Secrets map[string]string
		ChatID  int64
		Plain   string
	}{APIKeys: []string{"fake-k1"}, Secrets: map[string]string{"a": "fake-s1"}, ChatID: 777001, Plain: "ok"}
	out, err = friendlyConfigJSON(cfg2)
	if err != nil {
		t.Fatal(err)
	}
	s = string(out)
	for _, leak := range []string{"fake-k1", "fake-s1", "777001"} {
		if strings.Contains(s, leak) {
			t.Fatalf("struct secret %q leaked: %s", leak, s)
		}
	}
}
