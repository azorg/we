// File: "pi_setup.go"

package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func applyExtendedSetupKey(c *Config, key, raw string) (bool, error) {
	key = strings.TrimSpace(key)
	raw = strings.TrimSpace(raw)
	setBool := func(dst *bool) error {
		b, err := ParseBool(key, raw)
		if err != nil {
			return err
		}
		*dst = b
		return nil
	}
	setEnum := func(dst *string, allowed ...string) error {
		v, err := ParseEnum(key, raw, allowed)
		if err != nil {
			return err
		}
		*dst = v
		return nil
	}
	setInt := func(dst *int, min int, nonNegative bool) error {
		n, err := ParseInt(key, raw, min, nonNegative)
		if err != nil {
			return err
		}
		*dst = n
		return nil
	}
	setList := func(dst *[]string) {
		*dst = SplitList(raw)
	}
	setMap := func(dst *map[string]int) error {
		m, err := ParseIntMap(key, raw)
		if err != nil {
			return err
		}
		*dst = m
		return nil
	}
	switch key {
	case "default-provider":
		if raw != "" && strings.ContainsAny(raw, "/ \t\r\n") {
			return true, fmt.Errorf("%s is invalid", key)
		}
		c.DefaultProvider = raw
	case "default-thinking-level":
		if raw == "" {
			c.DefaultThinkingLevel = ""
			return true, nil
		}
		v, err := ParseEnum(key, raw, []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"})
		if err != nil {
			return true, err
		}
		c.DefaultThinkingLevel = v
	case "output.level":
		if err := setEnum(&c.Output.Level, "quiet", "normal", "verbose", "debug"); err != nil {
			return true, err
		}
	case "output.thinking":
		if err := setEnum(&c.Output.Thinking, "inherit", "hidden", "head", "full"); err != nil {
			return true, err
		}
	case "output.tools":
		if err := setEnum(&c.Output.Tools, "inherit", "hidden", "head", "full"); err != nil {
			return true, err
		}
	case "output.timings":
		if err := setEnum(&c.Output.Timings, "off", "steps", "steps+tools", "full"); err != nil {
			return true, err
		}
	case "output.preview-lines":
		n, err := ParseInt(key, raw, MinOutputLines, false)
		if err != nil || n > MaxOutputLines {
			return true, fmt.Errorf("%s must be %d..%d", key, MinOutputLines, MaxOutputLines)
		}
		c.Output.PreviewLines = n
	case "output.thinking-lines":
		n, err := ParseInt(key, raw, MinOutputLines, false)
		if err != nil || n > MaxOutputLines {
			return true, fmt.Errorf("%s must be %d..%d", key, MinOutputLines, MaxOutputLines)
		}
		c.Output.ThinkingLines = n
	case "output.expand-all":
		if err := setBool(&c.Output.ExpandAll); err != nil {
			return true, err
		}
	case "index.quota-mb":
		n, err := ParseInt(key, raw, MinIndexQuotaMB, false)
		if err != nil || n > MaxIndexQuotaMB {
			return true, fmt.Errorf("%s must be %d..%d", key, MinIndexQuotaMB, MaxIndexQuotaMB)
		}
		c.Index.QuotaMB = n
	case "index.priority":
		list, err := parseIndexProviderList(key, raw)
		if err != nil {
			return true, err
		}
		if err := validateIndexProviderOverlap(key, list, c.Index.Disabled); err != nil {
			return true, err
		}
		c.Index.Priority = list
	case "index.disabled":
		list, err := parseIndexProviderList(key, raw)
		if err != nil {
			return true, err
		}
		if err := validateIndexProviderOverlap(key, list, c.Index.Priority); err != nil {
			return true, err
		}
		c.Index.Disabled = list
	case "models":
		setList(&c.Models)
	case "thinking-budgets":
		if err := setMap(&c.ThinkingBudgets); err != nil {
			return true, err
		}
		for k, v := range c.ThinkingBudgets {
			if !thinkingBudgetKeyAllowed(k) || v <= 0 {
				return true, fmt.Errorf("%s must use minimal|low|medium|high|xhigh|max with positive values", key)
			}
		}
	case "model-thinking-levels":
		if raw == "" || strings.EqualFold(raw, "none") || raw == "-" {
			c.ModelThinkingLevels = nil
			return true, nil
		}
		m, err := parseStringMap(raw)
		if err != nil {
			return true, fmt.Errorf("%s: %w", key, err)
		}
		for ref, level := range m {
			if !validModelThinkingRef(ref) || llmNormalizeThinkingLevel(level) == "" {
				return true, fmt.Errorf("%s contains invalid entry %q=%q", key, ref, level)
			}
		}
		c.ModelThinkingLevels = m
	case "enabled-models":
		setList(&c.EnabledModels)
	case "tools.default-tools", "default-tools":
		list := SplitList(raw)
		if err := ValidateDefaultTools(list); err != nil {
			return true, err
		}
		c.Tools.DefaultTools = list
	case "tools.allow":
		setList(&c.Tools.Allow)
	case "tools.deny":
		setList(&c.Tools.Deny)
	case "tools.expand-home":
		if err := setBool(&c.Tools.ExpandHome); err != nil {
			return true, err
		}
	case "sessions.dir", "paths.session-dir", "session-dir":
		if raw == "" || strings.EqualFold(raw, "default") || raw == "-" {
			c.SessionDir = ""
		} else {
			c.SessionDir = raw
		}
	case "sessions.compaction.enabled":
		if err := setBool(&c.Compaction.Enabled); err != nil {
			return true, err
		}
	case "sessions.compaction.reserve-tokens", "compaction.reserve-tokens":
		if err := setInt(&c.Compaction.ReserveTokens, 0, true); err != nil {
			return true, err
		}
	case "sessions.compaction.keep-recent-tokens", "compaction.keep-recent-tokens":
		if err := setInt(&c.Compaction.KeepRecentTokens, 0, true); err != nil {
			return true, err
		}
	case "compaction.branch-summary":
		if err := setBool(&c.Compaction.BranchSummary); err != nil {
			return true, err
		}
	case "sessions.branch-summary.enabled", "branch-summary.enabled":
		if err := setBool(&c.Compaction.BranchSummary); err != nil {
			return true, err
		}
	case "sessions.branch-summary.reserve-tokens", "branch-summary.reserve-tokens":
		if err := setInt(&c.BranchSummary.ReserveTokens, 0, true); err != nil {
			return true, err
		}
	case "sessions.branch-summary.keep-recent-tokens", "branch-summary.keep-recent-tokens":
		if err := setInt(&c.BranchSummary.KeepRecentTokens, 0, true); err != nil {
			return true, err
		}
	case "sessions.branch-summary.skip-prompt", "branch-summary.skip-prompt":
		if err := setBool(&c.BranchSummary.SkipPrompt); err != nil {
			return true, err
		}
	case "extensions.dir":
		c.Extensions.Dir = raw
	case "extensions.paths":
		setList(&c.Extensions.Paths)
	case "extensions.sources":
		setList(&c.Extensions.Sources)
	case "extensions.catalogs":
		setList(&c.Extensions.Catalogs)
	case "extensions.enabled":
		setList(&c.Extensions.Enabled)
	case "extensions.disabled":
		setList(&c.Extensions.Disabled)
	case "extensions.default-permissions":
		setList(&c.Extensions.DefaultPermissions)
	case "paths.extension-dir":
		c.Paths.ExtensionDir = raw
	case "paths.agent-dir":
		c.Paths.AgentDir = raw
	case "retry.enabled":
		if err := setBool(&c.Retry.Enabled); err != nil {
			return true, err
		}
	case "retry.max-retries":
		if err := setInt(&c.Retry.MaxRetries, 0, true); err != nil {
			return true, err
		}
	case "retry.base-delay-ms":
		if err := setInt(&c.Retry.BaseDelayMs, 0, true); err != nil {
			return true, err
		}
	case "retry.max-delay-ms":
		if err := setInt(&c.Retry.MaxDelayMs, 0, true); err != nil {
			return true, err
		}
	case "retry.max-agent-delay-ms":
		if err := setInt(&c.Retry.MaxAgentDelayMs, 0, true); err != nil {
			return true, err
		}
	case "retry.provider.timeout-ms":
		ensureRetryProvider(c)
		if err := setInt(&c.Retry.Provider.TimeoutMs, 0, true); err != nil {
			return true, err
		}
	case "retry.provider.max-retries":
		ensureRetryProvider(c)
		if err := setInt(&c.Retry.Provider.MaxRetries, 0, true); err != nil {
			return true, err
		}
	case "retry.provider.max-retry-delay-ms":
		ensureRetryProvider(c)
		if err := setInt(&c.Retry.Provider.MaxRetryDelayMs, 0, true); err != nil {
			return true, err
		}
	case "timeout.request-ms":
		if err := setInt(&c.Timeout.RequestMs, 0, true); err != nil {
			return true, err
		}
	case "timeout.connect-ms":
		if err := setInt(&c.Timeout.ConnectMs, 0, true); err != nil {
			return true, err
		}
	case "timeout.idle-ms":
		if err := setInt(&c.Timeout.IdleMs, 0, true); err != nil {
			return true, err
		}
	case "timeout.header-max-ms":
		if err := setInt(&c.Timeout.HeaderMaxMs, 0, true); err != nil {
			return true, err
		}
	case "offline":
		if err := setBool(&c.Offline); err != nil {
			return true, err
		}
	case "telemetry":
		b, err := ParseBool(key, raw)
		if err != nil {
			return true, err
		}
		if b {
			return true, errors.New("telemetry must remain disabled (telemetry is not supported)")
		}
		c.Telemetry = false
	case "steering-mode":
		if err := setEnum(&c.SteeringMode, "one-at-a-time", "all"); err != nil {
			return true, err
		}
	case "follow-up-mode":
		if err := setEnum(&c.FollowUpMode, "one-at-a-time", "all"); err != nil {
			return true, err
		}
	case "external-editor":
		c.ExternalEditor = raw
	case "tree-filter-mode":
		if err := setEnum(&c.TreeFilterMode, "default", "no-tools", "user-only", "labeled-only", "all"); err != nil {
			return true, err
		}
	case "fullscreen-exit-output":
		if err := setEnum(&c.FullscreenExitOutput, "transcript", "resume-hint"); err != nil {
			return true, err
		}
	case "fullscreen-copy-on-select":
		if err := setBool(&c.FullscreenCopyOnSelect); err != nil {
			return true, err
		}
	case "fullscreen-wheel-scroll-lines":
		v := strings.ToLower(strings.TrimSpace(raw))
		if err := validateWheelScrollLines(v); err != nil {
			return true, err
		}
		c.FullscreenWheelScrollLines = v
	case "editor-padding-x":
		n, err := ParseInt(key, raw, MinEditorPaddingX, false)
		if err != nil || n > MaxEditorPaddingX {
			return true, fmt.Errorf("%s must be %d..%d", key, MinEditorPaddingX, MaxEditorPaddingX)
		}
		c.EditorPaddingX = n
	case "output-pad":
		n, err := ParseInt(key, raw, 0, false)
		if err != nil || n > 1 {
			return true, fmt.Errorf("%s must be 0 or 1", key)
		}
		c.OutputPad = n
	case "autocomplete-max-visible":
		n, err := ParseInt(key, raw, MinAutocompleteMaxVisible, false)
		if err != nil || n > MaxAutocompleteMaxVisible {
			return true, fmt.Errorf("%s must be %d..%d", key, MinAutocompleteMaxVisible, MaxAutocompleteMaxVisible)
		}
		c.AutocompleteMaxVisible = n
	case "show-hardware-cursor":
		if err := setBool(&c.ShowHardwareCursor); err != nil {
			return true, err
		}
	case "clear-on-shrink":
		if err := setBool(&c.ClearOnShrink); err != nil {
			return true, err
		}
		c.Terminal.ClearOnShrink = c.ClearOnShrink
	case "show-terminal-progress":
		if err := setBool(&c.ShowTerminalProgress); err != nil {
			return true, err
		}
		c.Terminal.ShowTerminalProgress = c.ShowTerminalProgress
	case "shell-path":
		c.ShellPath = raw
	case "shell-command-prefix":
		c.ShellCommandPrefix = raw
	case "http-idle-timeout-ms":
		v := strings.ToLower(strings.TrimSpace(raw))
		if err := validateHTTPIdleTimeout(v); err != nil {
			return true, err
		}
		c.HTTPIdleTimeoutMs = v
	case "show-images":
		if err := setBool(&c.ShowImages); err != nil {
			return true, err
		}
		c.Terminal.ShowImages = c.ShowImages
	case "images.auto-resize":
		if err := setBool(&c.Images.AutoResize); err != nil {
			return true, err
		}
	case "images.block-images":
		if err := setBool(&c.Images.BlockImages); err != nil {
			return true, err
		}
	case "markdown.code-block-indent":
		if strings.ContainsAny(raw, "\r\n") {
			return true, fmt.Errorf("%s must be a single-line string", key)
		}
		c.Markdown.CodeBlockIndent = raw
	case "markdown.mermaid":
		if err := setEnum(&c.Markdown.Mermaid, "off", "final", "streaming"); err != nil {
			return true, err
		}
	case "terminal.show-images":
		if err := setBool(&c.ShowImages); err != nil {
			return true, err
		}
		c.Terminal.ShowImages = c.ShowImages
	case "terminal.image-width-cells":
		if err := setInt(&c.Terminal.ImageWidthCells, 0, false); err != nil {
			return true, err
		}
	case "terminal.clear-on-shrink":
		if err := setBool(&c.ClearOnShrink); err != nil {
			return true, err
		}
		c.Terminal.ClearOnShrink = c.ClearOnShrink
	case "terminal.show-terminal-progress":
		if err := setBool(&c.ShowTerminalProgress); err != nil {
			return true, err
		}
		c.Terminal.ShowTerminalProgress = c.ShowTerminalProgress
	case "terminal.hyperlinks":
		if err := setEnum(&c.Terminal.Hyperlinks, "", "auto", "true", "false"); err != nil {
			return true, err
		}
	case "terminal.images":
		if err := setEnum(&c.Terminal.Images, "", "auto", "kitty", "iterm2", "false"); err != nil {
			return true, err
		}
	case "terminal.true-color":
		if err := setEnum(&c.Terminal.TrueColor, "", "auto", "true", "false"); err != nil {
			return true, err
		}
	case "packages":
		sources := SplitList(raw)
		c.Packages = nil
		for _, src := range sources {
			c.Packages = append(c.Packages, PackageConfig{Source: src})
		}
	case "skills":
		setList(&c.Skills)
	case "prompts":
		setList(&c.Prompts)
	case "themes":
		setList(&c.Themes)
	case "enable-skill-commands":
		if err := setBool(&c.EnableSkillCommands); err != nil {
			return true, err
		}
	default:
		return false, nil
	}
	return true, nil
}

func llmNormalizeThinkingLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "minimal", "low", "medium", "high", "xhigh", "max":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func extendedSetupValue(cfg Config, key string) (string, bool) {
	boolStr := func(v bool) string { return strconv.FormatBool(v) }
	intStr := func(v int) string { return strconv.Itoa(v) }
	listStr := func(v []string) string { return strings.Join(v, ",") }
	switch key {
	case "default-provider":
		return cfg.DefaultProvider, true
	case "default-thinking-level":
		return cfg.DefaultThinkingLevel, true
	case "output.level":
		return cfg.Output.Level, true
	case "output.thinking":
		return cfg.Output.Thinking, true
	case "output.tools":
		return cfg.Output.Tools, true
	case "output.timings":
		return cfg.Output.Timings, true
	case "output.preview-lines":
		return intStr(cfg.Output.PreviewLines), true
	case "output.thinking-lines":
		return intStr(cfg.Output.ThinkingLines), true
	case "output.expand-all":
		return boolStr(cfg.Output.ExpandAll), true
	case "index.quota-mb":
		return intStr(cfg.Index.QuotaMB), true
	case "index.priority":
		return listStr(cfg.Index.Priority), true
	case "index.disabled":
		return listStr(cfg.Index.Disabled), true
	case "models":
		return listStr(cfg.Models), true
	case "thinking-budgets":
		return FormatIntMap(cfg.ThinkingBudgets), true
	case "model-thinking-levels":
		return formatStringMap(cfg.ModelThinkingLevels), true
	case "enabled-models":
		return listStr(cfg.EnabledModels), true
	case "tools.default-tools", "default-tools":
		return listStr(cfg.Tools.DefaultTools), true
	case "tools.allow":
		return listStr(cfg.Tools.Allow), true
	case "tools.deny":
		return listStr(cfg.Tools.Deny), true
	case "tools.expand-home":
		return boolStr(cfg.Tools.ExpandHome), true
	case "sessions.dir", "paths.session-dir", "session-dir":
		if strings.TrimSpace(cfg.SessionDir) == "" {
			return "default", true
		}
		return cfg.SessionDir, true
	case "sessions.compaction.enabled":
		return boolStr(cfg.Compaction.Enabled), true
	case "sessions.compaction.reserve-tokens", "compaction.reserve-tokens":
		return intStr(cfg.Compaction.ReserveTokens), true
	case "sessions.compaction.keep-recent-tokens", "compaction.keep-recent-tokens":
		return intStr(cfg.Compaction.KeepRecentTokens), true
	case "compaction.branch-summary":
		return boolStr(cfg.Compaction.BranchSummary), true
	case "sessions.branch-summary.enabled", "branch-summary.enabled":
		return boolStr(cfg.Compaction.BranchSummary), true
	case "sessions.branch-summary.reserve-tokens", "branch-summary.reserve-tokens":
		return intStr(cfg.BranchSummary.ReserveTokens), true
	case "sessions.branch-summary.keep-recent-tokens", "branch-summary.keep-recent-tokens":
		return intStr(cfg.BranchSummary.KeepRecentTokens), true
	case "sessions.branch-summary.skip-prompt", "branch-summary.skip-prompt":
		return boolStr(cfg.BranchSummary.SkipPrompt), true
	case "extensions.dir":
		return cfg.Extensions.Dir, true
	case "extensions.paths":
		return listStr(cfg.Extensions.Paths), true
	case "extensions.sources":
		return listStr(cfg.Extensions.Sources), true
	case "extensions.catalogs":
		return listStr(cfg.Extensions.Catalogs), true
	case "extensions.enabled":
		return listStr(cfg.Extensions.Enabled), true
	case "extensions.disabled":
		return listStr(cfg.Extensions.Disabled), true
	case "extensions.default-permissions":
		return listStr(cfg.Extensions.DefaultPermissions), true
	case "paths.extension-dir":
		return cfg.Paths.ExtensionDir, true
	case "paths.agent-dir":
		return cfg.Paths.AgentDir, true
	case "retry.enabled":
		return boolStr(cfg.Retry.Enabled), true
	case "retry.max-retries":
		return intStr(cfg.Retry.MaxRetries), true
	case "retry.base-delay-ms":
		return intStr(cfg.Retry.BaseDelayMs), true
	case "retry.max-delay-ms":
		return intStr(cfg.Retry.MaxDelayMs), true
	case "retry.max-agent-delay-ms":
		return intStr(cfg.Retry.MaxAgentDelayMs), true
	case "retry.provider.timeout-ms":
		return intStr(retryProviderValue(cfg.Retry.Provider, func(p *RetryProviderConfig) int { return p.TimeoutMs })), true
	case "retry.provider.max-retries":
		return intStr(retryProviderValue(cfg.Retry.Provider, func(p *RetryProviderConfig) int { return p.MaxRetries })), true
	case "retry.provider.max-retry-delay-ms":
		return intStr(retryProviderValue(cfg.Retry.Provider, func(p *RetryProviderConfig) int { return p.MaxRetryDelayMs })), true
	case "timeout.request-ms":
		return intStr(cfg.Timeout.RequestMs), true
	case "timeout.connect-ms":
		return intStr(cfg.Timeout.ConnectMs), true
	case "timeout.idle-ms":
		return intStr(cfg.Timeout.IdleMs), true
	case "timeout.header-max-ms":
		return intStr(cfg.Timeout.HeaderMaxMs), true
	case "offline":
		return boolStr(cfg.Offline), true
	case "telemetry":
		return boolStr(cfg.Telemetry), true
	case "steering-mode":
		return cfg.SteeringMode, true
	case "follow-up-mode":
		return cfg.FollowUpMode, true
	case "external-editor":
		return cfg.ExternalEditor, true
	case "tree-filter-mode":
		return cfg.TreeFilterMode, true
	case "fullscreen-exit-output":
		return cfg.FullscreenExitOutput, true
	case "fullscreen-copy-on-select":
		return boolStr(cfg.FullscreenCopyOnSelect), true
	case "fullscreen-wheel-scroll-lines":
		return cfg.FullscreenWheelScrollLines, true
	case "editor-padding-x":
		return intStr(cfg.EditorPaddingX), true
	case "output-pad":
		return intStr(cfg.OutputPad), true
	case "autocomplete-max-visible":
		return intStr(cfg.AutocompleteMaxVisible), true
	case "show-hardware-cursor":
		return boolStr(cfg.ShowHardwareCursor), true
	case "clear-on-shrink":
		return boolStr(cfg.ClearOnShrink), true
	case "show-terminal-progress":
		return boolStr(cfg.ShowTerminalProgress), true
	case "shell-path":
		return cfg.ShellPath, true
	case "shell-command-prefix":
		return cfg.ShellCommandPrefix, true
	case "http-idle-timeout-ms":
		return cfg.HTTPIdleTimeoutMs, true
	case "show-images":
		return boolStr(cfg.ShowImages), true
	case "images.auto-resize":
		return boolStr(cfg.Images.AutoResize), true
	case "images.block-images":
		return boolStr(cfg.Images.BlockImages), true
	case "markdown.code-block-indent":
		return cfg.Markdown.CodeBlockIndent, true
	case "markdown.mermaid":
		return cfg.Markdown.Mermaid, true
	case "terminal.show-images":
		return boolStr(cfg.ShowImages), true
	case "terminal.image-width-cells":
		return intStr(cfg.Terminal.ImageWidthCells), true
	case "terminal.clear-on-shrink":
		return boolStr(cfg.ClearOnShrink), true
	case "terminal.show-terminal-progress":
		return boolStr(cfg.ShowTerminalProgress), true
	case "terminal.hyperlinks":
		return cfg.Terminal.Hyperlinks, true
	case "terminal.images":
		return cfg.Terminal.Images, true
	case "terminal.true-color":
		return cfg.Terminal.TrueColor, true
	case "packages":
		sources := make([]string, 0, len(cfg.Packages))
		for _, pkg := range cfg.Packages {
			sources = append(sources, pkg.Source)
		}
		return strings.Join(sources, ","), true
	case "skills":
		return listStr(cfg.Skills), true
	case "prompts":
		return listStr(cfg.Prompts), true
	case "themes":
		return listStr(cfg.Themes), true
	case "enable-skill-commands":
		return boolStr(cfg.EnableSkillCommands), true
	default:
		return "", false
	}
}

func unsetExtendedSetupKey(c *Config, key string) (bool, error) {
	def := Default()
	switch key {
	case "default-provider":
		c.DefaultProvider = ""
	case "default-thinking-level":
		c.DefaultThinkingLevel = def.DefaultThinkingLevel
	case "output.level":
		c.Output.Level = def.Output.Level
	case "output.thinking":
		c.Output.Thinking = def.Output.Thinking
	case "output.tools":
		c.Output.Tools = def.Output.Tools
	case "output.timings":
		c.Output.Timings = def.Output.Timings
	case "output.preview-lines":
		c.Output.PreviewLines = def.Output.PreviewLines
	case "output.thinking-lines":
		c.Output.ThinkingLines = def.Output.ThinkingLines
	case "output.expand-all":
		c.Output.ExpandAll = def.Output.ExpandAll
	case "index.quota-mb":
		c.Index.QuotaMB = def.Index.QuotaMB
	case "index.priority":
		c.Index.Priority = nil
	case "index.disabled":
		c.Index.Disabled = nil
	case "models":
		c.Models = nil
	case "thinking-budgets":
		c.ThinkingBudgets = nil
	case "model-thinking-levels":
		c.ModelThinkingLevels = nil
	case "enabled-models":
		c.EnabledModels = nil
	case "tools.default-tools", "default-tools":
		c.Tools.DefaultTools = nil
	case "tools.allow":
		c.Tools.Allow = nil
	case "tools.deny":
		c.Tools.Deny = nil
	case "tools.expand-home":
		c.Tools.ExpandHome = def.Tools.ExpandHome
	case "sessions.dir", "paths.session-dir", "session-dir":
		c.SessionDir = ""
	case "sessions.compaction.enabled":
		c.Compaction.Enabled = def.Compaction.Enabled
	case "sessions.compaction.reserve-tokens", "compaction.reserve-tokens":
		c.Compaction.ReserveTokens = def.Compaction.ReserveTokens
	case "sessions.compaction.keep-recent-tokens", "compaction.keep-recent-tokens":
		c.Compaction.KeepRecentTokens = def.Compaction.KeepRecentTokens
	case "compaction.branch-summary":
		c.Compaction.BranchSummary = def.Compaction.BranchSummary
	case "sessions.branch-summary.enabled", "branch-summary.enabled":
		c.Compaction.BranchSummary = def.Compaction.BranchSummary
		c.BranchSummary.Enabled = nil
	case "sessions.branch-summary.reserve-tokens", "branch-summary.reserve-tokens":
		c.BranchSummary.ReserveTokens = def.BranchSummary.ReserveTokens
	case "sessions.branch-summary.keep-recent-tokens", "branch-summary.keep-recent-tokens":
		c.BranchSummary.KeepRecentTokens = def.BranchSummary.KeepRecentTokens
	case "sessions.branch-summary.skip-prompt", "branch-summary.skip-prompt":
		c.BranchSummary.SkipPrompt = def.BranchSummary.SkipPrompt
	case "extensions.dir":
		c.Extensions.Dir = ""
	case "extensions.paths":
		c.Extensions.Paths = nil
	case "extensions.sources":
		c.Extensions.Sources = nil
	case "extensions.catalogs":
		c.Extensions.Catalogs = nil
	case "extensions.enabled":
		c.Extensions.Enabled = nil
	case "extensions.disabled":
		c.Extensions.Disabled = nil
	case "extensions.default-permissions":
		c.Extensions.DefaultPermissions = nil
	case "paths.extension-dir":
		c.Paths.ExtensionDir = ""
	case "paths.agent-dir":
		c.Paths.AgentDir = ""
	case "retry.enabled":
		c.Retry.Enabled = def.Retry.Enabled
	case "retry.max-retries":
		c.Retry.MaxRetries = def.Retry.MaxRetries
	case "retry.base-delay-ms":
		c.Retry.BaseDelayMs = def.Retry.BaseDelayMs
	case "retry.max-delay-ms":
		c.Retry.MaxDelayMs = def.Retry.MaxDelayMs
	case "retry.max-agent-delay-ms":
		c.Retry.MaxAgentDelayMs = def.Retry.MaxAgentDelayMs
	case "retry.provider.timeout-ms":
		clearRetryProviderField(c, "timeout-ms")
	case "retry.provider.max-retries":
		clearRetryProviderField(c, "max-retries")
	case "retry.provider.max-retry-delay-ms":
		clearRetryProviderField(c, "max-retry-delay-ms")
	case "timeout.request-ms":
		c.Timeout.RequestMs = def.Timeout.RequestMs
	case "timeout.connect-ms":
		c.Timeout.ConnectMs = def.Timeout.ConnectMs
	case "timeout.idle-ms":
		c.Timeout.IdleMs = def.Timeout.IdleMs
	case "timeout.header-max-ms":
		c.Timeout.HeaderMaxMs = def.Timeout.HeaderMaxMs
	case "offline":
		c.Offline = def.Offline
	case "telemetry":
		c.Telemetry = false
	case "steering-mode":
		c.SteeringMode = def.SteeringMode
	case "follow-up-mode":
		c.FollowUpMode = def.FollowUpMode
	case "external-editor":
		c.ExternalEditor = ""
	case "tree-filter-mode":
		c.TreeFilterMode = def.TreeFilterMode
	case "fullscreen-exit-output":
		c.FullscreenExitOutput = def.FullscreenExitOutput
	case "fullscreen-copy-on-select":
		c.FullscreenCopyOnSelect = def.FullscreenCopyOnSelect
	case "fullscreen-wheel-scroll-lines":
		c.FullscreenWheelScrollLines = def.FullscreenWheelScrollLines
	case "editor-padding-x":
		c.EditorPaddingX = def.EditorPaddingX
	case "output-pad":
		c.OutputPad = def.OutputPad
	case "autocomplete-max-visible":
		c.AutocompleteMaxVisible = def.AutocompleteMaxVisible
	case "show-hardware-cursor":
		c.ShowHardwareCursor = def.ShowHardwareCursor
	case "clear-on-shrink":
		c.ClearOnShrink = def.ClearOnShrink
		c.Terminal.ClearOnShrink = def.ClearOnShrink
	case "show-terminal-progress":
		c.ShowTerminalProgress = def.ShowTerminalProgress
		c.Terminal.ShowTerminalProgress = def.ShowTerminalProgress
	case "shell-path":
		c.ShellPath = ""
	case "shell-command-prefix":
		c.ShellCommandPrefix = ""
	case "http-idle-timeout-ms":
		c.HTTPIdleTimeoutMs = def.HTTPIdleTimeoutMs
	case "show-images":
		c.ShowImages = def.ShowImages
		c.Terminal.ShowImages = def.ShowImages
	case "images.auto-resize":
		c.Images.AutoResize = def.Images.AutoResize
	case "images.block-images":
		c.Images.BlockImages = def.Images.BlockImages
	case "markdown.code-block-indent":
		c.Markdown.CodeBlockIndent = def.Markdown.CodeBlockIndent
	case "markdown.mermaid":
		c.Markdown.Mermaid = def.Markdown.Mermaid
	case "terminal.show-images":
		c.ShowImages = def.ShowImages
		c.Terminal.ShowImages = def.ShowImages
	case "terminal.image-width-cells":
		c.Terminal.ImageWidthCells = def.Terminal.ImageWidthCells
	case "terminal.clear-on-shrink":
		c.ClearOnShrink = def.ClearOnShrink
		c.Terminal.ClearOnShrink = def.ClearOnShrink
	case "terminal.show-terminal-progress":
		c.ShowTerminalProgress = def.ShowTerminalProgress
		c.Terminal.ShowTerminalProgress = def.ShowTerminalProgress
	case "terminal.hyperlinks":
		c.Terminal.Hyperlinks = ""
	case "terminal.images":
		c.Terminal.Images = ""
	case "terminal.true-color":
		c.Terminal.TrueColor = ""
	case "packages":
		c.Packages = nil
	case "skills":
		c.Skills = nil
	case "prompts":
		c.Prompts = nil
	case "themes":
		c.Themes = nil
	case "enable-skill-commands":
		c.EnableSkillCommands = def.EnableSkillCommands
	default:
		return false, nil
	}
	return true, nil
}

func ensureRetryProvider(c *Config) {
	if c.Retry.Provider == nil {
		c.Retry.Provider = &RetryProviderConfig{}
	}
}

func retryProviderValue(p *RetryProviderConfig, get func(*RetryProviderConfig) int) int {
	if p == nil {
		return 0
	}
	return get(p)
}

func clearRetryProviderField(c *Config, field string) {
	if c.Retry.Provider == nil {
		return
	}
	switch field {
	case "timeout-ms":
		c.Retry.Provider.TimeoutMs = 0
	case "max-retries":
		c.Retry.Provider.MaxRetries = 0
	case "max-retry-delay-ms":
		c.Retry.Provider.MaxRetryDelayMs = 0
	}
	if *c.Retry.Provider == (RetryProviderConfig{}) {
		c.Retry.Provider = nil
	}
}

// EOF: "pi_setup.go"
