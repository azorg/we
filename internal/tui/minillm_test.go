// File: "minillm_test.go"

package tui

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
)

// fakeMinillm is a MinillmController test double that records calls.
type fakeMinillm struct {
	status        string
	ensureMsg     string
	ensureErr     error
	defaultRef    string
	ensureCalls   int
	registerCalls int
	registered    *config.Config
}

func (f *fakeMinillm) Status() string { return f.status }

func (f *fakeMinillm) Ensure() (string, error) {
	f.ensureCalls++
	return f.ensureMsg, f.ensureErr
}

func (f *fakeMinillm) Register(cfg *config.Config) {
	f.registerCalls++
	f.registered = cfg
}

func (f *fakeMinillm) Off() string { return f.defaultRef }

type recordedEvent struct {
	name    string
	payload map[string]any
}

func minillmTestSession(t *testing.T, ctrl MinillmController) (*session, *[]recordedEvent) {
	t.Helper()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m1": {Name: "M1"},
		}},
	}
	cfg.DefaultModel = "p1/m1"
	cfg.Normalize()
	events := &[]recordedEvent{}
	s := &session{
		opts: Options{
			WorkDir: t.TempDir(),
			Config:  cfg,
			Minillm: ctrl,
		},
		cfg:       cfg,
		mode:      core.PermissionChat,
		modelRef:  "p1/m1",
		redaction: redact.NewDefault(),
	}
	s.opts.ExtensionEvent = func(name string, payload map[string]any) {
		*events = append(*events, recordedEvent{name: name, payload: payload})
	}
	return s, events
}

func TestMinillmOnSelectsRuntimeModelWithoutPersisting(t *testing.T) {
	ctrl := &fakeMinillm{status: "idle", ensureMsg: "running at http://127.0.0.1:11435/v1"}
	for _, cmd := range []string{"/minillm", "/minillm on"} {
		s, events := minillmTestSession(t, ctrl)
		agentDir := s.agentDir()
		out := s.handleCommand(cmd)
		if out != "model: we/minillm (running at http://127.0.0.1:11435/v1)" {
			t.Fatalf("%s = %q", cmd, out)
		}
		if ctrl.ensureCalls == 0 || ctrl.registerCalls == 0 || ctrl.registered != &s.cfg {
			t.Errorf("%s: ensure=%d register=%d registered=%p want %p", cmd, ctrl.ensureCalls, ctrl.registerCalls, ctrl.registered, &s.cfg)
		}
		if s.modelRef != "we/minillm" {
			t.Errorf("%s: modelRef = %q", cmd, s.modelRef)
		}
		if len(*events) != 1 || (*events)[0].name != "model_select" {
			t.Fatalf("%s: events = %+v", cmd, *events)
		}
		payload := (*events)[0].payload
		if payload["model"] != "we/minillm" || payload["provider"] != "we" {
			t.Errorf("%s: payload = %+v", cmd, payload)
		}
		if _, err := os.Stat(config.ModelsPath(agentDir)); err == nil {
			t.Errorf("%s: models.yaml written in %s", cmd, agentDir)
		}
	}
}

func TestMinillmOnEnsureErrorLeavesModelUnchanged(t *testing.T) {
	ctrl := &fakeMinillm{status: "stopped", ensureErr: errors.New("boom")}
	s, events := minillmTestSession(t, ctrl)
	out := s.handleCommand("/minillm")
	if out != "error: minillm unavailable: boom" {
		t.Fatalf("/minillm error = %q", out)
	}
	if s.modelRef != "p1/m1" {
		t.Errorf("modelRef = %q, want p1/m1", s.modelRef)
	}
	if ctrl.registerCalls != 0 || len(*events) != 0 {
		t.Errorf("register=%d events=%+v", ctrl.registerCalls, *events)
	}
}

