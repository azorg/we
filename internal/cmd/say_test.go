// File: "say_test.go"

package cmd

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// writeFakeSayHelper installs a shell helper that logs its argv and stdin frame.
func writeFakeSayHelper(t *testing.T, body string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "say.log")
	script := filepath.Join(dir, "we-voice-helper")
	source := "#!/bin/sh\nprintf 'ARGS %s\\n' \"$*\" >> \"$SAY_LOG\"\nprintf '%s\\n' '{\"event\":\"ready\",\"protocol\":1}'\nIFS= read -r frame\nprintf 'FRAME %s\\n' \"$frame\" >> \"$SAY_LOG\"\n" + body + "\nexit 0\n"
	if err := os.WriteFile(script, []byte(source), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SAY_LOG", logPath)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return script, logPath
}

// sayRunResult holds one CLI invocation result.
type sayRunResult struct {
	code int
	out  string
	err  string
}

// runSay executes `we voice say` with captured streams.
func runSay(args ...string) sayRunResult {
	return runSayCommand("say", args...)
}

// readSayLog returns the fake helper log or an empty string.
func readSayLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func TestSayTextStreamsChunksAndAvoidsArgvText(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	_, logPath := writeFakeSayHelper(t, `printf '%s\n' '{"event":"chunk","text":"First part."}'`+"\n"+`printf '%s\n' '{"event":"chunk","text":"Second part."}'`+"\n"+`printf '%s\n' '{"event":"done"}'`)
	res := runSay("--lang", "en", "Hello", "world")
	if res.code != 0 {
		t.Fatalf("code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	if res.out != "First part.\nSecond part.\n" {
		t.Fatalf("stdout=%q", res.out)
	}
	log := readSayLog(t, logPath)
	if !strings.Contains(log, "ARGS tts --engine piper --lang en --player paplay") {
		t.Fatalf("helper args missing: %q", log)
	}
	if !strings.Contains(log, `FRAME {"cmd":"say","text":"Hello world"}`) {
		t.Fatalf("helper frame missing text: %q", log)
	}
	if strings.Contains(log, "Hello world") && strings.Contains(log, "ARGS tts") && strings.Contains(strings.Split(log, "FRAME ")[0], "Hello world") {
		t.Fatalf("text leaked into helper argv: %q", log)
	}
}

func TestSayProgressiveStdoutBeforeDone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	writeFakeSayHelper(t, `printf '%s\n' '{"event":"chunk","text":"Early."}'`+"\n"+`sleep 0.5`+"\n"+`printf '%s\n' '{"event":"done"}'`)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan sayRunResult, 1)
	go func() {
		var errOut bytes.Buffer
		code := Main([]string{"we", "say", "Progress"}, IO{Stdout: pw, Stderr: &errOut})
		_ = pw.Close()
		done <- sayRunResult{code: code, err: errOut.String()}
	}()
	reader := bufio.NewReader(pr)
	lineCh := make(chan string, 1)
	go func() {
		line, _ := reader.ReadString('\n')
		lineCh <- line
	}()
	select {
	case line := <-lineCh:
		if line != "Early.\n" {
			t.Fatalf("first output line = %q", line)
		}
	case <-time.After(400 * time.Millisecond):
		t.Fatal("first chunk was not written to stdout before completion")
	}
	res := <-done
	_ = pr.Close()
	if res.code != 0 || res.err != "" {
		t.Fatalf("code=%d err=%q", res.code, res.err)
	}
}

