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
	"provider": true, "model": true, "base-url": true, "default-model": true,
	"last-model": true, "providers": true, "theme": true, "tui-mode": true,
	"quiet-startup": true, "enable-skill-commands": true, "fullscreen-scrollbar": true,
	"scroll-lines": true, "tps-window-seconds": true, "double-escape-action": true, "hide-thinking-block": true, "mouse": true,
	"redaction": true, "permission-mode": true, "max-tokens": true,
	"max-steps": true, "auto-continue-at-usage-limit": true, "session-dir": true, "compaction": true, "ui": true, "limits": true,
	"default-project-trust": true, "subagent-max-depth": true, "log-level": true, "strict-config": true,
}

var configNestedKeys = map[string]map[string]bool{
	"redaction":  {"disable": true, "entities": true, "allowlist": true, "tags": true, "markers": true, "style": true},
	"compaction": {"enabled": true, "reserve-tokens": true, "keep-recent-tokens": true, "branch-summary": true},
	"ui":         {"lang": true},
	"limits": {"bash-timeout-ms": true, "bash-max-output-bytes": true, "read-max-bytes": true,
		"search-max-lines": true, "llm-timeout-seconds": true, "extension-timeout-seconds": true,
		"session-max-tokens": true, "session-max-cost": true, "session-max-duration-seconds": true, "parallel-subagents": true, "bash-memory-mb": true, "bash-process-max": true, "bash-file-size-mb": true},
}

var modelsTopKeys = map[string]bool{
	"provider": true, "model": true, "base-url": true, "default-model": true,
	"last-model": true, "providers": true,
}

func strictConfigEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_STRICT_CONFIG"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// checkUnknownKeys inspects a config/models file for unknown keys and either
// records warnings or returns an error when strict mode is active.
func checkUnknownKeys(cfg *Config, path, kind string) error {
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
			nested, ok := configNestedKeys[k]
			if !ok {
				continue
			}
			m, ok := v.(map[string]any)
			if !ok {
				continue
			}
			for nk, nv := range m {
				if !nested[nk] {
					unknown = append(unknown, k+"."+nk)
					continue
				}
				if k == "redaction" && nk == "markers" {
					mm, ok := nv.(map[string]any)
					if !ok {
						continue
					}
					for mk := range mm {
						switch mk {
						case "enabled", "prefix", "close", "escape":
						default:
							unknown = append(unknown, k+"."+nk+"."+mk)
						}
					}
				}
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
