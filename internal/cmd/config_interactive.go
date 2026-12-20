// File: "config_interactive.go"

package cmd

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tui"
)

// streamIsTerminal reports whether the command input is attached to a TTY.
func streamIsTerminal(streams IO) bool {
	f, ok := streams.Stdin.(*os.File)
	return ok && cliui.IsTerminal(f)
}

type cliPrompter struct {
	in      io.Reader
	out     io.Writer
	err     io.Writer
	buf     *bufio.Reader
	file    *os.File
	tty     bool
	history *cliui.History
}

func newCLIPrompter(streams IO) *cliPrompter {
	p := &cliPrompter{
		in:      streams.Stdin,
		out:     streams.Stdout,
		err:     streams.Stderr,
		history: cliui.NewHistory(0),
	}
	if f, ok := streams.Stdin.(*os.File); ok && cliui.IsTerminal(f) {
		p.file = f
		p.tty = true
	}
	if p.in != nil {
		p.buf = bufio.NewReader(p.in)
	}
	return p
}

type cliCompleter struct {
	choices []string
	last    string
	idx     int
	matches []string
}

func (c *cliCompleter) complete(line string, cursor int) (string, int, bool) {
	cur := strings.TrimSpace(line)
	if c.last != "" && cur == c.last && len(c.matches) > 0 {
		c.idx = (c.idx + 1) % len(c.matches)
	} else {
		c.matches = nil
		for _, choice := range c.choices {
			if strings.HasPrefix(strings.ToLower(choice), strings.ToLower(cur)) {
				c.matches = append(c.matches, choice)
			}
		}
		if len(c.matches) == 0 {
			c.last = ""
			c.idx = 0
			return line, cursor, false
		}
		c.idx = 0
	}
	next := c.matches[c.idx]
	c.last = next
	return next, len(next), true
}

func (p *cliPrompter) Line(prompt string, choices []string) (string, error) {
	if p.buf == nil {
		return "", io.EOF
	}
	if p.tty && p.file != nil {
		var complete cliui.LineCompleter
		if len(choices) > 0 {
			c := &cliCompleter{choices: choices}
			complete = c.complete
		}
		return cliui.ReadInteractiveLine(p.file, p.buf, p.out, prompt, p.history, complete)
	}
	line, err := cliui.ReadLine(p.buf, prompt, p.out)
	if err != nil {
		return "", err
	}
	fmt.Fprintln(p.out, line)
	return line, nil
}

func (p *cliPrompter) Secret(prompt string) (string, error) {
	if p.buf == nil {
		return "", io.EOF
	}
	if p.tty && p.file != nil {
		return cliui.ReadSecret(p.file, p.out, prompt)
	}
	line, err := cliui.ReadLine(p.buf, prompt, p.out)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(line) == "" {
		fmt.Fprintln(p.out, "(empty)")
	} else {
		fmt.Fprintln(p.out, config.WizardMaskedSecret)
	}
	return line, nil
}

func flowInputError(streams IO, promptKind string, err error) int {
	if errors.Is(err, cliui.ErrInterrupted) || errors.Is(err, io.EOF) {
		fmt.Fprintln(streams.Stderr, promptKind+" cancelled")
		return 1
	}
	fmt.Fprintf(streams.Stderr, "%s: %v\n", promptKind, err)
	return 1
}

// runConfigWizardInteractive runs the shared provider/model wizard prompts in
// the terminal and saves through config.Service.Wizard.
func runConfigWizardInteractive(streams IO, path string, noComments, probe bool) int {
	return runConfigWizardWithPrompter(streams, newCLIPrompter(streams), path, noComments, probe)
}

