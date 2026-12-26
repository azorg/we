// File: "tree.go"

package config

import (
	"fmt"
	"sort"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/menu"
)

// Branch names are the top-level configuration/state files; config.yaml,
// models.yaml, keybindings.yaml, mcp.yaml, permissions.yaml, trust.yaml and
// auth.yaml form the static menu tree, redaction.yaml has a dynamic tree.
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

// BranchFiles maps each menu branch to its configuration/state file name.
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

// BranchFile returns the configuration/state file name for a branch.
func BranchFile(branch string) (string, bool) {
	file, ok := BranchFiles[branch]
	return file, ok
}

// DefaultThemeChoices returns the sorted built-in theme names.
func DefaultThemeChoices() []string {
	out := []string{
		"dark", "light", "gost", "green-unix", "youth", "cyberpunk", "dracula",
		"gruvbox", "nord", "catppuccin", "tokyo-night", "one-dark", "one-half",
		"pi",
	}
	sort.Strings(out)
	return out
}

// BuildMenuTree constructs the schema-addressed configuration menu tree.
func BuildMenuTree() *menu.Tree {
	tr := menu.NewTree()
	must := func(node *menu.Node, err error) *menu.Node {
		if err != nil {
			panic(fmt.Sprintf("config: build menu tree: %v", err))
		}
		return node
	}
	add := func(parent string, node menu.Node) *menu.Node {
		return must(tr.Add(parent, node))
	}
	addBranch := func(id, title, desc string) *menu.Node {
		return must(tr.AddBranch(id, title, desc))
	}
	addSection := func(parent, id, title, desc string, live, restart bool) *menu.Node {
		node := menu.Node{
			ID: id, Kind: menu.KindSection, Title: title, Description: desc,
			Live: live, RestartRequired: restart,
		}
		return add(parent, node)
	}
	addOption := func(parent, id, title, desc string, kind menu.ValueKind, live, restart, sensitive bool) *menu.Node {
		node := menu.Node{
			ID: id, Kind: menu.KindOption, ValueKind: kind, Title: title, Description: desc,
			Live: live, RestartRequired: restart, Sensitive: sensitive,
		}
		return add(parent, node)
	}
	addOperation := func(parent, id, title, desc string) *menu.Node {
		node := menu.Node{
			ID: id, Kind: menu.KindOperation, Title: title, Description: desc, Live: true,
		}
		return add(parent, node)
	}

	// config.yaml
	addBranch(BranchConfig, "Configuration", "config.yaml: TUI, core, limits and redaction settings")
	addOperation(BranchConfig, "show", "Show configuration", "show effective configuration")
	addOperation(BranchConfig, "validate", "Validate configuration", "validate configuration files")
	addOperation(BranchConfig, "reload", "Reload configuration", "reload configuration from disk")
	addOption(BranchConfig, "theme", "Theme", "TUI color theme", menu.ValueEnum, true, false, false)
	addOption(BranchConfig, "tui-mode", "TUI mode", "fullscreen or regular TUI", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "quiet-startup", "Quiet startup", "startup banner: false, true or header", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "enable-skill-commands", "Skill commands", "expose SKILL.md resources as commands", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "fullscreen-scrollbar", "Scrollbar", "fullscreen scrollbar visibility", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "scroll-lines", "Scroll lines", "transcript lines per wheel notch (1..8)", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "tps-window-seconds", "Tokens/sec window", "sliding window for tokens/sec (1..60)", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "double-escape-action", "Double Escape action", "action on double Escape", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "hide-thinking-block", "Hide thinking", "hide streaming thinking blocks", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "mouse", "Mouse", "enable SGR mouse reporting", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "permission-mode", "Permission mode", "permission posture (managed policy may cap)", menu.ValueEnum, true, false, false)
	addOption(BranchConfig, "max-tokens", "Max tokens", "model response token limit", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "max-steps", "Max steps", "step checkpoint interval (auto-continues productive windows)", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "auto-continue-at-usage-limit", "Auto-continue", "continue after provider usage-limit reset", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "session-dir", "Session directory", "session storage directory override", menu.ValueString, false, true, false)
	addOption(BranchConfig, "default-project-trust", "Default project trust", "untrusted project default: ask, trusted or denied", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "subagent-max-depth", "Subagent max depth", "nested subagent recursion depth", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "log-level", "Log level", "CLI diagnostics log level", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "strict-config", "Strict config", "treat unknown keys as errors", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "http-proxy", "HTTP proxy", "global HTTP/SOCKS5 proxy: http://user:password@host:port or socks5://user:password@host:port (anonymous omits credentials; default ports 3128/1080; empty inherits environment; not needed by default)", menu.ValueString, false, true, true)

	addSection(BranchConfig, "provider-auto-resume", "Provider auto-resume", "retry the same request before output; restart required", false, true)
	addOption("config:provider-auto-resume", "disable", "Disable", "disable long provider retries only", menu.ValueBool, false, true, false)
	addOption("config:provider-auto-resume", "delay", "Initial delay", "duration with units (default 1m)", menu.ValueString, false, true, false)
	addOption("config:provider-auto-resume", "max-delay", "Maximum local delay", "duration with units (default 5m)", menu.ValueString, false, true, false)

	addSection(BranchConfig, "output", "Output", "transcript verbosity, collapse and timings", true, false)
	addOption("config:output", "level", "Level", "verbosity: quiet, normal, verbose or debug", menu.ValueEnum, true, false, false)
	addOption("config:output", "thinking", "Thinking", "reasoning visibility: inherit, hidden, head or full", menu.ValueEnum, true, false, false)
	addOption("config:output", "tools", "Tools", "tool result visibility: inherit, hidden, head or full", menu.ValueEnum, true, false, false)
	addOption("config:output", "timings", "Timings", "timing detail: off, steps, steps+tools or full", menu.ValueEnum, true, false, false)
	addOption("config:output", "preview-lines", "Preview lines", "tool result head preview lines (1..100)", menu.ValueInt, true, false, false)
	addOption("config:output", "thinking-lines", "Thinking lines", "reasoning head preview lines (1..100)", menu.ValueInt, true, false, false)
	addOption("config:output", "expand-all", "Expand all", "start with thinking and tool blocks expanded", menu.ValueBool, true, false, false)

	addSection(BranchConfig, "ui", "UI", "interface settings", true, false)
	addOption("config:ui", "lang", "Language", "interface language: auto, ru or en", menu.ValueEnum, true, false, false)

	addSection(BranchConfig, "redaction", "Redaction", "reversible masking of sensitive data", true, false)
	addOption("config:redaction", "policy", "Policy", "redaction policy: ask, mask or send", menu.ValueEnum, true, false, false)
	addOption("config:redaction", "entities", "Entities", "auto-detected entity types (comma-separated)", menu.ValueList, true, false, false)
	addOption("config:redaction", "allowlist", "Allowlist", "literal values never masked", menu.ValueList, true, false, false)
	addOption("config:redaction", "tags", "Tags", "literal:TAG mapping", menu.ValueMap, true, false, false)
	addOption("config:redaction", "style", "Style", "replacement style: placeholder or surrogate", menu.ValueEnum, true, false, false)
	addOption("config:redaction", "surrogate-guard", "Surrogate guard", "synthetic surrogate guard: auto, off, warn or reject", menu.ValueEnum, true, false, false)
	addSection("config:redaction", "markers", "Inline markers", "explicit inline masking markers", true, false)
	addOption("config:redaction.markers", "enabled", "Markers enabled", "enable inline masking markers", menu.ValueBool, true, false, false)
	addOption("config:redaction.markers", "prefix", "Marker prefix", "opening marker sequence", menu.ValueString, true, false, false)
	addOption("config:redaction.markers", "as-is-prefix", "Exemption marker prefix", "opening exemption marker sequence", menu.ValueString, true, false, false)
	addOption("config:redaction.markers", "close", "Marker close", "closing marker sequence", menu.ValueString, true, false, false)
	addOption("config:redaction.markers", "escape", "Marker escape", "escape sequence for literal markers", menu.ValueString, true, false, false)

	addSection(BranchConfig, "compaction", "Compaction", "automatic context compaction", false, true)
	addOption("config:compaction", "enabled", "Compaction enabled", "enable automatic compaction", menu.ValueBool, false, true, false)
	addOption("config:compaction", "reserve-tokens", "Reserve tokens", "context reserve kept for response", menu.ValueInt, false, true, false)
	addOption("config:compaction", "keep-recent-tokens", "Keep recent tokens", "recent message budget (0=default)", menu.ValueInt, false, true, false)
	addOption("config:compaction", "branch-summary", "Branch summary", "include branch summary when forking", menu.ValueBool, false, true, false)
	addOption("config:compaction", "reserveTokens", "Reserve tokens (pi)", "pi-compatible reserve tokens alias", menu.ValueInt, false, true, false)
	addOption("config:compaction", "keepRecentTokens", "Keep recent tokens (pi)", "pi-compatible keep recent tokens alias", menu.ValueInt, false, true, false)
	addOption("config:compaction", "branchSummary", "Branch summary (pi)", "pi-compatible branch-summary alias", menu.ValueBool, false, true, false)

	addOption(BranchConfig, "defaultProvider", "Default provider", "fallback provider for bare model references", menu.ValueString, false, true, false)
	addOption(BranchConfig, "defaultThinkingLevel", "Default thinking level", "default thinking level when no model suffix or flag is set", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "thinkingBudgets", "Thinking budgets", "custom token budgets per thinking level (level=tokens)", menu.ValueMap, false, true, false)
	addOption(BranchConfig, "modelThinkingLevels", "Model thinking levels", "per-model thinking levels (provider/model=level)", menu.ValueMap, false, true, false)
	addOption(BranchConfig, "enabledModels", "Enabled models", "model patterns for CLI/TUI model cycling", menu.ValueList, false, true, false)
	addOption(BranchConfig, "defaultTools", "Default tools", "pi-compatible default tool selection (plain names or +name/-name)", menu.ValueList, false, true, false)
	addOption(BranchConfig, "sessionDir", "Session directory", "session storage directory (pi alias)", menu.ValueString, false, true, false)
	addOption(BranchConfig, "offline", "Offline mode", "disable startup network operations", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "telemetry", "Telemetry", "telemetry is always disabled", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "steeringMode", "Steering mode", "queued steering delivery: one-at-a-time or all", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "followUpMode", "Follow-up mode", "queued follow-up delivery: one-at-a-time or all", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "externalEditor", "External editor", "command for Ctrl+G external editor", menu.ValueString, false, true, false)
	addOption(BranchConfig, "treeFilterMode", "Tree filter mode", "default /tree filter preset", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "fullscreenExitOutput", "Fullscreen exit output", "transcript or resume-hint after leaving fullscreen", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "fullscreenCopyOnSelect", "Copy on select", "copy-on-select in fullscreen mode", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "fullscreenWheelScrollLines", "Wheel scroll lines", "fullscreen wheel scroll step: auto or 1..100", menu.ValueString, false, true, false)
	addOption(BranchConfig, "editorPaddingX", "Editor padding", "horizontal editor padding (0..3)", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "outputPad", "Output padding", "horizontal transcript padding (0 or 1)", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "autocompleteMaxVisible", "Autocomplete visible", "maximum visible autocomplete items (3..20)", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "showHardwareCursor", "Show hardware cursor", "show terminal cursor while positioning for IME", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "clearOnShrink", "Clear on shrink", "clear empty rows when terminal content shrinks", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "showTerminalProgress", "Terminal progress", "show OSC 9;4 terminal progress indicators", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "shellPath", "Shell path", "shell executable for bash tool commands", menu.ValueString, false, true, false)
	addOption(BranchConfig, "shellCommandPrefix", "Shell command prefix", "prefix prepended to every bash command", menu.ValueString, false, true, false)
	addOption(BranchConfig, "httpIdleTimeoutMs", "HTTP idle timeout", "HTTP idle timeout in milliseconds or disabled", menu.ValueString, false, true, false)
	addOption(BranchConfig, "showImages", "Show images", "show images when terminal supports them", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "packages", "Packages", "package sources (comma-separated)", menu.ValueList, false, true, false)
	addOption(BranchConfig, "skills", "Skills", "local skill files or directories", menu.ValueList, false, true, false)
	addOption(BranchConfig, "prompts", "Prompts", "local prompt template files or directories", menu.ValueList, false, true, false)
	addOption(BranchConfig, "themes", "Themes", "local theme files or directories", menu.ValueList, false, true, false)

	addSection(BranchConfig, "tools", "Tools", "default tool selection and allow/deny adjustments", false, true)
	addOption("config:tools", "defaultTools", "Default tools", "pi-compatible default tool selection (plain names or +name/-name)", menu.ValueList, false, true, false)
	addOption("config:tools", "allow", "Allow tools", "tool names/patterns added to the default selection", menu.ValueList, false, true, false)
	addOption("config:tools", "deny", "Deny tools", "tool names/patterns removed from the default selection", menu.ValueList, false, true, false)
	addOption("config:tools", "expandHome", "Expand home paths", "expand leading ~ in file tool paths to the home directory", menu.ValueBool, false, true, false)

	addSection(BranchConfig, "sessions", "Sessions", "session storage and compaction aliases", false, true)
	addOption("config:sessions", "dir", "Session directory", "session storage directory (alias of session-dir)", menu.ValueString, false, true, false)
	addSection("config:sessions", "compaction", "Compaction", "pi-compatible session compaction settings", false, true)
	addOption("config:sessions.compaction", "enabled", "Compaction enabled", "enable automatic compaction", menu.ValueBool, false, true, false)
	addOption("config:sessions.compaction", "reserveTokens", "Reserve tokens", "context reserve kept for response", menu.ValueInt, false, true, false)
	addOption("config:sessions.compaction", "keepRecentTokens", "Keep recent tokens", "recent message budget", menu.ValueInt, false, true, false)
	addSection("config:sessions", "branchSummary", "Branch summary", "pi-compatible branch summary settings", false, true)
	addOption("config:sessions.branchSummary", "enabled", "Branch summary enabled", "include branch summary when forking", menu.ValueBool, false, true, false)
	addOption("config:sessions.branchSummary", "reserveTokens", "Reserve tokens", "tokens reserved for prompt and response", menu.ValueInt, false, true, false)
	addOption("config:sessions.branchSummary", "keepRecentTokens", "Keep recent tokens", "recent token budget for branch summaries", menu.ValueInt, false, true, false)
	addOption("config:sessions.branchSummary", "skipPrompt", "Skip prompt", "skip branch summary confirmation prompt", menu.ValueBool, false, true, false)

	addSection(BranchConfig, "branchSummary", "Branch summary", "branch summary settings (top-level pi alias)", false, true)
	addOption("config:branchSummary", "enabled", "Branch summary enabled", "include branch summary when forking", menu.ValueBool, false, true, false)
	addOption("config:branchSummary", "reserveTokens", "Reserve tokens", "tokens reserved for prompt and response", menu.ValueInt, false, true, false)
	addOption("config:branchSummary", "keepRecentTokens", "Keep recent tokens", "recent token budget for branch summaries", menu.ValueInt, false, true, false)
	addOption("config:branchSummary", "skipPrompt", "Skip prompt", "skip branch summary confirmation prompt", menu.ValueBool, false, true, false)

	addSection(BranchConfig, "extensions", "Extensions", "extension discovery sources, enabled lists and default permissions", false, true)
	addOption("config:extensions", "dir", "Extension directory", "extension discovery catalog directory", menu.ValueString, false, true, false)
	addOption("config:extensions", "paths", "Extension paths", "additional local extension files or directories", menu.ValueList, false, true, false)
	addOption("config:extensions", "sources", "Sources", "package or catalog sources", menu.ValueList, false, true, false)
	addOption("config:extensions", "catalogs", "Catalogs", "extension catalog locations", menu.ValueList, false, true, false)
	addOption("config:extensions", "enabled", "Enabled extensions", "explicitly enabled extension names", menu.ValueList, false, true, false)
	addOption("config:extensions", "disabled", "Disabled extensions", "explicitly disabled extension names", menu.ValueList, false, true, false)
	addOption("config:extensions", "defaultPermissions", "Default permissions", "default capability names granted to extensions", menu.ValueList, false, true, false)

	addSection(BranchConfig, "paths", "Paths", "data directory overrides", false, true)
	addOption("config:paths", "sessionDir", "Session directory", "session storage directory (alias of session-dir)", menu.ValueString, false, true, false)
	addOption("config:paths", "extensionDir", "Extension directory", "extension discovery directory", menu.ValueString, false, true, false)
	addOption("config:paths", "agentDir", "Agent directory", "user agent directory", menu.ValueString, false, true, false)

	addSection(BranchConfig, "retry", "Retry", "transient provider retry and usage-limit waits", false, true)
	addOption("config:retry", "enabled", "Retry enabled", "enable automatic provider retries", menu.ValueBool, false, true, false)
	addOption("config:retry", "maxRetries", "Max retries", "number of additional provider attempts", menu.ValueInt, false, true, false)
	addOption("config:retry", "baseDelayMs", "Base delay ms", "first exponential-backoff delay in milliseconds", menu.ValueInt, false, true, false)
	addOption("config:retry", "maxDelayMs", "Max delay ms", "upper bound for retry delays in milliseconds", menu.ValueInt, false, true, false)
	addOption("config:retry", "maxAgentDelayMs", "Max agent delay ms", "agent usage-limit wait bound in milliseconds", menu.ValueInt, false, true, false)
	addSection("config:retry", "provider", "Provider", "provider SDK timeout and retry settings", false, true)
	addOption("config:retry.provider", "timeoutMs", "Timeout ms", "provider request timeout in milliseconds", menu.ValueInt, false, true, false)
	addOption("config:retry.provider", "maxRetries", "Max retries", "provider SDK retry count", menu.ValueInt, false, true, false)
	addOption("config:retry.provider", "maxRetryDelayMs", "Max retry delay ms", "maximum server-requested retry delay", menu.ValueInt, false, true, false)

	addSection(BranchConfig, "timeout", "Timeout", "provider and tool timeout budgets", false, true)
	addOption("config:timeout", "requestMs", "Request ms", "provider request timeout in milliseconds", menu.ValueInt, false, true, false)
	addOption("config:timeout", "connectMs", "Connect ms", "connection timeout in milliseconds", menu.ValueInt, false, true, false)
	addOption("config:timeout", "idleMs", "Idle ms", "HTTP idle timeout in milliseconds", menu.ValueInt, false, true, false)
	addOption("config:timeout", "headerMaxMs", "Header max ms", "maximum streaming response-header timeout in milliseconds", menu.ValueInt, false, true, false)

	addSection(BranchConfig, "images", "Images", "image attachment handling", false, true)
	addOption("config:images", "autoResize", "Auto resize", "resize large images for model compatibility", menu.ValueBool, false, true, false)
	addOption("config:images", "blockImages", "Block images", "prevent images from being sent to LLM providers", menu.ValueBool, false, true, false)

	addSection(BranchConfig, "markdown", "Markdown", "markdown rendering behavior", false, true)
	addOption("config:markdown", "codeBlockIndent", "Code block indent", "indentation prefix for code blocks", menu.ValueString, false, true, false)
	addOption("config:markdown", "mermaid", "Mermaid", "Mermaid mode: off, final or streaming", menu.ValueEnum, false, true, false)

	addSection(BranchConfig, "terminal", "Terminal", "terminal rendering and capability settings", false, true)
	addOption("config:terminal", "showImages", "Show images", "show images when terminal supports them", menu.ValueBool, false, true, false)
	addOption("config:terminal", "imageWidthCells", "Image width", "max inline image width in cells (0 = available width)", menu.ValueInt, false, true, false)
	addOption("config:terminal", "clearOnShrink", "Clear on shrink", "clear empty rows when content shrinks", menu.ValueBool, false, true, false)
	addOption("config:terminal", "showTerminalProgress", "Terminal progress", "show OSC 9;4 terminal progress indicators", menu.ValueBool, false, true, false)
	addOption("config:terminal", "hyperlinks", "Hyperlinks", "OSC 8 hyperlinks: auto, true or false", menu.ValueEnum, false, true, false)
	addOption("config:terminal", "images", "Images protocol", "image protocol: auto, kitty, iterm2 or false", menu.ValueEnum, false, true, false)
	addOption("config:terminal", "trueColor", "True color", "true-color output: auto, true or false", menu.ValueEnum, false, true, false)

	addSection(BranchConfig, "limits", "Limits", "tool, provider, extension and session limits", false, true)
	for _, spec := range limitTreeOptions() {
		addOption("config:limits", spec.id, spec.title, spec.desc, spec.kind, false, true, false)
	}

	// models.yaml
	addBranch(BranchModels, "Models", "models.yaml: providers, models and default-model")
	for _, op := range []struct{ id, title, desc string }{
		{"list", "List models", "list configured providers and models"},
		{"add", "Add model/provider", "add a provider and/or model"},
		{"edit", "Edit model/provider", "edit a provider/model"},
		{"remove", "Remove model/provider", "remove a provider or model"},
		{"energy", "Energy fields", "show or set local energy fields"},
		{"calibrate", "Calibrate energy", "calibrate joules per token"},
	} {
		addOperation(BranchModels, op.id, op.title, op.desc)
	}
	addOption(BranchModels, "default-model", "Default model", "default model selector/reference", menu.ValueString, true, false, false)
	addOption(BranchModels, "default-ref", "Default reference", "internal fallback reference managed by default-model", menu.ValueString, false, true, false)
	addOption(BranchModels, "last-model", "Last model", "runtime last model managed by /model", menu.ValueString, false, true, false)

	addSection(BranchModels, "providers", "Providers", "provider endpoints and model metadata", false, true)
	addSection("models:providers", "<name>", "Provider", "provider entry template", false, true)
	for _, id := range []struct {
		id, title, desc string
		kind            menu.ValueKind
		sensitive       bool
	}{
		{"api", "API", "provider API type", menu.ValueEnum, false},
		{"base-url", "Base URL", "provider API base URL override", menu.ValueString, false},
		{"auth-ref", "Auth reference", "credential entry name in auth.yaml", menu.ValueString, false},
		{"api-key-env", "API key env", "environment variable holding credential", menu.ValueString, false},
		{"proxy", "Proxy", "provider HTTP/SOCKS5 proxy: http://user:password@host:port or socks5://user:password@host:port (anonymous omits credentials; default ports 3128/1080; empty inherits global http-proxy; not needed by default)", menu.ValueString, true},
		{"tls-insecure", "TLS insecure", "disable TLS certificate verification for this provider LLM requests (explicit opt-in for a self-signed gateway; default false; inherited by models; no global switch)", menu.ValueBool, false},
		{"headers", "Headers", "extra HTTP headers (sensitive values)", menu.ValueMap, true},
	} {
		addOption("models:providers.<name>", id.id, id.title, id.desc, id.kind, false, true, id.sensitive)
	}
	addSection("models:providers.<name>", "models", "Models", "model entries for this provider", false, true)
	addSection("models:providers.<name>.models", "<id>", "Model", "model entry template", false, true)
	for _, spec := range modelTreeOptions() {
		addOption("models:providers.<name>.models.<id>", spec.id, spec.title, spec.desc, spec.kind, false, true, spec.sensitive)
	}

	// keybindings.yaml
	addBranch(BranchKeys, "Keybindings", "keybindings.yaml: action -> key combinations")
	addOperation(BranchKeys, "list", "List keybindings", "list all actions and bound keys")
	addOperation(BranchKeys, "reset", "Reset keybindings", "reset all actions to built-in defaults")
	for _, action := range KeyActions() {
		addOption(BranchKeys, action, action, KeyActionDesc(action), menu.ValueList, true, false, false)
	}

	// mcp.yaml
	addBranch(BranchMCP, "MCP", "mcp.yaml: MCP servers and their fields")
	for _, op := range []struct{ id, title, desc string }{
		{"list", "List servers", "list configured MCP servers without secrets"},
		{"add", "Add server", "add an MCP server"},
		{"edit", "Edit server", "edit an MCP server"},
		{"remove", "Remove server", "remove an MCP server"},
		{"enable", "Enable server", "enable an MCP server entry"},
		{"disable", "Disable server", "disable an MCP server entry"},
		{"expose", "Expose tools", "set the tool exposure of an MCP server"},
		{"probe", "Probe server", "initialize an MCP server and list its tools"},
		{"call", "Call tool", "call one tool of an MCP server"},
		{"login", "Login", "run the OAuth sign-in flow for a server"},
		{"logout", "Logout", "remove stored OAuth credentials of a server"},
	} {
		addOperation(BranchMCP, op.id, op.title, op.desc)
	}
	addSection(BranchMCP, "servers", "Servers", "MCP server entries", false, true)
	addSection("mcp:servers", "<name>", "Server", "MCP server entry template", false, true)
	for _, spec := range mcpServerTreeOptions() {
		addOption("mcp:servers.<name>", spec.id, spec.title, spec.desc, spec.kind, false, true, spec.sensitive)
	}
	addSection("mcp:servers.<name>", "oauth", "OAuth", "OAuth configuration for HTTP servers", false, true)
	for _, spec := range mcpOAuthTreeOptions() {
		addOption("mcp:servers.<name>.oauth", spec.id, spec.title, spec.desc, spec.kind, false, true, spec.sensitive)
	}

	// permissions.yaml
	addBranch(BranchPermissions, "Permissions", "permissions.yaml: permission rules and directives")
	for _, op := range []struct{ id, title, desc string }{
		{"list", "List rules", "list effective permission rules"},
		{"allow", "Allow", "grant an allow rule"},
		{"deny", "Deny", "grant a deny rule"},
		{"revoke", "Revoke", "remove matching rules"},
		{"reset", "Reset", "remove all rules in a scope"},
		{"mode", "Mode", "show or set the permission mode"},
		{"read-all", "Read-all directive", "grant the read-all directive"},
		{"all", "All directive", "grant the all directive"},
	} {
		addOperation(BranchPermissions, op.id, op.title, op.desc)
	}
	addOption(BranchPermissions, "version", "Version", "internal store format version", menu.ValueInt, false, true, false)
	addSection(BranchPermissions, "user", "User rules", "global user rules", false, true)
	addSection("permissions:user", "rules", "Rules", "user rule list", false, true)
	addSection("permissions:user", "rules[]", "Rule fields", "user rule field template", false, true)
	for _, spec := range permissionRuleTreeOptions() {
		addOption("permissions:user.rules[]", spec.id, spec.title, spec.desc, spec.kind, false, true, spec.sensitive)
	}
	addSection(BranchPermissions, "projects", "Project rules", "workspace-scoped rules", false, true)
	addSection("permissions:projects", "<workspace>", "Workspace", "workspace entry template", false, true)
	addSection("permissions:projects.<workspace>", "rules", "Rules", "workspace rule list", false, true)
	addSection("permissions:projects.<workspace>", "rules[]", "Rule fields", "workspace rule field template", false, true)
	for _, spec := range permissionRuleTreeOptions() {
		addOption("permissions:projects.<workspace>.rules[]", spec.id, spec.title, spec.desc, spec.kind, false, true, spec.sensitive)
	}

	// trust.yaml
	addBranch(BranchTrust, "Trust", "trust.yaml: workspace trust decisions")
	for _, op := range []struct{ id, title, desc string }{
		{"list", "List decisions", "list saved trust decisions"},
		{"status", "Status", "show trust decision for a workspace"},
		{"allow", "Allow", "trust a workspace"},
		{"deny", "Deny", "deny a workspace"},
		{"reset", "Reset", "remove a saved trust decision"},
	} {
		addOperation(BranchTrust, op.id, op.title, op.desc)
	}
	addOption(BranchTrust, "version", "Version", "internal store format version", menu.ValueInt, false, true, false)
	addSection(BranchTrust, "decisions", "Decisions", "workspace trust decisions", true, false)
	addSection("trust:decisions", "<workspace>", "Workspace", "workspace trust entry template", true, false)
	addOption("trust:decisions.<workspace>", "decision", "Decision", "stored trust decision: trusted or denied", menu.ValueEnum, true, false, false)
	addOption("trust:decisions.<workspace>", "updated", "Updated", "timestamp of last decision change", menu.ValueString, true, false, false)

	// auth.yaml
	addBranch(BranchAuth, "Auth", "auth.yaml: stored credentials (secret values are never displayed)")
	for _, op := range []struct{ id, title, desc string }{
		{"status", "Status", "show credential status without secrets"},
		{"set", "Set credential", "store a credential via hidden input"},
		{"login", "Login", "store a credential via hidden input"},
		{"logout", "Logout", "remove stored credential"},
		{"check", "Check credentials", "check configured provider credentials"},
		{"print-api-key", "Print API key", "explicitly print a stored API key"},
		{"print-bearer-token", "Print bearer token", "explicitly print a stored OAuth token"},
	} {
		addOperation(BranchAuth, op.id, op.title, op.desc)
	}
	addSection(BranchAuth, "entries", "Entries", "stored credential entries", true, false)
	addSection("auth:entries", "<provider>", "Provider", "credential entry template; secrets are hidden", true, false)
	addOption("auth:entries.<provider>", "type", "Type", "credential type: api_key or oauth", menu.ValueEnum, true, false, false)
	addOption("auth:entries.<provider>", "key", "API key", "stored API key (never displayed)", menu.ValueSecret, true, false, true)
	addOption("auth:entries.<provider>", "token", "Bearer token", "stored OAuth token (never displayed)", menu.ValueSecret, true, false, true)

	if err := tr.Validate(); err != nil {
		panic(fmt.Sprintf("config: invalid menu tree: %v", err))
	}
	return tr
}

