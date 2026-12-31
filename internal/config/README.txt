package config // import "github.com/azorg/we/internal/config"

Package config implements We Extend zero-config configuration and auth.

Defaults work without any config file. YAML is the default format and JSON is
supported through yconf; the effective configuration follows the order flags >
env > config file > defaults. API keys are stored separately in ~/.we/auth.yaml
(or auth.json, 0600), never in config files or logs.

CONSTANTS

const (
	// RedactionPolicyAsk asks the user before sending suspicious candidates.
	RedactionPolicyAsk = "ask"

	// RedactionPolicyMask masks suspicious candidates silently.
	RedactionPolicyMask = "mask"

	// RedactionPolicySend sends suspicious candidates without masking.
	RedactionPolicySend = "send"
)
    RedactionConfig controls sensitive-data masking sent to LLM providers.
    Redaction policy values.

const (
	// MinScrollLines is the minimum transcript scroll step.
	MinScrollLines = 1

	// MaxScrollLines is the maximum transcript scroll step.
	MaxScrollLines = 8

	// MinTpsWindowSeconds is the minimum Working tokens/sec window.
	MinTpsWindowSeconds = 1

	// MaxTpsWindowSeconds is the maximum Working tokens/sec window.
	MaxTpsWindowSeconds = 60

	// MinUIStatusTimeoutSeconds is the minimum extension status timeout (0 disables auto-hide).
	MinUIStatusTimeoutSeconds = 0

	// MaxUIStatusTimeoutSeconds is the maximum extension status timeout.
	MaxUIStatusTimeoutSeconds = 3600

	// MinIndexQuotaMB is the minimum per-provider index database quota in MiB.
	MinIndexQuotaMB = 1

	// MaxIndexQuotaMB is the maximum per-provider index database quota in MiB.
	MaxIndexQuotaMB = 8192

	// MaxIndexProviderList caps the index.priority and index.disabled entries.
	MaxIndexProviderList = 64

	// MinSubagentMaxDepth is the minimum nested subagent depth.
	MinSubagentMaxDepth = 1

	// MinEditorPaddingX is the minimum horizontal editor padding.
	MinEditorPaddingX = 0

	// MaxEditorPaddingX is the maximum horizontal editor padding.
	MaxEditorPaddingX = 3

	// MinAutocompleteMaxVisible is the minimum visible autocomplete item count.
	MinAutocompleteMaxVisible = 3

	// MaxAutocompleteMaxVisible is the maximum visible autocomplete item count.
	MaxAutocompleteMaxVisible = 20

	// MaxFullscreenWheelScrollLines is the maximum fullscreen wheel scroll step.
	MaxFullscreenWheelScrollLines = 100

	// MinPositiveLimit is the minimum value for positive resource limits.
	MinPositiveLimit = 1

	// MinOutputLines is the minimum output head preview line count.
	MinOutputLines = 1

	// MaxOutputLines is the maximum output head preview line count.
	MaxOutputLines = 100

	// ConfigFileName is the default YAML configuration file name.
	ConfigFileName = "config.yaml"

	// ConfigAltYAMLName is the alternate YAML configuration file name.
	ConfigAltYAMLName = "config.yml"

	// ConfigJSONName is the JSON configuration file name.
	ConfigJSONName = "config.json"

	// ModelsFileName is the default YAML models file name.
	ModelsFileName = "models.yaml"

	// ModelsAltYAMLName is the alternate YAML models file name.
	ModelsAltYAMLName = "models.yml"

	// ModelsJSONName is the JSON models file name.
	ModelsJSONName = "models.json"

	// YAMLIndent is the generated YAML indentation width.
	YAMLIndent = 2

	// MaxCurrencyLen caps an explicit currency code.
	MaxCurrencyLen = 16

	// TokenKiloMultiplier converts a K suffix.
	TokenKiloMultiplier = 1000.0

	// TokenMillionMultiplier converts an M suffix.
	TokenMillionMultiplier = 1000000.0

	// ProbeTimeout bounds the setup-wizard connectivity probe.
	ProbeTimeout = 800 * time.Millisecond

	// ProbeServerErrorMin is the first HTTP status treated as a server error.
	ProbeServerErrorMin = 500

	// ConfigFilePerm is the default mode for rewritten config files.
	ConfigFilePerm = 0o640

	// AgentDirPerm is the mode for agent and configuration directories.
	AgentDirPerm = 0o700

	// ConfigDirPerm is the mode for config parent directories created by CLI init.
	ConfigDirPerm = 0o750

	// SecretFilePerm is the mode for files containing credentials.
	SecretFilePerm = 0o600

	// WizardMaskedSecret replaces an entered secret in wizard echo lines.
	WizardMaskedSecret = "********"
)
    Immutable configuration contract constants: validation bounds, format names,
    file permissions and parser thresholds.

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

	// DefaultFullscreenScrollbar keeps the fullscreen scrollbar always visible.
	DefaultFullscreenScrollbar = "always"

	// DefaultScrollLines is the transcript scroll step per wheel notch and
	// Ctrl+Up/Down.
	DefaultScrollLines = 2

	// DefaultTpsWindowSeconds is the sliding window for the Working tok/s rate.
	DefaultTpsWindowSeconds = 5

	// DefaultUIStatusTimeoutSeconds is the default auto-hide time for extension status lines.
	DefaultUIStatusTimeoutSeconds = 5

	// DefaultIndexQuotaMB is the default per-provider index database quota in MiB.
	DefaultIndexQuotaMB = 64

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
    Default values returned by Default and used by CLI/TUI fallbacks. Every
    configuration default is declared here as an immutable constant; no default
    literal is repeated in validation, env handling or user interfaces.

const (
	// DefaultModelLast selects the last user-selected model, falling back to
	// the default model when it is absent or unavailable.
	DefaultModelLast = "last"

	// DefaultModelDefault selects the explicit default model or the built-in one.
	DefaultModelDefault = "default"

	// DefaultModelAuto selects the first available configured model in
	// deterministic provider/model order.
	DefaultModelAuto = "auto"
)
    Special default-model selectors (REQ-CFG-012).

const (
	// BranchConfig maps to config.yaml.
	BranchConfig = "config"

	// BranchModels maps to models.yaml.
	BranchModels = "models"

	// BranchKeys maps to keybindings.yaml.
	BranchKeys = "keys"

	// BranchMCP maps to mcp.yaml.
	BranchMCP = "mcp"

	// BranchPermissions maps to permissions.yaml.
	BranchPermissions = "permissions"

	// BranchTrust maps to trust.yaml.
	BranchTrust = "trust"

	// BranchAuth maps to auth.yaml.
	BranchAuth = "auth"

	// BranchRedaction maps to redaction.yaml.
	BranchRedaction = "redaction"
)
    Branch names are the top-level configuration/state files; config.yaml,
    models.yaml, keybindings.yaml, mcp.yaml, permissions.yaml, trust.yaml and
    auth.yaml form the static menu tree, redaction.yaml has a dynamic tree.

