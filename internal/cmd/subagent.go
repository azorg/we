// File: "subagent.go"

package cmd

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/trust"
)

func projectTrusted(workspace string) bool {
	decision, err := trust.Get(config.DefaultDir(), workspace)
	return err == nil && decision == trust.Trusted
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
	roots := []string{filepath.Join(config.DefaultDir(), "agents")}
	// Project roles can override system prompts; only load them from a trusted
	// workspace (REQ-SEC-021).
	if trusted {
		roots = append([]string{filepath.Join(workDir, "agents")}, roots...)
	}
	return agent.LoadRoles(roots...)
}

func makeSubagentRunner(cfg config.Config, workDir string, mode core.PermissionMode, perms *perm.Service, red *redact.Engine, roles []agent.Role, noContext, trusted bool) core.SubagentRunner {
	return func(ctx context.Context, req core.SubagentRequest) (string, error) {
		role, _ := agent.FindRole(roles, req.Role)
		ref := agent.ResolveModel(req.Model, role.Model, req.ParentModel, cfg.DefaultModel)
		if strings.TrimSpace(ref) == "" {
			return "", fmt.Errorf("no model resolved for subagent")
		}
		resolved, err := cfg.Resolve(ref)
		if err != nil {
			return "", err
		}
		key, err := config.ResolveAPIKey(resolved, config.DefaultDir())
		if err != nil {
			return "", err
		}
		if key == "" && llm.APIRequiresKey(resolved.API) {
			return "", fmt.Errorf("missing API key for subagent model %s (set %s or run we auth set)", resolved.Ref, resolved.APIKeyEnv)
		}
		client, err := llm.NewClient(llm.ProviderSpec{
			API: resolved.API, BaseURL: resolved.BaseURL, APIKey: key, Headers: resolved.Headers,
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
		maxSteps := cfg.MaxSteps
		if role.MaxSteps > 0 {
			maxSteps = role.MaxSteps
		}
		system := role.SystemPrompt
		res, err := core.Run(ctx, core.Options{
			WorkDir:        workDir,
			NoContextFiles: noContext || !trusted,
			Model:          resolved.Model,
			MaxTokens:      maxTokens,
			MaxSteps:       maxSteps,
			SystemPrompt:   system,
			Mode:           mode,
			Registry:       tools.NewBuiltins(),
			Client:         client,
			Permissions:    perms,
			Redaction:      red,
		}, req.Prompt)
		if err != nil {
			return "", err
		}
		return res.Text, nil
	}
}

// EOF: "subagent.go"
