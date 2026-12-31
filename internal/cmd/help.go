// File: "help.go"

package cmd

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/version"
)

// helpMode returns "short" for -h/--h, "full" for -help/--help, or "".
// Scanning stops at "--".
func helpMode(args []string) string {
	for _, a := range args {
		if a == "--" {
			return ""
		}
		switch a {
		case "-h", "--h":
			return "short"
		case "-help", "--help":
			return "full"
		}
	}
	return ""
}

// helpFlag describes one option in the short/full help output.
type helpFlag struct {
	// Name is printed after a leading dash (for example "model" or "c").
	Name string

	// Type is the option type label (string, int, bool, or empty).
	Type string

	// Default is the default value text when meaningful.
	Default string

	// Desc is the English one-line description.
	Desc string
}

// helpSpec is the complete help metadata for one command or subcommand.
type helpSpec struct {
	Usage       string
	Summary     string
	Description string
	Commands    [][2]string
	Env         [][2]string
	Flags       []helpFlag
	Examples    []string
}

var globalEnv = [][2]string{
	{"WE_AGENT_DIR", "agent directory (default ~/.we)"},
	{"WE_LOG_FILE", "optional private log file (default: stderr or interactive transcript)"},
	{"WE_PROVIDER", "override default provider name"},
	{"WE_MODEL", "override default model identifier"},
	{"WE_BASE_URL", "override provider API base URL"},
	{"WE_PERMISSION_MODE", "tool permission mode (chat|ask|read-all|accept-edits|full-access|all)"},
	{"WE_MAX_TOKENS", "maximum tokens per model response"},
	{"WE_MAX_STEPS", "maximum model/tool steps per run"},
	{"WE_SESSION_DIR", "session storage directory override"},
	{"WE_LOG_LEVEL", "xlog level; WE_LOG_* configures xlog (default format: tint)"},
	{"WE_OFFLINE", "disable startup network operations (1/true)"},
	{"WE_VERBOSE", "force verbose startup diagnostics (1/true)"},
	{"OPENAI_API_KEY", "credential for OpenAI-compatible providers"},
	{"ANTHROPIC_API_KEY", "credential for Anthropic Messages providers"},
	{"GOOGLE_API_KEY", "credential for Google Generative AI providers"},
	{"GEMINI_API_KEY", "fallback credential for Google Generative AI"},
}

