// File: "command_registry.go"

package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/version"
)

// commandArgHint describes one positional argument of a TUI command.
type commandArgHint struct {
	Name        string
	Description string
	Values      func(s *session, prior []string) []completionItem
}

// commandSpec is the single source of truth for a TUI slash command:
// execution, autocomplete and help are all derived from the registry.
type commandSpec struct {
	Name        string
	Category    string
	Short       string
	Description string
	Usage       string
	Args        []commandArgHint
	Examples    []string
	Dynamic     bool
	Complete    func(s *session, prior []string, prefix string) []completionItem
	Handler     func(s *session, args []string) string
}

var commandCategories = []string{
	"Models/settings",
	"Permissions",
	"Privacy",
	"Sessions",
	"Context",
	"General",
	"Custom",
}

func commandItem(value, desc string) completionItem {
	return completionItem{Value: value, Label: value, Desc: desc}
}

func providerValues(s *session) []completionItem {
	seen := map[string]bool{}
	var names []string
	for name := range s.cfg.Providers {
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if s.cfg.Provider != "" && !seen[s.cfg.Provider] {
		names = append(names, s.cfg.Provider)
	}
	sort.Strings(names)
	out := make([]completionItem, 0, len(names))
	for _, n := range names {
		out = append(out, commandItem(n, "provider"))
	}
	return out
}

func sessionValues(s *session) []completionItem {
	if s.store == nil {
		return nil
	}
	infos, err := s.store.List(context.Background())
	if err != nil {
		return nil
	}
	out := make([]completionItem, 0, len(infos))
	for _, in := range infos {
		desc := "session"
		if in.Name != "" {
			desc = in.Name
		}
		out = append(out, commandItem(in.ID, desc))
	}
	return out
}

func (s *session) completePathArg(prefix string) []completionItem {
	baseDir := s.opts.WorkDir
	if baseDir == "" {
		baseDir = "."
	}
	dirPrefix, filePrefix := "", prefix
	if idx := strings.LastIndex(prefix, "/"); idx >= 0 {
		dirPrefix = prefix[:idx+1]
		filePrefix = prefix[idx+1:]
	}
	entries, err := os.ReadDir(filepath.Join(baseDir, filepath.FromSlash(dirPrefix)))
	if err != nil {
		return nil
	}
	var out []completionItem
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(filePrefix, ".") {
			continue
		}
		if !strings.HasPrefix(name, filePrefix) {
			continue
		}
		val := dirPrefix + name
		desc := "file"
		if e.IsDir() {
			val += "/"
			desc = "dir"
		}
		out = append(out, commandItem(val, desc))
	}
	return out
}

func modeValues(s *session, _ []string) []completionItem {
	return []completionItem{
		commandItem("chat", "require approval"),
		commandItem("ask", "ask before actions"),
		commandItem("read-all", "allow all read tools (alias ask)"),
		commandItem("accept-edits", "accept edits"),
		commandItem("full-access", "bypass approvals/guards"),
		commandItem("all", "full access (alias full-access)"),
	}
}

func permissionToolValues(s *session, prior []string) []completionItem {
	// First argument selects a permissions subcommand.
	if len(prior) == 0 {
		var out []completionItem
		for _, sub := range []string{"help", "list", "allow", "deny", "revoke", "reset", "mode", "read-all", "all"} {
			out = append(out, commandItem(sub, "permissions subcommand"))
		}
		return out
	}
	if prior[0] == "mode" {
		return modeValues(s, prior)
	}
	if prior[0] == "read-all" || prior[0] == "all" {
		return nil
	}
	var out []completionItem
	for _, tool := range []string{"read", "write", "edit", "bash", "grep", "find", "ls"} {
		out = append(out, commandItem(tool, "tool"))
	}
	for _, dir := range []string{perm.DirectiveReadAll, perm.DirectiveAll} {
		out = append(out, commandItem(dir, "permission directive"))
	}
	return out
}

