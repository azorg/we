// File: "pi_config.go"

package config

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/azorg/we/internal/llm"
)

// ToolsConfig configures the default tool selection and allow/deny adjustments.
type ToolsConfig struct {
	// DefaultTools selects the tools enabled at startup using pi-compatible
	// rules: plain names replace the built-in selection; +name and -name
	// entries add or remove tools and cannot be mixed with plain names.
	DefaultTools []string `yaml:"default-tools,omitempty" json:"default-tools,omitempty"`

	// Allow adds tool names or glob patterns to the default selection.
	Allow []string `yaml:"allow,omitempty" json:"allow,omitempty"`

	// Deny removes tool names or glob patterns from the default selection.
	Deny []string `yaml:"deny,omitempty" json:"deny,omitempty"`

	// ExpandHome expands a leading ~ in file tool paths to the user's home
	// directory (default true); false treats ~ as a literal workspace path.
	ExpandHome bool `yaml:"expand-home" json:"expand-home"`
}

// SessionsConfig groups session-related aliases compatible with pi settings.
type SessionsConfig struct {
	// Dir overrides the session storage directory (alias of session-dir).
	Dir string `yaml:"dir,omitempty" json:"dir,omitempty"`

	// Compaction configures nested session compaction settings (alias of compaction.*).
	Compaction *SessionsCompactionConfig `yaml:"compaction,omitempty" json:"compaction,omitempty"`

	// BranchSummary configures branch summarization (alias of branch-summary.*).
	BranchSummary *BranchSummaryConfig `yaml:"branch-summary,omitempty" json:"branch-summary,omitempty"`
}

// SessionsCompactionConfig holds pi-compatible nested compaction thresholds.
type SessionsCompactionConfig struct {
	// Enabled enables automatic context compaction.
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`

	// ReserveTokens is the context window reserve kept for the response.
	ReserveTokens *int `yaml:"reserve-tokens,omitempty" json:"reserve-tokens,omitempty"`

	// KeepRecentTokens is the approximate recent-message token budget kept verbatim.
	KeepRecentTokens *int `yaml:"keep-recent-tokens,omitempty" json:"keep-recent-tokens,omitempty"`
}

// BranchSummaryConfig configures branch summarization behavior.
type BranchSummaryConfig struct {
	// Enabled includes a branch summary when forking a session.
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`

	// ReserveTokens reserves tokens for the branch summary prompt and response.
	ReserveTokens int `yaml:"reserve-tokens" json:"reserve-tokens"`

	// KeepRecentTokens keeps a recent-token budget for branch summaries.
	KeepRecentTokens int `yaml:"keep-recent-tokens" json:"keep-recent-tokens"`

	// SkipPrompt skips the interactive branch summary confirmation prompt.
	SkipPrompt bool `yaml:"skip-prompt" json:"skip-prompt"`
}

// ExtensionsConfig controls extension discovery sources and default policy.
type ExtensionsConfig struct {
	// Dir overrides the extension discovery catalog directory.
	Dir string `yaml:"dir" json:"dir"`

	// Paths lists additional local extension files or directories.
	Paths []string `yaml:"paths,omitempty" json:"paths,omitempty"`

	// Sources lists package or catalog sources used for extension discovery.
	Sources []string `yaml:"sources,omitempty" json:"sources,omitempty"`

	// Catalogs lists extension catalog locations.
	Catalogs []string `yaml:"catalogs,omitempty" json:"catalogs,omitempty"`

	// Enabled lists explicitly enabled extension names.
	Enabled []string `yaml:"enabled,omitempty" json:"enabled,omitempty"`

	// Disabled lists explicitly disabled extension names.
	Disabled []string `yaml:"disabled,omitempty" json:"disabled,omitempty"`

	// DefaultPermissions lists default capability names granted to extensions.
	DefaultPermissions []string `yaml:"default-permissions,omitempty" json:"default-permissions,omitempty"`
}

// PathsConfig overrides we data directories using pi-compatible names.
type PathsConfig struct {
	// SessionDir overrides the session storage directory (alias of session-dir).
	SessionDir string `yaml:"session-dir,omitempty" json:"session-dir,omitempty"`

	// ExtensionDir overrides the extension discovery directory.
	ExtensionDir string `yaml:"extension-dir" json:"extension-dir"`

	// AgentDir overrides the user agent directory.
	AgentDir string `yaml:"agent-dir" json:"agent-dir"`
}

