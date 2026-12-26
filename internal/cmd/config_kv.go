// File: "config_kv.go"

package cmd

import (
	"fmt"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/i18n"
	"github.com/azorg/we/pkg/menu"
)

// legacyAliasTargets maps removed flat keys and old aliases to canonical paths.
// The map exists only for error hints; aliases are never executed.
// #nosec G101 -- map of legacy config alias paths, not credentials
var legacyAliasTargets = map[string]string{
	"theme":                               "config:theme",
	"lang":                                "config:ui.lang",
	"ui.lang":                             "config:ui.lang",
	"permission-mode":                     "config:permission-mode",
	"permission_mode":                     "config:permission-mode",
	"model":                               "models:default-model",
	"default-model":                       "models:default-model",
	"default-ref":                         "models:default-ref",
	"last-model":                          "models:last-model",
	"scrollbar":                           "config:fullscreen-scrollbar",
	"fullscreen-scrollbar":                "config:fullscreen-scrollbar",
	"scrolllines":                         "config:scroll-lines",
	"scroll-lines":                        "config:scroll-lines",
	"tpswindowseconds":                    "config:tps-window-seconds",
	"tps-window-seconds":                  "config:tps-window-seconds",
	"doubleescapeaction":                  "config:double-escape-action",
	"double-escape-action":                "config:double-escape-action",
	"hidethinkingblock":                   "config:hide-thinking-block",
	"hide-thinking-block":                 "config:hide-thinking-block",
	"enableskillcommands":                 "config:enable-skill-commands",
	"enable-skill-commands":               "config:enable-skill-commands",
	"max-tokens":                          "config:max-tokens",
	"max-steps":                           "config:max-steps",
	"auto-continue-at-usage-limit":        "config:auto-continue-at-usage-limit",
	"log-level":                           "config:log-level",
	"tui-mode":                            "config:tui-mode",
	"quiet-startup":                       "config:quiet-startup",
	"mouse":                               "config:mouse",
	"session-dir":                         "config:session-dir",
	"subagent-max-depth":                  "config:subagent-max-depth",
	"strict-config":                       "config:strict-config",
	"default-project-trust":               "config:default-project-trust",
	"redaction.policy":                    "config:redaction.policy",
	"redaction.entities":                  "config:redaction.entities",
	"redaction.allowlist":                 "config:redaction.allowlist",
	"redaction.tags":                      "config:redaction.tags",
	"redaction.style":                     "config:redaction.style",
	"redaction.markers.enabled":           "config:redaction.markers.enabled",
	"redaction.markers.prefix":            "config:redaction.markers.prefix",
	"redaction.markers.as-is-prefix":      "config:redaction.markers.as-is-prefix",
	"redaction.markers.close":             "config:redaction.markers.close",
	"redaction.markers.escape":            "config:redaction.markers.escape",
	"compaction.enabled":                  "config:compaction.enabled",
	"compaction.reserve-tokens":           "config:compaction.reserve-tokens",
	"compaction.keep-recent-tokens":       "config:compaction.keep-recent-tokens",
	"compaction.branch-summary":           "config:compaction.branch-summary",
	"limits.bash-timeout-ms":              "config:limits.bash-timeout-ms",
	"limits.bash-max-output-bytes":        "config:limits.bash-max-output-bytes",
	"limits.read-max-bytes":               "config:limits.read-max-bytes",
	"limits.search-max-lines":             "config:limits.search-max-lines",
	"limits.llm-timeout-seconds":          "config:limits.llm-timeout-seconds",
	"limits.extension-timeout-seconds":    "config:limits.extension-timeout-seconds",
	"limits.session-max-tokens":           "config:limits.session-max-tokens",
	"limits.session-max-cost":             "config:limits.session-max-cost",
	"limits.session-max-duration-seconds": "config:limits.session-max-duration-seconds",
	"limits.parallel-subagents":           "config:limits.parallel-subagents",
	"limits.bash-memory-mb":               "config:limits.bash-memory-mb",
	"limits.bash-process-max":             "config:limits.bash-process-max",
	"limits.bash-file-size-mb":            "config:limits.bash-file-size-mb",
}

