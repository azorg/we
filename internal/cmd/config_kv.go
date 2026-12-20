// File: "config_kv.go"

package cmd

import (
	"flag"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tui"
)

func runConfigGet(streams IO, args []string) int {
	fs := flag.NewFlagSet("config get", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	fs.StringVar(&path, "path", "", "config file path")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config get: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(streams.Stderr, "we config get: key is required")
		return 2
	}
	cfg, err := loadConfigForCLI(path)
	if err != nil {
		return printConfigError(streams, "we config get", err)
	}
	key := strings.ToLower(strings.TrimSpace(rest[0]))
	var value string
	switch key {
	case "theme":
		value = cfg.Theme
	case "permission-mode", "permission_mode":
		value = cfg.PermissionMode
	case "model", "default-model":
		value = cfg.DefaultModel
	case "last-model":
		value = cfg.LastModel
	case "provider":
		value = cfg.Provider
	case "base-url":
		value = cfg.BaseURL
	case "max-tokens":
		value = strconv.Itoa(cfg.MaxTokens)
	case "max-steps":
		value = strconv.Itoa(cfg.MaxSteps)
	case "auto-continue-at-usage-limit":
		value = strconv.FormatBool(cfg.AutoContinueAtUsageLimit)
	case "log-level":
		value = cfg.LogLevel
	case "tui-mode":
		value = cfg.TuiMode
	case "quiet-startup":
		value = cfg.QuietStartup
	case "mouse":
		value = strconv.FormatBool(cfg.Mouse)
	case "session-dir":
		value = cfg.SessionDir
	case "fullscreen-scrollbar", "scrollbar":
		value = cfg.FullscreenScrollbar
	case "scroll-lines", "scrolllines":
		value = strconv.Itoa(cfg.ScrollLines)
	case "double-escape-action", "doubleescapeaction":
		value = cfg.DoubleEscapeAction
	case "hide-thinking-block", "hidethinkingblock":
		value = strconv.FormatBool(cfg.HideThinkingBlock)
	case "enable-skill-commands", "enableskillcommands":
		value = strconv.FormatBool(cfg.EnableSkillCommands)
	case "redaction.disable":
		value = strconv.FormatBool(cfg.Redaction.Disable)
	case "redaction.entities":
		value = strings.Join(cfg.Redaction.Entities, ",")
	case "redaction.allowlist":
		value = strings.Join(cfg.Redaction.Allowlist, ",")
	case "redaction.tags":
		value = formatRedactionTags(cfg.Redaction.Tags)
	case "redaction.style":
		value = cfg.Redaction.Style
	case "redaction.markers.enabled":
		enabled, _, _, _ := cfg.Redaction.EffectiveRedactionMarkers()
		value = strconv.FormatBool(enabled)
	case "redaction.markers.prefix":
		_, prefix, _, _ := cfg.Redaction.EffectiveRedactionMarkers()
		value = prefix
	case "redaction.markers.close":
		_, _, closeSeq, _ := cfg.Redaction.EffectiveRedactionMarkers()
		value = closeSeq
	case "redaction.markers.escape":
		_, _, _, escape := cfg.Redaction.EffectiveRedactionMarkers()
		value = escape
	case "compaction.enabled":
		value = strconv.FormatBool(cfg.Compaction.Enabled)
	case "compaction.reserve-tokens":
		value = strconv.Itoa(cfg.Compaction.ReserveTokens)
	case "compaction.keep-recent-tokens":
		value = strconv.Itoa(cfg.Compaction.KeepRecentTokens)
	case "compaction.branch-summary":
		value = strconv.FormatBool(cfg.Compaction.BranchSummary)
	case "ui.lang", "lang":
		value = cfg.UI.Lang
	case "subagent-max-depth":
		value = strconv.Itoa(cfg.SubagentMaxDepth)
	case "strict-config":
		value = strconv.FormatBool(cfg.StrictConfig)
	case "default-project-trust":
		value = cfg.DefaultProjectTrust
	case "limits.bash-timeout-ms":
		value = strconv.Itoa(cfg.Limits.BashTimeoutMS)
	case "limits.bash-max-output-bytes":
		value = strconv.Itoa(cfg.Limits.BashMaxOutputBytes)
	case "limits.read-max-bytes":
		value = strconv.Itoa(cfg.Limits.ReadMaxBytes)
	case "limits.search-max-lines":
		value = strconv.Itoa(cfg.Limits.SearchMaxLines)
	case "limits.llm-timeout-seconds":
		value = strconv.Itoa(cfg.Limits.LLMTimeoutSeconds)
	case "limits.extension-timeout-seconds":
		value = strconv.Itoa(cfg.Limits.ExtensionTimeoutSeconds)
	case "limits.session-max-tokens":
		value = strconv.Itoa(cfg.Limits.SessionMaxTokens)
	case "limits.session-max-cost":
		value = strconv.FormatFloat(cfg.Limits.SessionMaxCost, 'f', -1, 64)
	case "limits.session-max-duration-seconds":
		value = strconv.Itoa(cfg.Limits.SessionMaxDurationSeconds)
	case "limits.parallel-subagents":
		value = strconv.Itoa(cfg.Limits.ParallelSubagents)
	case "limits.bash-memory-mb":
		value = strconv.Itoa(cfg.Limits.BashMemoryMB)
	case "limits.bash-process-max":
		value = strconv.Itoa(cfg.Limits.BashProcessMax)
	case "limits.bash-file-size-mb":
		value = strconv.Itoa(cfg.Limits.BashFileSizeMB)
	default:
		fmt.Fprintf(streams.Stderr, "we config get: unknown key %q\n", rest[0])
		return 2
	}
	fmt.Fprintln(streams.Stdout, value)
	return 0
}