// RetryConfig controls provider transient retry and usage-limit waits.
type RetryConfig struct {
	// Enabled toggles automatic provider retries.
	Enabled bool `yaml:"enabled" json:"enabled"`

	// MaxRetries is the number of additional provider attempts.
	MaxRetries int `yaml:"max-retries" json:"max-retries"`

	// BaseDelayMs is the first exponential-backoff delay in milliseconds.
	BaseDelayMs int `yaml:"base-delay-ms" json:"base-delay-ms"`

	// MaxDelayMs is an optional upper bound for retry delays in milliseconds.
	MaxDelayMs int `yaml:"max-delay-ms" json:"max-delay-ms"`

	// MaxAgentDelayMs bounds agent-level usage-limit waits in milliseconds.
	MaxAgentDelayMs int `yaml:"max-agent-delay-ms" json:"max-agent-delay-ms"`

	// Provider groups provider SDK timeout and retry settings.
	Provider *RetryProviderConfig `yaml:"provider,omitempty" json:"provider,omitempty"`
}

// RetryProviderConfig groups provider SDK retry and timeout settings.
type RetryProviderConfig struct {
	// TimeoutMs is the provider request timeout in milliseconds (0: default).
	TimeoutMs int `yaml:"timeout-ms" json:"timeout-ms"`

	// MaxRetries is the provider SDK retry count (0: default).
	MaxRetries int `yaml:"max-retries" json:"max-retries"`

	// MaxRetryDelayMs is the maximum server-requested retry delay in milliseconds.
	MaxRetryDelayMs int `yaml:"max-retry-delay-ms" json:"max-retry-delay-ms"`
}

// TimeoutConfig configures provider and tool timeout budgets.
type TimeoutConfig struct {
	// RequestMs overrides the provider request timeout in milliseconds (0: default).
	RequestMs int `yaml:"request-ms" json:"request-ms"`

	// ConnectMs sets a connection timeout in milliseconds (0: default).
	ConnectMs int `yaml:"connect-ms" json:"connect-ms"`

	// IdleMs sets an HTTP idle timeout in milliseconds (0: default).
	IdleMs int `yaml:"idle-ms" json:"idle-ms"`

	// HeaderMaxMs caps streaming response-header timeout escalation in milliseconds (0: default 300000).
	HeaderMaxMs int `yaml:"header-max-ms" json:"header-max-ms"`
}

// ImagesConfig controls image attachment handling.
type ImagesConfig struct {
	// AutoResize resizes large images for model compatibility (default true).
	AutoResize bool `yaml:"auto-resize" json:"auto-resize"`

	// BlockImages prevents images from being sent to LLM providers (default false).
	BlockImages bool `yaml:"block-images" json:"block-images"`
}

// MarkdownConfig controls markdown rendering behavior.
type MarkdownConfig struct {
	// CodeBlockIndent is the indentation prefix for rendered code blocks (default two spaces).
	CodeBlockIndent string `yaml:"code-block-indent" json:"code-block-indent"`

	// Mermaid selects Mermaid rendering mode: off, final or streaming.
	Mermaid string `yaml:"mermaid" json:"mermaid"`
}

// TerminalConfig controls terminal rendering and capability settings.
type TerminalConfig struct {
	// ShowImages shows images when the terminal supports them (default true).
	ShowImages bool `yaml:"show-images" json:"show-images"`

	// ImageWidthCells is the maximum inline image width in terminal cells
	// (0 uses the available transcript width; small images are not upscaled; default 0).
	ImageWidthCells int `yaml:"image-width-cells" json:"image-width-cells"`

	// ClearOnShrink clears empty terminal rows when content shrinks (default false).
	ClearOnShrink bool `yaml:"clear-on-shrink" json:"clear-on-shrink"`

	// ShowTerminalProgress shows OSC 9;4 terminal progress indicators (default false).
	ShowTerminalProgress bool `yaml:"show-terminal-progress" json:"show-terminal-progress"`

	// Hyperlinks enables OSC 8 hyperlinks: auto, true or false.
	Hyperlinks string `yaml:"hyperlinks" json:"hyperlinks"`

	// Images selects the image protocol: auto, kitty, iterm2 or false.
	Images string `yaml:"images" json:"images"`

	// TrueColor enables true-color output: auto, true or false.
	TrueColor string `yaml:"true-color" json:"true-color"`
}

