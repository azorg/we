// File: "aliases.go"

package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/azorg/cterm/pkg/yconf"
	yamlv3 "go.yaml.in/yaml/v3"
)

// readConfigFile reads a YAML or JSON configuration file, normalizes
// legacy camelCase/snake_case aliases in memory and unmarshals the result
// into cfg.
func readConfigFile(cfg *Config, path string) error {
	return readScopedConfigFile(cfg, path, false)
}

func readScopedConfigFile(cfg *Config, path string, project bool) error {
	// #nosec G304 -- config path under the fixed agent config directory
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var root map[string]any
	isJSON := yconf.IsJSON(path)
	if isJSON {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		if err := dec.Decode(&root); err != nil {
			return err
		}
	} else {
		if err := yamlv3.Unmarshal(data, &root); err != nil {
			return err
		}
	}
	if root == nil {
		return nil
	}
	if _, present := root[providerResumeKey]; present {
		if project {
			return fmt.Errorf("config: %s is user-only", providerResumeKey)
		}
		var policy ProviderAutoResumeConfig
		if isJSON {
			policy, err = decodeResumeJSON(data)
			if err != nil {
				return err
			}
		} else {
			policy, err = decodeResumeYAML(data)
			if err != nil {
				return err
			}
		}
		cfg.ProviderAutoResume = policy
		delete(root, providerResumeKey)
	}
	if err := normalizeConfigAliases(root); err != nil {
		return err
	}
	normalized, err := json.Marshal(root)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(normalized, cfg); err != nil {
		return err
	}
	return nil
}

// configTopAliases maps legacy camelCase configuration keys to their
// canonical kebab-case names. Old keys remain accepted as read aliases and
// are rewritten on config migration/save.
var configTopAliases = map[string]string{
	"defaultModel":               "default-model",
	"defaultRef":                 "default-ref",
	"lastModel":                  "last-model",
	"permissionMode":             "permission-mode",
	"tuiMode":                    "tui-mode",
	"quietStartup":               "quiet-startup",
	"enableSkillCommands":        "enable-skill-commands",
	"fullscreenScrollbar":        "fullscreen-scrollbar",
	"scrollLines":                "scroll-lines",
	"tpsWindowSeconds":           "tps-window-seconds",
	"doubleEscapeAction":         "double-escape-action",
	"hideThinkingBlock":          "hide-thinking-block",
	"autoContinueAtUsageLimit":   "auto-continue-at-usage-limit",
	"sessionDir":                 "session-dir",
	"defaultProjectTrust":        "default-project-trust",
	"subagentMaxDepth":           "subagent-max-depth",
	"logLevel":                   "log-level",
	"strictConfig":               "strict-config",
	"maxTokens":                  "max-tokens",
	"maxSteps":                   "max-steps",
	"httpProxy":                  "http-proxy",
	"branchSummary":              "branch-summary",
	"defaultProvider":            "default-provider",
	"defaultThinkingLevel":       "default-thinking-level",
	"thinkingBudgets":            "thinking-budgets",
	"modelThinkingLevels":        "model-thinking-levels",
	"enabledModels":              "enabled-models",
	"steeringMode":               "steering-mode",
	"followUpMode":               "follow-up-mode",
	"externalEditor":             "external-editor",
	"treeFilterMode":             "tree-filter-mode",
	"fullscreenExitOutput":       "fullscreen-exit-output",
	"fullscreenCopyOnSelect":     "fullscreen-copy-on-select",
	"fullscreenWheelScrollLines": "fullscreen-wheel-scroll-lines",
	"editorPaddingX":             "editor-padding-x",
	"outputPad":                  "output-pad",
	"autocompleteMaxVisible":     "autocomplete-max-visible",
	"showHardwareCursor":         "show-hardware-cursor",
	"clearOnShrink":              "clear-on-shrink",
	"showTerminalProgress":       "show-terminal-progress",
	"shellPath":                  "shell-path",
	"shellCommandPrefix":         "shell-command-prefix",
	"httpIdleTimeoutMs":          "http-idle-timeout-ms",
	"showImages":                 "show-images",
	"defaultTools":               "default-tools",
	"default_tools":              "default-tools",
	"default_permissions":        "default-permissions",
}

