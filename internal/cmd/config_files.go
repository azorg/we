// File: "config_files.go"

package cmd

import (
	"context"
	"fmt"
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
	{name: "redaction", branch: "", desc: "manage redaction policy",
		ops: []string{"status", "policy", "reset", "preview"}},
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
		fmt.Fprintf(streams.Stderr, "we %s: %v\n", a.spec.name, err)
		return 2
	}
	if len(rest) == 0 {
		if !streamIsTerminal(streams) {
			fmt.Fprintf(streams.Stderr, "we %s: interactive menu requires a TTY; use: we %s <path> [<value>], we %s unset <path> or we %s <%s> ...\n",
				a.spec.name, a.spec.name, a.spec.name, a.spec.name, strings.Join(a.spec.ops, "|"))
			return 2
		}
		return a.runBranch(ctx, streams, nil, path, noComments)
	}
	first := strings.ToLower(strings.TrimSpace(rest[0]))
	if first == "unset" && !a.isOperation(first) {
		return a.unset(streams, rest[1:], path, noComments)
	}
	if a.isOperation(first) || strings.HasPrefix(first, "-") {
		return a.runBranch(ctx, streams, rest, path, noComments)
	}
	if first == "get" || first == "set" {
		fmt.Fprintf(streams.Stderr, "we %s %s: the %s verb is not supported; use: we %s <path> [<value>] (reset: we %s unset <path>)\n",
			a.spec.name, first, first, a.spec.name, a.spec.name)
		return 2
	}
	if a.spec.branch == "" {
		fmt.Fprintf(streams.Stderr, "we %s: unknown operation %q (operations: %s)\n", a.spec.name, rest[0], strings.Join(a.spec.ops, ", "))
		return 2
	}
	return a.value(ctx, streams, rest, path, noComments)
}

// runBranch forwards to the branch implementation (operations and the
// interactive tree, which the branch dispatcher already implements).
func (a fileCommandApp) runBranch(ctx context.Context, streams IO, rest []string, path string, noComments bool) int {
	if ctx == nil {
		ctx = context.Background()
	}
	if a.spec.branch == "" {
		return runConfigRedactionBranch(streams, rest)
	}
	if len(rest) == 0 {
		return runConfigBranch(ctx, streams, a.spec.branch, appendConfigCommonFlags(nil, path, noComments))
	}
	return runConfigBranch(ctx, streams, a.spec.branch, appendConfigCommonFlags(rest, path, noComments))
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
	if a.spec.branch == "" {
		return "", fmt.Errorf("%s has no configuration tree; use: we %s <%s> ...", a.spec.name, a.spec.name, strings.Join(a.spec.ops, "|"))
	}
	return a.spec.branch + ":" + token, nil
}

// value implements the path form: read without a value, set with one.
func (a fileCommandApp) value(_ context.Context, streams IO, rest []string, path string, noComments bool) int {
	canonical, err := a.canonicalPath(rest[0])
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we %s: %v\n", a.spec.name, err)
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
		fmt.Fprintf(streams.Stderr, "we %s unset: path is required (for example: we %s unset <path>)\n", a.spec.name, a.spec.name)
		return 2
	}
	if len(args) > 1 {
		fmt.Fprintf(streams.Stderr, "we %s unset: unexpected argument %q\n", a.spec.name, args[1])
		return 2
	}
	canonical, err := a.canonicalPath(args[0])
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we %s unset: %v\n", a.spec.name, err)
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

// fileCommandApplets returns the top-level per-file command applets.
func fileCommandApplets() map[string]App {
	out := map[string]App{}
	for _, spec := range fileCommandSpecs {
		out[spec.name] = fileCommandApp{spec: spec}
	}
	return out
}

// EOF: "config_files.go"
