// File: "then_test.go"

package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestThenChainingRunsCommandsInOrder(t *testing.T) {
	code, out, errOut := runMain(t, "version", "--then", "version")
	if code != 0 || errOut != "" {
		t.Fatalf("version --then version: code=%d out=%q err=%q", code, out, errOut)
	}
	if got := strings.Count(out, "we "); got != 2 {
		t.Fatalf("expected two version lines, got %d: %q", got, out)
	}
}

// TestThenChainingAcceptsSingleDash checks the flag package contract: one and
// two leading dashes are equivalent, so "-then" must chain like "--then"
// (BUG-0178).
func TestThenChainingAcceptsSingleDash(t *testing.T) {
	code, out, errOut := runMain(t, "version", "-then", "version")
	if code != 0 || errOut != "" {
		t.Fatalf("version -then version: code=%d out=%q err=%q", code, out, errOut)
	}
	if got := strings.Count(out, "we "); got != 2 {
		t.Fatalf("expected two version lines, got %d: %q", got, out)
	}
}

func TestThenChainingRepeatsSingleDashGlobalFlags(t *testing.T) {
	dir := t.TempDir()
	code, out, errOut := runMain(t, "-agent-dir", dir, "version", "-then", "config", "path")
	if code != 0 || errOut != "" {
		t.Fatalf("single-dash global prefix: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, dir) {
		t.Fatalf("agent dir not propagated: %q", out)
	}
}

func TestThenChainingStopsOnFailure(t *testing.T) {
	code, out, errOut := runMain(t, "say-read", "bad", "--then", "version")
	if code != 2 || strings.Contains(out, "we ") || !strings.Contains(errOut, "usage: we say-read") {
		t.Fatalf("failure chain: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestThenChainingUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--then", "version"},
		{"version", "--then"},
		{"version", "--then", "--then", "version"},
		{"-then", "version"},
		{"version", "-then"},
		{"version", "-then", "--then", "version"},
	} {
		code, _, errOut := runMain(t, args...)
		if code != 2 || !strings.Contains(errOut, "--then") {
			t.Errorf("%v: code=%d err=%q", args, code, errOut)
		}
	}
}

func TestThenChainingRepeatsGlobalFlags(t *testing.T) {
	dir := t.TempDir()
	code, out, errOut := runMain(t, "--agent-dir", dir, "version", "--then", "config", "path")
	if code != 0 || errOut != "" {
		t.Fatalf("global prefix: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, dir) {
		t.Fatalf("agent dir not propagated: %q", out)
	}
}

func TestThenChainingHonorsDoubleDash(t *testing.T) {
	segments, ok := splitThenSegments([]string{"we", "run", "--", "--then"})
	if !ok || len(segments) != 1 || segments[0][3] != "--then" {
		t.Fatalf("split after --: ok=%v segments=%v", ok, segments)
	}
}

// TestThenChainingHonorsDoubleDashSingleDash checks that "-then" after "--" is
// an ordinary operand too (BUG-0178).
func TestThenChainingHonorsDoubleDashSingleDash(t *testing.T) {
	segments, ok := splitThenSegments([]string{"we", "run", "--", "-then"})
	if !ok || len(segments) != 1 || segments[0][3] != "-then" {
		t.Fatalf("split after --: ok=%v segments=%v", ok, segments)
	}
}

// TestThenChainingWithValueIsNotSeparator checks that "-then=x"/"--then=x"
// forms are not separators: the separator token carries no value.
func TestThenChainingWithValueIsNotSeparator(t *testing.T) {
	for _, token := range []string{"-then=x", "--then=x"} {
		segments, ok := splitThenSegments([]string{"we", "version", token})
		if !ok || len(segments) != 1 {
			t.Fatalf("%s treated as separator: ok=%v segments=%v", token, ok, segments)
		}
		if segments[0][2] != token {
			t.Fatalf("%s not kept as operand: %v", token, segments[0])
		}
	}
}

func TestThenChainingPreservesStreams(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "help", "nope", "--then", "version"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 2 || out.Len() != 0 {
		t.Fatalf("streams: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestThenChainingSequenceWithVoiceState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	writeExtFiles(t, home+"/ext", "voice", voiceSettingsFixture, `function register() return {} end`)
	code, out, errOut := runMain(t, "say-read", "once", "--then", "say-read", "status")
	if code != 0 || errOut != "" {
		t.Fatalf("chain once/status: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Count(out, "Voice reading: once") != 2 {
		t.Fatalf("unexpected chain output: %q", out)
	}
}
