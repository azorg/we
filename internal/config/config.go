// File: "config.go"

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/azorg/cterm/pkg/yconf"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/pkg/proxy"
	"github.com/azorg/xlog"
)

// Config is the effective user configuration for we.
type Config struct {
	// DefaultModel selects the default model as provider/model[:thinking] or
	// one of the special selectors last, default, auto.
	DefaultModel string `yaml:"default-model,omitempty" json:"default-model,omitempty"`

	// DefaultRef stores the explicit default model reference used as a
	// fallback when default-model is last, default or auto.
	DefaultRef string `yaml:"default-ref,omitempty" json:"default-ref,omitempty"`

	// LastModel records the last user-selected model reference for default-model: last.
	LastModel string `yaml:"last-model,omitempty" json:"last-model,omitempty"`

	// HTTPProxy is the optional global HTTP/SOCKS5 proxy for LLM requests in
	// the format http://[user:password@]host[:port] (default port 3128) or
	// socks5://[user:password@]host[:port] (default port 1080); anonymous
	// proxies omit user:password@. Provider/model proxies take precedence;
	// empty inherits environment HTTP_PROXY/HTTPS_PROXY/NO_PROXY behavior.
	HTTPProxy string `yaml:"http-proxy,omitempty" json:"http-proxy,omitempty"`

	// Providers maps provider names to their API endpoints and models.
	Providers map[string]Provider `yaml:"providers,omitempty" json:"providers,omitempty"`

	// RuntimeProviders maps runtime-only provider names to provider
	// definitions (for example "we" for the we/minillm pseudo-model). They
	// resolve like configured providers but are never listed in ListModels,
	// never persisted to models.yaml and are not validated as file providers.
	RuntimeProviders map[string]Provider `yaml:"-" json:"-"`

	// Theme selects the TUI color scheme (built-in or user YAML theme).
	Theme string `yaml:"theme" json:"theme"`

	// TuiMode selects fullscreen (alt-screen) or regular (native scrollback) TUI.
	TuiMode string `yaml:"tui-mode" json:"tui-mode"`

	// QuietStartup controls the TUI startup block: false shows banner, resource sections and help; header shows only the compact version header; true hides the startup block.
	QuietStartup string `yaml:"quiet-startup" json:"quiet-startup"`

	// EnableSkillCommands registers SKILL.md resources as /skill:<name> TUI commands (default true).
	EnableSkillCommands bool `yaml:"enable-skill-commands" json:"enable-skill-commands"`

	// FullscreenScrollbar selects fullscreen transcript scrollbar visibility: auto, always, or hidden.
	FullscreenScrollbar string `yaml:"fullscreen-scrollbar" json:"fullscreen-scrollbar"`

	// ScrollLines sets the number of transcript lines scrolled per mouse wheel notch (1..8, default 2).
	ScrollLines int `yaml:"scroll-lines" json:"scroll-lines"`

	// TpsWindowSeconds sets the sliding window in seconds for the Working tokens/sec indicator (1..60, default 5).
	TpsWindowSeconds int `yaml:"tps-window-seconds" json:"tps-window-seconds"`

	// DoubleEscapeAction selects the action for a double Escape on an empty editor: tree, fork, or none.
	DoubleEscapeAction string `yaml:"double-escape-action" json:"double-escape-action"`

	// HideThinkingBlock hides streaming thinking blocks in the TUI (default false).
	HideThinkingBlock bool `yaml:"hide-thinking-block" json:"hide-thinking-block"`

	// Output controls transcript verbosity, per-category visibility and timings.
	Output OutputConfig `yaml:"output" json:"output"`

	// Mouse enables SGR mouse reporting (click/wheel) in the raw TUI.
	Mouse bool `yaml:"mouse" json:"mouse"`

	// Redaction controls reversible masking of sensitive data at the LLM boundary.
	Redaction RedactionConfig `yaml:"redaction" json:"redaction"`

	// PermissionMode is chat (default), ask (or directive read-all), accept-edits, or full-access (or directive all).
	PermissionMode string `yaml:"permission-mode" json:"permission-mode"`

	// MaxTokens limits each model response.
	MaxTokens int `yaml:"max-tokens" json:"max-tokens"`

	// MaxSteps is the step checkpoint interval (productive windows continue automatically; ADR-0033).
	MaxSteps int `yaml:"max-steps" json:"max-steps"`

	// ProviderAutoResume sets the restart-only recovery policy for temporary provider failures.
	ProviderAutoResume ProviderAutoResumeConfig `yaml:"provider-auto-resume,omitempty" json:"provider-auto-resume,omitzero"`

	// AutoContinueAtUsageLimit waits for a provider usage-limit reset and continues automatically (default false).
	AutoContinueAtUsageLimit bool `yaml:"auto-continue-at-usage-limit" json:"auto-continue-at-usage-limit"`

	// SessionDir overrides the session storage directory when non-empty.
	SessionDir string `yaml:"session-dir" json:"session-dir"`

	// Compaction controls automatic/manual context compaction (SPEC-B §2).
	Compaction CompactionConfig `yaml:"compaction" json:"compaction"`

	// BranchSummary configures branch summarization prompts and token budgets.
	BranchSummary BranchSummaryConfig `yaml:"branch-summary" json:"branch-summary"`

	// DefaultProvider selects the fallback provider name for bare model references.
	DefaultProvider string `yaml:"default-provider" json:"default-provider"`

	// DefaultThinkingLevel selects the default thinking level when no model suffix or flag overrides it.
	DefaultThinkingLevel string `yaml:"default-thinking-level" json:"default-thinking-level"`

	// Models lists optional model patterns accepted as aliases for enabled-models.
	Models []string `yaml:"models,omitempty" json:"models,omitempty"`

	// ThinkingBudgets maps thinking level names to custom token budgets.
	ThinkingBudgets map[string]int `yaml:"thinking-budgets,omitempty" json:"thinking-budgets,omitempty"`

	// ModelThinkingLevels maps provider/model references to default thinking levels.
	ModelThinkingLevels map[string]string `yaml:"model-thinking-levels,omitempty" json:"model-thinking-levels,omitempty"`

	// EnabledModels lists model patterns available for CLI/TUI model cycling.
	EnabledModels []string `yaml:"enabled-models,omitempty" json:"enabled-models,omitempty"`

	// Tools configures default tool selection and allow/deny adjustments.
	Tools ToolsConfig `yaml:"tools" json:"tools"`

	// Sessions groups pi-compatible session storage and compaction aliases.
	Sessions SessionsConfig `yaml:"sessions" json:"sessions"`

	// Extensions controls extension discovery sources, enabled/disabled lists and default permissions.
	Extensions ExtensionsConfig `yaml:"extensions" json:"extensions"`

	// Paths overrides we data directories using pi-compatible names.
	Paths PathsConfig `yaml:"paths" json:"paths"`

	// Retry controls transient provider retry and usage-limit wait behavior.
	Retry RetryConfig `yaml:"retry" json:"retry"`

	// Timeout configures provider and tool timeout budgets.
	Timeout TimeoutConfig `yaml:"timeout" json:"timeout"`

	// Offline disables startup network operations (same as --offline/WE_OFFLINE).
	Offline bool `yaml:"offline" json:"offline"`

	// Telemetry is always disabled; enabling it is rejected as unsupported.
	Telemetry bool `yaml:"telemetry" json:"telemetry"`

	// SteeringMode selects queued steering delivery: one-at-a-time or all.
	SteeringMode string `yaml:"steering-mode" json:"steering-mode"`

	// FollowUpMode selects queued follow-up delivery: one-at-a-time or all.
	FollowUpMode string `yaml:"follow-up-mode" json:"follow-up-mode"`

	// ExternalEditor overrides the $VISUAL/$EDITOR command used by Ctrl+G.
	ExternalEditor string `yaml:"external-editor" json:"external-editor"`

	// TreeFilterMode selects the default /tree filter preset.
	TreeFilterMode string `yaml:"tree-filter-mode" json:"tree-filter-mode"`

	// FullscreenExitOutput selects transcript or resume-hint output after leaving fullscreen.
	FullscreenExitOutput string `yaml:"fullscreen-exit-output" json:"fullscreen-exit-output"`

	// FullscreenCopyOnSelect enables copy-on-select behavior in fullscreen mode.
	FullscreenCopyOnSelect bool `yaml:"fullscreen-copy-on-select" json:"fullscreen-copy-on-select"`

	// FullscreenWheelScrollLines sets fullscreen wheel scroll lines (auto or 1..100).
	FullscreenWheelScrollLines string `yaml:"fullscreen-wheel-scroll-lines" json:"fullscreen-wheel-scroll-lines"`

	// EditorPaddingX sets horizontal padding for the input editor (0..3).
	EditorPaddingX int `yaml:"editor-padding-x" json:"editor-padding-x"`

	// OutputPad sets horizontal padding for transcript content (0 or 1).
	OutputPad int `yaml:"output-pad" json:"output-pad"`

	// AutocompleteMaxVisible sets the maximum visible autocomplete items (3..20).
	AutocompleteMaxVisible int `yaml:"autocomplete-max-visible" json:"autocomplete-max-visible"`

	// ShowHardwareCursor shows the terminal cursor while positioning it for IME.
	ShowHardwareCursor bool `yaml:"show-hardware-cursor" json:"show-hardware-cursor"`

	// ClearOnShrink clears empty terminal rows when content shrinks.
	ClearOnShrink bool `yaml:"clear-on-shrink" json:"clear-on-shrink"`

	// ShowTerminalProgress shows OSC 9;4 terminal progress indicators.
	ShowTerminalProgress bool `yaml:"show-terminal-progress" json:"show-terminal-progress"`

	// ShellPath overrides the shell executable used for bash tool commands.
	ShellPath string `yaml:"shell-path" json:"shell-path"`

	// ShellCommandPrefix prepends a prefix to every bash tool command.
	ShellCommandPrefix string `yaml:"shell-command-prefix" json:"shell-command-prefix"`

	// HTTPIdleTimeoutMs sets the HTTP header/body idle timeout in milliseconds or disabled.
	HTTPIdleTimeoutMs string `yaml:"http-idle-timeout-ms" json:"http-idle-timeout-ms"`

	// ShowImages shows images when the terminal supports them.
	ShowImages bool `yaml:"show-images" json:"show-images"`

	// Images controls image attachment handling.
	Images ImagesConfig `yaml:"images" json:"images"`

	// Markdown controls markdown rendering behavior.
	Markdown MarkdownConfig `yaml:"markdown" json:"markdown"`

	// Terminal controls terminal rendering and capability settings.
	Terminal TerminalConfig `yaml:"terminal" json:"terminal"`

	// Packages lists configured package sources and optional resource filters.
	Packages []PackageConfig `yaml:"packages,omitempty" json:"packages,omitempty"`

	// Skills lists local skill files or directories.
	Skills []string `yaml:"skills,omitempty" json:"skills,omitempty"`

	// Prompts lists local prompt template files or directories.
	Prompts []string `yaml:"prompts,omitempty" json:"prompts,omitempty"`

	// Themes lists local theme files or directories.
	Themes []string `yaml:"themes,omitempty" json:"themes,omitempty"`

	// UI groups interface settings (language, etc.).
	UI UIConfig `yaml:"ui" json:"ui"`

	// Index configures workspace index providers and the private index store.
	Index IndexConfig `yaml:"index,omitempty" json:"index,omitempty"`

	// Limits configures tool, provider, extension and session resource limits (SPEC-E/F).
	Limits LimitsConfig `yaml:"limits" json:"limits"`

	// DefaultProjectTrust controls untrusted project resources when no decision is stored: ask, trusted or denied (default ask).
	DefaultProjectTrust string `yaml:"default-project-trust" json:"default-project-trust"`

	// SubagentMaxDepth limits nested subagent recursion depth (default 1 = no nested subagents).
	SubagentMaxDepth int `yaml:"subagent-max-depth" json:"subagent-max-depth"`

	// LogLevel is the logger level for CLI diagnostics.
	LogLevel string `yaml:"log-level" json:"log-level"`

	// StrictConfig treats unknown configuration keys as errors instead of warnings (WE_STRICT_CONFIG=true also enables it).
	StrictConfig bool `yaml:"strict-config" json:"strict-config"`

	// Warnings collects non-fatal configuration diagnostics such as unknown keys (not persisted).
	Warnings []string `yaml:"-" json:"-"`

	// envBaseURL is the runtime WE_BASE_URL override (not persisted).
	envBaseURL string
}