// configOptionAliases maps legacy branch-relative option paths to canonical
// kebab-case paths accepted by CLI/TUI config commands.
var configOptionAliases = map[string]string{
	"defaultProvider":                         "default-provider",
	"defaultThinkingLevel":                    "default-thinking-level",
	"thinkingBudgets":                         "thinking-budgets",
	"modelThinkingLevels":                     "model-thinking-levels",
	"enabledModels":                           "enabled-models",
	"defaultTools":                            "tools.default-tools",
	"sessions.compaction":                     "compaction",
	"sessions.branchSummary":                  "branch-summary",
	"sessions.branch-summary":                 "branch-summary",
	"skills.enableSkillCommands":              "enable-skill-commands",
	"tools.defaultTools":                      "tools.default-tools",
	"tools.expandHome":                        "tools.expand-home",
	"tools.default-tools":                     "tools.default-tools",
	"sessionDir":                              "session-dir",
	"sessions.dir":                            "session-dir",
	"paths.sessionDir":                        "session-dir",
	"paths.session-dir":                       "session-dir",
	"paths.extensionDir":                      "paths.extension-dir",
	"paths.agentDir":                          "paths.agent-dir",
	"compaction.reserveTokens":                "compaction.reserve-tokens",
	"compaction.keepRecentTokens":             "compaction.keep-recent-tokens",
	"compaction.branchSummary":                "compaction.branch-summary",
	"sessions.compaction.enabled":             "compaction.enabled",
	"sessions.compaction.reserveTokens":       "compaction.reserve-tokens",
	"sessions.compaction.keepRecentTokens":    "compaction.keep-recent-tokens",
	"sessions.branchSummary.enabled":          "branch-summary.enabled",
	"sessions.branchSummary.reserveTokens":    "branch-summary.reserve-tokens",
	"sessions.branchSummary.keepRecentTokens": "branch-summary.keep-recent-tokens",
	"sessions.branchSummary.skipPrompt":       "branch-summary.skip-prompt",
	"branchSummary.enabled":                   "branch-summary.enabled",
	"branchSummary.reserveTokens":             "branch-summary.reserve-tokens",
	"branchSummary.keepRecentTokens":          "branch-summary.keep-recent-tokens",
	"branchSummary.skipPrompt":                "branch-summary.skip-prompt",
	"extensions.defaultPermissions":           "extensions.default-permissions",
	"retry.maxRetries":                        "retry.max-retries",
	"retry.baseDelayMs":                       "retry.base-delay-ms",
	"retry.maxDelayMs":                        "retry.max-delay-ms",
	"retry.maxAgentDelayMs":                   "retry.max-agent-delay-ms",
	"retry.provider.timeoutMs":                "retry.provider.timeout-ms",
	"retry.provider.maxRetries":               "retry.provider.max-retries",
	"retry.provider.maxRetryDelayMs":          "retry.provider.max-retry-delay-ms",
	"timeout.requestMs":                       "timeout.request-ms",
	"timeout.connectMs":                       "timeout.connect-ms",
	"timeout.idleMs":                          "timeout.idle-ms",
	"timeout.headerMaxMs":                     "timeout.header-max-ms",
	"steeringMode":                            "steering-mode",
	"followUpMode":                            "follow-up-mode",
	"externalEditor":                          "external-editor",
	"treeFilterMode":                          "tree-filter-mode",
	"fullscreenExitOutput":                    "fullscreen-exit-output",
	"fullscreenCopyOnSelect":                  "fullscreen-copy-on-select",
	"fullscreenWheelScrollLines":              "fullscreen-wheel-scroll-lines",
	"editorPaddingX":                          "editor-padding-x",
	"outputPad":                               "output-pad",
	"autocompleteMaxVisible":                  "autocomplete-max-visible",
	"showHardwareCursor":                      "show-hardware-cursor",
	"clearOnShrink":                           "clear-on-shrink",
	"showTerminalProgress":                    "show-terminal-progress",
	"shellPath":                               "shell-path",
	"shellCommandPrefix":                      "shell-command-prefix",
	"httpIdleTimeoutMs":                       "http-idle-timeout-ms",
	"showImages":                              "show-images",
	"images.autoResize":                       "images.auto-resize",
	"images.blockImages":                      "images.block-images",
	"markdown.codeBlockIndent":                "markdown.code-block-indent",
	"terminal.showImages":                     "terminal.show-images",
	"terminal.imageWidthCells":                "terminal.image-width-cells",
	"terminal.clearOnShrink":                  "terminal.clear-on-shrink",
	"terminal.showTerminalProgress":           "terminal.show-terminal-progress",
	"terminal.trueColor":                      "terminal.true-color",
	"output.previewLines":                     "output.preview-lines",
	"output.thinkingLines":                    "output.thinking-lines",
	"output.expandAll":                        "output.expand-all",
	"output.expand-all":                       "output.expand-all",
	"ui.statusTimeoutSeconds":                 "ui.status-timeout-seconds",
	"index.quotaMb":                           "index.quota-mb",
}