// PackageConfig describes one configured package source and optional filters.
type PackageConfig struct {
	// Source is the package source (npm, git or local path).
	Source string `yaml:"source" json:"source"`

	// Autoload controls whether package resources load automatically.
	Autoload *bool `yaml:"autoload" json:"autoload"`

	// Extensions filters or selects extension resources from the package.
	Extensions []string `yaml:"extensions" json:"extensions"`

	// Skills filters or selects skill resources from the package.
	Skills []string `yaml:"skills" json:"skills"`

	// Prompts filters or selects prompt resources from the package.
	Prompts []string `yaml:"prompts" json:"prompts"`

	// Themes filters or selects theme resources from the package.
	Themes []string `yaml:"themes" json:"themes"`
}

// ValidateDefaultTools validates pi-compatible default-tools entries.
func ValidateDefaultTools(entries []string) error {
	hasPlain := false
	hasModifier := false
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			return errors.New("config: default-tools entries must be non-empty")
		}
		if strings.ContainsAny(entry, " \t\r\n") {
			return fmt.Errorf("config: default-tools entry %q must not contain whitespace", entry)
		}
		if strings.HasPrefix(entry, "+") || strings.HasPrefix(entry, "-") {
			name := strings.TrimSpace(entry[1:])
			if name == "" {
				return fmt.Errorf("config: default-tools modifier %q is missing a tool name", entry)
			}
			if strings.ContainsAny(name, "*?[") {
				return fmt.Errorf("config: default-tools modifier %q must use an exact tool name, not a pattern", entry)
			}
			hasModifier = true
			continue
		}
		hasPlain = true
	}
	if hasPlain && hasModifier {
		return errors.New("config: default-tools cannot mix plain tool names with +name/-name entries")
	}
	return nil
}

// MergeDefaultTools combines a base default-tools selection with CLI overrides
// using pi-compatible merge rules: plain overrides replace the base, while
// +name/-name overrides adjust the inherited base selection.
func MergeDefaultTools(base, overrides []string) []string {
	if len(overrides) == 0 {
		return append([]string(nil), base...)
	}
	allModifiers := true
	for _, raw := range overrides {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if !strings.HasPrefix(entry, "+") && !strings.HasPrefix(entry, "-") {
			allModifiers = false
			break
		}
	}
	if len(base) == 0 || !allModifiers {
		return append([]string(nil), overrides...)
	}
	out := append([]string(nil), base...)
	out = append(out, overrides...)
	return out
}

// ToolSelectionSpecs returns the combined tool selection specifications from
// tools.default-tools, tools.allow and tools.deny.
func (c Config) ToolSelectionSpecs() ([]string, error) {
	if err := ValidateDefaultTools(c.Tools.DefaultTools); err != nil {
		return nil, err
	}
	out := append([]string(nil), c.Tools.DefaultTools...)
	for _, raw := range c.Tools.Allow {
		name := strings.TrimSpace(raw)
		if name == "" {
			return nil, errors.New("config: tools.allow entries must be non-empty")
		}
		out = append(out, "+"+strings.TrimLeft(name, "+"))
	}
	for _, raw := range c.Tools.Deny {
		name := strings.TrimSpace(raw)
		if name == "" {
			return nil, errors.New("config: tools.deny entries must be non-empty")
		}
		out = append(out, "-"+strings.TrimLeft(name, "-"))
	}
	return out, nil
}

// EffectiveSessionDir returns the effective configured session directory with
// precedence config.session-dir > sessions.dir > paths.session-dir > empty.
func (c Config) EffectiveSessionDir() string {
	for _, candidate := range []string{c.SessionDir, c.Sessions.Dir, c.Paths.SessionDir} {
		if dir := strings.TrimSpace(candidate); dir != "" {
			return dir
		}
	}
	return ""
}

// EffectiveModelPatterns returns the configured model cycling patterns.
func (c Config) EffectiveModelPatterns() []string {
	var out []string
	seen := map[string]bool{}
	add := func(values []string) {
		for _, raw := range values {
			for _, part := range ParseModelPatterns(raw) {
				if !seen[part] {
					seen[part] = true
					out = append(out, part)
				}
			}
		}
	}
	add(c.EnabledModels)
	add(c.Models)
	return out
}