func runConfigWizardWithPrompter(streams IO, p *cliPrompter, path string, noComments, probe bool) int {
	cfg, err := loadConfigForCLI(path)
	if err != nil {
		return printConfigError(streams, "we config wizard", err)
	}
	ref := ""
	if resolved, rerr := cfg.Resolve(""); rerr == nil {
		ref = resolved.Ref
	}
	flow := config.NewWizardStateForConfig(cfg, ref)
	for {
		step, ok := flow.Current()
		if !ok {
			break
		}
		var line string
		if step.Key == "api-key" {
			line, err = p.Secret(step.Prompt)
		} else {
			line, err = p.Line(step.Prompt, flow.Choices())
		}
		if err != nil {
			return flowInputError(streams, "wizard", err)
		}
		_, done, serr := flow.Submit(line)
		if errors.Is(serr, config.ErrFlowCancelled) {
			fmt.Fprintln(streams.Stdout, "wizard cancelled")
			return 0
		}
		if serr != nil {
			fmt.Fprintf(streams.Stderr, "error: %v\n", serr)
			continue
		}
		if !done {
			continue
		}
		opts := flow.Options()
		svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
		updated, werr := svc.Wizard(opts)
		if werr != nil {
			return printConfigError(streams, "we config wizard", werr)
		}
		defaultRef := updated.DefaultModel
		if resolved, rerr := updated.Resolve(""); rerr == nil {
			defaultRef = resolved.Ref
		}
		fmt.Fprintf(streams.Stdout, "wizard saved: provider=%s api=%s model=%s default=%s\n",
			opts.Provider, updated.Providers[opts.Provider].API, opts.Model, defaultRef)
		if opts.APIKey != "" {
			authName := opts.AuthRef
			if authName == "" {
				authName = opts.Provider
			}
			fmt.Fprintf(streams.Stdout, "auth: saved credentials for %s\n", authName)
		}
		if probe {
			okProbe, detail := config.ProbeEndpoint(updated.Providers[opts.Provider].BaseURL)
			status := "unreachable"
			if okProbe {
				status = "reachable"
			}
			fmt.Fprintf(streams.Stdout, "probe: %s (%s)\n", status, detail)
		}
		fmt.Fprintf(streams.Stdout, "config written: %s\n", config.ModelsPathFor(svc.FilePath()))
		return 0
	}
	return 0
}

