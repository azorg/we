// File: "unknown.go"

package config

import (
	"fmt"
	"os"
	"sort"
	"strings"

	yamlv3 "go.yaml.in/yaml/v3"
)

var configTopKeys = map[string]bool{
	providerResumeKey: true,
	"default-model":   true, "default-ref": true, "last-model": true,
	"providers": true, "http-proxy": true, "theme": true, "tui-mode": true,
	"quiet-startup": true, "enable-skill-commands": true,
	"fullscreen-scrollbar": true,
	"scroll-lines":         true, "tps-window-seconds": true,
	"double-escape-action": true, "hide-thinking-block": true,
	"mouse": true, "redaction": true, "output": true, "permission-mode": true,
	"max-tokens": true, "max-steps": true,
	"auto-continue-at-usage-limit": true,
	"session-dir":                  true, "compaction": true, "ui": true, "index": true, "limits": true,
	"default-project-trust": true,
	"subagent-max-depth":    true,
	"log-level":             true, "strict-config": true,
	"branch-summary": true, "default-provider": true, "default-thinking-level": true,
	"models": true, "thinking-budgets": true, "model-thinking-levels": true, "enabled-models": true,
	"tools": true, "default-tools": true, "sessions": true, "extensions": true, "paths": true,
	"retry": true, "timeout": true, "offline": true, "telemetry": true,
	"steering-mode": true, "follow-up-mode": true, "external-editor": true, "tree-filter-mode": true,
	"fullscreen-exit-output": true, "fullscreen-copy-on-select": true, "fullscreen-wheel-scroll-lines": true,
	"editor-padding-x": true, "output-pad": true, "autocomplete-max-visible": true,
	"show-hardware-cursor": true, "clear-on-shrink": true, "show-terminal-progress": true,
	"shell-path": true, "shell-command-prefix": true, "http-idle-timeout-ms": true,
	"show-images": true, "images": true, "markdown": true, "terminal": true,
	"packages": true, "skills": true, "prompts": true, "themes": true,
}

var configChildKeys = map[string]map[string]bool{
	providerResumeKey:   {"disable": true, "delay": true, "max-delay": true},
	"redaction":         {"policy": true, "entities": true, "allowlist": true, "tags": true, "markers": true, "style": true, "libraries": true, "dictionaries": true, "surrogate-guard": true},
	"redaction.markers": {"enabled": true, "prefix": true, "as-is-prefix": true, "close": true, "escape": true},
	"compaction":        {"enabled": true, "reserve-tokens": true, "keep-recent-tokens": true, "branch-summary": true},
	"ui":                {"lang": true, "status-timeout-seconds": true},
	"index":             {"quota-mb": true, "priority": true, "disabled": true},
	"limits": {"bash-timeout-ms": true, "bash-max-output-bytes": true, "read-max-bytes": true,
		"search-max-lines": true, "llm-timeout-seconds": true, "extension-timeout-seconds": true,
		"session-max-tokens": true, "session-max-cost": true, "session-max-duration-seconds": true, "parallel-subagents": true, "bash-memory-mb": true, "bash-process-max": true, "bash-file-size-mb": true},
	"tools":                   {"default-tools": true, "allow": true, "deny": true, "expand-home": true},
	"sessions":                {"dir": true, "compaction": true, "branch-summary": true},
	"sessions.compaction":     {"enabled": true, "reserve-tokens": true, "keep-recent-tokens": true},
	"sessions.branch-summary": {"enabled": true, "reserve-tokens": true, "keep-recent-tokens": true, "skip-prompt": true},
	"branch-summary":          {"enabled": true, "reserve-tokens": true, "keep-recent-tokens": true, "skip-prompt": true},
	"extensions": {"dir": true, "paths": true, "sources": true, "catalogs": true, "enabled": true, "disabled": true,
		"default-permissions": true},
	"paths": {"session-dir": true, "extension-dir": true, "agent-dir": true},
	"retry": {"enabled": true, "max-retries": true, "base-delay-ms": true, "max-delay-ms": true, "max-agent-delay-ms": true,
		"provider": true},
	"retry.provider": {"timeout-ms": true, "max-retries": true, "max-retry-delay-ms": true},
	"timeout":        {"request-ms": true, "connect-ms": true, "idle-ms": true, "header-max-ms": true},
	"terminal": {"show-images": true, "image-width-cells": true, "clear-on-shrink": true, "show-terminal-progress": true,
		"hyperlinks": true, "images": true, "true-color": true},
	"images":   {"auto-resize": true, "block-images": true},
	"markdown": {"code-block-indent": true, "mermaid": true},
	"output":   {"level": true, "thinking": true, "tools": true, "timings": true, "preview-lines": true, "thinking-lines": true, "expand-all": true},
}

var modelsTopKeys = map[string]bool{
	"default-model": true, "default-ref": true, "last-model": true,
	"providers": true,
}

func strictConfigEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_STRICT_CONFIG"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func asUnknownMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if ok {
		return m, true
	}
	raw, ok := v.(map[any]any)
	if !ok {
		return nil, false
	}
	out := make(map[string]any, len(raw))
	for k, val := range raw {
		key, ok := k.(string)
		if !ok {
			return nil, false
		}
		out[key] = val
	}
	return out, true
}

func collectUnknownNested(path string, v any, unknown *[]string) {
	children, ok := configChildKeys[path]
	if !ok {
		return
	}
	m, ok := asUnknownMap(v)
	if !ok {
		return
	}
	for nk, nv := range m {
		childPath := path + "." + nk
		if !children[nk] {
			*unknown = append(*unknown, childPath)
			continue
		}
		if _, deeper := configChildKeys[childPath]; deeper {
			collectUnknownNested(childPath, nv, unknown)
		}
	}
}

// checkUnknownKeys inspects a config/models file for unknown keys and either
// records warnings or returns an error when strict mode is active. Legacy
// camelCase/snake_case keys are normalized before checking so they never
// produce false unknown-key diagnostics.
func checkUnknownKeys(cfg *Config, path, kind string) error {
	// #nosec G304 -- config path under the fixed agent config directory
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var root map[string]any
	if err := yamlv3.Unmarshal(data, &root); err != nil || root == nil {
		return nil
	}
	var unknown []string
	if kind == "models" {
		for k := range root {
			if !modelsTopKeys[k] {
				unknown = append(unknown, k)
			}
		}
	} else {
		_ = normalizeConfigAliases(root)
		for k, v := range root {
			if !configTopKeys[k] {
				unknown = append(unknown, k)
				continue
			}
			if _, ok := configChildKeys[k]; ok {
				collectUnknownNested(k, v, &unknown)
			}
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	strict := cfg.StrictConfig || strictConfigEnv()
	for _, key := range unknown {
		if strict {
			return fmt.Errorf("config: unknown key %q in %s (strict mode)", key, path)
		}
		cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("%s: unknown key %q", path, key))
	}
	return nil
}

// EOF: "unknown.go"
