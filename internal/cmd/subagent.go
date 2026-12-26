// File: "subagent.go"

package cmd

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	welog "github.com/azorg/we/internal/log"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/pkg/trust"
)

type subagentDepthKey struct{}

func subagentDepth(ctx context.Context) int {
	if v, ok := ctx.Value(subagentDepthKey{}).(int); ok {
		return v
	}
	return 0
}

func projectTrusted(workspace string) bool {
	cfg := loadDefaultConfig()
	decision, err := trust.Get(cfg.EffectiveAgentDir(), workspace)
	if err == nil && decision == trust.Trusted {
		return true
	}
	if err != nil || decision == trust.Ask {
		if cfg, cerr := config.Load(""); cerr == nil {
			switch strings.ToLower(strings.TrimSpace(cfg.DefaultProjectTrust)) {
			case "trusted":
				return true
			case "denied":
				return false
			}
		}
	}
	return false
}

// resolveProjectTrust applies the one-time --approve/--no-approve overrides
// without writing trust storage (D-34). A conflicting pair is an error.
func resolveProjectTrust(workspace string, approve, noApprove bool) (bool, error) {
	if approve && noApprove {
		return false, fmt.Errorf("--approve and --no-approve cannot be combined")
	}
	if approve {
		return true, nil
	}
	if noApprove {
		return false, nil
	}
	return projectTrusted(workspace), nil
}

func loadAgentRoles(workDir string) []agent.Role {
	return loadAgentRolesWithTrust(workDir, projectTrusted(workDir))
}

func loadAgentRolesWithTrust(workDir string, trusted bool) []agent.Role {
	roots := []string{filepath.Join(loadDefaultConfig().EffectiveAgentDir(), "agents")}
	// Project roles can override system prompts; only load them from a trusted
	// workspace (REQ-SEC-021).
	if trusted {
		roots = append([]string{filepath.Join(workDir, "agents")}, roots...)
	}
	return agent.LoadRoles(roots...)
}

// subagentParentRef maps core.SubagentRequest.ParentModel to a config model
// reference. core passes core.Options.Model (the bare model identifier), while
// config.Resolve expects provider/model[:thinking]; a bare identifier is
// resolved to the configured provider that defines it (the last/default
// provider when several define the same model).
func subagentParentRef(cfg config.Config, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || config.IsDefaultModelSpecial(raw) {
		return raw, nil
	}
	if _, _, _, err := config.ParseModelRef(raw); err == nil {
		if _, rerr := cfg.Resolve(raw); rerr == nil {
			return raw, nil
		}
	}
	var matches []string
	for _, m := range cfg.ListModels() {
		if m.Model == raw {
			matches = append(matches, m.Provider+"/"+raw)
		}
	}
	for _, pref := range []string{cfg.LastModel, cfg.DefaultModel} {
		provider, modelID, _, err := config.ParseModelRef(strings.TrimSpace(pref))
		if err != nil || modelID != raw {
			continue
		}
		for _, cand := range matches {
			if cand == provider+"/"+raw {
				return cand, nil
			}
		}
	}
	if len(matches) > 0 {
		return matches[0], nil
	}
	return "", fmt.Errorf("subagent: parent model %q is neither a configured provider/model reference nor a configured model identifier (pass a model override)", raw)
}