func TestMinillmStatusAndOff(t *testing.T) {
	ctrl := &fakeMinillm{status: "running at http://127.0.0.1:11435/v1", defaultRef: "p1/m1"}
	s, events := minillmTestSession(t, ctrl)
	if out := s.handleCommand("/minillm status"); out != ctrl.status {
		t.Fatalf("/minillm status = %q", out)
	}
	if out := s.handleCommand("/minillm off"); out != "model: p1/m1" {
		t.Fatalf("/minillm off = %q", out)
	}
	if s.modelRef != "p1/m1" {
		t.Errorf("modelRef = %q, want p1/m1", s.modelRef)
	}
	if len(*events) != 1 || (*events)[0].name != "model_select" ||
		(*events)[0].payload["model"] != "p1/m1" || (*events)[0].payload["provider"] != "p1" {
		t.Errorf("events = %+v", *events)
	}
	if ctrl.registerCalls != 0 || ctrl.ensureCalls != 0 {
		t.Errorf("status/off touched runtime: ensure=%d register=%d", ctrl.ensureCalls, ctrl.registerCalls)
	}
	// No configured default model to switch back to.
	s2, _ := minillmTestSession(t, &fakeMinillm{status: "", defaultRef: "  "})
	if out := s2.handleCommand("/minillm off"); out != "error: no configured default model to switch to (use /model <ref>)" {
		t.Fatalf("/minillm off without default = %q", out)
	}
	if s2.modelRef != "p1/m1" {
		t.Errorf("modelRef changed to %q", s2.modelRef)
	}
}

func TestMinillmUsageAndNilController(t *testing.T) {
	ctrl := &fakeMinillm{status: "idle", ensureMsg: "running"}
	s, events := minillmTestSession(t, ctrl)
	for _, cmd := range []string{"/minillm bogus", "/minillm on extra", "/minillm status extra", "/minillm off extra"} {
		if out := s.handleCommand(cmd); out != "error: usage: /minillm [on|status|off]" {
			t.Errorf("%s = %q", cmd, out)
		}
	}
	if s.modelRef != "p1/m1" || ctrl.ensureCalls != 0 || len(*events) != 0 {
		t.Errorf("usage error changed state: modelRef=%q ensure=%d events=%+v", s.modelRef, ctrl.ensureCalls, *events)
	}
	sNil, _ := minillmTestSession(t, nil)
	if out := sNil.handleCommand("/minillm"); out != "error: minillm is not available in this session" {
		t.Errorf("nil controller = %q", out)
	}
	if out := sNil.handleCommand("/minillm status"); out != "error: minillm is not available in this session" {
		t.Errorf("nil controller status = %q", out)
	}
}

func TestMinillmRegisteredSyntaxAndNoPickerPollution(t *testing.T) {
	ctrl := &fakeMinillm{status: "idle", ensureMsg: "running"}
	s, _ := minillmTestSession(t, ctrl)
	spec, ok := s.lookupCommand("/minillm")
	if !ok {
		t.Fatal("/minillm not registered")
	}
	if spec.Category != "Models/settings" || spec.Usage != "/minillm [on|status|off]" {
		t.Errorf("spec = %+v", spec)
	}
	if len(spec.Args) == 0 {
		t.Fatalf("/minillm has no argument hints")
	}
	values := map[string]bool{}
	for _, it := range spec.Args[0].Values(s, nil) {
		values[it.Value] = true
	}
	for _, want := range []string{"on", "status", "off"} {
		if !values[want] {
			t.Errorf("/minillm completions missing %q: %v", want, values)
		}
	}
	// The runtime pseudo-model is not a configured model: /model completion
	// and the model picker must not offer it.
	s.editBuffer = []rune("/model ")
	s.cursor = len(s.editBuffer)
	s.stopCompletionCycle()
	for _, it := range s.computeCompletions() {
		if it.Value == "we/minillm" {
			t.Errorf("/model completion offered runtime model: %v", it)
		}
	}
	for _, m := range s.filteredModels() {
		if m.Ref == "we/minillm" {
			t.Errorf("filteredModels offered runtime model: %+v", m)
		}
	}
}

func TestMinillmReloadConfigReRegistersRuntime(t *testing.T) {
	ctrl := &fakeMinillm{status: "idle", ensureMsg: "running"}
	s, _ := minillmTestSession(t, ctrl)
	out := s.reloadConfig()
	if strings.HasPrefix(out, "error:") {
		t.Fatalf("reloadConfig = %q", out)
	}
	if ctrl.registerCalls != 1 || ctrl.registered != &s.cfg {
		t.Errorf("reload register=%d registered=%p want %p", ctrl.registerCalls, ctrl.registered, &s.cfg)
	}
}

// EOF: "minillm_test.go"
