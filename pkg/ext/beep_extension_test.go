// File: "beep_extension_test.go"

package ext

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// beepExtensionDir is the bundled Lua extension under test.
const beepExtensionDir = "../../extensions/beep"

// beepExpectedWAVSHA256 is the SHA-256 of the generated beep.wav (two 880 Hz
// tones, 0.16 s each, 0.18 s gap, 44.1 kHz mono 16-bit PCM, 44,144 bytes).
const beepExpectedWAVSHA256 = "3ad610cd176bfca94c070b1e46e9e344ee4c293fbb1fb472947c72ec5e21c824"

// beepExpectedPipSHA256 is the SHA-256 of the generated pip.wav (one 1320 Hz
// tone, 0.16 s, 44.1 kHz mono 16-bit PCM, 14,156 bytes).
const beepExpectedPipSHA256 = "b912dba9d09d940643ce4cd66a3e648001b37f21908204946c98ea16945a5416"

// beepHarness runs the bundled Lua extension with stubbed paplay and storage.
type beepHarness struct {
	t          *testing.T
	rt         *LuaRuntime
	runtimeDir string
	logPath    string
	store      map[string]any
}

// newBeepHarness loads extensions/beep with a temporary runtime directory,
// stubbed paplay in PATH, and in-memory storage preloaded with initial.
func newBeepHarness(t *testing.T, initial map[string]any) *beepHarness {
	t.Helper()
	manifestPath := ManifestPath(beepExtensionDir)
	m, err := LoadManifest(manifestPath)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if ds := Validate(m); len(ds) != 0 {
		t.Fatalf("manifest diagnostics: %+v", ds)
	}
	runtimeDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "paplay.log")
	stubDir := t.TempDir()
	stub := fmt.Sprintf(`#!/bin/sh
{
  printf 'ARGS:'
  for a in "$@"; do printf ' [%%s]' "$a"; done
  printf '\n'
} >> '%s'
exit 0
`, strings.ReplaceAll(logPath, "'", `'\''`))
	if err := os.WriteFile(filepath.Join(stubDir, "paplay"), []byte(stub), 0o755); err != nil {
		t.Fatalf("write paplay stub: %v", err)
	}
	t.Setenv("PATH", stubDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("PULSE_SERVER", "")
	store := map[string]any{}
	for k, v := range initial {
		store[k] = v
	}
	// The bundled manifest permits /run/user; the test redirects the same
	// fs.read/fs.write permission to its temporary runtime directory.
	m.Permissions["fs"] = map[string]any{
		"read":  []any{runtimeDir},
		"write": []any{runtimeDir},
	}
	caps := LuaCapabilities{
		StorageGet: func(key string) (any, bool, error) {
			v, ok := store[key]
			return v, ok, nil
		},
		StorageSet: func(key string, value any) error {
			store[key] = value
			return nil
		},
	}
	rt, err := StartLua(beepExtensionDir, m, LuaOptions{
		Timeout:      2 * time.Second,
		WorkDir:      t.TempDir(),
		Capabilities: caps,
	})
	if err != nil {
		t.Fatalf("StartLua: %v", err)
	}
	t.Cleanup(func() {
		_ = rt.Shutdown(context.Background())
	})
	return &beepHarness{t: t, rt: rt, runtimeDir: runtimeDir, logPath: logPath, store: store}
}

// register calls the extension register() and returns its registration.
func (h *beepHarness) register() Registration {
	h.t.Helper()
	reg, err := h.rt.Register(context.Background())
	if err != nil {
		h.t.Fatalf("Register: %v", err)
	}
	return reg
}

// invoke calls beep_test and returns the decoded JSON result.
func (h *beepHarness) invoke() map[string]any {
	h.t.Helper()
	return h.invokeArgs(map[string]any{})
}