// BuildRedactionMenuTree constructs the schema-addressed menu tree of
// redaction.yaml: the command operations plus one projects.<workspace>.policy
// leaf for every stored workspace and for the current workspace (D-130 §5.2).
func BuildRedactionMenuTree(dir, workspace string) *menu.Tree {
	tr := menu.NewTree()
	must := func(node *menu.Node, err error) *menu.Node {
		if err != nil {
			panic(fmt.Sprintf("config: build redaction menu tree: %v", err))
		}
		return node
	}
	if _, err := tr.AddBranch(BranchRedaction, "Redaction", "redaction.yaml: workspace-scope policy decisions"); err != nil {
		panic(fmt.Sprintf("config: build redaction menu tree: %v", err))
	}
	for _, op := range []struct{ id, title, desc string }{
		{"status", "Status", "show effective redaction status"},
		{"policy", "Policy", "show the effective redaction policy"},
		{"reset", "Reset", "reset the workspace redaction policy"},
		{"preview", "Preview", "mask text for the provider without sending it"},
		{"templates", "Templates", "print the embedded template library (YAML)"},
	} {
		must(tr.Add(BranchRedaction, menu.Node{
			ID: op.id, Kind: menu.KindOperation, Title: op.title, Description: op.desc, Live: true,
		}))
	}
	must(tr.AddSection(BranchRedaction, "projects", "Projects", "workspace-scope redaction policies"))
	for _, ws := range redactionPolicyWorkspaces(dir, workspace) {
		must(tr.Add(BranchRedaction+":projects", menu.Node{
			ID: ws, Kind: menu.KindSection, Title: ws, Description: "workspace redaction policy entry", Live: true,
		}))
		must(tr.Add(BranchRedaction+":projects."+ws, menu.Node{
			ID: "policy", Kind: menu.KindOption, ValueKind: menu.ValueEnum, Title: "Policy",
			Description: "redaction policy for this workspace: ask, mask or send", Live: true,
		}))
	}
	if err := tr.Validate(); err != nil {
		panic(fmt.Sprintf("config: invalid redaction menu tree: %v", err))
	}
	return tr
}