func TestSayFileAliasesAndDefaults(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	_, logPath := writeFakeSayHelper(t, `printf '%s\n' '{"event":"done"}'`)
	file := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(file, []byte("# note\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--file", "-file", "-f", "--f"} {
		if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		res := runSay(flag, file)
		if res.code != 0 {
			t.Fatalf("%s: code=%d err=%q", flag, res.code, res.err)
		}
		log := readSayLog(t, logPath)
		if !strings.Contains(log, fmt.Sprintf(`FRAME {"cmd":"say","file":%q}`, file)) {
			t.Fatalf("%s frame log=%q", flag, log)
		}
	}
	res := runSay()
	if res.code != 0 {
		t.Fatalf("no text: code=%d err=%q", res.code, res.err)
	}
	if log := readSayLog(t, logPath); !strings.Contains(log, `{"cmd":"say","text":"Привет! Это тестовая фраза для проверки."}`) {
		t.Fatalf("default ru phrase log=%q", log)
	}
	res = runSay("--lang", "en")
	if res.code != 0 {
		t.Fatalf("en no text: code=%d err=%q", res.code, res.err)
	}
	if log := readSayLog(t, logPath); !strings.Contains(log, `{"cmd":"say","text":"Hello! This is a test phrase for checking."}`) {
		t.Fatalf("default en phrase log=%q", log)
	}
}

func TestSayUsageAndHelperErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	writeFakeSayHelper(t, `printf '%s\n' '{"event":"error","code":"invalid_file"}'`)
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"--unknown"}, 2},
		{[]string{"--lang", "fr", "text"}, 2},
		{[]string{"--file"}, 2},
		{[]string{"--file", "a.md", "text"}, 2},
		{[]string{"--file", ""}, 2},
	}
	for _, tc := range cases {
		res := runSay(tc.args...)
		if res.code != tc.code || !strings.Contains(res.err, "usage: we say") {
			t.Errorf("%v: code=%d err=%q, want %d and usage", tc.args, res.code, res.err, tc.code)
		}
	}
	res := runSay("text")
	if res.code != 1 || !strings.Contains(res.err, "helper error: invalid_file") {
		t.Fatalf("helper error: code=%d err=%q", res.code, res.err)
	}
	t.Setenv("PATH", t.TempDir())
	res = runSay("text")
	if res.code != 1 || !strings.Contains(res.err, "we-voice-helper not found") {
		t.Fatalf("missing helper: code=%d err=%q", res.code, res.err)
	}
}