const RedactionPolicyFileName = "redaction.yaml"
    RedactionPolicyFileName stores user-owned project-scope redaction policies.

const RedactionTemplatesFileName = "redaction-templates.yaml"
    RedactionTemplatesFileName is the user-editable redaction template library
    in the effective agent directory. When it exists, it replaces the embedded
    library as the base library (editing/deleting templates works directly);
    when absent, the embedded library is used.


VARIABLES

var BranchFiles = map[string]string{
	BranchConfig:      ConfigFileName,
	BranchModels:      ModelsFileName,
	BranchKeys:        "keybindings.yaml",
	BranchMCP:         "mcp.yaml",
	BranchPermissions: "permissions.yaml",
	BranchTrust:       "trust.yaml",
	BranchAuth:        "auth.yaml",
	BranchRedaction:   RedactionPolicyFileName,
}
    BranchFiles maps each menu branch to its configuration/state file name.

var ErrFlowCancelled = errors.New("cancelled")
    ErrFlowCancelled reports that an interactive wizard or setup prompt was
    cancelled by the user without applying changes.


FUNCTIONS

func ApplyDefaultPermissions(perms map[string]any, defaults []string) map[string]any
    ApplyDefaultPermissions merges configured default capability names into
    manifest permissions. Manifest entries win; defaults only add absent
    recognized capability keys and never widen to unknown names.

func ApplySetupKey(c *Config, key, raw string, themes []string) error
    ApplySetupKey validates and applies one canonical configuration key.

func AreaNames() []string
    AreaNames returns all area names in display order.

func AreaOverview() string
    AreaOverview renders the area selection overview text.

func AreaPromptChoices() []string
    AreaPromptChoices returns the area names plus show/reload/cancel actions.

func AreaSuggestionSuffix(input string) string
    AreaSuggestionSuffix returns a "Did you mean" hint for an unknown area.

func AuthPath(dir string) string
    AuthPath returns the existing auth file path in dir (YAML preferred,
    JSON accepted as the second format), or the default auth.yaml path.

func BranchFile(branch string) (string, bool)
    BranchFile returns the configuration/state file name for a branch.

func BuildMenuTree() *menu.Tree
    BuildMenuTree constructs the schema-addressed configuration menu tree.

func BuildRedactionMenuTree(dir, workspace string) *menu.Tree
    BuildRedactionMenuTree constructs the schema-addressed menu tree of
    redaction.yaml: the command operations plus one projects.<workspace>.policy
    leaf for every stored workspace and for the current workspace (D-130 §5.2).

func CanonicalConfigKey(key string) string
    CanonicalConfigKey resolves legacy camelCase/snake_case option paths to
    their canonical kebab-case form. Unknown paths are returned unchanged.

func CapabilityPermissionNames() []string
    CapabilityPermissionNames lists the capability names recognized by the
    extension runtimes and host capability bridge.

func ConfigOptionKeys() []string
    ConfigOptionKeys returns the sorted list of config.yaml option keys the
    menu source can read, set and unset. Keys are branch-relative (for example
    "theme" or "ui.lang"), matching the "<path>" of /config and we config.

func DefaultDir() string
    DefaultDir returns the agent directory (WE_AGENT_DIR or ~/.we).

func DefaultKeybindings() map[string][]string
    DefaultKeybindings returns a copy of the built-in default key bindings for
    the current platform.

func DefaultPath(dir string) string
    DefaultPath returns the default config file path in dir.

func DefaultThemeChoices() []string
    DefaultThemeChoices returns the sorted built-in theme names.

func DeleteAPIKey(dir, provider string) error
    DeleteAPIKey removes stored credentials for provider.

func Docs() yconf.DocComments
    Docs returns English YAML key comments generated from Go doc comments.

func EffectiveRedactionLibraries(c Config, dir string) (useEmbedded bool, libraries []string)
    EffectiveRedactionLibraries resolves the base redaction library: when the
    settings-directory templates file exists it becomes the base instead of
    the embedded library (useEmbedded=false) and configured extra libraries are
    merged over it; otherwise the embedded library is the base and configured
    extra libraries are merged over the embedded library.

func EffectiveRedactionPolicy(cfg Config, dir, workspace string) string
    EffectiveRedactionPolicy resolves the effective policy for workspace:
    the user configuration is narrowed by the project config (already loaded)
    and then overridden by the user-owned project-scope decision, if present.

func EffectiveRedactionPolicySource(cfg Config, dir, workspace string) (string, string)
    EffectiveRedactionPolicySource resolves the effective policy for workspace
    and reports the layer it came from: "project" when the user-owned project
    store overrides the base policy, otherwise "user".

func ExpandUserPath(raw string) string
    ExpandUserPath expands a leading ~ or ~/ component to the user home
    directory and trims surrounding whitespace.

func Find(dir string) string
    Find returns the first existing config file in dir or "".

func FormatIntMap(values map[string]int) string
    FormatIntMap formats a string->int map in stable key order.

func FormatRedactionTags(tags map[string]string) string
    FormatRedactionTags formats a redaction tag map in stable order.

func HasAPIKey(dir, provider string) (bool, error)
    HasAPIKey reports whether credentials are stored for provider.

func IsDefaultModelSpecial(ref string) bool
    IsDefaultModelSpecial reports whether ref is last, default or auto.

func IsKeyAction(action string) bool
    IsKeyAction reports whether action is a known configurable action id.