// invokeArgs calls beep_test with args and returns the decoded JSON result.
func (h *beepHarness) invokeArgs(args map[string]any) map[string]any {
	h.t.Helper()
	raw, err := h.rt.Invoke(context.Background(), "beep_test", args)
	if err != nil {
		h.t.Fatalf("Invoke(beep_test): %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		h.t.Fatalf("decode invoke result %s: %v", raw, err)
	}
	return out
}

// paplayLog returns the stub paplay invocation log.
func (h *beepHarness) paplayLog() string {
	h.t.Helper()
	data, err := os.ReadFile(h.logPath)
	if err != nil && !os.IsNotExist(err) {
		h.t.Fatalf("read paplay log: %v", err)
	}
	return string(data)
}

// clearPaplayLog removes the stub paplay log before the next invocation.
func (h *beepHarness) clearPaplayLog() {
	h.t.Helper()
	if err := os.Remove(h.logPath); err != nil && !os.IsNotExist(err) {
		h.t.Fatalf("remove paplay log: %v", err)
	}
}

// TestBeepExtensionManifest verifies the bundled manifest permissions and
// hook declaration.
func TestBeepExtensionManifest(t *testing.T) {
	m, err := LoadManifest(ManifestPath(beepExtensionDir))
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if ds := Validate(m); len(ds) != 0 {
		t.Fatalf("Validate diagnostics: %+v", ds)
	}
	if m.Runtime != "lua" || m.Entry != "main.lua" {
		t.Fatalf("runtime=%q entry=%q", m.Runtime, m.Entry)
	}
	if got := permissionStrings(m.Permissions["exec"]); !containsString(got, "paplay") {
		t.Errorf("exec permissions = %v, want paplay", got)
	}
	if got := permissionStrings(m.Permissions["secrets"]); !containsString(got, "XDG_RUNTIME_DIR") || !containsString(got, "PULSE_SERVER") {
		t.Errorf("secrets permissions = %v", got)
	}
	fsPerms, ok := m.Permissions["fs"].(map[string]any)
	if !ok {
		t.Fatalf("fs permissions = %#v, want mapping", m.Permissions["fs"])
	}
	for _, kind := range []string{"read", "write"} {
		if got := permissionStrings(fsPerms[kind]); !containsString(got, "/run/user") {
			t.Errorf("fs.%s permissions = %v, want /run/user", kind, got)
		}
	}
	if storage, ok := m.Permissions["storage"].(bool); !ok || !storage {
		t.Errorf("storage permission = %#v, want true", m.Permissions["storage"])
	}
	if got := permissionStrings(m.Provides["hooks"]); !containsString(got, "agent_settled") || !containsString(got, "subagent_end") {
		t.Errorf("provides.hooks = %v, want agent_settled and subagent_end", got)
	}
}

// TestBeepExtensionRegisterAndDefaults checks register() hooks, default
// parameter seeding, and that register does not generate beep.wav yet.
func TestBeepExtensionRegisterAndDefaults(t *testing.T) {
	h := newBeepHarness(t, nil)
	reg := h.register()
	if len(reg.Tools) != 1 {
		t.Fatalf("tools = %+v, want beep_test", reg.Tools)
	}
	tool, ok := reg.Tools[0].(map[string]any)
	if !ok || fmt.Sprint(tool["name"]) != "beep_test" {
		t.Fatalf("tools = %+v, want beep_test", reg.Tools)
	}
	if !containsString(permissionStrings(reg.Hooks), "agent_settled") || !containsString(permissionStrings(reg.Hooks), "subagent_end") {
		t.Fatalf("hooks = %v, want agent_settled and subagent_end", reg.Hooks)
	}
	for key, want := range map[string]string{
		"volume":               "65536",
		"client_name":          "we-beep",
		"fallback_runtime_dir": "/run/user/1000",
		"sound_relpath":        "beep.wav",
		"pip_relpath":          "pip.wav",
	} {
		if got := fmt.Sprint(h.store[key]); got != want {
			t.Errorf("seeded parameter %s = %q, want %q", key, got, want)
		}
	}
	for _, name := range []string{"beep.wav", "pip.wav"} {
		if _, err := os.Stat(filepath.Join(h.runtimeDir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s created by register: stat err=%v", name, err)
		}
	}
}

// TestBeepExtensionInvokeGeneratesWAVAndPlays checks the first beep_test call
// generates the exact WAV bytes and invokes paplay with the expected args.
func TestBeepExtensionInvokeGeneratesWAVAndPlays(t *testing.T) {
	h := newBeepHarness(t, nil)
	h.register()
	wavPath := filepath.Join(h.runtimeDir, "beep.wav")
	if _, err := os.Stat(wavPath); !os.IsNotExist(err) {
		t.Fatalf("beep.wav exists before beep_test: %v", err)
	}

	out := h.invoke()
	if out["beeped"] != true {
		t.Fatalf("invoke result = %v, want beeped=true", out)
	}
	data, err := os.ReadFile(wavPath)
	if err != nil {
		t.Fatalf("read generated beep.wav: %v", err)
	}
	if len(data) != 44144 {
		t.Fatalf("beep.wav size = %d, want 44144", len(data))
	}
	if !bytes.HasPrefix(data, []byte("RIFF")) || !bytes.Contains(data[:16], []byte("WAVE")) {
		t.Fatalf("beep.wav header = %q", data[:16])
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != beepExpectedWAVSHA256 {
		t.Fatalf("beep.wav sha256 = %s, want %s", got, beepExpectedWAVSHA256)
	}

	log := h.paplayLog()
	if got := strings.Count(log, "ARGS:"); got != 1 {
		t.Fatalf("paplay calls = %d, want 1: %s", got, log)
	}
	for _, want := range []string{
		"[--server=unix:" + filepath.Join(h.runtimeDir, "pulse", "native") + "]",
		"[--client-name=we-beep]",
		"[--volume=65536]",
		"[" + wavPath + "]",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("paplay log missing %q: %s", want, log)
		}
	}
}

// TestBeepExtensionReusesExistingWAV checks an existing beep.wav (at least
// the WAV header size) is not regenerated or overwritten.
func TestBeepExtensionReusesExistingWAV(t *testing.T) {
	h := newBeepHarness(t, nil)
	h.register()
	wavPath := filepath.Join(h.runtimeDir, "beep.wav")
	sentinel := bytes.Repeat([]byte{0xAA}, 64)
	if err := os.WriteFile(wavPath, sentinel, 0o644); err != nil {
		t.Fatalf("write sentinel beep.wav: %v", err)
	}
	out := h.invoke()
	if out["beeped"] != true {
		t.Fatalf("invoke result = %v", out)
	}
	got, err := os.ReadFile(wavPath)
	if err != nil {
		t.Fatalf("read beep.wav: %v", err)
	}
	if !bytes.Equal(got, sentinel) {
		t.Fatalf("existing beep.wav was overwritten (len=%d)", len(got))
	}
	if !strings.Contains(h.paplayLog(), "["+wavPath+"]") {
		t.Fatalf("paplay log = %s", h.paplayLog())
	}
}

// TestBeepExtensionParameters checks stored parameters drive paplay and the
// generated file name.
func TestBeepExtensionParameters(t *testing.T) {
	h := newBeepHarness(t, map[string]any{
		"volume":        float64(32768),
		"client_name":   "custom-beep",
		"sound_relpath": "custom.wav",
	})
	t.Setenv("PULSE_SERVER", "unix:/tmp/pulse-test")
	h.register()
	h.invoke()
	customPath := filepath.Join(h.runtimeDir, "custom.wav")
	if _, err := os.Stat(customPath); err != nil {
		t.Fatalf("custom.wav missing: %v", err)
	}
	log := h.paplayLog()
	for _, want := range []string{
		"[--server=unix:/tmp/pulse-test]",
		"[--client-name=custom-beep]",
		"[--volume=32768]",
		"[" + customPath + "]",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("paplay log missing %q: %s", want, log)
		}
	}
}

// TestBeepExtensionVolumeClamp checks volume values outside 0..65536 are
// clamped before being passed to paplay.
func TestBeepExtensionVolumeClamp(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value float64
		want  string
	}{
		{name: "high", value: 70000, want: "[--volume=65536]"},
		{name: "low", value: -10, want: "[--volume=0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newBeepHarness(t, map[string]any{"volume": tc.value})
			h.register()
			h.invoke()
			if log := h.paplayLog(); !strings.Contains(log, tc.want) {
				t.Errorf("paplay log missing %s: %s", tc.want, log)
			}
		})
	}
}