func helpSpecs() map[string]helpSpec {
	specs := map[string]helpSpec{
		"we": {
			Usage:       "we [options] [--] [@files...] [messages...] | we [global flags] <command> [args...]",
			Summary:     "We Extend (we) — lightweight local AI coding agent",
			Description: "we runs cloud and local LLM providers for terminal coding tasks. It supports one-shot prompts with tools, sessions, YAML/JSON configuration, credential storage and multiple provider APIs. Without a registered command, the first non-option argument is treated as a prompt for the default run command (same as we run); use -- to pass a prompt that starts with a dash. Several commands can run sequentially in one line through the -then/--then separator (one or two leading dashes, as the flag package accepts); execution stops at the first non-zero exit code.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "h", Desc: "show the short option list"},
				{Name: "h-alias", Type: "", Desc: "alias: --h"},
				{Name: "help", Desc: "show full help with description, environment, flags and examples"},
				{Name: "help-alias", Desc: "alias: --help (also: we help [command])"},
				{Name: "v", Desc: "print version and build metadata"},
				{Name: "version", Desc: "print version and build metadata"},
				{Name: "genconf", Desc: "print a commented YAML configuration template to stdout"},
				{Name: "genconf-yaml", Type: "FILE", Desc: "write a YAML configuration template to FILE"},
				{Name: "genconf-json", Type: "FILE", Desc: "write a JSON configuration template to FILE"},
				{Name: "mkconf", Desc: "create the configuration file with defaults"},
				{Name: "updateconf", Desc: "add new keys to the configuration file preserving existing values"},
				{Name: "backup", Desc: "keep a .bak copy with --updateconf"},
				{Name: "no-comments", Desc: "do not add generated YAML key comments"},
				{Name: "showconf", Desc: "print the effective configuration"},
				{Name: "reset", Desc: "remove configuration files from the agent directory"},
				{Name: "agent-dir", Type: "DIR", Desc: "override the agent directory before the command (same as WE_AGENT_DIR; also --agent-dir=DIR)"},
				{Name: privGuardOffFlag, Type: "bool", Desc: privGuardOffHelp},
				{Name: "workdir", Type: "DIR", Desc: "change the working directory before the command; leading tilde expands (alias -C)"},
				{Name: "C", Type: "DIR", Desc: "alias for --workdir"},
				{Name: "tui-mode", Type: "string", Desc: "TUI mode before the command: fullscreen (default) or regular"},
				{Name: "resume", Type: "ID", Desc: "resume a saved session by ID: opens the TUI by default, or runs a prompt/command on it"},
				{Name: "verbose", Desc: "force verbose startup diagnostics and debug logging"},
				{Name: "log-level", Type: "string", Desc: "xlog level; all -log-* options are available before the command"},
				{Name: "offline", Desc: "disable startup network operations (same as WE_OFFLINE=1)"},
				{Name: "export", Type: "FILE [out]", Desc: "export a session file or ID to HTML (or JSONL by .jsonl extension) and exit"},
				{Name: "p", Desc: "print mode: run one prompt and print the assistant text"},
				{Name: "print", Desc: "print mode: run one prompt and print the assistant text"},
			},
			Examples: []string{
				`we "explain internal/cmd"`,
				`we --no-session -- "-leading dash prompt"`,
				`we --list-models local`,
				`we -p "explain internal/cmd"`,
				`we run --model local/llama3.1 "list Go files"`,
				`we models add --provider local --api ollama --base-url http://localhost:11434 --model llama3.1`,
				`we models list --json`,
				`we ls`,
				`we say-read once --then say-test`,
				`we --resume <session-id>`,
				`we --export session.jsonl out.html`,
				`we --export session.jsonl`,
				`we -h`,
				`we --help`,
			},
		},
		"run": {
			Usage:       "we run [flags] <prompt...>",
			Summary:     "Run one prompt through the tool-using agent loop",
			Description: "Sends a prompt to the selected provider/model, runs built-in tools when requested by the model, saves the session and prints the final assistant text.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "provider", Type: "string", Desc: "provider name (default: config default provider)"},
				{Name: "model", Type: "string", Desc: "model identifier or provider/model[:thinking]"},
				{Name: "m", Type: "string", Desc: "alias for --model"},
				{Name: "base-url", Type: "string", Desc: "provider API base URL override"},
				{Name: "api-key", Type: "string", Desc: "API key override (prefer env or we auth set)"},
				{Name: "mode", Type: "string", Default: "text", Desc: "output mode: text, json (JSONL events) or rpc (JSONL stdin/stdout)"},
				{Name: "permission-mode", Type: "string", Default: "chat", Desc: "permission mode: chat, ask (alias read-all), accept-edits, full-access (alias all)"},
				{Name: privGuardOffFlag, Type: "bool", Desc: privGuardOffHelp},
				{Name: "full-access", Type: "bool", Desc: "skip tool approvals for this run (same as --permission-mode full-access)"},
				{Name: "yolo", Type: "bool", Desc: "alias for --full-access"},
				{Name: "auto", Type: "bool", Desc: "allow all tools (same as --permission-mode full-access)"},
				{Name: "continue", Type: "bool", Desc: "continue the latest session for this directory"},
				{Name: "c", Type: "bool", Desc: "alias for --continue"},
				{Name: "resume", Type: "bool", Desc: "resume the latest session for this directory (interactive picker in TUI)"},
				{Name: "r", Type: "bool", Desc: "alias for --resume"},
				{Name: "session", Type: "string", Desc: "session path or ID to open or create"},
				{Name: "session-id", Type: "string", Desc: "use this session ID (create it when missing)"},
				{Name: "fork", Type: "string", Desc: "fork a session by path or ID into the current directory"},
				{Name: "name", Type: "string", Desc: "set the session display name"},
				{Name: "n", Type: "string", Desc: "alias for --name"},
				{Name: "models", Type: "string", Desc: "comma-separated model patterns for /model and Ctrl+P cycling"},
				{Name: "tui-mode", Type: "string", Desc: "TUI mode: fullscreen or regular (validated for compatibility)"},
				{Name: "session-dir", Type: "string", Desc: "session storage directory (default ~/.we/sessions)"},
				{Name: "no-session", Type: "bool", Desc: "do not load or save a session"},
				{Name: "no-mcp", Type: "bool", Desc: "do not start configured MCP servers"},
				{Name: "no-context-files", Type: "bool", Desc: "do not load AGENTS.md/CLAUDE.md context files (alias -nc)"},
				{Name: "preview-request", Type: "bool", Desc: "print the masked provider request and exit without sending"},
				{Name: "redaction-policy", Type: "string", Desc: "redaction policy for this run: ask, mask, send (overrides config)"},
				{Name: "verbose", Type: "bool", Desc: "force verbose startup diagnostics and debug logging"},
				{Name: "log-level", Type: "string", Desc: "xlog level (all -log-* options supported)"},
				{Name: "offline", Type: "bool", Desc: "disable startup network operations (same as WE_OFFLINE=1)"},
				{Name: "extension", Type: "string", Desc: "load an extension directory or manifest (repeatable; alias -e)"},
				{Name: "no-extensions", Type: "bool", Desc: "disable extension discovery (explicit paths still load; alias -ne)"},
				{Name: "skill", Type: "string", Desc: "load a skill file or directory (repeatable)"},
				{Name: "no-skills", Type: "bool", Desc: "disable skill discovery (explicit paths still load; alias -ns)"},
				{Name: "prompt-template", Type: "string", Desc: "load a prompt template file or directory (repeatable)"},
				{Name: "no-prompt-templates", Type: "bool", Desc: "disable prompt template discovery (alias -np)"},
				{Name: "theme", Type: "string", Desc: "load a theme file or directory (repeatable; interactive TUI only)"},
				{Name: "use-theme", Type: "string", Desc: "set the initial interactive theme (interactive TUI only; validated here)"},
				{Name: "no-themes", Type: "bool", Desc: "disable user theme discovery (interactive TUI only)"},
				{Name: "approve", Type: "bool", Desc: "trust project resources for this run only (no trust store write); alias -a"},
				{Name: "no-approve", Type: "bool", Desc: "do not trust project resources for this run only; alias -na"},
				{Name: "system-prompt", Type: "string", Desc: "system prompt text or file path (overrides default)"},
				{Name: "thinking", Type: "string", Desc: "thinking level: off, minimal, low, medium, high, xhigh, max"},
				{Name: "append-system-prompt", Type: "string", Desc: "append text or file path to the system prompt (repeatable)"},
				{Name: "t", Type: "string", Desc: "tool allowlist or +name/-name adjustments (repeatable; alias --tools)"},
				{Name: "tools", Type: "string", Desc: "tool allowlist or +name/-name adjustments (repeatable)"},
				{Name: "xt", Type: "string", Desc: "exclude tools by name/glob (repeatable; alias --exclude-tools)"},
				{Name: "exclude-tools", Type: "string", Desc: "exclude tools by name/glob (repeatable)"},
				{Name: "nt", Type: "bool", Desc: "disable all tools (alias --no-tools)"},
				{Name: "no-tools", Type: "bool", Desc: "disable all tools"},
				{Name: "nbt", Type: "bool", Desc: "disable built-in tools (alias --no-builtin-tools)"},
				{Name: "no-builtin-tools", Type: "bool", Desc: "disable built-in tools (MCP tools remain)"},
				{Name: "list-models", Type: "bool", Desc: "list configured models matching optional search text and exit"},
				{Name: "max-tokens", Type: "int", Default: "config/default", Desc: "maximum tokens per model response"},
				{Name: "max-steps", Type: "int", Default: "config/default", Desc: "step checkpoint interval (productive windows continue automatically)"},
				{Name: "minillm", Type: "bool", Desc: "use the runtime we/minillm pseudo-model (requires we-minillm)"},
				{Name: "minillm-full", Type: "bool", Desc: "with --minillm: use the full prompt profile (AGENTS.md, skills, tools) instead of the compact one"},
				{Name: "minillm-context", Type: "int", Default: "16384", Desc: "with --minillm: context window in tokens (512..32768)"},
			},
			Examples: []string{
				`we run "read README.md and summarize it"`,
				`we run --model local/llama3.1 --auto "fix the failing test"`,
				`we run --yolo "run the full test suite and clean up"`,
				`we run --provider openai --model gpt-4o-mini "explain go.mod"`,
				`we run -c "continue the previous session"`,
				`we run @README.md "summarize this file"`,
				`printf "explain go.mod" | we run`,
			},
		},
		"config": {
			Usage:       "we config [--path FILE] [<path> [<value>] | unset <path> | show|validate|reload ...] [options]",
			Summary:     "Edit config.yaml (per-file configuration commands)",
			Description: "Every state file has its own top-level command: config (config.yaml), models (models.yaml), keys (keybindings.yaml), mcp (mcp.yaml), permissions (permissions.yaml), trust (trust.yaml), auth (auth.yaml) and redaction (redaction.yaml workspace policies and policy operations); the same commands exist in the TUI with a leading slash. A leaf path is given inside its own command without a prefix (for example theme, ui.lang, permission-mode, http-proxy, default-model). Grammar: <command> <path> prints a value, <command> <path> <value> sets it, <command> unset <path> resets it; TAB completes paths and cycles allowed values. Without arguments on a TTY the interactive tree of the command file opens (TAB/Shift+Tab cycle, Enter opens/applies, Esc backs up/cancels, typing filters); without a TTY it prints usage. Project state files are addressed with the shared options --path FILE (config, models, mcp: the given file is read and written, including the tree root) and --scope project [--project <ws>] (mcp: the project .we/mcp.yaml; the default workspace is the current directory); the project .we/permissions.yaml is read-only (W-REQ-14). Removed forms (we config <branch>, <branch>:<path>, the get/set verbs) return a canonical hint without executing.",
			Commands: [][2]string{
				{"<path>", "print one effective value (for example theme or ui.lang)"},
				{"<path> <value>", "set one value (values with spaces need quotes; an empty string is a value)"},
				{"unset <path>", "reset one optional value to its default"},
				{"show [target]", "print effective configuration, a file or a path value"},
				{"validate [target]", "validate configuration files, a file or a path"},
				{"reload", "reload and validate configuration from disk"},
				{"init", "create a configuration file with defaults (CLI-only file op)"},
				{"path", "print the configuration file path (CLI-only file op)"},
				{"migrate", "add new keys while preserving values/comments (CLI-only file op)"},
				{"edit", "open the configuration file in $VISUAL/$EDITOR and validate it"},
				{"reset", "remove configuration files from the agent directory"},
				{"models ...", "separate command for models.yaml (list/add/edit/remove/provider/model/energy/calibrate)"},
				{"keys ...", "separate command for keybindings.yaml (list/reset/--defaults/<action>)"},
				{"mcp ...", "separate command for mcp.yaml (list/add/remove/enable/disable/expose/probe/call/login/logout)"},
				{"permissions ...", "separate command for permissions.yaml (list/allow/deny/revoke/reset/read-all/all/mode)"},
				{"trust ...", "separate command for trust.yaml (status/allow/deny/reset/list)"},
				{"auth ...", "separate command for auth.yaml (status/set/login/logout/check/print-*)"},
				{"redaction ...", "separate command for redaction.yaml (projects.<workspace>.policy, status/policy/reset/preview/templates)"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
			},
			Examples: []string{
				`we config`,
				`we config theme`,
				`we config theme gost`,
				`we config ui.lang ru`,
				`we config permission-mode ask`,
				`we config unset theme`,
				`we models default-model local/llama3.1`,
				`we keys app.model.select "ctrl+l, alt+x"`,
				`we config show`,
				`we config show --format json`,
				`we config show theme`,
				`we config validate`,
				`we config reload`,
				`we config --path .we/config.yaml theme gost`,
				`we models`,
				`we models list --json`,
				`we models add --provider local --api ollama --base-url http://localhost:11434 --model llama3.1`,
				`we keys --defaults`,
				`we mcp list`,
				`we permissions list`,
				`we trust status`,
				`we auth status --provider anthropic`,
				`we redaction status --json`,
				`we redaction preview "alice@example.com"`,
			},
		},
		"config unset": {
			Usage:       "we config unset [--path FILE] [--no-comments] <path>",
			Summary:     "Reset one optional configuration/state value to its default",
			Description: "Resets a leaf path of config.yaml through config.Service/menu.Source; unknown paths and removed forms are rejected with a canonical suggestion.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
			},
			Examples: []string{
				`we config unset theme`,
				`we config unset ui.lang`,
				`we config unset redaction.markers.prefix`,
			},
		},
		"config show": {
			Usage:       "we config show [branch | branch:path | file] [--path FILE] [--format yaml|json]",
			Summary:     "Show effective configuration, a branch summary or one canonical value",
			Description: "With no target prints the effective configuration (yaml or json). A branch name prints that branch summary without secrets; branch:path prints one value (secrets masked); a file path is treated as the configuration file.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "format", Type: "string", Desc: "output format: yaml|json"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
			},
			Examples: []string{
				`we config show`,
				`we config show --format json`,
				`we config show models`,
				`we config show theme`,
				`we config show /path/to/config.yaml`,
			},
		},
		"config validate": {
			Usage:       "we config validate [branch | branch:path | file] [--path FILE]",
			Summary:     "Validate configuration files, a branch or one canonical path",
			Description: "Validates the effective configuration and reports warnings; an optional branch, branch:path or file limits validation to that target.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "path", Type: "string", Desc: "configuration file path"},
			},
			Examples: []string{
				`we config validate`,
				`we config validate config`,
				`we config validate models`,
				`we config validate theme`,
			},
		},
		"models": {
			Usage:       "we models [--path FILE] [--interactive] | we models <list|add|edit|remove|provider|model|energy|calibrate> ...",
			Summary:     "Manage providers, models, default-model and energy in models.yaml",
			Description: "The single entry for model/provider management: interactive wizard on a TTY (or --interactive), list/search, add/edit with provider/model flags, remove, provider/model sub-operations, and energy show/set/clear/calibrate. Proxy URLs accept http://user:password@host:port (default port 3128) or socks5://user:password@host:port (default port 1080), anonymous proxies omit credentials; priority is model proxy > provider proxy > global http-proxy; empty inherits the next level and proxies are not needed by default. Credentials are stored only in auth.yaml (0600) via hidden input or --api-key-stdin and are never echoed or written to models.yaml; proxy passwords are never echoed.",
			Commands: [][2]string{
				{"list", "list or search models (--provider, --json)"},
				{"add", "add or update a provider/model (wizard flags, --api-key-stdin, --probe)"},
				{"edit", "edit an existing provider/model (wizard flags)"},
				{"remove", "remove a provider/model"},
				{"provider", "provider sub-operations: add, edit, remove, list"},
				{"model", "model sub-operations: add, edit, remove, list, default"},
				{"energy", "show, set or clear local energy fields for provider/model"},
				{"calibrate", "run needle benchmark and save energy-j-per-token"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "provider", Type: "string", Desc: "provider name"},
				{Name: "api", Type: "string", Default: "anthropic-messages", Desc: "API type for a new provider"},
				{Name: "base-url", Type: "string", Desc: "provider API base URL"},
				{Name: "proxy", Type: "string", Desc: "model HTTP/SOCKS5 proxy URL (empty clears; formats http://user:password@host:port or socks5://user:password@host:port; anonymous omits credentials; default ports 3128/1080)"},
				{Name: "provider-proxy", Type: "string", Desc: "provider HTTP/SOCKS5 proxy URL (empty clears; formats http://user:password@host:port or socks5://user:password@host:port; anonymous omits credentials; default ports 3128/1080)"},
				{Name: "tls-insecure", Type: "bool", Desc: "disable TLS certificate verification for this model LLM requests (explicit opt-in for a self-signed gateway; default false)"},
				{Name: "provider-tls-insecure", Type: "bool", Desc: "disable TLS certificate verification for this provider LLM requests (explicit opt-in for a self-signed gateway; default false)"},
				{Name: "model", Type: "string", Desc: "model identifier"},
				{Name: "name", Type: "string", Desc: "human-readable model name"},
				{Name: "context-window", Type: "int", Desc: "context window size in tokens (K/M suffixes accepted)"},
				{Name: "max-tokens", Type: "int", Desc: "maximum output tokens (K/M suffixes accepted)"},
				{Name: "thinking", Type: "bool", Desc: "model supports thinking/reasoning"},
				{Name: "tools", Type: "bool", Desc: "model supports tool calls"},
				{Name: "input-cost", Type: "float", Desc: "API price per 1M uncached input tokens"},
				{Name: "output-cost", Type: "float", Desc: "API price per 1M output tokens"},
				{Name: "currency", Type: "string", Desc: "pricing currency code (default USD)"},
				{Name: "power-watts", Type: "float", Desc: "local model power draw in watts"},
				{Name: "energy-price-kwh", Type: "float", Desc: "electricity price per kWh for local models"},
				{Name: "energy-j-per-token", Type: "float", Desc: "calibrated energy per token in joules"},
				{Name: "no-default", Type: "bool", Desc: "do not change default-model"},
				{Name: "api-key-stdin", Type: "bool", Desc: "read the API key from stdin (never echoed)"},
				{Name: "probe", Type: "bool", Desc: "probe the provider base URL reachability after saving"},
				{Name: "interactive", Type: "bool", Desc: "start the interactive model/provider wizard"},
				{Name: "json", Type: "bool", Desc: "print JSON (list/energy)"},
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
			},
			Examples: []string{
				`we models`,
				`we models list --json`,
				`we models add local llama3.1 --api ollama --base-url http://localhost:11434 --tools`,
				`echo "$OPENAI_API_KEY" | we models add --provider openai --api openai-completions --model gpt-4o-mini --api-key-stdin`,
				`we models provider add local --api ollama --base-url http://localhost:11434`,
				`we models provider edit local --proxy http://proxy.example:3128`,
				`we models model edit local llama3.1 --proxy socks5://user:password@127.0.0.1:1080`,
				`we models model list --provider local --json`,
				`we models model default local/llama3.1`,
				`we models remove local old-model`,
				`we models energy local/q --power-watts 220 --energy-price-kwh 0.15`,
				`we models calibrate local/q --power-watts 220 --runs 3 --json`,
				`we models --path .we/models.yaml list`,
			},
		},
		"keys": {
			Usage:       "we keys [<list|reset|--defaults> | <action> <keys|default|disable> | --interactive]",
			Summary:     "View or edit keybindings.yaml action bindings",
			Description: "Lists or edits action bindings in keybindings.yaml using internal/config keybindings. Without arguments on a TTY it opens the interactive editor (Enter keeps current, default/disable or key combinations apply, cancel aborts). --defaults resets all actions to built-in defaults; <action> <keys|default|disable> applies one binding.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "json", Type: "bool", Desc: "print JSON (list)"},
				{Name: "defaults", Type: "bool", Desc: "write built-in keybinding defaults"},
				{Name: "interactive", Type: "bool", Desc: "run the interactive editor (also for piped input)"},
			},
			Examples: []string{
				`we keys`,
				`we keys list --json`,
				`we keys reset`,
				`we keys --defaults`,
				`we keys app.model.select "Ctrl+L, Alt+X"`,
				`we keys app.model.select default`,
				`we keys app.model.select disable`,
			},
		},
		"mcp": {
			Usage:       "we mcp [--scope project|global] [--project <ws>] [--path FILE] <list|add|edit|remove|enable|disable|expose|probe|call|login|logout> [options]",
			Summary:     "Manage MCP servers in mcp.yaml",
			Description: "Manages external MCP servers in ~/.we/mcp.yaml (JSON mcp.json second/legacy) and project .we/mcp.yaml overlays (project entries override user entries). Supports stdio servers (command/args/env/cwd) and Streamable HTTP endpoints; runtime: mcp extensions can ship server configuration; secrets/header values are not printed by list. Addressing (W-REQ-15): --scope project [--project <ws>] makes the operations (including edit), the servers.<name>.* paths and the interactive tree read and write the project .we/mcp.yaml (default workspace: the current directory); --scope global is the default user file; --path FILE addresses an explicit file and wins over --scope.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "name", Type: "string", Desc: "server name (also positional)"},
				{Name: "command", Type: "string", Desc: "stdio executable"},
				{Name: "arg", Type: "string", Desc: "stdio argument (repeatable)"},
				{Name: "env", Type: "string", Desc: "env KEY=VALUE (repeatable)"},
				{Name: "url", Type: "string", Desc: "HTTP/SSE endpoint"},
				{Name: "exposure", Type: "string", Default: "direct", Desc: "tool exposure: direct|codemode|deferred"},
				{Name: "scope", Type: "string", Default: "global", Desc: "scope: global|project (project: .we/mcp.yaml)"},
				{Name: "project", Type: "string", Desc: "workspace path for project scope (default: current directory)"},
				{Name: "path", Type: "string", Desc: "MCP configuration file path (wins over --scope)"},
				{Name: "json", Type: "bool", Desc: "print JSON (list/probe/call)"},
			},
			Examples: []string{
				`we mcp list`,
				`we mcp add local --command /path/to/mcp-server --arg --stdio --env API_KEY=secret`,
				`we mcp add docs --url https://mcp.example/v1 --exposure deferred`,
				`we mcp --scope project --project /path/to/workspace add docs --url https://mcp.example/v1`,
				`we mcp --scope project servers.docs.exposure deferred`,
				`we mcp add firefox --command we-mcp-firefox --exposure direct`,
				`we mcp disable local`,
				`we mcp expose docs codemode`,
				`we mcp probe local --json`,
				`we mcp call local echo '{"text":"hi"}'`,
				`we mcp remove local`,
			},
		},
		"permissions": {
			Usage:       "we permissions <list|allow|deny|revoke|reset|mode|read-all|all> [options]",
			Summary:     "View and manage permission rules and the default mode",
			Description: "Single service for permission grants and revocations used by the CLI and TUI. Rules are stored by scope: session (memory), project (central ~/.we/permissions.yaml keyed by canonical workspace path), user (global). Directives read-all and all expand to allow/deny rules for all read tools or all built-in tools on every file and subdirectory (resource **); guard hard-denies and managed policy still apply. The project file .we/permissions.yaml is a read-only narrowing policy (W-REQ-14): commands never write it and only deny/ask rules apply; every grant or revoke writes the user permissions.yaml for the workspace (list with --project <ws> shows the project-file rules).",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "project", Type: "string", Desc: "workspace path (default: current directory)"},
				{Name: "scope", Type: "string", Default: "project", Desc: "rule scope: session, project, user, all"},
				{Name: "resource", Type: "string", Desc: "resource pattern (command, path, host; default * or directive **)"},
				{Name: "id", Type: "string", Desc: "rule id to revoke"},
				{Name: "tool", Type: "string", Desc: "tool/action name to revoke"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
			},
			Examples: []string{
				`we permissions list`,
				`we permissions allow read README.md`,
				`we permissions deny bash "rm -rf *"`,
				`we permissions revoke bash "git status *"`,
				`we permissions reset --scope project`,
				`we permissions mode full-access`,
				`we permissions read-all`,
				`we permissions all --scope session`,
			},
		},
		"trust": {
			Usage:       "we trust <status|allow|deny|reset|list> [workspace] [--json]",
			Summary:     "Manage project trust decisions in trust.yaml",
			Description: "Saves project trust decisions in ~/.we/trust.yaml keyed by canonical workspace path. Project resources (.we/ config/models/mcp/ext/skills/prompts/AGENTS.md/roles) load only after a trusted decision; --approve/-a and --no-approve/-na override it for one run without writing the trust store.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "json", Type: "bool", Desc: "print JSON"},
			},
			Examples: []string{
				`we trust status`,
				`we trust allow /path/to/project`,
				`we trust deny /path/to/project`,
				`we trust reset /path/to/project`,
				`we trust list`,
			},
		},
		"auth": {
			Usage:       "we auth <status|set|login|logout|check|print-api-key|print-bearer-token> [options]",
			Summary:     "Manage provider credentials in auth.yaml",
			Description: "Stores and checks provider API keys in ~/.we/auth.yaml (JSON auth.json is the second format), mode 0600. Environment variables are preferred for automation; stdin avoids exposing secrets in argv. Secret values are never shown by status/check/list; explicit print-api-key/print-bearer-token are the only commands that print credentials.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "provider", Type: "string", Desc: "provider name (required for single-provider subcommands)"},
				{Name: "api-key", Type: "string", Desc: "API key (prefer --api-key-stdin or env; visible in process args)"},
				{Name: "api-key-stdin", Type: "bool", Desc: "read API key from stdin"},
				{Name: "json", Type: "bool", Desc: "print JSON (status/check)"},
			},
			Examples: []string{
				`echo "$ANTHROPIC_API_KEY" | we auth set --provider anthropic --api-key-stdin`,
				`echo "$OPENAI_API_KEY" | we auth login --provider openai --api-key-stdin`,
				`we auth check --json`,
				`we auth status --provider local`,
				`we auth logout --provider anthropic`,
			},
		},
		"redaction": {
			Usage:       "we redaction [<path> [<value>] | unset <path> | <operations>] [options]",
			Summary:     "Redaction policy: redaction.yaml paths, status, policy, reset and masked preview",
			Description: "Owns redaction.yaml (workspace-scope policy decisions): we redaction projects.<workspace>.policy prints the stored policy, we redaction projects.<workspace>.policy <ask|mask|send> stores it, we redaction unset projects.<workspace>.policy removes the entry (the file is deleted when the store becomes empty); without arguments on a TTY the interactive tree of redaction.yaml opens (stored workspaces plus the current one); a removed markers/style spelling points at the config.yaml leaves (we config redaction.markers.*). Operations on config.yaml leaves: status prints effective masking settings and policy; policy prints the effective policy, policy <ask|mask|send> [--scope user|project] sets it (verbs like show/set are rejected with a hint); reset clears project/user policy; preview masks text for the provider without sending it; templates prints the embedded template library as YAML so it can be edited and loaded as an external library. Redaction settings use redaction.* leaves (we config redaction.policy ...).",
			Commands: [][2]string{
				{"<path>", "print a stored workspace policy (projects.<workspace>.policy)"},
				{"<path> <value>", "store a workspace policy (ask|mask|send)"},
				{"unset <path>", "remove a stored workspace policy"},
				{"status", "print effective masking settings and policy"},
				{"policy [ask|mask|send]", "print or set the effective policy (--scope user|project)"},
				{"reset [--scope project|user|all]", "clear project/user policy"},
				{"preview [<text>]", "mask text for the provider without sending it"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "json", Type: "bool", Desc: "print JSON (redaction status/preview)"},
			},
			Examples: []string{
				`we redaction`,
				`we redaction projects./path/to/workspace.policy mask`,
				`we redaction projects./path/to/workspace.policy`,
				`we redaction unset projects./path/to/workspace.policy`,
				`we redaction status --json`,
				`we redaction policy`,
				`we redaction policy mask --scope project`,
				`we redaction reset --scope project`,
				`we redaction preview "alice@example.com"`,
			},
		},
		"version": {
			Usage:       "we version",
			Summary:     "Print version and build metadata",
			Description: "Prints the product version, git hash and build time compiled into the binary.",
			Flags: []helpFlag{
				{Name: "v", Desc: "alias at top level for we version"},
				{Name: "version", Desc: "alias at top level for we version"},
			},
			Examples: []string{`we version`, `we --version`},
		},
		"tui": {
			Usage:       "we tui [flags]",
			Summary:     "Start the interactive terminal UI",
			Description: "Opens the interactive TUI with transcript, editor and footer. Supports slash commands for help, sessions, model selection and per-file configuration commands (/config, /models, /keys, /mcp, /permissions, /trust, /auth, /redaction); falls back to line mode when stdin/stdout is not a TTY. Running we with no arguments on a TTY also starts the TUI.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "model", Type: "string", Desc: "model reference provider/model[:thinking]"},
				{Name: "models", Type: "string", Desc: "comma-separated model patterns for /model and Ctrl+P cycling"},
				{Name: "permission-mode", Type: "string", Default: "chat", Desc: "permission mode: chat, ask (alias read-all), accept-edits, full-access (alias all)"},
				{Name: privGuardOffFlag, Type: "bool", Desc: privGuardOffHelp},
				{Name: "full-access", Type: "bool", Desc: "skip tool approvals for this TUI run (same as --permission-mode full-access)"},
				{Name: "yolo", Type: "bool", Desc: "alias for --full-access"},
				{Name: "auto", Type: "bool", Desc: "alias for --full-access"},
				{Name: "tui-mode", Type: "string", Default: "fullscreen", Desc: "TUI mode: fullscreen (alternate screen) or regular (native scrollback)"},
				{Name: "thinking", Type: "string", Desc: "initial thinking level: off, minimal, low, medium, high, xhigh, max"},
				{Name: "no-mcp", Type: "bool", Desc: "do not start configured MCP servers"},
				{Name: "no-context-files", Type: "bool", Desc: "do not load AGENTS.md/CLAUDE.md context files (alias -nc)"},
				{Name: "verbose", Type: "bool", Desc: "force verbose startup diagnostics and debug logging"},
				{Name: "log-level", Type: "string", Desc: "xlog level (all -log-* options supported)"},
				{Name: "offline", Type: "bool", Desc: "disable startup network operations (same as WE_OFFLINE=1)"},
				{Name: "extension", Type: "string", Desc: "load an extension directory or manifest (repeatable; alias -e)"},
				{Name: "no-extensions", Type: "bool", Desc: "disable extension discovery (explicit paths still load; alias -ne)"},
				{Name: "skill", Type: "string", Desc: "load a skill file or directory (repeatable)"},
				{Name: "no-skills", Type: "bool", Desc: "disable skill discovery (explicit paths still load; alias -ns)"},
				{Name: "prompt-template", Type: "string", Desc: "load a prompt template file or directory (repeatable)"},
				{Name: "no-prompt-templates", Type: "bool", Desc: "disable prompt template discovery (alias -np)"},
				{Name: "theme", Type: "string", Desc: "load a theme file or directory (repeatable; interactive TUI only)"},
				{Name: "use-theme", Type: "string", Desc: "set the initial interactive theme (interactive TUI only; validated here)"},
				{Name: "no-themes", Type: "bool", Desc: "disable user theme discovery (interactive TUI only)"},
				{Name: "continue", Type: "bool", Desc: "continue the latest session for this directory; alias -c"},
				{Name: "resume", Type: "bool", Desc: "open the session picker on startup; alias -r"},
				{Name: "session", Type: "string", Desc: "session path or ID to open or create"},
				{Name: "session-id", Type: "string", Desc: "use this session ID (create it when missing)"},
				{Name: "fork", Type: "string", Desc: "fork a session by path or ID into the current directory"},
				{Name: "name", Type: "string", Desc: "set the session display name; alias -n"},
				{Name: "approve", Type: "bool", Desc: "trust project resources for this TUI run only (no trust store write); alias -a"},
				{Name: "no-approve", Type: "bool", Desc: "do not trust project resources for this TUI run only; alias -na"},
				{Name: "session-dir", Type: "string", Desc: "session storage directory (default: config or ~/.we/sessions)"},
				{Name: "no-session", Type: "bool", Desc: "disable local session persistence in the TUI"},
				{Name: "system-prompt", Type: "string", Desc: "system prompt text or file path (overrides default)"},
				{Name: "append-system-prompt", Type: "string", Desc: "append text or file path to the system prompt (repeatable)"},
				{Name: "t", Type: "string", Desc: "tool allowlist or +name/-name adjustments (alias --tools)"},
				{Name: "tools", Type: "string", Desc: "tool allowlist or +name/-name adjustments"},
				{Name: "xt", Type: "string", Desc: "exclude tools by name/glob (alias --exclude-tools)"},
				{Name: "exclude-tools", Type: "string", Desc: "exclude tools by name/glob"},
				{Name: "no-tools", Type: "bool", Desc: "disable all tools"},
				{Name: "no-builtin-tools", Type: "bool", Desc: "disable built-in tools (MCP tools remain)"},
				{Name: "minillm", Type: "bool", Desc: "use the runtime we/minillm pseudo-model (requires we-minillm)"},
				{Name: "minillm-full", Type: "bool", Desc: "with --minillm: use the full prompt profile (AGENTS.md, skills, tools) instead of the compact one"},
				{Name: "minillm-context", Type: "int", Default: "16384", Desc: "with --minillm: context window in tokens (512..32768)"},
			},
			Examples: []string{
				`we tui`,
				`we tui --permission-mode full-access`,
				`we tui --model local/llama3.1`,
			},
		},
		"ext": {
			Usage:       "we ext <new|lint|test|invoke|config|list|pack|install|export|import|enable|disable|uninstall|keygen> [options]",
			Summary:     "Scaffold, lint and list extensions",
			Description: "Creates, validates, verifies and installs extension directories (manifest.yaml/json, runtime prompt|skill|lua|go|python|mcp, deny-by-default permissions). .we-pack carries MANIFEST.sha256/review-hash, optional detached Ed25519 MANIFEST.sig and is installed without executing its code; trusted keys live in ~/.we/trusted-keys (--trusted-keys). Enabled Lua extensions run in-process; Go/Python extensions run as JSON-RPC stdio processes inside Linux bubblewrap (D-36).",
			Commands: [][2]string{
				{"config NAME [KEY [VALUE] | --unset KEY]", "manage installed Lua settings without running code"},
				{"new <name>", "create extension scaffold (--runtime, --dir)"},
				{"lint <path>", "validate manifest/entry/permissions (--json)"},
				{"list", "list discovered extensions (--dir, --json)"},
				{"test <path>", "lint plus runtime smoke (Lua init/register, Go/Python sandboxed initialize/register)"},
				{"invoke <path> <tool> [json]", "invoke a tool from a Lua/Go/Python extension (--timeout)"},
				{"pack <path> [out]", "create .we-pack (tar.gz + MANIFEST.sha256; optional --sign-key)"},
				{"install <pack> --yes", "inspect review-hash/signature/permissions, then verify/extract (no execution; --overwrite, --trusted-keys, --review-token)"},
				{"keygen [--out PREFIX]", "generate Ed25519 signing key pair for .we-pack (PREFIX.key 0600, PREFIX.pub 0644)"},
				{"export/import", "aliases for pack/install"},
				{"enable/disable <name>", "persist enabled flag in ~/.we/extensions.yaml"},
				{"uninstall <name> --yes", "remove installed extension directory (~/.we/ext, --dir override)"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "runtime", Type: "string", Default: "prompt", Desc: "runtime: prompt|skill|lua|go|python|mcp"},
				{Name: "dir", Type: "string", Desc: "extensions root directory (default ~/.we/ext)"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
				{Name: "out", Type: "string", Desc: "output .we-pack path (pack)"},
				{Name: "yes", Type: "bool", Desc: "confirm install after reviewing package/permissions"},
				{Name: "overwrite", Type: "bool", Desc: "overwrite existing extension on install"},
				{Name: "sign", Type: "bool", Desc: "sign with default key (auto-generates Ed25519 key pair when missing)"},
				{Name: "sign-key", Type: "string", Desc: "Ed25519 private key PEM for detached MANIFEST.sig (auto-generated when missing)"},
				{Name: "trusted-keys", Type: "string", Desc: "directory with trusted .pub keys (install; default ~/.we/trusted-keys)"},
				{Name: "review-token", Type: "string", Desc: "expected package review hash sha256:<hex> or <hex> (install)"},
				{Name: "timeout", Type: "duration", Desc: "invoke timeout (default 5s)"},
			},
			Examples: []string{
				`we ext new hello --runtime prompt`,
				`we ext pack ~/.we/ext/hello`,
				`we ext keygen --out ./signer`,
				`we ext pack ~/.we/ext/hello --sign-key ./signer.key`,
				`we ext install hello-0.1.0.we-pack --yes --trusted-keys ~/.we/trusted-keys`,
				`we ext new calc --runtime lua --dir ~/.we/ext`,
				`we ext lint ~/.we/ext/hello`,
				`we ext test ~/.we/ext/hello --json`,
				`we ext invoke ~/.we/ext/calc calc_echo '{"text":"hi"}'`,
				`we ext list`,
			},
		},
		"pack": {
			Usage:       "we pack <path> [out] | we pack export <path> [out] | we pack import <pack> --yes",
			Summary:     "Pack, export or import extension packages",
			Description: "Top-level alias for extension packaging: packs an extension directory into a .we-pack archive (optional Ed25519 signature), or imports/installs a reviewed package. Installation never executes extension code and requires explicit --yes after reviewing the package hash/permissions.",
			Commands: [][2]string{
				{"pack <path> [out]", "create a .we-pack archive (alias: export)"},
				{"export <path> [out]", "create a .we-pack archive"},
				{"import <pack> --yes", "review and install a .we-pack archive"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "out", Type: "string", Desc: "output .we-pack path"},
				{Name: "sign", Type: "bool", Desc: "sign with the default Ed25519 key"},
				{Name: "sign-key", Type: "string", Desc: "Ed25519 private key PEM for detached MANIFEST.sig"},
				{Name: "yes", Type: "bool", Desc: "confirm install after reviewing package/permissions"},
				{Name: "overwrite", Type: "bool", Desc: "overwrite existing extension on install"},
				{Name: "trusted-keys", Type: "string", Desc: "directory with trusted .pub keys"},
				{Name: "review-token", Type: "string", Desc: "expected review hash sha256:<hex>"},
			},
			Examples: []string{
				`we pack ~/.we/ext/hello`,
				`we pack export ~/.we/ext/hello out.we-pack`,
				`we pack import out.we-pack --yes`,
			},
		},
		"list": {
			Usage:       "we list [--dir DIR] [--json]",
			Summary:     "List installed extensions and sources",
			Description: "Lists discovered extension directories (user, project and --dir) with name, version, runtime, state and path; alias for we ext list.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "dir", Type: "string", Desc: "extensions root directory"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
			},
			Examples: []string{`we list`, `we list --json`},
		},
		"install": {
			Usage:       "we install <pack> --yes [--overwrite] [--trusted-keys DIR]",
			Summary:     "Install an extension package",
			Description: "Reviews and installs a .we-pack archive without executing extension code; requires --yes after reviewing the review hash, permissions and signature. Alias for we ext install.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "dir", Type: "string", Desc: "destination extensions root (default ~/.we/ext)"},
				{Name: "yes", Type: "bool", Desc: "confirm install after review"},
				{Name: "overwrite", Type: "bool", Desc: "overwrite existing extension"},
				{Name: "trusted-keys", Type: "string", Desc: "directory with trusted .pub keys"},
				{Name: "review-token", Type: "string", Desc: "expected review hash sha256:<hex>"},
			},
			Examples: []string{`we install hello-0.1.0.we-pack --yes`},
		},
		"remove": {
			Usage:       "we remove <name> --yes [--dir DIR]",
			Summary:     "Remove an installed extension",
			Description: "Removes an installed extension directory and its enabled flag; requires explicit --yes. Alias for we ext uninstall.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "dir", Type: "string", Desc: "extensions root directory (default ~/.we/ext)"},
				{Name: "yes", Type: "bool", Desc: "confirm removing the extension directory"},
			},
			Examples: []string{`we remove hello --yes`},
		},
		"uninstall": {
			Usage:       "we uninstall <name> --yes [--dir DIR]",
			Summary:     "Remove an installed extension",
			Description: "Alias for we remove / we ext uninstall: removes the installed extension directory and its enabled flag after explicit --yes.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "dir", Type: "string", Desc: "extensions root directory (default ~/.we/ext)"},
				{Name: "yes", Type: "bool", Desc: "confirm removing the extension directory"},
			},
			Examples: []string{`we uninstall hello --yes`},
		},
		"update": {
			Usage:       "we update [self|source] [--extensions] [--models] [--all] [--force] [--self]",
			Summary:     "Check for updates",
			Description: "Update entry point for we, extensions and the model catalog. In 0.0.1 no update channel is configured, so the command fails closed with an explicit error instead of pretending success.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "extensions", Type: "bool", Desc: "update installed extensions"},
				{Name: "models", Type: "bool", Desc: "update the model catalog"},
				{Name: "all", Type: "bool", Desc: "update everything"},
				{Name: "force", Type: "bool", Desc: "force update even when versions match"},
				{Name: "self", Type: "bool", Desc: "update we itself"},
			},
			Examples: []string{`we update`, `we update --all`},
		},
		"ls": {
			Usage:       "we ls [--json] [--session-dir DIR]",
			Summary:     "List saved sessions",
			Description: "Lists saved JSONL sessions (shortcut for we session list) with ID, updated time, model, message count, working directory and optional name. The default session directory is ~/.we/sessions.",
			Commands: [][2]string{
				{"list", "list all saved sessions (alias: we session list)"},
			},
			Flags: []helpFlag{
				{Name: "json", Type: "bool", Desc: "print JSON"},
				{Name: "session-dir", Type: "string", Desc: "session storage directory"},
			},
			Examples: []string{
				`we ls`,
				`we ls --json`,
				`we say-read once --then say-test`,
				`we --resume <session-id>`,
			},
		},
		"session": {
			Usage:       "we session <list|ls|show|export|import|delete|fork|rename> [options]",
			Summary:     "Manage saved JSONL sessions",
			Description: "Lists, shows, exports, imports, deletes, forks and renames local sessions stored as JSONL (default ~/.we/sessions, overridden by WE_SESSION_DIR/config session-dir/--session-dir).",
			Commands: [][2]string{
				{"list", "list sessions (--json for machine output)"},
				{"ls", "alias for list (shortcut: we ls)"},
				{"show", "show session metadata/messages (--json)"},
				{"export <id> [file]", "export a session as JSONL (default) or HTML for browser viewing/import (--html / .html)"},
				{"import <file>", "import a JSONL or HTML session (--html forces HTML, --overwrite)"},
				{"delete", "delete a session by id"},
				{"fork", "fork a session with a new id (--name)"},
				{"rename", "rename a session"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "session-dir", Type: "string", Desc: "session storage directory"},
				{Name: "json", Type: "bool", Desc: "print JSON (list/show)"},
				{Name: "html", Type: "bool", Desc: "use HTML format for export/import"},
				{Name: "overwrite", Type: "bool", Desc: "overwrite existing session on import"},
				{Name: "name", Type: "string", Desc: "name for fork"},
			},
			Examples: []string{
				`we session list`,
				`we ls`,
				`we session list --json`,
				`we session show <id> --json`,
				`we session export <id> session.jsonl`,
				`we session export --html <id> session.html`,
				`we session import session.jsonl --overwrite`,
				`we session import --html session.html`,
				`we session fork <id> --name experiment`,
				`we session rename <id> "my task"`,
				`we session delete <id>`,
			},
		},
		"doctor": {
			Usage:       "we doctor [flags]",
			Summary:     "Diagnose configuration, providers, credentials, permissions and paths",
			Description: "Prints a safe diagnostic report (never prints secret values). Checks configuration validity, provider/model resolution, credential presence, permissions store/rules, redaction state, session directory and sandbox availability. Optional probes (--probe-local/--probe-api) perform a short unauthenticated HTTP request to configured base URLs.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "config", Type: "string", Desc: "configuration file path"},
				{Name: "session-dir", Type: "string", Desc: "session storage directory override"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
				{Name: "probe-local", Type: "bool", Desc: "probe local provider endpoints"},
				{Name: "probe-api", Type: "bool", Desc: "probe configured API endpoints (no credentials)"},
				{Name: "strict", Type: "bool", Desc: "exit 1 when warnings are present"},
			},
			Examples: []string{
				`we doctor`,
				`we doctor --json`,
				`we doctor --probe-local`,
				`we doctor --strict`,
			},
		},
		"audit": {
			Usage:       "we audit <list|export|path> [options]",
			Summary:     "View or export the local audit journal",
			Description: "Reads the append-only audit journal (~/.we/audit/audit.jsonl, 0600; WE_AUDIT_DIR overrides). Entries record normalized tool calls (resource and argument digests, mode, rule, approver, decision), subagent runs, and security-sensitive configuration changes; raw arguments and secrets are never stored.",
			Commands: [][2]string{
				{"list", "list recent journal entries (--json, --limit, --kind, --tool, --decision)"},
				{"ls", "alias for list"},
				{"export [file]", "export the journal as JSONL or JSON (--format json, --output)"},
				{"path", "print the journal file path"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "json", Type: "bool", Desc: "print JSON"},
				{Name: "limit", Type: "int", Desc: "show only the most recent N entries"},
				{Name: "kind", Type: "string", Desc: "filter by entry kind"},
				{Name: "tool", Type: "string", Desc: "filter by tool name"},
				{Name: "decision", Type: "string", Desc: "filter by decision"},
				{Name: "format", Type: "string", Desc: "export format: jsonl|json"},
				{Name: "output", Type: "string", Desc: "export output file"},
			},
			Examples: []string{
				`we audit list`,
				`we audit list --limit 20 --decision deny`,
				`we audit list --json`,
				`we audit export audit.jsonl`,
				`we audit export --format json`,
			},
		},
		"snapshot": {
			Usage:       "we snapshot <list|restore> [options]",
			Summary:     "List or restore pre-change file snapshots",
			Description: "Write/edit tool calls save the previous file content under ~/.we/snapshots/<id>/ before changing it. Use list to inspect snapshots and restore <id> to undo a change (overwrites existing files atomically or removes files created by the operation).",
			Commands: [][2]string{
				{"list", "list saved snapshots (--json)"},
				{"restore <id>", "restore one snapshot"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "json", Type: "bool", Desc: "print JSON (list)"},
			},
			Examples: []string{
				`we snapshot list`,
				`we snapshot restore 20261220T041500.000000000-abcd1234`,
			},
		},
		"diag": {
			Usage:       "we diag [--output FILE]",
			Summary:     "Create a secret-free diagnostic bundle for bug reports",
			Description: "Explicitly creates a .tar.gz bundle with version/platform, a sanitized report (config summary, provider/MCP names, credential presence booleans, permission rule count, sandbox kind, redaction flags), and recent normalized audit entries. Prints a warning and never includes API keys, prompts, raw tool arguments, session contents or log files.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "output", Type: "string", Desc: "output .tar.gz path (default we-diag-<timestamp>.tar.gz)"},
			},
			Examples: []string{
				`we diag`,
				`we diag --output /tmp/we-diag.tar.gz`,
			},
		},
		"idx": {
			Usage:       "we idx <build|check|stats|search|sym|refs|file|map|docs|export|mcp> [options]",
			Summary:     "Build and query the workspace index (code and documents)",
			Description: "Builds and queries the workspace index through external index provider extensions (for example index-go, index-c-family, index-rust, index-docs). Each provider owns its language analyzers and private SQLite store outside git; the host selects providers by action and filters, validates untrusted provider replies, merges and deduplicates records and redacts secret-like values. Results use compact path:start-end ranges (refs use path:line); symlinks, binary and secret files are not indexed. Subcommands: build (refresh the provider index; --maps regenerates static package/document maps), check (exit 1 when the index is missing or stale), stats, search <text>, sym <name>, refs <name>, file <path>, map [filter], docs [filter], export (print a JSON snapshot), mcp (stdio JSON-RPC 2.0 MCP server for other agents with tools search, symbol, refs, file, map, docs, stats). Without an enabled index provider the command prints an explicit diagnostic and exits 1.",
			Commands: [][2]string{
				{"build", "refresh the provider index (--maps writes static index maps)"},
				{"check", "exit 1 when the index is missing or stale"},
				{"stats", "show per-provider state, contract version and counters"},
				{"search <text>", "search declarations and documents"},
				{"sym <name>", "declarations of a symbol (func/type/const/var)"},
				{"refs <name>", "all mentions in indexed sources and documents"},
				{"file <path>", "declarations, sections and document entry of a file"},
				{"map [filter]", "package map (files, tests, lines)"},
				{"docs [filter]", "document index (path, lines, title)"},
				{"export", "print a JSON snapshot of the index"},
				{"mcp", "run the stdio JSON-RPC 2.0 index MCP server"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "root", Type: "string", Desc: "workspace root directory (default: nearest go.mod/.git or cwd)"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
				{Name: "limit", Type: "int", Default: "200", Desc: "maximum number of hits (max 500)"},
				{Name: "language", Type: "string", Desc: "restrict to providers declaring this language"},
				{Name: "provider", Type: "string", Desc: "restrict to one provider id"},
				{Name: "path", Type: "string", Desc: "restrict to providers owning this path extension"},
				{Name: "maps", Type: "bool", Desc: "with build: regenerate static index maps"},
			},
			Examples: []string{
				`we idx build`,
				`we idx check`,
				`we idx stats`,
				`we idx search workspace index`,
				`we idx sym ServeMCP`,
				`we idx refs ServeMCP`,
				`we idx file internal/idxsvc`,
				`we idx map internal/cmd`,
				`we idx docs SPEC`,
				`we idx export`,
				`we idx mcp`,
			},
		},
		"handbook": {
			Usage:       "we handbook [<topic> | search <query> | manual|extensions|faq|features|readme|roadmap|man [section] | full|all | export [dir|file]] [--lang ru|en] [--format md|txt] [--json]",
			Summary:     "Read the embedded bilingual we handbook",
			Description: "Reads the handbook embedded in the executable file: compact layer-1 topics (features, concepts, how-to, reference, extension API), the generated terms glossary with understood colloquial forms, and full layer-2 user manuals (manual, extensions, extension-user-guide, FAQ, FEATURES, README, ROADMAP, man pages) in Russian and English. Works offline without configuration files or network. Export produces a deterministic markdown or plain-text document with the build version and table of contents.",
			Commands: [][2]string{
				{"<topic>", "show a layer-1 topic (overview, cli, tui, config, models, permissions, redaction, sessions, subagents, tools, mcp, extensions, api, index, troubleshooting, terms, reference-*)"},
				{"search <query>", "search topics and documents, expanding glossary colloquial forms"},
				{"manual [section]", "show the full user manual or a matching section"},
				{"extensions [section]", "show the full extension author guide"},
				{"extension-user-guide [section]", "show the bundled extensions user guide"},
				{"faq | features | readme | roadmap", "show the corresponding full document"},
				{"man [page]", "list man pages or show a man page"},
				{"full | all", "print the complete handbook with a table of contents"},
				{"export [dir|file]", "write the complete handbook to markdown or plain text"},
			},
			Flags: []helpFlag{
				{Name: "lang", Type: "ru|en", Desc: "language (default from ui.lang and locale, fallback en)"},
				{Name: "format", Type: "md|txt", Default: "md", Desc: "export format"},
				{Name: "json", Type: "bool", Desc: "print JSON metadata/content"},
				{Name: "limit", Type: "int", Default: "10", Desc: "maximum search results"},
			},
			Examples: []string{
				`we handbook`,
				`we handbook redaction`,
				`we handbook search "proxy"`,
				`we handbook manual "Providers"`,
				`we handbook full > we-handbook.md`,
				`we handbook export ./docs --format md --lang ru`,
				`we handbook man we`,
			},
		},
		"say": {
			Usage:       "we say [--lang auto|ru|en|mixed] [--file FILE] [--out FILE] [--] [TEXT...]",
			Summary:     "Speak text or a Markdown/text file with the local voice helper",
			Description: "Speaks explicit text, a Markdown or plain-text file, or the current-language test phrase when no text is given, printing readable chunks to stdout progressively. With --out FILE the synthesized audio is saved to a new .wav, .mp3 or .ogg file instead of being played; an existing target is refused. Requires the optional we-voice-helper on PATH. Flags: --file/-f/-file/--f, --lang/-l/-lang/--l (auto|ru|en|mixed; mixed = RU/EN tandem), --out/-out/--wav/-wav/-o.",
			Flags: []helpFlag{
				{Name: "file", Type: "FILE", Desc: "read Markdown or plain text from a regular UTF-8 file (aliases -f, -file, --f)"},
				{Name: "lang", Type: "auto|ru|en|mixed", Desc: "speech language; mixed = two-voice RU/EN tandem (aliases -l, -lang, --l)"},
				{Name: "out", Type: "FILE", Desc: "save synthesized speech to a new .wav/.mp3/.ogg file instead of playing (aliases -out, --wav, -wav, -o)"},
			},
			Examples: []string{
				`we say "Проверка связи"`,
				`we say --file notes.md`,
				`we say --lang en --file README.md`,
				`we say --out /tmp/speech.wav "Проверка связи"`,
			},
		},
		"say-test": {
			Usage:       "we say-test [--lang auto|ru|en]",
			Summary:     "Speak a deterministic voice test phrase",
			Description: "Speaks the deterministic test phrase in the configured dictation language (or the explicit --lang): the Russian phrase or its English counterpart. Equivalent to /say-test in the TUI; no model request is made.",
			Flags: []helpFlag{
				{Name: "lang", Type: "auto|ru|en", Desc: "speech language (aliases -l, -lang, --l)"},
			},
			Examples: []string{
				`we say-test`,
				`we say-test --lang en`,
			},
		},
		"transcribe": {
			Usage:       "we transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE",
			Summary:     "Transcribe a WAV or FLAC audio file to a UTF-8 text file",
			Description: "Transcribes a WAV or FLAC audio file to a UTF-8 text file without audio playback. Equivalent to /transcribe in the TUI; output defaults to the input path with the extension replaced by .txt and an existing target is refused. Requires the optional we-voice-helper on PATH; no model request is made. Flags: --lang/-l/-lang/--l (auto|ru|en), --model/-model base|small, --out/-o/-out FILE.",
			Flags: []helpFlag{
				{Name: "lang", Type: "auto|ru|en", Desc: "transcription language (aliases -l, -lang, --l)"},
				{Name: "model", Type: "base|small", Desc: "recognition model (aliases -model, --m)"},
				{Name: "out", Type: "FILE", Desc: "write UTF-8 text to FILE; an existing target is refused (aliases -o, -out)"},
			},
			Examples: []string{
				`we transcribe meeting.wav`,
				`we transcribe --lang en --model small --out notes.txt meeting.flac`,
				`we transcribe -- ./recording.wav`,
			},
		},
		"voice": {
			Usage:       "we voice [stop|level|lang|model|settings]",
			Summary:     "Start or stop local dictation in the TUI",
			Description: "Voice input group (TUI /voice): without arguments starts or stops dictation. Flat commands voice-stop, voice-level, voice-lang, voice-model and voice-settings provide the same actions for CLI/TUI parity.",
			Examples:    []string{"we voice", "we voice-stop", "we voice-lang auto"},
		},
		"voice-stop": {
			Usage:       "we voice-stop",
			Summary:     "Cancel active dictation",
			Description: "Flat form of /voice-stop: cancels active dictation and clears the preview.",
		},
		"voice-level": {
			Usage:       "we voice-level",
			Summary:     "Toggle the microphone level probe",
			Description: "Flat form of /voice-level: toggles the microphone level probe without recognition or a model request.",
		},
		"voice-lang": {
			Usage:       "we voice-lang [auto|ru|en]",
			Summary:     "Show or set the shared input/output language",
			Description: "Flat form of /voice-lang: shows or sets the saved language used by dictation and as the default speech output language.",
			Flags: []helpFlag{
				{Name: "auto|ru|en", Type: "auto|ru|en", Desc: "language value"},
			},
		},
		"voice-model": {
			Usage:       "we voice-model [base|small]",
			Summary:     "Show or set the dictation model",
			Description: "Flat form of /voice-model: shows or sets the dictation recognition model.",
			Flags: []helpFlag{
				{Name: "base|small", Type: "base|small", Desc: "dictation model"},
			},
		},
		"voice-shortcuts": {
			Usage:       "we voice-shortcuts [NAME [KEY]|reset|--defaults]",
			Summary:     "List, set or reset voice/say shortcuts",
			Description: "Shows default and current hotkeys for dictation, cancel and read-answers, or sets one shortcut. Keys must be ctrl+[a-z] or alt+[a-z] and distinct. Escape is the fixed TUI interrupt key and is not configurable. Changes are stored in ~/.we/ext-config/voice.yaml and apply after restarting the TUI.",
			Examples: []string{
				`we voice-shortcuts`,
				`we voice-shortcuts dictation alt+d`,
				`we voice-shortcuts --defaults`,
			},
		},
		"voice-shortcuts-wizard": {
			Usage:       "we voice-shortcuts-wizard",
			Summary:     "Step-by-step voice/say shortcuts wizard",
			Description: "Prompts for dictation, cancel and read-answers shortcuts one by one, validates uniqueness and saves them at the end. Blank keeps the current value; cancel aborts.",
			Examples: []string{
				`we voice-shortcuts-wizard`,
			},
		},
		"voice-settings": {
			Usage:       "we voice-settings",
			Summary:     "Show input settings and diagnostics",
			Description: "Flat form of /voice-settings: prints dictation settings and runs the helper doctor diagnostic.",
		},
		"say-list": {
			Usage:       "we say-list",
			Summary:     "List installed narrator voices",
			Description: "Flat form of /say-list: lists Piper voices from piper_voice_dir, or the eSpeak voice.",
		},
		"say-select": {
			Usage:       "we say-select [--lang ru|en] NAME",
			Summary:     "Select an installed narrator voice",
			Description: "Flat form of /say-select: verifies a .onnx/.json voice pair and its SHA-256, then saves piper_model/piper_sha256 (or the _en pair) and tts_engine=piper; for eSpeak saves voice.",
			Flags: []helpFlag{
				{Name: "lang", Type: "ru|en", Desc: "voice language (aliases -l, -lang, --l)"},
			},
		},
		"say-read": {
			Usage:       "we say-read [on|off|once|toggle|status]",
			Summary:     "Show or set spoken answers",
			Description: "Flat form of /say-read: enables, disables, toggles or reports spoken playback of final answers for the current workspace (stored in ~/.we/ext-state/voice.json). once speaks only the next completed answer in that workspace and then removes the one-shot marker; separate we instances in different workspaces are independent.",
			Flags: []helpFlag{
				{Name: "on|off|once|toggle|status", Type: "on|off|once|toggle|status", Desc: "reading state (once = speak the next answer, then off)"},
			},
		},
		"say-lang": {
			Usage:       "we say-lang [auto|ru|en|mixed]",
			Summary:     "Show or set the saved output language",
			Description: "Flat form of /say-lang: shows or sets the saved speech-output language. auto follows the shared /voice-lang language; ru/en force one voice; mixed enables the two-voice RU/EN tandem. A per-command --lang flag on we say takes priority over this setting.",
			Flags: []helpFlag{
				{Name: "auto|ru|en|mixed", Type: "auto|ru|en|mixed", Desc: "output language (mixed = RU/EN tandem)"},
			},
		},
		"say-engine": {
			Usage:       "we say-engine [espeak|piper]",
			Summary:     "Show or set the speech engine",
			Description: "Flat form of /say-engine: shows or sets the local TTS engine.",
			Flags: []helpFlag{
				{Name: "espeak|piper", Type: "espeak|piper", Desc: "TTS engine"},
			},
		},
		"say-player": {
			Usage:       "we say-player [paplay|aplay|pw-play]",
			Summary:     "Show or set the local audio player",
			Description: "Flat form of /say-player: shows or sets the local player used to play synthesized speech.",
			Flags: []helpFlag{
				{Name: "paplay|aplay|pw-play", Type: "paplay|aplay|pw-play", Desc: "local player"},
			},
		},
		"say-settings": {
			Usage:       "we say-settings",
			Summary:     "Show output settings and diagnostics",
			Description: "Flat form of /say-settings: prints speech output settings and runs the helper doctor diagnostic.",
		},
		"say-stop": {
			Usage:       "we say-stop",
			Summary:     "Stop active playback",
			Description: "Flat form of /say-stop: stops active speech playback.",
		},
		"minillm": {
			Usage:       "we minillm [status]",
			Summary:     "Show the runtime we/minillm pseudo-model status",
			Description: "Flat form of /minillm status: probes the loopback we-minillm server and reports whether the runtime we/minillm pseudo-model is running, startable or unavailable. It never starts we-minillm and never writes models.yaml. Exit 0 when available (running or startable), 1 when unavailable, 2 on a usage error.",
			Flags: []helpFlag{
				{Name: "status", Type: "status", Desc: "report we/minillm availability without starting it"},
			},
			Examples: []string{
				`we minillm`,
				`we minillm status`,
				`we run --minillm "explain go.mod"`,
				`we tui --minillm`,
			},
		},
		"init": {
			Usage:       "we init [dir] [--yes] [--claude]",
			Summary:     "Create project instructions (AGENTS.md)",
			Description: "Creates AGENTS.md (and CLAUDE.md with --claude) from a starter template in the current or given directory. This is an explicit host action: agent file tools still refuse to write AGENTS.md/CLAUDE.md, and existing files are never overwritten (error and exit code 1). On a terminal the command asks for y/N confirmation; non-interactive use requires --yes.",
			Flags: []helpFlag{
				{Name: "yes", Type: "bool", Desc: "confirm creating the files without an interactive prompt"},
				{Name: "claude", Type: "bool", Desc: "also create CLAUDE.md"},
			},
			Examples: []string{
				`we init`,
				`we init --yes`,
				`we init ./project --yes --claude`,
			},
		},
		"help": {
			Usage:       "we help [command [subcommand...]]",
			Summary:     "Show full help for we or a command",
			Description: "Prints full English help. Use -h/--h on a command for the short flag list.",
			Examples:    []string{`we help`, `we help run`, `we help models`, `we help keys`},
		},
	}
	return specs
}

