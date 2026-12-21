// File: "sound_test.go"

package e2e

import (
	"encoding/binary"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const soundNotifyFixture = "sound-notify"

// writeSoundBeepWAV writes the double beep fixture (880 Hz, 2x160 ms + 180 ms gap).
func writeSoundBeepWAV(path string) error {
	const (
		rate = 44100
		dur  = 0.16
		gap  = 0.18
		freq = 880.0
		amp  = 12000.0
	)
	fade := 0.005
	fr := int(float64(rate) * fade)
	tone := func(dst []int16) []int16 {
		n := int(rate * dur)
		for k := 0; k < n; k++ {
			env := 1.0
			if k < fr {
				env = float64(k) / float64(fr)
			} else if k > n-fr {
				env = float64(n-k) / float64(fr)
			}
			dst = append(dst, int16(amp*env*math.Sin(2*math.Pi*freq*float64(k)/rate)))
		}
		return dst
	}
	frames := make([]int16, 0, 2*int(rate*dur)+int(rate*gap))
	frames = tone(frames)
	frames = append(frames, make([]int16, int(rate*gap))...)
	frames = tone(frames)
	dataSize := len(frames) * 2
	buf := make([]byte, 0, 44+dataSize)
	buf = append(buf, "RIFF"...)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(36+dataSize))
	buf = append(buf, "WAVEfmt "...)
	buf = binary.LittleEndian.AppendUint32(buf, 16)
	buf = binary.LittleEndian.AppendUint16(buf, 1)
	buf = binary.LittleEndian.AppendUint16(buf, 1)
	buf = binary.LittleEndian.AppendUint32(buf, rate)
	buf = binary.LittleEndian.AppendUint32(buf, rate*2)
	buf = binary.LittleEndian.AppendUint16(buf, 2)
	buf = binary.LittleEndian.AppendUint16(buf, 16)
	buf = append(buf, "data"...)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(dataSize))
	for _, s := range frames {
		buf = binary.LittleEndian.AppendUint16(buf, uint16(s))
	}
	return os.WriteFile(path, buf, 0o644)
}

