// File: "transcribe_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeFakeTranscribeHelper installs a shell helper that logs its argv and stdin frame.
func writeFakeTranscribeHelper(t *testing.T, body string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "transcribe.log")
	script := filepath.Join(dir, "we-voice-helper")
	source := "#!/bin/sh\nprintf 'ARGS %s\\n' \"$*\" >> \"$TRANS_LOG\"\nprintf '%s\\n' '{\"event\":\"ready\",\"protocol\":1}'\nIFS= read -r frame\nprintf 'FRAME %s\\n' \"$frame\" >> \"$TRANS_LOG\"\n" + body + "\nexit 0\n"
	if err := os.WriteFile(script, []byte(source), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRANS_LOG", logPath)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return script, logPath
}

// readTranscribeLog returns the fake helper log or an empty string.
func readTranscribeLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

// transcribeLogEntry returns the logged argv and stdin frame.
func transcribeLogEntry(t *testing.T, path string) (string, string) {
	t.Helper()
	var argv, frame string
	for _, line := range strings.Split(strings.TrimSpace(readTranscribeLog(t, path)), "\n") {
		if strings.HasPrefix(line, "ARGS ") {
			argv = strings.TrimPrefix(line, "ARGS ")
		}
		if strings.HasPrefix(line, "FRAME ") {
			frame = strings.TrimPrefix(line, "FRAME ")
		}
	}
	return argv, frame
}

// runTranscribeCommand runs `we transcribe` with captured streams.
func runTranscribeCommand(args ...string) sayRunResult {
	var out, errOut strings.Builder
	code := Main(append([]string{"we", "transcribe"}, args...), IO{Stdout: &out, Stderr: &errOut})
	return sayRunResult{code: code, out: out.String(), err: errOut.String()}
}

// transcribeTestEnv isolates HOME, the agent directory and voice environment.
func transcribeTestEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("PULSE_SERVER", "")
	return home
}

const transcribeDoneBody = `printf '%s\n' '{"event":"progress","stage":"decode","percent":50}'` + "\n" +
	`printf '{"event":"done","path":"%s","bytes":5}\n' "$TRANS_OUT"`

func TestTranscribeUsageErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	transcribeTestEnv(t)
	_, logPath := writeFakeTranscribeHelper(t, transcribeDoneBody)
	cases := []struct {
		name string
		args []string
	}{
		{"missing file", nil},
		{"unknown flag", []string{"--unknown", "clip.wav"}},
		{"two files", []string{"a.wav", "b.flac"}},
		{"text suffix", []string{"notes.txt"}},
		{"out equals input", []string{"--out", "clip.wav", "clip.wav"}},
		{"out equals input resolved", []string{"--out", "./clip.wav", "clip.wav"}},
		{"invalid lang", []string{"--lang", "fr", "clip.wav"}},
		{"invalid model", []string{"--model", "large", "clip.wav"}},
		{"missing lang value", []string{"--lang"}},
		{"missing out value", []string{"--out"}},
		{"duplicate positional", []string{"--", "a.wav", "b.wav"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := runTranscribeCommand(tc.args...)
			if res.code != 2 || !strings.Contains(res.err, "usage: we transcribe") {
				t.Fatalf("%v: code=%d out=%q err=%q", tc.args, res.code, res.out, res.err)
			}
		})
	}
	if log := readTranscribeLog(t, logPath); log != "" {
		t.Fatalf("helper must not start on usage errors: %q", log)
	}
}

