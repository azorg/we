// File: "agent.go"

package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/compaction"
	"github.com/azorg/we/pkg/redact"
)

// TurnDecision controls whether the stateful agent loop ends or continues
// after a completed turn.
type TurnDecision string

// Turn describes one completed assistant turn for FinishTurn hooks.
type Turn struct {
	// Assistant is the masked assistant message stored in history.
	Assistant llm.Message

	// ToolResults are the masked tool results produced by this turn.
	ToolResults []llm.ContentBlock

	// Messages is the current masked conversation history.
	Messages []llm.Message

	// Usage is the cumulative usage of the current Run so far.
	Usage Usage
}

// Hooks are optional stateful-agent extension points. They run inside the
// core loop and may be wired by CLI/TUI/extension layers.
type Hooks struct {
	// PrepareRequest may adjust the outbound request (system, tools, model
	// parameters) before redaction and sending.
	PrepareRequest func(ctx context.Context, req *llm.Request) error

	// TransformContext may rewrite/prune the conversation before each model
	// request (for example custom compaction).
	TransformContext func(ctx context.Context, messages []llm.Message) ([]llm.Message, error)

	// FinishTurn runs after an assistant turn and its tool batch.
	FinishTurn func(ctx context.Context, turn Turn) (TurnDecision, error)

	// BeforeToolCall may reject a tool call before execution.
	BeforeToolCall func(ctx context.Context, call llm.ContentBlock) error

	// AfterToolCall observes a completed tool call/result pair.
	AfterToolCall func(ctx context.Context, call, result llm.ContentBlock)
}

type queuedPrompt struct {
	prompt      string
	attachments []llm.ContentBlock
}

// Agent is a stateful agent-loop instance. It keeps the conversation,
// cumulative usage, steering/follow-up queues and hooks across Run calls.
// One Agent must not run two prompts concurrently; Steer/FollowUp are safe to
// call from another goroutine while Run is active.
type Agent struct {
	opts     Options
	workDir  string
	system   string
	reg      *tools.Registry
	re       *redact.Engine
	messages []llm.Message
	usage    Usage

	// inputAdded tracks pending additions until the provider accepts the step.
	inputAdded bool

	// subagentUsage accumulates usage reported by subagent runs during the
	// current step; runLoop folds it into the session usage and limits.
	subagentUsage Usage

	// subagentSeq allocates unique subagent identifiers for the "agent" tool
	// across parallel subagent batches.
	subagentSeq atomic.Int64

	// subagentEmitMu serializes SubagentEvents calls so a frontend receives
	// events of parallel subagents one at a time.
	subagentEmitMu sync.Mutex

	// stats accumulates Outcome diagnostics for the active Run.
	stats *runStats

	mu        sync.Mutex
	running   bool
	steering  []queuedPrompt
	followUps []queuedPrompt
}

// NewAgent validates options and creates a stateful agent with optional
// initial History. Call Run to execute a prompt.
func NewAgent(opts Options) (*Agent, error) {
	if opts.Client == nil {
		return nil, fmt.Errorf("core: missing LLM client")
	}
	if opts.WorkDir == "" {
		opts.WorkDir = "."
	}
	workDir, err := filepath.Abs(opts.WorkDir)
	if err != nil {
		return nil, fmt.Errorf("core: resolve workdir: %w", err)
	}
	if strings.TrimSpace(opts.Model) == "" {
		return nil, fmt.Errorf("core: missing model")
	}
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = DefaultMaxTokens
	}
	if opts.MaxSteps <= 0 {
		opts.MaxSteps = DefaultMaxSteps
	}
	if opts.Mode == "" {
		opts.Mode = PermissionChat
	} else if m, err := perm.ParseMode(string(opts.Mode)); err == nil {
		opts.Mode = PermissionMode(m)
	}
	if opts.ManagedPolicy != nil {
		if opts.ManagedPolicy.RequireSandbox && tools.SandboxKind() == "none" {
			return nil, fmt.Errorf("core: managed policy requires an OS sandbox, but none is available")
		}
		if capped := opts.ManagedPolicy.CapMode(string(opts.Mode)); capped != string(opts.Mode) {
			opts.Mode = PermissionMode(capped)
		}
	}
	reg := opts.Registry
	if reg == nil {
		reg = tools.NewDefaultBuiltins()
	}
	re := opts.Redaction
	if re == nil {
		re = redact.NewDefault()
	}
	re.SetWorkspace(workDir)
	system := buildAgentSystemPrompt(workDir, opts, re, reg)
	messages := make([]llm.Message, 0, len(opts.History))
	for _, msg := range opts.History {
		messages = append(messages, unmaskMessage(re, msg))
	}
	agent := &Agent{
		opts:     opts,
		workDir:  workDir,
		system:   system,
		reg:      reg,
		re:       re,
		messages: messages,
	}
	agent.opts.SubagentUsage = agent.addSubagentUsage
	return agent, nil
}

// addSubagentUsage accumulates usage reported by a subagent run so the next
// loop step folds it into the session usage and limits. Safe for concurrent
// use (parallel subagent batches report from worker goroutines).
func (a *Agent) addSubagentUsage(u Usage) {
	a.mu.Lock()
	a.subagentUsage = mergeUsage(a.subagentUsage, u)
	a.mu.Unlock()
}

// takeSubagentUsage returns the accumulated subagent usage and resets the
// accumulator so the same report is never counted twice.
func (a *Agent) takeSubagentUsage() Usage {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.subagentUsage
	a.subagentUsage = Usage{}
	return u
}

// checkSessionLimits enforces the session token and cost limits against the
// given accumulated usage.
func (a *Agent) checkSessionLimits(usage Usage) error {
	totalTokens := usage.TotalTokens
	if totalTokens == 0 {
		totalTokens = usage.InputTokens + usage.OutputTokens
	}
	if a.opts.SessionMaxTokens > 0 && totalTokens > a.opts.SessionMaxTokens {
		return fmt.Errorf("core: session token limit exceeded (%d > %d)", totalTokens, a.opts.SessionMaxTokens)
	}
	if a.opts.SessionMaxCost > 0 && usage.CostKnown && usage.Cost > a.opts.SessionMaxCost {
		return fmt.Errorf("core: session cost limit exceeded (%.6f > %.6f %s)", usage.Cost, a.opts.SessionMaxCost, usage.Currency)
	}
	return nil
}

// Steer queues a user message to be delivered before the next model request
// while a Run is active (pi steering semantics).
func (a *Agent) Steer(prompt string, attachments []llm.ContentBlock) error {
	return a.enqueue(&a.steering, prompt, attachments)
}