// OutputConfig controls transcript output verbosity and collapse policy.
type OutputConfig struct {
	// Level selects overall transcript verbosity: quiet, normal, verbose or debug (default normal).
	Level string `yaml:"level,omitempty" json:"level,omitempty"`

	// Thinking overrides reasoning visibility: inherit, hidden, head or full (default inherit).
	Thinking string `yaml:"thinking,omitempty" json:"thinking,omitempty"`

	// Tools overrides tool-result visibility: inherit, hidden, head or full (default inherit).
	Tools string `yaml:"tools,omitempty" json:"tools,omitempty"`

	// Timings controls step/tool timing output: off, steps, steps+tools or full (default steps+tools).
	Timings string `yaml:"timings,omitempty" json:"timings,omitempty"`

	// PreviewLines is the number of tool-result lines shown in the head preview (1..100, default 8).
	PreviewLines int `yaml:"preview-lines,omitempty" json:"preview-lines,omitempty"`

	// ThinkingLines is the number of reasoning lines shown in the head preview (1..100, default 4).
	ThinkingLines int `yaml:"thinking-lines,omitempty" json:"thinking-lines,omitempty"`

	// ExpandAll starts with thinking and tool blocks fully expanded (default false).
	ExpandAll bool `yaml:"expand-all,omitempty" json:"expand-all,omitempty"`
}

// UIConfig groups interface settings.
type UIConfig struct {
	// Lang selects the interface language: auto, ru or en (default en).
	Lang string `yaml:"lang" json:"lang"`

	// StatusTimeoutSeconds auto-hides extension status lines in the TUI footer after this many seconds (0 disables auto-hide, default 5).
	StatusTimeoutSeconds int `yaml:"status-timeout-seconds" json:"status-timeout-seconds"`
}

// IndexConfig configures workspace index providers and the private index store.
type IndexConfig struct {
	// QuotaMB is the private index store quota in MiB for all providers of one workspace root, including sidecar files (1..8192, default 64).
	QuotaMB int `yaml:"quota-mb" json:"quota-mb"`

	// Priority lists index provider ids in explicit preference order (at most 64 entries, no duplicates).
	Priority []string `yaml:"priority,omitempty" json:"priority,omitempty"`

	// Disabled lists index provider ids that stay registered but are never selected (at most 64 entries, no duplicates).
	Disabled []string `yaml:"disabled,omitempty" json:"disabled,omitempty"`
}

