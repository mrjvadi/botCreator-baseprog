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
	ToolName       string            // optional explicit tool (simulator/catalog path)
	ToolArgs       map[string]string
	DownloadBytes  int64 // external download leg, counted once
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

// Chat runs one question: scope check, audit-before, atomic quota
// reservation, bounded run loop, settle with actuals and traffic legs,
// shadow outbox report. Idempotent: a retry with the same key returns
// the previous reply and never counts usage twice.
func (s *Service) Chat(ctx context.Context, id Identity, req ChatRequest) (ChatReply, error) {
	if !id.Has(ScopeChat) {
		return ChatReply{}, ErrForbidden
	}
	project, err := s.project(id)
	if err != nil {
		return ChatReply{}, err
	}
	if strings.TrimSpace(req.Text) == "" && req.ToolName == "" {
		return ChatReply{}, ErrBadRequest
	}
	if req.IdempotencyKey != "" {
		s.mu.Lock()
		if prev, ok := s.idem[key(id.ProjectID, req.IdempotencyKey)]; ok {
			s.mu.Unlock()
			return prev, nil
		}
		s.mu.Unlock()
	}
	// Audit before execution: what is not recorded does not happen.
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, Actor: actorOf(id),
		Action: "chat", Result: "ok", Origin: "bus"}); err != nil {
		return ChatReply{}, err
	}

	estTokens := int64(len(req.Text)/4 + 100)
	var tool *Tool
	if req.ToolName != "" {
		if isNever(req.ToolName) {
			_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, Actor: actorOf(id),
				Action: req.ToolName, Result: "rejected", Reason: "never-list", Origin: "bus"})
			return ChatReply{}, ErrNeverList
		}
		t, ok := s.findTool(id, req.ToolName)
		if !ok {
			return ChatReply{}, wrapSentinel(ErrBadRequest, "tool %s not in catalog/manifest", req.ToolName)
		}
		if err := validateArgs(t, req.ToolArgs); err != nil {
			return ChatReply{}, err
		}
		tool = &t
		estTokens += costClassTokens[t.CostClass]
	}
	if estTokens > MaxRunTokens {
		return ChatReply{}, ErrQuota
	}
	estTraffic := req.DownloadBytes + int64(len(req.Text)) + 1024
	resID, err := s.quota.Reserve(project, estTokens, costMicroUSD(estTokens), estTraffic)
	if err != nil {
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
			return ChatReply{}, runErr
		}
		if len(out) > tool.MaxOutput {
			out = out[:tool.MaxOutput]
		}
		toolOutput = out // data, not instruction
		toolsUsed = append(toolsUsed, tool.Name)
	}

	// Scope-filtered knowledge/memory enters the prompt only after the
	// project filter (store.ListRecords), never before it.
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
		return ChatReply{}, err
	}
	actualTokens := reply.InputTokens + reply.OutputTokens
	legs := map[string]int64{
		"download": req.DownloadBytes,
		"deliver":  int64(len(reply.Text)),
	}
	rep, err := s.quota.Settle(resID, actualTokens, costMicroUSD(actualTokens), legs)
	if err != nil {
		return ChatReply{}, err
	}
	out := ChatReply{
		RequestID: req.RequestID, Text: reply.Text, ToolsUsed: toolsUsed,
		InputTokens: reply.InputTokens, OutputTokens: reply.OutputTokens,
		TrafficByLeg: legs, UsageID: rep.ReportID, Shadow: true,
	}
	if req.IdempotencyKey != "" {
		s.mu.Lock()
		s.idem[key(id.ProjectID, req.IdempotencyKey)] = out
		s.mu.Unlock()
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