// runConfigSetup implements `we config setup [<area> [<param>] [<value>]]`
// and mirrors the TUI /config area wizard with shared config validation.
func runConfigSetup(streams IO, args []string) int {
	fs := flag.NewFlagSet("config setup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	var noComments, interactive, keysDefaults bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	fs.BoolVar(&interactive, "interactive", false, "force interactive prompts (also for piped test input)")
	fs.BoolVar(&keysDefaults, "defaults", false, "write built-in keybinding defaults without wizard (keys area)")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config setup: %v\n", err)
		return 2
	}
	rest := fs.Args()
	svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
	tty := streamIsTerminal(streams)
	if len(rest) == 0 {
		if !interactive && !tty {
			fmt.Fprintln(streams.Stderr, "we config setup: interactive mode requires a TTY; use --interactive, or run we config set <key> <value>")
			return 2
		}
		return runConfigSetupPrompt(streams, svc)
	}
	areaName := rest[0]
	switch areaName {
	case "show":
		cfg, err := loadSetupConfig(svc)
		if err != nil {
			return printConfigError(streams, "we config setup", err)
		}
		data, err := config.Render(cfg, "yaml", false)
		if err != nil {
			return printConfigError(streams, "we config setup", err)
		}
		if _, err := streams.Stdout.Write(data); err != nil {
			fmt.Fprintf(streams.Stderr, "we config setup: write config: %v\n", err)
			return 1
		}
		return 0
	case "reload":
		fmt.Fprintln(streams.Stdout, "config reloaded")
		return 0
	case "cancel":
		fmt.Fprintln(streams.Stdout, "config cancelled")
		return 0
	}
	area, ok := config.LookupArea(areaName)
	if !ok {
		fmt.Fprintf(streams.Stderr, "we config setup: error: unknown config area %q%s\navailable: %s\n",
			areaName, config.AreaSuggestionSuffix(areaName), strings.Join(config.AreaNames(), ", "))
		return 2
	}
	if keysDefaults && area.Special != "keys" {
		fmt.Fprintln(streams.Stderr, "we config setup: --defaults applies only to the keys area")
		return 2
	}
	if area.Special == "provider" {
		if len(rest) > 1 {
			fmt.Fprintln(streams.Stderr, "we config setup: usage: we config setup provider")
			return 2
		}
		if !interactive && !tty {
			fmt.Fprintln(streams.Stderr, "we config setup: provider wizard requires a TTY; use --interactive or we config wizard --provider ... --model ...")
			return 2
		}
		return runConfigWizardInteractive(streams, path, noComments, true)
	}
	if area.Special == "keys" {
		keyArgs := rest[1:]
		if keysDefaults {
			keyArgs = append([]string{"--defaults"}, keyArgs...)
		}
		return runConfigSetupKeys(streams, nil, keyArgs, interactive, tty)
	}
	if len(rest) == 1 {
		if !interactive && !tty {
			fmt.Fprintf(streams.Stderr, "we config setup: opening the %s wizard requires a TTY; use --interactive or we config set <key> <value>\n", area.Name)
			return 2
		}
		return runSetupAreaWizard(streams, newCLIPrompter(streams), svc, area)
	}
	var param config.SetupParamDef
	var value string
	if len(area.Params) == 1 {
		param = area.Params[0]
		valueStart := 1
		if len(rest) >= 3 && config.ParamMatches(param, rest[1]) {
			valueStart = 2
		}
		value = strings.Join(rest[valueStart:], " ")
	} else {
		var found bool
		param, found = config.LookupParam(area, rest[1])
		if !found {
			fmt.Fprintf(streams.Stderr, "we config setup: error: unknown parameter %q for area %s (available: %s)\n",
				rest[1], area.Name, config.ParamNames(area))
			return 2
		}
		if len(rest) < 3 {
			fmt.Fprintf(streams.Stderr, "we config setup: error: missing value for %s.%s; usage: we config setup %s %s <value>\n",
				area.Name, param.Name, area.Name, param.Name)
			return 2
		}
		value = strings.Join(rest[2:], " ")
	}
	return applySetupDirectCLI(streams, svc, area, param, value)
}

func setupStateFromConfig(cfg config.Config) config.SetupState {
	rows := cfg.ListModels()
	models := make([]string, 0, len(rows))
	for _, row := range rows {
		models = append(models, row.Ref)
	}
	return config.SetupState{
		Config:         cfg,
		PermissionMode: cfg.PermissionMode,
		Theme:          cfg.Theme,
		DefaultModel:   cfg.DefaultModel,
		Themes:         tui.ThemeNames(),
		Models:         models,
	}
}

func loadSetupConfig(svc *config.Service) (config.Config, error) {
	return svc.Load()
}

func applySetupDirectCLI(streams IO, svc *config.Service, area config.SetupAreaDef, param config.SetupParamDef, raw string) int {
	cfg, err := loadSetupConfig(svc)
	if err != nil {
		return printConfigError(streams, "we config setup", err)
	}
	state := setupStateFromConfig(cfg)
	normalized, err := config.NormalizeSetupValue(param.Key, raw, state)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config setup: error: %v\n", err)
		return 1
	}
	updated, err := svc.Update(func(c *config.Config) error {
		return config.ApplySetupKey(c, param.Key, normalized, state.Themes)
	})
	if err != nil {
		return printConfigError(streams, "we config setup", err)
	}
	value := config.SetupConfigValue(updated, param.Key)
	if param.Key == "redaction.disable" && updated.Redaction.Disable {
		fmt.Fprintln(streams.Stdout, "warning: redaction disabled; sensitive data may be sent to the LLM provider")
	}
	out := fmt.Sprintf("applied: %s=%s", param.Key, value)
	if param.Key == "tui-mode" || param.Key == "session-dir" {
		out += " (next start)"
	}
	fmt.Fprintln(streams.Stdout, out)
	_ = area
	return 0
}

