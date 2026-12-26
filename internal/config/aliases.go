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
	yamlgoccy "github.com/goccy/go-yaml"
	yamlv3 "go.yaml.in/yaml/v3"
)

// readConfigFile reads a YAML or JSON configuration file, normalizes
// pi-compatible aliases in memory and unmarshals the result into cfg.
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

	// Preserve the established project overlay merge/alias semantics while
	// rejecting the user-only key from the same immutable input snapshot.
	if project {
		if isJSON {
			return json.Unmarshal(data, cfg)
		}
		var actual map[string]any
		if err := decodeProjectYAML(data, &actual); err != nil {
			return err
		}
		if _, present := actual[providerResumeKey]; present {
			return fmt.Errorf("config: %s is user-only", providerResumeKey)
		}
		return decodeProjectYAML(data, cfg)
	}

	if err := normalizeConfigAliases(root); err != nil {
		return err
	}
	normalized, err := json.Marshal(root)
	if err != nil {
		return err
	}
	return json.Unmarshal(normalized, cfg)
}

// Mirror yconf's defensive recovery for the project-overlay decoder. The
// raw key check and the applied overlay must operate on the same bytes.
func decodeProjectYAML(data []byte, target any) (err error) {
	defer func() {
		if recover() != nil {
			err = yconf.ErrDecodePanic
		}
	}()
	return yamlgoccy.Unmarshal(data, target)
}

var configTopAliases = map[string]string{
	"defaultModel":             "default-model",
	"defaultRef":               "default-ref",
	"lastModel":                "last-model",
	"permissionMode":           "permission-mode",
	"tuiMode":                  "tui-mode",
	"quietStartup":             "quiet-startup",
	"enableSkillCommands":      "enable-skill-commands",
	"fullscreenScrollbar":      "fullscreen-scrollbar",
	"scrollLines":              "scroll-lines",
	"tpsWindowSeconds":         "tps-window-seconds",
	"doubleEscapeAction":       "double-escape-action",
	"hideThinkingBlock":        "hide-thinking-block",
	"autoContinueAtUsageLimit": "auto-continue-at-usage-limit",
	"sessionDir":               "session-dir",
	"defaultProjectTrust":      "default-project-trust",
	"subagentMaxDepth":         "subagent-max-depth",
	"logLevel":                 "log-level",
	"strictConfig":             "strict-config",
	"maxTokens":                "max-tokens",
	"maxSteps":                 "max-steps",
	"httpProxy":                "http-proxy",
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
	for _, key := range []string{"httpIdleTimeoutMs", "fullscreenWheelScrollLines"} {
		if v, ok := root[key]; ok {
			if s, ok := scalarToString(v); ok {
				root[key] = s
			}
		}
	}
	for _, key := range []string{"models", "enabledModels"} {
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
					if _, exists := root["enableSkillCommands"]; !exists {
						root["enableSkillCommands"] = raw
					}
					renameAlias(root, "enableSkillCommands", "enable-skill-commands")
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
	if err := normalizeTimeoutAlias(root); err != nil {
		return err
	}
	if len(root) == 0 {
		return nil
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
		"default-permissions": "defaultPermissions",
		"default_permissions": "defaultPermissions",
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
		if _, exists := tools["defaultTools"]; !exists {
			tools["defaultTools"] = top
		}
		delete(root, "defaultTools")
	}
	normalizeKeyedMap(tools, map[string]string{
		"default-tools": "defaultTools",
		"default_tools": "defaultTools",
	})
	for _, key := range []string{"defaultTools", "allow", "deny"} {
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
			"reserve-tokens":     "reserveTokens",
			"keep-recent-tokens": "keepRecentTokens",
			"reserve_tokens":     "reserveTokens",
			"keep_recent_tokens": "keepRecentTokens",
		})
		top := map[string]any{}
		if existing, ok := root["compaction"]; ok {
			if m, ok := asStringMap(existing); ok {
				top = m
			}
		}
		topAliases := map[string]string{
			"enabled":          "enabled",
			"reserveTokens":    "reserve-tokens",
			"keepRecentTokens": "keep-recent-tokens",
		}
		for from, to := range topAliases {
			if v, ok := comp[from]; ok {
				if _, exists := top[to]; !exists {
					top[to] = v
				}
			}
		}
		root["compaction"] = top
		delete(sessions, "compaction")
	}
	if bs, ok := sessions["branchSummary"]; ok {
		if _, exists := root["branchSummary"]; !exists {
			root["branchSummary"] = bs
		}
		delete(sessions, "branchSummary")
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
	raw, ok := target["branchSummary"]
	if !ok {
		return nil
	}
	m, ok := asStringMap(raw)
	if !ok {
		return fmt.Errorf("config: branchSummary: expected a mapping")
	}
	normalizeKeyedMap(m, map[string]string{
		"reserve-tokens":     "reserveTokens",
		"skip-prompt":        "skipPrompt",
		"keep-recent-tokens": "keepRecentTokens",
		"reserve_tokens":     "reserveTokens",
		"skip_prompt":        "skipPrompt",
	})
	target["branchSummary"] = m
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
		"session-dir":   "sessionDir",
		"extension-dir": "extensionDir",
		"agent-dir":     "agentDir",
	})
	if dir, ok := m["sessionDir"]; ok {
		if _, exists := root["session-dir"]; !exists {
			root["session-dir"] = dir
		}
		delete(m, "sessionDir")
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
	for _, key := range []string{"hyperlinks", "images", "trueColor"} {
		if v, ok := m[key]; ok {
			if s, ok := scalarToString(v); ok {
				m[key] = s
			}
		}
	}
	for _, key := range []string{"showImages", "clearOnShrink", "showTerminalProgress"} {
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

func normalizeTimeoutAlias(root map[string]any) error {
	if raw, ok := root["retry"]; ok {
		m, ok := asStringMap(raw)
		if !ok {
			return fmt.Errorf("config: retry: expected a mapping")
		}
		if provRaw, ok := m["provider"]; ok {
			prov, ok := asStringMap(provRaw)
			if !ok {
				return fmt.Errorf("config: retry.provider: expected a mapping")
			}
			normalizeKeyedMap(prov, map[string]string{
				"timeout-ms":         "timeoutMs",
				"max-retries":        "maxRetries",
				"max-retry-delay-ms": "maxRetryDelayMs",
			})
			m["provider"] = prov
		}
		normalizeKeyedMap(m, map[string]string{
			"max-retries":        "maxRetries",
			"base-delay-ms":      "baseDelayMs",
			"max-delay-ms":       "maxDelayMs",
			"max-agent-delay-ms": "maxAgentDelayMs",
		})
		root["retry"] = m
	}
	if raw, ok := root["timeout"]; ok {
		m, ok := asStringMap(raw)
		if !ok {
			return fmt.Errorf("config: timeout: expected a mapping")
		}
		normalizeKeyedMap(m, map[string]string{
			"request-ms":    "requestMs",
			"connect-ms":    "connectMs",
			"idle-ms":       "idleMs",
			"header-max-ms": "headerMaxMs",
		})
		root["timeout"] = m
	}
	return nil
}

// EOF: "aliases.go"