func printWrappedRow(w io.Writer, left, text string, width int) {
	avail := width - markdown.VisibleWidth(left)
	if avail < DefaultHelpMinAvail {
		avail = DefaultHelpMinAvail
	}
	parts := markdown.Wrap(text, avail)
	outWritef(w, "%s%s\n", left, parts[0])
	pad := strings.Repeat(" ", markdown.VisibleWidth(left))
	for _, p := range parts[1:] {
		outWritef(w, "%s%s\n", pad, p)
	}
}

func lookupHelp(name string) (helpSpec, bool) {
	specs := helpSpecs()
	if spec, ok := specs[name]; ok {
		return spec, true
	}
	return helpSpec{}, false
}

func printHelp(w io.Writer, name, mode string) bool {
	if name == "we" {
		return printTopHelp(w, mode)
	}
	spec, ok := lookupHelp(name)
	if !ok {
		return false
	}
	if mode == "short" {
		outWritef(w, "we %s\n\n", version.BuildInfo())
		outWritef(w, "Usage:\n  %s\n\n", spec.Usage)
		outWriteln(w, "Flags:")
		printHelpFlags(w, spec.Flags)
		return true
	}
	outWritef(w, "we %s\n", version.BuildInfo())
	for _, l := range markdown.Wrap(spec.Summary, DefaultHelpWidth) {
		outWriteln(w, l)
	}
	outWriteln(w)
	outWriteln(w, "Usage:")
	for _, l := range markdown.Wrap(spec.Usage, DefaultHelpWrapWidth) {
		outWritef(w, "  %s\n", l)
	}
	outWriteln(w)
	if spec.Description != "" {
		outWriteln(w, "Description:")
		for _, l := range markdown.Wrap(spec.Description, DefaultHelpWrapWidth) {
			outWritef(w, "  %s\n", l)
		}
		outWriteln(w)
	}
	if len(spec.Commands) > 0 {
		outWriteln(w, "Commands:")
		for _, c := range spec.Commands {
			printWrappedRow(w, fmt.Sprintf("  %-12s ", c[0]), c[1], DefaultHelpWidth)
		}
		outWriteln(w)
	}
	if len(spec.Env) > 0 {
		outWriteln(w, "Environment:")
		for _, e := range spec.Env {
			printWrappedRow(w, fmt.Sprintf("  %-20s ", e[0]), e[1], DefaultHelpWidth)
		}
		outWriteln(w)
	}
	if len(spec.Flags) > 0 {
		outWriteln(w, "Flags:")
		printHelpFlags(w, spec.Flags)
		outWriteln(w)
	}
	if len(spec.Examples) > 0 {
		outWriteln(w, "Examples:")
		for _, ex := range spec.Examples {
			printWrappedRow(w, "  ", ex, DefaultHelpWidth)
		}
		outWriteln(w)
	}
	return true
}