// configLeafAliases maps legacy camelCase/snake_case leaf names inside
// configuration sections to canonical kebab-case names.
var configLeafAliases = map[string]string{
	"previewLines":         "preview-lines",
	"thinkingLines":        "thinking-lines",
	"expandAll":            "expand-all",
	"defaultTools":         "default-tools",
	"expandHome":           "expand-home",
	"reserveTokens":        "reserve-tokens",
	"keepRecentTokens":     "keep-recent-tokens",
	"skipPrompt":           "skip-prompt",
	"defaultPermissions":   "default-permissions",
	"extensionDir":         "extension-dir",
	"agentDir":             "agent-dir",
	"maxRetries":           "max-retries",
	"baseDelayMs":          "base-delay-ms",
	"maxDelayMs":           "max-delay-ms",
	"maxAgentDelayMs":      "max-agent-delay-ms",
	"timeoutMs":            "timeout-ms",
	"maxRetryDelayMs":      "max-retry-delay-ms",
	"requestMs":            "request-ms",
	"connectMs":            "connect-ms",
	"idleMs":               "idle-ms",
	"headerMaxMs":          "header-max-ms",
	"autoResize":           "auto-resize",
	"blockImages":          "block-images",
	"codeBlockIndent":      "code-block-indent",
	"imageWidthCells":      "image-width-cells",
	"showImages":           "show-images",
	"clearOnShrink":        "clear-on-shrink",
	"showTerminalProgress": "show-terminal-progress",
	"trueColor":            "true-color",
	"statusTimeoutSeconds": "status-timeout-seconds",
	"quotaMb":              "quota-mb",
}

// CanonicalConfigKey resolves legacy camelCase/snake_case option paths to
// their canonical kebab-case form. Unknown paths are returned unchanged.
func CanonicalConfigKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return key
	}
	if v, ok := configOptionAliases[key]; ok {
		return v
	}
	if v, ok := configTopAliases[key]; ok {
		return v
	}
	for _, prefix := range []struct{ from, to string }{
		{"sessions.compaction.", "compaction."},
		{"sessions.branchSummary.", "branch-summary."},
		{"sessions.branch-summary.", "branch-summary."},
		{"branchSummary.", "branch-summary."},
	} {
		if strings.HasPrefix(key, prefix.from) {
			return CanonicalConfigKey(prefix.to + strings.TrimPrefix(key, prefix.from))
		}
	}
	if idx := strings.LastIndex(key, "."); idx >= 0 {
		parent, leaf := key[:idx], key[idx+1:]
		if repl, ok := configLeafAliases[leaf]; ok {
			return CanonicalConfigKey(parent) + "." + repl
		}
	}
	return key
}

func renameAlias(m map[string]any, from, to string) {
	if from == to {
		return
	}
	v, ok := m[from]
	if !ok {
		return
	}
	if _, exists := m[to]; !exists {
		m[to] = v
	}
	delete(m, from)
}

func asStringMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, val := range m {
			key, ok := k.(string)
			if !ok {
				return nil, false
			}
			out[key] = val
		}
		return out, true
	default:
		return nil, false
	}
}

func asStringSlice(v any, splitComma bool) ([]any, error) {
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if s == "" {
			return []any{}, nil
		}
		if splitComma {
			parts := strings.Split(s, ",")
			out := make([]any, 0, len(parts))
			for _, part := range parts {
				if p := strings.TrimSpace(part); p != "" {
					out = append(out, p)
				}
			}
			return out, nil
		}
		return []any{s}, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("expected a list of strings, got %T", v)
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("expected string list item, got %T", item)
		}
		out = append(out, s)
	}
	return out, nil
}

func scalarToString(v any) (string, bool) {
	switch n := v.(type) {
	case string:
		return n, true
	case bool:
		if n {
			return "true", true
		}
		return "false", true
	case int:
		return strconv.Itoa(n), true
	case int64:
		return strconv.FormatInt(n, 10), true
	case uint64:
		return strconv.FormatUint(n, 10), true
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64), true
	case json.Number:
		return n.String(), true
	default:
		return "", false
	}
}

