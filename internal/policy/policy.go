// File: "policy.go"

package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/azorg/we/internal/perm"
	yaml "github.com/goccy/go-yaml"
)

// DenyRule denies one tool/resource pattern (wildcards * and ? supported).
type DenyRule struct {
	Tool     string `yaml:"tool" json:"tool"`
	Resource string `yaml:"resource,omitempty" json:"resource,omitempty"`
}

// HookConfig configures the fail-closed tool_call_before managed hook.
type HookConfig struct {
	Command        string `yaml:"command" json:"command"`
	TimeoutSeconds int    `yaml:"timeout-seconds,omitempty" json:"timeout-seconds,omitempty"`
}

// Policy is the highest-priority managed policy loaded from a system path or
// WE_MANAGED_POLICY. It can only tighten behavior, never widen it.
type Policy struct {
	Version        int         `yaml:"version" json:"version"`
	PermissionMode string      `yaml:"permission-mode,omitempty" json:"permission-mode,omitempty"`
	DenyTools      []string    `yaml:"deny-tools,omitempty" json:"deny-tools,omitempty"`
	DenyResources  []DenyRule  `yaml:"deny-resources,omitempty" json:"deny-resources,omitempty"`
	RequireSandbox bool        `yaml:"require-sandbox,omitempty" json:"require-sandbox,omitempty"`
	ToolCallBefore *HookConfig `yaml:"tool-call-before,omitempty" json:"tool-call-before,omitempty"`

	// Source is the file path the policy was loaded from (not serialized).
	Source string `yaml:"-" json:"-"`
}

// DefaultPath returns the managed policy path: WE_MANAGED_POLICY when set,
// otherwise /etc/we/policy.yaml.
func DefaultPath() string {
	if p := strings.TrimSpace(os.Getenv("WE_MANAGED_POLICY")); p != "" {
		return p
	}
	return filepath.Join(DefaultPolicyDiskPath, DefaultPolicyFileName)
}

// Load reads the managed policy. A missing file returns (nil, nil); an
// invalid policy is an error (fail-closed).
func Load() (*Policy, error) {
	return LoadPath(DefaultPath())
}

// LoadPath reads a policy from path.
func LoadPath(path string) (*Policy, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	// #nosec G304 -- managed policy config path from the user config store
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("policy: read %s: %w", path, err)
	}
	var p Policy
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(data, &p); err != nil {
			return nil, fmt.Errorf("policy: decode %s: %w", path, err)
		}
	} else if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("policy: decode %s: %w", path, err)
	}
	if p.Version == 0 {
		p.Version = policyVersion
	}
	if p.Version != policyVersion {
		return nil, fmt.Errorf("policy: unsupported version %d (want %d)", p.Version, policyVersion)
	}
	if p.PermissionMode != "" {
		m, err := perm.ParseMode(p.PermissionMode)
		if err != nil {
			return nil, fmt.Errorf("policy: invalid permission-mode %q", p.PermissionMode)
		}
		p.PermissionMode = string(m)
	}
	if p.ToolCallBefore != nil && strings.TrimSpace(p.ToolCallBefore.Command) == "" {
		return nil, errors.New("policy: tool-call-before.command is required")
	}
	if p.ToolCallBefore != nil && p.ToolCallBefore.TimeoutSeconds < 0 {
		return nil, errors.New("policy: tool-call-before.timeout-seconds must be non-negative")
	}
	p.Source = path
	return &p, nil
}

func modeRank(mode string) int {
	if m, err := perm.ParseMode(mode); err == nil {
		mode = string(m)
	}
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "chat":
		return 0
	case "ask":
		return 1
	case "accept-edits":
		return 2
	case "full-access":
		return 3
	default:
		return 0
	}
}

