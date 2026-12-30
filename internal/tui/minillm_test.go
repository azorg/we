// File: "minillm_test.go"

package tui

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
)

// fakeMinillm is a MinillmController test double that records calls.
type fakeMinillm struct {
	status            string
	ensureMsg         string
	ensureErr         error
	defaultRef        string
	ensureCalls       int
	registerCalls     int
	registered        *config.Config
	contextWindow     int
	full              bool
	needsDownload     bool
	models            []MinillmModel
	downloadPath      string
	downloadErr       error
	downloadCalls     int
	lastDownloadModel string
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

func (f *fakeMinillm) SetOptions(contextWindow int, full bool) {
	f.contextWindow = contextWindow
	f.full = full
}

func (f *fakeMinillm) Full() bool { return f.full }

func (f *fakeMinillm) NeedsDownload() bool { return f.needsDownload }

func (f *fakeMinillm) Models() []MinillmModel { return f.models }

func (f *fakeMinillm) Download(_ context.Context, modelID string, progress func(string)) (string, error) {
	f.downloadCalls++
	f.lastDownloadModel = modelID
	if progress != nil {
		progress("we-minillm: downloaded 1.0 / 2.0 MB")
	}
	if f.downloadErr != nil {
		return "", f.downloadErr
	}
	if f.downloadPath != "" {
		return f.downloadPath, nil
	}
	return "/tmp/model.gguf", nil
}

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
	for _, cmd := range []string{"/minillm bogus", "/minillm on extra", "/minillm status extra", "/minillm off extra", "/minillm --bogus", "/minillm -c", "/minillm -c 12"} {
		want := "error: usage: /minillm [on|status|off] [-c N|--context N] [--full]"
		if strings.HasSuffix(cmd, " 12") {
			want = "error: context must be an integer in 512..32768"
		}
		if out := s.handleCommand(cmd); out != want {
			t.Errorf("%s = %q, want %q", cmd, out, want)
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
	if spec.Category != "Models/settings" || spec.Usage != "/minillm [on|status|off] [-c N|--context N] [--full]" {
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

func TestMinillmContextAndFullFlags(t *testing.T) {
	ctrl := &fakeMinillm{status: "idle", ensureMsg: "running at http://127.0.0.1:11435/v1"}
	s, _ := minillmTestSession(t, ctrl)
	if out := s.handleCommand("/minillm -c 8192"); !strings.HasPrefix(out, "model: we/minillm") {
		t.Fatalf("/minillm -c 8192 = %q", out)
	}
	if ctrl.contextWindow != 8192 || ctrl.full {
		t.Errorf("options = context %d full %v, want 8192/false", ctrl.contextWindow, ctrl.full)
	}
	if out := s.handleCommand("/minillm on --context=16384 --full"); !strings.HasPrefix(out, "model: we/minillm") {
		t.Fatalf("/minillm on --context --full = %q", out)
	}
	if ctrl.contextWindow != 16384 || !ctrl.full {
		t.Errorf("options = context %d full %v, want 16384/true", ctrl.contextWindow, ctrl.full)
	}
	if out := s.handleCommand("/minillm --full"); ctrl.contextWindow != 0 || !ctrl.full {
		t.Errorf("/minillm --full: out=%q context=%d full=%v", out, ctrl.contextWindow, ctrl.full)
	}
}

func TestMinillmOfferDownloadSync(t *testing.T) {
	ctrl := &fakeMinillm{
		status:        "idle",
		ensureErr:     errors.New("not started"),
		ensureMsg:     "started at http://127.0.0.1:11435/v1",
		needsDownload: true,
		models: []MinillmModel{
			{ID: "qwen3-0.6b", Filename: "Qwen3-0.6B-Q4_K_M.gguf", Size: 396705472, Default: true},
			{ID: "qwen3-1.7b", Filename: "Qwen3-1.7B-Q4_K_M.gguf", Size: 1107409472},
		},
		downloadPath: "/tmp/Qwen3-0.6B-Q4_K_M.gguf",
	}
	s, events := minillmTestSession(t, ctrl)
	out := s.handleCommand("/minillm")
	if !strings.Contains(out, "confirm:") || !strings.Contains(out, "qwen3-0.6b") || s.minillmOffer == nil {
		t.Fatalf("/minillm offer = %q", out)
	}
	if out := s.answerMinillmDownload("maybe"); !strings.Contains(out, "Please answer y") {
		t.Fatalf("invalid answer = %q", out)
	}
	// Answer with the number of the larger model.
	ctrl.ensureErr = nil
	out = s.answerMinillmDownload("2")
	if ctrl.downloadCalls != 1 || ctrl.lastDownloadModel != "qwen3-1.7b" {
		t.Errorf("download calls=%d model=%q, want 1/qwen3-1.7b", ctrl.downloadCalls, ctrl.lastDownloadModel)
	}
	if !strings.Contains(out, "downloaded model:") || !strings.Contains(out, "model: we/minillm") {
		t.Errorf("answer output = %q", out)
	}
	if s.modelRef != "we/minillm" || len(*events) == 0 {
		t.Errorf("modelRef=%q events=%+v", s.modelRef, *events)
	}
	if s.setupIncomplete {
		t.Error("setupIncomplete = true after /minillm selected a working runtime model")
	}
}

func TestMinillmOfferDownloadActivateAndCancel(t *testing.T) {
	ctrl := &fakeMinillm{
		status:        "idle",
		ensureMsg:     "running at http://127.0.0.1:11435/v1",
		ensureErr:     errors.New("not started"),
		needsDownload: true,
		models:        []MinillmModel{{ID: "qwen3-0.6b", Size: 396705472, Default: true}},
		downloadPath:  "/tmp/Qwen3-0.6B-Q4_K_M.gguf",
	}
	s, events := minillmTestSession(t, ctrl)
	if out := s.handleCommand("/minillm -c 8192"); !strings.Contains(out, "confirm:") {
		t.Fatalf("/minillm offer = %q", out)
	}
	ctrl.ensureErr = nil
	out := s.answerMinillmDownload("y")
	if !strings.Contains(out, "downloaded model:") || !strings.Contains(out, "model: we/minillm") {
		t.Fatalf("answer = %q", out)
	}
	if s.modelRef != "we/minillm" || ctrl.contextWindow != 8192 || ctrl.lastDownloadModel == "" {
		t.Errorf("activation: modelRef=%q context=%d model=%q", s.modelRef, ctrl.contextWindow, ctrl.lastDownloadModel)
	}
	if len(*events) == 0 || (*events)[0].name != "model_select" {
		t.Errorf("events = %+v", *events)
	}
	// Decline the offer.
	s2, _ := minillmTestSession(t, &fakeMinillm{status: "idle", ensureErr: errors.New("x"), needsDownload: true})
	if out := s2.handleCommand("/minillm"); !strings.Contains(out, "confirm:") {
		t.Fatalf("offer = %q", out)
	}
	if out := s2.answerMinillmDownload("n"); !strings.Contains(out, "skipped") {
		t.Errorf("decline = %q", out)
	}
	// Download failure is reported without changing the model.
	s3, _ := minillmTestSession(t, &fakeMinillm{status: "idle", ensureErr: errors.New("x"), needsDownload: true, downloadErr: errors.New("boom")})
	s3.handleCommand("/minillm")
	if out := s3.answerMinillmDownload("y"); !strings.Contains(out, "error: minillm download: boom") {
		t.Errorf("failure = %q", out)
	}
	if s3.modelRef == "we/minillm" {
		t.Error("model changed after failed download")
	}
}

func TestMinillmOfferDownloadAsyncAndFinish(t *testing.T) {
	ctrl := &fakeMinillm{
		status:        "idle",
		ensureMsg:     "running at http://127.0.0.1:11435/v1",
		ensureErr:     errors.New("not started"),
		needsDownload: true,
		models:        []MinillmModel{{ID: "qwen3-0.6b", Size: 396705472, Default: true}},
		downloadPath:  "/tmp/Qwen3-0.6B-Q4_K_M.gguf",
	}
	s, _ := minillmTestSession(t, ctrl)
	s.execDone = make(chan execOutcome, 1)
	s.handleCommand("/minillm")
	ctrl.ensureErr = nil
	out := s.answerMinillmDownload("y")
	if !strings.Contains(out, "downloading we/minillm model") || s.minillmRun == nil {
		t.Fatalf("async start = %q", out)
	}
	if footer := s.minillmDownloadFooter(80); footer == "" {
		t.Error("download footer is empty")
	}
	select {
	case <-s.minillmProgressChan():
	case <-time.After(2 * time.Second):
		t.Fatal("no download progress line")
	}
	select {
	case res := <-s.minillmDone():
		s.finishMinillmDownload(res)
	case <-time.After(2 * time.Second):
		t.Fatal("download did not finish")
	}
	if s.minillmRun != nil || s.modelRef != "we/minillm" {
		t.Errorf("after finish: run=%v modelRef=%q", s.minillmRun, s.modelRef)
	}
}

// EOF: "minillm_test.go"