type optionSpec struct {
	id        string
	title     string
	desc      string
	kind      menu.ValueKind
	sensitive bool
}

func limitTreeOptions() []optionSpec {
	return []optionSpec{
		{"bash-timeout-ms", "Bash timeout", "shell command timeout in milliseconds", menu.ValueInt, false},
		{"bash-max-output-bytes", "Bash max output", "shell output cap in bytes", menu.ValueInt, false},
		{"read-max-bytes", "Read max bytes", "read tool byte cap", menu.ValueInt, false},
		{"search-max-lines", "Search max lines", "grep match cap", menu.ValueInt, false},
		{"llm-timeout-seconds", "LLM timeout", "provider HTTP timeout in seconds", menu.ValueInt, false},
		{"extension-timeout-seconds", "Extension timeout", "extension timeout in seconds", menu.ValueInt, false},
		{"session-max-tokens", "Session max tokens", "session token cap (0=unlimited)", menu.ValueInt, false},
		{"session-max-cost", "Session max cost", "session cost cap (0=unlimited)", menu.ValueFloat, false},
		{"session-max-duration-seconds", "Session max duration", "session duration cap in seconds (0=unlimited)", menu.ValueInt, false},
		{"parallel-subagents", "Parallel subagents", "concurrent subagent cap", menu.ValueInt, false},
		{"bash-memory-mb", "Bash memory MB", "shell memory cap (0=unlimited)", menu.ValueInt, false},
		{"bash-process-max", "Bash process max", "shell process cap (0=unlimited)", menu.ValueInt, false},
		{"bash-file-size-mb", "Bash file size MB", "shell file size cap (0=unlimited)", menu.ValueInt, false},
	}
}

