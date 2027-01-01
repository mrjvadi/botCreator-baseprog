package stt

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"baseprog/internal/platform/diskcap"
)

// workerPool is the central TinyASR engine: N separate worker
// processes, each with its own loaded model and threads=1 fixed in
// the worker script (STT-05). Parallelism is more workers, never
// more threads. A crashed worker fails only its own request and is
// replaced lazily; the pool never fabricates a transcript.
type workerPool struct {
	command      []string
	modelPath    string
	modelVersion string
	tempDir      string
	size         int

	mu      sync.Mutex
	workers []*workerProc
	next    int
	closed  bool
}

type workerProc struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	ready  bool
}

type workerRequest struct {
	AudioPath string `json:"audio_path"`
	Format    string `json:"format"`
	Language  string `json:"language"`
}

type workerResponse struct {
	Ready bool   `json:"ready,omitempty"`
	Text  string `json:"text,omitempty"`
	Error string `json:"error,omitempty"`
}

// newWorkerPool verifies the model file before any worker starts:
// path, full pinned SHA256, version, and worker command must all be
// present, the file must fit the 2 GB per-service disk cap, and its
// hash must match exactly. Anything else is unavailable fail-closed
// with the reason named; no download is attempted (STT-09).
func newWorkerPool(command []string, modelPath, modelSHA256, modelVersion, tempDir string, size int) (Engine, error) {
	if len(command) == 0 {
		return &unavailableEngine{reason: "worker command not configured"}, nil
	}
	if modelPath == "" {
		return &unavailableEngine{reason: "model path not configured"}, nil
	}
	if len(modelSHA256) != 64 {
		return &unavailableEngine{reason: "full model sha256 not pinned"}, nil
	}
	if modelVersion == "" {
		return &unavailableEngine{reason: "model version not configured"}, nil
	}
	info, err := os.Stat(modelPath)
	if err != nil || info.IsDir() {
		return &unavailableEngine{reason: "model file not present"}, nil
	}
	if err := diskcap.Check(0, info.Size()); err != nil {
		return &unavailableEngine{reason: "model file exceeds the 2000000000 byte service disk cap"}, nil
	}
	sum, err := fileSHA256(modelPath)
	if err != nil {
		return &unavailableEngine{reason: "model file unreadable"}, nil
	}
	if !strings.EqualFold(sum, modelSHA256) {
		return &unavailableEngine{reason: "model sha256 mismatch"}, nil
	}
	if size < 1 {
		size = 1
	}
	if tempDir == "" {
		tempDir = os.TempDir()
	}
	pool := &workerPool{
		command: command, modelPath: modelPath, modelVersion: modelVersion,
		tempDir: tempDir, size: size,
	}
	// Start one worker eagerly so readiness is real model readiness,
	// not process existence (STT-08). Failure keeps the pool
	// unavailable; later requests retry the start once per call.
	if _, err := pool.worker(context.Background()); err != nil {
		log.Printf("stt: worker start failed, engine unavailable: %v", err)
		return &unavailableEngine{reason: "worker failed to start"}, nil
	}
	return pool, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (p *workerPool) ModelVersion() string { return p.modelVersion }

func (p *workerPool) Ready() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	for _, w := range p.workers {
		if w != nil && w.ready {
			return true
		}
	}
	return false
}

// worker returns a ready worker, starting one if the pool is below
// size or a slot died. Round-robin keeps load even; the service
// queue bounds concurrency to the pool size, so a busy worker is
// only contended when a caller bypasses the queue.
func (p *workerPool) worker(ctx context.Context) (*workerProc, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, ErrModelUnavailable
	}
	for len(p.workers) < p.size {
		p.workers = append(p.workers, nil)
	}
	for i := 0; i < p.size; i++ {
		idx := (p.next + i) % p.size
		w := p.workers[idx]
		if w == nil || !w.ready {
			started, err := p.startWorker(ctx)
			if err != nil {
				return nil, err
			}
			p.workers[idx] = started
			p.next = idx + 1
			return started, nil
		}
	}
	w := p.workers[p.next%p.size]
	p.next++
	return w, nil
}

