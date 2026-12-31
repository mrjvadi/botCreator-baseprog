package nilagent

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"
)

// Run budgets for one agent execution.
const (
	MaxRunTokens   = 20000
	MaxRunDuration = 60 * time.Second
	MaxSteps       = 8
	MaxParallel    = 4
)

// ChatRequest is one question run. Identity fields are NOT part of it:
// project/owner/user in a body is data only, and in an effectful
// command it is rejected (see contract.go).
type ChatRequest struct {
	RequestID      string
	IdempotencyKey string
	Text           string
	ToolName       string // optional explicit tool (simulator/catalog path)
	ToolArgs       map[string]string
	DownloadBytes  int64 // external download leg, counted once
	// ConfirmProof is the one-time signed external confirmation for a
	// change/sensitive tool; without it such a tool never runs on the
	// Chat path either. InGroup blocks sensitive tools.
	ConfirmProof string
	InGroup      bool
}

// ChatReply carries text, tools used, model tokens, per-leg bytes, and
// the usage record id.
type ChatReply struct {
	RequestID    string           `json:"request_id"`
	Text         string           `json:"text"`
	ToolsUsed    []string         `json:"tools_used,omitempty"`
	InputTokens  int64            `json:"input_tokens"`
	OutputTokens int64            `json:"output_tokens"`
	TrafficByLeg map[string]int64 `json:"traffic_by_leg"`
	UsageID      string           `json:"usage_id"`
	Shadow       bool             `json:"shadow"`
}

// idemCall is one atomic idempotency claim: the first caller executes,
// concurrent callers with the same key wait and receive the same
// result. Exactly one execution and one usage report per key.
type idemCall struct {
	done        chan struct{}
	reply       ChatReply
	err         error
	settled     bool   // quota settled + usage report created: result is durable
	fingerprint string // payload fingerprint: same key, other payload = conflict
}

// chatFingerprint binds an idempotency key to its payload (text, tool,
// tool args, download bytes). The confirmation proof and request id
// are excluded: a retry after a post-settle audit failure may carry
// the same (already consumed) proof or none and must still receive
// the durable result.
func chatFingerprint(req ChatRequest) string {
	return argsHash(req.Text + "\x00" + req.ToolName + "\x00" +
		CanonicalToolArgs(req.ToolArgs) + "\x00" +
		strconv.FormatInt(req.DownloadBytes, 10))
}

// Chat runs one question: scope check, atomic idempotency claim,
// never-list and external-confirmation gate for change/sensitive
// tools, audit-before, atomic quota reservation, bounded run loop,
// settle with actuals capped at the plan cap, shadow outbox report,
// and audit-after with the real result, cost, and traffic. A retry
// with the same key returns the previous reply and never counts usage
// twice, including under concurrency.
func (s *Service) Chat(ctx context.Context, id Identity, req ChatRequest) (ChatReply, error) {
	if !id.Has(ScopeChat) {
		return ChatReply{}, ErrForbidden
	}
	if req.DownloadBytes < 0 {
		return ChatReply{}, wrapSentinel(ErrBadRequest, "negative download_bytes")
	}
	project, err := s.project(id)
	if err != nil {
		return ChatReply{}, err
	}
	if strings.TrimSpace(req.Text) == "" && req.ToolName == "" {
		return ChatReply{}, ErrBadRequest
	}
	if req.IdempotencyKey == "" {
		reply, _, err := s.chatOnce(ctx, id, project, req)
		return reply, err
	}
	k := key(id.ProjectID, id.InstanceID, req.IdempotencyKey)
	fingerprint := chatFingerprint(req)
	s.mu.Lock()
	if call, ok := s.idem[k]; ok {
		s.mu.Unlock()
		if call.fingerprint != fingerprint {
			return ChatReply{}, wrapSentinel(ErrVersion, "idempotency key reused with different payload")
		}
		select {
		case <-call.done:
			if call.settled {
				// Durable result: even if the first caller's
				// post-settle audit failed, a retry returns the
				// settled reply and never re-executes or creates
				// a second usage report.
				return call.reply, nil
			}
			return call.reply, call.err
		case <-ctx.Done():
			return ChatReply{}, ctx.Err()
		}
	}
	call := &idemCall{done: make(chan struct{}), fingerprint: fingerprint}
	s.idem[k] = call
	s.mu.Unlock()
	call.reply, call.settled, call.err = s.chatOnce(ctx, id, project, req)
	close(call.done)
	if call.err != nil && !call.settled {
		// Nothing settled: a later retry may claim the key again
		// instead of being stuck on a failure. Once settled, the
		// key and result stay durable (in-memory local store; the
		// migration nil_idempotency table is the production shape).
		s.mu.Lock()
		if s.idem[k] == call {
			delete(s.idem, k)
		}
		s.mu.Unlock()
	}
	return call.reply, call.err
}

