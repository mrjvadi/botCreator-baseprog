package stt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Engine transcribes one voice payload. Implementations are the
// central TinyASR worker pool, the explicit fake simulator, or the
// unavailable engine that fails closed. Audio is request-scoped:
// an engine must not retain it after Transcribe returns.
type Engine interface {
	Ready() bool
	ModelVersion() string
	Transcribe(ctx context.Context, audio []byte, format, language string) (string, error)
	Close() error
}

var ErrModelUnavailable = errors.New("stt: model unavailable")

// unavailableEngine is the honest state when the model, its pinned
// hash, its version, or the worker command is missing or mismatched:
// every request fails closed and nothing is fabricated or
// downloaded (STT-09).
type unavailableEngine struct{ reason string }

func (e *unavailableEngine) Ready() bool          { return false }
func (e *unavailableEngine) ModelVersion() string { return "" }
func (e *unavailableEngine) Transcribe(context.Context, []byte, string, string) (string, error) {
	return "", fmt.Errorf("%w: %s", ErrModelUnavailable, e.reason)
}
func (e *unavailableEngine) Close() error { return nil }

// FakeEngine is the local simulator: deterministic fake transcript
// derived from the audio hash, always labeled fake-simulator. It
// exists for contract, quota, queue, and privacy tests with fake
// data; production refuses it in main wiring.
type FakeEngine struct {
	// Delay simulates transcription latency in queue tests.
	Delay time.Duration
	// Fail, when set, makes every transcription fail as a service
	// error so quota release paths are exercised.
	Fail bool

	mu    sync.Mutex
	calls int
}

func (e *FakeEngine) Ready() bool          { return true }
func (e *FakeEngine) ModelVersion() string { return FakeModelVersion }
func (e *FakeEngine) Close() error         { return nil }

// Calls reports how many transcriptions the simulator ran.
func (e *FakeEngine) Calls() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls
}

func (e *FakeEngine) Transcribe(ctx context.Context, audio []byte, format, language string) (string, error) {
	e.mu.Lock()
	e.calls++
	e.mu.Unlock()
	if e.Delay > 0 {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(e.Delay):
		}
	}
	if e.Fail {
		return "", errors.New("stt: fake engine failure")
	}
	sum := sha256.Sum256(audio)
	return "fake transcript " + hex.EncodeToString(sum[:4]), nil
}
