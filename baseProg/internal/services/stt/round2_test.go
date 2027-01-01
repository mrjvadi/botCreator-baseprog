package stt

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	platformconfig "baseprog/internal/platform/config"
)

// Round 2 permanent probes for the checkpoint 100 REJECT defects:
// forged WAV header quota bypass, compressed settle below declared,
// config caps above the law, and cancellation holding voice, worker,
// slot, and quota until the request timeout.

func bodyFor(id, format string, declaredMS int64, audio []byte) []byte {
	body, _ := json.Marshal(Request{
		RequestID: id, Language: "fa", Format: format,
		DurationMS:  declaredMS,
		AudioBase64: base64.StdEncoding.EncodeToString(audio),
	})
	return body
}

// oggPage builds one CRC-valid Ogg page carrying whole packets.
func oggPage(serial, seq uint32, headerType byte, granule int64, packets [][]byte) []byte {
	var segs []byte
	bodyLen := 0
	for _, p := range packets {
		n := len(p)
		for n >= 255 {
			segs = append(segs, 255)
			n -= 255
		}
		segs = append(segs, byte(n))
		bodyLen += len(p)
	}
	page := make([]byte, 27+len(segs)+bodyLen)
	copy(page[0:4], "OggS")
	page[5] = headerType
	binary.LittleEndian.PutUint64(page[6:], uint64(granule))
	binary.LittleEndian.PutUint32(page[14:], serial)
	binary.LittleEndian.PutUint32(page[18:], seq)
	page[26] = byte(len(segs))
	copy(page[27:], segs)
	off := 27 + len(segs)
	for _, p := range packets {
		copy(page[off:], p)
		off += len(p)
	}
	binary.LittleEndian.PutUint32(page[22:], oggCRC(page))
	return page
}

// fakeOggOpus builds a structurally valid Ogg Opus stream of
// packetCount 20 ms packets of packetBytes each (TOC config 9, SILK
// wideband 20 ms), pre-skip 312 samples like a real encoder.
func fakeOggOpus(packetCount, packetBytes int) []byte {
	head := make([]byte, 19)
	copy(head[0:8], "OpusHead")
	head[8] = 1
	head[9] = 1
	binary.LittleEndian.PutUint16(head[10:], 312)
	binary.LittleEndian.PutUint32(head[12:], 48000)
	tags := []byte("OpusTags\x00\x00\x00\x00\x00\x00\x00\x00")
	out := oggPage(7, 0, 0x02, 0, [][]byte{head})
	out = append(out, oggPage(7, 1, 0, 0, [][]byte{tags})...)
	seq := uint32(2)
	const perPage = 50
	for done := 0; done < packetCount; {
		n := perPage
		if packetCount-done < n {
			n = packetCount - done
		}
		packets := make([][]byte, n)
		for i := range packets {
			p := make([]byte, packetBytes)
			p[0] = 9 << 3 // config 9: 20 ms frame, code 0
			packets[i] = p
		}
		done += n
		granule := int64(done)*960 - 312
		var ht byte
		if done == packetCount {
			ht = 0x04
		}
		out = append(out, oggPage(7, seq, ht, granule, packets)...)
		seq++
	}
	return out
}

func fakeMP3(frames int) []byte {
	// MPEG1 Layer III, 64 kbit/s, 44100 Hz: 1152 samples and
	// 144*64000/44100 = 208 bytes per frame.
	header := []byte{0xFF, 0xFB, 0x50, 0x00}
	out := make([]byte, 0, frames*208)
	for i := 0; i < frames; i++ {
		frame := make([]byte, 208)
		copy(frame, header)
		out = append(out, frame...)
	}
	return out
}