// FollowUp queues a user message to run after the current turn would end.
func (a *Agent) FollowUp(prompt string, attachments []llm.ContentBlock) error {
	return a.enqueue(&a.followUps, prompt, attachments)
}

func (a *Agent) enqueue(dst *[]queuedPrompt, prompt string, attachments []llm.ContentBlock) error {
	if strings.TrimSpace(prompt) == "" {
		return fmt.Errorf("core: empty queued prompt")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	*dst = append(*dst, queuedPrompt{
		prompt:      prompt,
		attachments: append([]llm.ContentBlock(nil), attachments...),
	})
	return nil
}

// QueuedPrompts returns the currently pending steering and follow-up prompts.
func (a *Agent) QueuedPrompts() (steering, followUps []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, q := range a.steering {
		steering = append(steering, q.prompt)
	}
	for _, q := range a.followUps {
		followUps = append(followUps, q.prompt)
	}
	return steering, followUps
}

// Messages returns a copy of the current masked conversation history.
func (a *Agent) Messages() []llm.Message {
	a.mu.Lock()
	defer a.mu.Unlock()
	return copyMessages(a.messages)
}

// Usage returns the cumulative usage across all Run calls on this Agent.
func (a *Agent) Usage() Usage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.usage
}

// Run executes one prompt through the stateful loop. Attachments are extra
// content blocks (for example images) for this prompt. Queued steering and
// follow-up prompts are consumed inside the same Run according to pi
// semantics; Result.Usage covers this Run only.
func (a *Agent) Run(ctx context.Context, prompt string, attachments []llm.ContentBlock) (Result, error) {
	if strings.TrimSpace(prompt) == "" {
		return Result{}, fmt.Errorf("core: empty prompt")
	}
	if attachments == nil {
		attachments = a.opts.Attachments
	}
	validateOpts := a.opts
	validateOpts.Attachments = attachments
	if err := validateAttachments(validateOpts); err != nil {
		return Result{}, err
	}
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return Result{}, fmt.Errorf("core: agent is already running")
	}
	a.running = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
	}()
	runCtx := ctx
	if limit := a.opts.SessionMaxDuration; limit > 0 {
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > limit {
			var cancel context.CancelFunc
			runCtx, cancel = context.WithTimeoutCause(ctx, limit, fmt.Errorf("core: session duration limit exceeded (%s)", limit))
			defer cancel()
		}
	}
	previous := a.messages
	extended, err := a.extendPrompt(runCtx, prompt, len(attachments))
	if err != nil {
		return Result{}, err
	}
	a.messages = append(a.messages, a.userMessage(extended, attachments))
	a.inputAdded = extended != prompt
	stats := newRunStats()
	a.stats = stats
	defer func() { a.stats = nil }()
	a.emitExtension("input", map[string]any{"prompt": prompt, "attachments": len(attachments)})
	a.emitExtension("before_agent_start", map[string]any{"prompt": prompt, "model": a.opts.Model, "workdir": a.workDir})
	a.emitExtension("agent_start", map[string]any{"model": a.opts.Model, "workdir": a.workDir})
	res, err := a.runLoop(runCtx, previous)
	res.Outcome = a.finalizeOutcome(stats, err)
	a.mu.Lock()
	a.usage = mergeUsage(a.usage, res.Usage)
	a.mu.Unlock()
	a.emitExtension("agent_end", map[string]any{"model": a.opts.Model, "error": err != nil})
	a.emitExtension("agent_settled", map[string]any{
		"model": a.opts.Model, "reason": string(res.Outcome.Reason), "error": res.Outcome.Error,
		"steps": res.Outcome.Steps, "windows": res.Outcome.Windows, "tool_calls": res.Outcome.ToolCalls,
		"retries": res.Outcome.Retries, "compactions": res.Outcome.Compactions,
		"token_continuations": res.Outcome.TokenContinuations, "duration_ms": res.Outcome.DurationMs,
	})
	return res, err
}

func mergeUsage(dst, src Usage) Usage {
	dst.InputTokens += src.InputTokens
	dst.OutputTokens += src.OutputTokens
	dst.TotalTokens += src.TotalTokens
	dst.RequestBytes += src.RequestBytes
	dst.ResponseBytes += src.ResponseBytes
	dst.DurationMs += src.DurationMs
	dst.EnergyKWh += src.EnergyKWh
	dst.Cost += src.Cost
	if src.CostKnown {
		dst.CostKnown = true
		dst.Currency = src.Currency
	}
	return dst
}

func copyMessages(messages []llm.Message) []llm.Message {
	return append([]llm.Message(nil), messages...)
}

func (a *Agent) userMessage(prompt string, attachments []llm.ContentBlock) llm.Message {
	var userContent any = prompt
	if len(attachments) > 0 {
		blocks := make([]llm.ContentBlock, 0, len(attachments)+1)
		blocks = append(blocks, llm.ContentBlock{Type: "text", Text: prompt})
		blocks = append(blocks, attachments...)
		userContent = blocks
	}
	return llm.Message{Role: "user", Content: userContent}
}

func (a *Agent) drainQueuesIntoMessages(ctx context.Context, includeFollowUps bool, emit func(Event)) error {
	a.mu.Lock()
	steering := a.steering
	a.steering = nil
	var followUps []queuedPrompt
	if includeFollowUps {
		followUps = a.followUps
		a.followUps = nil
	}
	a.mu.Unlock()
	for _, q := range append(steering, followUps...) {
		prompt, err := a.extendPrompt(ctx, q.prompt, len(q.attachments))
		if err != nil {
			return err
		}
		if emit != nil {
			emit(Event{Type: EventUserMessage, Delta: q.prompt})
		}
		a.inputAdded = a.inputAdded || prompt != q.prompt
		a.messages = append(a.messages, a.userMessage(prompt, q.attachments))
	}
	return nil
}

func (a *Agent) hasSteering() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.steering) > 0
}

func (a *Agent) hasFollowUps() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.followUps) > 0
}

func (a *Agent) result(text string, usage Usage) Result {
	return Result{Text: text, Messages: unmaskMessagesForOutput(a.re, a.messages), Usage: usage}
}

// partialResult keeps the streamed assistant text of an aborted provider call
// (TD-009): the raw assistant text is appended to the session history (the
// session stores decoded text, D-176) so `we run` and the TUI persist
// completed work on abort, and the decoded text becomes Result.Text (the
// caller still reports the error).
func (a *Agent) partialResult(shown, raw string, usage Usage, emit func(Event)) Result {
	if strings.TrimSpace(shown) == "" {
		return a.result("", usage)
	}
	if strings.TrimSpace(raw) != "" && len(a.messages) > 0 {
		a.messages = append(a.messages, llm.Message{
			Role:    "assistant",
			Content: []llm.ContentBlock{{Type: "text", Text: raw}},
		})
	}
	if emit != nil {
		emit(Event{Type: EventTurnEnd, Delta: shown, Final: true})
	}
	a.emitExtension("message_end", map[string]any{"role": "assistant", "text": shown, "tool_calls": 0, "partial": true})
	return a.result(shown, usage)
}

