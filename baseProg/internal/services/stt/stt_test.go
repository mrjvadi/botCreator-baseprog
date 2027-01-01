package stt

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// fakeWAV builds a minimal 16 kHz mono 16-bit WAV of the given
// duration with silent samples. All test audio is fake data.
func fakeWAV(durationMS int64) []byte {
	sampleRate := 16000
	dataBytes := int(durationMS) * sampleRate * 2 / 1000
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataBytes))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 1)
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(sampleRate*2))
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataBytes))
	return buf
}

func requestBody(t *testing.T, id string, durationMS int64) []byte {
	t.Helper()
	body, err := json.Marshal(Request{
		RequestID: id, Language: "fa", Format: "wav",
		DurationMS:  durationMS,
		AudioBase64: base64.StdEncoding.EncodeToString(fakeWAV(durationMS)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func newTestService(t *testing.T, engine Engine, grantMS int64) (*Service, Quota, string) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	quota := newRedisQuota(rdb)
	instance := strings.Repeat("a", 64)
	if grantMS > 0 {
		if _, err := quota.Grant(context.Background(), instance, grantMS); err != nil {
			t.Fatal(err)
		}
	}
	svc := New(Config{
		STTConfig: platformconfig.STTConfig{
			ServiceConfig: platformconfig.ServiceConfig{Enabled: true},
			Engine:        "fake", Workers: 2, QueueSize: 4, PerInstanceConcurrency: 2,
		},
		EngineOverride: engine,
		QuotaOverride:  quota,
	})
	return svc, quota, instance
}

func codeOf(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

func TestTranscribeFakeChargesQuotaOnce(t *testing.T) {
	engine := &FakeEngine{}
	svc, quota, instance := newTestService(t, engine, 10_000)
	resp, err := svc.Transcribe(context.Background(), instance, requestBody(t, "req-00000001", 3000))
	if err != nil {
		t.Fatal(err)
	}
	if resp.ModelVersion != FakeModelVersion || !strings.HasPrefix(resp.Text, "fake transcript") {
		t.Fatalf("fake transcript must be labeled: %+v", resp)
	}
	if resp.QuotaChargedMS != 3000 || resp.DurationMS != 3000 {
		t.Fatalf("charge = %d duration = %d, want 3000/3000", resp.QuotaChargedMS, resp.DurationMS)
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if bal != 7000 {
		t.Fatalf("balance = %d, want 7000", bal)
	}
	// Same request_id again: duplicate, no second charge, no call.
	if _, err := svc.Transcribe(context.Background(), instance, requestBody(t, "req-00000001", 3000)); codeOf(err) != CodeDuplicateRequest {
		t.Fatalf("duplicate err = %v, want duplicate_request", err)
	}
	bal, _ = quota.Balance(context.Background(), instance)
	if bal != 7000 || engine.Calls() != 1 {
		t.Fatalf("duplicate charged or ran: balance=%d calls=%d", bal, engine.Calls())
	}
}

func TestQuotaExhaustedFailsClosedBeforeEngine(t *testing.T) {
	engine := &FakeEngine{}
	svc, _, instance := newTestService(t, engine, 1000)
	if _, err := svc.Transcribe(context.Background(), instance, requestBody(t, "req-00000002", 3000)); codeOf(err) != CodeQuotaExceeded {
		t.Fatalf("err = %v, want quota_exceeded", err)
	}
	if engine.Calls() != 0 {
		t.Fatal("engine ran without quota")
	}
	// Zero balance instance (never granted) also fails closed.
	other := strings.Repeat("b", 64)
	if _, err := svc.Transcribe(context.Background(), other, requestBody(t, "req-00000003", 1000)); codeOf(err) != CodeQuotaExceeded {
		t.Fatalf("zero balance err = %v, want quota_exceeded", err)
	}
}

func TestInvalidInputConsumesNoQuota(t *testing.T) {
	engine := &FakeEngine{}
	svc, quota, instance := newTestService(t, engine, 10_000)
	cases := map[string][]byte{
		"bad json":       []byte(`{`),
		"identity field": []byte(`{"request_id":"req-00000010","format":"wav","duration_ms":1000,"audio_base64":"AAAA","instance_id":"x"}`),
		"bad language":   []byte(`{"request_id":"req-00000011","language":"en","format":"wav","duration_ms":1000,"audio_base64":"` + base64.StdEncoding.EncodeToString(fakeWAV(1000)) + `"}`),
		"bad format":     []byte(`{"request_id":"req-00000012","format":"flac","duration_ms":1000,"audio_base64":"AAAA"}`),
		"not audio":      []byte(`{"request_id":"req-00000013","format":"wav","duration_ms":1000,"audio_base64":"` + base64.StdEncoding.EncodeToString([]byte("not a wav file at all........")) + `"}`),
		"too long":       requestBody(t, "req-00000014", MaxDurationMS+1000),
		"underdeclared":  requestBody(t, "req-00000015", 1000), // body declares 1000, wav is 1000: replaced below
	}
	// Under-declared: declare 1000 ms but send 5000 ms of audio;
	// reserve basis must be the measured 5000.
	under, _ := json.Marshal(Request{
		RequestID: "req-00000015", Format: "wav", DurationMS: 1000,
		AudioBase64: base64.StdEncoding.EncodeToString(fakeWAV(5000)),
	})
	cases["underdeclared"] = under
	for name, body := range cases {
		if name == "underdeclared" {
			continue
		}
		if _, err := svc.Transcribe(context.Background(), instance, body); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if bal != 10_000 || engine.Calls() != 0 {
		t.Fatalf("invalid input consumed quota or ran engine: balance=%d calls=%d", bal, engine.Calls())
	}
	resp, err := svc.Transcribe(context.Background(), instance, cases["underdeclared"])
	if err != nil {
		t.Fatal(err)
	}
	if resp.QuotaChargedMS != 5000 {
		t.Fatalf("under-declared charge = %d, want measured 5000", resp.QuotaChargedMS)
	}
}

func TestServiceErrorAndTimeoutReleaseQuota(t *testing.T) {
	svc, quota, instance := newTestService(t, &FakeEngine{Fail: true}, 10_000)
	if _, err := svc.Transcribe(context.Background(), instance, requestBody(t, "req-00000020", 3000)); codeOf(err) != CodeUnavailable {
		t.Fatalf("err = %v, want unavailable", err)
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if bal != 10_000 {
		t.Fatalf("service error kept quota: balance=%d", bal)
	}
	// Retry same request_id after release is allowed.
	svc2, quota2, instance2 := newTestService(t, &FakeEngine{Delay: 300 * time.Millisecond}, 10_000)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := svc2.Transcribe(ctx, instance2, requestBody(t, "req-00000021", 3000)); codeOf(err) != CodeTimeout {
		t.Fatalf("err = %v, want timeout", err)
	}
	bal, _ = quota2.Balance(context.Background(), instance2)
	if bal != 10_000 {
		t.Fatalf("timeout kept quota: balance=%d", bal)
	}
}

func TestQueueFullAndPerInstanceFairness(t *testing.T) {
	engine := &FakeEngine{Delay: 250 * time.Millisecond}
	svc, quota, instance := newTestService(t, engine, 100_000)
	other := strings.Repeat("c", 64)
	if _, err := quota.Grant(context.Background(), other, 100_000); err != nil {
		t.Fatal(err)
	}
	// Per-instance cap is 2 and queue is 4 with 2 workers: flood one
	// instance, the third concurrent request is queue_full, while
	// another instance is still admitted.
	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = svc.Transcribe(context.Background(), instance,
				requestBody(t, "req-queue-000"+string(rune('1'+i)), 1000))
		}(i)
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := svc.Transcribe(context.Background(), other, requestBody(t, "req-queue-0009", 1000)); err != nil {
		t.Fatalf("other instance blocked by flooder: %v", err)
	}
	wg.Wait()
	full := 0
	for _, err := range errs {
		if codeOf(err) == CodeQueueFull {
			full++
		}
	}
	if full != 1 {
		t.Fatalf("queue_full count = %d, want 1 (errs=%v)", full, errs)
	}
	if st := svc.Stats(); st.Queued != 0 {
		t.Fatalf("queue not drained: %+v", st)
	}
}

func TestModelUnavailableFailsClosed(t *testing.T) {
	svc, quota, instance := newTestService(t, &unavailableEngine{reason: "test"}, 10_000)
	if _, err := svc.Transcribe(context.Background(), instance, requestBody(t, "req-00000030", 1000)); codeOf(err) != CodeModelUnavailable {
		t.Fatalf("err = %v, want model_unavailable", err)
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if bal != 10_000 {
		t.Fatalf("unavailable model consumed quota: %d", bal)
	}
}

func TestHandlerIdentityFromCallerOnly(t *testing.T) {
	svc, _, instance := newTestService(t, &FakeEngine{}, 10_000)
	body := requestBody(t, "req-00000040", 1000)
	// No caller, wrong identity, wrong scope, empty instance: all
	// forbidden before transcription.
	for name, ctx := range map[string]context.Context{
		"none":     context.Background(),
		"consumer": core.WithCaller(context.Background(), core.Caller{BusIdentity: "creatorbot", Instance: instance, Scope: Scope}),
		"admin":    core.WithCaller(context.Background(), core.Caller{BusIdentity: "admin-panel", Instance: instance, Scope: Scope}),
		"news":     core.WithCaller(context.Background(), core.Caller{BusIdentity: "news", Instance: instance, Scope: Scope}),
		"scope":    core.WithCaller(context.Background(), core.Caller{BusIdentity: "music", Instance: instance, Scope: "music.search"}),
		"instance": core.WithCaller(context.Background(), core.Caller{BusIdentity: "music", Scope: Scope}),
	} {
		if _, err := svc.transcribe(ctx, body); codeOf(err) != CodeForbidden {
			t.Fatalf("%s: err = %v, want forbidden", name, err)
		}
	}
	ctx := core.WithCaller(context.Background(), core.Caller{
		BusIdentity: "music", Instance: instance, Scope: Scope})
	out, err := svc.transcribe(ctx, body)
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(out, &resp); err != nil || resp.Text == "" {
		t.Fatalf("response = %s err=%v", out, err)
	}
}

func TestConcurrentReserveNeverOverspends(t *testing.T) {
	svc, quota, instance := newTestService(t, &FakeEngine{}, 5000)
	svc.perInst = 16
	svc.queueSize = 64
	var wg sync.WaitGroup
	results := make([]error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = svc.Transcribe(context.Background(), instance,
				requestBody(t, "req-conc-000"+string(rune('0'+i)), 1000))
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		if err == nil {
			ok++
		}
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if ok != 5 || bal != 0 {
		t.Fatalf("ok=%d balance=%d, want 5/0 (atomic reserve)", ok, bal)
	}
}

func TestAudioTooLarge(t *testing.T) {
	svc, _, instance := newTestService(t, &FakeEngine{}, 100_000)
	big := make([]byte, MaxAudioBytes+1)
	copy(big, fakeWAV(1000))
	body, _ := json.Marshal(Request{
		RequestID: "req-00000050", Format: "wav", DurationMS: 1000,
		AudioBase64: base64.StdEncoding.EncodeToString(big),
	})
	if _, err := svc.Transcribe(context.Background(), instance, body); codeOf(err) != CodeAudioTooLarge {
		t.Fatalf("err = %v, want audio_too_large", err)
	}
}