func runConfigSet(streams IO, args []string) int {
	fs := flag.NewFlagSet("config set", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	var noComments bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config set: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) < 2 {
		fmt.Fprintln(streams.Stderr, "we config set: usage: we config set <key> <value>")
		return 2
	}
	key := strings.ToLower(strings.TrimSpace(rest[0]))
	value := strings.Join(rest[1:], " ")
	svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
	_, err := svc.Update(func(c *config.Config) error {
		switch key {
		case "theme":
			if !tui.IsKnownTheme(value) {
				return fmt.Errorf("unknown theme %q (available: %s)", value, strings.Join(tui.ThemeNames(), ", "))
			}
			c.Theme = value
		case "permission-mode", "permission_mode":
			m, err := perm.ParseMode(value)
			if err != nil {
				return err
			}
			c.PermissionMode = string(m)
		case "model", "default-model":
			if err := c.SetDefaultModel(value); err != nil {
				return err
			}
		case "last-model":
			raw := strings.TrimSpace(value)
			if raw == "" {
				c.LastModel = ""
				break
			}
			prov, mod, thinking, err := config.ParseModelRef(raw)
			if err != nil {
				return err
			}
			norm := prov + "/" + mod
			if thinking != "" {
				norm += ":" + thinking
			}
			c.LastModel = norm
		case "max-tokens":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("max-tokens must be an integer")
			}
			c.MaxTokens = n
		case "max-steps":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("max-steps must be an integer")
			}
			c.MaxSteps = n
		case "auto-continue-at-usage-limit":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("auto-continue-at-usage-limit must be true or false")
			}
			c.AutoContinueAtUsageLimit = b
		case "log-level":
			if !validLogLevel(value) {
				return fmt.Errorf("invalid log-level %q (debug|info|warn|error)", value)
			}
			c.LogLevel = normalizeLogLevel(value)
		case "tui-mode":
			m := strings.ToLower(strings.TrimSpace(value))
			if m != "fullscreen" && m != "regular" {
				return fmt.Errorf("tui-mode must be fullscreen or regular")
			}
			c.TuiMode = m
		case "quiet-startup":
			m := strings.ToLower(strings.TrimSpace(value))
			if m != "false" && m != "true" && m != "header" {
				return fmt.Errorf("quiet-startup must be false, true or header")
			}
			c.QuietStartup = m
		case "mouse":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("mouse must be true or false")
			}
			c.Mouse = b
		case "session-dir":
			c.SessionDir = value
		case "fullscreen-scrollbar", "scrollbar":
			m := strings.ToLower(strings.TrimSpace(value))
			if m != "auto" && m != "always" && m != "hidden" {
				return fmt.Errorf("fullscreen-scrollbar must be auto, always or hidden")
			}
			c.FullscreenScrollbar = m
		case "scroll-lines", "scrolllines":
			n, err := strconv.Atoi(value)
			if err != nil || n < config.MinScrollLines || n > config.MaxScrollLines {
				return fmt.Errorf("scroll-lines must be an integer %d..%d", config.MinScrollLines, config.MaxScrollLines)
			}
			c.ScrollLines = n
		case "double-escape-action", "doubleescapeaction":
			m := strings.ToLower(strings.TrimSpace(value))
			if m != "tree" && m != "fork" && m != "none" {
				return fmt.Errorf("double-escape-action must be tree, fork or none")
			}
			c.DoubleEscapeAction = m
		case "hide-thinking-block", "hidethinkingblock":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("hide-thinking-block must be true or false")
			}
			c.HideThinkingBlock = b
		case "enable-skill-commands", "enableskillcommands":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("enable-skill-commands must be true or false")
			}
			c.EnableSkillCommands = b
		case "redaction.disable":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("redaction.disable must be true or false")
			}
			c.Redaction.Disable = b
		case "redaction.entities":
			c.Redaction.Entities = splitCSV(value)
		case "redaction.allowlist":
			if strings.TrimSpace(value) == "" {
				c.Redaction.Allowlist = nil
			} else {
				c.Redaction.Allowlist = splitCSV(value)
			}
		case "redaction.tags":
			c.Redaction.Tags = parseRedactionTags(value)
		case "redaction.style":
			st := strings.ToLower(strings.TrimSpace(value))
			if st != "placeholder" && st != "surrogate" {
				return fmt.Errorf("redaction.style must be placeholder or surrogate")
			}
			c.Redaction.Style = st
		case "redaction.markers.enabled":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("redaction.markers.enabled must be true or false")
			}
			if c.Redaction.Markers == nil {
				c.Redaction.Markers = &config.RedactionMarkersConfig{}
			}
			c.Redaction.Markers.Enabled = &b
		case "redaction.markers.prefix":
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("redaction.markers.prefix must be non-empty")
			}
			if c.Redaction.Markers == nil {
				c.Redaction.Markers = &config.RedactionMarkersConfig{}
			}
			c.Redaction.Markers.Prefix = value
		case "redaction.markers.close":
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("redaction.markers.close must be non-empty")
			}
			if c.Redaction.Markers == nil {
				c.Redaction.Markers = &config.RedactionMarkersConfig{}
			}
			c.Redaction.Markers.Close = value
		case "redaction.markers.escape":
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("redaction.markers.escape must be non-empty")
			}
			if c.Redaction.Markers == nil {
				c.Redaction.Markers = &config.RedactionMarkersConfig{}
			}
			c.Redaction.Markers.Escape = value
		case "compaction.enabled":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("compaction.enabled must be true or false")
			}
			c.Compaction.Enabled = b
		case "compaction.branch-summary":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("compaction.branch-summary must be true or false")
			}
			c.Compaction.BranchSummary = b
		case "compaction.reserve-tokens":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return fmt.Errorf("compaction.reserve-tokens must be a non-negative integer")
			}
			c.Compaction.ReserveTokens = n
		case "compaction.keep-recent-tokens":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return fmt.Errorf("compaction.keep-recent-tokens must be a non-negative integer")
			}
			c.Compaction.KeepRecentTokens = n
		case "ui.lang", "lang":
			m := strings.ToLower(strings.TrimSpace(value))
			if m != "auto" && m != "ru" && m != "en" {
				return fmt.Errorf("ui.lang must be auto, ru or en")
			}
			c.UI.Lang = m
		case "subagent-max-depth":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return fmt.Errorf("subagent-max-depth must be an integer >= 1")
			}
			c.SubagentMaxDepth = n
		case "strict-config":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("strict-config must be true or false")
			}
			c.StrictConfig = b
		case "default-project-trust":
			m := strings.ToLower(strings.TrimSpace(value))
			if m != "ask" && m != "trusted" && m != "denied" {
				return fmt.Errorf("default-project-trust must be ask, trusted or denied")
			}
			c.DefaultProjectTrust = m
		case "limits.bash-timeout-ms", "limits.bash-max-output-bytes", "limits.read-max-bytes",
			"limits.search-max-lines", "limits.llm-timeout-seconds", "limits.extension-timeout-seconds", "limits.parallel-subagents":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return fmt.Errorf("%s must be a positive integer", key)
			}
			switch key {
			case "limits.bash-timeout-ms":
				c.Limits.BashTimeoutMS = n
			case "limits.bash-max-output-bytes":
				c.Limits.BashMaxOutputBytes = n
			case "limits.read-max-bytes":
				c.Limits.ReadMaxBytes = n
			case "limits.search-max-lines":
				c.Limits.SearchMaxLines = n
			case "limits.llm-timeout-seconds":
				c.Limits.LLMTimeoutSeconds = n
			case "limits.extension-timeout-seconds":
				c.Limits.ExtensionTimeoutSeconds = n
			case "limits.parallel-subagents":
				c.Limits.ParallelSubagents = n
			}
		case "limits.session-max-tokens":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return fmt.Errorf("limits.session-max-tokens must be a non-negative integer")
			}
			c.Limits.SessionMaxTokens = n
		case "limits.session-max-cost":
			f, err := strconv.ParseFloat(value, 64)
			if err != nil || f < 0 {
				return fmt.Errorf("limits.session-max-cost must be a non-negative number")
			}
			c.Limits.SessionMaxCost = f
		case "limits.session-max-duration-seconds":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return fmt.Errorf("limits.session-max-duration-seconds must be a non-negative integer")
			}
			c.Limits.SessionMaxDurationSeconds = n
		case "limits.bash-memory-mb":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return fmt.Errorf("limits.bash-memory-mb must be a non-negative integer")
			}
			c.Limits.BashMemoryMB = n
		case "limits.bash-process-max":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return fmt.Errorf("limits.bash-process-max must be a non-negative integer")
			}
			c.Limits.BashProcessMax = n
		case "limits.bash-file-size-mb":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return fmt.Errorf("limits.bash-file-size-mb must be a non-negative integer")
			}
			c.Limits.BashFileSizeMB = n
		default:
			return fmt.Errorf("unknown or unsupported key %q", rest[0])
		}
		return nil
	})
	if err != nil {
		return printConfigError(streams, "we config set", err)
	}
	fmt.Fprintf(streams.Stdout, "%s: %s\n", key, value)
	recordAuditEvent("config", key, "config_set", "info")
	if key == "redaction.disable" && strings.EqualFold(value, "true") {
		fmt.Fprintln(streams.Stderr, "we config set: warning: redaction disabled; sensitive data may be sent to the LLM provider")
	}
	if (key == "redaction.markers.prefix" || key == "redaction.markers") &&
		(value == "#[" || value == "#" || strings.HasPrefix(value, "#[")) {
		fmt.Fprintln(streams.Stderr, "we config set: warning: prefix conflicts with Rust attributes (#[...]); escape literal markers with \\")
	}
	return 0
}