func (a *Agent) emitExtension(name string, payload map[string]any) {
	safeExtensionEvent(a.opts.ExtensionEvent, name, payload)
}

// emitUsageExtension reports cumulative run usage/cost to extension hooks.
func (a *Agent) emitUsageExtension(u Usage) {
	a.emitExtension("usage", map[string]any{
		"session_id": a.opts.SessionID,
		"model":      a.opts.Model,
		"usage": map[string]any{
			"input_tokens":   u.InputTokens,
			"output_tokens":  u.OutputTokens,
			"total_tokens":   u.TotalTokens,
			"request_bytes":  u.RequestBytes,
			"response_bytes": u.ResponseBytes,
			"duration_ms":    u.DurationMs,
			"energy_kwh":     u.EnergyKWh,
			"cost":           u.Cost,
			"cost_known":     u.CostKnown,
			"currency":       u.Currency,
		},
	})
}

func emitExtension(opts Options, name string, payload map[string]any) {
	safeExtensionEvent(opts.ExtensionEvent, name, payload)
}

// safeExtensionEvent isolates extension hook failures (including panics) from
// the agent loop; hook errors are logged/handled by the dispatcher layer.
func safeExtensionEvent(fn func(string, map[string]any), name string, payload map[string]any) {
	if fn == nil {
		return
	}
	defer func() { _ = recover() }()
	fn(name, payload)
}

