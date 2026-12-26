// File: "config_files.go"

package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
)

// fileCommandSpec describes one top-level per-file configuration command
// (ADR-0034): the command name, the branch of its state file and the
// operations that are not leaf paths.
type fileCommandSpec struct {
	name   string
	branch string
	desc   string
	ops    []string

	// retiredHints maps removed spellings to the canonical hint shown instead
	// of executing them (D-99, D-130 §5.2).
	retiredHints map[string]string
}

// fileCommandSpecs lists the eight top-level commands, one per state file.
var fileCommandSpecs = []fileCommandSpec{
	{name: "models", branch: config.BranchModels, desc: "manage models.yaml (providers, models, energy, calibrate)",
		ops: []string{"list", "add", "edit", "remove", "provider", "model", "energy", "calibrate"}},
	{name: "keys", branch: config.BranchKeys, desc: "manage keybindings.yaml (hot keys)",
		ops: []string{"list", "reset", "--defaults", "defaults", "--interactive"}},
	{name: "mcp", branch: config.BranchMCP, desc: "manage mcp.yaml (MCP servers)",
		ops: []string{"list", "add", "remove", "edit", "enable", "disable", "expose", "probe", "call", "login", "logout"}},
	{name: "permissions", branch: config.BranchPermissions, desc: "manage permissions.yaml (permission rules)",
		ops: []string{"list", "allow", "deny", "revoke", "reset", "read-all", "all", "mode"}},
	{name: "trust", branch: config.BranchTrust, desc: "manage trust.yaml (project trust)",
		ops: []string{"status", "allow", "deny", "reset", "list"}},
	{name: "auth", branch: config.BranchAuth, desc: "manage auth.yaml (provider credentials)",
		ops: []string{"status", "set", "login", "logout", "check", "print-api-key", "print-bearer-token"}},
	{name: "redaction", branch: config.BranchRedaction, desc: "manage redaction.yaml (workspace-scope policy)",
		ops: []string{"status", "policy", "reset", "preview", "templates"},
		// redaction markers/style moved to the config command (D-130 §5.2).
		retiredHints: map[string]string{
			"markers": "we config redaction.markers.* (for example we config redaction.markers.prefix)",
			"style":   "we config redaction.style",
		}},
}

// mcpScopeFlags holds the --scope and --project addressing options of the
// mcp command (W-REQ-15).
type mcpScopeFlags struct {
	scope   string
	project string
}

// extractMCPScopeFlags pulls --scope and --project out of the mcp command
// arguments so the path/edit forms (MenuSource) and the operations (mcp
// applet) address the same file.
func extractMCPScopeFlags(args []string) ([]string, mcpScopeFlags, error) {
	var rest []string
	var flags mcpScopeFlags
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, hasValue, isOption := splitOption(a)
		if isOption {
			switch name {
			case "scope":
				if hasValue {
					flags.scope = value
					continue
				}
				if i+1 >= len(args) {
					return nil, flags, errors.New("--scope requires a value (global|project)")
				}
				i++
				flags.scope = args[i]
				continue
			case "project":
				if hasValue {
					flags.project = value
					continue
				}
				if i+1 >= len(args) {
					return nil, flags, errors.New("--project requires a workspace path")
				}
				i++
				flags.project = args[i]
				continue
			}
		}
		rest = append(rest, a)
	}
	switch strings.ToLower(strings.TrimSpace(flags.scope)) {
	case "", "global", "project":
	default:
		return nil, flags, fmt.Errorf("invalid --scope %q (want global|project)", flags.scope)
	}
	return rest, flags, nil
}

// appendTo forwards the scope options to the mcp applet operations.
func (f mcpScopeFlags) appendTo(args []string) []string {
	if strings.TrimSpace(f.scope) != "" {
		args = append(args, "--scope="+f.scope)
	}
	if strings.TrimSpace(f.project) != "" {
		args = append(args, "--project="+f.project)
	}
	return args
}