func IsWSL(goos string, getenv func(string) string, procVersion func() ([]byte, error)) bool
    IsWSL reports whether the process runs inside Windows Subsystem for Linux.
    The WSL environment markers are only set in shells started through wsl.exe;
    systemd services and other launchers lack them, so the kernel release is the
    fallback (same rule as pi's isWSL()).

func KeyActionDesc(action string) string
    KeyActionDesc returns the human description of a keybinding action.

func KeyActionDescriptions() map[string]string
    KeyActionDescriptions returns a copy of the action description map.

func KeyActions() []string
    KeyActions returns the ordered configurable keybinding actions.

func KeybindingsPath() string
    KeybindingsPath returns the effective keybindings file path.

func KeybindingsPathForDir(dir string) string
    KeybindingsPathForDir returns the effective keybindings file path in dir.

func LoadAPIKey(dir, provider string) (string, error)
    LoadAPIKey returns the stored API key for provider from auth.yaml/auth.json.

func LoadOAuthToken(dir, name string) (string, bool, error)
    LoadOAuthToken returns a stored OAuth access token for name.

func MCPConfig(dir, path, scope, workspace string) (mcp.Config, error)
    MCPConfig loads the MCP configuration addressed by the --path/--scope/
    --project options (W-REQ-15): an explicit path or a scope selects one file;
    the default merges the user file with the project overlay.

func MCPTargetPath(dir, path, scope, workspace string) string
    MCPTargetPath resolves the MCP configuration file addressed by the
    --path/--scope/--project options (W-REQ-15): an explicit path wins, then the
    project scope overlay (.we/mcp.yaml of the workspace), then the user file in
    dir.

func ManagedModeError(mode string) string
    ManagedModeError reports a managed-policy cap conflict for a mode.

func MatchModelPattern(pattern string, entry ModelEntry) bool
    MatchModelPattern reports whether one --models pattern matches entry.
    Patterns accept provider/model or model globs (*, ?), exact or fuzzy
    case-insensitive names, and an optional :thinking suffix which is ignored
    for matching.

func MergeDefaultTools(base, overrides []string) []string
    MergeDefaultTools combines a base default-tools selection with CLI overrides
    using pi-compatible merge rules: plain overrides replace the base, while
    +name/-name overrides adjust the inherited base selection.

func Migrate(path string, backup, noComments bool) error
    Migrate adds new keys to an existing config file while preserving values and
    YAML comments; a missing file is created.

func MigrateLegacyKeys(path string) error
    MigrateLegacyKeys performs a one-shot rewrite of legacy configuration keys
    in path. It is exported for CLI migration tools and tests.

func ModelsPath(dir string) string
    ModelsPath returns the models configuration file path in dir (YAML default,
    JSON second/legacy).

func ModelsPathFor(configPath string) string
    ModelsPathFor returns the models file sibling to configPath.

func NormalizeCurrency(raw string) (string, error)
    NormalizeCurrency validates and upper-cases an optional ASCII currency code.

func NormalizeDefaultModelSpecial(ref string) (string, bool)
    NormalizeDefaultModelSpecial returns the canonical special selector value.

func NormalizeDefaultPermissions(raw []string) ([]string, []string)
    NormalizeDefaultPermissions validates configured default capability names,
    returning the recognized lowercase names and a warning for each unknown
    entry (unknown names are never granted).

func NormalizeKeyName(key string) string
    NormalizeKeyName canonicalizes a key combo: lowercase, aliases (esc/return)
    and modifier order (ctrl, alt, shift, super). This lets users write
    shift+ctrl+p or ctrl+shift+p interchangeably.

func NormalizeSetupValue(key, raw string, st SetupState) (string, error)
    NormalizeSetupValue validates and canonicalizes a value for a config key.

func ParamMatches(param SetupParamDef, raw string) bool
    ParamMatches reports whether raw names the parameter by name or key.

func ParamNames(area SetupAreaDef) string
    ParamNames returns the comma-separated parameter names of an area.

func ParseBool(key, raw string) (bool, error)
func ParseEnum(key, raw string, allowed []string) (string, error)
    ParseEnum normalizes raw to one of allowed (case-insensitive).

func ParseFloat(key, raw string) (float64, error)
    ParseFloat parses a non-negative float.

func ParseInt(key, raw string, min int, nonNegative bool) (int, error)
    ParseInt parses a signed integer with a lower bound.

func ParseIntMap(key, raw string) (map[string]int, error)
    ParseIntMap parses key=value comma-separated integer pairs.

func ParseKeybindingList(action, raw string) ([]string, error)
    ParseKeybindingList parses and normalizes a keybinding list for an action.

func ParseModelPatterns(raw string) []string
    ParseModelPatterns splits a comma-separated --models pattern list and trims
    empty entries.

func ParseModelRef(ref string) (provider, model, thinking string, err error)
    ParseModelRef parses provider/model[:thinking].

func ParseRedactionTags(raw string) map[string]string
    ParseRedactionTags parses literal:TAG or key=value lists into a tag map.

func ParseTokenCount(raw string) (int, error)
    ParseTokenCount parses a token count or human-readable size such as
    "1000000", "130K" or "1M". K/M suffixes are case-insensitive and may be
    fractional (e.g. 1.5M); a zero value is allowed for clearing limits.

func ProbeEndpoint(baseURL string) (bool, string)
    ProbeEndpoint performs a short unauthenticated HTTP GET against baseURL and
    reports reachability without sending credentials. It is used by the setup
    wizard connection check (REQ-CFG-007).

func ProjectRedactionPolicy(dir, workspace string) (string, error)
    ProjectRedactionPolicy returns the user-owned project policy for workspace
    or "".

func RecordLastModel(dir, ref string) error
    RecordLastModel persists ref as the last user-selected model in the models
    file under dir. default-model: last resolves it on later launches.

func RedactionPolicyPath(dir string) string
    RedactionPolicyPath returns the user-owned project policy store path.

func RedactionTemplatesPath(dir string) string
    RedactionTemplatesPath returns the settings-directory path of the editable
    redaction template library.

func Render(cfg Config, format string, noComments bool) ([]byte, error)
    Render returns cfg as YAML (commented) or JSON bytes.

func Reset(dir string) ([]string, error)
    Reset removes config files from dir and returns removed paths.

func ResetProjectRedactionPolicy(dir, workspace string) error
    ResetProjectRedactionPolicy removes the project-scope decision for
    workspace.

func ResolveAPIKey(r Resolved, dir string) (string, error)
    ResolveAPIKey returns the credential for a resolved model using the order:
    explicit env var (APIKeyEnv), conventional env var, auth.json entry.
    Local providers that do not require credentials may return an empty key.

func Save(path string, cfg Config, noComments bool) error
    Save writes cfg atomically: settings go to path (config.yaml|json), while
    providers/models/default-model are stored in the sibling models.yaml|json.

func SaveAPIKey(dir, provider, key string) error
    SaveAPIKey stores a provider API key in the auth file (0600). New stores
    default to YAML; an existing JSON file keeps its format.

func SaveAuthEntry(dir, provider, typ, secret string) error
    SaveAuthEntry stores a credential of type api_key or oauth without returning
    or logging the secret.

func SaveModels(path string, cfg Config, noComments bool) error
    SaveModels writes only the models file (providers,
    default-model/default-ref, last-model) sibling to path; the settings file is
    not created or touched.

func SaveOAuthToken(dir, name, accessToken string) error
    SaveOAuthToken stores an MCP/provider OAuth access token (type oauth) in the
    auth store with 0600 permissions, preserving the file format.

func SaveSettings(path string, cfg Config, noComments bool) error
    SaveSettings writes only the settings file at path (config.yaml/json);
    the sibling models file is not created or touched.

func ScrollLineChoices() []string
    ScrollLineChoices returns the allowed scroll-lines values as strings.

func SetProjectRedactionPolicy(dir, workspace, policy string) error
    SetProjectRedactionPolicy stores a project-scope decision for workspace.

func SetupChoices(param SetupParamDef, st SetupState) []string
    SetupChoices returns completion choices for one parameter.

func SetupConfigValue(cfg Config, key string) string
    SetupConfigValue returns a canonical string representation of a config key.

func SetupCurrentValue(key string, st SetupState) string
    SetupCurrentValue returns the effective value shown as the default answer.

func SetupStepEcho(step SetupStep, val string) string
    SetupStepEcho formats an answered area wizard line.

func SetupStepPrompt(step SetupStep) string
    SetupStepPrompt renders the prompt for one area wizard step.

func SplitList(raw string) []string
    SplitList splits a comma-separated list; none/-/empty yield nil.

func UnsetSetupKey(c *Config, key string) error
    UnsetSetupKey resets one canonical configuration key to its default value.

func UseWindowsKeybindings(goos string, getenv func(string) string, procVersion func() ([]byte, error)) bool
    UseWindowsKeybindings reports whether the Windows default key bindings
    apply: native Windows or WSL (pi useWindowsKeybindings()).

func ValidateDefaultTools(entries []string) error
    ValidateDefaultTools validates pi-compatible default-tools entries.

func ValidateKeybindingCombo(norm string) error
    ValidateKeybindingCombo validates a normalized key combination.

func WizardChoices(key string, providers ...string) []string
    WizardChoices returns Tab-completion candidates for one wizard step. The
    provider step returns the supplied configured provider names (deduplicated
    and sorted) so Tab can cycle through them without blocking new provider IDs.

func WizardDefaults(cfg Config, modelRef string) map[string]string
    WizardDefaults builds the default wizard answers for the supplied
    configuration and current model reference so Enter keeps existing values and
    edits update only changed fields.

func WizardEcho(prompt, key, val string) string
    WizardEcho formats one answered wizard line; API keys, proxy passwords and
    other secret values are never echoed.

func WizardPrompt(key, def string) string
    WizardPrompt renders the prompt for one wizard step, showing the effective
    default/current value when one exists.


TYPES

type AuthStatusEntry struct {
	// Provider is the credential entry name.
	Provider string `json:"provider"`

	// Type is the credential type (api_key or oauth).
	Type string `json:"type"`

	// Present reports whether a non-empty secret is stored.
	Present bool `json:"present"`
}
    AuthStatusEntry describes one stored credential without exposing its secret.

func AuthStatus(dir string) ([]AuthStatusEntry, error)
    AuthStatus returns sorted credential status rows without secret values.

func GetAuthStatus(dir, provider string) (AuthStatusEntry, bool, error)
    GetAuthStatus returns the credential status row for provider, if present.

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
    BranchSummaryConfig configures branch summarization behavior.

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
    CompactionConfig controls context compaction thresholds.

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

	// Has unexported fields.
}
    Config is the effective user configuration for we.