func runConfigUnset(streams IO, args []string) int {
	fs := flag.NewFlagSet("config unset", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	var noComments bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config unset: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(streams.Stderr, "we config unset: key is required")
		return 2
	}
	key := strings.ToLower(strings.TrimSpace(rest[0]))
	svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
	_, err := svc.Update(func(c *config.Config) error {
		switch key {
		case "theme":
			c.Theme = config.DefaultTheme
		case "permission-mode", "permission_mode":
			c.PermissionMode = config.DefaultPermissionMode
		case "model", "default-model":
			def := config.Default()
			c.DefaultModel = def.DefaultModel
			c.Provider = def.Provider
			c.Model = def.Model
		case "last-model":
			c.LastModel = ""
		case "max-tokens":
			c.MaxTokens = config.Default().MaxTokens
		case "max-steps":
			c.MaxSteps = config.Default().MaxSteps
		case "auto-continue-at-usage-limit":
			c.AutoContinueAtUsageLimit = config.DefaultAutoContinueAtUsageLimit
		case "log-level":
			c.LogLevel = config.Default().LogLevel
		case "tui-mode":
			c.TuiMode = config.DefaultTuiMode
		case "quiet-startup":
			c.QuietStartup = config.DefaultQuietStartup
		case "mouse":
			c.Mouse = config.DefaultMouse
		case "session-dir":
			c.SessionDir = ""
		case "fullscreen-scrollbar", "scrollbar":
			c.FullscreenScrollbar = config.DefaultFullscreenScrollbar
		case "scroll-lines", "scrolllines":
			c.ScrollLines = config.DefaultScrollLines
		case "double-escape-action", "doubleescapeaction":
			c.DoubleEscapeAction = config.DefaultDoubleEscapeAction
		case "hide-thinking-block", "hidethinkingblock":
			c.HideThinkingBlock = config.DefaultHideThinkingBlock
		case "enable-skill-commands", "enableskillcommands":
			c.EnableSkillCommands = config.DefaultEnableSkillCommands
		case "redaction.entities":
			c.Redaction.Entities = nil
		case "redaction.allowlist":
			c.Redaction.Allowlist = nil
		case "redaction.tags":
			c.Redaction.Tags = nil
		case "redaction.disable":
			c.Redaction.Disable = config.DefaultRedactionDisable
		case "redaction.style":
			c.Redaction.Style = ""
		case "redaction.markers":
			c.Redaction.Markers = nil
		case "redaction.markers.enabled":
			if c.Redaction.Markers != nil {
				c.Redaction.Markers.Enabled = nil
			}
		case "redaction.markers.prefix":
			if c.Redaction.Markers != nil {
				c.Redaction.Markers.Prefix = ""
			}
		case "redaction.markers.close":
			if c.Redaction.Markers != nil {
				c.Redaction.Markers.Close = ""
			}
		case "redaction.markers.escape":
			if c.Redaction.Markers != nil {
				c.Redaction.Markers.Escape = ""
			}
		case "compaction.enabled":
			c.Compaction.Enabled = config.DefaultCompactionEnabled
		case "compaction.reserve-tokens":
			c.Compaction.ReserveTokens = config.Default().Compaction.ReserveTokens
		case "compaction.keep-recent-tokens":
			c.Compaction.KeepRecentTokens = config.DefaultCompactionKeepRecentTokens
		case "compaction.branch-summary":
			c.Compaction.BranchSummary = config.DefaultCompactionBranchSummary
		case "ui.lang", "lang":
			c.UI.Lang = config.Default().UI.Lang
		case "subagent-max-depth":
			c.SubagentMaxDepth = config.Default().SubagentMaxDepth
		case "strict-config":
			c.StrictConfig = config.Default().StrictConfig
		case "default-project-trust":
			c.DefaultProjectTrust = config.Default().DefaultProjectTrust
		case "limits.bash-timeout-ms", "limits.bash-max-output-bytes", "limits.read-max-bytes",
			"limits.search-max-lines", "limits.llm-timeout-seconds", "limits.extension-timeout-seconds", "limits.parallel-subagents",
			"limits.session-max-tokens", "limits.session-max-cost", "limits.session-max-duration-seconds",
			"limits.bash-memory-mb", "limits.bash-process-max", "limits.bash-file-size-mb":
			c.Limits = config.Default().Limits
		default:
			return fmt.Errorf("unknown or non-resettable key %q", rest[0])
		}
		if m := c.Redaction.Markers; m != nil && m.Enabled == nil && m.Prefix == "" && m.Close == "" && m.Escape == "" {
			c.Redaction.Markers = nil
		}
		return nil
	})
	if err != nil {
		return printConfigError(streams, "we config unset", err)
	}
	fmt.Fprintf(streams.Stdout, "reset: %s\n", key)
	recordAuditEvent("config", key, "config_unset", "info")
	return 0
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func parseRedactionTags(raw string) map[string]string {
	out := map[string]string{}
	for _, part := range splitCSV(raw) {
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			k, v, ok = strings.Cut(part, "=")
		}
		if !ok {
			k, v = part, "CUSTOM"
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "" {
			continue
		}
		if v == "" {
			v = "CUSTOM"
		}
		out[k] = strings.ToUpper(v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func formatRedactionTags(tags map[string]string) string {
	if len(tags) == 0 {
		return ""
	}
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+":"+tags[k])
	}
	return strings.Join(parts, ",")
}

func runConfigTheme(streams IO, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we config theme <list|show|set <name>>")
		return 2
	}
	switch args[0] {
	case "list":
		for _, name := range tui.ThemeNames() {
			fmt.Fprintln(streams.Stdout, name)
		}
		return 0
	case "show":
		cfg, err := config.Load("")
		if err != nil {
			return printConfigError(streams, "we config theme show", err)
		}
		fmt.Fprintln(streams.Stdout, cfg.Theme)
		return 0
	case "set":
		if len(args) < 2 {
			fmt.Fprintln(streams.Stderr, "we config theme set: theme name is required")
			return 2
		}
		return runConfigSet(streams, []string{"theme", args[1]})
	default:
		fmt.Fprintf(streams.Stderr, "we config theme: unknown subcommand %q\n", args[0])
		return 2
	}
}

// EOF: "config_kv.go"