func (a *Agent) runLoop(ctx context.Context, previous []llm.Message) (Result, error) {
	var usage Usage
	var resumeWindow providerResumeWindow
	stats := a.stats
	if stats == nil {
		stats = newRunStats()
		a.stats = stats
	}
	emit := func(ev Event) {
		if ev.Type == EventRetry {
			stats.retries++
		}
		if a.opts.OnEvent != nil {
			a.opts.OnEvent(ev)
		}
	}
	accountProviderUsage := func(resp *llm.Response, dur time.Duration) {
		usage = addUsage(usage, resp.Usage)
		usage.ResponseBytes += resp.WireBytes
		usage.DurationMs += dur.Milliseconds()
		usage = accountCost(usage, a.opts.Pricing, resp.Usage, dur)
		emit(Event{Type: EventUsage, Usage: usage})
		a.emitUsageExtension(usage)
	}
	var accountedRetryTime time.Duration
	newProviderCall := func() *llm.ProviderCall {
		calls := llm.NewProviderCall(a.opts.Client)
		calls.OnRetryUsage = func(resp *llm.Response, dur time.Duration) error {
			accountedRetryTime += dur
			accountProviderUsage(resp, dur)
			return a.checkSessionLimits(usage)
		}
		return calls
	}
	rollback := func(err error) (Result, error) {
		if len(a.opts.RequestAppenders) > 0 {
			a.messages = previous
		}
		return a.result("", usage), err
	}
	continuingText := false
	var truncatedText strings.Builder
	truncations := 0
	thinkingOnlyRetries := 0
	lastProgressSig := ""
	progressRepeats := 0
	lastFailureClass := ""
	failureRepeats := 0
	for step := 0; ; step++ {
		if a.opts.MaxSteps > 0 && step >= a.opts.MaxSteps {
			if stats.windowProductive {
				stats.windows++
				stats.windowProductive = false
				text := fmt.Sprintf(stepCheckpointText, a.opts.MaxSteps, stats.windows)
				emit(Event{
					Type: EventStepCheckpoint, Delta: text,
					Step: stats.steps, Window: stats.windows, MaxSteps: a.opts.MaxSteps,
				})
				a.emitExtension("step_checkpoint", map[string]any{
					"window": stats.windows, "checkpoint_steps": a.opts.MaxSteps,
					"steps": stats.steps, "tool_calls": stats.toolCalls, "text": text,
				})
				step = -1
				continue
			}
			stats.reason = FinishBudgetExhausted
			return a.stepLimitFallback(usage, step, "", nil, emit), nil
		}
		stats.steps++
		a.emitExtension("turn_start", map[string]any{"step": step})
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return a.result("", usage), context.Cause(ctx)
		}
		// Deliver steering messages queued while the previous request/tool batch
		// was running before preparing the next model request.
		if err := a.drainQueuesIntoMessages(ctx, false, emit); err != nil {
			return rollback(err)
		}
		if err := a.compactIfNeeded(ctx, emit); err != nil {
			return rollback(err)
		}
		if err := a.transformContext(ctx); err != nil {
			return rollback(err)
		}
		var toolDefs []llm.Tool
		reqSystem := a.system
		if !continuingText {
			toolDefs = toolDefinitions(a.reg, a.opts.Subagents != nil)
		}
		req := llm.Request{
			Model:     a.opts.Model,
			MaxTokens: a.opts.MaxTokens,
			System:    reqSystem,
			Messages:  copyMessages(a.messages),
			Tools:     toolDefs,
			Thinking:  thinkingLevelForStep(ctx, a.opts.Thinking),
		}
		if a.opts.Hooks.PrepareRequest != nil {
			if err := a.opts.Hooks.PrepareRequest(ctx, &req); err != nil {
				return rollback(err)
			}
		}
		extra, appendErr := a.extendRequest(ctx, &req, step)
		if appendErr != nil {
			return rollback(appendErr)
		}
		a.emitExtension("context", map[string]any{"messages": len(req.Messages), "step": step})
		a.emitExtension("context_with_system", map[string]any{"system": len(req.System), "tools": len(req.Tools), "step": step})
		a.emitExtension("before_provider_request", map[string]any{
			"model": req.Model, "messages": len(req.Messages), "tools": len(req.Tools), "max_tokens": req.MaxTokens, "thinking": req.Thinking,
		})
		resumeRedaction := a.recoveryRedaction()
		outbound, gateErr := a.prepareOutboundRequest(ctx, req)
		if gateErr != nil {
			return rollback(gateErr)
		}
		var resp *llm.Response
		var callDur time.Duration
		overflowRetried := false
		usageLimitWaits := 0
		calls := newProviderCall()
		markIssuedRequest(a.re, outbound)
		resumeAttempt := 0
		var resumeDelay time.Duration
		var resumeBlocked bool
		for {
			var knownOutput, attemptBarrier bool
			var rawText, shownText string
			var err error
			accountedRetryTime = 0
			resp, callDur, knownOutput, attemptBarrier, rawText, shownText, err = a.callProvider(ctx, outbound, calls, resumeAttempt > 0, emit)
			callDur -= accountedRetryTime
			resumeBlocked = resumeBlocked || attemptBarrier
			if err == nil {
				a.inputAdded = false
				break
			}
			if resp != nil && (len(resp.Usage) > 0 || resp.WireBytes > 0) {
				accountProviderUsage(resp, callDur)
			}
			if ctx.Err() == nil {
				if limitErr := a.checkSessionLimits(usage); limitErr != nil {
					return a.partialResult(shownText, rawText, usage, emit), limitErr
				}
			}
			// Overflow recovery may issue a provider call for compaction itself.
			// It does not own a wait: leave the original error if the server
			// does not yet permit another request.
			overflow := !knownOutput && !overflowRetried && a.opts.CompactionEnabled && contextOverflowError(err)
			overflowBlocked := overflow && !llm.ServerAllowsRetryNow(err, time.Now())
			if ctx.Err() == nil && overflow && !overflowBlocked {
				compacted, compactErr := a.compactForOverflow(ctx, emit)
				if compactErr != nil {
					return rollback(compactErr)
				}
				if compacted {
					overflowRetried = true
					req.Messages = copyMessages(a.messages)
					if err := a.applyContext(&req, extra); err != nil {
						return rollback(err)
					}
					resumeRedaction = a.recoveryRedaction()
					outbound, gateErr = a.prepareOutboundRequest(ctx, req)
					if gateErr != nil {
						return rollback(gateErr)
					}
					calls = newProviderCall()
					markIssuedRequest(a.re, outbound)
					resumeAttempt, resumeDelay, resumeBlocked = 0, 0, false
					continue
				}
			}
			if !overflowBlocked && !knownOutput && a.opts.AutoContinueAtUsageLimit && llm.IsUsageLimit(err) && usageLimitWaits < maxUsageLimitWaits {
				now := time.Now()
				delay, known := llm.UsageLimitRetryDelay(err, now)
				if !known {
					delay = llm.DefaultUsageLimitWait
				}
				deadline, bounded := ctx.Deadline()
				wake := now.Add(delay)
				if ctx.Err() == nil && delay <= maxUsageLimitWait && (!bounded || wake.Before(deadline)) {
					usageLimitWaits++
					emit(Event{
						Type:         EventRetry,
						RetryAttempt: usageLimitWaits,
						RetryTotal:   maxUsageLimitWaits,
						DelayMs:      delay.Milliseconds(),
					})
					if serr := sleepContext(ctx, time.Until(wake)); serr != nil {
						return a.result("", usage), context.Cause(ctx)
					}
					continue
				}
			}
			if policy := a.opts.ProviderResume; !resumeBlocked && policy.enabled() {
				candidateAt := time.Now()
				if at, ok := llm.ProviderResumeCandidate(err, candidateAt); ok {
					resumeDelay = policy.nextDelay(resumeDelay)
					if a.opts.RecoveryProposals == nil {
						ready, waitErr := resumeWindow.wait(ctx, candidateAt, at, resumeDelay, resumeAttempt+1, emit, func() error {
							return a.checkProviderResume(usage, resumeRedaction)
						})
						if ready {
							resumeAttempt++
							continue
						}
						if waitErr != nil {
							err = waitErr
						}
					} else if reason, known := recoveryProposalReasonFromString(llm.ProviderResumeReason(err)); known {
						if preflightErr := a.checkProviderResume(usage, resumeRedaction); preflightErr != nil {
							err = preflightErr
						} else {
							attempt := resumeAttempt + 1
							deadline := resumeWindow.deadlineFor(ctx, candidateAt)
							notBefore := at
							if local := candidateAt.Add(resumeDelay); local.After(notBefore) {
								notBefore = local
							}
							plan, planErr := evaluateRecoveryProposals(ctx, recoveryProposalCandidate{
								input:     recoveryProposalInput{reason: reason, attempt: attempt},
								notBefore: notBefore,
								deadline:  deadline,
							}, adaptRecoveryProposalSource(a.opts.RecoveryProposals))
							if planErr == nil {
								ready, waitErr := resumeWindow.waitPlan(ctx, deadline, plan, attempt, emit, func() error {
									return a.checkProviderResume(usage, resumeRedaction)
								})
								if ready {
									resumeAttempt++
									continue
								}
								if waitErr != nil {
									err = waitErr
								}
							}
						}
					}
				}
			}
			if ctx.Err() != nil {
				err = context.Cause(ctx)
			}
			return a.partialResult(shownText, rawText, usage, emit), err
		}
		inTok, outTok, _, _ := usageCounts(resp.Usage)
		a.emitExtension("after_provider_response", map[string]any{
			"model": req.Model, "stop_reason": resp.StopReason,
			"input_tokens": inTok, "output_tokens": outTok,
		})
		a.emitExtension("message_start", map[string]any{"role": "assistant", "stop_reason": resp.StopReason})
		if reqJSON, err := json.Marshal(outbound); err == nil {
			usage.RequestBytes += len(reqJSON)
		}
		accountProviderUsage(resp, callDur)
		if err := a.checkSessionLimits(usage); err != nil {
			return a.result("", usage), err
		}
		coerced, cerr := a.coerceTextualToolCalls(resp.Content)
		if cerr != nil {
			return a.result("", usage), textualToolCallError(cerr)
		}
		resp.Content = coerced
		maskedAssistant := llm.Message{Role: "assistant", Content: resp.Content}
		var toolUses []llm.ContentBlock
		for _, block := range resp.Content {
			if block.Type == "tool_use" {
				toolUses = append(toolUses, block)
			}
		}
		if len(toolUses) > 0 {
			stats.toolCalls += len(toolUses)
			stats.windowProductive = true
		}
		if resp.StopReason == "max_tokens" {
			text := a.re.Unmask(resp.Text())
			truncations++
			stats.tokenContinuations++
			if len(toolUses) == 0 {
				if terr := llm.TextualToolCallMarkupError(text); terr != nil {
					return a.result("", usage), textualToolCallError(terr)
				}
			}
			if len(toolUses) > 0 {
				sanitized, calls := sanitizeTruncatedToolCalls(maskedAssistant)
				a.messages = append(a.messages, sanitized)
				turnText := text
				if continuingText {
					turnText = truncatedText.String() + text
					truncatedText.Reset()
				}
				emit(Event{Type: EventTurnEnd, Delta: turnText, HasToolCalls: true})
				results := a.truncatedToolResults(calls, emit)
				a.messages = append(a.messages, llm.Message{Role: "user", Content: results})
				previous = a.messages
				decision, err := a.finishTurn(ctx, sanitized, results, usage)
				if err != nil {
					return a.result("", usage), err
				}
				if decision == TurnEnd {
					return a.result("", usage), nil
				}
				if truncations > maxTruncatedContinuations {
					return a.result("", usage), maxTokensContinuationError(a.opts.MaxTokens)
				}
				truncatedText.Reset()
				continuingText = false
				continue
			}
			if strings.TrimSpace(text) == "" {
				partial := truncatedText.String()
				if partial != "" {
					emit(Event{Type: EventTurnEnd, Delta: partial, Final: true})
				} else {
					emit(Event{Type: EventTurnEnd, Delta: "", Final: true})
				}
				return a.result(partial, usage), fmt.Errorf("core: model response truncated by max-tokens limit (%d); increase max-tokens", a.opts.MaxTokens)
			}
			a.messages = append(a.messages, maskedAssistant)
			truncatedText.WriteString(text)
			if truncations > maxTruncatedContinuations {
				prefix := truncatedText.String()
				emit(Event{Type: EventTurnEnd, Delta: prefix, Final: true})
				return a.result(prefix, usage), maxTokensContinuationError(a.opts.MaxTokens)
			}
			// Keep streamed deltas for one combined assistant turn and ask the
			// model to continue without repeating text already written.
			a.messages = append(a.messages, llm.Message{Role: "user", Content: truncatedTextContinuePrompt})
			previous = a.messages
			continuingText = true
			continue
		}
		truncations = 0
		text := a.re.Unmask(resp.Text())
		if continuingText {
			text = truncatedText.String() + text
			truncatedText.Reset()
			continuingText = false
		}
		assistantMessage := maskedAssistant
		thinkingOnly := len(toolUses) == 0 && strings.TrimSpace(text) == "" && hasThinkingContent(resp.Content)
		if len(toolUses) == 0 {
			if terr := llm.TextualToolCallMarkupError(text); terr != nil {
				return a.result("", usage), textualToolCallError(terr)
			}
		}
		if thinkingOnly && thinkingOnlyRetries < maxThinkingOnlyRetries {
			thinkingOnlyRetries++
			a.messages = append(a.messages, assistantMessage)
			a.messages = append(a.messages, llm.Message{Role: "user", Content: thinkingOnlyRetryPrompt})
			previous = a.messages
			continue
		}
		if !thinkingOnly {
			thinkingOnlyRetries = 0
		}
		a.messages = append(a.messages, assistantMessage)
		emit(Event{Type: EventTurnEnd, Delta: text, HasToolCalls: len(toolUses) > 0, Final: len(toolUses) == 0})
		a.emitExtension("message_end", map[string]any{"role": "assistant", "text": text, "tool_calls": len(toolUses)})
		previous = a.messages
		if len(toolUses) == 0 {
			if strings.TrimSpace(text) == "" {
				if thinkingOnly {
					return a.result("", usage), fmt.Errorf("core: model returned no text content after %d thinking-only attempts", thinkingOnlyRetries+1)
				}
				return a.result("", usage), fmt.Errorf("core: model returned no text content")
			}
			decision, err := a.finishTurn(ctx, assistantMessage, nil, usage)
			if err != nil {
				return a.result("", usage), err
			}
			if decision == TurnEnd {
				a.emitExtension("turn_end", map[string]any{"step": step, "text": text, "has_tool_calls": false, "final": true})
				return a.result(text, usage), nil
			}
			if decision == TurnContinue || a.hasSteering() {
				continue
			}
			if a.hasFollowUps() {
				if err := a.drainQueuesIntoMessages(ctx, true, emit); err != nil {
					return rollback(err)
				}
				continue
			}
			return a.result(text, usage), nil
		}
		a.emitExtension("turn_end", map[string]any{"step": step, "text": text, "tool_calls": len(toolUses), "has_tool_calls": len(toolUses) > 0, "final": len(toolUses) == 0})
		results := a.executeToolBatch(ctx, toolUses, emit)
		// Usage reported by executed subagent runs is part of the session:
		// fold it into the running total and enforce the session limits.
		usage = mergeUsage(usage, a.takeSubagentUsage())
		if err := a.checkSessionLimits(usage); err != nil {
			return a.result("", usage), err
		}
		a.messages = append(a.messages, llm.Message{Role: "user", Content: results})
		previous = a.messages
		decision, err := a.finishTurn(ctx, assistantMessage, results, usage)
		if err != nil {
			return a.result("", usage), err
		}
		if decision == TurnEnd {
			return a.result("", usage), nil
		}
		// Detect a non-progressing loop: consecutive tool batches with the same
		// calls and the same results must not burn the whole max-steps budget.
		sig := toolBatchProgressSignature(toolUses, results)
		if sig == lastProgressSig {
			progressRepeats++
		} else {
			lastProgressSig = sig
			progressRepeats = 1
		}
		if progressRepeats >= progressStallRepeatLimit {
			return a.progressStallFallback(usage, step, progressRepeats, toolBatchNames(toolUses), emit), nil
		}
		failureClass := toolBatchFailureClass(results)
		switch failureClass {
		case "":
			lastFailureClass = ""
			failureRepeats = 0
		case lastFailureClass:
			failureRepeats++
		default:
			lastFailureClass = failureClass
			failureRepeats = 1
		}
		if failureRepeats >= progressStallRepeatLimit {
			return a.progressStallFailureFallback(usage, step, failureRepeats, toolBatchNames(toolUses), failureClass, emit), nil
		}
		// Steering queued during the tool batch is drained at the top of the next iteration.
	}
}

