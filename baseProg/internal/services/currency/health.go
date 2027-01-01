package currency

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// healthTracker records per-provider success/failure activity into Redis
// and derives a healthy/degraded/stale/offline status from it. Redis-
// backed (not in-memory) on purpose: this platform supports splitting
// agents onto a ROLE=worker process separate from the ROLE=api process
// that serves the providers endpoint (see cmd/server/main.go) — in-memory
// state wouldn't be visible across that split, Redis already is the
// shared store every role can reach.
type healthTracker struct {
	rdb       *redis.Client
	providers providerIndex
	publish   Publisher
	// Thresholds from typed config (yaml + env override the same
	// fields in platform config), never re-read from env here, so
	// the yaml values actually take effect (B2-P1-14).
	staleMul        int
	offlineMul      int
	defaultInterval time.Duration
}

func newHealthTracker(rdb *redis.Client, providers providerIndex, publish Publisher) *healthTracker {
	return &healthTracker{rdb: rdb, providers: providers, publish: publish,
		staleMul: 3, offlineMul: 10, defaultInterval: time.Minute}
}

// configure applies typed-config thresholds; non-positive values are
// rejected to the defaults, never a degenerate always-healthy gate.
func (h *healthTracker) configure(staleMul, offlineMul int, defaultInterval time.Duration) {
	if staleMul > 0 {
		h.staleMul = staleMul
	}
	if offlineMul > h.staleMul {
		h.offlineMul = offlineMul
	}
	if defaultInterval > 0 {
		h.defaultInterval = defaultInterval
	}
}

func healthKey(providerID string) string { return "currency:health:" + providerID }

// recordScript does the increment-on-outcome + field update in one round
// trip — the same shape as store.go's upsertScript (HINCRBY/HSET, one Run
// call) rather than a separate GET-then-SET or INCR-then-HSET pair, per
// this repo's Redis convention: bundle related writes into one atomic
// Lua call instead of several round trips. It also returns the hash's
// resulting fields in the same call, so the caller can derive a fresh
// status without a second read. latency == "-1" (noLatency) means "don't
// touch latency_ms this call" — used by per-message success recordings
// (see wallex_ws.go/tabdeal_ws.go's handleEvent/handleMessage), which
// have no per-message latency to report and would otherwise clobber the
// real connect-time latency recorded once at subscribe time.
var recordScript = redis.NewScript(`
local key = KEYS[1]
local ok = ARGV[1]
local now = ARGV[2]
local latency = ARGV[3]
local errMsg = ARGV[4]
local ttl = ARGV[5]
if ok == "1" then
	redis.call('HINCRBY', key, 'success_count', 1)
	redis.call('HSET', key, 'last_activity', now)
	if latency ~= "-1" then
		redis.call('HSET', key, 'latency_ms', latency)
	end
else
	redis.call('HINCRBY', key, 'error_count', 1)
	redis.call('HSET', key, 'last_failure', now, 'last_error', errMsg)
end
redis.call('EXPIRE', key, ttl)
return redis.call('HGETALL', key)
`)

// noLatency is passed to record() by callers with no meaningful
// per-call latency to report (see recordScript's doc comment).
const noLatency time.Duration = -1

// healthSnapshot is one provider's raw recorded state, parsed from the
// Redis hash's field list.
type healthSnapshot struct {
	LastActivity time.Time
	LastFailure  time.Time
	LastError    string
	LatencyMS    int64
	SuccessCount uint64
	ErrorCount   uint64
	PrevStatus   string // last status record() computed and wrote back — see record()'s transition-detection, not derived, just the last written value
}

func parseHealthFields(fields []any) healthSnapshot {
	m := make(map[string]string, len(fields)/2)
	for i := 0; i+1 < len(fields); i += 2 {
		k, _ := fields[i].(string)
		v, _ := fields[i+1].(string)
		m[k] = v
	}
	var s healthSnapshot
	if n, err := strconv.ParseInt(m["last_activity"], 10, 64); err == nil && n > 0 {
		s.LastActivity = time.Unix(n, 0).UTC()
	}
	if n, err := strconv.ParseInt(m["last_failure"], 10, 64); err == nil && n > 0 {
		s.LastFailure = time.Unix(n, 0).UTC()
	}
	s.LastError = m["last_error"]
	s.LatencyMS, _ = strconv.ParseInt(m["latency_ms"], 10, 64)
	s.SuccessCount, _ = strconv.ParseUint(m["success_count"], 10, 64)
	s.ErrorCount, _ = strconv.ParseUint(m["error_count"], 10, 64)
	s.PrevStatus = m["prev_status"]
	return s
}

// sanitizeErrorText makes an upstream error safe to store and show:
// credential-shaped query/header values are masked and the text is
// capped. A dial error can embed the full socket URL — biquote's
// connection token rides in its query — and last_error is served back
// on the providers endpoint, so the raw error must never land there
// (B2-P1-09).
var (
	errorAuthPattern   = regexp.MustCompile(`(?i)authorization\s*[:=]\s*(bearer\s+)?[^\s"'\\]+`)
	errorSecretPattern = regexp.MustCompile(`(?i)(token|api[_-]?key|secret|password|passwd|id)=[^&\s"'\\]+`)
	errorBearerPattern = regexp.MustCompile(`(?i)bearer\s+[^\s"'\\]+`)
)

const maxStoredErrorLen = 512

func sanitizeErrorText(msg string) string {
	msg = errorAuthPattern.ReplaceAllString(msg, "Authorization=[redacted]")
	msg = errorSecretPattern.ReplaceAllString(msg, "$1=[redacted]")
	msg = errorBearerPattern.ReplaceAllString(msg, "Bearer [redacted]")
	msg = strings.TrimSpace(msg)
	if len(msg) > maxStoredErrorLen {
		msg = msg[:maxStoredErrorLen] + "…"
	}
	return msg
}

