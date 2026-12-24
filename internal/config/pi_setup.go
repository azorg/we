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
	case "defaultProvider":
		if raw != "" && strings.ContainsAny(raw, "/ \t\r\n") {
			return true, fmt.Errorf("%s is invalid", key)
		}
		c.DefaultProvider = raw
	case "defaultThinkingLevel":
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
	case "models":
		setList(&c.Models)
	case "thinkingBudgets":
		if err := setMap(&c.ThinkingBudgets); err != nil {
			return true, err
		}
		for k, v := range c.ThinkingBudgets {
			if !thinkingBudgetKeyAllowed(k) || v <= 0 {
				return true, fmt.Errorf("%s must use minimal|low|medium|high|xhigh|max with positive values", key)
			}
		}
	case "modelThinkingLevels":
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
	case "enabledModels":
		setList(&c.EnabledModels)
	case "tools.defaultTools", "defaultTools":
		list := SplitList(raw)
		if err := ValidateDefaultTools(list); err != nil {
			return true, err
		}
		c.Tools.DefaultTools = list
	case "tools.allow":
		setList(&c.Tools.Allow)
	case "tools.deny":
		setList(&c.Tools.Deny)
	case "tools.expandHome":
		if err := setBool(&c.Tools.ExpandHome); err != nil {
			return true, err
		}
	case "sessions.dir", "paths.sessionDir", "sessionDir":
		if raw == "" || strings.EqualFold(raw, "default") || raw == "-" {
			c.SessionDir = ""
		} else {
			c.SessionDir = raw
		}
	case "sessions.compaction.enabled":
		if err := setBool(&c.Compaction.Enabled); err != nil {
			return true, err
		}
	case "sessions.compaction.reserveTokens", "compaction.reserveTokens":
		if err := setInt(&c.Compaction.ReserveTokens, 0, true); err != nil {
			return true, err
		}
	case "sessions.compaction.keepRecentTokens", "compaction.keepRecentTokens":
		if err := setInt(&c.Compaction.KeepRecentTokens, 0, true); err != nil {
			return true, err
		}
	case "compaction.branchSummary":
		if err := setBool(&c.Compaction.BranchSummary); err != nil {
			return true, err
		}
	case "sessions.branchSummary.enabled", "branchSummary.enabled":
		if err := setBool(&c.Compaction.BranchSummary); err != nil {
			return true, err
		}
	case "sessions.branchSummary.reserveTokens", "branchSummary.reserveTokens":
		if err := setInt(&c.BranchSummary.ReserveTokens, 0, true); err != nil {
			return true, err
		}
	case "sessions.branchSummary.keepRecentTokens", "branchSummary.keepRecentTokens":
		if err := setInt(&c.BranchSummary.KeepRecentTokens, 0, true); err != nil {
			return true, err
		}
	case "sessions.branchSummary.skipPrompt", "branchSummary.skipPrompt":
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
	case "extensions.defaultPermissions":
		setList(&c.Extensions.DefaultPermissions)
	case "paths.extensionDir":
		c.Paths.ExtensionDir = raw
	case "paths.agentDir":
		c.Paths.AgentDir = raw
	case "retry.enabled":
		if err := setBool(&c.Retry.Enabled); err != nil {
			return true, err
		}
	case "retry.maxRetries":
		if err := setInt(&c.Retry.MaxRetries, 0, true); err != nil {
			return true, err
		}
	case "retry.baseDelayMs":
		if err := setInt(&c.Retry.BaseDelayMs, 0, true); err != nil {
			return true, err
		}
	case "retry.maxDelayMs":
		if err := setInt(&c.Retry.MaxDelayMs, 0, true); err != nil {
			return true, err
		}
	case "retry.maxAgentDelayMs":
		if err := setInt(&c.Retry.MaxAgentDelayMs, 0, true); err != nil {
			return true, err
		}
	case "retry.provider.timeoutMs":
		ensureRetryProvider(c)
		if err := setInt(&c.Retry.Provider.TimeoutMs, 0, true); err != nil {
			return true, err
		}
	case "retry.provider.maxRetries":
		ensureRetryProvider(c)
		if err := setInt(&c.Retry.Provider.MaxRetries, 0, true); err != nil {
			return true, err
		}
	case "retry.provider.maxRetryDelayMs":
		ensureRetryProvider(c)
		if err := setInt(&c.Retry.Provider.MaxRetryDelayMs, 0, true); err != nil {
			return true, err
		}
	case "timeout.requestMs":
		if err := setInt(&c.Timeout.RequestMs, 0, true); err != nil {
			return true, err
		}
	case "timeout.connectMs":
		if err := setInt(&c.Timeout.ConnectMs, 0, true); err != nil {
			return true, err
		}
	case "timeout.idleMs":
		if err := setInt(&c.Timeout.IdleMs, 0, true); err != nil {
			return true, err
		}
	case "timeout.headerMaxMs":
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
	case "steeringMode":
		if err := setEnum(&c.SteeringMode, "one-at-a-time", "all"); err != nil {
			return true, err
		}
	case "followUpMode":
		if err := setEnum(&c.FollowUpMode, "one-at-a-time", "all"); err != nil {
			return true, err
		}
	case "externalEditor":
		c.ExternalEditor = raw
	case "treeFilterMode":
		if err := setEnum(&c.TreeFilterMode, "default", "no-tools", "user-only", "labeled-only", "all"); err != nil {
			return true, err
		}
	case "fullscreenExitOutput":
		if err := setEnum(&c.FullscreenExitOutput, "transcript", "resume-hint"); err != nil {
			return true, err
		}
	case "fullscreenCopyOnSelect":
		if err := setBool(&c.FullscreenCopyOnSelect); err != nil {
			return true, err
		}
	case "fullscreenWheelScrollLines":
		v := strings.ToLower(strings.TrimSpace(raw))
		if err := validateWheelScrollLines(v); err != nil {
			return true, err
		}
		c.FullscreenWheelScrollLines = v
	case "editorPaddingX":
		n, err := ParseInt(key, raw, MinEditorPaddingX, false)
		if err != nil || n > MaxEditorPaddingX {
			return true, fmt.Errorf("%s must be %d..%d", key, MinEditorPaddingX, MaxEditorPaddingX)
		}
		c.EditorPaddingX = n
	case "outputPad":
		n, err := ParseInt(key, raw, 0, false)
		if err != nil || n > 1 {
			return true, fmt.Errorf("%s must be 0 or 1", key)
		}
		c.OutputPad = n
	case "autocompleteMaxVisible":
		n, err := ParseInt(key, raw, MinAutocompleteMaxVisible, false)
		if err != nil || n > MaxAutocompleteMaxVisible {
			return true, fmt.Errorf("%s must be %d..%d", key, MinAutocompleteMaxVisible, MaxAutocompleteMaxVisible)
		}
		c.AutocompleteMaxVisible = n
	case "showHardwareCursor":
		if err := setBool(&c.ShowHardwareCursor); err != nil {
			return true, err
		}
	case "clearOnShrink":
		if err := setBool(&c.ClearOnShrink); err != nil {
			return true, err
		}
		c.Terminal.ClearOnShrink = c.ClearOnShrink
	case "showTerminalProgress":
		if err := setBool(&c.ShowTerminalProgress); err != nil {
			return true, err
		}
		c.Terminal.ShowTerminalProgress = c.ShowTerminalProgress
	case "shellPath":
		c.ShellPath = raw
	case "shellCommandPrefix":
		c.ShellCommandPrefix = raw
	case "httpIdleTimeoutMs":
		v := strings.ToLower(strings.TrimSpace(raw))
		if err := validateHTTPIdleTimeout(v); err != nil {
			return true, err
		}
		c.HTTPIdleTimeoutMs = v
	case "showImages":
		if err := setBool(&c.ShowImages); err != nil {
			return true, err
		}
		c.Terminal.ShowImages = c.ShowImages
	case "images.autoResize":
		if err := setBool(&c.Images.AutoResize); err != nil {
			return true, err
		}
	case "images.blockImages":
		if err := setBool(&c.Images.BlockImages); err != nil {
			return true, err
		}
	case "markdown.codeBlockIndent":
		if strings.ContainsAny(raw, "\r\n") {
			return true, fmt.Errorf("%s must be a single-line string", key)
		}
		c.Markdown.CodeBlockIndent = raw
	case "markdown.mermaid":
		if err := setEnum(&c.Markdown.Mermaid, "off", "final", "streaming"); err != nil {
			return true, err
		}
	case "terminal.showImages":
		if err := setBool(&c.ShowImages); err != nil {
			return true, err
		}
		c.Terminal.ShowImages = c.ShowImages
	case "terminal.imageWidthCells":
		if err := setInt(&c.Terminal.ImageWidthCells, 0, false); err != nil {
			return true, err
		}
	case "terminal.clearOnShrink":
		if err := setBool(&c.ClearOnShrink); err != nil {
			return true, err
		}
		c.Terminal.ClearOnShrink = c.ClearOnShrink
	case "terminal.showTerminalProgress":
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
	case "terminal.trueColor":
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
	case "enableSkillCommands":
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
	case "defaultProvider":
		return cfg.DefaultProvider, true
	case "defaultThinkingLevel":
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
	case "models":
		return listStr(cfg.Models), true
	case "thinkingBudgets":
		return FormatIntMap(cfg.ThinkingBudgets), true
	case "modelThinkingLevels":
		return formatStringMap(cfg.ModelThinkingLevels), true
	case "enabledModels":
		return listStr(cfg.EnabledModels), true
	case "tools.defaultTools", "defaultTools":
		return listStr(cfg.Tools.DefaultTools), true
	case "tools.allow":
		return listStr(cfg.Tools.Allow), true
	case "tools.deny":
		return listStr(cfg.Tools.Deny), true
	case "tools.expandHome":
		return boolStr(cfg.Tools.ExpandHome), true
	case "sessions.dir", "paths.sessionDir", "sessionDir":
		if strings.TrimSpace(cfg.SessionDir) == "" {
			return "default", true
		}
		return cfg.SessionDir, true
	case "sessions.compaction.enabled":
		return boolStr(cfg.Compaction.Enabled), true
	case "sessions.compaction.reserveTokens", "compaction.reserveTokens":
		return intStr(cfg.Compaction.ReserveTokens), true
	case "sessions.compaction.keepRecentTokens", "compaction.keepRecentTokens":
		return intStr(cfg.Compaction.KeepRecentTokens), true
	case "compaction.branchSummary":
		return boolStr(cfg.Compaction.BranchSummary), true
	case "sessions.branchSummary.enabled", "branchSummary.enabled":
		return boolStr(cfg.Compaction.BranchSummary), true
	case "sessions.branchSummary.reserveTokens", "branchSummary.reserveTokens":
		return intStr(cfg.BranchSummary.ReserveTokens), true
	case "sessions.branchSummary.keepRecentTokens", "branchSummary.keepRecentTokens":
		return intStr(cfg.BranchSummary.KeepRecentTokens), true
	case "sessions.branchSummary.skipPrompt", "branchSummary.skipPrompt":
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
	case "extensions.defaultPermissions":
		return listStr(cfg.Extensions.DefaultPermissions), true
	case "paths.extensionDir":
		return cfg.Paths.ExtensionDir, true
	case "paths.agentDir":
		return cfg.Paths.AgentDir, true
	case "retry.enabled":
		return boolStr(cfg.Retry.Enabled), true
	case "retry.maxRetries":
		return intStr(cfg.Retry.MaxRetries), true
	case "retry.baseDelayMs":
		return intStr(cfg.Retry.BaseDelayMs), true
	case "retry.maxDelayMs":
		return intStr(cfg.Retry.MaxDelayMs), true
	case "retry.maxAgentDelayMs":
		return intStr(cfg.Retry.MaxAgentDelayMs), true
	case "retry.provider.timeoutMs":
		return intStr(retryProviderValue(cfg.Retry.Provider, func(p *RetryProviderConfig) int { return p.TimeoutMs })), true
	case "retry.provider.maxRetries":
		return intStr(retryProviderValue(cfg.Retry.Provider, func(p *RetryProviderConfig) int { return p.MaxRetries })), true
	case "retry.provider.maxRetryDelayMs":
		return intStr(retryProviderValue(cfg.Retry.Provider, func(p *RetryProviderConfig) int { return p.MaxRetryDelayMs })), true
	case "timeout.requestMs":
		return intStr(cfg.Timeout.RequestMs), true
	case "timeout.connectMs":
		return intStr(cfg.Timeout.ConnectMs), true
	case "timeout.idleMs":
		return intStr(cfg.Timeout.IdleMs), true
	case "timeout.headerMaxMs":
		return intStr(cfg.Timeout.HeaderMaxMs), true
	case "offline":
		return boolStr(cfg.Offline), true
	case "telemetry":
		return boolStr(cfg.Telemetry), true
	case "steeringMode":
		return cfg.SteeringMode, true
	case "followUpMode":
		return cfg.FollowUpMode, true
	case "externalEditor":
		return cfg.ExternalEditor, true
	case "treeFilterMode":
		return cfg.TreeFilterMode, true
	case "fullscreenExitOutput":
		return cfg.FullscreenExitOutput, true
	case "fullscreenCopyOnSelect":
		return boolStr(cfg.FullscreenCopyOnSelect), true
	case "fullscreenWheelScrollLines":
		return cfg.FullscreenWheelScrollLines, true
	case "editorPaddingX":
		return intStr(cfg.EditorPaddingX), true
	case "outputPad":
		return intStr(cfg.OutputPad), true
	case "autocompleteMaxVisible":
		return intStr(cfg.AutocompleteMaxVisible), true
	case "showHardwareCursor":
		return boolStr(cfg.ShowHardwareCursor), true
	case "clearOnShrink":
		return boolStr(cfg.ClearOnShrink), true
	case "showTerminalProgress":
		return boolStr(cfg.ShowTerminalProgress), true
	case "shellPath":
		return cfg.ShellPath, true
	case "shellCommandPrefix":
		return cfg.ShellCommandPrefix, true
	case "httpIdleTimeoutMs":
		return cfg.HTTPIdleTimeoutMs, true
	case "showImages":
		return boolStr(cfg.ShowImages), true
	case "images.autoResize":
		return boolStr(cfg.Images.AutoResize), true
	case "images.blockImages":
		return boolStr(cfg.Images.BlockImages), true
	case "markdown.codeBlockIndent":
		return cfg.Markdown.CodeBlockIndent, true
	case "markdown.mermaid":
		return cfg.Markdown.Mermaid, true
	case "terminal.showImages":
		return boolStr(cfg.ShowImages), true
	case "terminal.imageWidthCells":
		return intStr(cfg.Terminal.ImageWidthCells), true
	case "terminal.clearOnShrink":
		return boolStr(cfg.ClearOnShrink), true
	case "terminal.showTerminalProgress":
		return boolStr(cfg.ShowTerminalProgress), true
	case "terminal.hyperlinks":
		return cfg.Terminal.Hyperlinks, true
	case "terminal.images":
		return cfg.Terminal.Images, true
	case "terminal.trueColor":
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
	case "enableSkillCommands":
		return boolStr(cfg.EnableSkillCommands), true
	default:
		return "", false
	}
}