func TestTranscribeSuccessDefaultAndFlac(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	home := transcribeTestEnv(t)
	ws := t.TempDir()
	t.Chdir(ws)
	_, logPath := writeFakeTranscribeHelper(t, transcribeDoneBody)
	for _, tc := range []struct {
		name  string
		input string
	}{
		{"wav", "clip.wav"},
		{"flac", "MIXED.FLAC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(ws, tc.input), []byte("not audio data"), 0o600); err != nil {
				t.Fatal(err)
			}
			absFile, err := filepath.Abs(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			expectedOut := strings.TrimSuffix(absFile, filepath.Ext(absFile)) + ".txt"
			t.Setenv("TRANS_OUT", expectedOut)
			res := runTranscribeCommand(tc.input)
			if res.code != 0 || res.out != expectedOut+"\n" || res.err != "" {
				t.Fatalf("code=%d out=%q err=%q", res.code, res.out, res.err)
			}
			argv, frameLine := transcribeLogEntry(t, logPath)
			wantArgs := strings.Join([]string{
				"transcribe", "--lang", "auto",
				"--model-path", filepath.Join(home, ".cache", "we-voice", "ggml-base.bin"),
				"--vad-model", filepath.Join(home, ".cache", "we-voice", "ggml-silero-v6.2.0.bin"),
				"--home", home,
			}, " ")
			if argv != wantArgs {
				t.Fatalf("helper argv = %q, want %q", argv, wantArgs)
			}
			for _, bad := range []string{"tts", "stt", "--engine", "--player"} {
				if strings.Contains(argv, bad) {
					t.Fatalf("helper argv contains %q: %q", bad, argv)
				}
			}
			var frame map[string]string
			if err := json.Unmarshal([]byte(frameLine), &frame); err != nil {
				t.Fatalf("frame %q: %v", frameLine, err)
			}
			if len(frame) != 3 || frame["cmd"] != "transcribe" || frame["file"] != absFile || frame["out"] != expectedOut {
				t.Fatalf("frame = %#v, want cmd/file/out for %q -> %q", frame, absFile, expectedOut)
			}
			if log := readTranscribeLog(t, logPath); strings.Contains(log, "RIFF") || strings.Contains(log, "not audio data") {
				t.Fatalf("audio data leaked into helper log: %q", log)
			}
		})
	}
}

func TestTranscribeCustomFlagsAndAliases(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	home := transcribeTestEnv(t)
	ws := t.TempDir()
	t.Chdir(ws)
	_, logPath := writeFakeTranscribeHelper(t, transcribeDoneBody)
	input := filepath.Join(ws, "talk.WAV")
	if err := os.WriteFile(input, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	absFile, err := filepath.Abs(input)
	if err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	customOut := filepath.Join(outDir, "result.txt")
	t.Setenv("TRANS_OUT", customOut)
	cases := []struct {
		name      string
		args      []string
		wantLang  string
		wantModel string
	}{
		{"long flags", []string{"--lang", "en", "--model", "small", "--out", customOut, input}, "en", "small"},
		{"short aliases", []string{"-l", "ru", "-model", "base", "-o", customOut, input}, "ru", "base"},
		{"single dash aliases", []string{"-lang", "en", "--m", "small", "-out", customOut, input}, "en", "small"},
		{"equals flags", []string{"--l=auto", "--model=base", "--out=" + customOut, input}, "auto", "base"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			res := runTranscribeCommand(tc.args...)
			if res.code != 0 || res.out != customOut+"\n" || res.err != "" {
				t.Fatalf("%v: code=%d out=%q err=%q", tc.args, res.code, res.out, res.err)
			}
			argv, frameLine := transcribeLogEntry(t, logPath)
			wantModelPath := filepath.Join(home, ".cache", "we-voice", "ggml-"+tc.wantModel+".bin")
			for _, want := range []string{
				"--lang " + tc.wantLang, "--model-path " + wantModelPath,
				"--vad-model " + filepath.Join(home, ".cache", "we-voice", "ggml-silero-v6.2.0.bin"),
				"--home " + home,
			} {
				if !strings.Contains(argv, want) {
					t.Fatalf("helper argv = %q, missing %q", argv, want)
				}
			}
			var frame map[string]string
			if err := json.Unmarshal([]byte(frameLine), &frame); err != nil {
				t.Fatalf("frame %q: %v", frameLine, err)
			}
			if frame["file"] != absFile || frame["out"] != customOut || frame["cmd"] != "transcribe" {
				t.Fatalf("frame = %#v", frame)
			}
		})
	}
}