func builtinCommandSpecs() []commandSpec {
	return []commandSpec{
		{
			Name: "/model", Category: "Models/settings", Short: "select model (provider/model)",
			Description: "Set or pick the active model as provider/model[:thinking]; with no arguments or 'list' opens the model picker restricted by --models.",
			Usage:       "/model [provider/model[:thinking]|list]",
			Args: []commandArgHint{{Name: "model", Description: "model reference, 'list', or empty for picker", Values: func(s *session, _ []string) []completionItem {
				rows := s.filteredModels()
				out := []completionItem{commandItem("list", "open model picker")}
				for _, m := range rows {
					out = append(out, commandItem(m.Ref, m.API))
				}
				return out
			}}},
			Examples: []string{"/model", "/model local/llama3.1"},
			Handler: func(s *session, args []string) string {
				if len(args) == 0 || args[0] == "list" {
					return s.openModelPicker()
				}
				return s.selectModel(args[0])
			},
		},
		{
			Name: "/thinking", Category: "Models/settings", Short: "set thinking level",
			Description: "Show or set the reasoning/thinking level, clamped by the model when payloads are built.",
			Usage:       "/thinking [off|minimal|low|medium|high|xhigh|max]",
			Args: []commandArgHint{{Name: "level", Description: "thinking level", Values: func(s *session, _ []string) []completionItem {
				out := make([]completionItem, 0, len(thinkingLevels))
				for _, l := range thinkingLevels {
					out = append(out, commandItem(l, "thinking level"))
				}
				return out
			}}},
			Examples: []string{"/thinking", "/thinking high"},
			Handler:  func(s *session, args []string) string { return s.handleThinking(args) },
		},
		{
			Name: "/scoped-models", Category: "Models/settings", Short: "configure model cycle scope",
			Description: "List configured models matching the active --models pattern scope.",
			Usage:       "/scoped-models", Examples: []string{"/scoped-models"},
			Handler: func(s *session, _ []string) string { return s.handleScopedModels() },
		},
		{
			Name: "/config", Category: "Models/settings", Short: "open settings by area (wizard/direct)",
			Description: "Configure we by area with a /wizard-style interactive master or direct values. Bare /config prompts for an area with Tab completion; /config <area> runs the area wizard (Enter keeps the default/current value); /config <area> <value> and /config <area> <param> <value> apply directly (equivalent to we config set); /config keys edits all hotkeys (created in keybindings.yaml) and /config keys --defaults writes defaults without the wizard. /setup and /settings are kept as hidden aliases.",
			Usage:       "/config [<area> [<param>] [<value>]]",
			Args: []commandArgHint{
				{Name: "area", Description: "settings area (lang, mode, model, theme, redaction, keys, limits, ...)"},
				{Name: "param|value", Description: "parameter name for multi-parameter areas or a value for single-parameter areas"},
				{Name: "value", Description: "value for the selected parameter"},
			},
			Complete: func(s *session, prior []string, _ string) []completionItem {
				return s.completeSetupArgs(prior, "")
			},
			Examples: []string{
				"/config", "/config lang", "/config lang ru", "/config theme pi",
				"/config limits bash-timeout-ms 60000", "/config keys",
				"/config keys --defaults", "/config keys app.model.select ctrl+l",
			},
			Handler: func(s *session, args []string) string { return s.startSetup(args) },
		},
		{
			Name: "/lang", Category: "Models/settings", Short: "switch interface language",
			Description: "Show or set the interface language (auto|ru|en); auto detects WE_LANG/LC_ALL/LC_MESSAGES/LANG and applies without restart.",
			Usage:       "/lang [auto|ru|en]",
			Args: []commandArgHint{{Name: "lang", Description: "auto|ru|en", Values: func(s *session, _ []string) []completionItem {
				var out []completionItem
				for _, v := range []string{"auto", "ru", "en"} {
					out = append(out, commandItem(v, "language"))
				}
				return out
			}}},
			Examples: []string{"/lang", "/lang ru", "/lang en"},
			Handler:  func(s *session, args []string) string { return s.handleLang(args) },
		},
		{
			Name: "/wizard", Category: "Models/settings", Short: "provider/model setup wizard",
			Description: "Start the interactive provider/model setup wizard; credentials are entered without echo and saved to auth.yaml.",
			Usage:       "/wizard", Examples: []string{"/wizard"},
			Handler: func(s *session, _ []string) string { return s.startWizard() },
		},
		{
			Name: "/energy", Category: "Models/settings", Short: "show, set or calibrate local energy",
			Description: "Show, set or clear local model energy fields (power-watts, energy-price-kwh, energy-j-per-token, currency) or run the deterministic needle-in-a-haystack calibration benchmark; uses the same configuration service as we models energy|calibrate.",
			Usage:       "/energy [show [ref]|set [ref] [--power-watts N] [--energy-price-kwh N] [--energy-j-per-token N] [--currency CUR]|clear [ref]|calibrate [ref] [--power-watts N] [--runs N] [--context-tokens N]]",
			Args: []commandArgHint{{Name: "subcommand|ref", Description: "show|set|clear|calibrate and optional model reference", Values: func(s *session, prior []string) []completionItem {
				if len(prior) == 0 {
					var out []completionItem
					for _, sub := range []string{"show", "set", "clear", "calibrate"} {
						out = append(out, commandItem(sub, "energy subcommand"))
					}
					return out
				}
				if prior[0] == "show" || prior[0] == "set" || prior[0] == "clear" || prior[0] == "calibrate" {
					var out []completionItem
					for _, m := range s.filteredModels() {
						out = append(out, commandItem(m.Ref, m.API))
					}
					return out
				}
				return nil
			}}},
			Examples: []string{"/energy", "/energy set local/q --power-watts 220 --energy-price-kwh 0.15", "/energy calibrate local/q --power-watts 220 --runs 1"},
			Handler:  func(s *session, args []string) string { return s.handleEnergy(args) },
		},
		{
			Name: "/theme", Category: "Models/settings", Short: "select TUI color theme",
			Description: "Show the current theme and available built-in/user/explicit themes, or switch to another theme.",
			Usage:       "/theme [name]",
			Args: []commandArgHint{{Name: "name", Description: "theme name", Values: func(s *session, _ []string) []completionItem {
				var out []completionItem
				for _, n := range s.themeNames() {
					out = append(out, commandItem(n, "theme"))
				}
				return out
			}}},
			Examples: []string{"/theme", "/theme pi"},
			Handler:  func(s *session, args []string) string { return s.handleTheme(args) },
		},
		{
			Name: "/hotkeys", Category: "Models/settings", Short: "show active keybindings",
			Description: "List active keybindings (editor, navigation, models, sessions, queues) from keybindings.yaml; edit them in /config keys or ~/.we/keybindings.yaml.",
			Usage:       "/hotkeys", Examples: []string{"/hotkeys"},
			Handler: func(s *session, _ []string) string { return s.hotkeysText() },
		},
		{
			Name: "/perm", Category: "Permissions", Short: "manage permissions and rules",
			Description: "Open the interactive permission menu (no arguments), or list/allow/deny/revoke/reset rules, set the mode, or show help. The same menu is used by Approval; directives read-all and all grant all read tools or all built-in tools on every file and subdirectory (guard hard-denies remain).",
			Usage:       "/perm [help|list|allow <tool|read-all|all> [resource]|deny <tool|read-all|all> [resource]|revoke <id|tool|read-all|all> [resource]|reset [scope]|mode [chat|ask|read-all|accept-edits|full-access|all]|read-all [resource]|all [resource]] [--scope project|user|session]",
			Args: []commandArgHint{
				{Name: "subcommand", Description: "list|allow|deny|revoke|reset|mode|read-all|all", Values: permissionToolValues},
				{Name: "tool|id|scope", Description: "tool name, directive, rule id, or scope", Values: permissionToolValues},
			},
			Examples: []string{"/perm", "/perm help", "/perm allow read README.md", "/perm allow bash --scope session", "/perm read-all", "/perm all", "/perm mode read-all", "/perm mode all"},
			Handler:  func(s *session, args []string) string { return s.handlePermissions(args) },
		},
		{
			Name: "/mode", Category: "Permissions", Short: "set permission mode",
			Description: "Show or set the permission mode: chat, ask (alias read-all), accept-edits or full-access (alias all).",
			Usage:       "/mode [chat|ask|read-all|accept-edits|full-access|all]",
			Args:        []commandArgHint{{Name: "mode", Description: "permission mode or directive", Values: modeValues}},
			Examples:    []string{"/mode", "/mode ask", "/mode read-all", "/mode all"},
			Handler: func(s *session, args []string) string {
				if len(args) == 0 {
					return "mode: " + string(s.mode)
				}
				m, err := perm.ParseMode(args[0])
				if err != nil {
					return "error: " + err.Error()
				}
				if msg := managedModeError(string(m)); msg != "" {
					return msg
				}
				s.mode = core.PermissionMode(m)
				if s.mode == core.PermissionFullAccess {
					return "warning: full-access granted (all approvals and guardrails bypassed)\nmode: full-access"
				}
				return "mode: " + string(s.mode)
			},
		},
		{
			Name: "/full-access", Category: "Permissions", Short: "grant full access (bypasses guards)",
			Description: "Switch this TUI session to full-access, bypassing tool approvals and guardrails.",
			Usage:       "/full-access", Examples: []string{"/full-access"},
			Handler: func(s *session, _ []string) string {
				if msg := managedModeError(string(core.PermissionFullAccess)); msg != "" {
					return msg
				}
				s.mode = core.PermissionFullAccess
				return "warning: full-access granted (all approvals and guardrails bypassed)\nmode: full-access"
			},
		},
		{
			Name: "/redaction", Category: "Privacy", Short: "configure sensitive-data masking",
			Description: "Show, configure, enable/disable or preview reversible masking of secrets and PII (including inline #hide[...] markers and escaping) before sending data to an LLM.",
			Usage:       "/redaction [status|preview <text>|on|off|markers ...|style placeholder|surrogate]",
			Args: []commandArgHint{{Name: "subcommand", Description: "status|preview|on|off|markers|style", Values: func(s *session, _ []string) []completionItem {
				var out []completionItem
				for _, sub := range []string{"status", "preview", "on", "off", "markers", "style"} {
					out = append(out, commandItem(sub, "redaction subcommand"))
				}
				return out
			}}},
			Examples: []string{"/redaction", "/redaction preview mail a@b.c", "/redaction markers prefix #hide[", "/redaction style surrogate"},
			Handler:  func(s *session, args []string) string { return s.handleRedaction(args) },
		},
		{
			Name: "/preview-request", Category: "Privacy", Short: "preview masked provider request",
			Description: "Build and print the masked provider request for the prompt (including history, system prompt, tools and @path attachments) without sending it.",
			Usage:       "/preview-request <prompt...>",
			Args:        []commandArgHint{{Name: "prompt", Description: "prompt text (supports @path mentions)"}},
			Examples:    []string{"/preview-request explain internal/cmd"},
			Handler:     func(s *session, args []string) string { return s.handlePreviewRequest(args) },
		},
		{
			Name: "/new", Category: "Sessions", Short: "start a new session",
			Description: "Clear the transcript/history and start a fresh session while keeping configuration and resources.",
			Usage:       "/new", Examples: []string{"/new"},
			Handler: func(s *session, _ []string) string { return s.handleNewSession() },
		},
		{
			Name: "/session", Category: "Sessions", Short: "show current session",
			Description: "Show the current session ID, file path, cwd, model and message count.",
			Usage:       "/session", Examples: []string{"/session"},
			Handler: func(s *session, _ []string) string { return s.sessionInfo() },
		},
		{
			Name: "/name", Category: "Sessions", Short: "set session name",
			Description: "Show or set the human-readable display name of the current session.",
			Usage:       "/name [name]",
			Args:        []commandArgHint{{Name: "name", Description: "session display name"}},
			Examples:    []string{"/name", "/name refactor auth"},
			Handler:     func(s *session, args []string) string { return s.handleName(args) },
		},
		{
			Name: "/resume", Category: "Sessions", Short: "resume a saved session",
			Description: "Open the session picker or resume a saved session by ID.",
			Usage:       "/resume [id]",
			Args: []commandArgHint{{Name: "id", Description: "saved session ID", Values: func(s *session, _ []string) []completionItem {
				return sessionValues(s)
			}}},
			Examples: []string{"/resume"},
			Handler:  func(s *session, args []string) string { return s.handleResume(args) },
		},
		{
			Name: "/fork", Category: "Sessions", Short: "fork current session",
			Description: "Save the current session and fork it into a new session with copied history; /fork <index> keeps the prefix up to message index.",
			Usage:       "/fork [message-index]",
			Args:        []commandArgHint{{Name: "message-index", Description: "1-based message index prefix to keep"}},
			Examples:    []string{"/fork", "/fork 2"},
			Handler:     func(s *session, args []string) string { return s.handleFork("fork", args) },
		},
		{
			Name: "/clone", Category: "Sessions", Short: "clone current session",
			Description: "Alias for /fork: save the current session and fork it into a new session.",
			Usage:       "/clone", Examples: []string{"/clone"},
			Handler: func(s *session, args []string) string { return s.handleFork("clone", args) },
		},
		{
			Name: "/export", Category: "Sessions", Short: "export session JSONL/HTML",
			Description: "Save and export the current session as JSONL (or HTML when the path ends with .html).",
			Usage:       "/export [path]",
			Args:        []commandArgHint{{Name: "path", Description: "output file path"}},
			Complete: func(s *session, _ []string, prefix string) []completionItem {
				return s.completePathArg(prefix)
			},
			Examples: []string{"/export", "/export out.jsonl"},
			Handler:  func(s *session, args []string) string { return s.handleExport(args) },
		},
		{
			Name: "/import", Category: "Sessions", Short: "import a JSONL session",
			Description: "Import a JSONL session file into the session store and switch to it.",
			Usage:       "/import <path>",
			Args:        []commandArgHint{{Name: "path", Description: "session JSONL path"}},
			Complete: func(s *session, _ []string, prefix string) []completionItem {
				return s.completePathArg(prefix)
			},
			Examples: []string{"/import session.jsonl"},
			Handler:  func(s *session, args []string) string { return s.handleImport(args) },
		},
		{
			Name: "/compact", Category: "Context", Short: "compact context with archive",
			Description: "Compact older conversation history into a local summary while archiving the full session.",
			Usage:       "/compact [instructions]",
			Args:        []commandArgHint{{Name: "instructions", Description: "optional compaction instructions"}},
			Examples:    []string{"/compact", "/compact keep file paths and decisions"},
			Handler:     func(s *session, args []string) string { return s.handleCompact(args) },
		},
		{
			Name: "/tree", Category: "Context", Short: "navigate session history",
			Description: "Open the interactive session history picker (or print it in non-interactive mode); selecting a message forks the session from that prefix. Filters: default, all, user, assistant, noTools, tools.",
			Usage:       "/tree [filter]",
			Args: []commandArgHint{{Name: "filter", Description: "default|all|user|assistant|noTools|tools", Values: func(s *session, _ []string) []completionItem {
				var out []completionItem
				for _, f := range []string{"default", "all", "user", "assistant", "noTools", "tools"} {
					out = append(out, commandItem(f, "tree filter"))
				}
				return out
			}}},
			Examples: []string{"/tree", "/tree user"},
			Handler:  func(s *session, args []string) string { return s.openTreePicker(strings.Join(args, " ")) },
		},
		{
			Name: "/reload", Category: "Context", Short: "reload config and resources",
			Description: "Reload configuration, theme, skills, prompts and explicit resources from disk.",
			Usage:       "/reload", Examples: []string{"/reload"},
			Handler: func(s *session, _ []string) string { return s.reloadConfig() },
		},
		{
			Name: "/trust", Category: "Context", Short: "manage project trust",
			Description: "Show, allow, deny or reset project trust decisions for the current workspace.",
			Usage:       "/trust [status|allow|deny|reset]",
			Args: []commandArgHint{{Name: "subcommand", Description: "status|allow|deny|reset", Values: func(s *session, _ []string) []completionItem {
				var out []completionItem
				for _, sub := range []string{"status", "allow", "deny", "reset"} {
					out = append(out, commandItem(sub, "trust subcommand"))
				}
				return out
			}}},
			Examples: []string{"/trust", "/trust allow"},
			Handler:  func(s *session, args []string) string { return s.handleTrust(args) },
		},
		{
			Name: "/mcp", Category: "Context", Short: "show MCP servers",
			Description: "Show or manage MCP server configuration and status.",
			Usage:       "/mcp [list|add|remove|enable|disable|expose|probe|login|logout]",
			Args: []commandArgHint{{Name: "subcommand", Description: "MCP subcommand", Values: func(s *session, _ []string) []completionItem {
				var out []completionItem
				for _, sub := range []string{"list", "add", "remove", "enable", "disable", "expose", "probe", "login", "logout"} {
					out = append(out, commandItem(sub, "MCP subcommand"))
				}
				return out
			}}},
			Examples: []string{"/mcp"},
			Handler: func(s *session, _ []string) string {
				return "mcp: no MCP servers configured (MCP support is planned)."
			},
		},
		{
			Name: "/login", Category: "Context", Short: "authenticate provider",
			Description: "Show how to store provider credentials or complete provider authentication.",
			Usage:       "/login [provider]",
			Args:        []commandArgHint{{Name: "provider", Description: "configured provider name", Values: func(s *session, _ []string) []completionItem { return providerValues(s) }}},
			Examples:    []string{"/login"},
			Handler: func(s *session, _ []string) string {
				return "login: use `we auth set --provider <name> --api-key-stdin` or set provider env variables; configured providers are listed by /model."
			},
		},
		{
			Name: "/logout", Category: "Context", Short: "logout provider",
			Description: "Remove stored credentials for a provider (use we auth logout --provider <name>).",
			Usage:       "/logout [provider]",
			Args:        []commandArgHint{{Name: "provider", Description: "configured provider name", Values: func(s *session, _ []string) []completionItem { return providerValues(s) }}},
			Examples:    []string{"/logout"},
			Handler: func(s *session, _ []string) string {
				return "logout: use `we auth logout --provider <name>` to remove stored credentials."
			},
		},
		{
			Name: "/copy", Category: "Context", Short: "copy last assistant message",
			Description: "Copy the last assistant response using OSC 52 clipboard in raw mode.",
			Usage:       "/copy", Examples: []string{"/copy"},
			Handler: func(s *session, _ []string) string { return s.handleCopy() },
		},
		{
			Name: "/changelog", Category: "Context", Short: "show version/changelog pointer",
			Description: "Show the we version and pointers to ChangeLog/CHANGELOG.md and documentation.",
			Usage:       "/changelog", Examples: []string{"/changelog"},
			Handler: func(s *session, _ []string) string {
				return "we " + version.BuildInfo() + " — see ChangeLog/CHANGELOG.md and doc/ for documentation."
			},
		},
		{
			Name: "/help", Category: "General", Short: "show commands and keys",
			Description: "List all available TUI commands grouped by category and editor keys, or show detailed help for one command without executing it.",
			Usage:       "/help [command]",
			Args: []commandArgHint{{Name: "command", Description: "command name (with or without leading /)", Values: func(s *session, _ []string) []completionItem {
				var out []completionItem
				for _, spec := range s.commandRegistry() {
					out = append(out, commandItem(spec.Name, spec.Short))
				}
				return out
			}}},
			Examples: []string{"/help", "/help /model"},
			Handler:  func(s *session, args []string) string { return s.handleHelpCommand(args) },
		},
		{
			Name: "/debug", Category: "General", Short: "show debug diagnostics",
			Description: "Show non-secret debug diagnostics: version, model, session, working directory, permission mode, theme, thinking level, redaction, scroll step, trust and loaded resource counts.",
			Usage:       "/debug", Examples: []string{"/debug"},
			Handler: func(s *session, _ []string) string { return s.debugText() },
		},
		{
			Name: "/search", Category: "General", Short: "search transcript",
			Description: "Search the transcript case-insensitively and list matching lines.",
			Usage:       "/search <text>",
			Args:        []commandArgHint{{Name: "text", Description: "search query"}},
			Examples:    []string{"/search model"},
			Handler:     func(s *session, args []string) string { return s.handleSearch(args) },
		},
		{
			Name: "/quit", Category: "General", Short: "exit the TUI",
			Description: "Exit the interactive TUI session.",
			Usage:       "/quit", Examples: []string{"/quit"},
			Handler: func(s *session, _ []string) string { s.exited = true; return "" },
		},
		{
			Name: "/exit", Category: "General", Short: "exit the TUI (alias)",
			Description: "Alias for /quit: exit the interactive TUI session.",
			Usage:       "/exit", Examples: []string{"/exit"},
			Handler: func(s *session, _ []string) string { s.exited = true; return "" },
		},
	}
}