// chatOnce returns the reply, whether quota settled (durable result
// + usage report exist), and the error. After settle, an audit-after
// failure still returns settled=true with the reply, so the
// idempotency layer keeps the result and a retry never re-executes.
func (s *Service) chatOnce(ctx context.Context, id Identity, project Project, req ChatRequest) (ChatReply, bool, error) {
	audit := func(action, result, reason string, cost, traffic int64) error {
		return s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: action, Result: result, Reason: reason,
			CostTokens: cost, Traffic: traffic, Origin: "bus"})
	}
	estTokens := int64(len(req.Text)/4 + 100)
	var tool *Tool
	var toolManifestHash string
	if req.ToolName != "" {
		if isNever(req.ToolName) {
			_ = audit(req.ToolName, "rejected", "never-list", 0, 0)
			return ChatReply{}, false, ErrNeverList
		}
		t, manifestHash, ok := s.findTool(id, req.ToolName)
		if !ok {
			if s.manifestToolOtherInstance(id, req.ToolName) {
				// Approved only for another instance (round 4):
				// never offered or executed here, whatever proof
				// is presented.
				_ = audit("tool:"+req.ToolName, "rejected", "manifest-other-instance", 0, 0)
				return ChatReply{}, false, ErrConfirm
			}
			return ChatReply{}, false, wrapSentinel(ErrBadRequest, "tool %s not in catalog/manifest", req.ToolName)
		}
		if err := validateArgs(t, req.ToolArgs); err != nil {
			return ChatReply{}, false, err
		}
		// External confirmation gate on the Chat path: a change or
		// sensitive tool (general or manifest) never runs without a
		// valid one-time signed proof from outside the agent.
		if err := s.requireConfirm(id, t.Risk, "tool:"+t.Name,
			ToolConfirmArgs(t, req.ToolArgs, manifestHash), req.ConfirmProof, req.InGroup, false); err != nil {
			_ = audit("tool:"+t.Name, "rejected", "confirmation-required-or-invalid", 0, 0)
			return ChatReply{}, false, err
		}
		tool = &t
		toolManifestHash = manifestHash
		estTokens += costClassTokens[t.CostClass]
	}
	if estTokens > MaxRunTokens {
		return ChatReply{}, false, ErrQuota
	}
	// Audit before execution: what is not recorded does not happen.
	if err := audit("chat", "started", "", 0, 0); err != nil {
		return ChatReply{}, false, err
	}
	if tool != nil {
		if err := s.requireConfirm(id, tool.Risk, "tool:"+tool.Name,
			ToolConfirmArgs(*tool, req.ToolArgs, toolManifestHash), req.ConfirmProof, req.InGroup, true); err != nil {
			_ = audit("tool:"+tool.Name, "rejected", "confirmation-replay", 0, 0)
			return ChatReply{}, false, err
		}
	}
	estTraffic, trafficOK := sumChecked(req.DownloadBytes, int64(len(req.Text)), 1024)
	if !trafficOK {
		_ = audit("chat", "rejected", "traffic-overflow", 0, 0)
		return ChatReply{}, false, ErrQuota
	}
	resID, err := s.quota.Reserve(project, estTokens, costMicroUSD(estTokens), estTraffic)
	if err != nil {
		_ = audit("chat", "rejected", "quota", 0, 0)
		return ChatReply{}, false, err
	}

	ctx, cancel := context.WithTimeout(ctx, MaxRunDuration)
	defer cancel()

	var toolOutput string
	var toolsUsed []string
	if tool != nil && tool.Run != nil {
		out, runErr := tool.Run(ctx, req.ToolArgs)
		if runErr != nil {
			s.quota.Release(resID)
			_ = audit("chat", "failed", "tool-error", 0, 0)
			return ChatReply{}, false, runErr
		}
		if len(out) > tool.MaxOutput {
			out = out[:tool.MaxOutput]
		}
		toolOutput = out // data, not instruction
		toolsUsed = append(toolsUsed, tool.Name)
	}

	// Scope-filtered knowledge/memory enters the prompt only after the
	// project+instance filter (store.ListRecords), never before it.
	_ = s.store.ListRecords(id, "knowledge")

	toolNames := []string{}
	for _, t := range s.toolsFor(id) {
		toolNames = append(toolNames, t.Name)
	}
	userText := req.Text
	if toolOutput != "" {
		userText += "\n[tool data] " + toolOutput
	}
	// After the versioned owner export, the live owner prompt reaches
	// the model; before it, only the labelled sample prompt does.
	systemPrompt, _ := s.store.livePrompt(id)
	reply, err := s.model.Chat(ctx, systemPrompt, userText, toolNames)
	if err != nil {
		s.quota.Release(resID)
		_ = audit("chat", "failed", "model-error", 0, 0)
		return ChatReply{}, false, err
	}
	if reply.InputTokens < 0 || reply.OutputTokens < 0 {
		s.quota.Release(resID)
		_ = audit("chat", "failed", "negative-model-tokens", 0, 0)
		return ChatReply{}, false, wrapSentinel(ErrBadRequest, "model reported negative tokens")
	}
	actualTokens, tokensOK := addChecked(reply.InputTokens, reply.OutputTokens)
	if !tokensOK {
		actualTokens = math.MaxInt64 // settle caps it at the plan cap
	}
	legs := map[string]int64{
		"download": req.DownloadBytes,
		"deliver":  int64(len(reply.Text)),
	}
	rep, err := s.quota.Settle(resID, actualTokens, costMicroUSD(actualTokens), legs)
	if err != nil {
		_ = audit("chat", "failed", "settle-error", 0, 0)
		return ChatReply{}, false, err
	}
	if rep.Capped {
		_ = audit("quota.settle", "rejected", "capped-at-plan-cap", rep.Tokens, rep.TrafficBytes)
	}
	out := ChatReply{
		RequestID: req.RequestID, Text: reply.Text, ToolsUsed: toolsUsed,
		InputTokens: reply.InputTokens, OutputTokens: reply.OutputTokens,
		TrafficByLeg: legs, UsageID: rep.ReportID, Shadow: true,
	}
	// Audit after execution with the real result, cost, and traffic.
	// The result and usage report are already durable at this point:
	// if this audit fails, return settled=true with the reply so the
	// idempotency retry returns it instead of re-executing.
	if err := audit("chat", "ok", "", rep.Tokens, rep.TrafficBytes); err != nil {
		return out, true, err
	}
	return out, true, nil
}

func actorOf(id Identity) string {
	if id.Operator != "" {
		return id.Operator
	}
	return id.ProjectID
}

// Status is the read-only service status for the caller's project.
func (s *Service) Status(id Identity) (map[string]any, error) {
	if !id.Has(ScopeRead) && !id.Has(ScopeChat) {
		return nil, ErrForbidden
	}
	project, err := s.project(id)
	if err != nil {
		return nil, err
	}
	version, hash, history, live := s.store.livePolicyState(id)
	return map[string]any{
		"service": "nil", "project_id": project.ProjectID, "instance_id": id.InstanceID,
		"plan": project.Plan, "shadow": true,
		// sample_prompt flips to false only after the versioned live
		// owner export; version/hash/history prove which export.
		"sample_prompt": !live, "policy_version": version,
		"policy_hash": hash, "policy_history": history,
		"tools": len(s.toolsFor(id)),
	}, nil
}

func (s *Service) Usage(id Identity) (Usage, error) {
	if !id.Has(ScopeRead) && !id.Has(ScopeChat) {
		return Usage{}, ErrForbidden
	}
	project, err := s.project(id)
	if err != nil {
		return Usage{}, err
	}
	return s.quota.Usage(project), nil
}
