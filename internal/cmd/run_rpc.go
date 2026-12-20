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
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/version"
)

// rpcSession serves the line-delimited JSON-RPC-like command loop used by
// `we run --mode rpc`. Commands arrive on stdin; responses and prompt events
// are written to stdout as JSONL with request correlation via `id`.
type rpcSession struct {
	ctx                        context.Context
	streams                    IO
	out                        *jsonEventWriter
	model                      string
	modelRef                   string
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
	systemPrompt               string
	appendSystem               string
	pricing                    core.Pricing
	thinking                   string
	audit                      *audit.Recorder
	managed                    *policy.Policy
	extDispatch                func(context.Context, string, any)
	maxParallelSubagents       int
	toolLimits                 tools.Limits
	maxSessionTokens           int
	maxSessionCost             float64
	maxSessionDuration         time.Duration
	compactionEnabled          bool
	contextWindow              int
	compactionReserveTokens    int
	compactionKeepRecentTokens int
	autoContinueAtUsageLimit   bool

	mu      sync.Mutex
	history []llm.Message
	active  bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

type rpcRequest struct {
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Command string          `json:"command"`
	Params  json.RawMessage `json:"params"`
	Prompt  string          `json:"prompt"`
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
	// EOF on stdin: let an in-flight prompt finish and exit cleanly.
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
			MaxTokens:                  s.maxTokens,
			MaxSteps:                   s.maxSteps,
			Mode:                       s.mode,
			Registry:                   s.registry,
			Client:                     s.client,
			History:                    history,
			Permissions:                s.permissions,
			Redaction:                  s.redaction,
			SystemPrompt:               s.systemPrompt,
			AppendSystemPrompt:         s.appendSystem,
			Subagents:                  s.subagents,
			SubagentEvents:             onEvent,
			NoContextFiles:             s.noContext,
			Pricing:                    s.pricing,
			Thinking:                   s.thinking,
			OnEvent:                    onEvent,
			ExtensionEvent:             extensionEvent,
			Audit:                      s.audit,
			AuditActor:                 "main",
			ToolLimits:                 s.toolLimits,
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
					if saveErr := s.store.Save(context.Background(), &sess); saveErr != nil {
						s.out.emitFor("error", map[string]any{"source": "session", "message": saveErr.Error()}, reqID)
					}
				}
			}
			code := "prompt_failed"
			if errors.Is(err, context.Canceled) {
				code = "aborted"
			}
			s.out.emitFor("error", map[string]any{"source": "run", "message": err.Error()}, reqID)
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
			if err := s.store.Save(context.Background(), &sess); err != nil {
				s.out.emitFor("error", map[string]any{"source": "session", "message": err.Error()}, reqID)
				s.respondError(req.ID, "session_failed", err.Error())
				return
			}
		}
		s.out.emitFor("message", map[string]any{"role": "assistant", "text": res.Text}, reqID)
		usage := usageJSON(res.Usage)
		s.out.emitFor("usage", usage, reqID)
		s.out.emitFor("done", map[string]any{"text": res.Text}, reqID)
		s.respond(req.ID, map[string]any{"text": res.Text, "usage": usage})
	}()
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
