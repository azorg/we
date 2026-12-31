// File: "command_registry.go"

package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/we/internal/config"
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
	"Web",
	"Sessions",
	"Context",
	"General",
	"Custom",
}

func commandItem(value, desc string) completionItem {
	return completionItem{Value: value, Label: value, Desc: desc}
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
	searchDir := dirPrefix
	if strings.HasPrefix(dirPrefix, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			searchDir = filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(dirPrefix, "~/")))
		}
	}
	fsDir := filepath.FromSlash(searchDir)
	if !filepath.IsAbs(fsDir) {
		fsDir = filepath.Join(baseDir, fsDir)
	}
	entries, err := os.ReadDir(fsDir)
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

// extSubcommands lists /ext subcommands mirrored from the we ext CLI applet.
var extSubcommands = []string{
	"list", "enable", "disable", "uninstall", "config", "new", "lint", "test",
	"invoke", "pack", "install", "export", "import", "keygen",
}

// handleExtCommand executes /ext with the same applet operations as we ext;
// management changes are persisted now and loaded on the next TUI start.
func (s *session) handleExtCommand(args []string) string {
	if len(args) == 0 {
		return "usage: /ext <" + strings.Join(extSubcommands, "|") + "> [args]"
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "config":
		if len(args) < 2 {
			return "usage: /ext config NAME [KEY [VALUE] | --unset KEY]"
		}
		if s.opts.ExtensionSettings == nil {
			return "error: extension settings unavailable"
		}
		out, err := s.opts.ExtensionSettings(args[1:])
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	case "enable", "disable":
		if len(args) < 2 {
			return "usage: /ext " + sub + " <name>"
		}
	case "uninstall":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return "usage: /ext uninstall <name> --yes"
		}
		confirmed := false
		for _, arg := range args[2:] {
			if name, _, hasValue, ok := splitOption(arg); ok && !hasValue && (name == "yes" || name == "y") {
				confirmed = true
				break
			}
		}
		if !confirmed {
			return fmt.Sprintf("confirm: run `/ext uninstall %s --yes`", args[1])
		}
	}
	appletArgs := append([]string(nil), args[1:]...)
	if sub == "uninstall" {
		for i, arg := range appletArgs {
			if name, _, hasValue, ok := splitOption(arg); ok && !hasValue && name == "y" {
				appletArgs[i] = "--yes"
			}
		}
	}
	known := false
	for _, subName := range extSubcommands {
		if sub == subName || (sub == "ls" && subName == "list") || (sub == "remove" && subName == "uninstall") {
			known = true
			break
		}
	}
	if !known {
		return fmt.Sprintf("error: unknown /ext subcommand %q (use: %s)", args[0], strings.Join(extSubcommands, ", "))
	}
	op := sub
	if op == "ls" {
		op = "list"
	}
	if op == "remove" {
		op = "uninstall"
	}
	out, err := s.runAppletOperation("ext", op, appletArgs)
	if err != nil {
		return "error: " + err.Error()
	}
	if op == "enable" || op == "disable" || op == "uninstall" {
		out += " (applies on next TUI start)"
	}
	return out
}