func makeSubagentRunner(cfg config.Config, workDir string, mode core.PermissionMode, perms *perm.Service, red *redact.Engine, redApprover core.RedactionApprover, roles []agent.Role, noContext, trusted bool, logger welog.Logger, auditRec *audit.Recorder, recovery ...core.RecoveryProposalSource) core.SubagentRunner {
	var recoveryProposals core.RecoveryProposalSource
	if len(recovery) > 0 {
		recoveryProposals = recovery[0]
	}
	maxDepth := cfg.SubagentMaxDepth
	if maxDepth < 1 {
		maxDepth = 1
	}
	var runner core.SubagentRunner
	runner = func(ctx context.Context, req core.SubagentRequest) (string, error) {
		depth := subagentDepth(ctx)
		if depth >= maxDepth {
			return "", fmt.Errorf("subagent recursion limit reached (max-depth=%d)", maxDepth)
		}
		role, _ := agent.FindRole(roles, req.Role)
		parentRef, err := subagentParentRef(cfg, req.ParentModel)
		if err != nil {
			return "", err
		}
		ref := agent.ResolveModel(req.Model, role.Model, parentRef, cfg.DefaultModel)
		if strings.TrimSpace(ref) == "" {
			return "", fmt.Errorf("no model resolved for subagent")
		}
		resolved, err := cfg.Resolve(ref)
		if err != nil {
			return "", err
		}
		key, err := config.ResolveAPIKey(resolved, cfg.EffectiveAgentDir())
		if err != nil {
			return "", err
		}
		if key == "" && llm.APIRequiresKey(resolved.API) {
			return "", fmt.Errorf("missing API key for subagent model %s (set %s or run we auth set)", resolved.Ref, resolved.APIKeyEnv)
		}
		client, err := newProviderClient(cfg, llm.ProviderSpec{
			API: resolved.API, BaseURL: resolved.BaseURL, APIKey: key, Headers: resolved.Headers,
			Proxy: resolved.Proxy, TLSInsecure: resolved.TLSInsecure, Timeout: llmTimeoutFromConfig(cfg),
		}, resolved.Model)
		if err != nil {
			return "", err
		}
		maxTokens := cfg.MaxTokens
		if role.MaxTokens > 0 {
			maxTokens = role.MaxTokens
		} else if resolved.MaxTokens > 0 {
			maxTokens = resolved.MaxTokens
		}
		managed, managedErr := policy.Load()
		if managedErr != nil {
			return "", managedErr
		}
		subMode := mode
		if managed != nil {
			if managed.RequireSandbox && tools.SandboxKind() == "none" {
				return "", fmt.Errorf("managed policy requires an OS sandbox, but none is available")
			}
			if capped := managed.CapMode(string(subMode)); capped != string(subMode) {
				subMode = core.PermissionMode(capped)
			}
		}
		maxSteps := cfg.MaxSteps
		if role.MaxSteps > 0 {
			maxSteps = role.MaxSteps
		}
		system := role.SystemPrompt
		runCtx := ctx
		cancel := func() {}
		roleTimeout := fmt.Errorf("subagent timed out after %ds", role.MaxDurationSeconds)
		if role.MaxDurationSeconds > 0 {
			runCtx, cancel = context.WithTimeoutCause(ctx, time.Duration(role.MaxDurationSeconds)*time.Second, roleTimeout)
		}
		defer cancel()
		runCtx = context.WithValue(runCtx, subagentDepthKey{}, depth+1)
		// parentID links a nested subagent to the subagent that started it; the
		// parent cycle assigns "s1.1" to a nested run of "s1".
		parentID := ""
		if i := strings.LastIndex(req.ID, "."); i > 0 {
			parentID = req.ID[:i]
		}
		idPrefix := ""
		if req.ID != "" {
			idPrefix = req.ID + "."
		}
		promptText := req.Prompt
		if red != nil {
			promptText = red.Mask(req.Prompt)
		}
		info := func(status string, step int, usage core.Usage) *core.SubagentInfo {
			return &core.SubagentInfo{
				ID: req.ID, ParentID: parentID, Role: role.Name, Prompt: promptText, Model: resolved.Ref,
				Depth: depth + 1, Status: status, Step: step, MaxSteps: maxSteps, Usage: usage,
			}
		}
		// forward relays a subagent event to the parent event stream, tagging it
		// with this subagent identity unless the event already carries one
		// (nested subagents tag the events of their own runs).
		var forward func(core.Event)
		if req.Emit != nil {
			forward = func(ev core.Event) {
				if ev.AgentID == "" {
					ev.AgentID = req.ID
				}
				if ev.AgentRole == "" {
					ev.AgentRole = role.Name
				}
				req.Emit(ev)
			}
		}
		if logger != nil {
			logger.Debug("subagent start", "role", role.Name, "model", resolved.Ref, "depth", depth+1, "max_steps", maxSteps, "max_tokens", maxTokens)
		}
		if auditRec != nil {
			_ = auditRec.Record(audit.Entry{
				Kind: "subagent", Actor: role.Name, Tool: role.Name, Decision: "ok",
				Mode: string(subMode), Rule: "role", Code: "start",
				Workspace: audit.Digest(workDir), ArgsDigest: audit.NormalizeArgs([]byte(req.Prompt)),
			})
		}
		if forward != nil {
			forward(core.Event{Type: core.EventSubagentStart, Subagent: info("running", 0, core.Usage{})})
		}
		var nested core.SubagentRunner
		if depth+1 < maxDepth {
			nested = runner
		}
		var step atomic.Int64
		onEvent := func(ev core.Event) {
			if ev.Type == core.EventTurnEnd {
				step.Add(1)
			}
			if forward != nil {
				forward(ev)
			}
			if logger == nil {
				return
			}
			switch ev.Type {
			case core.EventToolStart:
				logger.Debug("subagent tool start", "role", role.Name, "tool", ev.Tool)
			case core.EventToolEnd:
				if ev.IsError {
					logger.Warn("subagent tool end", "role", role.Name, "tool", ev.Tool, "error", true, "duration_ms", ev.DurationMs)
				} else {
					logger.Debug("subagent tool end", "role", role.Name, "tool", ev.Tool, "error", false, "duration_ms", ev.DurationMs)
				}
			}
		}
		res, err := core.Run(runCtx, core.Options{
			WorkDir:                    workDir,
			NoContextFiles:             noContext || !trusted,
			Model:                      resolved.Model,
			Provider:                   resolved.Provider,
			ModelName:                  resolved.ModelConfig.Name,
			MaxTokens:                  maxTokens,
			MaxSteps:                   maxSteps,
			SystemPrompt:               system,
			Mode:                       subMode,
			Registry:                   tools.NewDefaultBuiltins(),
			Client:                     client,
			Permissions:                perms,
			Redaction:                  red,
			RedactionApprover:          redApprover,
			RedactionPolicyUpdate:      redactionPolicyUpdate(workDir),
			Subagents:                  nested,
			ToolFilters:                req.ToolFilters,
			SubagentEvents:             forward,
			SubagentIDPrefix:           idPrefix,
			OnEvent:                    onEvent,
			Audit:                      auditRec,
			AuditActor:                 role.Name,
			Pricing:                    pricingFromModel(resolved.ModelConfig),
			ToolLimits:                 toolLimitsFromConfig(cfg),
			SessionMaxTokens:           cfg.Limits.SessionMaxTokens,
			SessionMaxCost:             cfg.Limits.SessionMaxCost,
			SessionMaxDuration:         sessionMaxDurationFromConfig(cfg),
			ManagedPolicy:              managed,
			MaxParallelSubagents:       cfg.Limits.ParallelSubagents,
			CompactionEnabled:          cfg.Compaction.Enabled,
			ContextWindow:              resolved.ContextWindow,
			CompactionReserveTokens:    cfg.Compaction.ReserveTokens,
			CompactionKeepRecentTokens: cfg.Compaction.KeepRecentTokens,
			AutoContinueAtUsageLimit:   cfg.AutoContinueAtUsageLimit,
			ProviderResume:             providerResumePolicy(cfg),
			RecoveryProposals:          recoveryProposals,
			DisableToolHomeExpansion:   !cfg.Tools.ExpandHome,
		}, req.Prompt)
		if req.ReportUsage != nil {
			// Report the subagent's own usage (including partial usage before
			// an error or timeout) so the parent session accounts for it and
			// enforces its token/cost limits.
			req.ReportUsage(res.Usage)
		}
		timedOut := err != nil && (errors.Is(err, roleTimeout) || errors.Is(runCtx.Err(), context.DeadlineExceeded))
		if forward != nil {
			status := "done"
			switch {
			case err == nil:
			case timedOut:
				status = "timeout"
			case errors.Is(err, context.Canceled):
				status = "aborted"
			default:
				status = "error"
			}
			forward(core.Event{Type: core.EventSubagentEnd, Subagent: info(status, int(step.Load()), res.Usage)})
		}
		if err != nil {
			if logger != nil {
				logger.Debug("subagent error", "role", role.Name, "model", resolved.Ref, "depth", depth+1)
			}
			if auditRec != nil {
				code := "error"
				if timedOut {
					code = "timeout"
				}
				_ = auditRec.Record(audit.Entry{Kind: "subagent", Actor: role.Name, Tool: role.Name, Decision: "error", Mode: string(subMode), Rule: "role", Code: code})
			}

			return "", err
		}
		if logger != nil {
			logger.Debug("subagent finish", "role", role.Name, "model", resolved.Ref, "depth", depth+1,
				"input_tokens", res.Usage.InputTokens, "output_tokens", res.Usage.OutputTokens, "duration_ms", res.Usage.DurationMs)
		}
		if auditRec != nil {
			_ = auditRec.Record(audit.Entry{Kind: "subagent", Actor: role.Name, Tool: role.Name, Decision: "ok", Mode: string(subMode), Rule: "role", Code: "finish"})
		}
		return res.Text, nil
	}
	return runner
}

// EOF: "subagent.go"
