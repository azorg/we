// File: "redaction.go"

package cmd

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/pkg/redact/detect"
)

// runConfigRedactionBranch exposes redaction status/policy/reset/preview
// branch operations. Configuration leaves use canonical config:redaction.* paths.
func runConfigRedactionBranch(streams IO, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we redaction <status|policy|reset|preview|templates> [options] | we redaction projects.<workspace>.policy [<value>]")
		return 2
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status":
		return runRedactionStatus(streams, args[1:])
	case "policy":
		return runRedactionPolicy(streams, args[1:])
	case "reset":
		return runRedactionReset(streams, args[1:])
	case "preview":
		return runRedactionPreview(streams, args[1:])
	case "templates":
		return runRedactionTemplates(streams, args[1:])
	case "markers":
		fmt.Fprintln(streams.Stderr, "we redaction markers: command removed; use: we config redaction.markers.* (for example we config redaction.markers.prefix)")
		return 2
	case "on", "off", "style":
		fmt.Fprintf(streams.Stderr, "we redaction %s: command removed; use: we config redaction.* (for example we config redaction.markers.enabled true)\n", sub)
		return 2
	default:
		fmt.Fprintf(streams.Stderr, "we redaction: unknown operation %q (operations: status, policy, reset, preview, templates; path: projects.<workspace>.policy)\n", args[0])
		return 2
	}
}

// runConfigRedactionFileBranch dispatches the redaction file command
// (ADR-0034, D-130 5.2): a bare invocation opens the redaction.yaml tree on a
// TTY (W-REQ-02) and operation tokens run the policy operations.
func runConfigRedactionFileBranch(streams IO, args []string) int {
	if len(args) == 0 {
		if !streamIsTerminal(streams) {
			fmt.Fprintln(streams.Stderr, "we redaction: interactive menu requires a TTY; use: we redaction <status|policy|reset|preview|templates> ... or we redaction projects.<workspace>.policy [<value>]")
			return 2
		}
		return runRedactionTreeInteractive(streams)
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status", "policy", "reset", "preview", "templates":
		return runConfigRedactionBranch(streams, args)
	default:
		fmt.Fprintf(streams.Stderr, "we redaction: unknown operation %q (operations: status, policy, reset, preview, templates; path: projects.<workspace>.policy)\n", args[0])
		return 2
	}
}

func runRedactionStatus(streams IO, args []string) int {
	fs := flag.NewFlagSet("config redaction status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction status: %v\n", err)
		return 2
	}
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction status: %v\n", err)
		return 1
	}
	markersEnabled, prefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
	wd, _ := os.Getwd()
	wsCfg, err := config.LoadWorkspace("", wd, projectTrusted(wd))
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction status: %v\n", err)
		return 1
	}
	effective, effectiveSource := config.EffectiveRedactionPolicySource(wsCfg, config.DefaultDir(), wd)
	if effectiveSource == "user" && wsCfg.Redaction.EffectivePolicy() != cfg.Redaction.EffectivePolicy() {
		effectiveSource = "project"
	}
	projPolicy, _ := config.ProjectRedactionPolicy(config.DefaultDir(), wd)
	// The redaction engine is always enabled (explicit markers/tags are
	// always masked); redaction.policy only selects candidate handling.
	payload := map[string]any{
		"enabled":          true,
		"policy":           cfg.Redaction.EffectivePolicy(),
		"effective-policy": effective,
		"effective-source": effectiveSource,
		"project-policy":   projPolicy,
		"entities":         cfg.Redaction.Entities,
		"allowlist":        len(cfg.Redaction.Allowlist),
		"tags":             len(cfg.Redaction.Tags),
		"style":            cfg.Redaction.Style,
		"surrogate-guard":  redact.NormalizeSurrogateGuard(cfg.Redaction.SurrogateGuard),
		"markers": map[string]any{
			"enabled": markersEnabled,
			"prefix":  prefix,
			"close":   closeSeq,
			"escape":  escape,
		},
	}
	if asJSON {
		return writeJSON(streams, payload)
	}
	fmt.Fprintf(streams.Stdout, "redaction: %s\n", enabledWord(true))
	fmt.Fprintf(streams.Stdout, "policy: %s\n", cfg.Redaction.EffectivePolicy())
	fmt.Fprintf(streams.Stdout, "effective-policy: %s\n", effective)
	fmt.Fprintf(streams.Stdout, "effective-source: %s\n", effectiveSource)
	if projPolicy != "" {
		fmt.Fprintf(streams.Stdout, "project-policy: %s\n", projPolicy)
	}
	fmt.Fprintf(streams.Stdout, "entities: %s\n", strings.Join(cfg.Redaction.Entities, ","))
	fmt.Fprintf(streams.Stdout, "allowlist: %d\n", len(cfg.Redaction.Allowlist))
	fmt.Fprintf(streams.Stdout, "tags: %d\n", len(cfg.Redaction.Tags))
	fmt.Fprintf(streams.Stdout, "style: %s\n", effectiveStyle(cfg.Redaction.Style))
	fmt.Fprintf(streams.Stdout, "surrogate-guard: %s\n", redact.NormalizeSurrogateGuard(cfg.Redaction.SurrogateGuard))
	fmt.Fprintf(streams.Stdout, "markers: %s prefix=%q close=%q escape=%q\n",
		enabledWord(markersEnabled), prefix, closeSeq, escape)
	return 0
}