// record logs one activity/failure event for providerID, then, if the
// derived status changed since the last write, publishes
// currency.provider.status_changed.v1. The previous status is read back
// from the same Redis hash (the "prev_status" field, written by the
// previous record() call), not an in-process map — this platform
// supports splitting agents onto a ROLE=worker process separate from the
// ROLE=api process, so a purely in-memory previous-status map wouldn't
// actually be visible across that split; Redis is. The write-back only
// costs a second round trip on an actual transition (rare), not on every
// call. Errors from either Redis round trip are logged, never returned —
// health tracking must not be able to break the ingestion path it's
// observing (same non-fatal philosophy as store.go's recordHistory).
func (h *healthTracker) record(ctx context.Context, providerID string, ok bool, latency time.Duration, errMsg string) {
	if h == nil || h.rdb == nil {
		return
	}
	okArg := "0"
	if ok {
		okArg = "1"
	}
	latencyArg := "-1"
	if latency >= 0 {
		latencyArg = strconv.FormatInt(latency.Milliseconds(), 10)
	}
	res, err := recordScript.Run(ctx, h.rdb, []string{healthKey(providerID)},
		okArg, time.Now().Unix(), latencyArg, sanitizeErrorText(errMsg), int64(quoteHashTTL/time.Second)).Result()
	if err != nil {
		log.Printf("currency: health record %q: %v", providerID, err)
		return
	}
	fields, ok2 := res.([]any)
	if !ok2 {
		return
	}
	snap := parseHealthFields(fields)
	status := h.deriveStatus(providerID, snap)

	if snap.PrevStatus != status {
		// Atomic transition claim (B2-P2-01): only the process that
		// CAS-swaps prev_status publishes, so concurrent recorders
		// cannot double-publish or lose the transition.
		swapped, err := prevStatusCAS.Run(ctx, h.rdb, []string{healthKey(providerID)}, snap.PrevStatus, status).Int64()
		if err != nil {
			log.Printf("currency: health record %q: prev_status CAS: %v", providerID, err)
			return
		}
		if swapped == 1 && snap.PrevStatus != "" {
			h.publishStatusChanged(providerID, snap.PrevStatus, status)
		}
	}
}

// deriveStatus applies fixed thresholds (as a multiplier of the
// provider's own poll/reconnect interval, since a poll provider and a
// websocket provider have very different natural activity cadences) to
// decide healthy/degraded/stale/offline. A provider absent from the
// registry (or with no configured interval) falls back to
// CURRENCY_HEALTH_DEFAULT_INTERVAL rather than producing a degenerate
// always-offline result from a zero interval.
func (h *healthTracker) deriveStatus(providerID string, snap healthSnapshot) string {
	if snap.LastActivity.IsZero() {
		return "offline"
	}
	interval := time.Duration(0)
	if p, ok := h.providers.find(providerID); ok {
		interval = p.Interval()
	}
	if interval <= 0 {
		interval = h.defaultInterval
		if interval <= 0 {
			interval = time.Minute
		}
	}
	staleMul, offlineMul := h.staleMul, h.offlineMul
	if staleMul <= 0 {
		staleMul = 3
	}
	if offlineMul <= staleMul {
		offlineMul = staleMul + 1
	}

	age := time.Since(snap.LastActivity)
	if age < -5*time.Minute {
		// Future activity beyond the 5m clock-skew tolerance is degraded,
		// never proof of health (B2-P2-01 wave2).
		return "degraded"
	}
	switch {
	case age <= interval*time.Duration(staleMul):
		if !snap.LastFailure.IsZero() && snap.LastFailure.After(snap.LastActivity) {
			return "degraded"
		}
		return "healthy"
	case age <= interval*time.Duration(offlineMul):
		return "stale"
	default:
		return "offline"
	}
}

// Snapshot reads one provider's current state directly (no write) — used
// by the providers endpoint, a plain HGETALL since a read has no
// compound-operation/atomicity need the way record()'s write does.
func (h *healthTracker) Snapshot(ctx context.Context, providerID string) (healthSnapshot, error) {
	if h == nil || h.rdb == nil {
		return healthSnapshot{}, nil
	}
	res, err := h.rdb.HGetAll(ctx, healthKey(providerID)).Result()
	if err != nil {
		return healthSnapshot{}, fmt.Errorf("currency: health snapshot %q: %w", providerID, err)
	}
	fields := make([]any, 0, len(res)*2)
	for k, v := range res {
		fields = append(fields, k, v)
	}
	return parseHealthFields(fields), nil
}

// Status is the read-path equivalent of deriveStatus, exposed for the
// providers handler (which already has a fresh Snapshot in hand and
// shouldn't have to go through record() just to classify it).
func (h *healthTracker) Status(providerID string, snap healthSnapshot) string {
	return h.deriveStatus(providerID, snap)
}

func (h *healthTracker) publishStatusChanged(providerID, from, to string) {
	if h.publish == nil {
		return
	}
	data, err := marshalEventV1(providerID, providerStatusChangedV1{
		Provider: providerID,
		From:     from,
		To:       to,
	})
	if err != nil {
		return
	}
	if err := h.publish("currency.provider.status_changed.v1", data); err != nil {
		log.Printf("currency: publish provider status %s: %v", providerID, err)
	}
}

var prevStatusCAS = redis.NewScript(`
local cur = redis.call('HGET', KEYS[1], 'prev_status')
if cur == false then cur = '' end
if cur ~= ARGV[1] then return 0 end
redis.call('HSET', KEYS[1], 'prev_status', ARGV[2])
return 1
`)
