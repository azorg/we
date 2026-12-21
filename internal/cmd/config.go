// File: "config.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
)

// configApp implements the `we config` command family.
type configApp struct{}

// Name implements App.
func (configApp) Name() string { return "config" }

// Description implements App.
func (configApp) Description() string {
	return "inspect or manage configuration (tree root, get/set/unset, show, validate, branches)"
}

var legacyConfigSubcommands = map[string]string{
	"theme":    "we config set config:theme <value> (or: we config get config:theme)",
	"provider": "we config models provider <add|edit|remove|list> ...",
	"model":    "we config models model <add|edit|remove|list|default> ... (or: we config set models:default-model <ref>)",
	"wizard":   "we config models (or: we config models add ...)",
	"setup":    "we config (interactive tree) or we config set <branch:path> <value>",
}

// Run implements App.
func (configApp) Run(ctx context.Context, streams IO, args []string) int {
	dir := config.DefaultDir()
	if handled, code := handleHierHelp(streams, "config", args); handled {
		return code
	}
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			fmt.Fprintln(streams.Stderr, "we config: interactive tree requires a TTY; use: we config <get|set|unset|show|validate> <branch:path> [value], we config redaction status|preview, or we config <branch> <operation>")
			return 2
		}
		return runConfigTreeInteractive(streams, config.NewService(dir), config.BranchConfig)
	}
	sub := menu.NormalizeToken(args[0])
	if hint, ok := legacyConfigSubcommands[strings.ToLower(sub)]; ok {
		// Compatibility for the former provider/model/wizard spellings when
		// they carry a direct mutation (add/edit or wizard value flags).
		switch strings.ToLower(sub) {
		case "provider", "model":
			if len(args) > 1 && (args[1] == "add" || args[1] == "edit") {
				if strings.ToLower(sub) == "provider" {
					return runConfigProvider(streams, args[1:])
				}
				return runConfigModel(streams, args[1:])
			}
		case "wizard":
			if len(args) > 1 && strings.HasPrefix(args[1], "-") {
				return runConfigModelsSave(streams, "we config wizard", "add", args[1:])
			}
		case "setup":
			if len(args) >= 2 && strings.EqualFold(args[1], "http-proxy") {
				if len(args) == 2 {
					return runConfigGet(streams, []string{"config:http-proxy"})
				}
				return runConfigSet(streams, append([]string{"config:http-proxy"}, args[2:]...))
			}
		}
		fmt.Fprintf(streams.Stderr, "we config %s: command removed; use: %s\n", sub, hint)
		return 2
	}
	switch sub {
	case "get":
		return runConfigGet(streams, args[1:])
	case "set":
		return runConfigSet(streams, args[1:])
	case "unset":
		return runConfigUnset(streams, args[1:])
	case "show":
		return runConfigShow(streams, args[1:])
	case "validate":
		return runConfigValidate(streams, args[1:])
	case "reload":
		return runConfigReload(streams, args[1:])
	case "edit":
		return runConfigEdit(streams, args[1:])
	case "redaction":
		return runConfigRedactionBranch(streams, args[1:])
	case config.BranchConfig:
		fmt.Fprintln(streams.Stderr, "we config config: the config branch is the default; use: we config <show|validate|reload|redaction> ... or we config set config:<path> <value>")
		return 2
	case config.BranchModels, config.BranchKeys,
		config.BranchMCP, config.BranchPermissions, config.BranchTrust, config.BranchAuth:
		if ctx == nil {
			ctx = context.Background()
		}
		return runConfigBranch(ctx, streams, sub, args[1:])
	}
	if suggestion, ok := canonicalPathSuggestion(sub); ok {
		fmt.Fprintf(streams.Stderr, "we config %s: old alias removed; canonical path is %q (use: we config get %s)\n", sub, suggestion, suggestion)
		return 2
	}
	fs := flag.NewFlagSet("config "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path, format string
	var noComments, backup bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.StringVar(&format, "format", "", "format: yaml|json")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	fs.BoolVar(&backup, "backup", false, "keep previous file as <file>.bak (migrate)")
	if err := fs.Parse(args[1:]); err != nil {
		fmt.Fprintf(streams.Stderr, "we config %s: %v\n", sub, err)
		return 2
	}
	switch sub {
	case "path":
		fmt.Fprintln(streams.Stdout, config.DefaultPath(dir))
		return 0
	case "init":
		if path == "" {
			if format == "json" {
				path = filepath.Join(dir, config.ConfigJSONName)
			} else {
				path = filepath.Join(dir, config.ConfigFileName)
			}
		}
		if err := config.Save(path, config.Default(), noComments); err != nil {
			fmt.Fprintf(streams.Stderr, "we config init: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "config written: %s\n", path)
		return 0
	case "migrate":
		if path == "" {
			path = config.DefaultPath(dir)
		}
		if err := config.Migrate(path, backup, noComments); err != nil {
			fmt.Fprintf(streams.Stderr, "we config migrate: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "config updated: %s\n", path)
		return 0
	case "reset":
		removed, err := config.Reset(dir)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config reset: %v\n", err)
			return 1
		}
		if len(removed) == 0 {
			fmt.Fprintln(streams.Stdout, "config reset: no config files")
			return 0
		}
		for _, p := range removed {
			fmt.Fprintf(streams.Stdout, "removed: %s\n", p)
		}
		return 0
	default:
		fmt.Fprintf(streams.Stderr, "we config: unknown command %q (commands: get, set, unset, show, validate, reload, init, path, migrate, edit, reset; branches: config, models, keys, mcp, permissions, trust, auth)\n", sub)
		return 2
	}
}

// configShowTarget renders the effective configuration, a branch summary or a
// single canonical branch:path value.
func runConfigShow(streams IO, args []string) int {
	fs := flag.NewFlagSet("config show", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path, format string
	var noComments bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.StringVar(&format, "format", "", "format: yaml|json")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config show: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) > 1 {
		fmt.Fprintf(streams.Stderr, "we config show: unexpected argument %q\n", rest[1])
		return 2
	}
	if len(rest) == 1 {
		arg := strings.TrimSpace(rest[0])
		norm := menu.NormalizeToken(arg)
		lower := strings.ToLower(norm)
		if isConfigBranchName(lower) || strings.Contains(lower, ":") && isConfigBranchPrefix(lower) {
			return runConfigShowTarget(streams, lower, path, format, noComments)
		}
		if strings.Contains(lower, ":") && path == "" {
			if fileExists(arg) || strings.ContainsAny(arg, `/\`) || hasConfigFileExt(arg) {
				path = arg
			} else {
				return runConfigShowTarget(streams, lower, path, format, noComments)
			}
		} else {
			if path != "" {
				fmt.Fprintf(streams.Stderr, "we config show: unexpected argument %q\n", arg)
				return 2
			}
			path = arg
		}
	}
	return runConfigShowFull(streams, path, format, noComments)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func hasConfigFileExt(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".json")
}

func isConfigBranchName(name string) bool {
	_, ok := config.BranchFiles[name]
	return ok
}

func isConfigBranchPrefix(token string) bool {
	branch, _, ok := strings.Cut(token, ":")
	return ok && isConfigBranchName(strings.ToLower(strings.TrimSpace(branch)))
}

func runConfigShowFull(streams IO, path, format string, noComments bool) int {
	wd, _ := os.Getwd()
	cfg, err := config.LoadWorkspace(path, wd, path == "" && projectTrusted(wd))
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config show: %v\n", err)
		return 1
	}
	f := format
	if f == "" {
		if strings.HasSuffix(strings.ToLower(path), ".json") {
			f = "json"
		} else {
			f = "yaml"
		}
	}
	data, err := config.Render(cfg, f, noComments)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config show: %v\n", err)
		return 1
	}
	for _, warning := range cfg.Warnings {
		fmt.Fprintf(streams.Stderr, "we config show: warning: %s\n", warning)
	}
	_, _ = streams.Stdout.Write(data)
	return 0
}

func runConfigShowTarget(streams IO, token, path, format string, noComments bool) int {
	svc := newConfigService(path, noComments)
	src := config.NewMenuSource(svc)
	if branch, rest, ok := strings.Cut(token, ":"); ok && rest == "" {
		token = branch
	}
	if branch := token; isConfigBranchName(branch) {
		if branch == config.BranchConfig {
			return runConfigShowFull(streams, path, format, noComments)
		}
		op := branch + ":list"
		if branch == config.BranchAuth {
			op = branch + ":status"
		}
		opArgs := []string(nil)
		if strings.EqualFold(format, "json") &&
			(branch == config.BranchModels || branch == config.BranchKeys || branch == config.BranchMCP || branch == config.BranchPermissions || branch == config.BranchTrust || branch == config.BranchAuth) {
			opArgs = []string{"--json"}
		}
		out, err := src.RunActionArgs(op, opArgs)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config show %s: %v\n", branch, err)
			return 1
		}
		fmt.Fprintln(streams.Stdout, out)
		return 0
	}
	canonical, sensitive, err := validateConfigPath(src, token)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config show: %v\n", err)
		return 2
	}
	if sensitive && !isProxyConfigPath(canonical) {
		fmt.Fprintln(streams.Stdout, config.WizardMaskedSecret)
		return 0
	}
	value, err := src.Get(canonical)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config show: %v\n", err)
		return 1
	}
	fmt.Fprintln(streams.Stdout, value)
	return 0
}

// runConfigValidate validates all configuration files or one branch/path.
func runConfigValidate(streams IO, args []string) int {
	fs := flag.NewFlagSet("config validate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	fs.StringVar(&path, "path", "", "config file path")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config validate: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) > 1 {
		fmt.Fprintf(streams.Stderr, "we config validate: unexpected argument %q\n", rest[1])
		return 2
	}
	if len(rest) == 1 {
		arg := strings.TrimSpace(rest[0])
		norm := menu.NormalizeToken(arg)
		lower := strings.ToLower(norm)
		if isConfigBranchName(lower) || isConfigBranchPrefix(lower) || strings.Contains(lower, ":") {
			svc := newConfigService(path, false)
			src := config.NewMenuSource(svc)
			if isConfigBranchName(lower) {
				switch lower {
				case config.BranchConfig, config.BranchModels:
					return validateConfigFiles(streams, path, "we config validate")
				default:
					op := lower + ":list"
					if lower == config.BranchAuth {
						op = lower + ":status"
					}
					if _, err := src.RunAction(op); err != nil {
						fmt.Fprintf(streams.Stderr, "we config validate %s: %v\n", lower, err)
						return 1
					}
					fmt.Fprintf(streams.Stdout, "config: ok (%s)\n", lower)
					return 0
				}
			}
			canonical, _, err := validateConfigPath(src, lower)
			if err != nil {
				fmt.Fprintf(streams.Stderr, "we config validate: %v\n", err)
				return 2
			}
			if _, err := src.Get(canonical); err != nil {
				fmt.Fprintf(streams.Stderr, "we config validate: %v\n", err)
				return 1
			}
			fmt.Fprintf(streams.Stdout, "config: ok (%s)\n", canonical)
			return 0
		}
		if path != "" {
			fmt.Fprintf(streams.Stderr, "we config validate: unexpected argument %q\n", arg)
			return 2
		}
		path = arg
	}
	return validateConfigFiles(streams, path, "we config validate")
}

func validateConfigFiles(streams IO, path, cmd string) int {
	wd, _ := os.Getwd()
	cfg, err := config.LoadWorkspace(path, wd, path == "" && projectTrusted(wd))
	if err != nil {
		fmt.Fprintf(streams.Stderr, "%s: %v\n", cmd, err)
		return 1
	}
	for _, warning := range cfg.Warnings {
		fmt.Fprintf(streams.Stderr, "%s: warning: %s\n", cmd, warning)
	}
	fmt.Fprintln(streams.Stdout, "config: ok")
	return 0
}

func runConfigReload(streams IO, args []string) int {
	fs := flag.NewFlagSet("config reload", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	var noComments bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config reload: %v\n", err)
		return 2
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(streams.Stderr, "we config reload: unexpected argument %q\n", fs.Args()[0])
		return 2
	}
	src := config.NewMenuSource(newConfigService(path, noComments))
	out, err := src.RunAction("config:reload")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config reload: %v\n", err)
		return 1
	}
	fmt.Fprintln(streams.Stdout, out)
	return 0
}

// runConfigEdit opens an existing configuration file in $VISUAL/$EDITOR (or vi)
// and validates it after the editor exits. Invalid files are reported without
// silently rewriting them.
func runConfigEdit(streams IO, args []string) int {
	fs := flag.NewFlagSet("config edit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	fs.StringVar(&path, "path", "", "config file path")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config edit: %v\n", err)
		return 2
	}
	if len(fs.Args()) > 0 {
		if path != "" {
			fmt.Fprintf(streams.Stderr, "we config edit: unexpected argument %q\n", fs.Args()[0])
			return 2
		}
		path = fs.Args()[0]
	}
	if path == "" {
		path = config.DefaultPath(config.DefaultDir())
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintf(streams.Stderr, "we config edit: config file not found: %s (run we config init)\n", path)
			return 1
		}
		fmt.Fprintf(streams.Stderr, "we config edit: %v\n", err)
		return 1
	}
	editor := strings.TrimSpace(os.Getenv("VISUAL"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("EDITOR"))
	}
	if editor == "" {
		editor = "vi"
	}
	parts := strings.Fields(editor)
	if len(parts) == 0 {
		fmt.Fprintln(streams.Stderr, "we config edit: empty editor command")
		return 1
	}
	cmd := exec.Command(parts[0], append(parts[1:], path)...)
	cmd.Stdin = streams.Stdin
	cmd.Stdout = streams.Stdout
	cmd.Stderr = streams.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(streams.Stderr, "we config edit: editor failed: %v\n", err)
		return 1
	}
	if _, err := config.LoadFile(path); err != nil {
		fmt.Fprintf(streams.Stderr, "we config edit: validation failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "config valid: %s\n", path)
	return 0
}

// handleConfigFlags implements top-level zero-config flags compatible with
// cnet/cchat/cterm: --genconf*, --mkconf, --updateconf, --backup,
// --no-comments, --showconf, --reset, --agent-dir.
func handleConfigFlags(streams IO, args []string) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	var (
		action      string
		target      string
		format      string
		agentDir    string
		noComments  bool
		backup      bool
		sawFlag     bool
		unsupported string
	)
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--genconf":
			action, format, target = "genconf", "yaml", ""
			sawFlag = true
		case a == "--genconf-yaml":
			action, format, target = "genconf", "yaml", ""
			sawFlag = true
		case strings.HasPrefix(a, "--genconf-yaml="):
			action, format, target = "genconf", "yaml", strings.TrimPrefix(a, "--genconf-yaml=")
			sawFlag = true
		case a == "--genconf-json":
			action, format, target = "genconf", "json", ""
			sawFlag = true
		case strings.HasPrefix(a, "--genconf-json="):
			action, format, target = "genconf", "json", strings.TrimPrefix(a, "--genconf-json=")
			sawFlag = true
		case a == "--showconf":
			action = "showconf"
			sawFlag = true
		case a == "--mkconf":
			action = "mkconf"
			sawFlag = true
		case a == "--updateconf":
			action = "updateconf"
			sawFlag = true
		case a == "--backup":
			backup = true
			sawFlag = true
		case a == "--no-comments":
			noComments = true
			sawFlag = true
		case a == "--reset":
			action = "reset"
			sawFlag = true
		case a == "--agent-dir":
			if i+1 >= len(args) {
				fmt.Fprintln(streams.Stderr, "we: --agent-dir requires a directory")
				return true, 2
			}
			i++
			agentDir = args[i]
			sawFlag = true
		default:
			if action != "" || !sawFlag {
				if action != "" {
					unsupported = a
				}
				i = len(args)
			} else {
				unsupported = a
				i = len(args)
			}
		}
	}
	if !sawFlag {
		return false, 0
	}
	if action == "" {
		if unsupported != "" {
			fmt.Fprintf(streams.Stderr, "we: unexpected argument %q with config flags\n", unsupported)
		} else {
			fmt.Fprintln(streams.Stderr, "we: missing config action (try --help)")
		}
		return true, 2
	}
	if unsupported != "" {
		fmt.Fprintf(streams.Stderr, "we: unexpected argument %q with --%s\n", unsupported, action)
		return true, 2
	}
	if agentDir != "" {
		_ = os.Setenv("WE_AGENT_DIR", agentDir)
	}
	dir := config.DefaultDir()
	switch action {
	case "genconf":
		data, err := config.Render(config.Default(), format, noComments)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		if target == "" {
			_, _ = streams.Stdout.Write(data)
			return true, 0
		}
		if err := os.MkdirAll(filepath.Dir(target), config.ConfigDirPerm); err != nil {
			fmt.Fprintf(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		if err := os.WriteFile(target, data, config.ConfigFilePerm); err != nil {
			fmt.Fprintf(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		fmt.Fprintf(streams.Stdout, "config template written: %s\n", target)
		return true, 0
	case "showconf":
		cfg, err := config.Load("")
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		f := "yaml"
		if strings.HasSuffix(strings.ToLower(config.DefaultPath(dir)), ".json") {
			f = "json"
		}
		data, err := config.Render(cfg, f, noComments)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		_, _ = streams.Stdout.Write(data)
		return true, 0
	case "mkconf":
		path := config.DefaultPath(dir)
		if err := config.Save(path, config.Default(), noComments); err != nil {
			fmt.Fprintf(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		fmt.Fprintf(streams.Stdout, "config written: %s\n", path)
		return true, 0
	case "updateconf":
		path := config.DefaultPath(dir)
		if err := config.Migrate(path, backup, noComments); err != nil {
			fmt.Fprintf(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		fmt.Fprintf(streams.Stdout, "config updated: %s\n", path)
		return true, 0
	case "reset":
		removed, err := config.Reset(dir)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		if len(removed) == 0 {
			fmt.Fprintln(streams.Stdout, "config reset: no config files")
			return true, 0
		}
		for _, p := range removed {
			fmt.Fprintf(streams.Stdout, "removed: %s\n", p)
		}
		return true, 0
	default:
		return false, 0
	}
}

// EOF: "config.go"