// indexProviderIDPattern matches one index provider identifier.
var indexProviderIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// validateIndexProviderList checks one index provider identifier list.
func validateIndexProviderList(key string, list []string) error {
	if len(list) > MaxIndexProviderList {
		return fmt.Errorf("config: invalid %s: at most %d entries", key, MaxIndexProviderList)
	}
	seen := make(map[string]bool, len(list))
	for _, id := range list {
		if !indexProviderIDPattern.MatchString(id) {
			return fmt.Errorf("config: invalid %s entry %q (want ^[a-z][a-z0-9-]{0,63}$)", key, id)
		}
		if seen[id] {
			return fmt.Errorf("config: invalid %s: duplicate provider %q", key, id)
		}
		seen[id] = true
	}
	return nil
}

// validateIndexProviderOverlap rejects an id listed in both priority and disabled.
func validateIndexProviderOverlap(key string, list, other []string) error {
	for _, id := range list {
		if containsString(other, id) {
			return fmt.Errorf("config: invalid %s: provider %q is also listed in the other index provider list", key, id)
		}
	}
	return nil
}

// parseIndexProviderList splits and validates one setup list value.
func parseIndexProviderList(key, raw string) ([]string, error) {
	list := SplitList(raw)
	if err := validateIndexProviderList(key, list); err != nil {
		return nil, err
	}
	return list, nil
}

// CompactionConfig controls context compaction thresholds.
type CompactionConfig struct {
	// Enabled enables automatic context compaction (default true).
	Enabled bool `yaml:"enabled" json:"enabled"`

	// ReserveTokens is the context window reserve kept for the response.
	ReserveTokens int `yaml:"reserve-tokens" json:"reserve-tokens"`

	// KeepRecentTokens is the approximate token budget of recent messages kept verbatim (0: default 6 messages).
	KeepRecentTokens int `yaml:"keep-recent-tokens" json:"keep-recent-tokens"`

	// BranchSummary includes a branch summary when forking a session.
	BranchSummary bool `yaml:"branch-summary" json:"branch-summary"`
}

// LimitsConfig controls configurable resource limits for tools, providers,
// extensions and sessions (0 for session caps means unlimited).
type LimitsConfig struct {
	// BashTimeoutMS is the default shell command timeout in milliseconds (default 30000).
	BashTimeoutMS int `yaml:"bash-timeout-ms" json:"bash-timeout-ms"`

	// BashMaxOutputBytes caps captured shell output in bytes (default 65536).
	BashMaxOutputBytes int `yaml:"bash-max-output-bytes" json:"bash-max-output-bytes"`

	// ReadMaxBytes caps bytes read by the read tool (default 262144).
	ReadMaxBytes int `yaml:"read-max-bytes" json:"read-max-bytes"`

	// SearchMaxLines caps grep matches (default 200).
	SearchMaxLines int `yaml:"search-max-lines" json:"search-max-lines"`

	// LLMTimeoutSeconds is the provider HTTP timeout in seconds (default 90).
	LLMTimeoutSeconds int `yaml:"llm-timeout-seconds" json:"llm-timeout-seconds"`

	// ExtensionTimeoutSeconds is the start/register/invoke timeout for extensions in seconds (default 5).
	ExtensionTimeoutSeconds int `yaml:"extension-timeout-seconds" json:"extension-timeout-seconds"`

	// SessionMaxTokens caps total provider tokens per run/session (0: unlimited).
	SessionMaxTokens int `yaml:"session-max-tokens" json:"session-max-tokens"`

	// SessionMaxCost caps provider/energy cost per run/session in the configured currency (0: unlimited).
	SessionMaxCost float64 `yaml:"session-max-cost" json:"session-max-cost"`

	// SessionMaxDurationSeconds caps wall-clock duration per run/session in seconds (0: unlimited).
	SessionMaxDurationSeconds int `yaml:"session-max-duration-seconds" json:"session-max-duration-seconds"`

	// ParallelSubagents limits concurrent subagent tool calls (default 4).
	ParallelSubagents int `yaml:"parallel-subagents" json:"parallel-subagents"`

	// BashMemoryMB caps shell process virtual memory in MB (0: unlimited).
	BashMemoryMB int `yaml:"bash-memory-mb" json:"bash-memory-mb"`

	// BashProcessMax caps shell process count (0: unlimited).
	BashProcessMax int `yaml:"bash-process-max" json:"bash-process-max"`

	// BashFileSizeMB caps files written by shell commands in MB (0: unlimited).
	BashFileSizeMB int `yaml:"bash-file-size-mb" json:"bash-file-size-mb"`
}

// RedactionConfig controls sensitive-data masking sent to LLM providers.
// Redaction policy values.
const (
	// RedactionPolicyAsk asks the user before sending suspicious candidates.
	RedactionPolicyAsk = "ask"

	// RedactionPolicyMask masks suspicious candidates silently.
	RedactionPolicyMask = "mask"

	// RedactionPolicySend sends suspicious candidates without masking.
	RedactionPolicySend = "send"
)

type RedactionConfig struct {
	// Policy selects how redaction candidates are handled: ask (default), mask or send.
	Policy string `yaml:"policy,omitempty" json:"policy,omitempty"`

	// Entities limits auto-detected entity types (empty: all defaults).
	Entities []string `yaml:"entities,omitempty" json:"entities,omitempty"`

	// Allowlist lists literal values that must never be masked.
	Allowlist []string `yaml:"allowlist,omitempty" json:"allowlist,omitempty"`

	// Tags maps literal values to custom entity tags.
	Tags map[string]string `yaml:"tags,omitempty" json:"tags,omitempty"`

	// Markers configures explicit inline masking markers.
	Markers *RedactionMarkersConfig `yaml:"markers,omitempty" json:"markers,omitempty"`

	// Style selects replacement style: surrogate (default) or placeholder
	// (emergency fallback).
	Style string `yaml:"style,omitempty" json:"style,omitempty"`

	// SurrogateGuard selects handling of surrogate-shaped values missing from
	// the vault: auto (default), off, warn or reject.
	SurrogateGuard string `yaml:"surrogate-guard,omitempty" json:"surrogate-guard,omitempty"`

	// Libraries lists external redaction template library files (YAML primary,
	// JSON reserved, TXT) merged over the embedded library.
	Libraries []string `yaml:"libraries,omitempty" json:"libraries,omitempty"`

	// Dictionaries maps dictionary names to word lists used by template
	// dictionary rules; no word lists are built in.
	Dictionaries map[string][]string `yaml:"dictionaries,omitempty" json:"dictionaries,omitempty"`
}

