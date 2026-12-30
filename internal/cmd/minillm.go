// File: "minillm.go"

package cmd

import (
	"context"
	"errors"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/localllm"
	"github.com/azorg/we/internal/tui"
)

// minillmApp implements the `we minillm [status]` applet: it reports the
// availability of the runtime we/minillm pseudo-model and never starts
// we-minillm.
type minillmApp struct{}

// Name implements App.
func (minillmApp) Name() string { return "minillm" }

// Description implements App.
func (minillmApp) Description() string { return "show the runtime we/minillm pseudo-model status" }

// Run implements App.
func (minillmApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "minillm", args); handled {
		return code
	}
	if len(args) > 1 || (len(args) == 1 && args[0] != "status") {
		outWriteln(streams.Stderr, "usage: we minillm [status]")
		return 2
	}
	rt := localllm.NewRuntime(config.DefaultDir())
	outWriteln(streams.Stdout, rt.Status())
	if rt.Available() {
		return 0
	}
	return 1
}

// minillmController adapts localllm.Runtime to tui.MinillmController for the
// interactive session: it probes or starts we-minillm, registers the runtime
// provider in a config and resolves the configured default after /minillm off.
type minillmController struct {
	// rt is the per-process runtime state of the we/minillm pseudo-model.
	rt *localllm.Runtime

	// workDir is the current workspace used to reload the session config.
	workDir string

	// trustedProject reports whether project resources of workDir are trusted.
	trustedProject bool
}

var _ tui.MinillmController = (*minillmController)(nil)

// Status reports we/minillm availability without starting a process.
func (m *minillmController) Status() string {
	if m == nil || m.rt == nil {
		return "we/minillm: unavailable"
	}
	return m.rt.Status()
}

// Ensure probes a running we-minillm or starts it and returns a short
// description of the outcome.
func (m *minillmController) Ensure() (string, error) {
	if m == nil || m.rt == nil {
		return "", errors.New("we-minillm is not available")
	}
	return m.rt.Ensure()
}

// Register adds the runtime we provider to cfg when we/minillm is available.
func (m *minillmController) Register(cfg *config.Config) {
	if m == nil || m.rt == nil {
		return
	}
	m.rt.Register(cfg)
}

// Off returns the configured default model after /minillm off. A runtime
// we/minillm default returns "" so the TUI reports a missing default model.
func (m *minillmController) Off() string {
	if m == nil || m.rt == nil {
		return ""
	}
	cfg, err := config.LoadWorkspace("", m.workDir, m.trustedProject)
	if err != nil {
		return ""
	}
	m.rt.Register(&cfg)
	ref, err := cfg.DefaultModelRef()
	if err != nil {
		return ""
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if prov, _, _, perr := config.ParseModelRef(ref); perr == nil {
		if prov == localllm.RuntimeProviderName || cfg.IsRuntimeProvider(prov) {
			return ""
		}
	}
	return ref
}

// isRuntimeMinillmRef reports whether ref selects the runtime we/minillm
// pseudo-model (an explicit we/minillm reference or the reserved we provider).
func isRuntimeMinillmRef(ref string) bool {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return false
	}
	if strings.HasPrefix(ref, localllm.RuntimeRef) {
		return true
	}
	if prov, _, _, err := config.ParseModelRef(ref); err == nil {
		return prov == localllm.RuntimeProviderName
	}
	return false
}

// EOF: "minillm.go"