func normalizeKeyedMap(m map[string]any, aliases map[string]string) {
	for from, to := range aliases {
		renameAlias(m, from, to)
	}
}

func normalizeConfigAliases(root map[string]any) error {
	for from, to := range configTopAliases {
		renameAlias(root, from, to)
	}
	for _, key := range []string{"quiet-startup"} {
		if v, ok := root[key]; ok {
			if s, ok := scalarToString(v); ok && (strings.EqualFold(s, "true") || strings.EqualFold(s, "false")) {
				root[key] = s
			}
		}
	}
	if raw, ok := root["output"]; ok {
		if m, ok := asStringMap(raw); ok {
			normalizeKeyedMap(m, map[string]string{
				"previewLines":  "preview-lines",
				"thinkingLines": "thinking-lines",
				"expandAll":     "expand-all",
			})
			root["output"] = m
		}
	}
	for _, key := range []string{"http-idle-timeout-ms", "fullscreen-wheel-scroll-lines"} {
		if v, ok := root[key]; ok {
			if s, ok := scalarToString(v); ok {
				root[key] = s
			}
		}
	}
	for _, key := range []string{"models", "enabled-models"} {
		if v, ok := root[key]; ok {
			list, err := asStringSlice(v, true)
			if err != nil {
				return fmt.Errorf("config: %s: %w", key, err)
			}
			root[key] = list
		}
	}
	for _, key := range []string{"skills", "prompts", "themes"} {
		v, ok := root[key]
		if !ok {
			continue
		}
		if key == "skills" {
			if m, ok := asStringMap(v); ok {
				if raw, ok := m["enableSkillCommands"]; ok {
					if _, exists := root["enable-skill-commands"]; !exists {
						root["enable-skill-commands"] = raw
					}
				}
				if raw, ok := m["enable-skill-commands"]; ok {
					if _, exists := root["enable-skill-commands"]; !exists {
						root["enable-skill-commands"] = raw
					}
				}
				if dirs, ok := m["customDirectories"]; ok {
					root[key] = dirs
					continue
				}
				if dirs, ok := m["paths"]; ok {
					root[key] = dirs
					continue
				}
				delete(root, key)
				continue
			}
		}
		list, err := asStringSlice(v, false)
		if err != nil {
			return fmt.Errorf("config: %s: %w", key, err)
		}
		root[key] = list
	}
	if err := normalizeExtensionsAlias(root); err != nil {
		return err
	}
	if err := normalizePackagesAlias(root); err != nil {
		return err
	}
	if err := normalizeToolsAlias(root); err != nil {
		return err
	}
	if err := normalizeSessionsAlias(root); err != nil {
		return err
	}
	if err := normalizeBranchSummaryAlias(root, root); err != nil {
		return err
	}
	if err := normalizeCompactionAlias(root); err != nil {
		return err
	}
	if err := normalizePathsAlias(root); err != nil {
		return err
	}
	if err := normalizeTerminalAlias(root); err != nil {
		return err
	}
	if err := normalizeSimplePiAliases(root); err != nil {
		return err
	}
	return nil
}

func normalizeSimplePiAliases(root map[string]any) error {
	if raw, ok := root["retry"]; ok {
		m, ok := asStringMap(raw)
		if !ok {
			return fmt.Errorf("config: retry: expected a mapping")
		}
		normalizeKeyedMap(m, map[string]string{
			"maxRetries":      "max-retries",
			"baseDelayMs":     "base-delay-ms",
			"maxDelayMs":      "max-delay-ms",
			"maxAgentDelayMs": "max-agent-delay-ms",
		})
		if provRaw, ok := m["provider"]; ok {
			prov, ok := asStringMap(provRaw)
			if !ok {
				return fmt.Errorf("config: retry.provider: expected a mapping")
			}
			normalizeKeyedMap(prov, map[string]string{
				"timeoutMs":       "timeout-ms",
				"maxRetries":      "max-retries",
				"maxRetryDelayMs": "max-retry-delay-ms",
			})
			m["provider"] = prov
		}
		root["retry"] = m
	}
	if raw, ok := root["timeout"]; ok {
		m, ok := asStringMap(raw)
		if !ok {
			return fmt.Errorf("config: timeout: expected a mapping")
		}
		normalizeKeyedMap(m, map[string]string{
			"requestMs":   "request-ms",
			"connectMs":   "connect-ms",
			"idleMs":      "idle-ms",
			"headerMaxMs": "header-max-ms",
		})
		root["timeout"] = m
	}
	if raw, ok := root["images"]; ok {
		m, ok := asStringMap(raw)
		if !ok {
			return fmt.Errorf("config: images: expected a mapping")
		}
		normalizeKeyedMap(m, map[string]string{
			"autoResize":  "auto-resize",
			"blockImages": "block-images",
		})
		root["images"] = m
	}
	if raw, ok := root["markdown"]; ok {
		m, ok := asStringMap(raw)
		if !ok {
			return fmt.Errorf("config: markdown: expected a mapping")
		}
		normalizeKeyedMap(m, map[string]string{
			"codeBlockIndent": "code-block-indent",
		})
		root["markdown"] = m
	}
	return nil
}