func runRedactionPreview(streams IO, args []string) int {
	fs := flag.NewFlagSet("config redaction preview", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction preview: %v\n", err)
		return 2
	}
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction preview: %v\n", err)
		return 1
	}
	text := strings.Join(fs.Args(), " ")
	if strings.TrimSpace(text) == "" {
		data, err := io.ReadAll(streams.Stdin)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction preview: read stdin: %v\n", err)
			return 1
		}
		text = string(data)
	}
	if text == "" {
		fmt.Fprintln(streams.Stderr, "we redaction preview: text is required")
		return 2
	}
	engine, err := redact.NewChecked(redactionOptions(cfg))
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction preview: %v\n", err)
		return 1
	}
	var masked string
	if cfg.Redaction.EffectivePolicy() == config.RedactionPolicySend {
		masked = engine.MaskExplicitForProvider(text)
	} else {
		masked = engine.MaskForProvider(text)
	}
	if asJSON {
		return writeJSON(streams, map[string]any{
			"enabled":  cfg.Redaction.EffectivePolicy() != config.RedactionPolicySend,
			"style":    engine.Style(),
			"masked":   masked,
			"entities": engine.Entities(),
		})
	}
	fmt.Fprintln(streams.Stdout, masked)
	return 0
}

// runRedactionTemplates prints the embedded template library (YAML with
// comments) or, with --write, materializes it in the settings directory so the
// user can edit it in a normal editor (add, disable or delete templates).
// Editing is intentionally not a TUI/CLI configuration operation.
func runRedactionTemplates(streams IO, args []string) int {
	fs := flag.NewFlagSet("we redaction templates", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var write, force bool
	var path string
	fs.BoolVar(&write, "write", false, "write the embedded templates file to the settings directory")
	fs.BoolVar(&force, "force", false, "overwrite an existing templates file")
	fs.StringVar(&path, "path", "", "explicit target path for --write")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction templates: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(streams.Stderr, "we redaction templates: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	src := detect.EmbeddedYAML()
	if src == "" {
		fmt.Fprintln(streams.Stderr, "we redaction templates: embedded library is unavailable")
		return 1
	}
	if !write {
		fmt.Fprint(streams.Stdout, src)
		return 0
	}
	if strings.TrimSpace(path) == "" {
		cfg, err := config.Load("")
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction templates: %v\n", err)
			return 1
		}
		path = config.RedactionTemplatesPath(cfg.EffectiveAgentDir())
	}
	if !force {
		if _, err := os.Lstat(path); err == nil {
			fmt.Fprintf(streams.Stderr, "we redaction templates: %s already exists (use --force to overwrite)\n", path)
			return 1
		}
	}
	if err := detect.WriteEmbeddedYAML(path); err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction templates: %v\n", err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "redaction templates written: %s\n", path)
	return 0
}

func runRedactionPolicy(streams IO, args []string) int {
	fs := flag.NewFlagSet("config redaction policy", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var scope, project, path string
	var asJSON bool
	fs.StringVar(&scope, "scope", "user", "policy scope: user or project")
	fs.StringVar(&project, "project", "", "workspace path for project scope (default: current directory)")
	fs.StringVar(&path, "path", "", "config file path for user scope")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction policy: %v\n", err)
		return 2
	}
	rest := fs.Args()
	const usage = "use: we redaction policy [ask|mask|send] [--scope user|project]"
	action := "show"
	value := ""
	if len(rest) > 0 {
		token := strings.ToLower(strings.TrimSpace(rest[0]))
		switch token {
		case "get", "set", "show":
			fmt.Fprintf(streams.Stderr, "we redaction policy %s: the %s verb is not supported (ADR-0034); %s\n", rest[0], token, usage)
			return 2
		case "ask", "mask", "send":
			action = "set"
			value = token
		default:
			fmt.Fprintf(streams.Stderr, "we redaction policy: invalid policy %q\n%s\n", rest[0], usage)
			return 2
		}
		if len(rest) > 1 {
			fmt.Fprintf(streams.Stderr, "we redaction policy: unexpected argument %q\n%s\n", rest[1], usage)
			return 2
		}
	}
	if action == "set" {
		switch strings.ToLower(strings.TrimSpace(scope)) {
		case "", "user", "global":
			svc := newConfigService(path, false)
			if _, err := svc.Update(func(c *config.Config) error {
				return config.ApplySetupKey(c, "redaction.policy", value, config.DefaultThemeChoices())
			}); err != nil {
				fmt.Fprintf(streams.Stderr, "we redaction policy: %v\n", err)
				return 1
			}
		case "project":
			ws := project
			if ws == "" {
				ws, _ = os.Getwd()
			}
			if err := config.SetProjectRedactionPolicy(config.DefaultDir(), ws, value); err != nil {
				fmt.Fprintf(streams.Stderr, "we redaction policy: %v\n", err)
				return 1
			}
		case "session", "once":
			fmt.Fprintln(streams.Stderr, "we redaction policy: session scope is only available in an interactive session")
			return 2
		default:
			fmt.Fprintf(streams.Stderr, "we redaction policy: invalid scope %q (user|project)\n", scope)
			return 2
		}
	}
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction policy: %v\n", err)
		return 1
	}
	wd := project
	if wd == "" {
		wd, _ = os.Getwd()
	}
	projPolicy, _ := config.ProjectRedactionPolicy(config.DefaultDir(), wd)
	effective, effectiveSource := config.EffectiveRedactionPolicySource(cfg, config.DefaultDir(), wd)
	payload := map[string]any{
		"policy":           cfg.Redaction.EffectivePolicy(),
		"effective-policy": effective,
		"effective-source": effectiveSource,
		"project-policy":   projPolicy,
		"scope":            scope,
	}
	if asJSON {
		return writeJSON(streams, payload)
	}
	fmt.Fprintf(streams.Stdout, "policy: %s\n", payload["policy"])
	fmt.Fprintf(streams.Stdout, "effective-policy: %s\n", payload["effective-policy"])
	fmt.Fprintf(streams.Stdout, "effective-source: %s\n", effectiveSource)
	if projPolicy != "" {
		fmt.Fprintf(streams.Stdout, "project-policy: %s\n", projPolicy)
	}
	return 0
}