func TestForgedWAVHeaderRejectedNoQuota(t *testing.T) {
	engine := &FakeEngine{}
	svc, quota, instance := newTestService(t, engine, 100_000)
	// 10000 ms of real samples, byteRate forged 100x: the old code
	// settled 100 and reserved 1000 when declared 1000.
	forged := fakeWAV(10_000)
	binary.LittleEndian.PutUint32(forged[28:], 16000*2*100)
	for _, declared := range []int64{10_000, 1000} {
		_, err := svc.Transcribe(context.Background(), instance,
			bodyFor("req-forge-0001", "wav", declared, forged))
		if codeOf(err) != CodeInvalidAudio {
			t.Fatalf("declared %d: err = %v, want invalid_audio", declared, err)
		}
	}
	// Inconsistent blockAlign and truncated data are also rejected.
	badAlign := fakeWAV(3000)
	binary.LittleEndian.PutUint16(badAlign[32:], 4)
	if _, err := svc.Transcribe(context.Background(), instance,
		bodyFor("req-forge-0002", "wav", 3000, badAlign)); codeOf(err) != CodeInvalidAudio {
		t.Fatalf("blockAlign: err = %v, want invalid_audio", err)
	}
	truncated := fakeWAV(3000)[:44+1000]
	if _, err := svc.Transcribe(context.Background(), instance,
		bodyFor("req-forge-0003", "wav", 3000, truncated)); codeOf(err) != CodeInvalidAudio {
		t.Fatalf("truncated: err = %v, want invalid_audio", err)
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if bal != 100_000 || engine.Calls() != 0 {
		t.Fatalf("forged header consumed quota or ran engine: balance=%d calls=%d", bal, engine.Calls())
	}
}

func TestSettleNeverBelowDeclaredOrReal(t *testing.T) {
	engine := &FakeEngine{}
	svc, quota, instance := newTestService(t, engine, 500_000)
	// Checkpoint 100 probe: ogg declared 60000, about 45000 bytes.
	// Real packet duration is 60000 ms; settle must be 60000, not
	// the old 12 kbit/s floor value 30000.
	ogg := fakeOggOpus(3000, 15)
	if len(ogg) < 40_000 || len(ogg) > 55_000 {
		t.Fatalf("ogg fixture size = %d, want about 45000", len(ogg))
	}
	resp, err := svc.Transcribe(context.Background(), instance,
		bodyFor("req-ogg-000001", "ogg", 60_000, ogg))
	if err != nil {
		t.Fatal(err)
	}
	if resp.QuotaChargedMS != 60_000 {
		t.Fatalf("ogg settle = %d, want 60000 (never below declared/real)", resp.QuotaChargedMS)
	}
	// Under-declared compressed audio charges the real duration.
	resp, err = svc.Transcribe(context.Background(), instance,
		bodyFor("req-ogg-000002", "opus", 1000, fakeOggOpus(3000, 15)))
	if err != nil {
		t.Fatal(err)
	}
	// Real duration is 3000 packets of 20 ms minus the 312-sample
	// pre-skip: 59994 ms, charged in full despite declaring 1000.
	if resp.QuotaChargedMS != 59_994 {
		t.Fatalf("under-declared ogg settle = %d, want real 59994", resp.QuotaChargedMS)
	}
	// Declared above measured WAV still settles at the declaration.
	resp, err = svc.Transcribe(context.Background(), instance,
		bodyFor("req-wav-000001", "wav", 10_000, fakeWAV(3000)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.QuotaChargedMS != 10_000 {
		t.Fatalf("wav settle = %d, want declared 10000", resp.QuotaChargedMS)
	}
	// MP3: 100 frames at 44100 Hz is ceil(115200*1000/44100)=2613 ms.
	resp, err = svc.Transcribe(context.Background(), instance,
		bodyFor("req-mp3-000001", "mp3", 1000, fakeMP3(100)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.QuotaChargedMS != 2613 {
		t.Fatalf("mp3 settle = %d, want real 2613", resp.QuotaChargedMS)
	}
	resp, err = svc.Transcribe(context.Background(), instance,
		bodyFor("req-mp3-000002", "mp3", 5000, fakeMP3(100)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.QuotaChargedMS != 5000 {
		t.Fatalf("mp3 settle = %d, want declared 5000", resp.QuotaChargedMS)
	}
	bal, _ := quota.Balance(context.Background(), instance)
	want := int64(500_000 - 60_000 - 59_994 - 10_000 - 2613 - 5000)
	if bal != want {
		t.Fatalf("balance = %d, want %d", bal, want)
	}
}

func TestUnreadableCompressedDurationFailsClosed(t *testing.T) {
	engine := &FakeEngine{}
	svc, quota, instance := newTestService(t, engine, 100_000)
	fakeOgg := make([]byte, 45_000)
	copy(fakeOgg, "OggS")
	fakeMP3 := make([]byte, 45_000)
	copy(fakeMP3, "ID3")
	for name, body := range map[string][]byte{
		"ogg padding": bodyFor("req-fake-00001", "ogg", 60_000, fakeOgg),
		"mp3 padding": bodyFor("req-fake-00002", "mp3", 60_000, fakeMP3),
	} {
		if _, err := svc.Transcribe(context.Background(), instance, body); codeOf(err) != CodeInvalidAudio {
			t.Fatalf("%s: err = %v, want invalid_audio fail-closed", name, err)
		}
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if bal != 100_000 || engine.Calls() != 0 {
		t.Fatalf("unreadable audio consumed quota or ran engine: balance=%d calls=%d", bal, engine.Calls())
	}
}

func TestConfigCapsClampedToLaw(t *testing.T) {
	// Checkpoint 100 probe: Workers 100, QueueSize 10000,
	// PerInstanceConcurrency 1000 must not run above cores/64/4.
	svc := New(Config{
		STTConfig: platformconfig.STTConfig{
			ServiceConfig:          platformconfig.ServiceConfig{Enabled: true},
			Engine:                 "fake",
			Workers:                100,
			QueueSize:              10_000,
			PerInstanceConcurrency: 1000,
		},
		EngineOverride: &FakeEngine{},
	})
	st := svc.Stats()
	if st.Workers != runtime.GOMAXPROCS(0) || st.QueueSize != 64 || st.PerInstance != 4 {
		t.Fatalf("caps = workers %d queue %d per_instance %d, want cores=%d queue=64 per_instance=4",
			st.Workers, st.QueueSize, st.PerInstance, runtime.GOMAXPROCS(0))
	}
	// Defaults are exactly the law caps; smaller values are kept.
	svc = New(Config{
		STTConfig:      platformconfig.STTConfig{Engine: "fake"},
		EngineOverride: &FakeEngine{},
	})
	if st = svc.Stats(); st.Workers != runtime.GOMAXPROCS(0) || st.QueueSize != 64 || st.PerInstance != 4 {
		t.Fatalf("defaults = %+v, want cores/64/4", st)
	}
	svc = New(Config{
		STTConfig: platformconfig.STTConfig{
			Engine: "fake", Workers: 1, QueueSize: 4, PerInstanceConcurrency: 2},
		EngineOverride: &FakeEngine{},
	})
	if st = svc.Stats(); st.Workers != 1 || st.QueueSize != 4 || st.PerInstance != 2 {
		t.Fatalf("smaller config not kept: %+v", st)
	}
}

const hangOnceWorkerScript = `import json, os, sys
print(json.dumps({"ready": True}), flush=True)
for line in sys.stdin:
    req = json.loads(line)
    marker = os.environ["FAKE_WORKER_MARKER"]
    if not os.path.exists(marker):
        open(marker, "w").write(req["audio_path"])
        import time; time.sleep(30)
        print(json.dumps({"text": "late"}), flush=True)
    else:
        print(json.dumps({"text": "fake worker transcript"}), flush=True)
`

func TestCancelKillsWorkerAndFreesEverythingImmediately(t *testing.T) {
	modelPath, sum := writeFakeModel(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "hang_once_worker.py")
	if err := os.WriteFile(script, []byte(hangOnceWorkerScript), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "seen.txt")
	t.Setenv("FAKE_WORKER_MARKER", marker)
	tempDir := filepath.Join(dir, "tmp")
	if err := os.Mkdir(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}
	engine, err := newWorkerPool([]string{"python3", script}, modelPath, sum, "fake-v1", tempDir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	svc, quota, instance := newTestService(t, engine, 100_000)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, err = svc.Transcribe(ctx, instance, requestBody(t, "req-cancel-001", 1000))
	elapsed := time.Since(start)
	if codeOf(err) != CodeTimeout {
		t.Fatalf("cancel err = %v, want timeout code", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("cancel took %v, want immediate (checkpoint 100 held 25.02s)", elapsed)
	}
	// Voice zeroed/deleted, slot freed, reservation released, worker
	// killed (pool not ready until a fresh worker starts).
	entries, _ := os.ReadDir(tempDir)
	if len(entries) != 0 {
		t.Fatalf("voice temp survived cancel: %v", entries)
	}
	if st := svc.Stats(); st.Queued != 0 {
		t.Fatalf("queue slot held after cancel: %+v", st)
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if bal != 100_000 {
		t.Fatalf("quota held after cancel: balance=%d", bal)
	}
	pool, ok := engine.(*workerPool)
	if !ok {
		t.Fatal("engine is not a worker pool")
	}
	pool.mu.Lock()
	killed := len(pool.workers) == 1 && pool.workers[0] != nil && !pool.workers[0].ready.Load()
	pool.mu.Unlock()
	if !killed {
		t.Fatal("hanging worker not killed on cancel")
	}
	// The next request starts a fresh worker and succeeds; the same
	// request_id may retry because the reservation was released.
	resp, err := svc.Transcribe(context.Background(), instance, requestBody(t, "req-cancel-001", 1000))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "fake worker transcript" || resp.QuotaChargedMS != 1000 {
		t.Fatalf("retry after cancel = %+v", resp)
	}
	bal, _ = quota.Balance(context.Background(), instance)
	if bal != 99_000 {
		t.Fatalf("balance after retry = %d, want 99000", bal)
	}
}

func TestCancelWhileQueuedFreesQuotaImmediately(t *testing.T) {
	engine := &FakeEngine{Delay: 600 * time.Millisecond}
	svc, quota, instance := newTestService(t, engine, 100_000)
	svc.workers = 1
	svc.sem = make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		_, err := svc.Transcribe(context.Background(), instance, requestBody(t, "req-queue-c01", 1000))
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, err := svc.Transcribe(ctx, instance, requestBody(t, "req-queue-c02", 1000))
	if elapsed := time.Since(start); elapsed > 400*time.Millisecond {
		t.Fatalf("queued cancel took %v, want immediate", elapsed)
	}
	if codeOf(err) != CodeTimeout {
		t.Fatalf("queued cancel err = %v, want timeout code", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	bal, _ := quota.Balance(context.Background(), instance)
	if bal != 99_000 {
		t.Fatalf("balance = %d, want 99000 (only the completed request charged)", bal)
	}
	if st := svc.Stats(); st.Queued != 0 {
		t.Fatalf("queue not drained: %+v", st)
	}
}

func TestConcurrentQuotaReserveNeverOverspends(t *testing.T) {
	_, quota, instance := newTestService(t, &FakeEngine{}, 5000)
	var wg sync.WaitGroup
	results := make([]error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = quota.Reserve(context.Background(), instance,
				"req-conc-000"+string(rune('0'+i)), 1000)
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
	if !strings.HasPrefix(instance, "a") {
		t.Fatal("fixture instance changed")
	}
}