func printTopHelp(w io.Writer, mode string) bool {
	spec := helpSpecs()["we"]
	if mode == "short" {
		outWritef(w, "we %s\n\n", version.BuildInfo())
		outWritef(w, "Usage:\n  %s\n\n", spec.Usage)
		outWriteln(w, "Flags:")
		printHelpFlags(w, spec.Flags)
		return true
	}
	for _, l := range markdown.Wrap(spec.Summary, DefaultHelpWidth) {
		outWriteln(w, l)
	}
	outWritef(w, "version %s\n\n", version.BuildInfo())
	outWriteln(w, "Usage:")
	for _, l := range markdown.Wrap(spec.Usage, DefaultHelpWrapWidth) {
		outWritef(w, "  %s\n", l)
	}
	for _, l := range markdown.Wrap(`we [global flags] -p "<prompt>"`, DefaultHelpWrapWidth) {
		outWritef(w, "  %s\n", l)
	}
	outWriteln(w)
	outWriteln(w, "Description:")
	for _, l := range markdown.Wrap(spec.Description, DefaultHelpWrapWidth) {
		outWritef(w, "  %s\n", l)
	}
	outWriteln(w)
	outWriteln(w, "Commands:")
	apps := builtinApplets()
	names := make([]string, 0, len(apps)+1)
	for n := range apps {
		names = append(names, n)
	}
	names = append(names, "help")
	sort.Strings(names)
	for _, n := range names {
		desc := "show full help"
		if app, ok := apps[n]; ok {
			desc = app.Description()
		}
		printWrappedRow(w, fmt.Sprintf("  %-10s ", n), desc, DefaultHelpWidth)
	}
	outWriteln(w)
	outWriteln(w, "Environment:")
	for _, e := range spec.Env {
		printWrappedRow(w, fmt.Sprintf("  %-20s ", e[0]), e[1], DefaultHelpWidth)
	}
	outWriteln(w)
	outWriteln(w, "Flags:")
	printHelpFlags(w, spec.Flags)
	outWriteln(w)
	outWriteln(w, "Examples:")
	for _, ex := range spec.Examples {
		printWrappedRow(w, "  ", ex, DefaultHelpWidth)
	}
	outWriteln(w)
	return true
}