// legacyBranchAliasTargets maps old keys used with a branch prefix to the
// canonical branch:path form.
var legacyBranchAliasTargets = map[string]string{
	"config:lang":                "config:ui.lang",
	"config:permission_mode":     "config:permission-mode",
	"config:model":               "models:default-model",
	"config:default-model":       "models:default-model",
	"config:default-ref":         "models:default-ref",
	"config:last-model":          "models:last-model",
	"config:scrollbar":           "config:fullscreen-scrollbar",
	"config:scrolllines":         "config:scroll-lines",
	"config:tpswindowseconds":    "config:tps-window-seconds",
	"config:doubleescapeaction":  "config:double-escape-action",
	"config:hidethinkingblock":   "config:hide-thinking-block",
	"config:enableskillcommands": "config:enable-skill-commands",
	"models:model":               "models:default-model",
	"models:default_model":       "models:default-model",
	"config:redaction.markers":   "config:redaction.markers.prefix",
	"config:models":              "config:enabledModels",
}

// canonicalPathSuggestion returns the canonical path for a removed alias.
func canonicalPathSuggestion(raw string) (string, bool) {
	token := menu.NormalizeToken(raw)
	lower := strings.ToLower(token)
	if target, ok := legacyBranchAliasTargets[lower]; ok && target != lower {
		return target, true
	}
	if target, ok := legacyAliasTargets[lower]; ok && target != lower {
		return target, true
	}
	return "", false
}

func isProxyConfigPath(canonical string) bool {
	lower := strings.ToLower(strings.TrimSpace(canonical))
	return lower == "config:http-proxy" || strings.HasSuffix(lower, ".proxy")
}

func isSensitiveConfigPath(token string) bool {
	lower := strings.ToLower(token)
	if strings.HasPrefix(lower, "auth:entries.") {
		return strings.HasSuffix(lower, ".key") || strings.HasSuffix(lower, ".token")
	}
	if strings.HasSuffix(lower, ".headers") || strings.HasSuffix(lower, ".oauth.client-secret") || strings.HasSuffix(lower, ".proxy") {
		return true
	}
	return false
}

// validateConfigPath validates a canonical branch:path token against the menu
// tree and the dynamic schema, returning the normalized path and sensitivity.
func validateConfigPath(src *config.MenuSource, raw string) (string, bool, error) {
	token := menu.NormalizeToken(raw)
	if token == "" {
		return "", false, fmt.Errorf("canonical path is required (want <branch>:<path>)")
	}
	if suggestion, ok := canonicalPathSuggestion(token); ok {
		return "", false, fmt.Errorf("old alias %q is not supported; use canonical path %q", token, suggestion)
	}
	branchRaw, rest, ok := strings.Cut(token, ":")
	branch := strings.ToLower(strings.TrimSpace(branchRaw))
	if !ok || branch == "" {
		if strings.EqualFold(token, "http-proxy") {
			return "config:http-proxy", true, nil
		}
		if isConfigBranchName(strings.ToLower(token)) {
			return "", false, fmt.Errorf("canonical path is required (want <branch>:<path>); use: we config show %s", token)
		}
		return "", false, fmt.Errorf("canonical path is required (want <branch>:<path>); got %q", token)
	}
	if !isConfigBranchName(branch) {
		return "", false, fmt.Errorf("unknown branch %q in path %q (branches: config, models, keys, mcp, permissions, trust, auth)", branchRaw, token)
	}
	if strings.TrimSpace(rest) == "" {
		return "", false, fmt.Errorf("canonical path %q is missing a leaf after %q", token, branch)
	}
	canonical := branch + ":" + rest
	sensitive := isSensitiveConfigPath(canonical)
	tree := config.BuildMenuTree()
	node, err := tree.Resolve(canonical)
	if err == nil {
		if node.Kind != menu.KindOption {
			return "", false, fmt.Errorf("path %q is a %s, not an option", canonical, node.Kind)
		}
		return canonical, sensitive || node.Sensitive || node.ValueKind == menu.ValueSecret, nil
	}
	// Dynamic paths such as models:providers.<name>.api are not literal tree
	// nodes; validate them through the source without modifying anything.
	if _, serr := src.Get(canonical); serr != nil {
		return "", false, fmt.Errorf("unknown path %q: %v", canonical, serr)
	}
	return canonical, sensitive, nil
}

