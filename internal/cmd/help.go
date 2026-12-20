// File: "help.go"

package cmd

import (
	"fmt"
	"io"
	"sort"
	"strings"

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
	{"WE_LOG_FILE", "optional log file path with xlog rotation (default logs to stderr)"},
	{"WE_PROVIDER", "override default provider name"},
	{"WE_MODEL", "override default model identifier"},
	{"WE_BASE_URL", "override provider API base URL"},
	{"WE_PERMISSION_MODE", "tool permission mode (chat|ask|read-all|accept-edits|full-access|all)"},
	{"WE_MAX_TOKENS", "maximum tokens per model response"},
	{"WE_MAX_STEPS", "maximum model/tool steps per run"},
	{"WE_SESSION_DIR", "session storage directory override"},
	{"WE_LOG_LEVEL", "logger level (debug|info|warn|error)"},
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
			Description: "we runs cloud and local LLM providers for terminal coding tasks. It supports one-shot prompts with tools, sessions, YAML/JSON configuration, credential storage and multiple provider APIs. Without a registered command, the first non-option argument is treated as a prompt for the default run command (same as we run); use -- to pass a prompt that starts with a dash.",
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
				{Name: "tui-mode", Type: "string", Desc: "TUI mode before the command: fullscreen (default) or regular"},
				{Name: "resume", Type: "ID", Desc: "resume a saved session by ID: opens the TUI by default, or runs a prompt/command on it"},
				{Name: "verbose", Desc: "force verbose startup diagnostics and debug logging"},
				{Name: "log-level", Type: "string", Desc: "logger level before the command: debug, info, warn or error"},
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
				`we config wizard --provider local --api ollama --model llama3.1`,
				`we models --json`,
				`we ls`,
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
				{Name: "full-access", Type: "bool", Desc: "grant all powers for this run (same as --permission-mode full-access)"},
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
				{Name: "verbose", Type: "bool", Desc: "force verbose startup diagnostics and debug logging"},
				{Name: "log-level", Type: "string", Desc: "logger level: debug, info, warn, error"},
				{Name: "offline", Type: "bool", Desc: "disable startup network operations (same as WE_OFFLINE=1)"},
				{Name: "extension", Type: "string", Desc: "load an extension directory or manifest (repeatable; alias -e)"},
				{Name: "no-extensions", Type: "bool", Desc: "disable extension discovery (explicit paths still load; alias -ne)"},
				{Name: "skill", Type: "string", Desc: "load a skill file or directory (repeatable)"},
				{Name: "no-skills", Type: "bool", Desc: "disable skill discovery (explicit paths still load; alias -ns)"},
				{Name: "prompt-template", Type: "string", Desc: "load a prompt template file or directory (repeatable)"},
				{Name: "no-prompt-templates", Type: "bool", Desc: "disable prompt template discovery (alias -np)"},
				{Name: "theme", Type: "string", Desc: "load a theme file or directory (repeatable)"},
				{Name: "use-theme", Type: "string", Desc: "set the initial interactive theme for this run"},
				{Name: "no-themes", Type: "bool", Desc: "disable user theme discovery"},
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
				{Name: "max-steps", Type: "int", Default: "config/default", Desc: "maximum tool/model steps"},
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
			Usage:       "we config <init|show|validate|migrate|path|reset|edit|get|set|unset|theme|provider|model|wizard|setup> [options]",
			Summary:     "Inspect or manage YAML/JSON configuration",
			Description: "Reads, validates, migrates and updates the we configuration. Providers and models are stored in one schema shared by CLI commands and the TUI wizard. The wizard and setup subcommands mirror the TUI /wizard and /config wizards (interactive on a TTY or with --interactive). The edit subcommand opens the file in $VISUAL/$EDITOR (default vi) and validates it after the editor exits.",
			Commands: [][2]string{
				{"init", "create a configuration file with defaults"},
				{"show", "print the effective configuration (yaml or json)"},
				{"validate", "validate the configuration file"},
				{"migrate", "add new keys while preserving values, comments and unknown keys"},
				{"path", "print the configuration file path"},
				{"reset", "remove configuration files from the agent directory"},
				{"edit", "open the configuration file in $VISUAL/$EDITOR and validate the result"},
				{"get", "print one effective configuration key"},
				{"set", "set one configuration key (validated, applied on the fly in TUI)"},
				{"unset", "reset an optional configuration key to its default"},
				{"theme", "list, show or set the TUI color theme"},
				{"provider", "add, edit, remove or list providers"},
				{"model", "add, edit, remove, list or select the default model"},
				{"wizard", "configure a provider, model and optional credential in one step (interactive on a TTY)"},
				{"setup", "interactive area-based configuration editor (mirrors TUI /config)"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "format", Type: "string", Desc: "output/init format: yaml|json"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
				{Name: "backup", Type: "bool", Desc: "keep previous file as <file>.bak (migrate)"},
			},
			Examples: []string{
				`we config init --format yaml`,
				`we config edit`,
				`we config show`,
				`we config validate`,
				`we config get theme`,
				`we config set theme gost`,
				`we config theme list`,
				`we config set redaction.disable true`,
				`we config set quiet-startup header`,
				`we config set tui-mode regular`,
				`we config set compaction.keep-recent-tokens 20000`,
				`we config provider add local --api ollama --base-url http://localhost:11434`,
				`we config model add local llama3.1 --tools`,
				`we config model default local/llama3.1`,
				`we config wizard --provider openai --api openai-completions --model gpt-4o-mini --api-key-stdin`,
				`we config wizard`,
				`we config setup`,
				`we config setup theme light`,
			},
		},
		"config provider": {
			Usage:       "we config provider <add|edit|remove|list> [options]",
			Summary:     "Manage configured LLM providers",
			Description: "Adds, edits, removes or lists providers. Supported API types: anthropic-messages, openai-completions, google-generative-ai, ollama.",
			Commands: [][2]string{
				{"add", "add a provider (api and base-url options)"},
				{"edit", "update fields of an existing provider"},
				{"remove", "remove a provider that is not the default"},
				{"list", "list providers (optionally --json)"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "name", Type: "string", Desc: "provider name (positional for add/edit/remove)"},
				{Name: "api", Type: "string", Desc: "API type: anthropic-messages, openai-completions, google-generative-ai, ollama"},
				{Name: "base-url", Type: "string", Desc: "provider API base URL"},
				{Name: "auth-ref", Type: "string", Desc: "auth.yaml/auth.json credential entry name"},
				{Name: "api-key-env", Type: "string", Desc: "credential environment variable name"},
				{Name: "header", Type: "string", Desc: "extra HTTP header key=value (repeatable)"},
				{Name: "json", Type: "bool", Desc: "print JSON (list)"},
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
			},
			Examples: []string{
				`we config provider add openai --api openai-completions --api-key-env OPENAI_API_KEY`,
				`we config provider add local --api ollama --base-url http://localhost:11434`,
				`we config provider edit local --auth-ref local-token`,
				`we config provider list --json`,
				`we config provider remove openai`,
			},
		},
		"config model": {
			Usage:       "we config model <add|edit|remove|list|default> [options]",
			Summary:     "Manage configured models and the default model",
			Description: "Adds, edits, removes or lists models inside a provider and selects default-model as provider/model[:thinking], last, default or auto.",
			Commands: [][2]string{
				{"add", "add a model to a provider"},
				{"edit", "update fields of an existing model"},
				{"remove", "remove a model that is not the default"},
				{"list", "list models (optionally --provider/--json)"},
				{"default", "set default-model as provider/model[:thinking], last, default or auto"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "provider", Type: "string", Desc: "provider name (also positional for add/edit/remove)"},
				{Name: "id", Type: "string", Desc: "model identifier (also positional for add/edit/remove)"},
				{Name: "name", Type: "string", Desc: "human-readable model name"},
				{Name: "api", Type: "string", Desc: "model-specific API override"},
				{Name: "base-url", Type: "string", Desc: "model-specific base URL override"},
				{Name: "auth-ref", Type: "string", Desc: "model-specific auth reference"},
				{Name: "api-key-env", Type: "string", Desc: "model-specific credential env name"},
				{Name: "context-window", Type: "int", Desc: "context window size in tokens (K/M suffixes accepted, e.g. 130K, 1M)"},
				{Name: "max-tokens", Type: "int", Desc: "maximum output tokens (K/M suffixes accepted)"},
				{Name: "thinking", Type: "bool", Desc: "model supports thinking/reasoning"},
				{Name: "tools", Type: "bool", Desc: "model supports tool calls"},
				{Name: "input-cost", Type: "float", Desc: "API price per 1M uncached input tokens"},
				{Name: "output-cost", Type: "float", Desc: "API price per 1M output tokens"},
				{Name: "cache-read-cost", Type: "float", Desc: "API price per 1M cache-hit input tokens"},
				{Name: "cache-write-cost", Type: "float", Desc: "API price per 1M cache-write input tokens"},
				{Name: "currency", Type: "string", Desc: "pricing currency code (default USD)"},
				{Name: "power-watts", Type: "float", Desc: "local model power draw in watts (TDP or measured)"},
				{Name: "energy-price-kwh", Type: "float", Desc: "electricity price per kWh for local models"},
				{Name: "energy-j-per-token", Type: "float", Desc: "calibrated energy per token in joules (local models)"},
				{Name: "header", Type: "string", Desc: "extra HTTP header key=value (repeatable)"},
				{Name: "json", Type: "bool", Desc: "print JSON (list)"},
				{Name: "ref", Type: "string", Desc: "model reference provider/model[:thinking], last, default or auto for default"},
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
			},
			Examples: []string{
				`we config model add local llama3.1 --tools --context-window 131072`,
				`we config model add cloud m1 --input-cost 0.30 --output-cost 1.20 --currency USD`,
				`we config model add backpc-q4 qwen4-35b-a3b --power-watts 220 --energy-price-kwh 0.15 --currency USD`,
				`we config model edit local llama3.1 --max-tokens 4096`,
				`we config model default local/llama3.1:medium`,
				`we config model default last`,
				`we config model list --provider local --json`,
				`we config model remove local old-model`,
			},
		},
		"config wizard": {
			Usage:       "we config wizard [--interactive] | we config wizard --provider NAME --model ID [options]",
			Summary:     "Configure a provider, model and optional credential in one step",
			Description: "Creates or updates a provider and model, optionally stores the credential in auth.yaml (0600, never echoed and never written to the config file) and optionally selects default-model (provider/model[:thinking], last, default or auto). Without value flags on a TTY, or with --interactive, it runs the same step-by-step wizard as TUI /wizard (Enter keeps current values, K/M token sizes, hidden API key, optional pricing/energy steps).",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "interactive", Type: "bool", Desc: "run the interactive TUI-style wizard prompts"},
				{Name: "provider", Type: "string", Desc: "provider name (also positional)"},
				{Name: "api", Type: "string", Default: "anthropic-messages", Desc: "API type for a new provider"},
				{Name: "base-url", Type: "string", Desc: "provider API base URL"},
				{Name: "auth-ref", Type: "string", Desc: "auth.yaml/auth.json credential entry name"},
				{Name: "api-key-env", Type: "string", Desc: "credential environment variable name"},
				{Name: "header", Type: "string", Desc: "extra HTTP header key=value (repeatable)"},
				{Name: "model", Type: "string", Desc: "model identifier (also positional)"},
				{Name: "name", Type: "string", Desc: "human-readable model name"},
				{Name: "model-api", Type: "string", Desc: "model-specific API override"},
				{Name: "context-window", Type: "int", Desc: "context window size in tokens (K/M suffixes accepted, e.g. 130K, 1M)"},
				{Name: "max-tokens", Type: "int", Desc: "maximum output tokens (K/M suffixes accepted)"},
				{Name: "thinking", Type: "bool", Desc: "model supports thinking/reasoning"},
				{Name: "tools", Type: "bool", Desc: "model supports tool calls"},
				{Name: "input-cost", Type: "float", Desc: "API price per 1M uncached input tokens"},
				{Name: "output-cost", Type: "float", Desc: "API price per 1M output tokens"},
				{Name: "cache-read-cost", Type: "float", Desc: "API price per 1M cache-hit input tokens"},
				{Name: "cache-write-cost", Type: "float", Desc: "API price per 1M cache-write input tokens"},
				{Name: "currency", Type: "string", Desc: "pricing currency code (default USD)"},
				{Name: "power-watts", Type: "float", Desc: "local model power draw in watts (TDP or measured)"},
				{Name: "energy-price-kwh", Type: "float", Desc: "electricity price per kWh for local models"},
				{Name: "energy-j-per-token", Type: "float", Desc: "calibrated energy per token in joules (local models)"},
				{Name: "set-default", Type: "bool", Default: "true", Desc: "set the model as default-model"},
				{Name: "no-default", Type: "bool", Desc: "do not change default-model"},
				{Name: "default-model", Type: "string", Desc: "default-model value: provider/model[:thinking], last, default or auto"},
				{Name: "api-key-stdin", Type: "bool", Desc: "read the API key from stdin (never echoed)"},
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
			},
			Examples: []string{
				`echo "$OPENAI_API_KEY" | we config wizard --provider openai --api openai-completions --model gpt-4o-mini --api-key-stdin`,
				`we config wizard --provider local --api ollama --base-url http://localhost:11434 --model llama3.1 --tools`,
				`we config wizard --provider local --model llama3.1 --default-model last`,
				`we config wizard --provider cloud --api anthropic-messages --model m1 --api-key-stdin`,
				`we config wizard --interactive`,
			},
		},
		"config setup": {
			Usage:       "we config setup [<area> [<param>] [<value>]] [options]",
			Summary:     "Edit configuration interactively by area (mirrors TUI /config)",
			Description: "Runs the same area/parameter wizard engine as TUI /config. Without arguments (TTY or --interactive) it prompts for an area; with an area it edits each parameter with Enter keeping the current value; with area/value or area/param/value it applies one value directly like we config set. Changes are validated fail-closed and saved atomically preserving comments; keys edits keybindings.yaml and --defaults resets it.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "no-comments", Type: "bool", Desc: "do not add generated YAML comments"},
				{Name: "interactive", Type: "bool", Desc: "force interactive prompts (also for piped test input)"},
				{Name: "defaults", Type: "bool", Desc: "write built-in keybinding defaults without wizard (keys area)"},
			},
			Examples: []string{
				`we config setup`,
				`we config setup --interactive`,
				`we config setup theme light`,
				`we config setup limits bash-timeout-ms 60000`,
				`we config setup keys --defaults`,
				`we config setup keys app.model.select "ctrl+l, alt+x"`,
			},
		},
		"models": {
			Usage:       "we models [search] [flags] | we models <energy|calibrate> <provider/model> [options]",
			Summary:     "List/search models or manage local energy accounting",
			Description: "Lists models from declared providers (including the implicit legacy provider) with API type, base URL and the default marker. Search matches ref, provider, model and name. The energy subcommand shows, sets or clears power-watts, energy-price-kwh, energy-j-per-token and currency; calibrate runs the deterministic needle benchmark, verifies the answer, computes the median J/token and saves it to models.yaml.",
			Commands: [][2]string{
				{"energy <ref>", "show, set or clear local energy fields"},
				{"calibrate <ref>", "run needle benchmark and save energy-j-per-token"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "path", Type: "string", Desc: "configuration file path"},
				{Name: "provider", Type: "string", Desc: "filter by provider name"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
			},
			Examples: []string{
				`we models`,
				`we models local`,
				`we models --provider openai --json`,
				`we models energy backpc-q4/qwen4-35b-a3b`,
				`we models energy backpc-q4/qwen4-35b-a3b --power-watts 220 --energy-price-kwh 0.15`,
				`we models calibrate backpc-q4/qwen4-35b-a3b --power-watts 220 --runs 3 --json`,
			},
		},
		"models energy": {
			Usage:       "we models energy <provider/model> [options]",
			Summary:     "Show, set or clear local energy parameters for a model",
			Description: "Shows or updates power-watts, energy-price-kwh, energy-j-per-token and currency in models.yaml. Without set flags it prints the current values; --clear resets the three numeric energy fields while keeping the currency.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "power-watts", Type: "float", Desc: "power draw in watts (TDP or measured)"},
				{Name: "energy-price-kwh", Type: "float", Desc: "electricity price per kWh"},
				{Name: "energy-j-per-token", Type: "float", Desc: "calibrated energy per token in joules"},
				{Name: "currency", Type: "string", Desc: "pricing currency code (default USD)"},
				{Name: "clear", Type: "bool", Desc: "clear power-watts, energy-price-kwh and energy-j-per-token"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
				{Name: "path", Type: "string", Desc: "configuration file path"},
			},
			Examples: []string{
				`we models energy backpc-q4/qwen4-35b-a3b`,
				`we models energy backpc-q4/qwen4-35b-a3b --power-watts 220 --energy-price-kwh 0.15 --currency USD`,
				`we models energy backpc-q4/qwen4-35b-a3b --energy-j-per-token 4.27 --json`,
				`we models energy backpc-q4/qwen4-35b-a3b --clear`,
			},
		},
		"models calibrate": {
			Usage:       "we models calibrate <provider/model> [options]",
			Summary:     "Calibrate energy per token with a needle benchmark",
			Description: "Runs a deterministic needle-in-a-haystack prompt N times against the selected model, verifies that the hidden code is returned, computes energy-j-per-token = power-watts * duration_seconds / total_tokens for each run, saves the median to models.yaml and reports kWh per 1M tokens and optional cost. Intended for local models; for cloud models duration includes network latency.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "power-watts", Type: "float", Desc: "power draw in watts (default: model power-watts)"},
				{Name: "energy-price-kwh", Type: "float", Desc: "electricity price per kWh to save"},
				{Name: "currency", Type: "string", Desc: "pricing currency code to save"},
				{Name: "benchmark", Type: "string", Default: "needle", Desc: "benchmark name (needle)"},
				{Name: "context-tokens", Type: "int", Default: "4096", Desc: "approximate prompt token budget"},
				{Name: "runs", Type: "int", Default: "3", Desc: "number of benchmark runs"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
				{Name: "path", Type: "string", Desc: "configuration file path"},
			},
			Examples: []string{
				`we models calibrate backpc-q4/qwen4-35b-a3b --power-watts 220 --energy-price-kwh 0.15`,
				`we models calibrate bigpc-q4/qwen4-35b-a3b --power-watts 350 --runs 3 --json`,
				`we models calibrate local/qwen --power-watts 220 --context-tokens 1024 --runs 1`,
			},
		},
		"auth": {
			Usage:       "we auth <status|set|login|logout|check|print-api-key|print-bearer-token> [options]",
			Summary:     "Manage provider credentials",
			Description: "Stores and checks provider API keys in ~/.we/auth.yaml (JSON auth.json is the second format), mode 0600. Environment variables are preferred for automation; stdin avoids exposing secrets in argv.",
			Commands: [][2]string{
				{"status", "show env/stored credential presence"},
				{"set", "store an API key (prefer --api-key-stdin)"},
				{"login", "store an API key for a provider (alias for set)"},
				{"logout", "remove stored credentials for a provider"},
				{"check", "verify credential presence for configured providers"},
				{"print-api-key", "print the effective API key explicitly"},
				{"print-bearer-token", "print the effective bearer/API-key credential explicitly (no OAuth refresh in 0.0.1)"},
			},
			Env: globalEnv,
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
		"redaction": {
			Usage:       "we redaction <status|preview|on|off|markers|style> [options]",
			Summary:     "View, configure or preview reversible sensitive-data masking",
			Description: "Reversible default-on masking of secrets, tokens, passwords, logins, email, URLs, domains, phone numbers, full names, addresses, GPS coordinates, passports, SNILS, INN, bank details, bank cards (Luhn), usernames, absolute file paths and custom tagged values before sending data to an LLM provider. Values are restored when responses/tool calls are received. Explicit inline markers are enabled by default (#hide[value]; escaped \\#hide[value] is passed literally without marker interpretation); prefix, closing bracket and escape sequence are configurable. Disabling prints a warning.",
			Commands: [][2]string{
				{"status", "show whether masking is enabled, entities/style and marker settings"},
				{"preview", "print the masked provider form of text without sending it"},
				{"on", "enable masking in configuration"},
				{"off", "disable masking in configuration (warning)"},
				{"markers", "show or configure inline markers (on|off|prefix|close|escape)"},
				{"style", "show or set replacement style (placeholder|surrogate)"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "json", Type: "bool", Desc: "print JSON"},
			},
			Examples: []string{
				`we redaction status`,
				`we redaction preview "email alice@example.com at /home/alice/project"`,
				`we redaction preview "use #hide[my-login] for this"`,
				`we redaction markers prefix "#["`,
				`we redaction style surrogate`,
				`we redaction off`,
				`we redaction on`,
			},
		},
		"tui": {
			Usage:       "we tui [flags]",
			Summary:     "Start the interactive terminal UI",
			Description: "Opens the interactive TUI with transcript, editor and footer. Supports slash commands for help, permissions, mode, full-access, model and redaction; falls back to line mode when stdin/stdout is not a TTY. Running we with no arguments on a TTY also starts the TUI.",
			Env:         globalEnv,
			Flags: []helpFlag{
				{Name: "model", Type: "string", Desc: "model reference provider/model[:thinking]"},
				{Name: "models", Type: "string", Desc: "comma-separated model patterns for /model and Ctrl+P cycling"},
				{Name: "permission-mode", Type: "string", Default: "chat", Desc: "permission mode: chat, ask (alias read-all), accept-edits, full-access (alias all)"},
				{Name: "full-access", Type: "bool", Desc: "grant all powers for this TUI run (same as --permission-mode full-access)"},
				{Name: "yolo", Type: "bool", Desc: "alias for --full-access"},
				{Name: "auto", Type: "bool", Desc: "alias for --full-access"},
				{Name: "tui-mode", Type: "string", Default: "fullscreen", Desc: "TUI mode: fullscreen (alternate screen) or regular (native scrollback)"},
				{Name: "thinking", Type: "string", Desc: "initial thinking level: off, minimal, low, medium, high, xhigh, max"},
				{Name: "no-mcp", Type: "bool", Desc: "do not start configured MCP servers"},
				{Name: "no-context-files", Type: "bool", Desc: "do not load AGENTS.md/CLAUDE.md context files (alias -nc)"},
				{Name: "verbose", Type: "bool", Desc: "force verbose startup diagnostics and debug logging"},
				{Name: "log-level", Type: "string", Desc: "logger level: debug, info, warn, error"},
				{Name: "offline", Type: "bool", Desc: "disable startup network operations (same as WE_OFFLINE=1)"},
				{Name: "extension", Type: "string", Desc: "load an extension directory or manifest (repeatable; alias -e)"},
				{Name: "no-extensions", Type: "bool", Desc: "disable extension discovery (explicit paths still load; alias -ne)"},
				{Name: "skill", Type: "string", Desc: "load a skill file or directory (repeatable)"},
				{Name: "no-skills", Type: "bool", Desc: "disable skill discovery (explicit paths still load; alias -ns)"},
				{Name: "prompt-template", Type: "string", Desc: "load a prompt template file or directory (repeatable)"},
				{Name: "no-prompt-templates", Type: "bool", Desc: "disable prompt template discovery (alias -np)"},
				{Name: "theme", Type: "string", Desc: "load a theme file or directory (repeatable)"},
				{Name: "use-theme", Type: "string", Desc: "set the initial interactive theme for this run"},
				{Name: "no-themes", Type: "bool", Desc: "disable user theme discovery"},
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
			},
			Examples: []string{
				`we tui`,
				`we tui --permission-mode full-access`,
				`we tui --model local/llama3.1`,
			},
		},
		"ext": {
			Usage:       "we ext <new|lint|test|invoke|list|pack|install|export|import|enable|disable|uninstall|keygen> [options]",
			Summary:     "Scaffold, lint and list extensions",
			Description: "Creates, validates, verifies and installs extension directories (manifest.yaml/json, runtime prompt|skill|lua|go|python|mcp, deny-by-default permissions). .we-pack carries MANIFEST.sha256/review-hash, optional detached Ed25519 MANIFEST.sig and is installed without executing its code; trusted keys live in ~/.we/trusted-keys (--trusted-keys). Enabled Lua extensions run in-process; Go/Python extensions run as JSON-RPC stdio processes inside Linux bubblewrap (D-36).",
			Commands: [][2]string{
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
		"trust": {
			Usage:       "we trust <status|allow|deny|reset|list> [workspace] [--json]",
			Summary:     "Manage project trust decisions",
			Description: "Saves project trust decisions in ~/.we/trust.yaml (JSON trust.json second/legacy) keyed by canonical workspace path. Project resources (.we/ config/models/mcp/ext/skills/prompts/AGENTS.md/roles) load only after a trusted decision; --approve/-a and --no-approve/-na override it for one run without writing the trust store.",
			Commands: [][2]string{
				{"status", "show decision for workspace (ask|trusted|denied)"},
				{"allow", "trust the workspace"},
				{"deny", "deny the workspace"},
				{"reset", "remove the saved decision"},
				{"list", "list saved decisions (--json)"},
			},
			Env: globalEnv,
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
				{"export <id> [file]", "export a session as JSONL (default) or HTML (--format html / .html)"},
				{"import", "import a JSONL session (--overwrite)"},
				{"delete", "delete a session by id"},
				{"fork", "fork a session with a new id (--name)"},
				{"rename", "rename a session"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "session-dir", Type: "string", Desc: "session storage directory"},
				{Name: "json", Type: "bool", Desc: "print JSON (list/show)"},
				{Name: "overwrite", Type: "bool", Desc: "overwrite existing session on import"},
				{Name: "name", Type: "string", Desc: "name for fork"},
			},
			Examples: []string{
				`we session list`,
				`we ls`,
				`we session list --json`,
				`we session show <id> --json`,
				`we session export <id> session.jsonl`,
				`we session import session.jsonl --overwrite`,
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
		"mcp": {
			Usage:       "we mcp <list|add|remove|enable|disable|expose|probe|call|login|logout> [options]",
			Summary:     "Manage MCP servers configuration",
			Description: "Manages MCP servers in ~/.we/mcp.yaml (JSON mcp.json second/legacy) and project .we/mcp.yaml overlays (project entries override user entries). Supports stdio servers and Streamable HTTP endpoints (JSON or SSE responses with custom headers); secrets/header values are not printed by list.",
			Commands: [][2]string{
				{"list", "list effective servers (transport, endpoint, state, exposure; --json)"},
				{"add", "add a stdio (--command/--arg/--env) or HTTP (--url/--header) server"},
				{"remove", "remove a server"},
				{"enable", "enable a server"},
				{"disable", "disable a server"},
				{"expose", "set tool exposure: direct|codemode|deferred"},
				{"probe <name>", "initialize an MCP server (stdio or HTTP) and list its tools"},
				{"call <name> <tool> [json]", "initialize the server and invoke one tool (--json)"},
				{"login <server>", "OAuth PKCE browser login with local callback (auto-registers client when absent; token in auth store 0600)"},
				{"logout <server>", "remove stored OAuth credentials for a server"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "name", Type: "string", Desc: "server name (also positional)"},
				{Name: "command", Type: "string", Desc: "stdio executable"},
				{Name: "arg", Type: "string", Desc: "stdio argument (repeatable)"},
				{Name: "env", Type: "string", Desc: "env KEY=VALUE (repeatable)"},
				{Name: "cwd", Type: "string", Desc: "stdio working directory"},
				{Name: "url", Type: "string", Desc: "HTTP/SSE endpoint"},
				{Name: "header", Type: "string", Desc: "HTTP header KEY=VALUE (repeatable)"},
				{Name: "exposure", Type: "string", Default: "direct", Desc: "tool exposure: direct|codemode|deferred"},
				{Name: "oauth-client-id", Type: "string", Desc: "OAuth client id (dynamic registration when empty)"},
				{Name: "oauth-client-secret", Type: "string", Desc: "OAuth client secret (optional)"},
				{Name: "oauth-callback-port", Type: "int", Desc: "fixed OAuth callback port (0=free port)"},
				{Name: "oauth-auth-server-metadata-url", Type: "string", Desc: "OAuth authorization server metadata URL"},
				{Name: "oauth-scope", Type: "string", Desc: "OAuth scope"},
				{Name: "disabled", Type: "bool", Desc: "add as disabled"},
				{Name: "scope", Type: "string", Default: "global", Desc: "scope: global|project"},
				{Name: "project", Type: "string", Desc: "workspace path for project scope"},
				{Name: "json", Type: "bool", Desc: "print JSON (list)"},
			},
			Examples: []string{
				`we mcp list`,
				`we mcp add local --command mcp-server --arg --stdio --env API_KEY=secret`,
				`we mcp add docs --url https://mcp.example/v1 --exposure deferred`,
				`we mcp disable local`,
				`we mcp expose docs codemode`,
				`we mcp remove local`,
			},
		},
		"perm": {
			Usage:       "we perm <list|allow|deny|revoke|reset|mode|read-all|all> [options]",
			Summary:     "View and manage permission rules and the default mode",
			Description: "Single service for permission grants and revocations used by the CLI and TUI. Rules are stored by scope: session (memory), project (central ~/.we/permissions.yaml (JSON second format) keyed by canonical workspace path), user (global). Project files may only narrow permissions (deny/ask). Directives read-all and all expand to allow/deny rules for all read tools (read, grep, find, ls) or all built-in tools on every file and subdirectory (resource **); guard hard-denies and managed policy still apply.",
			Commands: [][2]string{
				{"help", "show this full command help"},
				{"list", "list effective rules with source and workspace"},
				{"allow", "add an allow rule for tool [resource]"},
				{"deny", "add a deny rule for tool [resource]"},
				{"revoke", "remove rules by id or tool/resource"},
				{"reset", "remove rules in a scope (session|project|user|all)"},
				{"mode", "show or set permission-mode (chat|ask|read-all|accept-edits|full-access|all)"},
				{"read-all", "grant read/grep/find/ls allow rules on all files and subdirectories"},
				{"all", "grant read/write/edit/bash/grep/find/ls allow rules on all files and subdirectories"},
			},
			Env: globalEnv,
			Flags: []helpFlag{
				{Name: "project", Type: "string", Desc: "workspace path (default: current directory)"},
				{Name: "scope", Type: "string", Default: "project", Desc: "rule scope: session, project, user, all"},
				{Name: "resource", Type: "string", Desc: "resource pattern (command, path, host; default * or directive **)"},
				{Name: "id", Type: "string", Desc: "rule id to revoke"},
				{Name: "tool", Type: "string", Desc: "tool/action name to revoke"},
				{Name: "json", Type: "bool", Desc: "print JSON"},
			},
			Examples: []string{
				`we perm list`,
				`we perm list --json`,
				`we perm allow read README.md`,
				`we perm allow bash "git status *" --scope project`,
				`we perm deny bash "rm -rf *"`,
				`we perm revoke bash "git status *"`,
				`we perm reset --scope project`,
				`we perm mode full-access`,
				`we perm read-all`,
				`we perm all --scope session`,
				`we perm allow read-all`,
				`we perm mode read-all`,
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
		"help": {
			Usage:       "we help [command [subcommand...]]",
			Summary:     "Show full help for we or a command",
			Description: "Prints full English help. Use -h/--h on a command for the short flag list.",
			Examples:    []string{`we help`, `we help run`, `we help config provider`, `we help config model`},
		},
	}
	for _, sub := range []string{"status", "set", "login", "logout", "check", "print-api-key", "print-bearer-token"} {
		base := specs["auth"]
		base.Usage = "we auth " + sub + " [options]"
		base.Summary = "Credential command: auth " + sub
		base.Commands = nil
		switch sub {
		case "status":
			base.Description = "Shows whether env and stored credentials exist for the provider (never prints the key)."
		case "set", "login":
			base.Description = "Stores an API key in auth.yaml/auth.json (0600). Prefer --api-key-stdin to avoid argv exposure."
		case "logout":
			base.Description = "Removes stored credentials for the provider from the auth store."
		case "check":
			base.Description = "Checks credential presence for configured providers without printing secrets; exits 1 when a required credential is missing."
		case "print-api-key", "print-bearer-token":
			base.Description = "Prints the effective API-key/bearer credential for the provider explicitly. OAuth provider flows and token refresh are deferred beyond 0.0.1 (D-51); never log or share this output."
		}
		specs["auth "+sub] = base
	}
	return specs
}

func wrapWords(text string, width int) []string {
	if width <= 0 {
		return []string{text}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	cur := ""
	appendWord := func(w string) {
		if cur == "" {
			cur = w
			return
		}
		if len([]rune(cur))+1+len([]rune(w)) <= width {
			cur += " " + w
			return
		}
		lines = append(lines, cur)
		cur = w
	}
	for _, w := range words {
		if len([]rune(w)) <= width {
			appendWord(w)
			continue
		}
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
		runes := []rune(w)
		for len(runes) > width {
			lines = append(lines, string(runes[:width]))
			runes = runes[width:]
		}
		if len(runes) > 0 {
			cur = string(runes)
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func printWrappedRow(w io.Writer, left, text string, width int) {
	avail := width - len([]rune(left))
	if avail < DefaultHelpMinAvail {
		avail = DefaultHelpMinAvail
	}
	parts := wrapWords(text, avail)
	fmt.Fprintf(w, "%s%s\n", left, parts[0])
	pad := strings.Repeat(" ", len([]rune(left)))
	for _, p := range parts[1:] {
		fmt.Fprintf(w, "%s%s\n", pad, p)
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
		fmt.Fprintf(w, "we %s\n\n", version.BuildInfo())
		fmt.Fprintf(w, "Usage:\n  %s\n\n", spec.Usage)
		fmt.Fprintln(w, "Flags:")
		printHelpFlags(w, spec.Flags)
		return true
	}
	fmt.Fprintf(w, "we %s\n", version.BuildInfo())
	for _, l := range wrapWords(spec.Summary, DefaultHelpWidth) {
		fmt.Fprintln(w, l)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	for _, l := range wrapWords(spec.Usage, DefaultHelpWrapWidth) {
		fmt.Fprintf(w, "  %s\n", l)
	}
	fmt.Fprintln(w)
	if spec.Description != "" {
		fmt.Fprintln(w, "Description:")
		for _, l := range wrapWords(spec.Description, DefaultHelpWrapWidth) {
			fmt.Fprintf(w, "  %s\n", l)
		}
		fmt.Fprintln(w)
	}
	if len(spec.Commands) > 0 {
		fmt.Fprintln(w, "Commands:")
		for _, c := range spec.Commands {
			printWrappedRow(w, fmt.Sprintf("  %-12s ", c[0]), c[1], DefaultHelpWidth)
		}
		fmt.Fprintln(w)
	}
	if len(spec.Env) > 0 {
		fmt.Fprintln(w, "Environment:")
		for _, e := range spec.Env {
			printWrappedRow(w, fmt.Sprintf("  %-20s ", e[0]), e[1], DefaultHelpWidth)
		}
		fmt.Fprintln(w)
	}
	if len(spec.Flags) > 0 {
		fmt.Fprintln(w, "Flags:")
		printHelpFlags(w, spec.Flags)
		fmt.Fprintln(w)
	}
	if len(spec.Examples) > 0 {
		fmt.Fprintln(w, "Examples:")
		for _, ex := range spec.Examples {
			printWrappedRow(w, "  ", ex, DefaultHelpWidth)
		}
		fmt.Fprintln(w)
	}
	return true
}

func printTopHelp(w io.Writer, mode string) bool {
	spec := helpSpecs()["we"]
	if mode == "short" {
		fmt.Fprintf(w, "we %s\n\n", version.BuildInfo())
		fmt.Fprintf(w, "Usage:\n  %s\n\n", spec.Usage)
		fmt.Fprintln(w, "Flags:")
		printHelpFlags(w, spec.Flags)
		return true
	}
	for _, l := range wrapWords(spec.Summary, DefaultHelpWidth) {
		fmt.Fprintln(w, l)
	}
	fmt.Fprintf(w, "version %s\n\n", version.BuildInfo())
	fmt.Fprintln(w, "Usage:")
	for _, l := range wrapWords(spec.Usage, DefaultHelpWrapWidth) {
		fmt.Fprintf(w, "  %s\n", l)
	}
	for _, l := range wrapWords(`we [global flags] -p "<prompt>"`, DefaultHelpWrapWidth) {
		fmt.Fprintf(w, "  %s\n", l)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Description:")
	for _, l := range wrapWords(spec.Description, DefaultHelpWrapWidth) {
		fmt.Fprintf(w, "  %s\n", l)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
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
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Environment:")
	for _, e := range spec.Env {
		printWrappedRow(w, fmt.Sprintf("  %-20s ", e[0]), e[1], DefaultHelpWidth)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	printHelpFlags(w, spec.Flags)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	for _, ex := range spec.Examples {
		printWrappedRow(w, "  ", ex, DefaultHelpWidth)
	}
	fmt.Fprintln(w)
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
		fmt.Fprintln(w, head)
		desc := f.Desc
		if f.Default != "" {
			desc += " (default " + f.Default + ")"
		}
		for _, l := range wrapWords(desc, DefaultHelpDescWrapWidth) {
			fmt.Fprintf(w, "    \t%s\n", l)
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