func normalizeExtensionsAlias(root map[string]any) error {
	v, ok := root["extensions"]
	if !ok {
		return nil
	}
	if items, ok := v.([]any); ok {
		if !allStrings(items) {
			return fmt.Errorf("config: extensions: expected a list of strings")
		}
		root["extensions"] = map[string]any{"paths": items}
		return nil
	}
	if s, ok := v.(string); ok {
		root["extensions"] = map[string]any{"paths": []any{s}}
		return nil
	}
	m, ok := asStringMap(v)
	if !ok {
		return fmt.Errorf("config: extensions: expected a list or mapping")
	}
	normalizeKeyedMap(m, map[string]string{
		"defaultPermissions":  "default-permissions",
		"default_permissions": "default-permissions",
	})
	root["extensions"] = m
	return nil
}

func allStrings(items []any) bool {
	for _, item := range items {
		if _, ok := item.(string); !ok {
			return false
		}
	}
	return true
}

func normalizePackagesAlias(root map[string]any) error {
	v, ok := root["packages"]
	if !ok {
		return nil
	}
	if s, ok := v.(string); ok {
		root["packages"] = []any{map[string]any{"source": s}}
		return nil
	}
	items, ok := v.([]any)
	if !ok {
		return fmt.Errorf("config: packages: expected a list")
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		switch val := item.(type) {
		case string:
			out = append(out, map[string]any{"source": val})
		default:
			m, ok := asStringMap(val)
			if !ok {
				return fmt.Errorf("config: packages: expected string or mapping entries")
			}
			out = append(out, m)
		}
	}
	root["packages"] = out
	return nil
}

func normalizeToolsAlias(root map[string]any) error {
	var tools map[string]any
	if raw, ok := root["tools"]; ok {
		m, ok := asStringMap(raw)
		if !ok {
			return fmt.Errorf("config: tools: expected a mapping")
		}
		tools = m
	} else {
		tools = map[string]any{}
	}
	if top, ok := root["defaultTools"]; ok {
		if _, exists := tools["default-tools"]; !exists {
			tools["default-tools"] = top
		}
	}
	delete(root, "defaultTools")
	if top, ok := root["default-tools"]; ok {
		if _, exists := tools["default-tools"]; !exists {
			tools["default-tools"] = top
		}
		delete(root, "default-tools")
	}
	normalizeKeyedMap(tools, map[string]string{
		"defaultTools":  "default-tools",
		"default_tools": "default-tools",
		"expandHome":    "expand-home",
	})
	for _, key := range []string{"default-tools", "allow", "deny"} {
		if v, ok := tools[key]; ok {
			list, err := asStringSlice(v, true)
			if err != nil {
				return fmt.Errorf("config: tools.%s: %w", key, err)
			}
			tools[key] = list
		}
	}
	if len(tools) > 0 {
		root["tools"] = tools
	}
	return nil
}

