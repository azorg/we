// File: "run_rpc.go"

package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/internal/resources"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/version"
)

// rpcSession serves the line-delimited JSON-RPC-like command loop used by
// `we run --mode rpc`. Commands arrive on stdin; responses and prompt events
// are written to stdout as JSONL with request correlation via `id`.
type rpcSession struct {
	appenders                  core.RequestAppenders
	filters                    []core.ToolFilter
	ctx                        context.Context
	streams                    IO
	out                        *jsonEventWriter
	model                      string
	modelRef                   string
	provider                   string
	modelName                  string
	workDir                    string
	maxTokens                  int
	maxSteps                   int
	mode                       core.PermissionMode
	client                     core.MessagesClient
	registry                   *tools.Registry
	permissions                *perm.Service
	redaction                  *redact.Engine
	subagents                  core.SubagentRunner
	sess                       *session.Session
	store                      session.Store
	noSession                  bool
	noContext                  bool
	compactSelfHelp            bool
	systemPrompt               string
	appendSystem               string
	pricing                    core.Pricing
	thinking                   string
	audit                      *audit.Recorder
	managed                    *policy.Policy
	extDispatch                func(context.Context, string, any)
	extHost                    *extHost
	maxParallelSubagents       int
	toolLimits                 tools.Limits
	disableToolHomeExpansion   bool
	maxSessionTokens           int
	maxSessionCost             float64
	maxSessionDuration         time.Duration
	compactionEnabled          bool
	contextWindow              int
	compactionReserveTokens    int
	compactionKeepRecentTokens int
	autoContinueAtUsageLimit   bool
	providerResume             core.ProviderResumePolicy
	recoveryProposals          core.RecoveryProposalSource
	skills                     []ext.Skill
	prompts                    []ext.Prompt
	enableSkillCommands        bool
	skillCatalog               []core.SkillCatalogEntry

	mu            sync.Mutex
	history       []llm.Message
	active        bool
	cancel        context.CancelFunc
	wg            sync.WaitGroup
	redactionWait chan core.RedactionDecision
}

type rpcRequest struct {
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Command string          `json:"command"`
	Params  json.RawMessage `json:"params"`
	Prompt  string          `json:"prompt"`
	Action  string          `json:"action"`
	Scope   string          `json:"scope"`
}

// runRPC processes JSONL commands from stdin until EOF or shutdown.
func (s *rpcSession) run() int {
	s.out = newJSONEventWriter(s.streams.Stdout)
	sc := bufio.NewScanner(s.streams.Stdin)
	sc.Buffer(make([]byte, 0, DefaultRPCScannerInitialBytes), DefaultRPCScannerMaxBytes)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.respondError(nil, "bad_request", "invalid JSON: "+err.Error())
			continue
		}
		method := req.Method
		if method == "" {
			method = req.Command
		}
		switch method {
		case "initialize":
			s.respond(req.ID, map[string]any{
				"version":      version.BuildInfo(),
				"model":        s.modelRef,
				"protocol":     "jsonl/v1",
				"capabilities": []string{"prompt", "abort", "shutdown"},
			})
		case "prompt":
			s.handlePrompt(req)
		case "redaction":
			s.handleRedactionResponse(req)
		case "abort":
			s.mu.Lock()
			cancel := s.cancel
			active := s.active
			s.mu.Unlock()
			if cancel != nil {
				cancel()
			}
			s.respond(req.ID, map[string]any{"aborted": active})
		case "shutdown":
			if s.extHost != nil {
				s.extHost.stopSessionTimers()
			}
			s.mu.Lock()
			cancel := s.cancel
			s.mu.Unlock()
			if cancel != nil {
				cancel()
			}
			s.wg.Wait()
			s.respond(req.ID, map[string]any{"shutdown": true})
			return 0
		default:
			s.respondError(req.ID, "unknown_method", "unknown method: "+method)
		}
	}
	// EOF on stdin: no more timer work, but let an in-flight prompt finish.
	if s.extHost != nil {
		s.extHost.stopSessionTimers()
	}
	s.wg.Wait()
	return 0
}