func Default() Config
    Default returns zero-config defaults.

func Load(path string) (Config, error)
    Load reads effective configuration: defaults + config file + env overrides.
    A missing file is not an error (zero-config).

func LoadFile(path string) (Config, error)
    LoadFile reads configuration without applying environment overrides.
    It is used by the configuration service so env values are never persisted.

func LoadWorkspace(path, workspace string, trusted bool) (Config, error)
    LoadWorkspace reads effective configuration for a workspace with the
    precedence flags > env > project > user > defaults (D-34). Project overlay
    files (.we/config.yaml and .we/models.yaml) are loaded only when trusted;
    project security settings (permission-mode, redaction) can only narrow the
    effective user settings.

func (c *Config) AddModel(provider, id string, m Model) error
    AddModel adds a model entry to an existing provider.

func (c *Config) AddProvider(name string, p Provider) error
    AddProvider adds a new provider to the configuration.

func (c Config) DefaultModelRef() (string, error)
    DefaultModelRef resolves default-model (including last/default/auto) into a
    concrete provider/model[:thinking] reference.

func (c Config) EffectiveAgentDir() string
    EffectiveAgentDir returns the effective agent directory: WE_AGENT_DIR (also
    set by --agent-dir) wins, then paths.agent-dir, then the default ~/.we.
    The configuration file location itself is unchanged by paths.agent-dir.

func (c Config) EffectiveDefaultThinkingLevel(provider, model string) string
    EffectiveDefaultThinkingLevel returns the configured default or per-model
    thinking level for provider/model, normalized to a canonical value.

func (c Config) EffectiveExtensionDir() string
    EffectiveExtensionDir returns the effective user extension discovery
    directory: extensions.dir > paths.extension-dir > <agentDir>/ext.

func (c Config) EffectiveModelPatterns() []string
    EffectiveModelPatterns returns the configured model cycling patterns.

func (c Config) EffectiveSessionDir() string
    EffectiveSessionDir returns the effective configured session directory with
    precedence config.session-dir > sessions.dir > paths.session-dir > empty.

func (c Config) EffectiveThinkingMode() string
    EffectiveThinkingMode returns the effective reasoning visibility taking the
    legacy hide-thinking-block key into account (explicit output.thinking wins).

func (c Config) EffectiveToolsMode() string
    EffectiveToolsMode returns the effective tool visibility override.

func (c Config) IsRuntimeProvider(name string) bool
    IsRuntimeProvider reports whether name is a runtime-only provider registered
    in memory (for example "we" for the we/minillm pseudo-model).

func (c Config) ListModels() []ModelEntry
    ListModels returns sorted configured models.

func (c Config) ListProviders() []ProviderInfo
    ListProviders returns sorted provider rows.

func (c *Config) MutateModel(ref string, fn func(*Model) error) error
    MutateModel resolves ref, applies fn to the explicit provider/model entry,
    and stores the updated model back into the configuration.

func (c *Config) Normalize()
    Normalize fills compatibility fields and canonical API aliases in place.

func (c *Config) NormalizeExtended()
    NormalizeExtended canonicalizes pi-compatible configuration values.

func (c *Config) PatchModelEnergy(ref string, patch EnergyPatch) error
    PatchModelEnergy applies patch to an explicit configured model.

func (c Config) ProviderNames() []string
    ProviderNames returns the sorted names of configured providers.

func (c *Config) ProvidersMap() map[string]Provider
    ProvidersMap returns the provider map, allocating it when nil.

func (c *Config) RemoveModel(provider, id string) error
    RemoveModel removes a model entry that is not referenced as default.

func (c *Config) RemoveProvider(name string) error
    RemoveProvider removes a provider that is not referenced as default.

func (c Config) Resolve(ref string) (Resolved, error)
    Resolve resolves a model reference (empty uses default-model) into a full
    provider/model/API selection.

func (c Config) ResolveResources() ResolvedResources
    ResolveResources resolves the effective local resource locations from the
    configuration. Non-local package/source specs are skipped with warnings.

func (c Config) RetryClientPolicy() (enabled bool, maxRetries int, baseDelay time.Duration)
    RetryClientPolicy returns the configured provider retry policy.

func (c *Config) SetDefaultModel(ref string) error
    SetDefaultModel sets default-model (provider/model[:thinking], last,
    default or auto) and preserves the explicit default reference in default-ref
    when a selector is selected.

func (c Config) ToolSelectionSpecs() ([]string, error)
    ToolSelectionSpecs returns the combined tool selection specifications from
    tools.default-tools, tools.allow and tools.deny.