const transcribeSettingsFixture = `name: voice
version: 0.1.0
api_version: "1"
runtime: lua
entry: main.lua
description: Test voice
permissions: {settings-write: true}
config:
  language: {type: string, enum: [auto, ru, en], default: auto}
  model: {type: string, enum: [base, small], default: base}
  model_path: {type: string, default: ""}
  vad_model_path: {type: string, default: ""}
`

func TestTranscribeSettingsOverrideModelPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	home := transcribeTestEnv(t)
	agentDir := os.Getenv("WE_AGENT_DIR")
	ws := t.TempDir()
	t.Chdir(ws)
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "voice", transcribeSettingsFixture, `function register() return {} end`)
	cfgDir := filepath.Join(agentDir, "ext-config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	config := "model_path: /opt/models/custom.bin\nvad_model_path: /opt/models/vad.bin\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "voice.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	_, logPath := writeFakeTranscribeHelper(t, transcribeDoneBody)
	input := filepath.Join(ws, "clip.wav")
	if err := os.WriteFile(input, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	expectedOut := filepath.Join(ws, "clip.txt")
	t.Setenv("TRANS_OUT", expectedOut)
	res := runTranscribeCommand(input)
	if res.code != 0 || res.out != expectedOut+"\n" || res.err != "" {
		t.Fatalf("default model: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	argv, _ := transcribeLogEntry(t, logPath)
	if !strings.Contains(argv, "--model-path /opt/models/custom.bin") || !strings.Contains(argv, "--vad-model /opt/models/vad.bin") {
		t.Fatalf("settings override argv = %q", argv)
	}
	if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	res = runTranscribeCommand("--model", "small", input)
	if res.code != 0 || res.out != expectedOut+"\n" || res.err != "" {
		t.Fatalf("small model: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	argv, _ = transcribeLogEntry(t, logPath)
	if !strings.Contains(argv, "--model-path "+filepath.Join(home, ".cache", "we-voice", "ggml-small.bin")) ||
		!strings.Contains(argv, "--vad-model /opt/models/vad.bin") {
		t.Fatalf("small model argv = %q", argv)
	}
}

func TestTranscribeHelperEventsAndErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	transcribeTestEnv(t)
	input := filepath.Join(t.TempDir(), "clip.wav")
	if err := os.WriteFile(input, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		body     string
		wantCode int
		wantErr  string
	}{
		{"helper error", `printf '%s\n' '{"event":"error","code":"model_missing"}'`, 1, "we transcribe: helper error: model_missing"},
		{"malformed output", `printf '%s\n' 'not-json'`, 1, "we transcribe: malformed helper output"},
		{"invalid helper text", `printf '%s\n' '{"event":"error","code":"bad\u0000code"}'`, 1, "we transcribe: invalid helper text"},
		{"cancelled", `printf '%s\n' '{"event":"cancelled"}'`, 130, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			writeFakeTranscribeHelper(t, tc.body)
			res := runTranscribeCommand(input)
			if res.code != tc.wantCode {
				t.Fatalf("code=%d want %d out=%q err=%q", res.code, tc.wantCode, res.out, res.err)
			}
			if tc.wantErr != "" && !strings.Contains(res.err, tc.wantErr) {
				t.Fatalf("stderr = %q, want %q", res.err, tc.wantErr)
			}
			if res.out != "" {
				t.Fatalf("stdout = %q, want empty", res.out)
			}
		})
	}
}

func TestTranscribeHelperNotFound(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	transcribeTestEnv(t)
	t.Setenv("PATH", t.TempDir())
	input := filepath.Join(t.TempDir(), "clip.wav")
	if err := os.WriteFile(input, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := runTranscribeCommand(input)
	if res.code != 1 || res.out != "" ||
		!strings.Contains(res.err, `we transcribe: we-voice-helper not found on PATH; install it with "make install-lua-extensions" and add ~/.local/bin to PATH`) {
		t.Fatalf("code=%d out=%q err=%q", res.code, res.out, res.err)
	}
}

// EOF: "transcribe_test.go"
