package stt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeWorkerScript is a simulator worker process speaking the same
// JSON-lines protocol as worker/tinyasr_worker.py, without the GPL
// binding or a real model. It records the voice path it was given so
// the test can prove the temp voice file is deleted afterwards.
const fakeWorkerScript = `import json, os, sys
print(json.dumps({"ready": True}), flush=True)
for line in sys.stdin:
    req = json.loads(line)
    with open(os.environ["FAKE_WORKER_SEEN"], "a") as f:
        f.write(req["audio_path"] + "\n")
    if os.environ.get("FAKE_WORKER_FAIL"):
        print(json.dumps({"error": "simulated failure"}), flush=True)
    elif os.environ.get("FAKE_WORKER_HANG"):
        import time; time.sleep(30)
        print(json.dumps({"text": "late"}), flush=True)
    else:
        print(json.dumps({"text": "fake worker transcript"}), flush=True)
`

func writeFakeModel(t *testing.T) (path, sum string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "fa-v2.tzf")
	if err := os.WriteFile(path, []byte("fake model bytes, not a real model"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte("fake model bytes, not a real model"))
	return path, hex.EncodeToString(h[:])
}

func TestWorkerPoolTranscribesAndDeletesVoice(t *testing.T) {
	modelPath, sum := writeFakeModel(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "fake_worker.py")
	if err := os.WriteFile(script, []byte(fakeWorkerScript), 0o600); err != nil {
		t.Fatal(err)
	}
	seen := filepath.Join(dir, "seen.txt")
	t.Setenv("FAKE_WORKER_SEEN", seen)
	tempDir := filepath.Join(dir, "tmp")
	if err := os.Mkdir(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}
	engine, err := newWorkerPool([]string{"python3", script}, modelPath, sum, "fake-v1", tempDir, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if !engine.Ready() || engine.ModelVersion() != "fake-v1" {
		t.Fatalf("pool not ready: ready=%v version=%q", engine.Ready(), engine.ModelVersion())
	}
	text, err := engine.Transcribe(context.Background(), fakeWAV(1000), "wav", "fa")
	if err != nil {
		t.Fatal(err)
	}
	if text != "fake worker transcript" {
		t.Fatalf("text = %q", text)
	}
	raw, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	voicePath := strings.TrimSpace(string(raw))
	if voicePath == "" {
		t.Fatal("worker saw no voice path")
	}
	if _, err := os.Stat(voicePath); !os.IsNotExist(err) {
		t.Fatalf("voice temp file survived: %s", voicePath)
	}
	entries, _ := os.ReadDir(tempDir)
	if len(entries) != 0 {
		t.Fatalf("temp dir not empty after request: %v", entries)
	}
}

func TestWorkerPoolModelGatesFailClosed(t *testing.T) {
	modelPath, sum := writeFakeModel(t)
	cases := []struct {
		name    string
		command []string
		path    string
		sha     string
		version string
	}{
		{"no command", nil, modelPath, sum, "v1"},
		{"no path", []string{"python3"}, "", sum, "v1"},
		{"short hash", []string{"python3"}, modelPath, "aaec798b", "v1"},
		{"no version", []string{"python3"}, modelPath, sum, ""},
		{"missing file", []string{"python3"}, filepath.Join(t.TempDir(), "nope.tzf"), sum, "v1"},
		{"hash mismatch", []string{"python3"}, modelPath, strings.Repeat("0", 64), "v1"},
	}
	for _, tc := range cases {
		engine, err := newWorkerPool(tc.command, tc.path, tc.sha, tc.version, t.TempDir(), 1)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if engine.Ready() {
			t.Fatalf("%s: engine ready, want unavailable", tc.name)
		}
		if _, err := engine.Transcribe(context.Background(), fakeWAV(100), "wav", "fa"); err == nil {
			t.Fatalf("%s: transcription succeeded without model", tc.name)
		}
		engine.Close()
	}
}

func TestWorkerTimeoutKillsWorkerAndDeletesVoice(t *testing.T) {
	modelPath, sum := writeFakeModel(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "fake_worker.py")
	if err := os.WriteFile(script, []byte(fakeWorkerScript), 0o600); err != nil {
		t.Fatal(err)
	}
	seen := filepath.Join(dir, "seen.txt")
	t.Setenv("FAKE_WORKER_SEEN", seen)
	t.Setenv("FAKE_WORKER_HANG", "1")
	tempDir := filepath.Join(dir, "tmp")
	os.Mkdir(tempDir, 0o700)
	engine, err := newWorkerPool([]string{"python3", script}, modelPath, sum, "fake-v1", tempDir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := engine.Transcribe(ctx, fakeWAV(1000), "wav", "fa"); err == nil {
		t.Fatal("hanging worker must time out")
	}
	entries, _ := os.ReadDir(tempDir)
	if len(entries) != 0 {
		t.Fatalf("voice temp survived timeout: %v", entries)
	}
}
