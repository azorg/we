// File: "permissions.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/policy"
)

// permissionsApp implements the unified `we config permissions` command family.
type permissionsApp struct{}

// Name implements App.
func (permissionsApp) Name() string { return "perm" }

// Description implements App.
func (permissionsApp) Description() string {
	return "view and manage permission rules (list/allow/deny/revoke/reset/mode/read-all/all)"
}

func permissionsService(project string) (*perm.Service, error) {
	if strings.TrimSpace(project) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		project = wd
	}
	return perm.NewService(perm.DefaultDir(), project)
}

func parseScopeFlag(value string, allowEmpty bool) (perm.Scope, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		if allowEmpty {
			return "", nil
		}
		return perm.Project, nil
	}
	if strings.EqualFold(value, "all") {
		if allowEmpty {
			return "", nil
		}
		return "", fmt.Errorf("invalid scope %q (once|session|project|user)", value)
	}
	return perm.ParseScope(value)
}

// Run implements App.
func (permissionsApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "config permissions", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we config permissions <help|list|allow|deny|revoke|reset|mode|read-all|all> [options]")
		return 2
	}
	sub := args[0]
	switch sub {
	case "help":
		printHelp(streams.Stdout, "config permissions", "full")
		return 0
	case "list":
		return runPermissionsList(streams, args[1:])
	case "allow", "deny":
		return runPermissionsGrant(streams, sub, args[1:])
	case "read-all", "all":
		return runPermissionsDirective(streams, sub, args[1:])
	case "revoke":
		return runPermissionsRevoke(streams, args[1:])
	case "reset":
		return runPermissionsReset(streams, args[1:])
	case "mode":
		return runPermissionsMode(streams, args[1:])
	default:
		fmt.Fprintf(streams.Stderr, "we config permissions: unknown subcommand %q\n", sub)
		return 2
	}
}

func runPermissionsList(streams IO, args []string) int {
	fs := flag.NewFlagSet("permissions list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scopeFilter string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path (default: current directory)")
	fs.StringVar(&scopeFilter, "scope", "", "filter by scope: session, project, user")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions list: %v\n", err)
		return 2
	}
	svc, err := permissionsService(project)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions list: %v\n", err)
		return 1
	}
	entries, err := svc.List()
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions list: %v\n", err)
		return 1
	}
	if strings.TrimSpace(scopeFilter) != "" {
		want, err := perm.ParseScope(scopeFilter)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config permissions list: %v\n", err)
			return 2
		}
		filtered := entries[:0]
		for _, e := range entries {
			if e.Scope == want {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}
	mode := string(perm.ModeChat)
	if cfg, err := config.Load(""); err == nil {
		mode = cfg.PermissionMode
	}
	if mp, perr := policy.Load(); perr == nil && mp != nil {
		for _, tool := range mp.DenyTools {
			entries = append(entries, perm.ListEntry{Rule: perm.Rule{Tool: tool, Resource: "*", Effect: perm.Deny, Scope: perm.Scope("managed"), Source: "managed", Created: mp.Source}})
		}
		for _, rule := range mp.DenyResources {
			entries = append(entries, perm.ListEntry{Rule: perm.Rule{Tool: rule.Tool, Resource: rule.Resource, Effect: perm.Deny, Scope: perm.Scope("managed"), Source: "managed", Created: mp.Source}})
		}
	}
	payload := struct {
		Workspace string           `json:"workspace"`
		Mode      string           `json:"mode"`
		Rules     []perm.ListEntry `json:"rules"`
	}{Workspace: svc.Workspace, Mode: mode, Rules: entries}
	if asJSON {
		return writeJSON(streams, payload)
	}
	fmt.Fprintf(streams.Stdout, "workspace: %s\n", svc.Workspace)
	fmt.Fprintf(streams.Stdout, "mode: %s\n", mode)
	if len(entries) == 0 {
		fmt.Fprintln(streams.Stdout, "rules: none")
		return 0
	}
	fmt.Fprintln(streams.Stdout, "rules:")
	for _, e := range entries {
		fmt.Fprintf(streams.Stdout, "  [%s] %s %s %q id=%s\n", e.Source, e.Effect, e.Tool, e.Resource, e.ID)
	}
	return 0
}