// RedactionMarkersConfig configures explicit inline masking markers and the
// inverse #as-is[...] exemption marker.
type RedactionMarkersConfig struct {
	// Enabled toggles inline markers and #as-is[...] exemptions (default true).
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`

	// Prefix is the opening marker sequence including opening bracket (default "#hide[").
	Prefix string `yaml:"prefix,omitempty" json:"prefix,omitempty"`

	// AsIsPrefix is the opening exemption marker sequence including opening bracket (default "#as-is[").
	AsIsPrefix string `yaml:"as-is-prefix,omitempty" json:"as-is-prefix,omitempty"`

	// Close is the closing bracket sequence (default "]").
	Close string `yaml:"close,omitempty" json:"close,omitempty"`

	// Escape is the escape sequence for a literal prefix/close/escape (default "\").
	Escape string `yaml:"escape,omitempty" json:"escape,omitempty"`
}

// EffectiveRedactionMarkers returns effective inline marker settings.
func (r RedactionConfig) EffectiveRedactionMarkers() (enabled bool, prefix, asIsPrefix, closeSeq, escape string) {
	enabled = DefaultRedactionMarkersEnabled
	prefix = DefaultRedactionMarkerPrefix
	asIsPrefix = DefaultRedactionMarkerAsIsPrefix
	closeSeq = DefaultRedactionMarkerClose
	escape = DefaultRedactionMarkerEscape
	if r.Markers == nil {
		return
	}
	if r.Markers.Enabled != nil {
		enabled = *r.Markers.Enabled
	}
	if r.Markers.Prefix != "" {
		prefix = r.Markers.Prefix
	}
	if r.Markers.AsIsPrefix != "" {
		asIsPrefix = r.Markers.AsIsPrefix
	}
	if r.Markers.Close != "" {
		closeSeq = r.Markers.Close
	}
	if r.Markers.Escape != "" {
		escape = r.Markers.Escape
	}
	return
}

// EffectivePolicy returns the normalized redaction policy (empty defaults to
// ask).
func (r RedactionConfig) EffectivePolicy() string {
	switch strings.ToLower(strings.TrimSpace(r.Policy)) {
	case string(RedactionPolicyMask):
		return string(RedactionPolicyMask)
	case string(RedactionPolicySend):
		return string(RedactionPolicySend)
	default:
		return string(RedactionPolicyAsk)
	}
}

// Store is a file-backed configuration helper bound to an agent directory.
type Store struct {
	// Dir is the agent directory (default ~/.we).
	Dir string
}

// NewStore returns a Store for dir (DefaultDir when empty).
func NewStore(dir string) *Store {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return &Store{Dir: dir}
}

// Default returns zero-config defaults.
func Default() Config {
	return Config{
		PermissionMode:      DefaultPermissionMode,
		Theme:               DefaultTheme,
		TuiMode:             DefaultTuiMode,
		QuietStartup:        DefaultQuietStartup,
		EnableSkillCommands: DefaultEnableSkillCommands,
		Tools:               ToolsConfig{ExpandHome: DefaultToolsExpandHome},
		FullscreenScrollbar: DefaultFullscreenScrollbar,
		ScrollLines:         DefaultScrollLines,
		TpsWindowSeconds:    DefaultTpsWindowSeconds,
		DoubleEscapeAction:  DefaultDoubleEscapeAction,
		HideThinkingBlock:   DefaultHideThinkingBlock,
		Output: OutputConfig{
			Level:         DefaultOutputLevel,
			Thinking:      DefaultOutputThinking,
			Tools:         DefaultOutputTools,
			Timings:       DefaultOutputTimings,
			PreviewLines:  DefaultOutputPreviewLines,
			ThinkingLines: DefaultOutputThinkingLines,
			ExpandAll:     DefaultOutputExpandAll,
		},
		Mouse:     DefaultMouse,
		Redaction: RedactionConfig{},
		Compaction: CompactionConfig{
			Enabled:          DefaultCompactionEnabled,
			ReserveTokens:    DefaultCompactionReserveTokens,
			KeepRecentTokens: DefaultCompactionKeepRecentTokens,
			BranchSummary:    DefaultCompactionBranchSummary,
		},
		BranchSummary: BranchSummaryConfig{
			ReserveTokens: DefaultBranchSummaryReserveTokens,
		},
		Retry: RetryConfig{
			Enabled:         DefaultRetryEnabled,
			MaxRetries:      DefaultRetryMaxRetries,
			BaseDelayMs:     DefaultRetryBaseDelayMs,
			MaxDelayMs:      DefaultRetryMaxDelayMs,
			MaxAgentDelayMs: DefaultRetryMaxAgentDelayMs,
		},
		SteeringMode:               DefaultSteeringMode,
		FollowUpMode:               DefaultFollowUpMode,
		TreeFilterMode:             DefaultTreeFilterMode,
		FullscreenExitOutput:       DefaultFullscreenExitOutput,
		FullscreenCopyOnSelect:     DefaultFullscreenCopyOnSelect,
		FullscreenWheelScrollLines: DefaultFullscreenWheelScrollLines,
		EditorPaddingX:             DefaultEditorPaddingX,
		OutputPad:                  DefaultOutputPad,
		AutocompleteMaxVisible:     DefaultAutocompleteMaxVisible,
		ShowHardwareCursor:         DefaultShowHardwareCursor,
		ClearOnShrink:              DefaultClearOnShrink,
		ShowTerminalProgress:       DefaultShowTerminalProgress,
		HTTPIdleTimeoutMs:          DefaultHTTPIdleTimeoutMs,
		ShowImages:                 DefaultShowImages,
		Images: ImagesConfig{
			AutoResize:  DefaultImagesAutoResize,
			BlockImages: DefaultImagesBlockImages,
		},
		Markdown: MarkdownConfig{
			CodeBlockIndent: DefaultMarkdownCodeBlockIndent,
			Mermaid:         DefaultMarkdownMermaid,
		},
		Terminal: TerminalConfig{
			ShowImages:           DefaultShowImages,
			ImageWidthCells:      DefaultTerminalImageWidthCells,
			ClearOnShrink:        DefaultClearOnShrink,
			ShowTerminalProgress: DefaultShowTerminalProgress,
		},
		UI:                  UIConfig{Lang: DefaultLang, StatusTimeoutSeconds: DefaultUIStatusTimeoutSeconds},
		Index:               IndexConfig{QuotaMB: DefaultIndexQuotaMB},
		DefaultProjectTrust: DefaultProjectTrust,
		Limits: LimitsConfig{
			BashTimeoutMS:             DefaultBashTimeoutMS,
			BashMaxOutputBytes:        DefaultBashMaxOutputBytes,
			ReadMaxBytes:              DefaultReadMaxBytes,
			SearchMaxLines:            DefaultSearchMaxLines,
			LLMTimeoutSeconds:         DefaultLLMTimeoutSeconds,
			ExtensionTimeoutSeconds:   DefaultExtensionTimeoutSeconds,
			SessionMaxTokens:          DefaultSessionMaxTokens,
			SessionMaxCost:            DefaultSessionMaxCost,
			SessionMaxDurationSeconds: DefaultSessionMaxDurationSeconds,
			ParallelSubagents:         DefaultParallelSubagents,
			BashMemoryMB:              DefaultBashMemoryMB,
			BashProcessMax:            DefaultBashProcessMax,
			BashFileSizeMB:            DefaultBashFileSizeMB,
		},
		SubagentMaxDepth:         DefaultSubagentMaxDepth,
		MaxTokens:                DefaultMaxTokens,
		MaxSteps:                 DefaultMaxSteps,
		AutoContinueAtUsageLimit: DefaultAutoContinueAtUsageLimit,
		LogLevel:                 DefaultLogLevel,
		StrictConfig:             DefaultStrictConfig,
	}
}

// DefaultDir returns the agent directory (WE_AGENT_DIR or ~/.we).
func DefaultDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return DefaultAgentDirName
	}
	return filepath.Join(home, ".we")
}

// Find returns the first existing config file in dir or "".
func Find(dir string) string {
	for _, name := range []string{ConfigFileName, ConfigAltYAMLName, ConfigJSONName} {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// DefaultPath returns the default config file path in dir.
func DefaultPath(dir string) string {
	if existing := Find(dir); existing != "" {
		return existing
	}
	return filepath.Join(dir, ConfigFileName)
}

// Load reads effective configuration: defaults + config file + env overrides.
// A missing file is not an error (zero-config).
func Load(path string) (Config, error) {
	return loadScoped(path, "", false, true)
}

// LoadFile reads configuration without applying environment overrides.
// It is used by the configuration service so env values are never persisted.
func LoadFile(path string) (Config, error) {
	return loadScoped(path, "", false, false)
}

// LoadWorkspace reads effective configuration for a workspace with the
// precedence flags > env > project > user > defaults (D-34). Project overlay
// files (.we/config.yaml and .we/models.yaml) are loaded only when trusted;
// project security settings (permission-mode, redaction) can only narrow the
// effective user settings.
func LoadWorkspace(path, workspace string, trusted bool) (Config, error) {
	return loadScoped(path, workspace, trusted, true)
}

func projectConfigFind(workspace string) string {
	return Find(filepath.Join(strings.TrimSpace(workspace), ".we"))
}

func projectModelsFind(workspace string) string {
	dir := filepath.Join(strings.TrimSpace(workspace), ".we")
	for _, name := range []string{ModelsFileName, ModelsAltYAMLName, ModelsJSONName} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func permissionStrictness(mode string) int {
	if m, err := perm.ParseMode(mode); err == nil {
		mode = string(m)
	}
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "full-access":
		return 3
	case "accept-edits":
		return 2
	case "ask":
		return 1
	default:
		return 0 // chat is the strictest zero-config mode
	}
}

func narrowerPermissionMode(current, project string) string {
	if strings.TrimSpace(project) == "" {
		return current
	}
	if permissionStrictness(project) <= permissionStrictness(current) {
		return project
	}
	return current
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func redactionPolicyStrictness(policy string) int {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case string(RedactionPolicyMask):
		return 2
	case string(RedactionPolicyAsk):
		return 1
	default:
		return 0
	}
}

func narrowerRedaction(current, project RedactionConfig) RedactionConfig {
	out := project
	out.Markers = current.Markers
	out.Style = current.Style
	// A project policy may only strengthen the user policy; an omitted project
	// policy inherits the user policy and never weakens it.
	if strings.TrimSpace(project.Policy) == "" {
		out.Policy = current.Policy
	} else if redactionPolicyStrictness(project.EffectivePolicy()) < redactionPolicyStrictness(current.EffectivePolicy()) {
		out.Policy = current.Policy
	}
	// Empty entities means all defaults (strongest). A project may only keep
	// or widen the effective entity set, never narrow it.
	if len(current.Entities) == 0 {
		if len(project.Entities) > 0 {
			out.Entities = current.Entities
		}
	} else {
		for _, ent := range current.Entities {
			if !containsString(project.Entities, ent) {
				out.Entities = current.Entities
				break
			}
		}
	}
	// Adding allowlist entries weakens masking; only a subset of the current
	// allowlist is allowed.
	for _, item := range project.Allowlist {
		if !containsString(current.Allowlist, item) {
			out.Allowlist = current.Allowlist
			break
		}
	}
	if len(project.Tags) > 0 {
		merged := map[string]string{}
		for k, v := range current.Tags {
			merged[k] = v
		}
		for k, v := range project.Tags {
			merged[k] = v
		}
		out.Tags = merged
	}
	return out
}

func loadScoped(path, workspace string, trusted, useEnv bool) (Config, error) {
	cfg := Default()
	if path == "" {
		path = Find(DefaultDir())
	}
	if path != "" {
		if err := readConfigFile(&cfg, path); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return cfg, fmt.Errorf("config: read %s: %w", path, err)
			}
		} else if err := checkUnknownKeys(&cfg, path, "config"); err != nil {
			return cfg, err
		}
		if mp := ModelsPathFor(path); mp != "" {
			if _, err := os.Stat(mp); err == nil {
				var mf ModelsFile
				if err := yconf.Read(&mf, mp); err != nil {
					return cfg, fmt.Errorf("config: read models %s: %w", mp, err)
				}
				if err := checkUnknownKeys(&cfg, mp, "models"); err != nil {
					return cfg, err
				}
				applyModelsFile(&cfg, mf)
			}
		}
	} else {
		// Zero-config may provide only models.yaml without config.yaml.
		mp := ModelsPath(DefaultDir())
		if _, err := os.Stat(mp); err == nil {
			var mf ModelsFile
			if err := yconf.Read(&mf, mp); err != nil {
				return cfg, fmt.Errorf("config: read models %s: %w", mp, err)
			}
			if err := checkUnknownKeys(&cfg, mp, "models"); err != nil {
				return cfg, err
			}
			applyModelsFile(&cfg, mf)
		}
	}
	if trusted && strings.TrimSpace(workspace) != "" {
		if projPath := projectConfigFind(workspace); projPath != "" {
			proj := cfg
			if err := readScopedConfigFile(&proj, projPath, true); err != nil {
				return cfg, fmt.Errorf("config: read project %s: %w", projPath, err)
			}
			if err := checkUnknownKeys(&proj, projPath, "config"); err != nil {
				return cfg, err
			}
			proj.PermissionMode = narrowerPermissionMode(cfg.PermissionMode, proj.PermissionMode)
			proj.Redaction = narrowerRedaction(cfg.Redaction, proj.Redaction)
			cfg = proj
		}
		if projModels := projectModelsFind(workspace); projModels != "" {
			var mf ModelsFile
			if err := yconf.Read(&mf, projModels); err != nil {
				return cfg, fmt.Errorf("config: read project models %s: %w", projModels, err)
			}
			if err := checkUnknownKeys(&cfg, projModels, "models"); err != nil {
				return cfg, err
			}
			applyModelsFile(&cfg, mf)
		}
	}
	if useEnv {
		applyEnv(&cfg)
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// ModelsPath returns the models configuration file path in dir (YAML default,
// JSON second/legacy).
func ModelsPath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	for _, name := range []string{ModelsFileName, ModelsAltYAMLName, ModelsJSONName} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return filepath.Join(dir, ModelsFileName)
}

// ModelsPathFor returns the models file sibling to configPath.
func ModelsPathFor(configPath string) string {
	if strings.TrimSpace(configPath) == "" {
		return ""
	}
	dir := filepath.Dir(configPath)
	for _, name := range []string{ModelsFileName, ModelsAltYAMLName, ModelsJSONName} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	if strings.HasSuffix(strings.ToLower(configPath), ".json") {
		return filepath.Join(dir, ModelsJSONName)
	}
	return filepath.Join(dir, ModelsFileName)
}

func applyModelsFile(cfg *Config, mf ModelsFile) {
	if mf.DefaultModel != "" {
		cfg.DefaultModel = mf.DefaultModel
	}
	if mf.DefaultRef != "" {
		cfg.DefaultRef = mf.DefaultRef
	}
	if mf.LastModel != "" {
		cfg.LastModel = mf.LastModel
	}
	if mf.Providers != nil {
		cfg.Providers = mf.Providers
	}
}

// LoadStore loads configuration for the store's directory.
func (s *Store) Load(path string) (Config, error) {
	if path == "" {
		path = Find(s.Dir)
	}
	if path == "" {
		cfg := Default()
		applyEnv(&cfg)
		cfg.Normalize()
		return cfg, cfg.Validate()
	}
	return Load(path)
}

// Validate checks configuration values.
func (c Config) Validate() error {
	if err := c.ProviderAutoResume.validate(); err != nil {
		return err
	}
	if err := c.validateModels(); err != nil {
		return err
	}
	if err := c.validateExtended(); err != nil {
		return err
	}
	if raw := strings.TrimSpace(c.HTTPProxy); raw != "" {
		if _, err := proxy.Parse(raw); err != nil {
			return fmt.Errorf("config: http-proxy: %w", err)
		}
	}
	if strings.TrimSpace(c.PermissionMode) == "" {
		return errors.New("config: permission-mode is required")
	}
	if _, err := perm.ParseMode(c.PermissionMode); err != nil {
		return fmt.Errorf("config: invalid permission-mode %q (chat|ask|read-all|accept-edits|full-access|all)", c.PermissionMode)
	}
	if c.MaxTokens <= 0 {
		return fmt.Errorf("config: max-tokens must be positive, got %d", c.MaxTokens)
	}
	if c.MaxSteps <= 0 {
		return fmt.Errorf("config: max-steps must be positive, got %d", c.MaxSteps)
	}
	if strings.TrimSpace(c.Theme) == "" {
		return errors.New("config: theme is required")
	}
	switch strings.ToLower(strings.TrimSpace(c.TuiMode)) {
	case "", "fullscreen", "regular":
	default:
		return fmt.Errorf("config: invalid tui-mode %q (fullscreen|regular)", c.TuiMode)
	}
	switch strings.ToLower(strings.TrimSpace(c.QuietStartup)) {
	case "", "false", "true", "header":
	default:
		return fmt.Errorf("config: invalid quiet-startup %q (false|true|header)", c.QuietStartup)
	}
	switch strings.ToLower(strings.TrimSpace(c.FullscreenScrollbar)) {
	case "", "auto", "always", "hidden":
	default:
		return fmt.Errorf("config: invalid fullscreen-scrollbar %q (auto|always|hidden)", c.FullscreenScrollbar)
	}
	if c.ScrollLines < MinScrollLines || c.ScrollLines > MaxScrollLines {
		return fmt.Errorf("config: invalid scroll-lines %d (want %d..%d)", c.ScrollLines, MinScrollLines, MaxScrollLines)
	}
	if c.TpsWindowSeconds < MinTpsWindowSeconds || c.TpsWindowSeconds > MaxTpsWindowSeconds {
		return fmt.Errorf("config: invalid tps-window-seconds %d (want %d..%d)", c.TpsWindowSeconds, MinTpsWindowSeconds, MaxTpsWindowSeconds)
	}
	if c.Compaction.ReserveTokens < 0 || c.Compaction.KeepRecentTokens < 0 {
		return fmt.Errorf("config: compaction reserve-tokens/keep-recent-tokens must be non-negative")
	}
	switch strings.ToLower(strings.TrimSpace(c.UI.Lang)) {
	case "", "auto", "ru", "en":
	default:
		return fmt.Errorf("config: invalid ui.lang %q (auto|ru|en)", c.UI.Lang)
	}
	if c.UI.StatusTimeoutSeconds < MinUIStatusTimeoutSeconds || c.UI.StatusTimeoutSeconds > MaxUIStatusTimeoutSeconds {
		return fmt.Errorf("config: invalid ui.status-timeout-seconds %d (want %d..%d)", c.UI.StatusTimeoutSeconds, MinUIStatusTimeoutSeconds, MaxUIStatusTimeoutSeconds)
	}
	if c.Index.QuotaMB < MinIndexQuotaMB || c.Index.QuotaMB > MaxIndexQuotaMB {
		return fmt.Errorf("config: invalid index.quota-mb %d (want %d..%d)", c.Index.QuotaMB, MinIndexQuotaMB, MaxIndexQuotaMB)
	}
	if err := validateIndexProviderList("index.priority", c.Index.Priority); err != nil {
		return err
	}
	if err := validateIndexProviderList("index.disabled", c.Index.Disabled); err != nil {
		return err
	}
	if err := validateIndexProviderOverlap("index.priority", c.Index.Priority, c.Index.Disabled); err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(c.DefaultProjectTrust)) {
	case "", "ask", "trusted", "denied":
	default:
		return fmt.Errorf("config: invalid default-project-trust %q (ask|trusted|denied)", c.DefaultProjectTrust)
	}
	if c.SubagentMaxDepth < MinSubagentMaxDepth {
		return fmt.Errorf("config: subagent-max-depth must be >= %d, got %d", MinSubagentMaxDepth, c.SubagentMaxDepth)
	}
	if c.Limits.BashTimeoutMS < MinPositiveLimit || c.Limits.BashMaxOutputBytes < MinPositiveLimit || c.Limits.ReadMaxBytes < MinPositiveLimit ||
		c.Limits.SearchMaxLines < MinPositiveLimit || c.Limits.LLMTimeoutSeconds < MinPositiveLimit || c.Limits.ExtensionTimeoutSeconds < MinPositiveLimit ||
		c.Limits.ParallelSubagents < MinPositiveLimit {
		return fmt.Errorf("config: limits timeouts/byte/line limits must be positive")
	}
	if c.Limits.SessionMaxTokens < 0 || c.Limits.SessionMaxCost < 0 || c.Limits.SessionMaxDurationSeconds < 0 ||
		c.Limits.BashMemoryMB < 0 || c.Limits.BashProcessMax < 0 || c.Limits.BashFileSizeMB < 0 {
		return fmt.Errorf("config: limits session caps must be non-negative")
	}
	level := strings.TrimSpace(c.LogLevel)
	if _, err := xlog.ParseLevel(level); level != "" && !strings.EqualFold(level, "warning") && err != nil {
		return fmt.Errorf("config: invalid log-level %q", c.LogLevel)
	}
	switch strings.ToLower(strings.TrimSpace(c.DoubleEscapeAction)) {
	case "", "tree", "fork", "none":
	default:
		return fmt.Errorf("config: invalid double-escape-action %q (tree|fork|none)", c.DoubleEscapeAction)
	}
	switch strings.ToLower(strings.TrimSpace(c.Redaction.Style)) {
	case "", "placeholder", "surrogate":
	default:
		return fmt.Errorf("config: invalid redaction.style %q (placeholder|surrogate)", c.Redaction.Style)
	}
	switch strings.ToLower(strings.TrimSpace(c.Redaction.Policy)) {
	case "", string(RedactionPolicyAsk), string(RedactionPolicyMask), string(RedactionPolicySend):
	default:
		return fmt.Errorf("config: invalid redaction.policy %q (ask|mask|send)", c.Redaction.Policy)
	}
	switch strings.ToLower(strings.TrimSpace(c.Redaction.SurrogateGuard)) {
	case "", "auto", "off", "warn", "reject":
	default:
		return fmt.Errorf("config: invalid redaction.surrogate-guard %q (auto|off|warn|reject)", c.Redaction.SurrogateGuard)
	}
	for _, lib := range c.Redaction.Libraries {
		lib = strings.TrimSpace(lib)
		if lib == "" || strings.ContainsRune(lib, 0) {
			return errors.New("config: redaction.libraries entries must be non-empty file paths")
		}
	}
	for name, words := range c.Redaction.Dictionaries {
		if strings.TrimSpace(name) == "" {
			return errors.New("config: redaction.dictionaries names must be non-empty")
		}
		for _, w := range words {
			if strings.TrimSpace(w) == "" {
				return fmt.Errorf("config: redaction.dictionaries.%s contains an empty word", name)
			}
		}
	}
	if c.Redaction.Markers != nil {
		_, prefix, asIsPrefix, closeSeq, escape := c.Redaction.EffectiveRedactionMarkers()
		if prefix == "" || asIsPrefix == "" || closeSeq == "" || escape == "" {
			return errors.New("config: redaction.markers prefix/as-is-prefix/close/escape must be non-empty")
		}
		if prefix == asIsPrefix || prefix == closeSeq || prefix == escape ||
			asIsPrefix == closeSeq || asIsPrefix == escape || closeSeq == escape ||
			strings.Contains(prefix, escape) || strings.Contains(asIsPrefix, escape) || strings.Contains(closeSeq, escape) ||
			strings.Contains(escape, prefix) || strings.Contains(escape, asIsPrefix) || strings.Contains(escape, closeSeq) ||
			strings.Contains(prefix, asIsPrefix) || strings.Contains(asIsPrefix, prefix) ||
			strings.Contains(asIsPrefix, closeSeq) || strings.Contains(closeSeq, asIsPrefix) {
			return errors.New("config: redaction.markers prefix/as-is-prefix/close/escape must be distinct and not contain each other")
		}
	}
	for pname, p := range c.Providers {
		for mname, m := range p.Models {
			if !validNonNegative(m.InputCost) || !validNonNegative(m.OutputCost) || !validNonNegative(m.CacheReadCost) || !validNonNegative(m.CacheWriteCost) ||
				!validNonNegative(m.PowerWatts) || !validNonNegative(m.EnergyPriceKWh) || !validNonNegative(m.EnergyJPerToken) {
				return fmt.Errorf("config: provider %s model %s: pricing/energy values must be non-negative finite numbers", pname, mname)
			}
			if err := validateCurrency(m.Currency); err != nil {
				return fmt.Errorf("config: provider %s model %s: %w", pname, mname, err)
			}
		}
	}
	return nil
}

// validNonNegative reports whether v is a finite non-negative number.
func validNonNegative(v float64) bool {
	return v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// NormalizeCurrency validates and upper-cases an optional ASCII currency code.
func NormalizeCurrency(raw string) (string, error) {
	if err := validateCurrency(raw); err != nil {
		return "", err
	}
	return strings.ToUpper(strings.TrimSpace(raw)), nil
}

// validateCurrency accepts an empty value or a short ASCII currency code.
func validateCurrency(raw string) error {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil
	}
	if v != raw || len(v) > MaxCurrencyLen {
		return fmt.Errorf("invalid currency %q (expected an ASCII code such as USD or EUR)", raw)
	}
	for _, r := range v {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return fmt.Errorf("invalid currency %q (expected an ASCII code such as USD or EUR)", raw)
		}
	}
	return nil
}

// Docs returns English YAML key comments generated from Go doc comments.
func Docs() yconf.DocComments {
	return generatedDocs()
}

// Save writes cfg atomically: settings go to path (config.yaml|json), while
// providers/models/default-model are stored in the sibling models.yaml|json.
func Save(path string, cfg Config, noComments bool) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if path == "" {
		path = DefaultPath(DefaultDir())
	}
	if err := saveModelsFile(path, cfg, noComments); err != nil {
		return err
	}
	return saveSettingsFile(path, cfg, noComments)
}

// SaveModels writes only the models file (providers, default-model/default-ref,
// last-model) sibling to path; the settings file is not created or touched.
func SaveModels(path string, cfg Config, noComments bool) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if path == "" {
		path = DefaultPath(DefaultDir())
	}
	return saveModelsFile(path, cfg, noComments)
}

// SaveSettings writes only the settings file at path (config.yaml/json); the
// sibling models file is not created or touched.
func SaveSettings(path string, cfg Config, noComments bool) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if path == "" {
		path = DefaultPath(DefaultDir())
	}
	return saveSettingsFile(path, cfg, noComments)
}

func saveModelsFile(path string, cfg Config, noComments bool) error {
	if err := os.MkdirAll(filepath.Dir(path), AgentDirPerm); err != nil {
		return fmt.Errorf("config: mkdir: %w", err)
	}
	docs := Docs()
	if noComments {
		docs = yconf.NoComments()
	}
	modelsPath := ModelsPathFor(path)
	mf := ModelsFile{
		DefaultModel: cfg.DefaultModel,
		DefaultRef:   cfg.DefaultRef,
		LastModel:    cfg.LastModel,
		Providers:    cfg.Providers,
	}
	return withConfigLock(modelsPath, func() error {
		if err := updateConfigFileLocked(mf, modelsPath, false, docs, false); err != nil {
			return fmt.Errorf("config: write models %s: %w", modelsPath, err)
		}
		if err := removeModelBoolFlags(modelsPath, cfg); err != nil {
			return fmt.Errorf("config: clean models %s: %w", modelsPath, err)
		}
		if err := removeKeyPaths(modelsPath, "provider", "model", "base-url"); err != nil {
			return fmt.Errorf("config: clean models %s: %w", modelsPath, err)
		}
		if strings.TrimSpace(cfg.LastModel) == "" {
			if err := removeKeyPaths(modelsPath, "last-model"); err != nil {
				return fmt.Errorf("config: clean models %s: %w", modelsPath, err)
			}
		}
		if strings.TrimSpace(cfg.DefaultRef) == "" {
			if err := removeKeyPaths(modelsPath, "default-ref"); err != nil {
				return fmt.Errorf("config: clean models %s: %w", modelsPath, err)
			}
		}
		for pname, p := range cfg.Providers {
			if strings.TrimSpace(p.Proxy) == "" {
				if err := removeKeyPathParts(modelsPath, "providers", pname, "proxy"); err != nil {
					return fmt.Errorf("config: clean models %s: %w", modelsPath, err)
				}
			}
			for mid, m := range p.Models {
				if strings.TrimSpace(m.Proxy) == "" {
					if err := removeKeyPathParts(modelsPath, "providers", pname, "models", mid, "proxy"); err != nil {
						return fmt.Errorf("config: clean models %s: %w", modelsPath, err)
					}
				}
			}
		}
		return nil
	})
}

func saveSettingsFile(path string, cfg Config, noComments bool) error {
	if err := os.MkdirAll(filepath.Dir(path), AgentDirPerm); err != nil {
		return fmt.Errorf("config: mkdir: %w", err)
	}
	docs := Docs()
	if noComments {
		docs = yconf.NoComments()
	}
	settings := cfg
	settings.DefaultModel = ""
	settings.DefaultRef = ""
	settings.LastModel = ""
	settings.Providers = nil
	return withConfigLock(path, func() error {
		if err := migrateConfigFileKeys(path); err != nil {
			return fmt.Errorf("config: migrate legacy keys %s: %w", path, err)
		}
		if err := updateConfigFileLocked(settings, path, false, docs, false); err != nil {
			return fmt.Errorf("config: write %s: %w", path, err)
		}
		if err := stripModelKeys(path); err != nil {
			return fmt.Errorf("config: migrate %s: %w", path, err)
		}
		var clearPaths []string
		if strings.TrimSpace(cfg.Redaction.Policy) == "" {
			clearPaths = append(clearPaths, "redaction.policy")
		}
		if len(cfg.Redaction.Entities) == 0 {
			clearPaths = append(clearPaths, "redaction.entities")
		}
		if len(cfg.Redaction.Allowlist) == 0 {
			clearPaths = append(clearPaths, "redaction.allowlist")
		}
		if len(cfg.Redaction.Tags) == 0 {
			clearPaths = append(clearPaths, "redaction.tags")
		}
		if cfg.Redaction.Markers == nil {
			clearPaths = append(clearPaths, "redaction.markers")
		} else {
			if cfg.Redaction.Markers.Enabled == nil {
				clearPaths = append(clearPaths, "redaction.markers.enabled")
			}
			if cfg.Redaction.Markers.Prefix == "" {
				clearPaths = append(clearPaths, "redaction.markers.prefix")
			}
			if cfg.Redaction.Markers.AsIsPrefix == "" {
				clearPaths = append(clearPaths, "redaction.markers.as-is-prefix")
			}
			if cfg.Redaction.Markers.Close == "" {
				clearPaths = append(clearPaths, "redaction.markers.close")
			}
			if cfg.Redaction.Markers.Escape == "" {
				clearPaths = append(clearPaths, "redaction.markers.escape")
			}
		}
		if strings.TrimSpace(cfg.Redaction.Style) == "" {
			clearPaths = append(clearPaths, "redaction.style")
		}
		if strings.TrimSpace(cfg.Redaction.SurrogateGuard) == "" {
			clearPaths = append(clearPaths, "redaction.surrogate-guard")
		}
		if strings.TrimSpace(cfg.HTTPProxy) == "" {
			clearPaths = append(clearPaths, "http-proxy")
		}
		clearPaths = append(clearPaths, emptyPiConfigPaths(cfg)...)
		if len(clearPaths) > 0 {
			if err := removeKeyPaths(path, clearPaths...); err != nil {
				return fmt.Errorf("config: clean %s: %w", path, err)
			}
		}
		return nil
	})
}

// SaveStore saves cfg into the store directory.
func (s *Store) Save(path string, noComments bool) error {
	cfg, err := s.Load("")
	if err != nil {
		cfg = Default()
	}
	return Save(path, cfg, noComments)
}

// Migrate adds new keys to an existing config file while preserving values
// and YAML comments; a missing file is created.
func Migrate(path string, backup, noComments bool) error {
	if path == "" {
		path = DefaultPath(DefaultDir())
	}
	if err := os.MkdirAll(filepath.Dir(path), AgentDirPerm); err != nil {
		return fmt.Errorf("config: mkdir: %w", err)
	}
	docs := Docs()
	if noComments {
		docs = yconf.NoComments()
	}
	cfg, err := LoadFile(path)
	if err != nil {
		cfg = Default()
	}
	settings := cfg
	settings.DefaultModel = ""
	settings.DefaultRef = ""
	settings.LastModel = ""
	settings.Providers = nil
	return withConfigLock(path, func() error {
		if err := migrateConfigFileKeys(path); err != nil {
			return fmt.Errorf("config: migrate legacy keys %s: %w", path, err)
		}
		if err := updateConfigFileLocked(settings, path, backup, docs, true); err != nil {
			return fmt.Errorf("config: migrate %s: %w", path, err)
		}
		modelsPath := ModelsPathFor(path)
		mf := ModelsFile{
			DefaultModel: cfg.DefaultModel, DefaultRef: cfg.DefaultRef,
			LastModel: cfg.LastModel, Providers: cfg.Providers,
		}
		if err := withConfigLock(modelsPath, func() error {
			if err := updateConfigFileLocked(mf, modelsPath, backup, docs, true); err != nil {
				return fmt.Errorf("config: migrate models %s: %w", modelsPath, err)
			}
			if err := removeKeyPaths(modelsPath, "provider", "model", "base-url"); err != nil {
				return fmt.Errorf("config: clean models %s: %w", modelsPath, err)
			}
			return nil
		}); err != nil {
			return err
		}
		if err := stripModelKeys(path); err != nil {
			return fmt.Errorf("config: migrate %s: %w", path, err)
		}
		return nil
	})
}

// Reset removes config files from dir and returns removed paths.
func Reset(dir string) ([]string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	var removed []string
	for _, name := range []string{ConfigFileName, ConfigAltYAMLName, ConfigJSONName} {
		path := filepath.Join(dir, name)
		if err := os.Remove(path); err == nil {
			removed = append(removed, path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
	}
	return removed, nil
}

// Render returns cfg as YAML (commented) or JSON bytes.
func Render(cfg Config, format string, noComments bool) ([]byte, error) {
	cfg.ProviderAutoResume = cfg.ProviderAutoResume.withDefaults()
	switch strings.ToLower(format) {
	case "", "yaml", "yml":
		docs := Docs()
		if noComments {
			docs = yconf.NoComments()
		}
		return yconf.MarshalYAMLCommented(cfg, docs)
	case "json":
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(data, '\n'), nil
	default:
		return nil, fmt.Errorf("config: unsupported format %q", format)
	}
}

func applyEnv(cfg *Config) {
	provEnv := strings.TrimSpace(os.Getenv("WE_PROVIDER"))
	modelEnv := strings.TrimSpace(os.Getenv("WE_MODEL"))
	if provEnv != "" || modelEnv != "" {
		prov, mod, thinking, _ := ParseModelRef(cfg.DefaultModel)
		if provEnv != "" {
			prov = provEnv
		}
		if modelEnv != "" {
			mod = modelEnv
		}
		if prov != "" && mod != "" {
			ref := prov + "/" + mod
			if thinking != "" && modelEnv == "" {
				ref += ":" + thinking
			}
			cfg.DefaultModel = ref
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_BASE_URL")); v != "" {
		cfg.envBaseURL = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_PERMISSION_MODE")); v != "" {
		cfg.PermissionMode = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_MAX_TOKENS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxTokens = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_MAX_STEPS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxSteps = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_SESSION_DIR")); v != "" {
		cfg.SessionDir = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_LOG_LEVEL")); v != "" {
		cfg.LogLevel = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_THEME")); v != "" {
		cfg.Theme = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_QUIET_STARTUP")); v != "" {
		cfg.QuietStartup = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_SCROLL_LINES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.ScrollLines = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_TPS_WINDOW_SECONDS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.TpsWindowSeconds = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_UI_STATUS_TIMEOUT_SECONDS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.UI.StatusTimeoutSeconds = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_ENABLE_SKILL_COMMANDS")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.EnableSkillCommands = b
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_COMPACTION_ENABLED")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.Compaction.Enabled = b
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_COMPACTION_RESERVE_TOKENS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Compaction.ReserveTokens = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_COMPACTION_KEEP_RECENT_TOKENS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Compaction.KeepRecentTokens = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_LANG")); v != "" {
		cfg.UI.Lang = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_OUTPUT_LEVEL")); v != "" {
		cfg.Output.Level = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_OUTPUT_THINKING")); v != "" {
		cfg.Output.Thinking = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_OUTPUT_TOOLS")); v != "" {
		cfg.Output.Tools = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_OUTPUT_TIMINGS")); v != "" {
		cfg.Output.Timings = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_OUTPUT_PREVIEW_LINES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Output.PreviewLines = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_OUTPUT_THINKING_LINES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Output.ThinkingLines = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_OUTPUT_EXPAND_ALL")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.Output.ExpandAll = b
		}
	}
}

// EOF: "config.go"
