// File: "ext_sound_test.go"

package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
)

func writePaplayStubForTest(t *testing.T, dir, logPath string) {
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
	if err := os.WriteFile(filepath.Join(dir, "paplay"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestAgentSettledSoundExtensionInvokesPaplay(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	home := t.TempDir()
	agentDir := filepath.Join(home, ".we")
	extDir := filepath.Join(agentDir, "ext", "beep")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"manifest.yaml", "main.lua"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "e2e", "testdata", "sound-notify", name))
		if err != nil {
			t.Fatalf("fixture %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(extDir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The stub player records only the path; the e2e test generates a real WAV.
	beepWAV := filepath.Join(extDir, "beep.wav")
	if err := os.WriteFile(beepWAV, []byte("RIFF....WAVE"), 0o644); err != nil {
		t.Fatal(err)
	}
	pipWAV := filepath.Join(extDir, "pip.wav")
	if err := os.WriteFile(pipWAV, []byte("RIFF....WAVE"), 0o644); err != nil {
		t.Fatal(err)
	}
	runtimeDir := filepath.Join(home, "run")
	logPath := filepath.Join(home, "paplay.log")
	stubDir := filepath.Join(home, "bin")
	writePaplayStubForTest(t, stubDir, logPath)

	t.Setenv("HOME", home)
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("PULSE_SERVER", "")
	t.Setenv("PATH", stubDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	ws := t.TempDir()
	reg := tools.NewRegistry()
	cleanup, warnings, dispatch, err := registerExtensionToolsWithEvents(reg, ws, false, nil, false, 2*time.Second)
	if err != nil {
		t.Fatalf("register extensions: %v warnings=%v", err, warnings)
	}
	defer cleanup()

	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("paplay invoked before agent_settled: stat err=%v", statErr)
	}
	dispatch(context.Background(), "tool_result", map[string]any{"tool": "noop"})
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("paplay invoked for unrelated event: stat err=%v", statErr)
	}
	// agent_end is the low-level run end; the completion beep must wait for
	// agent_settled so work that continues after agent_end is not announced.
	dispatch(context.Background(), "agent_end", map[string]any{"model": "mock/m1", "error": false})
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("paplay invoked for agent_end: stat err=%v", statErr)
	}
	// subagent_end plays one short pip for the finished subagent.
	dispatch(context.Background(), "subagent_end", map[string]any{"id": "s1", "role": "helper", "status": "done"})
	pipData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("paplay stub log after subagent_end: %v", err)
	}
	if got := strings.Count(string(pipData), "ARGS:"); got != 1 {
		t.Fatalf("paplay called %d times on subagent_end, want 1: %s", got, pipData)
	}
	if !strings.Contains(string(pipData), "["+pipWAV+"]") {
		t.Fatalf("subagent_end did not play pip.wav: %s", pipData)
	}
	if err := os.Remove(logPath); err != nil {
		t.Fatalf("reset paplay log: %v", err)
	}
	dispatch(context.Background(), "agent_settled", map[string]any{"model": "mock/m1", "reason": "completed"})

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("paplay stub log: %v", err)
	}
	log := string(data)
	if got := strings.Count(log, "ARGS:"); got != 1 {
		t.Fatalf("paplay called %d times, want 1: %s", got, log)
	}
	serverArg := "--server=unix:" + filepath.Join(runtimeDir, "pulse", "native")
	for _, want := range []string{"[" + serverArg + "]", "[--client-name=we-beep]", "[" + beepWAV + "]"} {
		if !strings.Contains(log, want) {
			t.Errorf("paplay args missing %q: %s", want, log)
		}
	}
	for _, want := range []string{"HOME=/tmp", "TMPDIR=/tmp", "XDG_RUNTIME_DIR= ", "PULSE_SERVER= ", "LANG=C.UTF-8"} {
		if !strings.Contains(log, want) {
			t.Errorf("paplay env missing %q: %s", want, log)
		}
	}
	if !strings.Contains(log, "CWD="+ws) {
		t.Errorf("paplay CWD not workspace: %s", log)
	}
}

// EOF: "ext_sound_test.go"