// mcpTarget resolves the mcp.yaml file addressed by --scope/--project
// (W-REQ-15); the workspace defaults to the current directory.
func (f mcpScopeFlags) target() string {
	ws := strings.TrimSpace(f.project)
	if ws == "" {
		ws, _ = os.Getwd()
	}
	return config.MCPTargetPath("", "", f.scope, ws)
}

// fileCommandApp implements a top-level per-file configuration command:
//
//	we <cmd>                      interactive tree of the state file (TTY)
//	we <cmd> <path>               print the value
//	we <cmd> <path> <value>       set the value
//	we <cmd> unset <path>         reset the value
//	we <cmd> <operation> [args]   run a command operation
type fileCommandApp struct {
	spec fileCommandSpec
}

// Name implements App.
func (a fileCommandApp) Name() string { return a.spec.name }

// Description implements App.
func (a fileCommandApp) Description() string { return a.spec.desc }

// isOperation reports whether the token names a command operation.
func (a fileCommandApp) isOperation(token string) bool {
	lower := strings.ToLower(strings.TrimSpace(token))
	for _, op := range a.spec.ops {
		if lower == op {
			return true
		}
	}
	return false
}

// Run implements App.
func (a fileCommandApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, a.spec.name, args); handled {
		return code
	}
	rest, path, noComments, err := extractCommonConfigFlags(args)
	if err != nil {
		outWritef(streams.Stderr, "we %s: %v\n", a.spec.name, err)
		return 2
	}
	var scope mcpScopeFlags
	if a.spec.name == "mcp" {
		rest, scope, err = extractMCPScopeFlags(rest)
		if err != nil {
			outWritef(streams.Stderr, "we %s: %v\n", a.spec.name, err)
			return 2
		}
		if strings.TrimSpace(path) == "" && strings.EqualFold(scope.scope, "project") {
			path = scope.target()
		}
	}
	if len(rest) == 0 {
		if !streamIsTerminal(streams) {
			outWritef(streams.Stderr, "we %s: interactive menu requires a TTY; use: we %s <path> [<value>], we %s unset <path> or we %s <%s> ...\n",
				a.spec.name, a.spec.name, a.spec.name, a.spec.name, strings.Join(a.spec.ops, "|"))
			return 2
		}
		return a.runBranch(ctx, streams, nil, path, noComments, scope)
	}
	first := strings.ToLower(strings.TrimSpace(rest[0]))
	if first == "unset" && !a.isOperation(first) {
		return a.unset(streams, rest[1:], path, noComments)
	}
	if a.isOperation(first) || strings.HasPrefix(first, "-") {
		return a.runBranch(ctx, streams, rest, path, noComments, scope)
	}
	if first == "get" || first == "set" {
		outWritef(streams.Stderr, "we %s %s: the %s verb is not supported; use: we %s <path> [<value>] (reset: we %s unset <path>)\n",
			a.spec.name, first, first, a.spec.name, a.spec.name)
		return 2
	}
	if hint, ok := a.spec.retiredHints[first]; ok {
		outWritef(streams.Stderr, "we %s %s: command removed; use: %s\n", a.spec.name, rest[0], hint)
		return 2
	}
	return a.value(ctx, streams, rest, path, noComments)
}

// runBranch forwards to the branch implementation (operations and the
// interactive tree, which the branch dispatcher already implements).
func (a fileCommandApp) runBranch(ctx context.Context, streams IO, rest []string, path string, noComments bool, scope mcpScopeFlags) int {
	if ctx == nil {
		ctx = context.Background()
	}
	args := appendConfigCommonFlags(rest, path, noComments)
	if a.spec.name == "mcp" {
		args = scope.appendTo(args)
	}
	return runConfigBranch(ctx, streams, a.spec.branch, args)
}

// canonicalPath turns a command-relative leaf path into the internal
// branch:path form. The old explicit branch prefix is rejected.
func (a fileCommandApp) canonicalPath(raw string) (string, error) {
	token := menu.NormalizeToken(raw)
	if token == "" {
		return "", fmt.Errorf("path is required (for example: we %s <path>)", a.spec.name)
	}
	if strings.Contains(token, ":") {
		return "", fmt.Errorf("path %q uses the removed <branch>:<path> form; use: we %s %s", token, a.spec.name, token[strings.Index(token, ":")+1:])
	}
	return a.spec.branch + ":" + token, nil
}