func unsetExtendedSetupKey(c *Config, key string) (bool, error) {
	def := Default()
	switch key {
	case "defaultProvider":
		c.DefaultProvider = ""
	case "defaultThinkingLevel":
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
	case "models":
		c.Models = nil
	case "thinkingBudgets":
		c.ThinkingBudgets = nil
	case "modelThinkingLevels":
		c.ModelThinkingLevels = nil
	case "enabledModels":
		c.EnabledModels = nil
	case "tools.defaultTools", "defaultTools":
		c.Tools.DefaultTools = nil
	case "tools.allow":
		c.Tools.Allow = nil
	case "tools.deny":
		c.Tools.Deny = nil
	case "tools.expandHome":
		c.Tools.ExpandHome = def.Tools.ExpandHome
	case "sessions.dir", "paths.sessionDir", "sessionDir":
		c.SessionDir = ""
	case "sessions.compaction.enabled":
		c.Compaction.Enabled = def.Compaction.Enabled
	case "sessions.compaction.reserveTokens", "compaction.reserveTokens":
		c.Compaction.ReserveTokens = def.Compaction.ReserveTokens
	case "sessions.compaction.keepRecentTokens", "compaction.keepRecentTokens":
		c.Compaction.KeepRecentTokens = def.Compaction.KeepRecentTokens
	case "compaction.branchSummary":
		c.Compaction.BranchSummary = def.Compaction.BranchSummary
	case "sessions.branchSummary.enabled", "branchSummary.enabled":
		c.Compaction.BranchSummary = def.Compaction.BranchSummary
		c.BranchSummary.Enabled = nil
	case "sessions.branchSummary.reserveTokens", "branchSummary.reserveTokens":
		c.BranchSummary.ReserveTokens = def.BranchSummary.ReserveTokens
	case "sessions.branchSummary.keepRecentTokens", "branchSummary.keepRecentTokens":
		c.BranchSummary.KeepRecentTokens = def.BranchSummary.KeepRecentTokens
	case "sessions.branchSummary.skipPrompt", "branchSummary.skipPrompt":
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
	case "extensions.defaultPermissions":
		c.Extensions.DefaultPermissions = nil
	case "paths.extensionDir":
		c.Paths.ExtensionDir = ""
	case "paths.agentDir":
		c.Paths.AgentDir = ""
	case "retry.enabled":
		c.Retry.Enabled = def.Retry.Enabled
	case "retry.maxRetries":
		c.Retry.MaxRetries = def.Retry.MaxRetries
	case "retry.baseDelayMs":
		c.Retry.BaseDelayMs = def.Retry.BaseDelayMs
	case "retry.maxDelayMs":
		c.Retry.MaxDelayMs = def.Retry.MaxDelayMs
	case "retry.maxAgentDelayMs":
		c.Retry.MaxAgentDelayMs = def.Retry.MaxAgentDelayMs
	case "retry.provider.timeoutMs":
		clearRetryProviderField(c, "timeoutMs")
	case "retry.provider.maxRetries":
		clearRetryProviderField(c, "maxRetries")
	case "retry.provider.maxRetryDelayMs":
		clearRetryProviderField(c, "maxRetryDelayMs")
	case "timeout.requestMs":
		c.Timeout.RequestMs = def.Timeout.RequestMs
	case "timeout.connectMs":
		c.Timeout.ConnectMs = def.Timeout.ConnectMs
	case "timeout.idleMs":
		c.Timeout.IdleMs = def.Timeout.IdleMs
	case "timeout.headerMaxMs":
		c.Timeout.HeaderMaxMs = def.Timeout.HeaderMaxMs
	case "offline":
		c.Offline = def.Offline
	case "telemetry":
		c.Telemetry = false
	case "steeringMode":
		c.SteeringMode = def.SteeringMode
	case "followUpMode":
		c.FollowUpMode = def.FollowUpMode
	case "externalEditor":
		c.ExternalEditor = ""
	case "treeFilterMode":
		c.TreeFilterMode = def.TreeFilterMode
	case "fullscreenExitOutput":
		c.FullscreenExitOutput = def.FullscreenExitOutput
	case "fullscreenCopyOnSelect":
		c.FullscreenCopyOnSelect = def.FullscreenCopyOnSelect
	case "fullscreenWheelScrollLines":
		c.FullscreenWheelScrollLines = def.FullscreenWheelScrollLines
	case "editorPaddingX":
		c.EditorPaddingX = def.EditorPaddingX
	case "outputPad":
		c.OutputPad = def.OutputPad
	case "autocompleteMaxVisible":
		c.AutocompleteMaxVisible = def.AutocompleteMaxVisible
	case "showHardwareCursor":
		c.ShowHardwareCursor = def.ShowHardwareCursor
	case "clearOnShrink":
		c.ClearOnShrink = def.ClearOnShrink
		c.Terminal.ClearOnShrink = def.ClearOnShrink
	case "showTerminalProgress":
		c.ShowTerminalProgress = def.ShowTerminalProgress
		c.Terminal.ShowTerminalProgress = def.ShowTerminalProgress
	case "shellPath":
		c.ShellPath = ""
	case "shellCommandPrefix":
		c.ShellCommandPrefix = ""
	case "httpIdleTimeoutMs":
		c.HTTPIdleTimeoutMs = def.HTTPIdleTimeoutMs
	case "showImages":
		c.ShowImages = def.ShowImages
		c.Terminal.ShowImages = def.ShowImages
	case "images.autoResize":
		c.Images.AutoResize = def.Images.AutoResize
	case "images.blockImages":
		c.Images.BlockImages = def.Images.BlockImages
	case "markdown.codeBlockIndent":
		c.Markdown.CodeBlockIndent = def.Markdown.CodeBlockIndent
	case "markdown.mermaid":
		c.Markdown.Mermaid = def.Markdown.Mermaid
	case "terminal.showImages":
		c.ShowImages = def.ShowImages
		c.Terminal.ShowImages = def.ShowImages
	case "terminal.imageWidthCells":
		c.Terminal.ImageWidthCells = def.Terminal.ImageWidthCells
	case "terminal.clearOnShrink":
		c.ClearOnShrink = def.ClearOnShrink
		c.Terminal.ClearOnShrink = def.ClearOnShrink
	case "terminal.showTerminalProgress":
		c.ShowTerminalProgress = def.ShowTerminalProgress
		c.Terminal.ShowTerminalProgress = def.ShowTerminalProgress
	case "terminal.hyperlinks":
		c.Terminal.Hyperlinks = ""
	case "terminal.images":
		c.Terminal.Images = ""
	case "terminal.trueColor":
		c.Terminal.TrueColor = ""
	case "packages":
		c.Packages = nil
	case "skills":
		c.Skills = nil
	case "prompts":
		c.Prompts = nil
	case "themes":
		c.Themes = nil
	case "enableSkillCommands":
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
	case "timeoutMs":
		c.Retry.Provider.TimeoutMs = 0
	case "maxRetries":
		c.Retry.Provider.MaxRetries = 0
	case "maxRetryDelayMs":
		c.Retry.Provider.MaxRetryDelayMs = 0
	}
	if *c.Retry.Provider == (RetryProviderConfig{}) {
		c.Retry.Provider = nil
	}
}

// EOF: "pi_setup.go"
