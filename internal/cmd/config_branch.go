// File: "config_branch.go"

package cmd

import (
	"context"
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/azorg/we/internal/config"
)

func newConfigService(path string, noComments bool) *config.Service {
	return &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
}

// extractCommonConfigFlags pulls --path and --no-comments out of branch
// arguments so the branch dispatcher can bind the menu source to the right
// service while still forwarding operation flags to domain handlers.
func extractCommonConfigFlags(args []string) (rest []string, path string, noComments bool, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, hasValue, isOption := splitOption(a)
		if isOption {
			switch name {
			case "path":
				if hasValue {
					path = value
					continue
				}
				if i+1 >= len(args) {
					return nil, "", false, errors.New("--path requires a value")
				}
				i++
				path = args[i]
				continue
			case "no-comments":
				if !hasValue {
					noComments = true
					continue
				}
			}
		}
		rest = append(rest, a)
	}
	return rest, path, noComments, nil
}

func appendConfigPathFlag(args []string, path string) []string {
	if strings.TrimSpace(path) == "" {
		return args
	}
	return append(append([]string(nil), args...), "--path="+path)
}

func appendConfigCommonFlags(args []string, path string, noComments bool) []string {
	out := appendConfigPathFlag(args, path)
	if noComments {
		out = append(out, "--no-comments")
	}
	return out
}

func branchUsage(streams IO, branch, usage string) int {
	outWritef(streams.Stderr, "we config %s: usage: %s\n", branch, usage)
	return 2
}

func runConfigBranch(ctx context.Context, streams IO, branch string, args []string) int {
	rest, path, noComments, err := extractCommonConfigFlags(args)
	if err != nil {
		outWritef(streams.Stderr, "we config %s: %v\n", branch, err)
		return 2
	}
	switch branch {
	case config.BranchConfig:
		return runConfigConfigBranch(streams, rest, path, noComments)
	case config.BranchModels:
		return runConfigModelsBranch(ctx, streams, rest, path, noComments)
	case config.BranchKeys:
		return runConfigKeysBranch(streams, rest, path)
	case config.BranchMCP:
		return runConfigMCPBranch(ctx, streams, rest, path, noComments)
	case config.BranchPermissions:
		return runConfigPermissionsBranch(ctx, streams, rest)
	case config.BranchTrust:
		return runConfigTrustBranch(ctx, streams, rest)
	case config.BranchAuth:
		return runConfigAuthBranch(ctx, streams, rest)
	case config.BranchRedaction:
		return runConfigRedactionFileBranch(streams, rest)
	default:
		outWritef(streams.Stderr, "we config: unknown branch %q\n", branch)
		return 2
	}
}

func runConfigConfigBranch(streams IO, args []string, path string, noComments bool) int {
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			return branchUsage(streams, config.BranchConfig, "we config <show|validate|reload|redaction> ...")
		}
		return runConfigTreeInteractive(streams, newConfigService(path, noComments), config.BranchConfig)
	}
	op := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch op {
	case "show":
		return runConfigShow(streams, appendConfigCommonFlags(rest, path, noComments))
	case "validate":
		return runConfigValidate(streams, appendConfigPathFlag(rest, path))
	case "reload":
		return runConfigReload(streams, appendConfigCommonFlags(rest, path, noComments))
	case "redaction":
		return runConfigRedactionBranch(streams, rest)
	default:
		outWritef(streams.Stderr, "we config: unknown operation %q (operations: show, validate, reload, redaction)\n", args[0])
		return 2
	}
}

func runConfigModelsBranch(ctx context.Context, streams IO, args []string, path string, noComments bool) int {
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			return branchUsage(streams, config.BranchModels, "we models <list|add|edit|remove|provider|model|energy|calibrate> ... (interactive wizard on a TTY)")
		}
		return runConfigWizardInteractive(streams, path, noComments, true)
	}
	if strings.HasPrefix(args[0], "-") {
		if args[0] == "--interactive" || args[0] == "-interactive" {
			if len(args) > 1 {
				outWriteln(streams.Stderr, "we models: --interactive cannot be combined with wizard value flags or positional provider/model")
				return 2
			}
			return runConfigWizardInteractive(streams, path, noComments, true)
		}
		outWritef(streams.Stderr, "we models: unknown option %q (operations: list, add, edit, remove, provider, model, energy, calibrate)\n", args[0])
		return 2
	}
	op := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch op {
	case "list":
		return runConfigModelsList(streams, "we models list", appendConfigPathFlag(rest, path))
	case "add", "edit":
		return runConfigModelsSave(streams, "we models "+op, op, appendConfigCommonFlags(rest, path, noComments))
	case "remove":
		return runConfigModelsRemove(streams, rest, path, noComments)
	case "provider":
		return runConfigProvider(streams, appendConfigCommonFlags(rest, path, noComments))
	case "model":
		return runConfigModel(streams, appendConfigCommonFlags(rest, path, noComments))
	case "energy":
		return runModelsEnergy(streams, appendConfigPathFlag(rest, path))
	case "calibrate":
		return runModelsCalibrate(ctx, streams, appendConfigPathFlag(rest, path))
	default:
		outWritef(streams.Stderr, "we models: unknown operation %q (operations: list, add, edit, remove, provider, model, energy, calibrate)\n", args[0])
		return 2
	}
}