// startWorker spawns one worker process and waits for its ready
// line, which the worker prints only after the model is loaded
// with threads=1. The model path travels in the environment, never
// in argv logs.
func (p *workerPool) startWorker(ctx context.Context) (*workerProc, error) {
	// No CommandContext: a startup deadline must not kill the
	// long-lived worker 60 seconds after it became ready. The
	// ready wait below is bounded and kills the process itself.
	cmd := exec.Command(p.command[0], p.command[1:]...)
	cmd.Env = append(os.Environ(),
		"STT_MODEL_PATH="+p.modelPath,
		"STT_MODEL_VERSION="+p.modelVersion,
		"OMP_NUM_THREADS=1",
		"OPENBLAS_NUM_THREADS=1",
		"MKL_NUM_THREADS=1",
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("stt: worker start: %w", err)
	}
	w := &workerProc{cmd: cmd, stdin: stdin, stdout: bufio.NewReader(stdout)}
	line, err := readLineTimeout(w.stdout, 60*time.Second)
	if err != nil {
		w.kill()
		return nil, fmt.Errorf("stt: worker ready: %w", err)
	}
	var resp workerResponse
	if err := json.Unmarshal(line, &resp); err != nil || !resp.Ready {
		w.kill()
		return nil, errors.New("stt: worker did not report ready")
	}
	w.ready = true
	return w, nil
}

func readLineTimeout(r *bufio.Reader, d time.Duration) ([]byte, error) {
	type result struct {
		line []byte
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := r.ReadBytes('\n')
		ch <- result{line, err}
	}()
	select {
	case res := <-ch:
		return res.line, res.err
	case <-time.After(d):
		return nil, errors.New("timeout")
	}
}

func (w *workerProc) kill() {
	w.ready = false
	if w.stdin != nil {
		w.stdin.Close()
	}
	if w.cmd != nil && w.cmd.Process != nil {
		w.cmd.Process.Kill()
		w.cmd.Wait()
	}
}

// Transcribe writes the voice to one 0600 temp file for the worker
// (the TinyASR binding transcribes a path), then zeroes and deletes
// it on every ending: success, error, timeout, cancellation
// (STT-04/08). A leftover temp file is a security defect and the
// deletion is verified before returning.
func (p *workerPool) Transcribe(ctx context.Context, audio []byte, format, language string) (string, error) {
	w, err := p.worker(ctx)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrModelUnavailable, err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.ready {
		return "", ErrModelUnavailable
	}
	dir, err := os.MkdirTemp(p.tempDir, "stt-voice-")
	if err != nil {
		return "", fmt.Errorf("stt: temp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "voice."+format)
	if err := os.WriteFile(path, audio, 0o600); err != nil {
		return "", fmt.Errorf("stt: temp voice: %w", err)
	}
	defer func() {
		// Zero then delete, and verify the voice is gone.
		if f, err := os.OpenFile(path, os.O_WRONLY, 0o600); err == nil {
			f.Write(make([]byte, len(audio)))
			f.Close()
		}
		os.Remove(path)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			log.Printf("stt: WARNING voice temp file not deleted")
		}
	}()

	req, _ := json.Marshal(workerRequest{AudioPath: path, Format: format, Language: language})
	if _, err := w.stdin.Write(append(req, '\n')); err != nil {
		w.kill()
		return "", fmt.Errorf("stt: worker write: %w", err)
	}
	deadline, ok := ctx.Deadline()
	timeout := 25 * time.Second
	if ok {
		timeout = time.Until(deadline)
		if timeout <= 0 {
			w.kill()
			return "", ctx.Err()
		}
	}
	line, err := readLineTimeout(w.stdout, timeout)
	if err != nil {
		// A timed-out or crashed worker is killed so its model
		// process cannot hold the voice or answer a later request
		// with a stale transcript.
		w.kill()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("stt: worker read: %w", err)
	}
	var resp workerResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		w.kill()
		return "", errors.New("stt: worker response invalid")
	}
	if resp.Error != "" {
		return "", fmt.Errorf("stt: worker error: %s", resp.Error)
	}
	return resp.Text, nil
}

func (p *workerPool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	for _, w := range p.workers {
		if w != nil {
			w.kill()
		}
	}
	p.workers = nil
	return nil
}