func TestVoiceHelperMissingHint(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	for _, name := range []string{"say-test", "say-list"} {
		res := runSayCommand(name)
		if res.code != 1 || !strings.Contains(res.err, "we-voice-helper not found on PATH") ||
			!strings.Contains(res.err, `make install-lua-extensions`) || !strings.Contains(res.err, "~/.local/bin") {
			t.Fatalf("%s without helper: code=%d out=%q err=%q", name, res.code, res.out, res.err)
		}
	}
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(bin, "we-voice-helper")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	res := runSayCommand("say-test")
	if res.code != 1 || !strings.Contains(res.err, "found "+helper+" - add "+bin+" to PATH") {
		t.Fatalf("installed helper hint: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
}

func TestSayLangSwitchTandemFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	_, logPath := writeFakeSayHelper(t, `printf '%s\n' '{"event":"done"}'`)
	if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	res := runSay("--lang", "ru", "Привет", "Denis")
	if res.code != 0 {
		t.Fatalf("default: code=%d err=%q", res.code, res.err)
	}
	if log := readSayLog(t, logPath); strings.Contains(log, "--lang-switch") {
		t.Fatalf("default must use one voice: log=%q", log)
	}
	if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	res = runSay("--lang", "mixed", "Привет", "Denis")
	if res.code != 0 {
		t.Fatalf("mixed: code=%d err=%q", res.code, res.err)
	}
	log := readSayLog(t, logPath)
	if !strings.Contains(log, "--lang auto") || !strings.Contains(log, "--lang-switch") || !strings.Contains(log, `FRAME {"cmd":"say","text":"Привет Denis"}`) {
		t.Fatalf("mixed log=%q", log)
	}
	if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	res = runSay("--lang", "auto", "Hello", "world")
	if res.code != 0 {
		t.Fatalf("auto: code=%d err=%q", res.code, res.err)
	}
	if log := readSayLog(t, logPath); !strings.Contains(log, "ARGS tts --engine piper --lang auto --player paplay") {
		t.Fatalf("auto log=%q", log)
	}
	res = runSay("--lang", "fr", "text")
	if res.code != 2 || !strings.Contains(res.err, "usage: we say") {
		t.Fatalf("bad lang: code=%d err=%q", res.code, res.err)
	}
	args := strings.Join(sayHelperArgs("auto", saySettings{Engine: "espeak", Player: "paplay"}, true), " ")
	if !strings.Contains(args, "--lang auto") || !strings.Contains(args, "--lang-switch") {
		t.Fatalf("helper args=%q", args)
	}
}

func TestSayHelperArgsLanguagePiperSelection(t *testing.T) {
	settings := saySettings{
		Engine: "piper", Player: "paplay", PiperCommand: "we-piper",
		PiperModel: "ru.onnx", PiperSHA: "aaa", PiperModelEn: "en.onnx", PiperSHAEn: "bbb",
	}
	args := strings.Join(sayHelperArgs("en", settings, false), " ")
	if !strings.Contains(args, "--piper-model ru.onnx --piper-sha256 aaa --piper-model-en en.onnx --piper-sha256-en bbb") || strings.Contains(args, "--lang ru") {
		t.Fatalf("en args=%q", args)
	}
	args = strings.Join(sayHelperArgs("ru", settings, false), " ")
	if !strings.Contains(args, "--piper-model ru.onnx --piper-sha256 aaa") {
		t.Fatalf("ru args=%q", args)
	}
}

func TestSayAndSayTest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	_, logPath := writeFakeSayHelper(t, `printf '%s\n' '{"event":"chunk","text":"Spoken."}'`+"\n"+`printf '%s\n' '{"event":"done"}'`)
	res := runSayCommand("say", "--lang", "en", "Hello", "parity")
	if res.code != 0 || res.out != "Spoken.\n" {
		t.Fatalf("say: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	if log := readSayLog(t, logPath); !strings.Contains(log, `FRAME {"cmd":"say","text":"Hello parity"}`) {
		t.Fatalf("say frame log=%q", log)
	}
	if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	res = runSayCommand("say-test", "--lang", "en")
	if res.code != 0 {
		t.Fatalf("say-test: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	if log := readSayLog(t, logPath); !strings.Contains(log, `{"cmd":"say","text":"Hello! This is a test phrase for checking."}`) {
		t.Fatalf("say-test en log=%q", log)
	}
	if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	res = runSayCommand("say-test")
	if res.code != 0 {
		t.Fatalf("say-test default: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	if log := readSayLog(t, logPath); !strings.Contains(log, `{"cmd":"say","text":"Привет! Это тестовая фраза для проверки."}`) {
		t.Fatalf("say-test ru log=%q", log)
	}
	res = runSayCommand("say-test", "extra")
	if res.code != 2 || !strings.Contains(res.err, "usage: we say") {
		t.Fatalf("say-test extra: code=%d err=%q", res.code, res.err)
	}
}

// runSayCommand runs one flat CLI speech command with captured streams.
func runSayCommand(name string, args ...string) sayRunResult {
	var out, errOut bytes.Buffer
	code := Main(append([]string{"we", name}, args...), IO{Stdout: &out, Stderr: &errOut})
	return sayRunResult{code: code, out: out.String(), err: errOut.String()}
}

func TestWatchSayInterruptEscapeAndCtrlC(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input []byte
	}{
		{"escape", []byte{0x1b}},
		{"ctrl-c", []byte{0x03}},
	} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		var interrupted atomic.Bool
		stop := watchSayInterrupt(bufio.NewReader(r), r.Fd(), cancel, &interrupted)
		if _, err := w.Write(tc.input); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: cancel was not called", tc.name)
		}
		if !interrupted.Load() {
			t.Fatalf("%s: interrupted flag not set", tc.name)
		}
		stop()
		_ = w.Close()
		_ = r.Close()
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var interrupted atomic.Bool
	stop := watchSayInterrupt(bufio.NewReader(r), r.Fd(), cancel, &interrupted)
	if _, err := w.Write([]byte("\x1b[A")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if ctx.Err() != nil || interrupted.Load() {
		t.Fatal("arrow key sequence must not cancel speech")
	}
	if _, err := w.Write([]byte{0x1b}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("escape after arrow key did not cancel")
	}
	stop()
	_ = w.Close()
	_ = r.Close()
}

const voiceSettingsFixture = `name: voice
version: 0.1.0
api_version: "1"
runtime: lua
entry: main.lua
description: Test voice
permissions: {settings-write: true}
config:
  language: {type: string, enum: [auto, ru, en], default: auto}
  read_language: {type: string, enum: [auto, ru, en], default: auto}
  say_language: {type: string, enum: [auto, ru, en, mixed], default: auto}
  read_enabled: {type: boolean, default: false}
  read_once: {type: boolean, default: false}
  tts_engine: {type: string, enum: [espeak, piper], default: espeak}
  player: {type: string, enum: [paplay, aplay, pw-play], default: paplay}
  dictation_shortcut: {type: string, default: alt+v}
  cancel_shortcut: {type: string, default: alt+x}
  read_shortcut: {type: string, default: alt+r}
`

func TestVoiceCommandTreeSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Chdir(t.TempDir())
	writeExtFiles(t, filepath.Join(home, "ext"), "voice", voiceSettingsFixture, `function register() return {} end`)
	res := runSayCommand("voice-lang")
	if res.code != 0 || !strings.Contains(res.out, "Voice lang: auto") {
		t.Fatalf("voice-lang: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("voice-lang", "auto")
	if res.code != 0 || !strings.Contains(res.out, "Voice lang: auto") {
		t.Fatalf("voice-lang auto: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("voice-lang")
	if res.code != 0 || !strings.Contains(res.out, "Voice lang: auto") {
		t.Fatalf("voice-lang saved: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("voice-lang", "fr")
	if res.code != 2 || !strings.Contains(res.err, "usage: we voice-lang") {
		t.Fatalf("voice-lang bad: code=%d err=%q", res.code, res.err)
	}
	res = runSayCommand("say-lang")
	if res.code != 0 || !strings.Contains(res.out, "Say lang: auto") {
		t.Fatalf("say-lang: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("say-lang", "mixed")
	if res.code != 0 || !strings.Contains(res.out, "Say lang: mixed") {
		t.Fatalf("say-lang mixed: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("say-lang")
	if res.code != 0 || !strings.Contains(res.out, "Say lang: mixed") {
		t.Fatalf("say-lang saved: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("say-lang", "bogus")
	if res.code != 2 || !strings.Contains(res.err, "usage: we say-lang") {
		t.Fatalf("say-lang bad: code=%d err=%q", res.code, res.err)
	}
	res = runSayCommand("say-read", "on")
	if res.code != 0 || !strings.Contains(res.out, "Voice reading: on") {
		t.Fatalf("say-read on: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("say-settings")
	if res.code != 0 || !strings.Contains(res.out, "language=auto") || !strings.Contains(res.out, "read=on") {
		t.Fatalf("say-settings: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("say-list")
	if res.code != 0 || !strings.Contains(res.out, "espeak voice=default") {
		t.Fatalf("say-list: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("bogus")
	if res.code != 0 && res.code != 2 {
		t.Fatalf("bogus unexpected: %d", res.code)
	}
	res = runSayCommand("voice-settings")
	if res.code != 0 || !strings.Contains(res.out, "Voice settings:") {
		t.Fatalf("voice-settings: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
}

func TestSayOutFileFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper fixture requires POSIX")
	}
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	_, logPath := writeFakeSayHelper(t, `printf '%s\n' '{"event":"chunk","text":"Saved."}'`+"\n"+`printf '%s\n' '{"event":"done"}'`)
	outPath := filepath.Join(t.TempDir(), "clip.wav")
	res := runSay("--out", outPath, "--lang", "en", "Hello", "saved")
	if res.code != 0 || res.out != "Saved.\n" {
		t.Fatalf("out: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	log := readSayLog(t, logPath)
	want := fmt.Sprintf(`"out":%q`, outPath)
	if !strings.Contains(log, want) || !strings.Contains(log, `"text":"Hello saved"`) {
		t.Fatalf("out frame log=%q", log)
	}
	for _, flag := range []string{"-out", "--wav", "-wav", "-o"} {
		if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		target := filepath.Join(t.TempDir(), "clip.wav")
		res := runSay(flag, target, "Hi")
		if res.code != 0 {
			t.Fatalf("%s: code=%d err=%q", flag, res.code, res.err)
		}
		if log := readSayLog(t, logPath); !strings.Contains(log, fmt.Sprintf(`"out":%q`, target)) {
			t.Fatalf("%s log=%q", flag, log)
		}
	}
	res = runSay("--out")
	if res.code != 2 || !strings.Contains(res.err, "usage: we say") {
		t.Fatalf("missing out value: code=%d err=%q", res.code, res.err)
	}
	res = runSayCommand("say-test", "--out", filepath.Join(t.TempDir(), "x.wav"))
	if res.code != 2 || !strings.Contains(res.err, "usage: we say-test") {
		t.Fatalf("say-test out: code=%d err=%q", res.code, res.err)
	}
}

func TestVoiceShortcutsCLIAndConfigFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Chdir(t.TempDir())
	writeExtFiles(t, filepath.Join(home, "ext"), "voice", voiceSettingsFixture, `function register() return {} end`)
	res := runSayCommand("voice-shortcuts")
	if res.code != 0 || !strings.Contains(res.out, "Voice shortcuts: dictation=alt+v cancel=alt+x read=alt+r") ||
		!strings.Contains(res.out, "Escape is the fixed TUI interrupt key") {
		t.Fatalf("list: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	// Direct config file edit is honored by the CLI view.
	cfgDir := filepath.Join(home, "ext-config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "voice.yaml"), []byte("dictation_shortcut: Alt+D\ncancel_shortcut: alt+x\nread_shortcut: alt+r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res = runSayCommand("voice-shortcuts", "dictation")
	if res.code != 0 || !strings.Contains(res.out, "Voice shortcut dictation: alt+d") {
		t.Fatalf("config edit: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("voice-shortcuts", "cancel", "alt+c")
	if res.code != 0 || !strings.Contains(res.out, "dictation=alt+d cancel=alt+c read=alt+r") {
		t.Fatalf("set: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("voice-shortcuts")
	if res.code != 0 || !strings.Contains(res.out, "dictation=alt+d cancel=alt+c read=alt+r") {
		t.Fatalf("list after set: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("voice-shortcuts", "read", "alt+c")
	if res.code != 2 || !strings.Contains(res.err, "duplicate of cancel") {
		t.Fatalf("duplicate: code=%d err=%q", res.code, res.err)
	}
	res = runSayCommand("voice-shortcuts", "read", "shift+z")
	if res.code != 2 || !strings.Contains(res.err, "invalid key") {
		t.Fatalf("invalid: code=%d err=%q", res.code, res.err)
	}
	res = runSayCommand("voice-shortcuts", "--defaults")
	if res.code != 0 || !strings.Contains(res.out, "defaults restored") {
		t.Fatalf("reset: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	res = runSayCommand("voice-shortcuts", "dictation")
	if res.code != 0 || !strings.Contains(res.out, "alt+v") {
		t.Fatalf("after reset: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
}

func TestVoiceShortcutsWizardCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Chdir(t.TempDir())
	writeExtFiles(t, filepath.Join(home, "ext"), "voice", voiceSettingsFixture, `function register() return {} end`)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "voice-shortcuts-wizard"}, IO{
		Stdin: strings.NewReader("alt+d\n\nalt+c\n"), Stdout: &out, Stderr: &errOut,
	})
	if code != 0 || !strings.Contains(out.String(), "Voice shortcuts saved: dictation=alt+d cancel=alt+x read=alt+c") {
		t.Fatalf("wizard: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	res := runSayCommand("voice-shortcuts")
	if res.code != 0 || !strings.Contains(res.out, "dictation=alt+d cancel=alt+x read=alt+c") {
		t.Fatalf("after wizard: code=%d out=%q err=%q", res.code, res.out, res.err)
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "voice-shortcuts-wizard"}, IO{
		Stdin: strings.NewReader("cancel\n"), Stdout: &out, Stderr: &errOut,
	})
	if code != 1 || !strings.Contains(errOut.String(), "cancelled") {
		t.Fatalf("wizard cancel: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestSayReadPerWorkspaceStorage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	wsA, wsB := t.TempDir(), t.TempDir()
	t.Chdir(wsA)
	if res := runSayCommand("say-read", "on"); res.code != 0 || !strings.Contains(res.out, "Voice reading: on") {
		t.Fatalf("A on: %d %q %q", res.code, res.out, res.err)
	}
	if res := runSayCommand("say-read", "status"); res.code != 0 || res.out != "Voice reading: on\n" {
		t.Fatalf("A status: %d %q %q", res.code, res.out, res.err)
	}
	t.Chdir(wsB)
	if res := runSayCommand("say-read", "status"); res.code != 0 || res.out != "Voice reading: off\n" {
		t.Fatalf("B status: %d %q %q", res.code, res.out, res.err)
	}
	if res := runSayCommand("say-read", "once"); res.code != 0 || !strings.Contains(res.out, "Voice reading: once") {
		t.Fatalf("B once: %d %q %q", res.code, res.out, res.err)
	}
	t.Chdir(wsA)
	if res := runSayCommand("say-read", "status"); res.code != 0 || res.out != "Voice reading: on\n" {
		t.Fatalf("A status after B once: %d %q %q", res.code, res.out, res.err)
	}
	if res := runSayCommand("say-read", "off"); res.code != 0 || !strings.Contains(res.out, "Voice reading: off") {
		t.Fatalf("A off: %d %q %q", res.code, res.out, res.err)
	}
	t.Chdir(wsB)
	if res := runSayCommand("say-read", "toggle"); res.code != 0 || res.out != "Voice reading: off\n" {
		t.Fatalf("B toggle once->off: %d %q %q", res.code, res.out, res.err)
	}
	storagePath := filepath.Join(home, "ext-state", "voice.json")
	if _, err := os.Stat(storagePath); !os.IsNotExist(err) {
		t.Fatalf("empty read state file must be removed, stat err=%v", err)
	}
}
