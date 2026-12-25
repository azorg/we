// File: "defaults.go"

package config

// Default values returned by Default and used by CLI/TUI fallbacks.
// Every configuration default is declared here as an immutable constant; no
// default literal is repeated in validation, env handling or user interfaces.
const (
	// DefaultAgentDirName is the fallback agent directory name.
	DefaultAgentDirName = ".we"
	// DefaultPermissionMode is the zero-config fail-closed permission mode.
	DefaultPermissionMode = "chat"
	// DefaultTheme is the built-in TUI color scheme.
	DefaultTheme = "dark"
	// DefaultTuiMode selects the fullscreen alt-screen TUI.
	DefaultTuiMode = "fullscreen"
	// DefaultQuietStartup keeps the startup banner/resources/help visible.
	DefaultQuietStartup = "false"
	// DefaultEnableSkillCommands exposes SKILL.md resources as TUI commands.
	DefaultEnableSkillCommands = true
	// DefaultToolsExpandHome expands a leading ~ in file tool paths to home.
	DefaultToolsExpandHome = true
	// DefaultFullscreenScrollbar shows the fullscreen scrollbar during navigation.
	DefaultFullscreenScrollbar = "auto"
	// DefaultFullscreenScrollbarIdleSeconds is the delay before hiding the auto scrollbar.
	DefaultFullscreenScrollbarIdleSeconds = 5
	// MinFullscreenScrollbarIdleSeconds is the shortest auto-hide delay.
	MinFullscreenScrollbarIdleSeconds = 1
	// MaxFullscreenScrollbarIdleSeconds is the longest auto-hide delay.
	MaxFullscreenScrollbarIdleSeconds = 60
	// DefaultScrollLines is the transcript scroll step per wheel notch and
	// Ctrl+Up/Down.
	DefaultScrollLines = 2
	// DefaultTpsWindowSeconds is the sliding window for the Working tok/s rate.
	DefaultTpsWindowSeconds = 5
	// DefaultDoubleEscapeAction is the action for double Escape on an empty editor.
	DefaultDoubleEscapeAction = "tree"
	// DefaultHideThinkingBlock keeps streaming thinking blocks expanded.
	DefaultHideThinkingBlock = false
	// DefaultOutputLevel is the default transcript verbosity level.
	DefaultOutputLevel = "normal"
	// DefaultOutputThinking inherits reasoning visibility from the level.
	DefaultOutputThinking = "inherit"
	// DefaultOutputTools inherits tool visibility from the level.
	DefaultOutputTools = "inherit"
	// DefaultOutputTimings shows the summary line and tool durations.
	DefaultOutputTimings = "steps+tools"
	// DefaultOutputPreviewLines is the default tool-result head line count.
	DefaultOutputPreviewLines = 8
	// DefaultOutputThinkingLines is the default reasoning head line count.
	DefaultOutputThinkingLines = 4
	// DefaultOutputExpandAll starts with collapsed blocks by default.
	DefaultOutputExpandAll = false
	// DefaultMouse enables SGR mouse reporting.
	DefaultMouse = true
	// DefaultCompactionEnabled enables automatic context compaction.
	DefaultCompactionEnabled = true
	// DefaultCompactionReserveTokens is the context window reserve kept for a response.
	DefaultCompactionReserveTokens = 16384
	// DefaultCompactionKeepRecentTokens keeps the default recent-message budget (0=default).
	DefaultCompactionKeepRecentTokens = 0
	// DefaultCompactionBranchSummary disables branch summaries by default.
	DefaultCompactionBranchSummary = false
	// DefaultBranchSummaryReserveTokens reserves prompt/response tokens for branch summaries.
	DefaultBranchSummaryReserveTokens = 16384
	// DefaultLang is the default TUI language selector.
	DefaultLang = "en"
	// DefaultProjectTrust asks before trusting an untrusted project.
	DefaultProjectTrust = "ask"
	// DefaultSubagentMaxDepth allows one subagent level (no nesting).
	DefaultSubagentMaxDepth = 1
	// DefaultMaxTokens limits one model response; aligned with the
	// new-model wizard default so long answers fit without truncation.
	DefaultMaxTokens = 32768
	// DefaultMaxSteps is the default step checkpoint interval (ADR-0033).
	DefaultMaxSteps = 100
	// DefaultAutoContinueAtUsageLimit keeps usage-limit auto-wait opt-in.
	DefaultAutoContinueAtUsageLimit = false
	// DefaultLogLevel is the default diagnostic logger level.
	DefaultLogLevel = "info"
	// DefaultStrictConfig treats unknown keys as warnings by default.
	DefaultStrictConfig = false
	// DefaultWizardProvider is the initial provider name suggested by the wizard.
	DefaultWizardProvider = "local"
	// DefaultWizardAPI is the default API type suggested by the wizard.
	DefaultWizardAPI = "ollama"
	// DefaultWizardBaseURL is the default local endpoint suggested by the wizard.
	DefaultWizardBaseURL = "http://localhost:11434"
	// DefaultWizardPricing is the default pricing choice in the wizard.
	DefaultWizardPricing = "3"
	// DefaultWizardCurrency is the default pricing currency code.
	DefaultWizardCurrency = "USD"
	// DefaultWizardSave is the default save/default-model answer.
	DefaultWizardSave = "Y"
	// DefaultWizardContextWindow is the new-model context window suggested by
	// the wizard.
	DefaultWizardContextWindow = 131072
	// DefaultWizardMaxTokens is the new-model output limit suggested by the wizard.
	DefaultWizardMaxTokens = 32768
	// DefaultBashTimeoutMS is the default shell command timeout in milliseconds.
	DefaultBashTimeoutMS = 30000
	// DefaultBashMaxOutputBytes caps captured shell output in bytes.
	DefaultBashMaxOutputBytes = 65536
	// DefaultReadMaxBytes caps bytes read by the read tool.
	DefaultReadMaxBytes = 262144
	// DefaultSearchMaxLines caps grep matches.
	DefaultSearchMaxLines = 200
	// DefaultLLMTimeoutSeconds is the default provider HTTP timeout in seconds.
	DefaultLLMTimeoutSeconds = 90
	// DefaultLLMHeaderMaxMs is the default cap for escalated stream header timeout in milliseconds.
	DefaultLLMHeaderMaxMs = 300000
	// DefaultExtensionTimeoutSeconds is the default extension start/invoke timeout.
	DefaultExtensionTimeoutSeconds = 5
	// DefaultSessionMaxTokens means no per-session token cap.
	DefaultSessionMaxTokens = 0
	// DefaultSessionMaxCost means no per-session cost cap.
	DefaultSessionMaxCost = 0
	// DefaultSessionMaxDurationSeconds means no per-session duration cap.
	DefaultSessionMaxDurationSeconds = 0
	// DefaultParallelSubagents limits concurrent subagent tool calls.
	DefaultParallelSubagents = 4
	// DefaultBashMemoryMB means no shell memory cap.
	DefaultBashMemoryMB = 0
	// DefaultBashProcessMax means no shell process count cap.
	DefaultBashProcessMax = 0
	// DefaultBashFileSizeMB means no shell file size cap.
	DefaultBashFileSizeMB = 0
	// DefaultRedactionPolicy is the default redaction handling policy.
	DefaultRedactionPolicy = "ask"
	// DefaultRedactionMarkersEnabled enables explicit inline masking markers.
	DefaultRedactionMarkersEnabled = true
	// DefaultRedactionMarkerPrefix opens an inline masking marker.
	DefaultRedactionMarkerPrefix = "#hide["
	// DefaultRedactionMarkerAsIsPrefix opens an inline exemption marker.
	DefaultRedactionMarkerAsIsPrefix = "#as-is["
	// DefaultRedactionMarkerClose closes an inline masking marker.
	DefaultRedactionMarkerClose = "]"
	// DefaultRedactionMarkerEscape escapes a literal marker sequence.
	DefaultRedactionMarkerEscape = `\`
	// DefaultRetryEnabled enables bounded transient provider retries.
	DefaultRetryEnabled = true
	// DefaultRetryMaxRetries is the default extra provider retry count.
	DefaultRetryMaxRetries = 2
	// DefaultRetryBaseDelayMs is the default first retry delay in milliseconds.
	DefaultRetryBaseDelayMs = 500
	// DefaultRetryMaxDelayMs bounds server-requested retry delays in milliseconds.
	DefaultRetryMaxDelayMs = 60000
	// DefaultRetryMaxAgentDelayMs bounds agent usage-limit waits in milliseconds.
	DefaultRetryMaxAgentDelayMs = 60000
	// DefaultSteeringMode delivers queued steering prompts one at a time.
	DefaultSteeringMode = "one-at-a-time"
	// DefaultFollowUpMode delivers queued follow-up prompts one at a time.
	DefaultFollowUpMode = "one-at-a-time"
	// DefaultTreeFilterMode is the default /tree filter preset.
	DefaultTreeFilterMode = "default"
	// DefaultFullscreenExitOutput prints the transcript after leaving fullscreen.
	DefaultFullscreenExitOutput = "transcript"
	// DefaultFullscreenCopyOnSelect enables copy-on-select in fullscreen mode.
	DefaultFullscreenCopyOnSelect = true
	// DefaultFullscreenWheelScrollLines uses the configured scroll-lines step.
	DefaultFullscreenWheelScrollLines = "auto"
	// DefaultEditorPaddingX is the default horizontal editor padding.
	DefaultEditorPaddingX = 0
	// DefaultOutputPad is the default horizontal transcript padding.
	DefaultOutputPad = 1
	// DefaultAutocompleteMaxVisible is the default autocomplete dropdown height.
	DefaultAutocompleteMaxVisible = 5
	// DefaultShowHardwareCursor keeps the hardware cursor hidden unless enabled.
	DefaultShowHardwareCursor = false
	// DefaultClearOnShrink keeps terminal shrink clearing disabled.
	DefaultClearOnShrink = false
	// DefaultShowTerminalProgress disables terminal progress indicators.
	DefaultShowTerminalProgress = false
	// DefaultHTTPIdleTimeoutMs is the default HTTP idle timeout in milliseconds.
	DefaultHTTPIdleTimeoutMs = "300000"
	// DefaultShowImages enables inline terminal image output.
	DefaultShowImages = true
	// DefaultImagesAutoResize resizes large images for model compatibility.
	DefaultImagesAutoResize = true
	// DefaultImagesBlockImages allows sending images to LLM providers.
	DefaultImagesBlockImages = false
	// DefaultMarkdownCodeBlockIndent is the default code block indentation.
	DefaultMarkdownCodeBlockIndent = "  "
	// DefaultMarkdownMermaid renders Mermaid diagrams in the streaming mode.
	DefaultMarkdownMermaid = "streaming"
	// DefaultTerminalImageWidthCells is the maximum inline image width
	// (0 means the available transcript width; small images keep their natural size).
	DefaultTerminalImageWidthCells = 0
)

// EOF: "defaults.go"