func (c *Config) UpdateModel(provider, id string, m Model) error
    UpdateModel replaces an existing model entry.

func (c *Config) UpdateProvider(name string, p Provider) error
    UpdateProvider replaces fields of an existing provider.

func (c Config) Validate() error
    Validate checks configuration values.

type EnergyPatch struct {
	// Clear resets power-watts, energy-price-kwh and energy-j-per-token to zero.
	Clear bool

	// PowerWatts, EnergyPriceKWh and EnergyJPerToken set fields when non-nil.
	PowerWatts      *float64
	EnergyPriceKWh  *float64
	EnergyJPerToken *float64

	// Currency optionally updates the model currency code.
	Currency *string
}
    EnergyPatch describes optional changes to a model's local energy fields.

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
    ExtensionsConfig controls extension discovery sources and default policy.

type ImagesConfig struct {
	// AutoResize resizes large images for model compatibility (default true).
	AutoResize bool `yaml:"auto-resize" json:"auto-resize"`

	// BlockImages prevents images from being sent to LLM providers (default false).
	BlockImages bool `yaml:"block-images" json:"block-images"`
}
    ImagesConfig controls image attachment handling.

type IndexConfig struct {
	// QuotaMB is the private index store quota in MiB for all providers of one workspace root, including sidecar files (1..8192, default 64).
	QuotaMB int `yaml:"quota-mb" json:"quota-mb"`

	// Priority lists index provider ids in explicit preference order (at most 64 entries, no duplicates).
	Priority []string `yaml:"priority,omitempty" json:"priority,omitempty"`

	// Disabled lists index provider ids that stay registered but are never selected (at most 64 entries, no duplicates).
	Disabled []string `yaml:"disabled,omitempty" json:"disabled,omitempty"`
}
    IndexConfig configures workspace index providers and the private index
    store.

type Keybindings struct {
	Bindings map[string][]string
	Path     string
}
    Keybindings maps action ids to key combinations.

func LoadKeybindings(path string) *Keybindings
    LoadKeybindings loads keybindings.yaml (JSON keybindings.json accepted as
    the second format) merged over defaults.

func (kb *Keybindings) Action(key string) string
    Action returns the action bound to a normalized key name, or "".

func (kb *Keybindings) KeysText(action string) string
    KeysText returns the display form of an action's keys.

func (kb *Keybindings) Save() error
    Save writes bindings to the configured path (YAML by default; JSON if path
    ends with .json), creating parent directories with 0700/0600 permissions.

func (kb *Keybindings) Set(action string, keys []string) error
    Set replaces the key list for an action and saves the file.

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
    LimitsConfig controls configurable resource limits for tools, providers,
    extensions and sessions (0 for session caps means unlimited).

type Loader interface {
	// Load reads and validates effective configuration.
	Load(path string) (Config, error)

	// Save writes configuration atomically, preserving YAML comments when
	// requested.
	Save(path string, noComments bool) error
}
    Loader is the configuration component contract implemented by this package.

type MarkdownConfig struct {
	// CodeBlockIndent is the indentation prefix for rendered code blocks (default two spaces).
	CodeBlockIndent string `yaml:"code-block-indent" json:"code-block-indent"`

	// Mermaid selects Mermaid rendering mode: off, final or streaming.
	Mermaid string `yaml:"mermaid" json:"mermaid"`
}
    MarkdownConfig controls markdown rendering behavior.

type MenuSource struct {
	// Themes lists the available TUI themes for config:theme choices. When
	// empty, the sorted built-in theme names are used.
	Themes []string

	// Workspace overrides the workspace used by permissions and trust
	// operations when non-empty (default: current working directory).
	Workspace string

	// Has unexported fields.
}
    MenuSource implements menu.Source, menu.Selector and menu.Actioner for the
    schema-addressed we configuration tree.

func NewMenuSource(svc *Service) *MenuSource
    NewMenuSource returns a Source bound to svc (default service when nil).

func (s *MenuSource) Choices(path string) ([]menu.Choice, error)
    Choices returns candidate values for an option or selection path.

func (s *MenuSource) Get(path string) (string, error)
    Get returns the effective display value for a menu option path. Sensitive
    leaves never return secret values.

func (s *MenuSource) RunAction(path string) (string, error)
    RunAction implements menu.Actioner for no-argument branch operations.

func (s *MenuSource) RunActionArgs(path string, args []string) (string, error)
    RunActionArgs executes a branch operation with optional arguments.

func (s *MenuSource) Select(path, value string) (string, error)
    Select is the menu.Selector port. Configuration leaves are edited through
    Set; selection is reserved for non-configuration action menus such as
    /model.

func (s *MenuSource) Service() *Service
    Service returns the underlying configuration service.

func (s *MenuSource) Set(path, value string) error
    Set validates and applies value to a menu path through the domain service.

func (s *MenuSource) SetThemes(themes []string)
    SetThemes overrides the theme choices returned by the source.

func (s *MenuSource) Unset(path string) error
    Unset resets an option to its default value or clears it.