func normalizeSessionsAlias(root map[string]any) error {
	raw, ok := root["sessions"]
	if !ok {
		return nil
	}
	sessions, ok := asStringMap(raw)
	if !ok {
		return fmt.Errorf("config: sessions: expected a mapping")
	}
	if dir, ok := sessions["dir"]; ok {
		if _, exists := root["session-dir"]; !exists {
			root["session-dir"] = dir
		}
		delete(sessions, "dir")
	}
	if compRaw, ok := sessions["compaction"]; ok {
		comp, ok := asStringMap(compRaw)
		if !ok {
			return fmt.Errorf("config: sessions.compaction: expected a mapping")
		}
		normalizeKeyedMap(comp, map[string]string{
			"reserveTokens":      "reserve-tokens",
			"keepRecentTokens":   "keep-recent-tokens",
			"reserve_tokens":     "reserve-tokens",
			"keep_recent_tokens": "keep-recent-tokens",
		})
		top := map[string]any{}
		if existing, ok := root["compaction"]; ok {
			if m, ok := asStringMap(existing); ok {
				top = m
			}
		}
		for _, key := range []string{"enabled", "reserve-tokens", "keep-recent-tokens", "branch-summary"} {
			if v, ok := comp[key]; ok {
				if _, exists := top[key]; !exists {
					top[key] = v
				}
			}
		}
		root["compaction"] = top
		delete(sessions, "compaction")
	}
	if bs, ok := sessions["branchSummary"]; ok {
		if _, exists := root["branch-summary"]; !exists {
			root["branch-summary"] = bs
		}
		delete(sessions, "branchSummary")
	}
	if bs, ok := sessions["branch-summary"]; ok {
		if _, exists := root["branch-summary"]; !exists {
			root["branch-summary"] = bs
		}
		delete(sessions, "branch-summary")
	}
	if len(sessions) > 0 {
		root["sessions"] = sessions
	} else {
		delete(root, "sessions")
	}
	return nil
}

func normalizeCompactionAlias(root map[string]any) error {
	raw, ok := root["compaction"]
	if !ok {
		return nil
	}
	m, ok := asStringMap(raw)
	if !ok {
		return fmt.Errorf("config: compaction: expected a mapping")
	}
	normalizeKeyedMap(m, map[string]string{
		"reserveTokens":    "reserve-tokens",
		"keepRecentTokens": "keep-recent-tokens",
		"branchSummary":    "branch-summary",
	})
	root["compaction"] = m
	return nil
}

func normalizeBranchSummaryAlias(target, root map[string]any) error {
	raw, ok := target["branch-summary"]
	if !ok {
		return nil
	}
	m, ok := asStringMap(raw)
	if !ok {
		return fmt.Errorf("config: branch-summary: expected a mapping")
	}
	normalizeKeyedMap(m, map[string]string{
		"reserveTokens":      "reserve-tokens",
		"skipPrompt":         "skip-prompt",
		"keepRecentTokens":   "keep-recent-tokens",
		"reserve_tokens":     "reserve-tokens",
		"keep_recent_tokens": "keep-recent-tokens",
		"skip_prompt":        "skip-prompt",
	})
	target["branch-summary"] = m
	return nil
}

func normalizePathsAlias(root map[string]any) error {
	raw, ok := root["paths"]
	if !ok {
		return nil
	}
	m, ok := asStringMap(raw)
	if !ok {
		return fmt.Errorf("config: paths: expected a mapping")
	}
	normalizeKeyedMap(m, map[string]string{
		"sessionDir":   "session-dir",
		"extensionDir": "extension-dir",
		"agentDir":     "agent-dir",
	})
	if dir, ok := m["session-dir"]; ok {
		if _, exists := root["session-dir"]; !exists {
			root["session-dir"] = dir
		}
		delete(m, "session-dir")
	}
	if len(m) > 0 {
		root["paths"] = m
	} else {
		delete(root, "paths")
	}
	return nil
}

func normalizeTerminalAlias(root map[string]any) error {
	raw, ok := root["terminal"]
	if !ok {
		return nil
	}
	m, ok := asStringMap(raw)
	if !ok {
		return fmt.Errorf("config: terminal: expected a mapping")
	}
	normalizeKeyedMap(m, map[string]string{
		"showImages":           "show-images",
		"imageWidthCells":      "image-width-cells",
		"clearOnShrink":        "clear-on-shrink",
		"showTerminalProgress": "show-terminal-progress",
		"trueColor":            "true-color",
	})
	for _, key := range []string{"hyperlinks", "images", "true-color"} {
		if v, ok := m[key]; ok {
			if s, ok := scalarToString(v); ok {
				m[key] = s
			}
		}
	}
	for _, key := range []string{"show-images", "clear-on-shrink", "show-terminal-progress"} {
		topVal, topOK := root[key]
		nestedVal, nestedOK := m[key]
		if nestedOK && !topOK {
			root[key] = nestedVal
		} else if topOK && !nestedOK {
			m[key] = topVal
		}
	}
	root["terminal"] = m
	return nil
}

// EOF: "aliases.go"