// hasThinkingContent reports whether any content block carries non-empty
// reasoning/thinking text (used for bounded thinking-only recovery, BUG-0191).
func hasThinkingContent(blocks []llm.ContentBlock) bool {
	for _, block := range blocks {
		if block.Type == "thinking" && strings.TrimSpace(block.Thinking) != "" {
			return true
		}
	}
	return false
}

// sanitizeTruncatedToolCalls replaces incomplete tool_use inputs with valid
// JSON objects and assigns missing/duplicate IDs so the truncated assistant
// turn can be replayed with error tool_results instead of being executed.
func sanitizeTruncatedToolCalls(msg llm.Message) (llm.Message, []llm.ContentBlock) {
	blocks, ok := msg.Content.([]llm.ContentBlock)
	if !ok {
		return msg, nil
	}
	out := make([]llm.ContentBlock, len(blocks))
	copy(out, blocks)
	seen := map[string]bool{}
	var calls []llm.ContentBlock
	for i := range out {
		call := &out[i]
		if call.Type != "tool_use" {
			continue
		}
		if strings.TrimSpace(call.ID) == "" || seen[call.ID] {
			call.ID = fmt.Sprintf("call_truncated_%d", len(calls)+1)
		}
		seen[call.ID] = true
		if strings.TrimSpace(call.Name) == "" {
			call.Name = "unknown"
		}
		trimmed := strings.TrimSpace(string(call.Input))
		if !strings.HasPrefix(trimmed, "{") || !json.Valid(call.Input) {
			call.Input = json.RawMessage(`{}`)
		}
		calls = append(calls, *call)
	}
	msg.Content = out
	return msg, calls
}