// CapMode returns the stricter of current and the managed policy cap. An empty
// policy or cap leaves current unchanged.
func (p *Policy) CapMode(current string) string {
	if p == nil || strings.TrimSpace(p.PermissionMode) == "" {
		return current
	}
	if m, err := perm.ParseMode(current); err == nil {
		current = string(m)
	}
	capMode := p.PermissionMode
	if m, err := perm.ParseMode(capMode); err == nil {
		capMode = string(m)
	}
	if modeRank(current) > modeRank(capMode) {
		return capMode
	}
	return current
}

func match(pattern, value string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || pattern == "*" {
		return true
	}
	// Simple * / ? wildcard DP (case-insensitive on Windows-like paths).
	p := []rune(pattern)
	v := []rune(value)
	dp := make([][]bool, len(p)+1)
	for i := range dp {
		dp[i] = make([]bool, len(v)+1)
	}
	dp[0][0] = true
	for i := 1; i <= len(p); i++ {
		if p[i-1] == '*' {
			dp[i][0] = dp[i-1][0]
		}
	}
	for i := 1; i <= len(p); i++ {
		for j := 1; j <= len(v); j++ {
			switch p[i-1] {
			case '*':
				dp[i][j] = dp[i-1][j] || dp[i][j-1]
			case '?':
				dp[i][j] = dp[i-1][j-1]
			default:
				dp[i][j] = dp[i-1][j-1] && p[i-1] == v[j-1]
			}
		}
	}
	return dp[len(p)][len(v)]
}

// Check reports whether tool/resource is allowed by deny lists. The returned
// reason is a stable machine code (managed_tool_denied/managed_resource_denied).
func (p *Policy) Check(tool, resource string) (bool, string) {
	if p == nil {
		return true, ""
	}
	for _, name := range p.DenyTools {
		if match(name, tool) {
			return false, "managed_tool_denied"
		}
	}
	for _, rule := range p.DenyResources {
		if match(rule.Tool, tool) && (strings.TrimSpace(rule.Resource) == "" || match(rule.Resource, resource)) {
			return false, "managed_resource_denied"
		}
	}
	return true, ""
}

type hookPayload struct {
	Tool     string          `json:"tool"`
	Resource string          `json:"resource"`
	Input    json.RawMessage `json:"input"`
	WorkDir  string          `json:"workdir"`
	Mode     string          `json:"mode"`
}

// RunHook executes the managed tool_call_before hook. Any error, timeout or
// non-zero exit is a denial (fail-closed, REQ-SEC-034).
func (p *Policy) RunHook(ctx context.Context, tool, resource string, input []byte, workDir, mode string) error {
	if p == nil || p.ToolCallBefore == nil {
		return nil
	}
	timeout := time.Duration(p.ToolCallBefore.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = DefaultHookTimeout
	}
	hctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	payload := hookPayload{Tool: tool, Resource: resource, WorkDir: workDir, Mode: mode}
	if len(input) > 0 && json.Valid(input) {
		payload.Input = json.RawMessage(input)
	} else {
		payload.Input = json.RawMessage(`null`)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return errors.New("managed hook: encode payload failed")
	}
	// #nosec G204 -- managed tool_call_before hook runs the configured shell command intentionally
	cmd := exec.CommandContext(hctx, "/bin/sh", "-c", p.ToolCallBefore.Command)
	cmd.Dir = workDir
	cmd.Stdin = bytes.NewReader(append(data, '\n'))
	cmd.Stdout = nil
	cmd.Stderr = nil
	path := os.Getenv("PATH")
	if path == "" {
		path = "/usr/local/bin:/usr/bin:/bin"
	}
	cmd.Env = []string{"PATH=" + path, "HOME=" + os.Getenv("HOME"), "TMPDIR=" + os.Getenv("TMPDIR"), "WE_TOOL=" + tool, "WE_MODE=" + mode}
	if err := cmd.Run(); err != nil {
		if errors.Is(hctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("managed policy hook timed out after %s", timeout)
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("managed policy hook denied %s (exit code %d)", tool, ee.ExitCode())
		}
		return fmt.Errorf("managed policy hook failed: %v", err)
	}
	return nil
}

// EOF: "policy.go"