func runConfigModelsList(streams IO, cmd string, args []string) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path, provider string
	var asJSON bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.StringVar(&provider, "provider", "", "filter by provider name")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "%s: %v\n", cmd, err)
		return 2
	}
	cfg, err := loadConfigForCLI(path)
	if err != nil {
		return printConfigError(streams, cmd, err)
	}
	query := strings.Join(fs.Args(), " ")
	entries := config.FilterModels(cfg.ListModels(), query)
	entries = filterModelsByProvider(entries, provider)
	if asJSON {
		return writeJSON(streams, entries)
	}
	printModelEntries(streams.Stdout, entries)
	return 0
}

func runConfigModelsRemove(streams IO, args []string, path string, noComments bool) int {
	if len(args) == 0 {
		return branchUsage(streams, "models remove", "we models remove <provider> [model] | --provider NAME [--model ID]")
	}
	if strings.HasPrefix(args[0], "-") {
		return runModelsRemoveAction(streams, "we models remove", args, path, noComments)
	}
	rest := args
	if len(rest) == 1 {
		return runConfigProvider(streams, appendConfigCommonFlags([]string{"remove", rest[0]}, path, noComments))
	}
	if len(rest) == 2 {
		return runConfigModel(streams, appendConfigCommonFlags([]string{"remove", rest[0], rest[1]}, path, noComments))
	}
	return branchUsage(streams, "models remove", "we models remove <provider> [model]")
}

func runModelsRemoveAction(streams IO, cmd string, args []string, path string, noComments bool) int {
	src := config.NewMenuSource(newConfigService(path, noComments))
	out, err := src.RunActionArgs("models:remove", args)
	if err != nil {
		return printConfigError(streams, cmd, err)
	}
	outWriteln(streams.Stdout, out)
	return 0
}

func runConfigKeysBranch(streams IO, args []string, path string) int {
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			return branchUsage(streams, config.BranchKeys, "we keys <list|reset|--defaults|<action> <keys|default|disable>> ... (interactive editor on a TTY)")
		}
		return runConfigKeysInteractive(streams, nil, true)
	}
	first := strings.TrimSpace(args[0])
	switch first {
	case "--defaults", "-defaults", "defaults":
		if len(args) > 1 {
			outWriteln(streams.Stderr, "we keys --defaults takes no arguments")
			return 2
		}
		return runConfigKeysDefaults(streams)
	case "--interactive", "-interactive":
		if len(args) > 1 {
			outWriteln(streams.Stderr, "we keys --interactive takes no arguments")
			return 2
		}
		return runConfigKeysInteractive(streams, nil, false)
	case "list":
		src := config.NewMenuSource(newConfigService(path, false))
		out, err := src.RunActionArgs("keys:list", args[1:])
		if err != nil {
			outWritef(streams.Stderr, "we keys list: %v\n", err)
			return 1
		}
		outWriteln(streams.Stdout, out)
		return 0
	case "reset":
		if len(args) > 1 {
			outWritef(streams.Stderr, "we keys reset: unexpected argument %q\n", args[1])
			return 2
		}
		src := config.NewMenuSource(newConfigService(path, false))
		out, err := src.RunAction("keys:reset")
		if err != nil {
			outWritef(streams.Stderr, "we keys reset: %v\n", err)
			return 1
		}
		outWriteln(streams.Stdout, out)
		return 0
	}
	action := first
	if !config.IsKeyAction(action) {
		outWritef(streams.Stderr, "we keys: unknown operation or keybinding action %q (operations: list, reset; or <action> <keys|default|disable>)\n", action)
		return 2
	}
	if len(args) < 2 {
		outWriteln(streams.Stderr, "we keys: missing keys for action; usage: we keys <action> <keys|default|disable>")
		return 2
	}
	keys, err := config.ParseKeybindingList(action, strings.Join(args[1:], " "))
	if err != nil {
		outWritef(streams.Stderr, "we keys: error: %v\n", err)
		return 1
	}
	kbPath := config.KeybindingsPathForDir(config.DefaultDir())
	kb := config.LoadKeybindings(kbPath)
	kb.Path = kbPath
	kb.Bindings[action] = keys
	if err := kb.Save(); err != nil {
		outWritef(streams.Stderr, "we keys: %v\n", err)
		return 1
	}
	text := "(disabled)"
	if len(keys) > 0 {
		text = strings.Join(keys, ", ")
	}
	outWritef(streams.Stdout, "applied: keybindings %s=%s\n", action, text)
	return 0
}

