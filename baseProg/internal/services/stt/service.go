package stt

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// Config combines the typed stt settings with runtime handles.
// EngineOverride and QuotaOverride are test seams: nil means build
// from config (tinyasr worker pool or fake simulator; Redis quota).
type Config struct {
	platformconfig.STTConfig
	Redis          *redis.Client
	EngineOverride Engine
	QuotaOverride  Quota
}

// Service is the central stt service. It has one internal endpoint,
// transcribe, reachable only on the music bus edge; it has no HTTP
// route, no consumer surface, and no agents.
type Service struct {
	cfg    platformconfig.STTConfig
	engine Engine
	quota  Quota

	workers   int
	queueSize int
	perInst   int

	mu       sync.Mutex
	queued   int
	inFlight map[string]int // instance -> queued+running
	sem      chan struct{}  // worker slots
}

// New builds the service. A missing or mismatched model yields the
// unavailable engine (fail-closed), never a fatal and never a fake
// transcript. The fake engine is built only when explicitly
// configured; main refuses it in production.
// Hard capacity caps of LAW-BASEPROG-STT-05/08: workers never above
// the real core count, queue at most 64, per-instance at most 4.
// Config above a cap is rejected by config validation and clamped
// explicitly here as defense in depth, so no construction path can
// run above the law.
const (
	MaxQueueSize        = 64
	MaxPerInstanceQueue = 4
)

func clampCaps(workers, queue, perInst int) (int, int, int) {
	cores := runtime.GOMAXPROCS(0)
	if cores < 1 {
		cores = 1
	}
	if workers <= 0 || workers > cores {
		workers = cores
	}
	if queue <= 0 || queue > MaxQueueSize {
		queue = MaxQueueSize
	}
	if perInst <= 0 || perInst > MaxPerInstanceQueue {
		perInst = MaxPerInstanceQueue
	}
	return workers, queue, perInst
}

func New(cfg Config) *Service {
	workers, queue, perInst := clampCaps(cfg.Workers, cfg.QueueSize, cfg.PerInstanceConcurrency)
	if workers != cfg.Workers && cfg.Workers > 0 || queue != cfg.QueueSize && cfg.QueueSize > 0 ||
		perInst != cfg.PerInstanceConcurrency && cfg.PerInstanceConcurrency > 0 {
		log.Printf("stt: config above hard caps clamped workers=%d queue=%d per_instance=%d (cores=%d queue_cap=%d per_instance_cap=%d)",
			workers, queue, perInst, runtime.GOMAXPROCS(0), MaxQueueSize, MaxPerInstanceQueue)
	}
	engine := cfg.EngineOverride
	if engine == nil {
		if cfg.Engine == "fake" {
			engine = &FakeEngine{}
			log.Printf("stt: FAKE simulator engine configured; transcripts are fake and labeled %s", FakeModelVersion)
		} else {
			built, err := newWorkerPool(cfg.WorkerCommand, cfg.ModelPath,
				cfg.ModelSHA256, cfg.ModelVersion, cfg.TempDir, workers)
			if err != nil {
				engine = &unavailableEngine{reason: "worker pool init failed"}
			} else {
				engine = built
			}
		}
	}
	quota := cfg.QuotaOverride
	if quota == nil {
		quota = newRedisQuota(cfg.Redis)
	}
	s := &Service{
		cfg: cfg.STTConfig, engine: engine, quota: quota,
		workers: workers, queueSize: queue, perInst: perInst,
		inFlight: map[string]int{},
		sem:      make(chan struct{}, workers),
	}
	// Capacity basis (STT-05): about 130 MB RAM per worker measured
	// locally; the container cap is 2 CPU cores and 4 GB RAM, so
	// workers above the real core count only add latency and RAM.
	log.Printf("stt: engine=%s ready=%v workers=%d queue=%d per_instance=%d estimated_worker_ram_mb=%d",
		cfg.Engine, engine.Ready(), workers, queue, perInst, workers*130)
	return s
}

func (s *Service) Name() string    { return "stt" }
func (s *Service) Version() string { return "v1" }
func (s *Service) Agents() []core.Agent {
	return nil
}

func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "transcribe", Handler: s.transcribe, Internal: true},
	}
}

// Ready reports real engine readiness for health surfaces.
func (s *Service) Ready() bool { return s.engine != nil && s.engine.Ready() }

// Stats is the operational snapshot used by tests and reports:
// queue depth and worker count, never audio or transcript.
type Stats struct {
	Workers     int
	QueueSize   int
	PerInstance int
	Queued      int
	Ready       bool
}

func (s *Service) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Stats{Workers: s.workers, QueueSize: s.queueSize, PerInstance: s.perInst, Queued: s.queued, Ready: s.Ready()}
}

// Close stops worker processes.
func (s *Service) Close() error {
	if s.engine != nil {
		return s.engine.Close()
	}
	return nil
}

