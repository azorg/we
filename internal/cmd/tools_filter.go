// File: "tools_filter.go"

package cmd

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tools"
)

// effectiveToolSelection merges configured defaultTools/allow/deny with CLI
// --tools overrides using pi-compatible rules (plain names replace the
// inherited selection; +name/-name entries adjust it).
func effectiveToolSelection(cfg config.Config, toolkit []string) ([]string, error) {
	base, err := cfg.ToolSelectionSpecs()
	if err != nil {
		return nil, err
	}
	return config.MergeDefaultTools(base, toolkit), nil
}

func splitToolSpecs(values []string) []string {
	var out []string
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func toolNameMatches(pattern, name string) bool {
	if pattern == name {
		return true
	}
	if strings.ContainsAny(pattern, "*?[") {
		ok, err := path.Match(pattern, name)
		return err == nil && ok
	}
	return false
}

// filterToolRegistry selects tools according to SPEC-D --tools semantics:
// an allowlist (plain names) or +name/-name adjustments; --exclude-tools is a
// denylist applied last; --no-tools disables all; --no-builtin-tools removes
// built-in tools while keeping MCP tools. MCP tools are preserved under an
// allowlist unless it explicitly mentions mcp__*.
func filterToolRegistry(src *tools.Registry, builtins map[string]bool, toolsFlag, excludeFlag []string, noTools, noBuiltin bool) (*tools.Registry, error) {
	out := tools.NewRegistry()
	if noTools || src == nil {
		return out, nil
	}
	names := src.SortedNames()
	keep := map[string]bool{}
	allow := splitToolSpecs(toolsFlag)
	hasPlain := false
	for _, spec := range allow {
		if !strings.HasPrefix(spec, "+") && !strings.HasPrefix(spec, "-") {
			hasPlain = true
		}
	}
	if hasPlain {
		// allowlist mode: start empty, keep plain/+ names, remove -names
		for _, spec := range allow {
			if strings.HasPrefix(spec, "-") {
				continue
			}
			pattern := strings.TrimPrefix(spec, "+")
			matched := false
			for _, n := range names {
				if toolNameMatches(pattern, n) {
					keep[n] = true
					matched = true
				}
			}
			if !matched && !strings.ContainsAny(pattern, "*?[") {
				return nil, fmt.Errorf("unknown tool in --tools: %s", pattern)
			}
		}
		// Preserve MCP tools unless the allowlist explicitly mentions mcp__.
		mcpMentioned := false
		for _, spec := range allow {
			if strings.Contains(spec, "mcp__") {
				mcpMentioned = true
			}
		}
		if !mcpMentioned {
			for _, n := range names {
				if strings.HasPrefix(n, "mcp__") {
					keep[n] = true
				}
			}
		}
		for _, spec := range allow {
			if strings.HasPrefix(spec, "-") {
				pattern := strings.TrimPrefix(spec, "-")
				for _, n := range names {
					if toolNameMatches(pattern, n) {
						delete(keep, n)
					}
				}
			}
		}
	} else {
		optional := map[string]bool{}
		for _, n := range tools.OptionalBuiltinNames() {
			optional[n] = true
		}
		for _, n := range names {
			if optional[n] {
				continue
			}
			keep[n] = true
		}
		for _, spec := range allow {
			neg := strings.HasPrefix(spec, "-")
			pattern := strings.TrimPrefix(strings.TrimPrefix(spec, "+"), "-")
			matched := false
			for _, n := range names {
				if toolNameMatches(pattern, n) {
					matched = true
					if neg {
						delete(keep, n)
					} else {
						keep[n] = true
					}
				}
			}
			if !matched && !strings.ContainsAny(pattern, "*?[") {
				return nil, fmt.Errorf("unknown tool in --tools: %s", pattern)
			}
		}
	}
	if noBuiltin {
		for n := range keep {
			if builtins[n] {
				delete(keep, n)
			}
		}
	}
	for _, spec := range splitToolSpecs(excludeFlag) {
		for _, n := range names {
			if toolNameMatches(spec, n) {
				delete(keep, n)
			}
		}
	}
	selected := make([]string, 0, len(keep))
	for n := range keep {
		selected = append(selected, n)
	}
	sort.Strings(selected)
	for _, n := range selected {
		if tool, ok := src.Get(n); ok {
			out.Register(tool)
		}
	}
	return out, nil
}

func builtinToolNames() map[string]bool {
	set := map[string]bool{}
	for _, n := range tools.NewBuiltins().Names() {
		set[n] = true
	}
	return set
}

func cloneToolRegistry(src *tools.Registry) *tools.Registry {
	out := tools.NewRegistry()
	if src == nil {
		return out
	}
	for _, name := range src.Names() {
		if tool, ok := src.Get(name); ok {
			out.Register(tool)
		}
	}
	return out
}

func optionalWebToolAllowed(name string, toolkit, exclude []string, noTools, noBuiltin bool) bool {
	if noTools || noBuiltin {
		return false
	}
	for _, spec := range splitToolSpecs(exclude) {
		if toolNameMatches(spec, name) {
			return false
		}
	}
	for _, spec := range splitToolSpecs(toolkit) {
		if strings.HasPrefix(spec, "-") && toolNameMatches(strings.TrimPrefix(spec, "-"), name) {
			return false
		}
	}
	return true
}

// withOptionalWebTools clones base and adds built-in web tools when enabled
// by the session and not disabled by CLI tool flags.
func withOptionalWebTools(base, all *tools.Registry, toolkit, exclude []string, noTools, noBuiltin bool) *tools.Registry {
	out := cloneToolRegistry(base)
	for _, name := range tools.OptionalBuiltinNames() {
		if !optionalWebToolAllowed(name, toolkit, exclude, noTools, noBuiltin) {
			continue
		}
		if _, ok := out.Get(name); ok {
			continue
		}
		if tool, ok := all.Get(name); ok {
			out.Register(tool)
		}
	}
	return out
}

// withDynamicWebTools clones webTools and binds the optional built-in web
// tools to sw: the registry offers them only while the switch is on, checked
// on every call, so /web on|off during Working applies to the next model step
// of the run in flight (TD-014, D-158).
func withDynamicWebTools(webTools *tools.Registry, sw *tools.WebToolsSwitch) *tools.Registry {
	out := cloneToolRegistry(webTools)
	if sw == nil {
		return out
	}
	out.SetAvailability(func(name string) (bool, string) {
		if !isOptionalWebTool(name) {
			return true, ""
		}
		if sw.Enabled() {
			return true, ""
		}
		return false, "web tools are off; use /web on"
	})
	return out
}

// isOptionalWebTool reports whether name is a built-in web tool toggled by
// /web on|off.
func isOptionalWebTool(name string) bool {
	for _, optional := range tools.OptionalBuiltinNames() {
		if optional == name {
			return true
		}
	}
	return false
}

// EOF: "tools_filter.go"