// value implements the path form: read without a value, set with one.
func (a fileCommandApp) value(_ context.Context, streams IO, rest []string, path string, noComments bool) int {
	canonical, err := a.canonicalPath(rest[0])
	if err != nil {
		outWritef(streams.Stderr, "we %s: %v\n", a.spec.name, err)
		return 2
	}
	label := "we " + a.spec.name
	if len(rest) == 1 {
		return configGetValue(streams, label, canonical, path)
	}
	return configSetValue(streams, label, canonical, strings.Join(rest[1:], " "), path, noComments)
}

// unset implements `we <cmd> unset <path>`.
func (a fileCommandApp) unset(streams IO, args []string, path string, noComments bool) int {
	if len(args) == 0 {
		outWritef(streams.Stderr, "we %s unset: path is required (for example: we %s unset <path>)\n", a.spec.name, a.spec.name)
		return 2
	}
	if len(args) > 1 {
		outWritef(streams.Stderr, "we %s unset: unexpected argument %q\n", a.spec.name, args[1])
		return 2
	}
	canonical, err := a.canonicalPath(args[0])
	if err != nil {
		outWritef(streams.Stderr, "we %s unset: %v\n", a.spec.name, err)
		return 2
	}
	return configUnsetValue(streams, "we "+a.spec.name+" unset", canonical, path, noComments)
}

// retiredBranchHints maps the removed `we config <branch>` spellings to the
// canonical top-level command (ADR-0034).
var retiredBranchHints = map[string]string{
	"models":      "we models",
	"keys":        "we keys",
	"mcp":         "we mcp",
	"permissions": "we permissions",
	"trust":       "we trust",
	"auth":        "we auth",
	"redaction":   "we redaction",
}

// appletOperations lists the per-file command operations implemented by the
// CLI applets and shared with the TUI (W-REQ-13, D-130 5.5): the TUI tree
// offers them and routes them here so both surfaces behave identically.
var appletOperations = map[string]map[string]bool{
	"models": {"provider": true, "model": true},
	"mcp": {
		"enable": true, "disable": true, "expose": true, "probe": true,
		"call": true, "login": true, "logout": true,
	},
	"permissions": {"mode": true},
	"ext": {
		"config": true, "list": true, "ls": true, "new": true, "lint": true,
		"test": true, "invoke": true, "pack": true, "export": true,
		"install": true, "import": true, "enable": true, "disable": true,
		"uninstall": true, "keygen": true,
	},
}

// runAppletOperation executes one per-file command operation through its CLI
// applet and returns the printed output; a non-zero exit becomes an error.
func runAppletOperation(ctx context.Context, command, op string, args []string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !appletOperations[command][op] {
		return "", fmt.Errorf("%s %s: unsupported operation", command, op)
	}
	var out, errOut bytes.Buffer
	streams := IO{Stdout: &out, Stderr: &errOut}
	full := append([]string{op}, args...)
	var code int
	switch command {
	case "models":
		code = runConfigBranch(ctx, streams, config.BranchModels, full)
	case "mcp":
		code = mcpApp{}.Run(ctx, streams, full)
	case "permissions":
		code = permissionsApp{}.Run(ctx, streams, full)
	case "ext":
		code = extApp{}.Run(ctx, streams, full)
	}
	if code != 0 {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		if msg == "" {
			msg = fmt.Sprintf("%s %s failed (exit %d)", command, op, code)
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(out.String()), nil
}

// fileCommandApplets returns the top-level per-file command applets.
func fileCommandApplets() map[string]App {
	out := map[string]App{}
	for _, spec := range fileCommandSpecs {
		out[spec.name] = fileCommandApp{spec: spec}
	}
	return out
}

// EOF: "config_files.go"
