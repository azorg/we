// File: "tree.go"

package config

import (
	"fmt"
	"sort"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/menu"
)

// Branch names are the seven top-level configuration/state files.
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
	addOption(BranchConfig, "max-steps", "Max steps", "agent/tool iteration limit", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "auto-continue-at-usage-limit", "Auto-continue", "continue after provider usage-limit reset", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "session-dir", "Session directory", "session storage directory override", menu.ValueString, false, true, false)
	addOption(BranchConfig, "default-project-trust", "Default project trust", "untrusted project default: ask, trusted or denied", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "subagent-max-depth", "Subagent max depth", "nested subagent recursion depth", menu.ValueInt, false, true, false)
	addOption(BranchConfig, "log-level", "Log level", "CLI diagnostics log level", menu.ValueEnum, false, true, false)
	addOption(BranchConfig, "strict-config", "Strict config", "treat unknown keys as errors", menu.ValueBool, false, true, false)
	addOption(BranchConfig, "http-proxy", "HTTP proxy", "global HTTP/SOCKS5 proxy: http://user:password@host:port or socks5://user:password@host:port (anonymous omits credentials; default ports 3128/1080; empty inherits environment; not needed by default)", menu.ValueString, false, true, true)

	addSection(BranchConfig, "ui", "UI", "interface settings", true, false)
	addOption("config:ui", "lang", "Language", "interface language: auto, ru or en", menu.ValueEnum, true, false, false)

	addSection(BranchConfig, "redaction", "Redaction", "reversible masking of sensitive data", true, false)
	addOption("config:redaction", "disable", "Disable redaction", "disable reversible masking", menu.ValueBool, true, false, false)
	addOption("config:redaction", "entities", "Entities", "auto-detected entity types (comma-separated)", menu.ValueList, true, false, false)
	addOption("config:redaction", "allowlist", "Allowlist", "literal values never masked", menu.ValueList, true, false, false)
	addOption("config:redaction", "tags", "Tags", "literal:TAG mapping", menu.ValueMap, true, false, false)
	addOption("config:redaction", "style", "Style", "replacement style: placeholder or surrogate", menu.ValueEnum, true, false, false)
	addSection("config:redaction", "markers", "Inline markers", "explicit inline masking markers", true, false)
	addOption("config:redaction.markers", "enabled", "Markers enabled", "enable inline masking markers", menu.ValueBool, true, false, false)
	addOption("config:redaction.markers", "prefix", "Marker prefix", "opening marker sequence", menu.ValueString, true, false, false)
	addOption("config:redaction.markers", "close", "Marker close", "closing marker sequence", menu.ValueString, true, false, false)
	addOption("config:redaction.markers", "escape", "Marker escape", "escape sequence for literal markers", menu.ValueString, true, false, false)

	addSection(BranchConfig, "compaction", "Compaction", "automatic context compaction", false, true)
	addOption("config:compaction", "enabled", "Compaction enabled", "enable automatic compaction", menu.ValueBool, false, true, false)
	addOption("config:compaction", "reserve-tokens", "Reserve tokens", "context reserve kept for response", menu.ValueInt, false, true, false)
	addOption("config:compaction", "keep-recent-tokens", "Keep recent tokens", "recent message budget (0=default)", menu.ValueInt, false, true, false)
	addOption("config:compaction", "branch-summary", "Branch summary", "include branch summary when forking", menu.ValueBool, false, true, false)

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
