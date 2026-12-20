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
)

// configApp implements the `we config` command family.
type configApp struct{}

// Name implements App.
func (configApp) Name() string { return "config" }

// Description implements App.
func (configApp) Description() string {
	return "inspect or manage configuration (init/show/validate/migrate/path/reset/edit/provider/model/wizard/setup)"
}

// Run implements App.
func (configApp) Run(_ context.Context, streams IO, args []string) int {
	dir := config.DefaultDir()
	if handled, code := handleHierHelp(streams, "config", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we config <init|show|validate|migrate|path|reset|edit|provider|model|wizard|setup> [options]")
		return 2
	}
	sub := args[0]
	switch sub {
	case "provider":
		return runConfigProvider(streams, args[1:])
	case "model":
		return runConfigModel(streams, args[1:])
	case "wizard":
		return runConfigWizard(streams, args[1:])
	case "setup":
		return runConfigSetup(streams, args[1:])
	case "get":
		return runConfigGet(streams, args[1:])
	case "set":
		return runConfigSet(streams, args[1:])
	case "unset":
		return runConfigUnset(streams, args[1:])
	case "theme":
		return runConfigTheme(streams, args[1:])
	case "edit":
		return runConfigEdit(streams, args[1:])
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
	case "show":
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
	case "validate":
		wd, _ := os.Getwd()
		cfg, err := config.LoadWorkspace(path, wd, path == "" && projectTrusted(wd))
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config validate: %v\n", err)
			return 1
		}
		for _, warning := range cfg.Warnings {
			fmt.Fprintf(streams.Stderr, "we config validate: warning: %s\n", warning)
		}
		fmt.Fprintln(streams.Stdout, "config: ok")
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
		fmt.Fprintf(streams.Stderr, "we config: unknown subcommand %q\n", sub)
		return 2
	}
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