func modelTreeOptions() []optionSpec {
	return []optionSpec{
		{"name", "Name", "human-readable model name", menu.ValueString, false},
		{"api", "API", "model API override", menu.ValueEnum, false},
		{"base-url", "Base URL", "model API base URL override", menu.ValueString, false},
		{"auth-ref", "Auth reference", "credential entry override", menu.ValueString, false},
		{"api-key-env", "API key env", "credential env override", menu.ValueString, false},
		{"proxy", "Proxy", "model HTTP/SOCKS5 proxy: http://user:password@host:port or socks5://user:password@host:port (anonymous omits credentials; default ports 3128/1080; empty inherits provider/global http-proxy; priority model > provider > global; not needed by default)", menu.ValueString, true},
		{"tls-insecure", "TLS insecure", "disable TLS certificate verification for this model LLM requests (explicit opt-in for a self-signed gateway; default false; effective value is provider OR model)", menu.ValueBool, false},
		{"headers", "Headers", "extra HTTP headers (sensitive values)", menu.ValueMap, true},
		{"context-window", "Context window", "model context size in tokens", menu.ValueInt, false},
		{"max-tokens", "Max tokens", "model output limit", menu.ValueInt, false},
		{"input", "Input modalities", "supported input modalities", menu.ValueList, false},
		{"output", "Output modalities", "supported output modalities", menu.ValueList, false},
		{"thinking", "Thinking", "supports thinking/reasoning", menu.ValueBool, false},
		{"tools", "Tools", "supports tool calls", menu.ValueBool, false},
		{"compat", "Compat", "provider-specific compatibility flags", menu.ValueMap, false},
		{"input-cost", "Input cost", "price per 1M input tokens", menu.ValueFloat, false},
		{"output-cost", "Output cost", "price per 1M output tokens", menu.ValueFloat, false},
		{"cache-read-cost", "Cache read cost", "price per 1M cached input tokens", menu.ValueFloat, false},
		{"cache-write-cost", "Cache write cost", "price per 1M cache write tokens", menu.ValueFloat, false},
		{"currency", "Currency", "pricing currency code", menu.ValueString, false},
		{"power-watts", "Power watts", "local model power draw", menu.ValueFloat, false},
		{"energy-price-kwh", "Energy price kWh", "electricity price per kWh", menu.ValueFloat, false},
		{"energy-j-per-token", "Energy J/token", "calibrated joules per token", menu.ValueFloat, false},
	}
}