// commandRegistry returns built-in and dynamic commands (skills and prompt
// templates) for this session. Built-ins win on name conflicts.
func (s *session) commandRegistry() []commandSpec {
	specs := builtinCommandSpecs()
	builtin := map[string]bool{}
	for _, sp := range specs {
		builtin[sp.Name] = true
	}
	if s.cfg.EnableSkillCommands {
		for _, sk := range s.skills {
			name := "/skill:" + sk.Name
			if builtin[name] {
				continue
			}
			desc := strings.TrimSpace(sk.Description)
			if desc == "" {
				desc = "skill " + sk.Name
			}
			specs = append(specs, commandSpec{
				Name: name, Category: "Custom", Short: desc,
				Description: "Run skill " + sk.Name + ": " + desc,
				Usage:       name + " [arguments]",
				Args:        []commandArgHint{{Name: "arguments", Description: "arguments appended to skill instructions"}},
				Examples:    []string{name},
				Dynamic:     true,
			})
		}
	}
	for _, ec := range s.opts.ExtensionCommands {
		name := "/" + strings.TrimPrefix(strings.TrimSpace(ec.Name), "/")
		if name == "/" || builtin[name] {
			continue
		}
		desc := strings.TrimSpace(ec.Description)
		if desc == "" {
			desc = "extension command " + name
		}
		cmd := ec
		specs = append(specs, commandSpec{
			Name: name, Category: "Custom", Short: desc,
			Description: "Run extension command " + name + ": " + desc,
			Usage:       name + " [arguments]",
			Args:        []commandArgHint{{Name: "arguments", Description: "extension command arguments"}},
			Examples:    []string{name},
			Dynamic:     true,
			Handler: func(_ *session, args []string) string {
				out, err := cmd.Run(args)
				if err != nil {
					return "error: " + err.Error()
				}
				return out
			},
		})
	}
	for _, pr := range s.prompts {
		name := "/" + pr.Name
		if builtin[name] {
			continue
		}
		desc := firstLine(pr.Content)
		if desc == "" {
			desc = "prompt template " + pr.Name
		}
		if len([]rune(desc)) > maxCommandDescWidth {
			desc = string([]rune(desc)[:maxCommandDescWidth]) + "..."
		}
		specs = append(specs, commandSpec{
			Name: name, Category: "Custom", Short: desc,
			Description: "Run prompt template " + name + " ($ARGUMENTS/$1..$N are expanded): " + desc,
			Usage:       name + " [arguments]",
			Args:        []commandArgHint{{Name: "arguments", Description: "template arguments"}},
			Examples:    []string{name},
			Dynamic:     true,
		})
	}
	return specs
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func canonicalCommandName(name string) string {
	switch name {
	case "/permissions":
		return "/perm"
	case "/setup", "/settings":
		return "/config"
	}
	return name
}

func (s *session) lookupCommand(name string) (commandSpec, bool) {
	name = strings.TrimSpace(name)
	if name != "" && !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	name = canonicalCommandName(name)
	for _, spec := range s.commandRegistry() {
		if spec.Name == name {
			return spec, true
		}
	}
	return commandSpec{}, false
}

func isBuiltinCommand(name string) bool {
	name = canonicalCommandName(name)
	for _, spec := range builtinCommandSpecs() {
		if spec.Name == name {
			return true
		}
	}
	return false
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func (s *session) commandHelpText(name string) string {
	spec, ok := s.lookupCommand(name)
	if !ok {
		return s.unknownCommandText(name)
	}
	lines := []string{
		s.tr("help.command") + " " + spec.Name,
		s.tr("help.usage") + " " + spec.Usage,
		s.tr("help.description") + " " + spec.Description,
	}
	if len(spec.Args) == 0 {
		lines = append(lines, s.tr("help.arguments_none"))
	} else {
		lines = append(lines, s.tr("help.arguments"))
		for i, arg := range spec.Args {
			lines = append(lines, fmt.Sprintf("  %d. %s — %s", i+1, arg.Name, arg.Description))
		}
	}
	lines = append(lines, s.tr("help.examples"))
	for _, ex := range spec.Examples {
		lines = append(lines, "  "+ex)
	}
	return strings.Join(lines, "\n")
}

func (s *session) handleHelpCommand(args []string) string {
	if len(args) == 0 {
		return s.helpText()
	}
	return s.commandHelpText(args[0])
}

func editDistance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	dp := make([]int, len(br)+1)
	for j := range dp {
		dp[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		prev := dp[0]
		dp[0] = i
		for j := 1; j <= len(br); j++ {
			cur := dp[j]
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			v := dp[j] + 1
			if dp[j-1]+1 < v {
				v = dp[j-1] + 1
			}
			if prev+cost < v {
				v = prev + cost
			}
			dp[j] = v
			prev = cur
		}
	}
	return dp[len(br)]
}

func (s *session) suggestCommands(name string) []string {
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	type cand struct {
		name string
		dist int
	}
	var cands []cand
	for _, spec := range s.commandRegistry() {
		d := editDistance(name, spec.Name)
		if d <= 3 || strings.HasPrefix(spec.Name, name) || strings.HasPrefix(name, spec.Name) {
			cands = append(cands, cand{spec.Name, d})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].dist != cands[j].dist {
			return cands[i].dist < cands[j].dist
		}
		return cands[i].name < cands[j].name
	})
	if len(cands) > 4 {
		cands = cands[:4]
	}
	out := make([]string, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.name)
	}
	return out
}