func runPermissionsGrant(streams IO, effect string, args []string) int {
	fs := flag.NewFlagSet("permissions "+effect, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, resource, scope string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path (default: current directory)")
	fs.StringVar(&resource, "resource", "", "resource pattern (command, path, host; default *)")
	fs.StringVar(&scope, "scope", "project", "rule scope: session, project, user")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: %v\n", effect, err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: tool name is required\n", effect)
		return 2
	}
	tool := rest[0]
	if resource == "" && len(rest) > 1 {
		resource = rest[1]
	}
	parsedScope, err := parseScopeFlag(scope, false)
	if err != nil || parsedScope == perm.Once {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: --scope must be session, project, or user\n", effect)
		return 2
	}
	svc, err := permissionsService(project)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: %v\n", effect, err)
		return 1
	}
	ruleEffect := perm.Allow
	if effect == "deny" {
		ruleEffect = perm.Deny
	}
	if _, ok := perm.ParseDirective(tool); ok {
		rules, derr := svc.GrantDirective(parsedScope, tool, resource, ruleEffect)
		if derr != nil {
			fmt.Fprintf(streams.Stderr, "we config permissions %s: %v\n", effect, derr)
			return 1
		}
		recordAuditEvent("permission", effect, "permission_grant", "info")
		if asJSON {
			return writeJSON(streams, rules)
		}
		for _, rule := range rules {
			fmt.Fprintf(streams.Stdout, "rule added: [%s] %s %s %q id=%s\n", rule.Scope, rule.Effect, rule.Tool, rule.Resource, rule.ID)
		}
		return 0
	}
	rule, err := svc.Grant(parsedScope, tool, resource, ruleEffect)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: %v\n", effect, err)
		return 1
	}
	recordAuditEvent("permission", effect, "permission_grant", "info")
	if asJSON {
		return writeJSON(streams, rule)
	}
	fmt.Fprintf(streams.Stdout, "rule added: [%s] %s %s %q id=%s\n", rule.Scope, rule.Effect, rule.Tool, rule.Resource, rule.ID)
	return 0
}

// runPermissionsDirective grants a permission directive (read-all or all)
// with allow effect in the selected scope.
func runPermissionsDirective(streams IO, directive string, args []string) int {
	fs := flag.NewFlagSet("permissions "+directive, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, resource, scope string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path (default: current directory)")
	fs.StringVar(&resource, "resource", "", "resource pattern (default **)")
	fs.StringVar(&scope, "scope", "project", "rule scope: session, project, user")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: %v\n", directive, err)
		return 2
	}
	if rest := fs.Args(); len(rest) > 0 && resource == "" {
		resource = rest[0]
	}
	parsedScope, err := parseScopeFlag(scope, false)
	if err != nil || parsedScope == perm.Once {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: --scope must be session, project, or user\n", directive)
		return 2
	}
	svc, err := permissionsService(project)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: %v\n", directive, err)
		return 1
	}
	rules, err := svc.GrantDirective(parsedScope, directive, resource, perm.Allow)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions %s: %v\n", directive, err)
		return 1
	}
	recordAuditEvent("permission", "allow", "permission_grant", "info")
	if asJSON {
		return writeJSON(streams, rules)
	}
	for _, rule := range rules {
		fmt.Fprintf(streams.Stdout, "rule added: [%s] %s %s %q id=%s\n", rule.Scope, rule.Effect, rule.Tool, rule.Resource, rule.ID)
	}
	return 0
}