type Model struct {
	// Name is an optional human-readable model name.
	Name string `yaml:"name,omitempty" json:"name,omitempty"`

	// API overrides the provider API type for this model.
	API string `yaml:"api,omitempty" json:"api,omitempty"`

	// BaseURL overrides the provider base URL for this model.
	BaseURL string `yaml:"base-url,omitempty" json:"base-url,omitempty"`

	// AuthRef overrides the provider auth reference for this model.
	AuthRef string `yaml:"auth-ref,omitempty" json:"auth-ref,omitempty"`

	// APIKeyEnv overrides the provider credential env variable name.
	APIKeyEnv string `yaml:"api-key-env,omitempty" json:"api-key-env,omitempty"`

	// Proxy is the optional model-level HTTP/SOCKS5 proxy URL
	// (http://[user:password@]host[:port] default port 3128 or
	// socks5://[user:password@]host[:port] default port 1080; anonymous omits
	// credentials). Empty inherits the provider proxy, then the global http-proxy.
	Proxy string `yaml:"proxy,omitempty" json:"proxy,omitempty"`

	// TLSInsecure disables TLS certificate verification for LLM requests of
	// this model (explicit opt-in for a self-signed gateway; default false).
	// The effective value is the provider OR model flag.
	TLSInsecure bool `yaml:"tls-insecure,omitempty" json:"tls-insecure,omitempty"`

	// Headers are extra HTTP headers merged over provider headers.
	Headers map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`

	// ContextWindow is the model context size in tokens (0: unknown).
	ContextWindow int `yaml:"context-window,omitempty" json:"context-window,omitempty"`

	// MaxTokens is the maximum output tokens (0: config/default).
	MaxTokens int `yaml:"max-tokens,omitempty" json:"max-tokens,omitempty"`

	// Input lists supported input modalities (text, image, ...).
	Input []string `yaml:"input,omitempty" json:"input,omitempty"`

	// Output lists supported output modalities (text, ...).
	Output []string `yaml:"output,omitempty" json:"output,omitempty"`

	// Thinking reports whether the model supports thinking/reasoning.
	Thinking bool `yaml:"thinking,omitempty" json:"thinking,omitempty"`

	// Tools reports whether the model supports tool calls.
	Tools bool `yaml:"tools,omitempty" json:"tools,omitempty"`

	// Compat holds provider-specific compatibility flags.
	Compat map[string]string `yaml:"compat,omitempty" json:"compat,omitempty"`

	// InputCost is the API price per 1M uncached input tokens (currency units).
	InputCost float64 `yaml:"input-cost,omitempty" json:"input-cost,omitempty"`

	// OutputCost is the API price per 1M output tokens (currency units).
	OutputCost float64 `yaml:"output-cost,omitempty" json:"output-cost,omitempty"`

	// CacheReadCost is the API price per 1M cache-hit input tokens.
	CacheReadCost float64 `yaml:"cache-read-cost,omitempty" json:"cache-read-cost,omitempty"`

	// CacheWriteCost is the API price per 1M cache-write input tokens.
	CacheWriteCost float64 `yaml:"cache-write-cost,omitempty" json:"cache-write-cost,omitempty"`

	// Currency is the pricing currency code (default USD).
	Currency string `yaml:"currency,omitempty" json:"currency,omitempty"`

	// PowerWatts is the local model power draw for kWh energy-cost accounting.
	PowerWatts float64 `yaml:"power-watts" json:"power-watts"`

	// EnergyPriceKWh is the electricity price per kWh for local models.
	EnergyPriceKWh float64 `yaml:"energy-price-kwh" json:"energy-price-kwh"`

	// EnergyJPerToken is the calibrated energy per token in joules (blended
	// input+output tokens); when positive it takes precedence over PowerWatts.
	EnergyJPerToken float64 `yaml:"energy-j-per-token" json:"energy-j-per-token"`
}
    Model describes one model entry within a provider.

type ModelEntry struct {
	Provider      string   `json:"provider"`
	Model         string   `json:"model"`
	Ref           string   `json:"ref"`
	Name          string   `json:"name,omitempty"`
	API           string   `json:"api"`
	BaseURL       string   `json:"base-url,omitempty"`
	ContextWindow int      `json:"context-window,omitempty"`
	MaxTokens     int      `json:"max-tokens,omitempty"`
	Thinking      bool     `json:"thinking,omitempty"`
	Tools         bool     `json:"tools,omitempty"`
	TLSInsecure   bool     `json:"tls-insecure,omitempty"`
	Input         []string `json:"input,omitempty"`
	Output        []string `json:"output,omitempty"`
	Default       bool     `json:"default,omitempty"`

	// InputCost/OutputCost/CacheReadCost/CacheWriteCost are prices per 1M tokens.
	InputCost      float64 `json:"input-cost,omitempty"`
	OutputCost     float64 `json:"output-cost,omitempty"`
	CacheReadCost  float64 `json:"cache-read-cost,omitempty"`
	CacheWriteCost float64 `json:"cache-write-cost,omitempty"`
	Currency       string  `json:"currency,omitempty"`

	// PowerWatts/EnergyPriceKWh/EnergyJPerToken configure local energy accounting.
	PowerWatts      float64 `json:"power-watts,omitempty"`
	EnergyPriceKWh  float64 `json:"energy-price-kwh,omitempty"`
	EnergyJPerToken float64 `json:"energy-j-per-token,omitempty"`
}
    ModelEntry is one row for model listing and selection UIs.

func FilterModels(entries []ModelEntry, query string) []ModelEntry
    FilterModels returns entries whose ref/provider/model/name contains query
    (case-insensitive). An empty query returns all entries.

func FilterModelsByPatterns(entries []ModelEntry, patterns []string) []ModelEntry
    FilterModelsByPatterns keeps entries matching any --models pattern. An empty
    pattern list returns all entries.

type ModelsFile struct {
	// DefaultModel selects the default model as provider/model[:thinking] or
	// one of the special selectors last, default, auto.
	DefaultModel string `yaml:"default-model,omitempty" json:"default-model,omitempty"`

	// DefaultRef stores the explicit default model reference used as a
	// fallback when default-model is last, default or auto.
	DefaultRef string `yaml:"default-ref,omitempty" json:"default-ref,omitempty"`

	// LastModel records the last user-selected model reference for default-model: last.
	LastModel string `yaml:"last-model,omitempty" json:"last-model,omitempty"`

	// Providers maps provider names to their API endpoints and models.
	Providers map[string]Provider `yaml:"providers,omitempty" json:"providers,omitempty"`
}
    ModelsFile is the persistent models.yaml models/provider configuration.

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
    OutputConfig controls transcript output verbosity and collapse policy.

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
    PackageConfig describes one configured package source and optional filters.

type PathsConfig struct {
	// SessionDir overrides the session storage directory (alias of session-dir).
	SessionDir string `yaml:"session-dir,omitempty" json:"session-dir,omitempty"`

	// ExtensionDir overrides the extension discovery directory.
	ExtensionDir string `yaml:"extension-dir" json:"extension-dir"`

	// AgentDir overrides the user agent directory.
	AgentDir string `yaml:"agent-dir" json:"agent-dir"`
}
    PathsConfig overrides we data directories using pi-compatible names.

type Provider struct {
	// API is the provider API type (anthropic-messages, openai-completions,
	// google-generative-ai, ollama).
	API string `yaml:"api" json:"api"`

	// BaseURL overrides the API base URL; empty uses the API default.
	BaseURL string `yaml:"base-url,omitempty" json:"base-url,omitempty"`

	// AuthRef names an auth.json credential entry; empty uses the provider name.
	AuthRef string `yaml:"auth-ref,omitempty" json:"auth-ref,omitempty"`

	// APIKeyEnv names an environment variable holding the credential.
	APIKeyEnv string `yaml:"api-key-env,omitempty" json:"api-key-env,omitempty"`

	// Proxy is the optional provider-level HTTP/SOCKS5 proxy URL
	// (http://[user:password@]host[:port] default port 3128 or
	// socks5://[user:password@]host[:port] default port 1080; anonymous omits
	// credentials). Empty inherits the global http-proxy.
	Proxy string `yaml:"proxy,omitempty" json:"proxy,omitempty"`

	// TLSInsecure disables TLS certificate verification for LLM requests of
	// this provider (explicit opt-in for a self-signed gateway; default
	// false). Inherited by the provider models; no global or environment
	// switch exists.
	TLSInsecure bool `yaml:"tls-insecure,omitempty" json:"tls-insecure,omitempty"`

	// Headers are extra HTTP headers sent to the provider.
	Headers map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`

	// Models maps model identifiers to model metadata and overrides.
	Models map[string]Model `yaml:"models,omitempty" json:"models,omitempty"`
}
    Provider describes one configured LLM provider endpoint and its models.

