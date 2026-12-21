// File: "config_interactive.go"

package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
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

// cliCompleter adapts the shared cliui.CompletionCycle to the line editor
// callback so repeated TAB cycles candidates without appending a space.
type cliCompleter struct {
	choices []string
	cycle   cliui.CompletionCycle
	last    string
	prefix  string
}

func (c *cliCompleter) complete(line string, cursor int) (string, int, bool) {
	cur := strings.TrimSpace(line)
	if c.last != "" && cur == c.last {
		next, _, _, ok := c.cycle.Next(c.prefix, c.choices, 1)
		if !ok {
			c.last = ""
			return line, cursor, false
		}
		c.last = next
		return next, len(next), true
	}
	c.prefix = cur
	c.cycle.Reset()
	next, _, _, ok := c.cycle.Next(cur, c.choices, 1)
	if !ok {
		c.last = ""
		return line, cursor, false
	}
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
		return printConfigError(streams, "we config models", err)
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
		if step.Key == "api-key" || step.Key == "provider-proxy" || step.Key == "proxy" {
			line, err = p.Secret(step.Prompt)
		} else {
			line, err = p.Line(step.Prompt, flow.Choices())
		}
		if err != nil {
			return flowInputError(streams, "models", err)
		}
		_, done, serr := flow.Submit(line)
		if errors.Is(serr, config.ErrFlowCancelled) {
			fmt.Fprintln(streams.Stdout, "models cancelled")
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
			return printConfigError(streams, "we config models", werr)
		}
		defaultRef := updated.DefaultModel
		if resolved, rerr := updated.Resolve(""); rerr == nil {
			defaultRef = resolved.Ref
		}
		fmt.Fprintf(streams.Stdout, "model saved: provider=%s api=%s model=%s default=%s\n",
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

// EOF: "config_interactive.go"