func (s *rpcSession) handlePrompt(req rpcRequest) {
	prompt := req.Prompt
	if len(req.Params) > 0 {
		var p struct {
			Prompt string `json:"prompt"`
			Text   string `json:"text"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			s.respondError(req.ID, "bad_request", "invalid params: "+err.Error())
			return
		}
		if p.Prompt != "" {
			prompt = p.Prompt
		} else if p.Text != "" {
			prompt = p.Text
		}
	}
	if strings.TrimSpace(prompt) == "" {
		s.respondError(req.ID, "invalid_params", "prompt is required")
		return
	}
	if expanded, ok := resources.ExpandCommand(prompt, s.skills, s.prompts, s.enableSkillCommands); ok {
		prompt = expanded
	}
	s.mu.Lock()
	if s.active {
		s.mu.Unlock()
		s.respondError(req.ID, "busy", "a prompt is already running")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.active = true
	s.cancel = cancel
	history := s.history
	s.mu.Unlock()

	var reqID any
	if len(req.ID) > 0 && json.Valid(req.ID) {
		reqID = req.ID
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			s.active = false
			s.cancel = nil
			s.mu.Unlock()
			cancel()
		}()
		s.out.emitFor("message", map[string]any{"role": "user", "text": prompt}, reqID)
		onEvent := func(ev core.Event) {
			s.out.eventFor(ev, reqID)
		}
		extensionEvent := func(name string, payload map[string]any) {
			if s.extDispatch != nil {
				s.extDispatch(ctx, name, payload)
			}
		}
		res, err := core.Run(ctx, core.Options{
			WorkDir:                    s.workDir,
			Model:                      s.model,
			Provider:                   s.provider,
			ModelName:                  s.modelName,
			MaxTokens:                  s.maxTokens,
			MaxSteps:                   s.maxSteps,
			Mode:                       s.mode,
			Registry:                   s.registry,
			Client:                     s.client,
			History:                    history,
			Permissions:                s.permissions,
			Redaction:                  s.redaction,
			RedactionApprover:          core.RedactionApproverFunc(s.approveRedaction),
			RedactionPolicyUpdate:      redactionPolicyUpdate(s.workDir),
			SystemPrompt:               s.systemPrompt,
			AppendSystemPrompt:         s.appendSystem,
			Skills:                     s.skillCatalog,
			Subagents:                  s.subagents,
			SubagentEvents:             onEvent,
			NoContextFiles:             s.noContext,
			CompactSelfHelp:            s.compactSelfHelp,
			Pricing:                    s.pricing,
			Thinking:                   s.thinking,
			OnEvent:                    onEvent,
			RequestAppenders:           s.appenders,
			ToolFilters:                s.filters,
			ExtensionEvent:             extensionEvent,
			Audit:                      s.audit,
			AuditActor:                 "main",
			ToolLimits:                 s.toolLimits,
			DisableToolHomeExpansion:   s.disableToolHomeExpansion,
			SessionMaxTokens:           s.maxSessionTokens,
			SessionMaxCost:             s.maxSessionCost,
			SessionMaxDuration:         s.maxSessionDuration,
			ManagedPolicy:              s.managed,
			MaxParallelSubagents:       s.maxParallelSubagents,
			CompactionEnabled:          s.compactionEnabled,
			ContextWindow:              s.contextWindow,
			CompactionReserveTokens:    s.compactionReserveTokens,
			CompactionKeepRecentTokens: s.compactionKeepRecentTokens,
			AutoContinueAtUsageLimit:   s.autoContinueAtUsageLimit,
			ProviderResume:             s.providerResume,
			RecoveryProposals:          s.recoveryProposals,
		}, prompt)
		if err != nil {
			if len(res.Messages) > 0 {
				s.mu.Lock()
				s.history = res.Messages
				s.mu.Unlock()
				if !s.noSession && s.sess != nil {
					sess := *s.sess
					sess.Header.Cwd = s.workDir
					sess.Header.Model = s.modelRef
					sess.Messages = res.Messages
					if res.Outcome.Reason != "" {
						_ = sess.SetRunOutcome(res.Outcome)
					}
					if saveErr := s.store.Save(context.Background(), &sess); saveErr != nil {
						s.out.emitFor("error", map[string]any{"source": "session", "message": saveErr.Error()}, reqID)
					}
				}
			}
			code := "prompt_failed"
			if errors.Is(err, context.Canceled) {
				code = "aborted"
			}
			s.out.emitFor("error", map[string]any{"source": "run", "message": err.Error(), "outcome": res.Outcome}, reqID)
			s.respondError(req.ID, code, err.Error())
			return
		}
		s.mu.Lock()
		s.history = res.Messages
		s.mu.Unlock()
		if !s.noSession && s.sess != nil {
			sess := *s.sess
			sess.Header.Cwd = s.workDir
			sess.Header.Model = s.modelRef
			sess.Messages = res.Messages
			if res.Outcome.Reason != "" {
				_ = sess.SetRunOutcome(res.Outcome)
			}
			if err := s.store.Save(context.Background(), &sess); err != nil {
				s.out.emitFor("error", map[string]any{"source": "session", "message": err.Error()}, reqID)
				s.respondError(req.ID, "session_failed", err.Error())
				return
			}
		}
		s.out.emitFor("message", map[string]any{"role": "assistant", "text": res.Text}, reqID)
		usage := usageJSON(res.Usage)
		s.out.emitFor("usage", usage, reqID)
		s.out.emitFor("done", map[string]any{"text": res.Text, "outcome": res.Outcome}, reqID)
		s.respond(req.ID, map[string]any{"text": res.Text, "usage": usage, "outcome": res.Outcome})
	}()
}

func (s *rpcSession) approveRedaction(ctx context.Context, req core.RedactionRequest) (core.RedactionDecision, error) {
	cands := make([]map[string]any, 0, len(req.Candidates))
	for _, c := range req.Candidates {
		replacements := make([]map[string]any, 0, len(c.Replacements))
		for _, r := range c.Replacements {
			replacements = append(replacements, map[string]any{"value": r.Value, "replacement": r.Replacement})
		}
		cands = append(cands, map[string]any{"kind": c.Kind, "count": c.Count, "replacements": replacements})
	}
	ch := make(chan core.RedactionDecision, 1)
	s.mu.Lock()
	s.redactionWait = ch
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.redactionWait == ch {
			s.redactionWait = nil
		}
		s.mu.Unlock()
	}()
	s.out.emit("redaction_ask", map[string]any{"total": req.Total, "candidates": cands})
	select {
	case d := <-ch:
		if d.Action == "" {
			d.Action = core.RedactionActionCancel
		}
		if d.Scope == "" {
			d.Scope = core.RedactionScopeOnce
		}
		return d, nil
	case <-ctx.Done():
		return core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce}, nil
	}
}

func (s *rpcSession) handleRedactionResponse(req rpcRequest) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if len(req.Params) > 0 {
		var p struct {
			Action string `json:"action"`
			Scope  string `json:"scope"`
		}
		if json.Unmarshal(req.Params, &p) == nil {
			if p.Action != "" {
				action = strings.ToLower(strings.TrimSpace(p.Action))
			}
			if p.Scope != "" {
				scope = strings.ToLower(strings.TrimSpace(p.Scope))
			}
		}
	}
	var dec core.RedactionDecision
	switch action {
	case "mask":
		dec.Action = core.RedactionActionMask
	case "send", "allow":
		dec.Action = core.RedactionActionSend
	default:
		dec.Action = core.RedactionActionCancel
	}
	switch scope {
	case "session", "project", "global":
		dec.Scope = core.RedactionScope(scope)
	default:
		dec.Scope = core.RedactionScopeOnce
	}
	s.mu.Lock()
	ch := s.redactionWait
	s.redactionWait = nil
	s.mu.Unlock()
	if ch == nil {
		s.respondError(req.ID, "no_pending_redaction", "no pending redaction request")
		return
	}
	ch <- dec
	s.respond(req.ID, map[string]any{"accepted": true})
}

func (s *rpcSession) respond(id json.RawMessage, result map[string]any) {
	fields := map[string]any{"ok": true, "result": result}
	if len(id) > 0 && json.Valid(id) {
		fields["id"] = id
	} else {
		fields["id"] = nil
	}
	s.out.emit("response", fields)
}

func (s *rpcSession) respondError(id json.RawMessage, code, message string) {
	fields := map[string]any{
		"ok":    false,
		"error": map[string]any{"code": code, "message": message},
	}
	if len(id) > 0 && json.Valid(id) {
		fields["id"] = id
	} else {
		fields["id"] = nil
	}
	s.out.emit("response", fields)
}

// EOF: "run_rpc.go"