func builtinCommandSpecs() []commandSpec {
	return []commandSpec{
		{
			Name: "/model", Category: "Models/settings", Short: "select active session model",
			Description: "Pick or set the active session model as provider/model[:thinking]; with no arguments or 'list' opens the shared selection menu restricted by --models. This switches only the active session model and runtime last-model, never models:default-model.",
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
			Name: "/minillm", Category: "Models/settings", Short: "use the runtime we/minillm model",
			Description: "Activate the local runtime we/minillm pseudo-model as an explicit choice: 'on' (default) probes or starts we-minillm and selects we/minillm, 'status' reports availability without starting a process, 'off' returns to the configured default model. -c/--context N sets the serving context window (512..32768, default 16384); --full uses the full prompt profile (AGENTS.md, skills, tools) instead of the compact one. When the model weights are missing it offers a y/n download. This does not edit models.yaml or last-model and does not add we/minillm to /model or /models.",
			Usage:       "/minillm [on|status|off] [-c N|--context N] [--full]",
			Args: []commandArgHint{{Name: "action", Description: "on, status, or off, or a flag (-c N, --context N, --full)", Values: func(s *session, _ []string) []completionItem {
				return []completionItem{
					commandItem("on", "activate we/minillm"),
					commandItem("status", "report we/minillm availability"),
					commandItem("off", "return to the configured default model"),
					commandItem("--full", "use the full prompt profile (AGENTS.md, skills, tools)"),
					commandItem("-c", "set the serving context window in tokens"),
				}
			}}},
			Examples: []string{"/minillm", "/minillm status", "/minillm off", "/minillm -c 16384", "/minillm --full"},
			Handler:  func(s *session, args []string) string { return s.handleMinillm(args) },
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
			Name: "/ext", Category: "Models/settings", Short: "manage extensions (list, enable, disable, uninstall, config)",
			Description: "Manage installed extensions with the same commands as we ext: /ext list, /ext enable <name>, /ext disable <name>, /ext uninstall <name> --yes, /ext config NAME [KEY [VALUE] | --unset KEY], plus authoring commands new, lint, test, invoke, pack, install, export, import and keygen. Enable, disable and uninstall apply on the next TUI start.",
			Usage:       "/ext <list|enable|disable|uninstall|config|new|lint|test|invoke|pack|install|export|import|keygen> [args]",
			Args: []commandArgHint{
				{Name: "subcommand", Description: "list, enable, disable, uninstall, config, new, lint, test, invoke, pack, install, export, import, or keygen"},
				{Name: "args", Description: "extension name, settings key/value, pack path, or subcommand flags"},
			},
			Examples: []string{"/ext list", "/ext disable todo", "/ext enable todo", "/ext uninstall todo --yes", "/ext config beep volume"},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				if len(prior) == 0 {
					out := make([]completionItem, 0, len(extSubcommands))
					for _, sub := range extSubcommands {
						out = append(out, commandItem(sub, "extension command"))
					}
					return out
				}
				switch prior[0] {
				case "config":
					if s.opts.ExtensionChoices == nil {
						return nil
					}
					var out []completionItem
					for _, v := range s.opts.ExtensionChoices(prior[1:]) {
						out = append(out, commandItem(v, ""))
					}
					return out
				case "enable", "disable", "uninstall":
					if len(prior) == 1 && s.opts.ExtensionNames != nil {
						var out []completionItem
						for _, name := range s.opts.ExtensionNames() {
							out = append(out, commandItem(name, "installed extension"))
						}
						return out
					}
					if prior[0] == "uninstall" && len(prior) == 2 {
						return []completionItem{commandItem("--yes", "confirm uninstall")}
					}
				case "list", "ls":
					if len(prior) == 1 {
						return []completionItem{commandItem("--json", "print JSON"), commandItem("--dir", "extensions root directory")}
					}
				}
				return nil
			},
			Handler: func(s *session, args []string) string { return s.handleExtCommand(args) },
		}, {
			Name: "/config", Category: "Models/settings", Short: "edit config.yaml",
			Description: "Edit config.yaml: bare /config opens the interactive tree (TAB/Shift+Tab cycles, Enter opens/applies, Esc goes back/cancels); /config <path> prints a value, /config <path> <value> sets it, /config unset <path> resets it; operations: show, validate, reload; --path FILE addresses another file (for example the project .we/config.yaml), before the path, operation or bare root. Every other state file has its own command: /models, /keys, /mcp, /permissions, /trust, /auth, /redaction.",
			Usage:       "/config [--path FILE] [<path> [<value>]|unset <path>|<operations>]",
			Args: []commandArgHint{
				{Name: "path|operation", Description: "option path, unset, or an operation (TAB completes)", Values: func(s *session, prior []string) []completionItem {
					return s.completeFileArgs(config.BranchConfig, prior, "")
				}},
				{Name: "value", Description: "new value (TAB cycles the allowed values)"},
			},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeFileArgs(config.BranchConfig, prior, prefix)
			},
			Examples: []string{"/config", "/config theme", "/config theme pi", "/config unset theme", "/config show", "/config validate", "/config --path .we/config.yaml theme gost"},
			Handler:  func(s *session, args []string) string { return s.handleConfigCommand(args) },
		},
		{
			Name: "/models", Category: "Models/settings", Short: "edit models.yaml",
			Description: "Edit models.yaml: bare /models opens the interactive tree and the provider/model wizard; /models <path> prints a value, /models <path> <value> sets it, /models unset <path> resets it; operations: list, add, edit, remove, provider, model, energy, calibrate; --path FILE addresses another file (for example the project .we/models.yaml).",
			Usage:       "/models [--path FILE] [<path> [<value>]|unset <path>|<operations>]",
			Args: []commandArgHint{
				{Name: "path|operation", Description: "option path, unset, or an operation (TAB completes)", Values: func(s *session, prior []string) []completionItem {
					return s.completeFileArgs(config.BranchModels, prior, "")
				}},
				{Name: "value", Description: "new value (TAB cycles the allowed values)"},
			},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeFileArgs(config.BranchModels, prior, prefix)
			},
			Examples: []string{"/models", "/models default-model", "/models energy", "/models calibrate", "/models list", "/models --path .we/models.yaml list"},
			Handler:  func(s *session, args []string) string { return s.handleFileCommand(config.BranchModels, args) },
		},
		{
			Name: "/keys", Category: "Models/settings", Short: "edit keybindings.yaml",
			Description: "Edit keybindings.yaml: bare /keys opens the interactive tree; /keys <path> prints a binding, /keys <path> <value> sets it, /keys unset <path> resets it; operations: list, reset, --defaults.",
			Usage:       "/keys [<path> [<value>]|unset <path>|<operations>]",
			Args: []commandArgHint{
				{Name: "path|operation", Description: "option path, unset, or an operation (TAB completes)", Values: func(s *session, prior []string) []completionItem {
					return s.completeFileArgs(config.BranchKeys, prior, "")
				}},
				{Name: "value", Description: "new value (TAB cycles the allowed values)"},
			},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeFileArgs(config.BranchKeys, prior, prefix)
			},
			Examples: []string{"/keys", "/keys app.model.select", "/keys list", "/keys --defaults"},
			Handler:  func(s *session, args []string) string { return s.handleFileCommand(config.BranchKeys, args) },
		},
		{
			Name: "/mcp", Category: "Models/settings", Short: "edit mcp.yaml",
			Description: "Edit mcp.yaml: bare /mcp opens the interactive tree; /mcp <path> prints a value, /mcp <path> <value> sets it, /mcp unset <path> resets it; operations: list, add, remove, edit, enable, disable, expose, probe, call, login, logout; --scope project [--project <ws>] addresses the project .we/mcp.yaml (including edit and paths) and --path FILE addresses an explicit file.",
			Usage:       "/mcp [--scope project|global] [--project <ws>] [--path FILE] [<path> [<value>]|unset <path>|<operations>]",
			Args: []commandArgHint{
				{Name: "path|operation", Description: "option path, unset, or an operation (TAB completes)", Values: func(s *session, prior []string) []completionItem {
					return s.completeFileArgs(config.BranchMCP, prior, "")
				}},
				{Name: "value", Description: "new value (TAB cycles the allowed values)"},
			},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeFileArgs(config.BranchMCP, prior, prefix)
			},
			Examples: []string{"/mcp", "/mcp list", "/mcp add", "/mcp probe", "/mcp --scope project add docs --url https://mcp.example/v1"},
			Handler:  func(s *session, args []string) string { return s.handleFileCommand(config.BranchMCP, args) },
		},
		{
			Name: "/permissions", Category: "Models/settings", Short: "edit permissions.yaml",
			Description: "Edit permissions.yaml: bare /permissions opens the interactive tree; /permissions <path> prints a value, /permissions <path> <value> sets it, /permissions unset <path> resets it; operations: list, allow, deny, revoke, reset, read-all, all, mode. The project .we/permissions.yaml is a read-only narrowing policy: commands never write it and grants go to the user permissions.yaml keyed by workspace.",
			Usage:       "/permissions [<path> [<value>]|unset <path>|<operations>]",
			Args: []commandArgHint{
				{Name: "path|operation", Description: "option path, unset, or an operation (TAB completes)", Values: func(s *session, prior []string) []completionItem {
					return s.completeFileArgs(config.BranchPermissions, prior, "")
				}},
				{Name: "value", Description: "new value (TAB cycles the allowed values)"},
			},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeFileArgs(config.BranchPermissions, prior, prefix)
			},
			Examples: []string{"/permissions", "/permissions list", "/permissions mode", "/permissions allow"},
			Handler:  func(s *session, args []string) string { return s.handleFileCommand(config.BranchPermissions, args) },
		},
		{
			Name: "/trust", Category: "Models/settings", Short: "edit trust.yaml",
			Description: "Edit trust.yaml: bare /trust opens the interactive tree; /trust <path> prints a decision, /trust <path> <value> sets it, /trust unset <path> resets it; operations: status, allow, deny, reset, list.",
			Usage:       "/trust [<path> [<value>]|unset <path>|<operations>]",
			Args: []commandArgHint{
				{Name: "path|operation", Description: "option path, unset, or an operation (TAB completes)", Values: func(s *session, prior []string) []completionItem {
					return s.completeFileArgs(config.BranchTrust, prior, "")
				}},
				{Name: "value", Description: "new value (TAB cycles the allowed values)"},
			},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeFileArgs(config.BranchTrust, prior, prefix)
			},
			Examples: []string{"/trust", "/trust status", "/trust allow", "/trust list"},
			Handler:  func(s *session, args []string) string { return s.handleFileCommand(config.BranchTrust, args) },
		},
		{
			Name: "/auth", Category: "Models/settings", Short: "edit auth.yaml",
			Description: "Edit auth.yaml: bare /auth opens the interactive tree; /auth <path> prints a credential status (values stay hidden), /auth <path> <value> sets it hidden, /auth unset <path> resets it; operations: status, set, login, logout, check, print-api-key, print-bearer-token.",
			Usage:       "/auth [<path> [<value>]|unset <path>|<operations>]",
			Args: []commandArgHint{
				{Name: "path|operation", Description: "option path, unset, or an operation (TAB completes)", Values: func(s *session, prior []string) []completionItem {
					return s.completeFileArgs(config.BranchAuth, prior, "")
				}},
				{Name: "value", Description: "new value (TAB cycles the allowed values)"},
			},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeFileArgs(config.BranchAuth, prior, prefix)
			},
			Examples: []string{"/auth", "/auth status", "/auth login", "/auth set"},
			Handler:  func(s *session, args []string) string { return s.handleFileCommand(config.BranchAuth, args) },
		},
		{
			Name: "/redaction", Category: "Models/settings", Short: "redaction policy",
			Description: "Redaction policy (redaction.yaml): bare /redaction opens the workspace policy tree; /redaction projects.<workspace>.policy prints a stored workspace policy, <path> <value> sets it (ask|mask|send), unset <path> resets it; operations: status, policy, reset, preview, templates (print embedded YAML; templates write [force] creates the settings-directory file). Grammar: /redaction policy [<ask|mask|send> [session|project|global]]; bare policy prints the effective policy, a value without a scope opens the scope picker, verbs show/set are rejected with a hint. Settings live in config.yaml as redaction.* (reachable with /config redaction.policy etc.).",
			Usage:       "/redaction [<path> [<value>]|unset <path>|<operations>]",
			Args: []commandArgHint{
				{Name: "path|operation", Description: "option path, unset, or an operation (TAB completes)", Values: func(s *session, prior []string) []completionItem {
					return s.completeRedactionArgs(prior)
				}},
				{Name: "value", Description: "new value (TAB cycles the allowed values)"},
			},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeRedactionArgs(prior)
			},
			Examples: []string{"/redaction", "/redaction status", "/redaction projects.<workspace>.policy", "/redaction policy", "/redaction preview", "/redaction templates", "/redaction templates write"},
			Handler:  func(s *session, args []string) string { return s.handleFileCommand(config.BranchRedaction, args) },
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
			Name: "/priv-guard", Category: "Privacy", Short: "show or toggle the shell privilege guard",
			Description: "Show or toggle the built-in shell privilege guard for this process. Without arguments or with status it only reports the state; on restores the guard; off disables it until restored or the process exits with a warning. Tool approvals and OS restrictions still apply.",
			Usage:       "/priv-guard [on|off|status]",
			Args: []commandArgHint{{Name: "on|off|status", Description: "toggle or report the shell privilege guard", Values: func(s *session, _ []string) []completionItem {
				return []completionItem{commandItem("on", "restore the shell privilege guard"), commandItem("off", "disable the guard for this process"), commandItem("status", "show the current state")}
			}}},
			Examples: []string{"/priv-guard", "/priv-guard status", "/priv-guard off", "/priv-guard on"},
			Handler:  func(s *session, args []string) string { return s.handlePrivGuard(args) },
		},
		{
			Name: "/web", Category: "Web", Short: "enable/disable built-in web tools",
			Description: "Enable or disable the built-in web_search and web_fetch tools for this session. They are off by default and are not exposed to the model until enabled; network requests still require permissions/approval. Without arguments or with status it only reports the state.",
			Usage:       "/web [on|off|status]",
			Args: []commandArgHint{{Name: "on|off|status", Description: "toggle or report web_search and web_fetch", Values: func(s *session, _ []string) []completionItem {
				return []completionItem{commandItem("on", "enable web_search and web_fetch"), commandItem("off", "disable web tools"), commandItem("status", "show the current state")}
			}}},
			Examples: []string{"/web status", "/web on", "/web off"},
			Handler:  func(s *session, args []string) string { return s.handleWebCommand(args) },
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
			Description: "Open the searchable session picker (re:/\"phrase\", Tab scope current/all, Ctrl+P path, Ctrl+S sort, Ctrl+N named, Ctrl+R rename, Ctrl+D delete with confirmation) or resume a saved session by ID; rename/delete also via /resume rename <id> <name> and /resume delete <id> --yes.",
			Usage:       "/resume [id|query|rename <id> <name>|delete <id> --yes]",
			Args: []commandArgHint{{Name: "id", Description: "saved session ID or filter", Values: func(s *session, _ []string) []completionItem {
				return sessionValues(s)
			}}},
			Examples: []string{"/resume", "/resume re:^2026", "/resume \"refactor\"", "/resume rename <id> New name", "/resume delete <id> --yes"},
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
			Description: "Save and export the current session as JSONL (or self-contained HTML with --html or a .html/.htm path; HTML opens in a browser and can be re-imported).",
			Usage:       "/export [--html] [path]",
			Args:        []commandArgHint{{Name: "path", Description: "output file path (--html selects HTML)"}},
			Complete: func(s *session, _ []string, prefix string) []completionItem {
				return s.completePathArg(prefix)
			},
			Examples: []string{"/export", "/export out.jsonl", "/export out.html", "/export --html out.data"},
			Handler:  func(s *session, args []string) string { return s.handleExport(args) },
		},
		{
			Name: "/import", Category: "Sessions", Short: "import a JSONL/HTML session",
			Description: "Import a JSONL or HTML session file into the session store and switch to it (format is auto-detected; --html forces HTML).",
			Usage:       "/import [--html] <path>",
			Args:        []commandArgHint{{Name: "path", Description: "session JSONL or HTML path (--html forces HTML)"}},
			Complete: func(s *session, _ []string, prefix string) []completionItem {
				return s.completePathArg(prefix)
			},
			Examples: []string{"/import session.jsonl", "/import session.html", "/import --html session.data"},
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
			Description: "Open the interactive session history picker (or print it in non-interactive mode); selecting a message forks the session from that prefix. Keys: Shift+L label, Shift+T label time, Ctrl+Left/Right fold/unfold, Ctrl+D/T/U/L/A/O filter (default/noTools/userOnly/labeledOnly/all/cycle), typing searches; filters: default, all, user, assistant, noTools, labeledOnly, tools, cycle.",
			Usage:       "/tree [filter]",
			Args: []commandArgHint{{Name: "filter", Description: "default|all|user|assistant|noTools|labeledOnly|tools|cycle", Values: func(s *session, _ []string) []completionItem {
				var out []completionItem
				for _, f := range []string{"default", "all", "user", "assistant", "noTools", "labeledOnly", "tools", "cycle"} {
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
			Name: "/copy", Category: "Context", Short: "copy last assistant message",
			Description: "Copy the last assistant response to the clipboard (native utility, or OSC 52 in raw mode).",
			Usage:       "/copy", Examples: []string{"/copy"},
			Handler: func(s *session, _ []string) string { return s.handleCopy() },
		},
		{
			Name: "/clr", Category: "Context", Short: "clear the visible transcript",
			Description: "Clear the main transcript display without starting a new session or changing model context. Run when idle. In regular mode terminal scrollback is preserved; without a TTY past output cannot be erased.",
			Usage:       "/clr", Examples: []string{"/clr"},
			Handler: func(s *session, args []string) string {
				if len(args) != 0 {
					return "usage: /clr"
				}
				if s.busy {
					return "error: clr: session is busy; wait for the current turn to finish"
				}
				s.clearTranscriptView()
				return ""
			},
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
			Name: "/handbook", Category: "General", Short: "read the embedded handbook in a pager",
			Description: "Open the embedded bilingual we handbook in a modal read-only pager over the transcript area: compact topics, generated reference, terms glossary and full manuals. less-style search and navigation: / and Enter search, n/N next/previous match, ? reverse search, j/k and arrows, Space/f/b and PageUp/PageDown, g/G first/last, q/Esc close. The transcript and session are unchanged and nothing is sent to the model. full/export are available in the CLI (we handbook).",
			Usage:       "/handbook [topic | search <query> | manual|extensions|faq|features|readme|roadmap|man [section]]",
			Args: []commandArgHint{{Name: "topic", Description: "topic id, search <query>, or a document (manual [section], extensions, faq, features, readme, roadmap, man [page])", Values: func(s *session, _ []string) []completionItem {
				return s.completeHandbookArg(nil, "")
			}}},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeHandbookArg(prior, prefix)
			},
			Examples: []string{"/handbook", "/handbook redaction", "/handbook search proxy", "/handbook manual Providers"},
			Handler:  func(s *session, args []string) string { return s.handleHandbookCommand(args) },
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
			Name: "/idx", Category: "General", Short: "workspace index through index providers",
			Description: "Run the workspace index through the extension index provider facade with the same subcommands as we idx: build, check, stats, search, sym, refs, file, map, docs and export. Output is printed in the transcript without a model call or approval. Flags: --root DIR, --json, --limit N (default 200, max 500), --language LANG, --provider ID, --path FILE; build --maps also regenerates the static index maps. Without an installed or enabled index provider the command prints the explicit no-provider diagnostic error and no scan or cache access happens. The stdio MCP bridge is CLI-only: /idx mcp is rejected, run `we idx mcp` instead. Use /help /idx for details.",
			Usage:       "/idx <build|check|stats|search|sym|refs|file|map|docs|export> [args]",
			Args: []commandArgHint{
				{Name: "subcommand", Description: "build, check, stats, search, sym, refs, file, map, docs, or export"},
				{Name: "args", Description: "query or path and flags (--root, --json, --limit N, --language, --provider, --path; --maps after build)"},
			},
			Examples: []string{"/idx stats", "/idx check", "/idx sym ParseIndex", "/idx build --maps", `/idx search "index provider" --language go`},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				if len(prior) == 0 {
					out := make([]completionItem, 0, len(indexSubcommands))
					for _, sub := range indexSubcommands {
						out = append(out, commandItem(sub, indexSubcommandHints[sub]))
					}
					return out
				}
				items := []completionItem{
					commandItem("--root", "workspace root directory"),
					commandItem("--json", "print JSON"),
					commandItem("--limit", "maximum number of hits (max 500)"),
					commandItem("--language", "restrict to providers declaring this language"),
					commandItem("--provider", "restrict to one provider id"),
					commandItem("--path", "restrict to providers owning this path extension"),
				}
				if prior[0] == "build" {
					items = append(items, commandItem("--maps", "regenerate static index maps"))
				}
				return items
			},
			Handler: func(s *session, args []string) string { return s.handleIndexCommand(args) },
		},
		{
			Name: "/init", Category: "General", Short: "create project instructions (AGENTS.md)",
			Description: "Create project instructions (AGENTS.md; CLAUDE.md optionally) from a starter template in the session working directory after y/n confirmation. The TUI host writes the files directly, so agent file tools keep refusing writes to AGENTS.md/CLAUDE.md; existing files are never overwritten. After creation the context is reloaded and the [Context] section lists the new file for subsequent turns (the trust prompt may ask first in an untrusted project). Use CLAUDE.md or --claude to create CLAUDE.md as well.",
			Usage:       "/init [AGENTS.md|CLAUDE.md] [--claude]",
			Args: []commandArgHint{{Name: "file", Description: "instruction file to create: AGENTS.md (default) or CLAUDE.md", Values: func(_ *session, _ []string) []completionItem {
				return []completionItem{
					commandItem("AGENTS.md", "project instructions"),
					commandItem("CLAUDE.md", "Claude project instructions"),
				}
			}}},
			Examples: []string{"/init", "/init --claude", "/init CLAUDE.md"},
			Handler:  func(s *session, args []string) string { return s.handleInit(args) },
		},
		{
			Name: "/cd", Category: "General", Short: "change session working directory",
			Description: "Change the session working directory (project): with a path, switch to that directory; without a path, switch to the home directory. Leading ~ or ~/ expands to home; relative paths resolve against the current session directory; the target must exist and be a directory. Switches workspace config, permissions, trust and redaction for subsequent turns, updates the session cwd, and prints cwd: <absolute>. TAB completes directories only. Rejected while a turn is running.",
			Usage:       "/cd [path]",
			Args:        []commandArgHint{{Name: "path", Description: "directory to switch to (leading tilde expands to home; TAB completes directories)"}},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				if len(prior) > 0 {
					return nil
				}
				return s.completeDirArg(prefix)
			},
			Examples: []string{"/cd", "/cd subdir", "/cd /tmp"},
			Handler:  func(s *session, args []string) string { return s.handleCD(args) },
		},
		{
			Name: "/ls", Category: "General", Short: "list directory contents with ls arguments",
			Description: "Run ls with the given arguments in the session working directory: the same flags and paths as ls (-l, -h, -a, -A, -1, -F, -R, -t, -r, -S, -d, --) are passed as argv without a shell to the system ls from PATH (leading ~/ expands), with a built-in fallback when ls is unavailable. -h/--help go to ls; use /help /ls for we help. Output is a read-only transcript block (max 200 lines); no model call and no approval.",
			Usage:       "/ls [ls-arguments...]",
			Args:        []commandArgHint{{Name: "ls-arguments", Description: "ls flags and paths (for example -l, -h, -a, -1, -R, --)"}},
			Complete: func(s *session, prior []string, prefix string) []completionItem {
				return s.completeLSArgs(prior, prefix)
			},
			Examples: []string{"/ls", "/ls -la", "/ls -lh subdir"},
			Handler:  func(s *session, args []string) string { return s.handleLS(args) },
		},
		{
			Name: "/pwd", Category: "General", Short: "show session working directory",
			Description: "Show the absolute path of the session working directory without LLM or tool calls; arguments are not accepted.",
			Usage:       "/pwd", Examples: []string{"/pwd"},
			Handler: func(s *session, args []string) string { return s.handlePWD(args) },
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
		spec := commandSpec{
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
		}
		if cmd.Complete != nil {
			name, complete := name, cmd.Complete
			spec.Complete = func(s *session, prior []string, prefix string) []completionItem {
				return s.extensionCommandCompletions(name, complete, prior, prefix)
			}
		}
		if len(cmd.Subcommands) != 0 {
			choices := make([]completionItem, 0, len(cmd.Subcommands))
			names := make([]string, 0, len(cmd.Subcommands))
			help := make([]string, 0, len(cmd.Subcommands))
			for _, sub := range cmd.Subcommands {
				choices = append(choices, commandItem(sub.Name, sub.Description))
				names = append(names, sub.Name)
				detail := sub.Name
				if sub.Description != "" {
					detail += " — " + sub.Description
				}
				help = append(help, detail)
			}
			spec.Usage = name + " [" + strings.Join(names, "|") + "] [arguments]"
			spec.Args = []commandArgHint{
				{Name: "subcommand", Description: strings.Join(help, "; "), Values: func(_ *session, _ []string) []completionItem { return choices }},
				{Name: "arguments", Description: "arguments to the selected subcommand"},
			}
		}
		specs = append(specs, spec)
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

func (s *session) lookupCommand(name string) (commandSpec, bool) {
	name = strings.TrimSpace(name)
	if name != "" && !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	for _, spec := range s.commandRegistry() {
		if spec.Name == name {
			return spec, true
		}
	}
	return commandSpec{}, false
}

func isBuiltinCommand(name string) bool {
	for _, spec := range builtinCommandSpecs() {
		if spec.Name == name {
			return true
		}
	}
	return false
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		name, _, hasValue, ok := splitOption(a)
		if ok && !hasValue && (name == "h" || name == "help") {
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

func removedCommandHint(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "/theme", "theme":
		return "use /config theme <name>"
	case "/lang", "lang":
		return "use /config ui.lang <auto|ru|en>"
	case "/mode", "/full-access", "mode", "full-access":
		return "use /config permission-mode <mode>"
	case "/wizard", "/energy", "wizard", "energy":
		return "use /models (providers, models, energy, calibrate)"
	case "/hotkeys", "hotkeys":
		return "use /keys (list/edit/defaults/key capture)"
	case "/perm", "perm":
		return "use /permissions (list/allow/deny/revoke/reset/mode)"
	case "/login", "/logout", "login", "logout":
		return "use /auth (status/set/login/logout/check)"
	case "/setup", "/settings", "setup", "settings":
		return "use /config (config.yaml tree) or the per-file commands /models, /keys, /mcp, /permissions, /trust, /auth, /redaction"
	}
	return ""
}

func (s *session) unknownCommandText(name string) string {
	msg := fmt.Sprintf("error: unknown command %q (try /help)", name)
	if hint := removedCommandHint(name); hint != "" {
		msg += "\n" + hint
	}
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
