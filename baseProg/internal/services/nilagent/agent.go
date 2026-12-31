package nilagent

import (
	"context"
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
	done  chan struct{}
	reply ChatReply
	err   error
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
		return s.chatOnce(ctx, id, project, req)
	}
	k := key(id.ProjectID, id.InstanceID, req.IdempotencyKey)
	s.mu.Lock()
	if call, ok := s.idem[k]; ok {
		s.mu.Unlock()
		select {
		case <-call.done:
			return call.reply, call.err
		case <-ctx.Done():
			return ChatReply{}, ctx.Err()
		}
	}
	call := &idemCall{done: make(chan struct{})}
	s.idem[k] = call
	s.mu.Unlock()
	call.reply, call.err = s.chatOnce(ctx, id, project, req)
	close(call.done)
	if call.err != nil {
		// Followers already waiting received this error; a later retry
		// may claim the key again instead of being stuck on a failure.
		s.mu.Lock()
		if s.idem[k] == call {
			delete(s.idem, k)
		}
		s.mu.Unlock()
	}
	return call.reply, call.err
}

func (s *Service) chatOnce(ctx context.Context, id Identity, project Project, req ChatRequest) (ChatReply, error) {
	audit := func(action, result, reason string, cost, traffic int64) error {
		return s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: action, Result: result, Reason: reason,
			CostTokens: cost, Traffic: traffic, Origin: "bus"})
	}
	estTokens := int64(len(req.Text)/4 + 100)
	var tool *Tool
	if req.ToolName != "" {
		if isNever(req.ToolName) {
			_ = audit(req.ToolName, "rejected", "never-list", 0, 0)
			return ChatReply{}, ErrNeverList
		}
		t, ok := s.findTool(id, req.ToolName)
		if !ok {
			return ChatReply{}, wrapSentinel(ErrBadRequest, "tool %s not in catalog/manifest", req.ToolName)
		}
		if err := validateArgs(t, req.ToolArgs); err != nil {
			return ChatReply{}, err
		}
		// External confirmation gate on the Chat path: a change or
		// sensitive tool (general or manifest) never runs without a
		// valid one-time signed proof from outside the agent.
		if err := s.requireConfirm(id, t.Risk, "tool:"+t.Name,
			CanonicalToolArgs(req.ToolArgs), req.ConfirmProof, req.InGroup, false); err != nil {
			_ = audit("tool:"+t.Name, "rejected", "confirmation-required-or-invalid", 0, 0)
			return ChatReply{}, err
		}
		tool = &t
		estTokens += costClassTokens[t.CostClass]
	}
	if estTokens > MaxRunTokens {
		return ChatReply{}, ErrQuota
	}
	// Audit before execution: what is not recorded does not happen.
	if err := audit("chat", "started", "", 0, 0); err != nil {
		return ChatReply{}, err
	}
	if tool != nil {
		if err := s.requireConfirm(id, tool.Risk, "tool:"+tool.Name,
			CanonicalToolArgs(req.ToolArgs), req.ConfirmProof, req.InGroup, true); err != nil {
			_ = audit("tool:"+tool.Name, "rejected", "confirmation-replay", 0, 0)
			return ChatReply{}, err
		}
	}
	estTraffic := req.DownloadBytes + int64(len(req.Text)) + 1024
	resID, err := s.quota.Reserve(project, estTokens, costMicroUSD(estTokens), estTraffic)
	if err != nil {
		_ = audit("chat", "rejected", "quota", 0, 0)
		return ChatReply{}, err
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
			return ChatReply{}, runErr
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
	reply, err := s.model.Chat(ctx, SamplePrompt, userText, toolNames)
	if err != nil {
		s.quota.Release(resID)
		_ = audit("chat", "failed", "model-error", 0, 0)
		return ChatReply{}, err
	}
	actualTokens := reply.InputTokens + reply.OutputTokens
	if actualTokens < 0 {
		s.quota.Release(resID)
		_ = audit("chat", "failed", "negative-model-tokens", 0, 0)
		return ChatReply{}, wrapSentinel(ErrBadRequest, "model reported negative tokens")
	}
	legs := map[string]int64{
		"download": req.DownloadBytes,
		"deliver":  int64(len(reply.Text)),
	}
	rep, err := s.quota.Settle(resID, actualTokens, costMicroUSD(actualTokens), legs)
	if err != nil {
		_ = audit("chat", "failed", "settle-error", 0, 0)
		return ChatReply{}, err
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
	if err := audit("chat", "ok", "", rep.Tokens, rep.TrafficBytes); err != nil {
		return ChatReply{}, err
	}
	return out, nil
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
	return map[string]any{
		"service": "nil", "project_id": project.ProjectID, "plan": project.Plan,
		"shadow": true, "sample_prompt": true, "tools": len(s.toolsFor(id)),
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