// EffectiveDefaultThinkingLevel returns the configured default or per-model
// thinking level for provider/model, normalized to a canonical value.
func (c Config) EffectiveDefaultThinkingLevel(provider, model string) string {
	key := strings.TrimSpace(provider) + "/" + strings.TrimSpace(model)
	if key != "/" && len(c.ModelThinkingLevels) > 0 {
		for k, v := range c.ModelThinkingLevels {
			if strings.EqualFold(strings.TrimSpace(k), key) {
				if level := llm.NormalizeThinking(v); level != "" {
					return level
				}
			}
		}
	}
	return llm.NormalizeThinking(c.DefaultThinkingLevel)
}

// RetryClientPolicy returns the configured provider retry policy.
func (c Config) RetryClientPolicy() (enabled bool, maxRetries int, baseDelay time.Duration) {
	if !c.Retry.Enabled {
		return false, -1, 0
	}
	maxRetries = c.Retry.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	baseDelay = time.Duration(c.Retry.BaseDelayMs) * time.Millisecond
	if baseDelay <= 0 {
		baseDelay = llm.DefaultRetryBaseDelay
	}
	return true, maxRetries, baseDelay
}

// validateExtended validates pi-compatible configuration fields.
func (c Config) validateExtended() error {
	if err := ValidateDefaultTools(c.Tools.DefaultTools); err != nil {
		return err
	}
	for _, raw := range c.Tools.Allow {
		if strings.TrimSpace(raw) == "" {
			return errors.New("config: tools.allow entries must be non-empty")
		}
	}
	for _, raw := range c.Tools.Deny {
		if strings.TrimSpace(raw) == "" {
			return errors.New("config: tools.deny entries must be non-empty")
		}
	}
	if v := strings.TrimSpace(c.DefaultProvider); v != "" && strings.ContainsAny(v, "/ \t\r\n") {
		return fmt.Errorf("config: invalid default-provider %q", c.DefaultProvider)
	}
	if v := strings.TrimSpace(c.DefaultThinkingLevel); v != "" && llm.NormalizeThinking(v) == "" {
		return fmt.Errorf("config: invalid default-thinking-level %q (off|minimal|low|medium|high|xhigh|max)", c.DefaultThinkingLevel)
	}
	for pattern, level := range c.ThinkingBudgets {
		if !thinkingBudgetKeyAllowed(pattern) {
			return fmt.Errorf("config: invalid thinking-budgets key %q (minimal|low|medium|high|xhigh|max)", pattern)
		}
		if level <= 0 {
			return fmt.Errorf("config: thinking-budgets.%s must be positive", pattern)
		}
	}
	for ref, level := range c.ModelThinkingLevels {
		if !validModelThinkingRef(ref) {
			return fmt.Errorf("config: invalid model-thinking-levels key %q (want provider/model)", ref)
		}
		if llm.NormalizeThinking(level) == "" {
			return fmt.Errorf("config: invalid model-thinking-levels value %q for %s", level, ref)
		}
	}
	for _, raw := range append(append([]string(nil), c.Models...), c.EnabledModels...) {
		if strings.TrimSpace(raw) == "" {
			return errors.New("config: models/enabled-models entries must be non-empty")
		}
	}
	if c.Sessions.Compaction != nil {
		if c.Sessions.Compaction.ReserveTokens != nil && *c.Sessions.Compaction.ReserveTokens < 0 {
			return errors.New("config: compaction.reserve-tokens must be non-negative")
		}
		if c.Sessions.Compaction.KeepRecentTokens != nil && *c.Sessions.Compaction.KeepRecentTokens < 0 {
			return errors.New("config: compaction.keep-recent-tokens must be non-negative")
		}
	}
	if c.Sessions.BranchSummary != nil {
		if err := validateBranchSummary(*c.Sessions.BranchSummary); err != nil {
			return err
		}
	}
	if err := validateBranchSummary(c.BranchSummary); err != nil {
		return err
	}
	if c.Telemetry {
		return errors.New("config: telemetry must remain disabled (telemetry is not supported)")
	}
	if err := validateEnum("steering-mode", c.SteeringMode, "one-at-a-time", "all"); err != nil {
		return err
	}
	if err := validateEnum("follow-up-mode", c.FollowUpMode, "one-at-a-time", "all"); err != nil {
		return err
	}
	if err := validateEnum("tree-filter-mode", c.TreeFilterMode, "default", "no-tools", "user-only", "labeled-only", "all"); err != nil {
		return err
	}
	if err := validateEnum("fullscreen-exit-output", c.FullscreenExitOutput, "transcript", "resume-hint"); err != nil {
		return err
	}
	if err := validateWheelScrollLines(c.FullscreenWheelScrollLines); err != nil {
		return err
	}
	if c.EditorPaddingX < MinEditorPaddingX || c.EditorPaddingX > MaxEditorPaddingX {
		return fmt.Errorf("config: invalid editor-padding-x %d (want %d..%d)", c.EditorPaddingX, MinEditorPaddingX, MaxEditorPaddingX)
	}
	if c.OutputPad != 0 && c.OutputPad != 1 {
		return fmt.Errorf("config: invalid output-pad %d (want 0 or 1)", c.OutputPad)
	}
	if c.AutocompleteMaxVisible < MinAutocompleteMaxVisible || c.AutocompleteMaxVisible > MaxAutocompleteMaxVisible {
		return fmt.Errorf("config: invalid autocomplete-max-visible %d (want %d..%d)", c.AutocompleteMaxVisible, MinAutocompleteMaxVisible, MaxAutocompleteMaxVisible)
	}
	if err := validateHTTPIdleTimeout(c.HTTPIdleTimeoutMs); err != nil {
		return err
	}
	if err := validateEnum("terminal.hyperlinks", c.Terminal.Hyperlinks, "", "auto", "true", "false"); err != nil {
		return err
	}
	if err := validateEnum("terminal.images", c.Terminal.Images, "", "auto", "kitty", "iterm2", "false"); err != nil {
		return err
	}
	if err := validateEnum("terminal.true-color", c.Terminal.TrueColor, "", "auto", "true", "false"); err != nil {
		return err
	}
	if c.Terminal.ImageWidthCells < 0 {
		return fmt.Errorf("config: invalid terminal.image-width-cells %d (must be non-negative)", c.Terminal.ImageWidthCells)
	}
	if err := validateEnum("markdown.mermaid", c.Markdown.Mermaid, "off", "final", "streaming"); err != nil {
		return err
	}
	if strings.ContainsAny(c.Markdown.CodeBlockIndent, "\r\n") {
		return errors.New("config: markdown.code-block-indent must be a single-line string")
	}
	if err := validatePaths(c.Paths); err != nil {
		return err
	}
	if err := validateExtensions(c.Extensions); err != nil {
		return err
	}
	if err := validateRetry(c.Retry); err != nil {
		return err
	}
	if c.Timeout.RequestMs < 0 || c.Timeout.ConnectMs < 0 || c.Timeout.IdleMs < 0 || c.Timeout.HeaderMaxMs < 0 {
		return errors.New("config: timeout values must be non-negative")
	}
	for _, pkg := range c.Packages {
		if strings.TrimSpace(pkg.Source) == "" {
			return errors.New("config: packages entries require a non-empty source")
		}
	}
	for _, raw := range append(append(append([]string(nil), c.Extensions.Paths...), c.Extensions.Sources...), c.Extensions.Catalogs...) {
		if strings.TrimSpace(raw) == "" {
			return errors.New("config: extensions paths/sources/catalogs entries must be non-empty")
		}
	}
	for _, raw := range append(append([]string(nil), c.Skills...), append(append([]string(nil), c.Prompts...), c.Themes...)...) {
		if strings.TrimSpace(raw) == "" {
			return errors.New("config: skills/prompts/themes entries must be non-empty")
		}
	}
	if err := validateOutput(c.Output); err != nil {
		return err
	}
	return nil
}