// transcribe is the svc.v1.stt.transcribe handler. Identity comes
// only from the transport-stamped caller: bus identity music, scope
// stt.transcribe, instance from the signed delegation. Anything
// else is forbidden before the body is trusted.
func (s *Service) transcribe(ctx context.Context, body []byte) ([]byte, error) {
	caller, ok := core.CallerFromContext(ctx)
	if !ok || caller.BusIdentity != "music" || caller.Scope != Scope ||
		!validInstance(caller.Instance) {
		return nil, coded(CodeForbidden, 403)
	}
	resp, err := s.Transcribe(ctx, caller.Instance, body)
	if err != nil {
		return nil, err
	}
	return json.Marshal(resp)
}

// Transcribe runs one validated, quota-reserved, queued
// transcription for one instance. Order is law (STT-06/08/10):
// validate (invalid input consumes no quota), check model
// readiness, reserve quota atomically, enter the bounded queue,
// transcribe on a worker slot, settle actual charge; every
// service-side failure releases the reservation in full.
func (s *Service) Transcribe(ctx context.Context, instance string, body []byte) (Response, error) {
	if !validInstance(instance) {
		return Response{}, coded(CodeForbidden, 403)
	}
	v, err := parseRequest(body)
	if err != nil {
		return Response{}, err
	}
	defer wipe(v.audio)
	if !s.Ready() {
		return Response{}, coded(CodeModelUnavailable, 503)
	}
	// Atomic quota reserve before entering the queue (STT-10):
	// two concurrent requests cannot spend one balance twice, and
	// a full queue releases the reservation in full.
	qctx, qcancel := context.WithTimeout(ctx, 5*time.Second)
	err = s.quota.Reserve(qctx, instance, v.req.RequestID, v.reserveMS)
	qcancel()
	switch {
	case err == nil:
	case errors.Is(err, ErrQuotaExceeded):
		return Response{}, coded(CodeQuotaExceeded, 429)
	case errors.Is(err, ErrDuplicateRequest):
		return Response{}, coded(CodeDuplicateRequest, 409)
	default:
		return Response{}, coded(CodeUnavailable, 503)
	}
	release := func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer rcancel()
		if err := s.quota.Release(rctx, instance, v.req.RequestID, v.reserveMS); err != nil {
			log.Printf("stt: quota release failed instance=%s: %v", instance, err)
		}
	}
	// Bounded queue with per-instance fairness (STT-08): one
	// instance cannot fill the whole queue for everyone else.
	if err := s.enterQueue(instance); err != nil {
		release()
		return Response{}, err
	}
	defer s.leaveQueue(instance)

	tctx, tcancel := context.WithTimeout(ctx, requestTimeout(v.reserveMS))
	defer tcancel()
	// Bounded queue: wait for a worker slot only inside the request
	// timeout; a full queue was already rejected at enterQueue.
	select {
	case s.sem <- struct{}{}:
	case <-tctx.Done():
		release()
		return Response{}, coded(CodeTimeout, 504)
	}
	text, err := func() (string, error) {
		defer func() { <-s.sem }()
		return s.engine.Transcribe(tctx, v.audio, v.req.Format, v.req.Language)
	}()
	if err != nil {
		release()
		switch {
		case errors.Is(err, ErrModelUnavailable):
			return Response{}, coded(CodeModelUnavailable, 503)
		case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
			tctx.Err() != nil:
			return Response{}, coded(CodeTimeout, 504)
		default:
			return Response{}, coded(CodeUnavailable, 503)
		}
	}
	sctx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = s.quota.Settle(sctx, instance, v.req.RequestID, v.reserveMS, v.settleMS)
	scancel()
	if err != nil {
		// The transcript exists but settlement failed: report the
		// failure explicitly instead of pretending the charge is
		// recorded; the reservation record remains for reconcile.
		log.Printf("stt: quota settle failed instance=%s: %v", instance, err)
		return Response{}, coded(CodeUnavailable, 503)
	}
	return Response{
		RequestID:      v.req.RequestID,
		Text:           text,
		Language:       v.req.Language,
		DurationMS:     v.settleMS,
		Model:          ModelName,
		ModelVersion:   s.engine.ModelVersion(),
		QuotaChargedMS: v.settleMS,
	}, nil
}

// enterQueue admits one request into the bounded queue with the
// per-instance fairness cap. Queue full is an explicit rejection,
// never an unbounded wait or a silent drop.
func (s *Service) enterQueue(instance string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queued >= s.queueSize || s.inFlight[instance] >= s.perInst {
		return coded(CodeQueueFull, 429)
	}
	s.queued++
	s.inFlight[instance]++
	return nil
}

func (s *Service) leaveQueue(instance string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queued--
	if s.inFlight[instance] > 0 {
		s.inFlight[instance]--
	}
	if s.inFlight[instance] == 0 {
		delete(s.inFlight, instance)
	}
}