func mcpServerTreeOptions() []optionSpec {
	return []optionSpec{
		{"command", "Command", "stdio executable", menu.ValueString, false},
		{"args", "Args", "stdio command arguments", menu.ValueList, false},
		{"env", "Env", "stdio environment variables (sensitive values)", menu.ValueMap, true},
		{"cwd", "Cwd", "stdio working directory", menu.ValueString, false},
		{"url", "URL", "HTTP/SSE endpoint", menu.ValueString, false},
		{"headers", "Headers", "HTTP headers (sensitive values)", menu.ValueMap, true},
		{"enabled", "Enabled", "server active state (default true)", menu.ValueBool, false},
		{"exposure", "Exposure", "tool exposure: direct, codemode or deferred", menu.ValueEnum, false},
	}
}

func mcpOAuthTreeOptions() []optionSpec {
	return []optionSpec{
		{"client-id", "Client ID", "OAuth client id", menu.ValueString, false},
		{"client-secret", "Client secret", "OAuth client secret (never displayed)", menu.ValueSecret, true},
		{"callback-port", "Callback port", "fixed OAuth callback port (0=free)", menu.ValueInt, false},
		{"auth-server-metadata-url", "Auth metadata URL", "OAuth authorization server metadata URL", menu.ValueString, false},
		{"scope", "Scope", "OAuth scope", menu.ValueString, false},
	}
}

func permissionRuleTreeOptions() []optionSpec {
	return []optionSpec{
		{"id", "ID", "rule id", menu.ValueString, false},
		{"tool", "Tool", "tool/action name", menu.ValueString, false},
		{"resource", "Resource", "resource pattern", menu.ValueString, false},
		{"effect", "Effect", "rule effect: allow, ask or deny", menu.ValueEnum, false},
		{"scope", "Scope", "rule scope: project, user or session", menu.ValueEnum, false},
		{"created", "Created", "creation timestamp", menu.ValueString, false},
		{"source", "Source", "effective rule source", menu.ValueString, false},
		{"workspace", "Workspace", "canonical workspace path", menu.ValueString, false},
	}
}

// menuAPIChoices returns the canonical provider API identifiers.
func menuAPIChoices() []string {
	apis := llm.SupportedAPIs()
	out := append([]string(nil), apis...)
	sort.Strings(out)
	return out
}

// EOF: "tree.go"