// validateOutput validates output.* policy values fail-closed.
func validateOutput(o OutputConfig) error {
	if err := validateEnum("output.level", o.Level, "quiet", "normal", "verbose", "debug"); err != nil {
		return err
	}
	if err := validateEnum("output.thinking", o.Thinking, "inherit", "hidden", "head", "full"); err != nil {
		return err
	}
	if err := validateEnum("output.tools", o.Tools, "inherit", "hidden", "head", "full"); err != nil {
		return err
	}
	if err := validateEnum("output.timings", o.Timings, "off", "steps", "steps+tools", "full"); err != nil {
		return err
	}
	if o.PreviewLines < MinOutputLines || o.PreviewLines > MaxOutputLines {
		return fmt.Errorf("config: invalid output.preview-lines %d (want %d..%d)", o.PreviewLines, MinOutputLines, MaxOutputLines)
	}
	if o.ThinkingLines < MinOutputLines || o.ThinkingLines > MaxOutputLines {
		return fmt.Errorf("config: invalid output.thinking-lines %d (want %d..%d)", o.ThinkingLines, MinOutputLines, MaxOutputLines)
	}
	return nil
}

// EffectiveThinkingMode returns the effective reasoning visibility taking the
// legacy hide-thinking-block key into account (explicit output.thinking wins).
func (c Config) EffectiveThinkingMode() string {
	mode := strings.ToLower(strings.TrimSpace(c.Output.Thinking))
	switch mode {
	case "hidden", "head", "full":
		return mode
	}
	if c.HideThinkingBlock {
		return "hidden"
	}
	return strings.ToLower(strings.TrimSpace(c.Output.Level))
}