// TestBeepExtensionAgentSettledEvent checks playback is driven by
// agent_settled (all work finished) and never by agent_end (a low-level run
// end that may be followed by retry/continuation/follow-up work).
func TestBeepExtensionAgentSettledEvent(t *testing.T) {
	h := newBeepHarness(t, nil)
	h.register()
	if err := h.rt.Event(context.Background(), "tool_result", map[string]any{"tool": "noop"}); err != nil {
		t.Fatalf("Event(tool_result): %v", err)
	}
	if err := h.rt.Event(context.Background(), "agent_end", map[string]any{"model": "m1", "error": false}); err != nil {
		t.Fatalf("Event(agent_end): %v", err)
	}
	if log := h.paplayLog(); log != "" {
		t.Fatalf("paplay called for unrelated event or agent_end: %s", log)
	}
	if _, err := os.Stat(filepath.Join(h.runtimeDir, "beep.wav")); !os.IsNotExist(err) {
		t.Fatalf("beep.wav created by agent_end: stat err=%v", err)
	}
	if err := h.rt.Event(context.Background(), "agent_settled", map[string]any{"model": "m1", "reason": "completed"}); err != nil {
		t.Fatalf("Event(agent_settled): %v", err)
	}
	log := h.paplayLog()
	if got := strings.Count(log, "ARGS:"); got != 1 {
		t.Fatalf("paplay calls on agent_settled = %d, want 1: %s", got, log)
	}
	if _, err := os.Stat(filepath.Join(h.runtimeDir, "beep.wav")); err != nil {
		t.Fatalf("beep.wav not generated by agent_settled: %v", err)
	}
}