func runRedactionReset(streams IO, args []string) int {
	fs := flag.NewFlagSet("config redaction reset", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var scope, project, path string
	fs.StringVar(&scope, "scope", "project", "scope to reset: project or user")
	fs.StringVar(&project, "project", "", "workspace path for project scope (default: current directory)")
	fs.StringVar(&path, "path", "", "config file path for user scope")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction reset: %v\n", err)
		return 2
	}
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "", "project":
		ws := project
		if ws == "" {
			ws, _ = os.Getwd()
		}
		if err := config.ResetProjectRedactionPolicy(config.DefaultDir(), ws); err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction reset: %v\n", err)
			return 1
		}
	case "user", "global":
		svc := newConfigService(path, false)
		if _, err := svc.Update(func(c *config.Config) error {
			c.Redaction.Policy = ""
			return nil
		}); err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction reset: %v\n", err)
			return 1
		}
	case "all":
		ws := project
		if ws == "" {
			ws, _ = os.Getwd()
		}
		_ = config.ResetProjectRedactionPolicy(config.DefaultDir(), ws)
		svc := newConfigService(path, false)
		if _, err := svc.Update(func(c *config.Config) error {
			c.Redaction.Policy = ""
			return nil
		}); err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction reset: %v\n", err)
			return 1
		}
	default:
		fmt.Fprintf(streams.Stderr, "we redaction reset: invalid scope %q (project|user|all)\n", scope)
		return 2
	}
	fmt.Fprintf(streams.Stdout, "redaction policy reset: %s\n", strings.ToLower(strings.TrimSpace(scope)))
	return 0
}

func effectiveStyle(style string) string {
	if strings.EqualFold(strings.TrimSpace(style), "placeholder") {
		return "placeholder"
	}
	return "surrogate"
}

func enabledWord(v bool) string {
	if v {
		return "enabled"
	}
	return "disabled"
}

// EOF: "redaction.go"