// EffectiveToolsMode returns the effective tool visibility override.
func (c Config) EffectiveToolsMode() string {
	mode := strings.ToLower(strings.TrimSpace(c.Output.Tools))
	if mode == "" {
		return "inherit"
	}
	return mode
}

func validateBranchSummary(b BranchSummaryConfig) error {
	if b.ReserveTokens < 0 {
		return errors.New("config: branch-summary.reserve-tokens must be non-negative")
	}
	if b.KeepRecentTokens < 0 {
		return errors.New("config: branch-summary.keep-recent-tokens must be non-negative")
	}
	return nil
}

func validateEnum(key, value string, allowed ...string) error {
	v := strings.ToLower(strings.TrimSpace(value))
	for _, a := range allowed {
		if v == a {
			return nil
		}
	}
	list := make([]string, 0, len(allowed))
	for _, a := range allowed {
		if a != "" {
			list = append(list, a)
		}
	}
	return fmt.Errorf("config: invalid %s %q (want %s)", key, value, strings.Join(list, "|"))
}

func validateWheelScrollLines(raw string) error {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" || v == "auto" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > MaxFullscreenWheelScrollLines {
		return fmt.Errorf("config: invalid fullscreen-wheel-scroll-lines %q (auto or %d..%d)", raw, 1, MaxFullscreenWheelScrollLines)
	}
	return nil
}

func validateHTTPIdleTimeout(raw string) error {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" || v == "disabled" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fmt.Errorf("config: invalid http-idle-timeout-ms %q (disabled or non-negative milliseconds)", raw)
	}
	return nil
}

func validatePaths(p PathsConfig) error {
	for name, raw := range map[string]string{
		"paths.session-dir":   p.SessionDir,
		"paths.extension-dir": p.ExtensionDir,
		"paths.agent-dir":     p.AgentDir,
	} {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if v != raw || strings.ContainsAny(v, "\x00\r\n") {
			return fmt.Errorf("config: invalid %s %q", name, raw)
		}
	}
	return nil
}

func validateExtensions(e ExtensionsConfig) error {
	if v := strings.TrimSpace(e.Dir); v != "" && v != e.Dir {
		return fmt.Errorf("config: invalid extensions.dir %q", e.Dir)
	}
	for name, values := range map[string][]string{
		"extensions.paths":               e.Paths,
		"extensions.sources":             e.Sources,
		"extensions.catalogs":            e.Catalogs,
		"extensions.enabled":             e.Enabled,
		"extensions.disabled":            e.Disabled,
		"extensions.default-permissions": e.DefaultPermissions,
	} {
		for _, raw := range values {
			if strings.TrimSpace(raw) == "" {
				return fmt.Errorf("config: %s entries must be non-empty", name)
			}
		}
	}
	return nil
}