type ProviderAutoResumeConfig struct {
	// Disable turns off the long retry phase only.
	Disable bool `yaml:"disable" json:"disable"`

	// Delay is the first long retry delay (default 1m).
	Delay duration.Duration `yaml:"delay" json:"delay"`

	// MaxDelay caps local backoff (default 5m), not a provider's retry hint.
	MaxDelay duration.Duration `yaml:"max-delay" json:"max-delay"`
}
    ProviderAutoResumeConfig controls long retries of the current model request.

func (c ProviderAutoResumeConfig) Delays() (delay, limit time.Duration)
    Delays returns the local backoff intervals after applying defaults.

func (c *ProviderAutoResumeConfig) UnmarshalJSON(data []byte) error
    UnmarshalJSON checks the original scalar type and lexeme before conversion.

type ProviderInfo struct {
	Name      string   `json:"name"`
	API       string   `json:"api"`
	BaseURL   string   `json:"base-url,omitempty"`
	AuthRef   string   `json:"auth-ref,omitempty"`
	APIKeyEnv string   `json:"api-key-env,omitempty"`
	Models    []string `json:"models,omitempty"`
}
    ProviderInfo is a provider listing row.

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

func (r RedactionConfig) EffectivePolicy() string
    EffectivePolicy returns the normalized redaction policy (empty defaults to
    ask).

func (r RedactionConfig) EffectiveRedactionMarkers() (enabled bool, prefix, asIsPrefix, closeSeq, escape string)
    EffectiveRedactionMarkers returns effective inline marker settings.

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
    RedactionMarkersConfig configures explicit inline masking markers and the
    inverse #as-is[...] exemption marker.

type RedactionPolicy = string
    RedactionPolicy is a local alias to keep policy values typed in this file.

type Resolved struct {
	// Ref is the normalized provider/model[:thinking] reference.
	Ref string

	// Provider is the provider name.
	Provider string

	// Model is the model identifier without the thinking suffix.
	Model string

	// Thinking is the optional thinking level.
	Thinking string

	// API is the canonical API identifier.
	API string

	// BaseURL is the effective endpoint base URL.
	BaseURL string

	// AuthRef is the effective auth.json reference.
	AuthRef string

	// APIKeyEnv is the effective credential environment variable name.
	APIKeyEnv string

	// Headers are the merged provider/model HTTP headers.
	Headers map[string]string

	// Proxy is the effective HTTP/SOCKS5 proxy URL selected with priority
	// model > provider > global http-proxy; empty means use environment proxy
	// behavior.
	Proxy string

	// TLSInsecure reports whether TLS certificate verification is disabled
	// for this selection (provider OR model tls-insecure opt-in).
	TLSInsecure bool

	// ContextWindow and MaxTokens are effective model limits (0 = unset).
	ContextWindow int
	MaxTokens     int

	// ModelConfig is the model metadata (zero value for dynamic models).
	ModelConfig Model
}
    Resolved is a fully resolved model selection.

type ResolvedResources struct {
	// AgentDir is the effective agent directory for state, sessions and resources.
	AgentDir string

	// ExtensionDir is the effective user extension discovery directory.
	ExtensionDir string

	// ExtensionRoots are additional local container directories scanned for extensions.
	ExtensionRoots []string

	// ExtensionPaths are additional local extension directories/manifests discovered from config sources, catalogs and packages.
	ExtensionPaths []string

	// DeclaredExtensionPaths are extensions.paths entries with explicit -e semantics.
	DeclaredExtensionPaths []string

	// Enabled and Disabled are the config-level extension enable/disable lists.
	Enabled  []string
	Disabled []string

	// DefaultPermissions are the validated default capability names.
	DefaultPermissions []string

	// SkillPaths, PromptPaths and ThemePaths are explicit config resource paths.
	SkillPaths  []string
	PromptPaths []string
	ThemePaths  []string

	// PackageSkills, PackagePrompts and PackageThemes are package-discovered resource paths.
	PackageSkills  []string
	PackagePrompts []string
	PackageThemes  []string

	// PackageCount is the number of resolved local package directories.
	PackageCount int

	// Warnings lists skipped non-local sources, missing paths and unknown permissions.
	Warnings []string
}
    ResolvedResources holds local resource locations derived from the
    pi-compatible configuration keys (extensions, paths, packages and the
    skills/prompts/themes lists).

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
    RetryConfig controls provider transient retry and usage-limit waits.

type RetryProviderConfig struct {
	// TimeoutMs is the provider request timeout in milliseconds (0: default).
	TimeoutMs int `yaml:"timeout-ms" json:"timeout-ms"`

	// MaxRetries is the provider SDK retry count (0: default).
	MaxRetries int `yaml:"max-retries" json:"max-retries"`

	// MaxRetryDelayMs is the maximum server-requested retry delay in milliseconds.
	MaxRetryDelayMs int `yaml:"max-retry-delay-ms" json:"max-retry-delay-ms"`
}
    RetryProviderConfig groups provider SDK retry and timeout settings.

type Service struct {
	// Dir is the agent directory (default: DefaultDir()).
	Dir string

	// Path overrides the config file path; empty uses DefaultPath(Dir).
	Path string

	// NoComments disables generated YAML comments for new keys.
	NoComments bool
}
    Service is the single configuration mutation service shared by the CLI
    applets and future TUI wizards.

func NewService(dir string) *Service
    NewService returns a Service bound to dir.

func (s *Service) FilePath() string
    FilePath returns the configuration file path used by the service.

func (s *Service) Load() (Config, error)
    Load reads the configuration file without environment overrides.

func (s *Service) Update(fn func(*Config) error) (Config, error)
    Update loads the config, applies fn, validates and saves only the changed
    file scope atomically while preserving YAML comments/order/unknown keys:
    model/provider changes rewrite only models.yaml, settings changes rewrite
    only config.yaml.

func (s *Service) Wizard(opts WizardOptions) (Config, error)
    Wizard creates or updates a provider and a model, optionally stores
    the credential in auth.yaml/auth.json (never in the config) and selects
    default-model.

