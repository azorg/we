// File: "config.go"

package cmd

import (
	"context"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tui"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/pkg/redact/detect"
)

// configApp implements the `we config` command family (config.yaml).
type configApp struct{}

// Name implements App.
func (configApp) Name() string { return "config" }

// Description implements App.
func (configApp) Description() string {
	return "manage config.yaml (we config <path> [<value>], unset, show/validate/reload, init/path/migrate/edit/reset)"
}

// configHostOps are the config command operations that take their own flags
// and are not leaf paths.
var configHostOps = map[string]bool{
	"show": true, "validate": true, "reload": true, "edit": true,
	"init": true, "path": true, "migrate": true, "reset": true,
}

var legacyConfigSubcommands = map[string]string{
	"provider": "we models provider <add|edit|remove|list> ...",
	"model":    "we models model <add|edit|remove|list|default> ... (or: we models default-model <ref>)",
	"wizard":   "we models (or: we models add ...)",
	"setup":    "we config (interactive tree) or we config <path> <value>",
}

// Run implements App.
func (configApp) Run(ctx context.Context, streams IO, args []string) int {
	dir := config.DefaultDir()
	if handled, code := handleHierHelp(streams, "config", args); handled {
		return code
	}
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			outWriteln(streams.Stderr, "we config: interactive menu requires a TTY; use: we config <path> [<value>], we config unset <path>, we config <show|validate|reload> or we config <init|path|migrate|edit|reset>")
			return 2
		}
		return runConfigTreeInteractive(streams, config.NewService(dir), config.BranchConfig)
	}
	// Addressing options before the first token select the configuration
	// file: `we config --path FILE` opens the tree on that file (W-REQ-15).
	if strings.HasPrefix(args[0], "-") {
		rest, path, noComments, ferr := extractCommonConfigFlags(args)
		if ferr != nil {
			outWritef(streams.Stderr, "we config: %v\n", ferr)
			return 2
		}
		if len(rest) == 0 {
			if !streamIsTerminal(streams) {
				outWriteln(streams.Stderr, "we config: interactive menu requires a TTY; use: we config --path FILE <path> [<value>] or we config <show|validate|reload>")
				return 2
			}
			return runConfigTreeInteractive(streams, newConfigService(path, noComments), config.BranchConfig)
		}
		args = appendConfigCommonFlags(rest, path, noComments)
	}
	sub := menu.NormalizeToken(args[0])
	lower := strings.ToLower(sub)
	if hint, ok := retiredBranchHints[lower]; ok {
		outWritef(streams.Stderr, "we config %s: the config branch was removed (ADR-0034); use: %s ...\n", sub, hint)
		return 2
	}
	if hint, ok := legacyConfigSubcommands[lower]; ok {
		outWritef(streams.Stderr, "we config %s: command removed; use: %s\n", sub, hint)
		return 2
	}
	app := fileCommandApp{spec: fileCommandSpec{name: "config", branch: config.BranchConfig}}
	switch lower {
	case "get", "set":
		outWritef(streams.Stderr, "we config %s: the %s verb is not supported (ADR-0034); use: we config <path> (read), we config <path> <value> (write), we config unset <path> (reset)\n", sub, lower)
		return 2
	case "unset":
		rest, path, noComments, err := extractCommonConfigFlags(args[1:])
		if err != nil {
			outWritef(streams.Stderr, "we config unset: %v\n", err)
			return 2
		}
		return app.unset(streams, rest, path, noComments)
	case config.BranchConfig:
		outWriteln(streams.Stderr, "we config config: the branch spelling was removed (ADR-0034); use: we config <path> [<value>] or we config <show|validate|reload>")
		return 2
	}
	if !configHostOps[lower] {
		rest, path, noComments, err := extractCommonConfigFlags(args)
		if err != nil {
			outWritef(streams.Stderr, "we config: %v\n", err)
			return 2
		}
		if ctx == nil {
			ctx = context.Background()
		}
		return app.value(ctx, streams, rest, path, noComments)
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
		outWritef(streams.Stderr, "we config %s: %v\n", sub, err)
		return 2
	}
	switch sub {
	case "show":
		return runConfigShow(streams, args[1:])
	case "validate":
		return runConfigValidate(streams, args[1:])
	case "reload":
		return runConfigReload(streams, args[1:])
	case "edit":
		return runConfigEdit(streams, args[1:])
	case "path":
		outWriteln(streams.Stdout, config.DefaultPath(dir))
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
			outWritef(streams.Stderr, "we config init: %v\n", err)
			return 1
		}
		outWritef(streams.Stdout, "config written: %s\n", path)
		return 0
	case "migrate":
		if path == "" {
			path = config.DefaultPath(dir)
		}
		if err := config.Migrate(path, backup, noComments); err != nil {
			outWritef(streams.Stderr, "we config migrate: %v\n", err)
			return 1
		}
		for _, merr := range migrateAuxConfigFiles(dir) {
			outWritef(streams.Stderr, "we config migrate: %v\n", merr)
		}
		outWritef(streams.Stdout, "config updated: %s\n", path)
		return 0
	case "reset":
		removed, err := config.Reset(dir)
		if err != nil {
			outWritef(streams.Stderr, "we config reset: %v\n", err)
			return 1
		}
		if len(removed) == 0 {
			outWriteln(streams.Stdout, "config reset: no config files")
			return 0
		}
		for _, p := range removed {
			outWritef(streams.Stdout, "removed: %s\n", p)
		}
		return 0
	default:
		outWritef(streams.Stderr, "we config: unknown command %q (operations: show, validate, reload, edit, init, path, migrate, reset; or: we config <path> [<value>])\n", sub)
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
		outWritef(streams.Stderr, "we config show: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) > 1 {
		outWritef(streams.Stderr, "we config show: unexpected argument %q\n", rest[1])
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
				outWritef(streams.Stderr, "we config show: unexpected argument %q\n", arg)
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
		outWritef(streams.Stderr, "we config show: %v\n", err)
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
		outWritef(streams.Stderr, "we config show: %v\n", err)
		return 1
	}
	for _, warning := range cfg.Warnings {
		outWritef(streams.Stderr, "we config show: warning: %s\n", warning)
	}
	if _, err := streams.Stdout.Write(data); err != nil {
		outWritef(streams.Stderr, "we config show: %v\n", err)
		return 1
	}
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
			outWritef(streams.Stderr, "we config show %s: %v\n", branch, err)
			return 1
		}
		outWriteln(streams.Stdout, out)
		return 0
	}
	canonical, sensitive, err := validateConfigPath(src, token)
	if err != nil {
		outWritef(streams.Stderr, "we config show: %v\n", err)
		return 2
	}
	if sensitive && !isProxyConfigPath(canonical) {
		outWriteln(streams.Stdout, config.WizardMaskedSecret)
		return 0
	}
	value, err := src.Get(canonical)
	if err != nil {
		outWritef(streams.Stderr, "we config show: %v\n", err)
		return 1
	}
	outWriteln(streams.Stdout, value)
	return 0
}