func validateRetry(r RetryConfig) error {
	if r.MaxRetries < 0 || r.BaseDelayMs < 0 || r.MaxDelayMs < 0 || r.MaxAgentDelayMs < 0 {
		return errors.New("config: retry values must be non-negative")
	}
	if r.Provider != nil {
		if r.Provider.TimeoutMs < 0 || r.Provider.MaxRetries < 0 || r.Provider.MaxRetryDelayMs < 0 {
			return errors.New("config: retry.provider values must be non-negative")
		}
	}
	return nil
}

func thinkingBudgetKeyAllowed(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "minimal", "low", "medium", "high", "xhigh", "max":
		return true
	}
	return false
}

func validModelThinkingRef(ref string) bool {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.ContainsAny(ref, " \t\r\n") {
		return false
	}
	provider, model, ok := strings.Cut(ref, "/")
	return ok && strings.TrimSpace(provider) != "" && strings.TrimSpace(model) != ""
}

// NormalizeExtended canonicalizes pi-compatible configuration values.
func (c *Config) NormalizeExtended() {
	c.DefaultProvider = strings.TrimSpace(c.DefaultProvider)
	if level := llm.NormalizeThinking(c.DefaultThinkingLevel); level != "" {
		c.DefaultThinkingLevel = level
	} else {
		c.DefaultThinkingLevel = strings.TrimSpace(c.DefaultThinkingLevel)
	}
	c.SteeringMode = strings.ToLower(strings.TrimSpace(c.SteeringMode))
	c.FollowUpMode = strings.ToLower(strings.TrimSpace(c.FollowUpMode))
	c.TreeFilterMode = strings.ToLower(strings.TrimSpace(c.TreeFilterMode))
	c.FullscreenExitOutput = strings.ToLower(strings.TrimSpace(c.FullscreenExitOutput))
	c.Output.Level = strings.ToLower(strings.TrimSpace(c.Output.Level))
	if c.Output.Level == "" {
		c.Output.Level = DefaultOutputLevel
	}
	c.Output.Thinking = strings.ToLower(strings.TrimSpace(c.Output.Thinking))
	if c.Output.Thinking == "" {
		c.Output.Thinking = DefaultOutputThinking
	}
	c.Output.Tools = strings.ToLower(strings.TrimSpace(c.Output.Tools))
	if c.Output.Tools == "" {
		c.Output.Tools = DefaultOutputTools
	}
	c.Output.Timings = strings.ToLower(strings.TrimSpace(c.Output.Timings))
	if c.Output.Timings == "" {
		c.Output.Timings = DefaultOutputTimings
	}
	if c.Output.PreviewLines == 0 {
		c.Output.PreviewLines = DefaultOutputPreviewLines
	}
	if c.Output.ThinkingLines == 0 {
		c.Output.ThinkingLines = DefaultOutputThinkingLines
	}
	c.FullscreenWheelScrollLines = strings.ToLower(strings.TrimSpace(c.FullscreenWheelScrollLines))
	c.HTTPIdleTimeoutMs = strings.ToLower(strings.TrimSpace(c.HTTPIdleTimeoutMs))
	c.Markdown.Mermaid = strings.ToLower(strings.TrimSpace(c.Markdown.Mermaid))
	c.Terminal.Hyperlinks = strings.ToLower(strings.TrimSpace(c.Terminal.Hyperlinks))
	c.Terminal.Images = strings.ToLower(strings.TrimSpace(c.Terminal.Images))
	c.Terminal.TrueColor = strings.ToLower(strings.TrimSpace(c.Terminal.TrueColor))
	if len(c.ModelThinkingLevels) > 0 {
		normalized := make(map[string]string, len(c.ModelThinkingLevels))
		for key, value := range c.ModelThinkingLevels {
			k := strings.TrimSpace(key)
			if level := llm.NormalizeThinking(value); level != "" {
				normalized[k] = level
			} else {
				normalized[k] = strings.TrimSpace(value)
			}
		}
		c.ModelThinkingLevels = normalized
	}
	if len(c.ThinkingBudgets) > 0 {
		normalized := make(map[string]int, len(c.ThinkingBudgets))
		for key, value := range c.ThinkingBudgets {
			normalized[strings.ToLower(strings.TrimSpace(key))] = value
		}
		c.ThinkingBudgets = normalized
	}
	if c.BranchSummary.Enabled != nil {
		c.Compaction.BranchSummary = *c.BranchSummary.Enabled
	}
	if c.Sessions.BranchSummary != nil && c.Sessions.BranchSummary.Enabled != nil {
		c.Compaction.BranchSummary = *c.Sessions.BranchSummary.Enabled
	}
	if c.Sessions.Compaction != nil {
		if c.Sessions.Compaction.Enabled != nil {
			c.Compaction.Enabled = *c.Sessions.Compaction.Enabled
		}
		if c.Sessions.Compaction.ReserveTokens != nil {
			c.Compaction.ReserveTokens = *c.Sessions.Compaction.ReserveTokens
		}
		if c.Sessions.Compaction.KeepRecentTokens != nil {
			c.Compaction.KeepRecentTokens = *c.Sessions.Compaction.KeepRecentTokens
		}
	}
	if c.Sessions.Dir != "" && strings.TrimSpace(c.SessionDir) == "" {
		c.SessionDir = c.Sessions.Dir
	}
	if c.Paths.SessionDir != "" && strings.TrimSpace(c.SessionDir) == "" {
		c.SessionDir = c.Paths.SessionDir
	}
	switch strings.ToLower(strings.TrimSpace(c.DefaultProjectTrust)) {
	case "always":
		c.DefaultProjectTrust = "trusted"
	case "never":
		c.DefaultProjectTrust = "denied"
	}
}

