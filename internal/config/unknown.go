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
	"defaultModel": true, "defaultRef": true, "lastModel": true,
	"providers": true, "http-proxy": true, "httpProxy": true, "theme": true, "tui-mode": true, "tuiMode": true,
	"quiet-startup": true, "quietStartup": true, "enable-skill-commands": true, "enableSkillCommands": true,
	"fullscreen-scrollbar": true, "fullscreenScrollbar": true,
	"scroll-lines": true, "scrollLines": true, "tps-window-seconds": true, "tpsWindowSeconds": true,
	"double-escape-action": true, "doubleEscapeAction": true, "hide-thinking-block": true, "hideThinkingBlock": true,
	"mouse": true, "redaction": true, "output": true, "permission-mode": true, "permissionMode": true,
	"max-tokens": true, "maxTokens": true, "max-steps": true, "maxSteps": true,
	"auto-continue-at-usage-limit": true, "autoContinueAtUsageLimit": true,
	"session-dir": true, "sessionDir": true, "compaction": true, "ui": true, "limits": true,
	"default-project-trust": true, "defaultProjectTrust": true,
	"subagent-max-depth": true, "subagentMaxDepth": true,
	"log-level": true, "logLevel": true, "strict-config": true, "strictConfig": true,
	"branchSummary": true, "defaultProvider": true, "defaultThinkingLevel": true,
	"models": true, "thinkingBudgets": true, "modelThinkingLevels": true, "enabledModels": true,
	"tools": true, "defaultTools": true, "sessions": true, "extensions": true, "paths": true,
	"retry": true, "timeout": true, "offline": true, "telemetry": true,
	"steeringMode": true, "followUpMode": true, "externalEditor": true, "treeFilterMode": true,
	"fullscreenExitOutput": true, "fullscreenCopyOnSelect": true, "fullscreenWheelScrollLines": true,
	"editorPaddingX": true, "outputPad": true, "autocompleteMaxVisible": true,
	"showHardwareCursor": true, "clearOnShrink": true, "showTerminalProgress": true,
	"shellPath": true, "shellCommandPrefix": true, "httpIdleTimeoutMs": true,
	"showImages": true, "images": true, "markdown": true, "terminal": true,
	"packages": true, "skills": true, "prompts": true, "themes": true,
}

var configChildKeys = map[string]map[string]bool{
	providerResumeKey:   {"disable": true, "delay": true, "max-delay": true},
	"redaction":         {"policy": true, "entities": true, "allowlist": true, "tags": true, "markers": true, "style": true, "libraries": true, "dictionaries": true, "surrogate-guard": true},
	"redaction.markers": {"enabled": true, "prefix": true, "as-is-prefix": true, "close": true, "escape": true},
	"compaction": {"enabled": true, "reserve-tokens": true, "keep-recent-tokens": true, "branch-summary": true,
		"reserveTokens": true, "keepRecentTokens": true, "branchSummary": true},
	"ui": {"lang": true},
	"limits": {"bash-timeout-ms": true, "bash-max-output-bytes": true, "read-max-bytes": true,
		"search-max-lines": true, "llm-timeout-seconds": true, "extension-timeout-seconds": true,
		"session-max-tokens": true, "session-max-cost": true, "session-max-duration-seconds": true, "parallel-subagents": true, "bash-memory-mb": true, "bash-process-max": true, "bash-file-size-mb": true},
	"tools":    {"defaultTools": true, "default-tools": true, "allow": true, "deny": true, "expandHome": true},
	"sessions": {"dir": true, "compaction": true, "branchSummary": true},
	"sessions.compaction": {"enabled": true, "reserveTokens": true, "keepRecentTokens": true,
		"reserve-tokens": true, "keep-recent-tokens": true},
	"sessions.branchSummary": {"enabled": true, "reserveTokens": true, "keepRecentTokens": true, "skipPrompt": true,
		"reserve-tokens": true, "keep-recent-tokens": true, "skip-prompt": true},
	"branchSummary": {"enabled": true, "reserveTokens": true, "keepRecentTokens": true, "skipPrompt": true,
		"reserve-tokens": true, "keep-recent-tokens": true, "skip-prompt": true},
	"extensions": {"dir": true, "paths": true, "sources": true, "catalogs": true, "enabled": true, "disabled": true,
		"defaultPermissions": true, "default-permissions": true},
	"paths": {"sessionDir": true, "extensionDir": true, "agentDir": true,
		"session-dir": true, "extension-dir": true, "agent-dir": true},
	"retry": {"enabled": true, "maxRetries": true, "baseDelayMs": true, "maxDelayMs": true, "maxAgentDelayMs": true,
		"provider": true, "max-retries": true, "base-delay-ms": true, "max-delay-ms": true, "max-agent-delay-ms": true},
	"retry.provider": {"timeoutMs": true, "maxRetries": true, "maxRetryDelayMs": true,
		"timeout-ms": true, "max-retries": true, "max-retry-delay-ms": true},
	"timeout": {"requestMs": true, "connectMs": true, "idleMs": true, "headerMaxMs": true,
		"request-ms": true, "connect-ms": true, "idle-ms": true, "header-max-ms": true},
	"terminal": {"showImages": true, "imageWidthCells": true, "clearOnShrink": true, "showTerminalProgress": true,
		"hyperlinks": true, "images": true, "trueColor": true},
	"images":   {"autoResize": true, "blockImages": true},
	"markdown": {"codeBlockIndent": true, "mermaid": true},
	"output":   {"level": true, "thinking": true, "tools": true, "timings": true, "preview-lines": true, "thinking-lines": true, "expand-all": true, "previewLines": true, "thinkingLines": true, "expandAll": true},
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
// records warnings or returns an error when strict mode is active.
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
