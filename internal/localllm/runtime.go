// File: "runtime.go"

package localllm

import (
	"errors"
	"sync"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

// Runtime tracks the runtime we/minillm pseudo-model for one we process.
type Runtime struct {
	// agentDir is the agent data directory used to locate the model weights.
	agentDir string

	// base is the loopback base URL of the we-minillm server.
	base string

	// mu guards found, desc and cleanup.
	mu sync.Mutex

	// found is the discovered we-minillm endpoint, when known.
	found *Found

	// desc is the cached Ensure description ("running at ..." or
	// "started at ...").
	desc string

	// cleanup stops the child process started by Ensure, when any.
	cleanup func()
}

// NewRuntime returns a Runtime for agentDir that has not probed yet.
func NewRuntime(agentDir string) *Runtime {
	return &Runtime{agentDir: agentDir, base: MinillmURL()}
}

// probeLocked probes the running server and caches a positive result. The
// caller must hold r.mu.
func (r *Runtime) probeLocked() *Found {
	if r.found != nil {
		return r.found
	}
	if found := ProbeMinillm(r.base); found != nil {
		r.found = found
	}
	return r.found
}

// availableLocked reports whether we-minillm is running or installable. The
// caller must hold r.mu.
func (r *Runtime) availableLocked() bool {
	if r.probeLocked() != nil {
		return true
	}
	return FindMinillmBinary() != "" && MinillmModelPath(r.agentDir) != ""
}

// Probe performs a loopback probe of the running we-minillm server and caches
// the result. It never spawns a process.
func (r *Runtime) Probe() *Found {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.probeLocked()
}

// Available reports whether we-minillm is running or its executable and model
// weights are present. It never spawns a process.
func (r *Runtime) Available() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.availableLocked()
}

// Ensure makes the runtime we/minillm pseudo-model usable: it reuses a running
// server or spawns we-minillm, and returns a short description of the outcome
// such as "running at http://127.0.0.1:11435/v1" or
// "started at http://127.0.0.1:11435/v1". Ensure is idempotent.
func (r *Runtime) Ensure() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.desc != "" {
		return r.desc, nil
	}
	if found := r.probeLocked(); found != nil {
		r.desc = "running at " + found.BaseURL
		return r.desc, nil
	}
	found, cleanup := StartMinillm(r.agentDir, r.base)
	if found == nil {
		return "", errors.New(unavailableMessage)
	}
	r.found = found
	r.cleanup = cleanup
	r.desc = "started at " + found.BaseURL
	return r.desc, nil
}

// Register registers the runtime we/minillm pseudo-model in cfg. When the
// server was not discovered yet but is available, a placeholder endpoint on
// the configured base URL is registered so the pseudo-model can still be
// selected.
func (r *Runtime) Register(cfg *config.Config) {
	if cfg == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	found := r.found
	if found == nil && r.availableLocked() {
		// The pseudo-model is installable but not started: register a
		// placeholder on the configured base URL so it can be selected. The
		// placeholder is not cached as running, so Probe and Status keep
		// reporting the real state and Ensure still spawns the server.
		found = &Found{
			API:           llm.APIOpenAICompletions,
			BaseURL:       ensureV1(r.base),
			Model:         minillmModelID,
			ContextWindow: defaultRuntimeContextWindow,
			Source:        minillmSource,
		}
	}
	if found != nil {
		RegisterMinillm(cfg, found)
	}
}

// Status returns a one-line human-readable state of the runtime pseudo-model.
func (r *Runtime) Status() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if found := r.probeLocked(); found != nil {
		return "we/minillm: running at " + found.BaseURL + " (model " + found.Model + ")"
	}
	bin := FindMinillmBinary()
	modelPath := MinillmModelPath(r.agentDir)
	if bin != "" && modelPath != "" {
		return "we/minillm: available (not started; binary " + bin + ", weights " + modelPath + ")"
	}
	return "we/minillm: unavailable (" + unavailableMessage + ")"
}

// Close stops the child process started by Ensure. An already running
// we-minillm instance is never stopped.
func (r *Runtime) Close() {
	r.mu.Lock()
	cleanup := r.cleanup
	r.cleanup = nil
	r.found = nil
	r.desc = ""
	r.mu.Unlock()
	if cleanup != nil {
		cleanup()
	}
}

// EOF: "runtime.go"