func runConfigMCPBranch(ctx context.Context, streams IO, args []string, path string, noComments bool) int {
	args, scope, err := extractMCPScopeFlags(args)
	if err != nil {
		outWritef(streams.Stderr, "we mcp: %v\n", err)
		return 2
	}
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			return branchUsage(streams, config.BranchMCP, "we mcp <list|add|remove|edit|enable|disable|expose|probe|call|login|logout> ...")
		}
		return runConfigTreeInteractive(streams, newConfigService(path, noComments), config.BranchMCP)
	}
	op := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch op {
	case "list", "add", "remove", "enable", "disable", "expose", "probe", "call", "login", "logout":
		full := scope.appendTo(appendConfigPathFlag(append([]string{op}, rest...), path))
		return mcpApp{}.Run(ctx, streams, full)
	case "edit":
		// --scope/--project were folded into the target file path (W-REQ-15).
		src := config.NewMenuSource(newConfigService(path, noComments))
		out, err := src.RunActionArgs("mcp:edit", rest)
		if err != nil {
			outWritef(streams.Stderr, "we mcp edit: %v\n", err)
			return 1
		}
		outWriteln(streams.Stdout, out)
		return 0
	default:
		outWritef(streams.Stderr, "we mcp: unknown operation %q (operations: list, add, remove, edit, enable, disable, expose, probe, call, login, logout)\n", args[0])
		return 2
	}
}

func runConfigPermissionsBranch(ctx context.Context, streams IO, args []string) int {
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			return branchUsage(streams, config.BranchPermissions, "we permissions <list|allow|deny|revoke|reset|read-all|all|mode> ...")
		}
		return runConfigTreeInteractive(streams, newConfigService("", false), config.BranchPermissions)
	}
	op := strings.ToLower(strings.TrimSpace(args[0]))
	switch op {
	case "list", "allow", "deny", "revoke", "reset", "read-all", "all", "mode":
		return permissionsApp{}.Run(ctx, streams, append([]string{op}, args[1:]...))
	case "help":
		printHelp(streams.Stdout, "config permissions", "full")
		return 0
	default:
		outWritef(streams.Stderr, "we permissions: unknown operation %q (operations: list, allow, deny, revoke, reset, read-all, all, mode)\n", args[0])
		return 2
	}
}

func runConfigTrustBranch(ctx context.Context, streams IO, args []string) int {
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			return branchUsage(streams, config.BranchTrust, "we trust <status|allow|deny|reset|list> [workspace] [--json]")
		}
		return runConfigTreeInteractive(streams, newConfigService("", false), config.BranchTrust)
	}
	op := strings.ToLower(strings.TrimSpace(args[0]))
	switch op {
	case "status", "allow", "deny", "reset", "list":
		return trustApp{}.Run(ctx, streams, append([]string{op}, args[1:]...))
	case "help":
		printHelp(streams.Stdout, "config trust", "full")
		return 0
	default:
		outWritef(streams.Stderr, "we trust: unknown operation %q (operations: status, allow, deny, reset, list)\n", args[0])
		return 2
	}
}

func runConfigAuthBranch(ctx context.Context, streams IO, args []string) int {
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			return branchUsage(streams, config.BranchAuth, "we auth <status|set|login|logout|check|print-api-key|print-bearer-token> --provider NAME ...")
		}
		return runConfigTreeInteractive(streams, newConfigService("", false), config.BranchAuth)
	}
	op := strings.ToLower(strings.TrimSpace(args[0]))
	switch op {
	case "status", "set", "login", "logout", "check", "print-api-key", "print-bearer-token":
		return authApp{}.Run(ctx, streams, append([]string{op}, args[1:]...))
	case "help":
		printHelp(streams.Stdout, "config auth", "full")
		return 0
	default:
		outWritef(streams.Stderr, "we auth: unknown operation %q (operations: status, set, login, logout, check, print-api-key, print-bearer-token)\n", args[0])
		return 2
	}
}

// EOF: "config_branch.go"