func runSetupAreaWizard(streams IO, p *cliPrompter, svc *config.Service, area config.SetupAreaDef) int {
	cfg, err := loadSetupConfig(svc)
	if err != nil {
		return printConfigError(streams, "we config setup", err)
	}
	state := setupStateFromConfig(cfg)
	steps := config.PrepareSetupArea(area, state)
	data := map[string]string{}
	for i := 0; i < len(steps); i++ {
		step := steps[i]
		line, rerr := p.Line(config.SetupStepPrompt(step), step.Choices)
		if rerr != nil {
			return flowInputError(streams, "config", rerr)
		}
		if strings.EqualFold(strings.TrimSpace(line), "cancel") || strings.TrimSpace(line) == "/cancel" {
			fmt.Fprintln(streams.Stdout, "config cancelled")
			return 0
		}
		val := line
		if strings.TrimSpace(val) == "" {
			val = step.Def
		}
		normalized, nerr := config.NormalizeSetupValue(step.Key, val, state)
		if nerr != nil {
			fmt.Fprintf(streams.Stderr, "error: %v\n", nerr)
			i--
			continue
		}
		data[step.Key] = normalized
	}
	updated, err := svc.Update(func(c *config.Config) error {
		for _, step := range steps {
			if err := config.ApplySetupKey(c, step.Key, data[step.Key], state.Themes); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return printConfigError(streams, "we config setup", err)
	}
	var lines []string
	if len(steps) == 1 {
		step := steps[0]
		lines = append(lines, fmt.Sprintf("applied: %s=%s", step.Key, config.SetupConfigValue(updated, step.Key)))
		if step.Key == "tui-mode" || step.Key == "session-dir" {
			lines[0] += " (next start)"
		}
	} else {
		lines = append(lines, "applied: "+area.Name)
		for _, step := range steps {
			lines = append(lines, fmt.Sprintf("  %s=%s", step.Key, config.SetupConfigValue(updated, step.Key)))
		}
	}
	if updated.Redaction.Disable {
		lines = append([]string{"warning: redaction disabled; sensitive data may be sent to the LLM provider"}, lines...)
	}
	fmt.Fprintln(streams.Stdout, strings.Join(lines, "\n"))
	return 0
}

func runConfigSetupPrompt(streams IO, svc *config.Service) int {
	p := newCLIPrompter(streams)
	fmt.Fprintln(streams.Stdout, config.AreaOverview())
	for {
		line, err := p.Line("Config area (Tab=complete, Enter=select, Esc=cancel):", config.AreaPromptChoices())
		if err != nil {
			return flowInputError(streams, "config", err)
		}
		name := strings.TrimSpace(line)
		if name == "" {
			fmt.Fprintln(streams.Stdout, config.AreaOverview())
			continue
		}
		switch strings.ToLower(name) {
		case "cancel", "/cancel":
			fmt.Fprintln(streams.Stdout, "config cancelled")
			return 0
		case "show":
			cfg, err := loadSetupConfig(svc)
			if err != nil {
				return printConfigError(streams, "we config setup", err)
			}
			data, err := config.Render(cfg, "yaml", false)
			if err != nil {
				return printConfigError(streams, "we config setup", err)
			}
			if _, err := streams.Stdout.Write(data); err != nil {
				fmt.Fprintf(streams.Stderr, "we config setup: write config: %v\n", err)
				continue
			}
			continue
		case "reload":
			fmt.Fprintln(streams.Stdout, "config reloaded")
			continue
		}
		area, ok := config.LookupArea(name)
		if !ok {
			fmt.Fprintf(streams.Stderr, "error: unknown config area %q%s\navailable: %s\n",
				name, config.AreaSuggestionSuffix(name), strings.Join(config.AreaNames(), ", "))
			continue
		}
		if area.Special == "keys" {
			return runConfigSetupKeys(streams, p, nil, true, true)
		}
		if area.Special == "provider" {
			return runConfigWizardWithPrompter(streams, p, svc.Path, svc.NoComments, true)
		}
		return runSetupAreaWizard(streams, p, svc, area)
	}
}

// EOF: "config_interactive.go"