// runConfigValidate validates all configuration files or one branch/path.
func runConfigValidate(streams IO, args []string) int {
	fs := flag.NewFlagSet("config validate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	fs.StringVar(&path, "path", "", "config file path")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we config validate: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) > 1 {
		outWritef(streams.Stderr, "we config validate: unexpected argument %q\n", rest[1])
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
						outWritef(streams.Stderr, "we config validate %s: %v\n", lower, err)
						return 1
					}
					outWritef(streams.Stdout, "config: ok (%s)\n", lower)
					return 0
				}
			}
			canonical, _, err := validateConfigPath(src, lower)
			if err != nil {
				outWritef(streams.Stderr, "we config validate: %v\n", err)
				return 2
			}
			if _, err := src.Get(canonical); err != nil {
				outWritef(streams.Stderr, "we config validate: %v\n", err)
				return 1
			}
			outWritef(streams.Stdout, "config: ok (%s)\n", canonical)
			return 0
		}
		if path != "" {
			outWritef(streams.Stderr, "we config validate: unexpected argument %q\n", arg)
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
		outWritef(streams.Stderr, "%s: %v\n", cmd, err)
		return 1
	}
	for _, warning := range cfg.Warnings {
		outWritef(streams.Stderr, "%s: warning: %s\n", cmd, warning)
	}
	outWriteln(streams.Stdout, "config: ok")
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
		outWritef(streams.Stderr, "we config reload: %v\n", err)
		return 2
	}
	if len(fs.Args()) > 0 {
		outWritef(streams.Stderr, "we config reload: unexpected argument %q\n", fs.Args()[0])
		return 2
	}
	src := config.NewMenuSource(newConfigService(path, noComments))
	out, err := src.RunAction("config:reload")
	if err != nil {
		outWritef(streams.Stderr, "we config reload: %v\n", err)
		return 1
	}
	outWriteln(streams.Stdout, out)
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
		outWritef(streams.Stderr, "we config edit: %v\n", err)
		return 2
	}
	if len(fs.Args()) > 0 {
		if path != "" {
			outWritef(streams.Stderr, "we config edit: unexpected argument %q\n", fs.Args()[0])
			return 2
		}
		path = fs.Args()[0]
	}
	if path == "" {
		path = config.DefaultPath(config.DefaultDir())
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			outWritef(streams.Stderr, "we config edit: config file not found: %s (run we config init)\n", path)
			return 1
		}
		outWritef(streams.Stderr, "we config edit: %v\n", err)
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
		outWriteln(streams.Stderr, "we config edit: empty editor command")
		return 1
	}
	// #nosec G204 G702 -- explicit user-configured editor command (EDITOR/VISUAL), no shell
	cmd := exec.CommandContext(context.Background(), parts[0], append(parts[1:], path)...)
	cmd.Stdin = streams.Stdin
	cmd.Stdout = streams.Stdout
	cmd.Stderr = streams.Stderr
	if err := cmd.Run(); err != nil {
		outWritef(streams.Stderr, "we config edit: editor failed: %v\n", err)
		return 1
	}
	if _, err := config.LoadFile(path); err != nil {
		outWritef(streams.Stderr, "we config edit: validation failed: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "config valid: %s\n", path)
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
		name, value, hasValue, isOption := splitOption(a)
		handled := false
		if isOption {
			switch {
			case name == "genconf" && !hasValue:
				action, format, target = "genconf", "yaml", ""
				sawFlag, handled = true, true
			case name == "genconf-yaml":
				action, format, target = "genconf", "yaml", value
				sawFlag, handled = true, true
			case name == "genconf-json":
				action, format, target = "genconf", "json", value
				sawFlag, handled = true, true
			case name == "showconf" && !hasValue:
				action = "showconf"
				sawFlag, handled = true, true
			case name == "mkconf" && !hasValue:
				action = "mkconf"
				sawFlag, handled = true, true
			case name == "updateconf" && !hasValue:
				action = "updateconf"
				sawFlag, handled = true, true
			case name == "backup" && !hasValue:
				backup = true
				sawFlag, handled = true, true
			case name == "no-comments" && !hasValue:
				noComments = true
				sawFlag, handled = true, true
			case name == "reset" && !hasValue:
				action = "reset"
				sawFlag, handled = true, true
			case name == "agent-dir":
				if !hasValue {
					if i+1 >= len(args) {
						outWriteln(streams.Stderr, "we: --agent-dir requires a directory")
						return true, 2
					}
					i++
					value = args[i]
				}
				agentDir = value
				sawFlag, handled = true, true
			}
		}
		if handled {
			continue
		}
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
	if !sawFlag {
		return false, 0
	}
	if action == "" {
		if unsupported != "" {
			outWritef(streams.Stderr, "we: unexpected argument %q with config flags\n", unsupported)
		} else {
			outWriteln(streams.Stderr, "we: missing config action (try --help)")
		}
		return true, 2
	}
	if unsupported != "" {
		outWritef(streams.Stderr, "we: unexpected argument %q with --%s\n", unsupported, action)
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
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		if target == "" {
			if _, err := streams.Stdout.Write(data); err != nil {
				outWritef(streams.Stderr, "we: %v\n", err)
				return true, 1
			}
			return true, 0
		}
		if err := os.MkdirAll(filepath.Dir(target), config.ConfigDirPerm); err != nil {
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		// #nosec G306 -- config files are intentionally group-readable 0640; secrets use auth.yaml 0600
		if err := os.WriteFile(target, data, config.ConfigFilePerm); err != nil {
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		outWritef(streams.Stdout, "config template written: %s\n", target)
		return true, 0
	case "showconf":
		cfg, err := config.Load("")
		if err != nil {
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		f := "yaml"
		if strings.HasSuffix(strings.ToLower(config.DefaultPath(dir)), ".json") {
			f = "json"
		}
		data, err := config.Render(cfg, f, noComments)
		if err != nil {
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		if _, err := streams.Stdout.Write(data); err != nil {
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		return true, 0
	case "mkconf":
		path := config.DefaultPath(dir)
		if err := config.Save(path, config.Default(), noComments); err != nil {
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		outWritef(streams.Stdout, "config written: %s\n", path)
		return true, 0
	case "updateconf":
		path := config.DefaultPath(dir)
		if err := config.Migrate(path, backup, noComments); err != nil {
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		for _, merr := range migrateAuxConfigFiles(dir) {
			outWritef(streams.Stderr, "we: %v\n", merr)
		}
		outWritef(streams.Stdout, "config updated: %s\n", path)
		return true, 0
	case "reset":
		removed, err := config.Reset(dir)
		if err != nil {
			outWritef(streams.Stderr, "we: %v\n", err)
			return true, 1
		}
		if len(removed) == 0 {
			outWriteln(streams.Stdout, "config reset: no config files")
			return true, 0
		}
		for _, p := range removed {
			outWritef(streams.Stdout, "removed: %s\n", p)
		}
		return true, 0
	default:
		return false, 0
	}
}

// migrateAuxConfigFiles rewrites legacy keys in user-owned auxiliary config
// files (themes, redaction library, extension manifests) during an explicit
// config migration. Errors are reported but do not hide a completed primary
// config migration.
func migrateAuxConfigFiles(dir string) []error {
	var errs []error
	if _, err := tui.MigrateThemeDir(filepath.Join(dir, "themes")); err != nil {
		errs = append(errs, err)
	}
	if _, err := detect.MigrateLegacyYAMLFile(config.RedactionTemplatesPath(dir)); err != nil {
		errs = append(errs, err)
	}
	extDir := filepath.Join(dir, "ext")
	entries, err := os.ReadDir(extDir)
	if err != nil {
		if !os.IsNotExist(err) {
			errs = append(errs, err)
		}
		return errs
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest := ext.ManifestPath(filepath.Join(extDir, entry.Name()))
		if _, err := ext.MigrateManifestFile(manifest); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// EOF: "config.go"