func emitConfigSetWarnings(streams IO, path, value string) {
	if path == "config:redaction.policy" && strings.EqualFold(strings.TrimSpace(value), "send") {
		outWriteln(streams.Stderr, "we config set: warning: redaction policy send; sensitive data may be sent to the LLM provider without prompting")
	}
	if path == "config:redaction.markers.prefix" &&
		(value == "#[" || value == "#" || strings.HasPrefix(value, "#[")) {
		outWriteln(streams.Stderr, "we config set: warning: prefix conflicts with Rust attributes (#[...]); escape literal markers with \\")
	}
	if path == "config:redaction.markers.as-is-prefix" &&
		(value == "#[" || value == "#" || strings.HasPrefix(value, "#[")) {
		outWriteln(streams.Stderr, "we config set: warning: exemption prefix conflicts with Rust attributes (#[...]); escape literal markers with \\")
	}
}

// configGetValue prints the value of a canonical branch:path leaf. label is
// the command name used in diagnostics ("we config", "we models", ...).
func configGetValue(streams IO, label, rawPath, filePath string) int {
	src := config.NewMenuSource(newConfigService(filePath, false))
	canonical, sensitive, err := validateConfigPath(src, rawPath)
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
		return 2
	}
	if sensitive && !isProxyConfigPath(canonical) {
		outWriteln(streams.Stdout, config.WizardMaskedSecret)
		return 0
	}
	value, err := src.Get(canonical)
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
		return 1
	}
	outWriteln(streams.Stdout, value)
	return 0
}

// configSetValue writes value to a canonical branch:path leaf.
func configSetValue(streams IO, label, rawPath, value, filePath string, noComments bool) int {
	svc := newConfigService(filePath, noComments)
	src := config.NewMenuSource(svc)
	canonical, sensitive, err := validateConfigPath(src, rawPath)
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
		return 2
	}
	if err := src.Set(canonical, value); err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
		return 1
	}
	if sensitive {
		outWritef(streams.Stdout, "%s: %s\n", canonical, config.WizardMaskedSecret)
	} else {
		outWritef(streams.Stdout, "%s: %s\n", canonical, value)
	}
	if canonical == "config:redaction.policy" {
		recordAuditEvent("redaction", "config:redaction.policy", "redaction_policy_"+strings.ToLower(strings.TrimSpace(value)), "info")
	} else {
		recordAuditEvent("config", canonical, "config_set", "info")
	}
	emitConfigSetWarnings(streams, canonical, value)
	providerResumeRestartNotice(streams, canonical)
	return 0
}

// configUnsetValue removes a canonical branch:path leaf.
func configUnsetValue(streams IO, label, rawPath, filePath string, noComments bool) int {
	src := config.NewMenuSource(newConfigService(filePath, noComments))
	canonical, _, err := validateConfigPath(src, rawPath)
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
		return 2
	}
	if err := src.Unset(canonical); err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
		return 1
	}
	outWritef(streams.Stdout, "reset: %s\n", canonical)
	recordAuditEvent("config", canonical, "config_unset", "info")
	providerResumeRestartNotice(streams, canonical)
	return 0
}

func providerResumeRestartNotice(streams IO, path string) {
	if strings.HasPrefix(path, "config:provider-auto-resume.") {
		outWriteln(streams.Stderr, i18n.T(i18n.Resolve("auto"), "provider_retry.restart"))
	}
}

// EOF: "config_kv.go"