// emptyPiConfigPaths returns omitempty key paths that must be removed from the
// rewritten configuration file after values were cleared.
func emptyPiConfigPaths(cfg Config) []string {
	var out []string
	if len(cfg.Models) == 0 {
		out = append(out, "models")
	}
	if len(cfg.ThinkingBudgets) == 0 {
		out = append(out, "thinking-budgets")
	}
	if len(cfg.ModelThinkingLevels) == 0 {
		out = append(out, "model-thinking-levels")
	}
	if len(cfg.EnabledModels) == 0 {
		out = append(out, "enabled-models")
	}
	if len(cfg.Tools.DefaultTools) == 0 {
		out = append(out, "tools.default-tools")
	}
	if len(cfg.Tools.Allow) == 0 {
		out = append(out, "tools.allow")
	}
	if len(cfg.Tools.Deny) == 0 {
		out = append(out, "tools.deny")
	}
	if cfg.Sessions.Compaction == nil {
		out = append(out, "sessions.compaction")
	}
	if cfg.Sessions.BranchSummary == nil {
		out = append(out, "sessions.branch-summary")
	}
	if cfg.Retry.Provider == nil {
		out = append(out, "retry.provider")
	}
	if cfg.BranchSummary.Enabled == nil {
		out = append(out, "branch-summary.enabled")
	}
	for path, values := range map[string][]string{
		"extensions.paths":               cfg.Extensions.Paths,
		"extensions.sources":             cfg.Extensions.Sources,
		"extensions.catalogs":            cfg.Extensions.Catalogs,
		"extensions.enabled":             cfg.Extensions.Enabled,
		"extensions.disabled":            cfg.Extensions.Disabled,
		"extensions.default-permissions": cfg.Extensions.DefaultPermissions,
	} {
		if len(values) == 0 {
			out = append(out, path)
		}
	}
	if strings.TrimSpace(cfg.Paths.SessionDir) == "" {
		out = append(out, "paths.session-dir")
	}
	if len(cfg.Packages) == 0 {
		out = append(out, "packages")
	}
	if len(cfg.Skills) == 0 {
		out = append(out, "skills")
	}
	if len(cfg.Prompts) == 0 {
		out = append(out, "prompts")
	}
	if len(cfg.Themes) == 0 {
		out = append(out, "themes")
	}
	return out
}

// FormatIntMap formats a string->int map in stable key order.
func FormatIntMap(values map[string]int) string {
	if len(values) == 0 {
		return ""
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+strconv.Itoa(values[k]))
	}
	return strings.Join(parts, ",")
}

// ParseIntMap parses key=value comma-separated integer pairs.
func ParseIntMap(key, raw string) (map[string]int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || trimmed == "-" {
		return nil, nil
	}
	out := map[string]int{}
	for _, part := range strings.FieldsFunc(trimmed, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return nil, fmt.Errorf("%s expects key=value, got %q", key, part)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "" {
			return nil, fmt.Errorf("%s: empty key in %q", key, part)
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid integer %q", key, v)
		}
		out[k] = n
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// EOF: "pi_config.go"