func (s *session) unknownCommandText(name string) string {
	msg := fmt.Sprintf("error: unknown command %q (try /help)", name)
	if sugg := s.suggestCommands(name); len(sugg) > 0 {
		msg += "\nDid you mean: " + strings.Join(sugg, ", ") + "?"
	}
	return msg
}

// completeCommandArgs returns live argument completions for cmd at argIndex.
func (s *session) completeCommandArgs(cmd string, prior []string, argIndex int, prefix string) []completionItem {
	spec, ok := s.lookupCommand(cmd)
	if !ok {
		return nil
	}
	var items []completionItem
	if spec.Complete != nil {
		items = spec.Complete(s, prior, prefix)
	} else if argIndex >= 0 && argIndex < len(spec.Args) && spec.Args[argIndex].Values != nil {
		items = spec.Args[argIndex].Values(s, prior)
	}
	if len(items) == 0 {
		return nil
	}
	lowerPrefix := strings.ToLower(prefix)
	out := make([]completionItem, 0, len(items))
	for _, it := range items {
		if lowerPrefix == "" || strings.HasPrefix(strings.ToLower(it.Value), lowerPrefix) || strings.HasPrefix(strings.ToLower(it.Label), lowerPrefix) {
			out = append(out, it)
		}
	}
	return out
}

// EOF: "command_registry.go"