// writePaplayStub installs a fake paplay that records argv and env to logPath.
func writePaplayStub(t *testing.T, dir, logPath string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	quoted := strings.ReplaceAll(logPath, "'", `'\''`)
	script := fmt.Sprintf(`#!/bin/sh
{
  printf 'ARGS:'
  for a in "$@"; do printf ' [%%s]' "$a"; done
  printf '\nCWD=%%s\n' "$PWD"
  printf 'CHILD_ENV: HOME=%%s TMPDIR=%%s XDG_RUNTIME_DIR=%%s PULSE_SERVER=%%s LANG=%%s\n' "$HOME" "$TMPDIR" "$XDG_RUNTIME_DIR" "$PULSE_SERVER" "$LANG"
} >> '%s'
exit 0
`, quoted)
	path := filepath.Join(dir, "paplay")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// case017 verifies a Lua agent_settled extension playing a beep via PulseAudio.
func case017(r *runner) (string, error) {
	if _, err := exec.LookPath("sh"); err != nil {
		return "", skipErr{reason: "sh not found"}
	}
	agentDir := filepath.Join(r.home, ".we")
	extDir := filepath.Join(agentDir, "ext", "beep")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		return "", err
	}
	for _, name := range []string{"manifest.yaml", "main.lua"} {
		data, err := os.ReadFile(filepath.Join("testdata", soundNotifyFixture, name))
		if err != nil {
			return "", fmt.Errorf("fixture %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(extDir, name), data, 0o644); err != nil {
			return "", err
		}
	}
	beepWAV := filepath.Join(extDir, "beep.wav")
	if err := writeSoundBeepWAV(beepWAV); err != nil {
		return "", err
	}
	pipWAV := filepath.Join(extDir, "pip.wav")
	if err := writeSoundBeepWAV(pipWAV); err != nil {
		return "", err
	}
	runtimeDir := filepath.Join(r.root, "runtime")
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		return "", err
	}
	logPath := filepath.Join(r.root, "paplay.log")
	stubDir := filepath.Join(r.root, "stubbin")
	writePaplayStub(r.t, stubDir, logPath)
	extra := map[string]string{
		"HOME":            r.home,
		"WE_AGENT_DIR":    agentDir,
		"XDG_RUNTIME_DIR": runtimeDir,
		"PULSE_SERVER":    "",
		"PATH":            stubDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}

	res := r.runRaw(r.ws, "", extra, "ext", "lint", extDir)
	if err := mustCode(res, 0, "ext lint"); err != nil {
		return "", err
	}
	res = r.runRaw(r.ws, "", extra, "ext", "test", extDir)
	if err := mustCode(res, 0, "ext test"); err != nil {
		return "", err
	}
	res = r.runRaw(r.ws, "", extra, "ext", "invoke", extDir, "beep_test", "{}")
	if err := mustCode(res, 0, "ext invoke"); err != nil {
		return "", err
	}
	if !strings.Contains(res.Stdout, `"beeped":true`) {
		return "", fmt.Errorf("ext invoke output = %q", res.Stdout)
	}
	invokeLog, err := os.ReadFile(logPath)
	if err != nil {
		return "", fmt.Errorf("paplay stub log after invoke: %w", err)
	}
	serverArg := "--server=unix:" + filepath.Join(runtimeDir, "pulse", "native")
	for _, want := range []string{"[" + serverArg + "]", "[--client-name=we-beep]", "[" + beepWAV + "]"} {
		if !strings.Contains(string(invokeLog), want) {
			return "", fmt.Errorf("invoke stub log missing %q: %s", want, invokeLog)
		}
	}
	if !strings.Contains(string(invokeLog), "XDG_RUNTIME_DIR= ") || !strings.Contains(string(invokeLog), "HOME=/tmp") {
		return "", fmt.Errorf("invoke stub log env not sanitized: %s", invokeLog)
	}
	if err := os.Remove(logPath); err != nil {
		return "", err
	}

	if err := os.WriteFile(filepath.Join(agentDir, "config.yaml"), []byte("permission-mode: chat\ntheme: dark\n"), 0o644); err != nil {
		return "", err
	}
	m := newMockHTTP(r.t, func(_ mockRequest, w http.ResponseWriter, _ *http.Request) {
		anthropicText(w, "beep-ok")
	})
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))), 0o600); err != nil {
		return "", err
	}
	res = r.runRaw(r.ws, "", extra, "run", "--no-session", "--model", "mock/m1", "ping")
	if err := mustCode(res, 0, "run"); err != nil {
		return "", err
	}
	if strings.TrimSpace(res.Stdout) != "beep-ok" {
		return "", fmt.Errorf("run stdout = %q", res.Stdout)
	}
	runLog, err := os.ReadFile(logPath)
	if err != nil {
		return "", fmt.Errorf("paplay stub log after run: %w", err)
	}
	if got := strings.Count(string(runLog), "ARGS:"); got != 1 {
		return "", fmt.Errorf("paplay invoked %d times on agent_settled: %s", got, runLog)
	}
	if !strings.Contains(string(runLog), "["+serverArg+"]") || !strings.Contains(string(runLog), "["+beepWAV+"]") {
		return "", fmt.Errorf("run stub log args = %s", runLog)
	}
	if !strings.Contains(string(runLog), "CWD="+r.ws) {
		return "", fmt.Errorf("run stub CWD = %s", runLog)
	}
	if err := os.Remove(logPath); err != nil {
		return "", err
	}

	// A subagent run plays one short pip when the subagent finishes and the
	// completion beep when the main agent settles (subagent_end hook).
	roleDir := filepath.Join(agentDir, "agents")
	if err := os.MkdirAll(roleDir, 0o755); err != nil {
		return "", err
	}
	role := "---\nname: helper\ndescription: child helper role\nmodel: mock/child\n---\nCHILD-ROLE-PROMPT\n"
	if err := os.WriteFile(filepath.Join(roleDir, "helper.md"), []byte(role), 0o644); err != nil {
		return "", err
	}
	var mu sync.Mutex
	parentCalls := 0
	sub := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, _ *http.Request) {
		if strings.Contains(req.Body, "CHILD-ROLE-PROMPT") {
			anthropicText(w, "child-ok")
			return
		}
		mu.Lock()
		parentCalls++
		n := parentCalls
		mu.Unlock()
		if n == 1 {
			anthropicTool(w, "agent", `{"prompt":"nested task","role":"helper"}`)
			return
		}
		anthropicText(w, "parent-final")
	})
	models := modelsYAML("mock/m1", anthropicProviderYAML("mock", sub.srv.URL, "E2E_KEY", "m1", "child"))
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(models), 0o600); err != nil {
		return "", err
	}
	res = r.runRaw(r.ws, "", extra, "run", "--full-access", "--no-session", "--model", "mock/m1", "parent task")
	if err := mustCode(res, 0, "subagent run"); err != nil {
		return "", err
	}
	if strings.TrimSpace(res.Stdout) != "parent-final" {
		return "", fmt.Errorf("subagent run stdout = %q", res.Stdout)
	}
	subLog, err := os.ReadFile(logPath)
	if err != nil {
		return "", fmt.Errorf("paplay stub log after subagent run: %w", err)
	}
	if got := strings.Count(string(subLog), "ARGS:"); got != 2 {
		return "", fmt.Errorf("paplay invoked %d times on subagent run, want 2: %s", got, subLog)
	}
	pipIdx := strings.Index(string(subLog), "["+pipWAV+"]")
	beepIdx := strings.Index(string(subLog), "["+beepWAV+"]")
	if pipIdx < 0 {
		return "", fmt.Errorf("subagent run did not play pip.wav on subagent_end: %s", subLog)
	}
	if beepIdx < 0 {
		return "", fmt.Errorf("subagent run did not play beep.wav on agent_settled: %s", subLog)
	}
	if pipIdx > beepIdx {
		return "", fmt.Errorf("subagent pip played after completion beep: %s", subLog)
	}
	return "Lua agent_settled/subagent_end extension played completion beep and subagent pip via stubbed paplay with explicit PulseAudio server", nil
}

// EOF: "sound_test.go"