func printHelpFlags(w io.Writer, flags []helpFlag) {
	for _, f := range flags {
		head := "  -" + f.Name
		if f.Type != "" && f.Type != "bool" && f.Type != "string" {
			head += " " + f.Type
		} else if f.Type == "string" {
			head += " string"
		}
		outWriteln(w, head)
		desc := f.Desc
		if f.Default != "" {
			desc += " (default " + f.Default + ")"
		}
		for _, l := range markdown.Wrap(desc, DefaultHelpDescWrapWidth) {
			outWritef(w, "    \t%s\n", l)
		}
	}
}

// helpParts returns non-flag tokens before the first help token.
func helpParts(args []string) []string {
	var parts []string
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "-h" || a == "--h" || a == "-help" || a == "--help" {
			break
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		parts = append(parts, a)
	}
	return parts
}

// resolveHelpTarget resolves hierarchical help names such as
// "config provider add" from command arguments.
func resolveHelpTarget(prefix string, args []string) string {
	parts := helpParts(args)
	if len(parts) == 0 {
		return prefix
	}
	candidates := []string{prefix + " " + strings.Join(parts, " ")}
	for i := len(parts); i > 0; i-- {
		candidates = append(candidates, prefix+" "+strings.Join(parts[:i], " "))
	}
	candidates = append(candidates, prefix)
	for _, c := range candidates {
		if _, ok := lookupHelp(c); ok {
			return c
		}
	}
	return prefix
}

// handleHierHelp intercepts help requests for a command or its subcommands.
func handleHierHelp(streams IO, prefix string, args []string) (bool, int) {
	mode := helpMode(args)
	if mode == "" {
		return false, 0
	}
	target := resolveHelpTarget(prefix, args)
	if !printHelp(streams.Stdout, target, mode) {
		printHelp(streams.Stdout, prefix, mode)
	}
	return true, 0
}

// EOF: "help.go"