// truncatedToolResults reports each truncated tool call as an error result so
// the model can re-issue it with complete arguments.
func (a *Agent) truncatedToolResults(calls []llm.ContentBlock, emit func(Event)) []llm.ContentBlock {
	results := make([]llm.ContentBlock, len(calls))
	for i, call := range calls {
		content := truncateToolOutput(fmt.Sprintf(truncatedToolRetryResult, call.Name))
		emit(Event{Type: EventToolStart, Tool: call.Name, Input: string(call.Input)})
		emit(Event{Type: EventError, Tool: call.Name, Output: content, IsError: true})
		emit(Event{Type: EventToolEnd, Tool: call.Name, Output: content, IsError: true})
		a.emitExtension("tool_call", map[string]any{"tool": call.Name, "input": string(call.Input)})
		a.emitExtension("tool_execution_start", map[string]any{"tool": call.Name, "input": string(call.Input)})
		payload := map[string]any{"tool": call.Name, "output": content, "is_error": true}
		a.emitExtension("tool_execution_update", payload)
		a.emitExtension("tool_result", payload)
		a.emitExtension("tool_execution_end", payload)
		results[i] = llm.ContentBlock{
			Type:      "tool_result",
			ToolUseID: call.ID,
			Content:   content,
			IsError:   true,
		}
	}
	return results
}

func maxTokensContinuationError(maxTokens int) error {
	return fmt.Errorf("core: model response truncated by max-tokens limit (%d); continuation limit (%d) reached; partial work preserved; increase max-tokens or send \"continue\"", maxTokens, maxTruncatedContinuations)
}

func unresolvedPlaceholderResult(call llm.ContentBlock, tokens []string) llm.ContentBlock {
	message := fmt.Sprintf("error: unresolved redaction placeholder(s) in %s arguments: %s; tool not executed (use the literal value from the user/tool output or ask the user; do not retry with modified values)", call.Name, strings.Join(tokens, ", "))
	return llm.ContentBlock{
		Type:      "tool_result",
		ToolUseID: call.ID,
		Content:   truncateToolOutput(message),
		IsError:   true,
	}
}

func (a *Agent) executeToolBatch(ctx context.Context, toolUses []llm.ContentBlock, emit func(Event)) []llm.ContentBlock {
	results := make([]llm.ContentBlock, len(toolUses))
	allAgents := len(toolUses) > 0
	for _, call := range toolUses {
		if call.Name != "agent" {
			allAgents = false
			break
		}
	}
	if allAgents && a.opts.MaxParallelSubagents > 1 && len(toolUses) > 1 {
		// Preflight every call sequentially: decode, hooks, authorization/
		// approval, subagent id allocation and start events. This keeps
		// approvals and callbacks serialized and assigns ids (s1, s2, ...) in
		// tool-call order before any worker starts (ADR-0026 §5.1).
		type preparedCall struct {
			call         llm.ContentBlock
			resource     string
			out          authOutcome
			nextSubagent func() (string, func(Event))
			warnings     []string
		}
		sem := make(chan struct{}, a.opts.MaxParallelSubagents)
		durations := make([]int64, len(toolUses))
		rejected := make([]bool, len(toolUses))
		blocked := make([]bool, len(toolUses))
		prepared := make([]preparedCall, len(toolUses))
		for i, call := range toolUses {
			decoded := call
			var unresolved []string
			if len(call.Input) > 0 {
				decoded.Input, unresolved = decodeToolInput(a.re, call.Input)
			}
			if len(unresolved) > 0 {
				rejected[i] = true
				results[i] = unresolvedPlaceholderResult(call, unresolved)
				continue
			}
			surrogateFindings := surrogateGuardFindings(a.re, call.Name, call.Input)
			if blocked := surrogateGuardBlocked(a.re, surrogateFindings); len(blocked) > 0 {
				rejected[i] = true
				results[i] = surrogateRejectionResult(call, a.re, blocked)
				continue
			}
			if a.opts.Hooks.BeforeToolCall != nil {
				if err := a.opts.Hooks.BeforeToolCall(ctx, decoded); err != nil {
					blocked[i] = true
					results[i] = llm.ContentBlock{
						Type:      "tool_result",
						ToolUseID: decoded.ID,
						Content:   truncateToolOutput("tool blocked: " + err.Error()),
						IsError:   true,
					}
					continue
				}
			}
			resource := beginToolCall(a.opts, decoded)
			out := authorizeToolDetailed(ctx, a.opts, a.reg, decoded, resource)
			item := preparedCall{call: decoded, resource: resource, out: out, warnings: surrogateFindingValues(surrogateFindings)}
			if out.err == nil && out.allowed && decoded.Name == "agent" && a.opts.Subagents != nil {
				id, sink := a.subagentCall()
				item.nextSubagent = func() (string, func(Event)) { return id, sink }
			}
			prepared[i] = item
		}
		var wg sync.WaitGroup
		for i := range toolUses {
			if rejected[i] || blocked[i] {
				continue
			}
			i := i
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer GuardPanic()
				sem <- struct{}{}
				defer func() { <-sem }()
				start := time.Now()
				item := prepared[i]
				result := executeAuthorizedTool(ctx, a.opts, a.reg, item.call, item.resource, item.out, item.nextSubagent)
				result = appendSurrogateWarning(result, item.warnings, item.call.Name)
				if a.opts.Hooks.AfterToolCall != nil {
					a.opts.Hooks.AfterToolCall(ctx, item.call, result)
				}
				results[i] = result
				durations[i] = time.Since(start).Milliseconds()
			}()
		}
		wg.Wait()
		for i, call := range toolUses {
			result := results[i]
			if rejected[i] {
				emit(Event{Type: EventToolStart, Tool: call.Name, Input: string(call.Input)})
			}
			if result.IsError {
				emit(Event{Type: EventError, Tool: call.Name, Output: result.Content, IsError: true, DurationMs: durations[i]})
			}
			emit(Event{Type: EventToolEnd, Tool: call.Name, Output: result.Content, IsError: result.IsError, DurationMs: durations[i]})
			results[i] = result
		}
		return results
	}
	for i, call := range toolUses {
		decoded := call
		var unresolved []string
		if len(call.Input) > 0 {
			decoded.Input, unresolved = decodeToolInput(a.re, call.Input)
		}
		start := time.Now()
		var result llm.ContentBlock
		if len(unresolved) > 0 {
			emit(Event{Type: EventToolStart, Tool: call.Name, Input: string(call.Input)})
			result = unresolvedPlaceholderResult(call, unresolved)
		} else {
			findings := surrogateGuardFindings(a.re, call.Name, call.Input)
			if blocked := surrogateGuardBlocked(a.re, findings); len(blocked) > 0 {
				emit(Event{Type: EventToolStart, Tool: call.Name, Input: string(call.Input)})
				result = surrogateRejectionResult(call, a.re, blocked)
			} else {
				result = a.executeToolWithHooks(ctx, decoded)
				result = appendSurrogateWarning(result, surrogateFindingValues(findings), decoded.Name)
			}
		}
		duration := time.Since(start).Milliseconds()
		if result.IsError {
			emit(Event{Type: EventError, Tool: call.Name, Output: result.Content, IsError: true, DurationMs: duration})
		}
		emit(Event{Type: EventToolEnd, Tool: call.Name, Output: result.Content, IsError: result.IsError, DurationMs: duration})
		results[i] = result
	}
	return results
}