func runPermissionsRevoke(streams IO, args []string) int {
	fs := flag.NewFlagSet("permissions revoke", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scope, id, tool, resource string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path (default: current directory)")
	fs.StringVar(&scope, "scope", "", "scope filter: session, project, user, all (default: all)")
	fs.StringVar(&id, "id", "", "rule id to revoke")
	fs.StringVar(&tool, "tool", "", "tool/action name to revoke")
	fs.StringVar(&resource, "resource", "", "resource pattern to match when revoking by tool")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions revoke: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if id == "" && tool == "" && len(rest) > 0 {
		target := rest[0]
		rest = rest[1:]
		if resource == "" && len(rest) > 0 {
			resource = rest[0]
		}
		// A positional target may be a rule id or a tool name.
		tool = target
		if svc, err := permissionsService(project); err == nil {
			if entries, err := svc.List(); err == nil {
				for _, e := range entries {
					if e.ID == target {
						id = target
						tool = ""
						break
					}
				}
			}
		}
	}
	if id == "" && tool == "" {
		fmt.Fprintln(streams.Stderr, "we config permissions revoke: rule id or tool name is required")
		return 2
	}
	parsedScope, err := parseScopeFlag(scope, true)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions revoke: %v\n", err)
		return 2
	}
	svc, err := permissionsService(project)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions revoke: %v\n", err)
		return 1
	}
	var removed int
	if id == "" {
		if _, ok := perm.ParseDirective(tool); ok {
			removed, err = svc.RevokeDirective(parsedScope, tool, resource)
		} else {
			removed, err = svc.Revoke(parsedScope, id, tool, resource)
		}
	} else {
		removed, err = svc.Revoke(parsedScope, id, tool, resource)
	}
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions revoke: %v\n", err)
		return 1
	}
	recordAuditEvent("permission", "revoke", "permission_revoke", "info")
	if asJSON {
		return writeJSON(streams, map[string]any{"removed": removed})
	}
	fmt.Fprintf(streams.Stdout, "rules removed: %d\n", removed)
	return 0
}

func runPermissionsReset(streams IO, args []string) int {
	fs := flag.NewFlagSet("permissions reset", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scope string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path (default: current directory)")
	fs.StringVar(&scope, "scope", "project", "scope to reset: session, project, user, all")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions reset: %v\n", err)
		return 2
	}
	parsedScope, err := parseScopeFlag(scope, true)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions reset: %v\n", err)
		return 2
	}
	svc, err := permissionsService(project)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions reset: %v\n", err)
		return 1
	}
	removed, err := svc.Reset(parsedScope)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions reset: %v\n", err)
		return 1
	}
	recordAuditEvent("permission", "reset", "permission_reset", "info")
	if asJSON {
		return writeJSON(streams, map[string]any{"removed": removed})
	}
	fmt.Fprintf(streams.Stdout, "rules reset: %d\n", removed)
	return 0
}

func runPermissionsMode(streams IO, args []string) int {
	fs := flag.NewFlagSet("permissions mode", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions mode: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		mode := string(perm.ModeChat)
		if cfg, err := config.Load(""); err == nil {
			mode = cfg.PermissionMode
		}
		if asJSON {
			return writeJSON(streams, map[string]string{"permission-mode": mode})
		}
		fmt.Fprintf(streams.Stdout, "permission-mode: %s\n", mode)
		return 0
	}
	mode, err := perm.ParseMode(rest[0])
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions mode: %v\n", err)
		return 2
	}
	canonical := string(mode)
	if managed, err := policy.Load(); err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions mode: %v\n", err)
		return 1
	} else if managed != nil {
		if capped := managed.CapMode(canonical); capped != canonical {
			fmt.Fprintf(streams.Stderr, "we config permissions mode: managed policy caps permission mode to %s\n", capped)
			return 1
		}
	}
	svc := &config.Service{Dir: config.DefaultDir()}
	if _, err := svc.Update(func(cfg *config.Config) error {
		cfg.PermissionMode = canonical
		return nil
	}); err != nil {
		fmt.Fprintf(streams.Stderr, "we config permissions mode: %v\n", err)
		return 1
	}
	recordAuditEvent("permission", "mode", "permission_mode", "info")
	if asJSON {
		return writeJSON(streams, map[string]string{"permission-mode": canonical})
	}
	fmt.Fprintf(streams.Stdout, "permission-mode: %s\n", canonical)
	return 0
}

// EOF: "permissions.go"