type SessionsCompactionConfig struct {
	// Enabled enables automatic context compaction.
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`

	// ReserveTokens is the context window reserve kept for the response.
	ReserveTokens *int `yaml:"reserve-tokens,omitempty" json:"reserve-tokens,omitempty"`

	// KeepRecentTokens is the approximate recent-message token budget kept verbatim.
	KeepRecentTokens *int `yaml:"keep-recent-tokens,omitempty" json:"keep-recent-tokens,omitempty"`
}
    SessionsCompactionConfig holds pi-compatible nested compaction thresholds.

type SessionsConfig struct {
	// Dir overrides the session storage directory (alias of session-dir).
	Dir string `yaml:"dir,omitempty" json:"dir,omitempty"`

	// Compaction configures nested session compaction settings (alias of compaction.*).
	Compaction *SessionsCompactionConfig `yaml:"compaction,omitempty" json:"compaction,omitempty"`

	// BranchSummary configures branch summarization (alias of branch-summary.*).
	BranchSummary *BranchSummaryConfig `yaml:"branch-summary,omitempty" json:"branch-summary,omitempty"`
}
    SessionsConfig groups session-related aliases compatible with pi settings.

type SetupAreaDef struct {
	Name    string
	Aliases []string
	Desc    string
	Params  []SetupParamDef
	Special string
}
    SetupAreaDef groups configurable parameters under a /config area.

func AreaDefs() []SetupAreaDef
    AreaDefs returns a copy of the configured settings areas.

func LookupArea(name string) (SetupAreaDef, bool)
    LookupArea resolves an area name or alias.

type SetupIssue struct {
	// Kind is "models", "model", or "credential".
	Kind string

	// Reason is a short human-readable explanation without secrets.
	Reason string

	// Ref is the resolved model reference, when available.
	Ref string

	// Provider is the provider name, when available.
	Provider string

	// Env is the credential env variable name, when available.
	Env string
}
    SetupIssue describes missing provider/model/credential setup in zero-config.

func MissingSetup(cfg Config, agentDir string) *SetupIssue
    MissingSetup reports whether the effective configuration cannot run a model
    request because providers/models or a required credential are absent.

type SetupParamDef struct {
	Name    string
	Key     string
	Label   string
	Choices []string
	Kind    string
}
    SetupParamDef describes one configurable parameter of a /config area.

func LookupParam(area SetupAreaDef, raw string) (SetupParamDef, bool)
    LookupParam resolves a parameter in an area by name or key.

type SetupState struct {
	Config         Config
	PermissionMode string
	Theme          string
	DefaultModel   string
	Themes         []string
	Models         []string
}
    SetupState carries the effective values used for defaults and validation.

type SetupStep struct {
	Area    string
	Key     string
	Param   string
	Label   string
	Def     string
	Choices []string
	Kind    string
}
    SetupStep is one prompt of an interactive area wizard.

func PrepareSetupArea(area SetupAreaDef, st SetupState) []SetupStep
    PrepareSetupArea builds the wizard steps for one area from the state.

type Store struct {
	// Dir is the agent directory (default ~/.we).
	Dir string
}
    Store is a file-backed configuration helper bound to an agent directory.

func NewStore(dir string) *Store
    NewStore returns a Store for dir (DefaultDir when empty).

func (s *Store) Load(path string) (Config, error)
    LoadStore loads configuration for the store's directory.

func (s *Store) Save(path string, noComments bool) error
    SaveStore saves cfg into the store directory.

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
    TerminalConfig controls terminal rendering and capability settings.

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
    TimeoutConfig configures provider and tool timeout budgets.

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
    ToolsConfig configures the default tool selection and allow/deny
    adjustments.

type UIConfig struct {
	// Lang selects the interface language: auto, ru or en (default en).
	Lang string `yaml:"lang" json:"lang"`

	// StatusTimeoutSeconds auto-hides extension status lines in the TUI footer after this many seconds (0 disables auto-hide, default 5).
	StatusTimeoutSeconds int `yaml:"status-timeout-seconds" json:"status-timeout-seconds"`
}
    UIConfig groups interface settings.

type WizardOptions struct {
	Provider  string
	API       string
	BaseURL   string
	AuthRef   string
	APIKeyEnv string
	Headers   map[string]string

	// ProviderProxy sets providers.<name>.proxy when ProviderProxySet is true;
	// an empty value clears the provider proxy.
	ProviderProxy    string
	ProviderProxySet bool

	// ProviderTLSInsecure sets providers.<name>.tls-insecure when
	// ProviderTLSInsecureSet is true.
	ProviderTLSInsecure    bool
	ProviderTLSInsecureSet bool

	Model string

	// Proxy sets providers.<name>.models.<id>.proxy when ProxySet is true;
	// an empty value clears the model proxy.
	Proxy    string
	ProxySet bool

	// TLSInsecure sets providers.<name>.models.<id>.tls-insecure when
	// TLSInsecureSet is true.
	TLSInsecure    bool
	TLSInsecureSet bool

	Name            string
	ModelAPI        string
	ContextWindow   int
	MaxTokens       int
	Thinking        bool
	ThinkingSet     bool
	Tools           bool
	ToolsSet        bool
	InputCost       float64
	OutputCost      float64
	CacheReadCost   float64
	CacheWriteCost  float64
	Currency        string
	PowerWatts      float64
	EnergyPriceKWh  float64
	EnergyJPerToken float64
	SetDefault      bool

	// DefaultModel optionally overrides default-model (provider/model[:thinking],
	// last, default or auto) when SetDefault is true.
	DefaultModel string
	APIKey       string
}
    WizardOptions describes a CLI/TUI wizard update for one provider/model.

type WizardState struct {
	// Steps are the remaining wizard steps including conditional pricing steps.
	Steps []WizardStep

	// Step is the current step index.
	Step int

	// Data collects answers keyed by step key.
	Data map[string]string

	// Defaults is the prefill map used for inserted pricing steps.
	Defaults map[string]string

	// Providers lists configured provider names for provider-step Tab completion.
	Providers []string
}
    WizardState holds the shared step state for the interactive wizard used by
    both the TUI and the CLI.

func NewWizardState(defaults map[string]string) *WizardState
    NewWizardState creates a wizard state pre-filled from defaults.

func NewWizardStateForConfig(cfg Config, modelRef string) *WizardState
    NewWizardStateForConfig creates a wizard state pre-filled from cfg and the
    current model reference, including configured provider completion choices.

func (st *WizardState) Choices() []string
    Choices returns completion candidates for the active step.

func (st *WizardState) Current() (WizardStep, bool)
    Current returns the active step.

func (st *WizardState) Options() WizardOptions
    Options builds the service options from collected answers.

func (st *WizardState) Submit(line string) (echo string, done bool, err error)
    Submit applies one line answer, inserts conditional pricing steps when
    needed and reports the TUI-style echo. Empty answers keep the step default.
    The state is not advanced on validation errors or cancellation.

type WizardStep struct {
	// Key is the wizard answer key.
	Key string

	// Prompt is the rendered question shown at the input line.
	Prompt string

	// Default is the value accepted when the answer is empty.
	Default string

	// Required rejects empty answers that have no default value.
	Required bool
}
    WizardStep is one prompt of the shared provider/model wizard engine.

func BaseWizardSteps() []WizardStep
    BaseWizardSteps returns the base provider/model wizard steps shared by the
    TUI and the interactive CLI.

func CloudPricingSteps() []WizardStep
    CloudPricingSteps returns the optional cloud pricing wizard steps.

func LocalEnergySteps() []WizardStep
    LocalEnergySteps returns the optional local energy wizard steps.

func PrepareWizardSteps(base []WizardStep, defaults map[string]string) []WizardStep
    PrepareWizardSteps copies base steps with defaults and prompts filled from
    the current configuration.