// TestBeepExtensionSubagentEndEvent checks the subagent_end hook plays one
// short single-tone pip per finished subagent (pip.wav) and leaves the
// completion beep for agent_settled.
func TestBeepExtensionSubagentEndEvent(t *testing.T) {
	h := newBeepHarness(t, nil)
	h.register()
	for i := 1; i <= 2; i++ {
		if err := h.rt.Event(context.Background(), "subagent_end", map[string]any{
			"agent_id": "s" + fmt.Sprint(i), "agent_role": "helper", "id": "s" + fmt.Sprint(i),
			"role": "helper", "status": "done", "step": 1, "max_steps": 10,
		}); err != nil {
			t.Fatalf("Event(subagent_end): %v", err)
		}
	}
	pipPath := filepath.Join(h.runtimeDir, "pip.wav")
	if _, err := os.Stat(filepath.Join(h.runtimeDir, "beep.wav")); !os.IsNotExist(err) {
		t.Fatalf("beep.wav created by subagent_end: stat err=%v", err)
	}
	log := h.paplayLog()
	if got := strings.Count(log, "ARGS:"); got != 2 {
		t.Fatalf("paplay calls on two subagent_end = %d, want 2: %s", got, log)
	}
	if strings.Contains(log, "["+filepath.Join(h.runtimeDir, "beep.wav")+"]") {
		t.Fatalf("subagent_end played the completion beep: %s", log)
	}
	if got := strings.Count(log, "["+pipPath+"]"); got != 2 {
		t.Fatalf("paplay pip args = %d, want 2: %s", got, log)
	}
	data, err := os.ReadFile(pipPath)
	if err != nil {
		t.Fatalf("read generated pip.wav: %v", err)
	}
	if len(data) != 14156 {
		t.Fatalf("pip.wav size = %d, want 14156", len(data))
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != beepExpectedPipSHA256 {
		t.Fatalf("pip.wav sha256 = %s, want %s", got, beepExpectedPipSHA256)
	}
	h.clearPaplayLog()
	if err := h.rt.Event(context.Background(), "agent_settled", map[string]any{"model": "m1", "reason": "completed"}); err != nil {
		t.Fatalf("Event(agent_settled): %v", err)
	}
	log = h.paplayLog()
	if got := strings.Count(log, "ARGS:"); got != 1 {
		t.Fatalf("paplay calls on agent_settled = %d, want 1: %s", got, log)
	}
	if !strings.Contains(log, "["+filepath.Join(h.runtimeDir, "beep.wav")+"]") {
		t.Fatalf("agent_settled did not play beep.wav: %s", log)
	}
}

// TestBeepExtensionInvokeSubagentPip checks beep_test with sound=subagent
// plays the single-tone pip used by the subagent_end hook.
func TestBeepExtensionInvokeSubagentPip(t *testing.T) {
	h := newBeepHarness(t, nil)
	h.register()
	out := h.invokeArgs(map[string]any{"sound": "subagent"})
	if out["beeped"] != true || out["sound"] != "subagent" {
		t.Fatalf("invoke result = %v, want beeped=true sound=subagent", out)
	}
	pipPath := filepath.Join(h.runtimeDir, "pip.wav")
	data, err := os.ReadFile(pipPath)
	if err != nil {
		t.Fatalf("read generated pip.wav: %v", err)
	}
	if len(data) != 14156 {
		t.Fatalf("pip.wav size = %d, want 14156", len(data))
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != beepExpectedPipSHA256 {
		t.Fatalf("pip.wav sha256 = %s, want %s", got, beepExpectedPipSHA256)
	}
	if _, err := os.Stat(filepath.Join(h.runtimeDir, "beep.wav")); !os.IsNotExist(err) {
		t.Fatalf("beep.wav created by subagent pip: stat err=%v", err)
	}
	log := h.paplayLog()
	if got := strings.Count(log, "ARGS:"); got != 1 {
		t.Fatalf("paplay calls = %d, want 1: %s", got, log)
	}
	if !strings.Contains(log, "["+pipPath+"]") {
		t.Fatalf("paplay log missing pip.wav: %s", log)
	}
}

// permissionStrings accepts a permission value and returns its string items.
func permissionStrings(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			out = append(out, fmt.Sprint(item))
		}
		return out
	}
	return nil
}

// containsString reports whether list contains want.
func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// EOF: "beep_extension_test.go"