// subagentCall allocates the identifier and the event sink of one "agent" tool
// call. Identifiers are unique across parallel calls: the loop numbers subagent
// calls 1, 2, ... and names them <prefix><N>, where the prefix is
// Options.SubagentIDPrefix or "s" when empty (top-level "s1", "s2", ...; a
// nested run passes "<parent id>." and gets "s1.1", "s1.2", ...). The sink tags
// each subagent event with that identifier unless the event already carries
// one, then forwards it to Options.SubagentEvents (nil when subagent events are
// disabled) and emits the subagent_start/subagent_end extension hooks for
// Options.ExtensionEvent (SPEC-D 5.6). The sink is nil only when both consumers
// are disabled.
func (a *Agent) subagentCall() (string, func(Event)) {
	prefix := a.opts.SubagentIDPrefix
	if prefix == "" {
		prefix = "s"
	}
	id := prefix + strconv.FormatInt(a.subagentSeq.Add(1), 10)
	events := a.opts.SubagentEvents
	hooks := a.opts.ExtensionEvent
	if events == nil && hooks == nil {
		return id, nil
	}
	return id, func(ev Event) {
		if ev.AgentID == "" {
			ev.AgentID = id
		}
		if events != nil {
			a.subagentEmitMu.Lock()
			events(ev)
			a.subagentEmitMu.Unlock()
		}
		if hooks == nil {
			return
		}
		switch ev.Type {
		case EventSubagentStart:
			a.emitExtension("subagent_start", subagentHookPayload(ev))
		case EventSubagentEnd:
			a.emitExtension("subagent_end", subagentHookPayload(ev))
		}
	}
}

// subagentHookPayload converts a subagent lifecycle event into the flat
// payload of the subagent_start/subagent_end extension hooks (SPEC-D 5.6).
func subagentHookPayload(ev Event) map[string]any {
	payload := map[string]any{}
	if ev.AgentID != "" {
		payload["agent_id"] = ev.AgentID
	}
	if ev.AgentRole != "" {
		payload["agent_role"] = ev.AgentRole
	}
	info := ev.Subagent
	if info == nil {
		return payload
	}
	payload["id"] = info.ID
	payload["parent_id"] = info.ParentID
	payload["role"] = info.Role
	payload["model"] = info.Model
	payload["depth"] = info.Depth
	payload["status"] = info.Status
	payload["step"] = info.Step
	payload["max_steps"] = info.MaxSteps
	if ev.Type == EventSubagentEnd {
		payload["usage"] = map[string]any{
			"input_tokens":   info.Usage.InputTokens,
			"output_tokens":  info.Usage.OutputTokens,
			"total_tokens":   info.Usage.TotalTokens,
			"request_bytes":  info.Usage.RequestBytes,
			"response_bytes": info.Usage.ResponseBytes,
			"duration_ms":    info.Usage.DurationMs,
			"energy_kwh":     info.Usage.EnergyKWh,
			"cost":           info.Usage.Cost,
			"cost_known":     info.Usage.CostKnown,
			"currency":       info.Usage.Currency,
		}
	}
	return payload
}

func (a *Agent) executeToolWithHooks(ctx context.Context, call llm.ContentBlock) llm.ContentBlock {
	if a.opts.Hooks.BeforeToolCall != nil {
		if err := a.opts.Hooks.BeforeToolCall(ctx, call); err != nil {
			return llm.ContentBlock{
				Type:      "tool_result",
				ToolUseID: call.ID,
				Content:   truncateToolOutput("tool blocked: " + err.Error()),
				IsError:   true,
			}
		}
	}
	result := executeTool(ctx, a.opts, a.reg, call, a.subagentCall)
	if a.opts.Hooks.AfterToolCall != nil {
		a.opts.Hooks.AfterToolCall(ctx, call, result)
	}
	return result
}

func (a *Agent) finishTurn(ctx context.Context, assistant llm.Message, toolResults []llm.ContentBlock, usage Usage) (TurnDecision, error) {
	if a.opts.Hooks.FinishTurn == nil {
		return "", nil
	}
	return a.opts.Hooks.FinishTurn(ctx, Turn{
		Assistant:   maskMessage(a.re, assistant),
		ToolResults: maskBlocksForOutput(a.re, toolResults),
		Messages:    maskMessagesForOutput(a.re, a.messages),
		Usage:       usage,
	})
}

func (a *Agent) transformContext(ctx context.Context) error {
	if a.opts.Hooks.TransformContext == nil {
		return nil
	}
	msgs, err := a.opts.Hooks.TransformContext(ctx, copyMessages(a.messages))
	if err != nil {
		return err
	}
	if msgs != nil {
		a.messages = msgs
	}
	return nil
}

func (a *Agent) compactIfNeeded(ctx context.Context, emit func(Event)) error {
	if !a.opts.CompactionEnabled || a.opts.ContextWindow <= 0 || len(a.messages) == 0 {
		return nil
	}
	reserve := a.opts.CompactionReserveTokens
	if reserve < 0 {
		reserve = 0
	}
	if estimateContextTokens(a.messages) <= a.opts.ContextWindow-reserve {
		return nil
	}
	a.emitExtension("session_before_compact", map[string]any{
		"messages": len(a.messages), "context_window": a.opts.ContextWindow,
		"reserve_tokens": reserve, "keep_recent_tokens": a.opts.CompactionKeepRecentTokens,
	})
	res, _, err := a.opts.RequestAppenders.Compact(ctx, a.messages, compaction.Options{KeepRecentTokens: a.opts.CompactionKeepRecentTokens}, "auto", a.opts.ContextWindow)
	if err != nil {
		return err
	}
	if res.Removed > 0 {
		a.messages = res.Messages
		a.recordCompaction()
		if emit != nil {
			emit(Event{
				Type:          EventCompact,
				Delta:         "auto",
				ContextTokens: estimateContextTokens(a.messages),
			})
		}
		a.emitExtension("session_compact", map[string]any{
			"removed": res.Removed, "kept": res.Kept, "messages": len(a.messages),
		})
	}
	return nil
}

func estimateContextTokens(messages []llm.Message) int {
	total := 0
	for _, m := range messages {
		switch c := m.Content.(type) {
		case string:
			total += approxTokenCount(c)
		default:
			total += approxTokenCount(fmt.Sprint(c))
		}
	}
	return total
}

func approxTokenCount(text string) int {
	n := len([]rune(text))
	if n == 0 {
		return 1
	}
	return (n + 3) / 4
}

// stepLimitFallback stops the run with the D-90 status message and reports the
// observable cause (empty final response or provider error) through events and
// extension payloads instead of silently discarding it. The Result contract
// and session JSONL format stay unchanged.
func (a *Agent) stepLimitFallback(usage Usage, step int, cause string, causeErr error, emit func(Event)) Result {
	if a.stats != nil {
		a.stats.reason = FinishBudgetExhausted
	}
	text := stepLimitFallbackText(a.opts.MaxSteps)
	if detail := finalizationCauseText(cause, causeErr); detail != "" {
		text += " " + detail
	}
	a.messages = append(a.messages, llm.Message{
		Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: text}},
	})
	emit(Event{Type: EventTurnEnd, Delta: text, Final: true})
	message := map[string]any{
		"role": "assistant", "text": text,
		"reason": finalizationReasonStepLimit, "cause": cause,
		"step": step, "max_steps": a.opts.MaxSteps,
	}
	fallback := map[string]any{
		"reason": finalizationReasonStepLimit, "cause": cause,
		"step": step, "max_steps": a.opts.MaxSteps, "text": text,
	}
	if causeErr != nil {
		maskedErr := a.re.Mask(causeErr.Error())
		message["error"] = maskedErr
		fallback["error"] = maskedErr
	}
	a.emitExtension("message_end", message)
	a.emitExtension("turn_end", map[string]any{"step": step, "text": text, "reason": finalizationReasonStepLimit, "has_tool_calls": false, "final": true})
	a.emitExtension("finalization_fallback", fallback)
	return a.result(text, usage)
}

// progressStallFallback stops the run before the step limit when repeated
// identical tool calls make no progress. The partial history and usage are
// preserved; the stall is an explicit status (not an execution error) and its
// cause is reported through events/extension payloads.
func (a *Agent) progressStallFallback(usage Usage, step, repeats int, toolNames []string, emit func(Event)) Result {
	if a.stats != nil {
		a.stats.reason = FinishProgressStall
	}
	text := fmt.Sprintf(progressStallText, repeats, strings.Join(toolNames, ", "))
	a.messages = append(a.messages, llm.Message{
		Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: text}},
	})
	emit(Event{Type: EventTurnEnd, Delta: text, Final: true})
	a.emitExtension("message_end", map[string]any{
		"role": "assistant", "text": text, "reason": finalizationReasonProgressStall,
	})
	a.emitExtension("turn_end", map[string]any{
		"step": step, "text": text, "reason": finalizationReasonProgressStall,
		"has_tool_calls": false, "final": true,
	})
	a.emitExtension("finalization_fallback", map[string]any{
		"reason": finalizationReasonProgressStall,
		"step":   step, "max_steps": a.opts.MaxSteps,
		"repeats": repeats, "tools": strings.Join(toolNames, ", "), "text": text,
	})
	return a.result(text, usage)
}

// progressStallFailureFallback stops the run before the step limit when the
// same deterministic failure class repeats across consecutive tool batches
// without a successful result, including alternating commands or resources.
// The partial history and usage are preserved; the stall is an explicit status
// (not an execution error) and its cause is reported through events/extensions.
func (a *Agent) progressStallFailureFallback(usage Usage, step, repeats int, toolNames []string, failureClass string, emit func(Event)) Result {
	if a.stats != nil {
		a.stats.reason = FinishProgressStall
	}
	text := fmt.Sprintf(progressStallFailureText, failureClass, repeats, strings.Join(toolNames, ", "))
	a.messages = append(a.messages, llm.Message{
		Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: text}},
	})
	emit(Event{Type: EventTurnEnd, Delta: text, Final: true})
	a.emitExtension("message_end", map[string]any{
		"role": "assistant", "text": text, "reason": finalizationReasonProgressStall,
	})
	a.emitExtension("turn_end", map[string]any{
		"step": step, "text": text, "reason": finalizationReasonProgressStall,
		"has_tool_calls": false, "final": true,
	})
	a.emitExtension("finalization_fallback", map[string]any{
		"reason": finalizationReasonProgressStall,
		"step":   step, "max_steps": a.opts.MaxSteps,
		"repeats": repeats, "tools": strings.Join(toolNames, ", "),
		"failure_class": failureClass, "text": text,
	})
	return a.result(text, usage)
}

// toolBatchProgressSignature builds a stable signature of one tool batch:
// tool names with canonical JSON arguments plus each result's error flag and
// normalized content. Consecutive steps with the same signature made no
// observable progress (BUG 0045).
func toolBatchProgressSignature(calls, results []llm.ContentBlock) string {
	var b strings.Builder
	for _, call := range calls {
		b.WriteString("call:")
		b.WriteString(progressSignaturePart(call.Name))
		b.WriteString(progressSignaturePart(canonicalToolInput(call.Input)))
	}
	for _, result := range results {
		if result.IsError {
			b.WriteString("result:error:")
		} else {
			b.WriteString("result:ok:")
		}
		b.WriteString(progressSignaturePart(strings.TrimSpace(result.Content)))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// progressSignaturePart length-prefixes one signature part so boundaries
// between adjacent parts stay unambiguous.
func progressSignaturePart(part string) string {
	return strconv.Itoa(len(part)) + ":" + part + ";"
}

// canonicalToolInput normalizes tool-call arguments for progress signatures:
// valid JSON is re-encoded compactly with sorted object keys; any other input
// is used trimmed.
func canonicalToolInput(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return trimmed
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return trimmed
	}
	return string(canonical)
}

// toolBatchNames returns the unique tool names of a batch in call order for
// stall diagnostics.
func toolBatchNames(calls []llm.ContentBlock) []string {
	seen := map[string]bool{}
	var names []string
	for _, call := range calls {
		if call.Name == "" || seen[call.Name] {
			continue
		}
		seen[call.Name] = true
		names = append(names, call.Name)
	}
	return names
}

// EOF: "agent.go"
