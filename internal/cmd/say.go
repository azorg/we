// File: "say.go"

package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/azorg/cterm/pkg/expandhome"
	"github.com/azorg/we/internal/cliui"
)

// saySettings are the optional voice extension settings used by `we say`.
type saySettings struct {
	Engine       string
	Player       string
	OutputDevice string
	Voice        string
	PiperCommand string
	PiperModel   string
	PiperSHA     string
	PiperModelEn string
	PiperSHAEn   string
	Language     string
	ReadLanguage string
	SayLanguage  string
	VoiceDir     string
	Model        string
	ModelPath    string
	VadModelPath string
	MaxSeconds   int

	DictationShortcut string
	CancelShortcut    string
	ReadShortcut      string
}

// sayEvent is one JSONL event emitted by we-voice-helper.
type sayEvent struct {
	Event    string `json:"event"`
	Protocol int    `json:"protocol"`
	Text     string `json:"text"`
	Code     string `json:"code"`
}

// sayCommand implements the CLI voice-speech commands `we say` and
// `we say-test` (parity with TUI `/say` and `/say-test`).
type sayCommand struct {
	name   string
	prefix string
}

// label returns the user-facing command invocation prefix.
func (a sayCommand) label() string {
	if a.prefix != "" {
		return a.prefix
	}
	return "we " + a.name
}

// Name implements App.
func (a sayCommand) Name() string { return a.name }

// Description implements App.
func (a sayCommand) Description() string {
	if a.name == "say-test" {
		return "speak a deterministic test phrase in the configured language"
	}
	return "speak text, a Markdown/text file, or a deterministic test phrase locally"
}

// voiceSettings loads optional installed voice settings and falls back to defaults.
func voiceSettings() saySettings {
	settings := saySettings{
		Engine: "espeak", Player: "paplay", Language: "auto", ReadLanguage: "auto", SayLanguage: "auto", Model: "base", MaxSeconds: 240,
		DictationShortcut: "alt+v", CancelShortcut: "alt+x", ReadShortcut: "alt+r",
	}
	_, store, err := userSettings("voice")
	if err != nil || store == nil {
		return settings
	}
	get := func(key string) string {
		value, _, err := store.Get(key)
		if err != nil || value == nil {
			return ""
		}
		if text, ok := value.(string); ok {
			return text
		}
		return ""
	}
	if v := get("tts_engine"); v != "" {
		settings.Engine = v
	}
	if v := get("player"); v != "" {
		settings.Player = v
	}
	settings.OutputDevice = get("output_device")
	settings.Voice = get("voice")
	settings.PiperCommand = get("piper_command")
	settings.PiperModel = get("piper_model")
	settings.PiperSHA = get("piper_sha256")
	settings.PiperModelEn = get("piper_model_en")
	settings.PiperSHAEn = get("piper_sha256_en")
	if v := get("language"); v != "" {
		settings.Language = v
	}
	if v := get("read_language"); v != "" {
		settings.ReadLanguage = v
	}
	if v := get("say_language"); v != "" {
		settings.SayLanguage = v
	}
	settings.VoiceDir = get("piper_voice_dir")
	if v := strings.ToLower(get("dictation_shortcut")); v != "" {
		settings.DictationShortcut = v
	}
	if v := strings.ToLower(get("cancel_shortcut")); v != "" {
		settings.CancelShortcut = v
	}
	if v := strings.ToLower(get("read_shortcut")); v != "" {
		settings.ReadShortcut = v
	}
	if v := get("model"); v != "" {
		settings.Model = v
	}
	settings.ModelPath = get("model_path")
	settings.VadModelPath = get("vad_model_path")
	if value, _, err := store.Get("max_seconds"); err == nil {
		if seconds, ok := value.(float64); ok && seconds >= 5 && seconds <= 240 {
			settings.MaxSeconds = int(seconds)
		}
	}
	return settings
}

// sayLanguage selects the language and tandem mode for one speech command.
func sayLanguage(explicit string, settings saySettings) (string, bool) {
	switch explicit {
	case "mixed":
		return "auto", true
	case "auto", "ru", "en":
		return explicit, false
	}
	switch settings.SayLanguage {
	case "mixed":
		return "auto", true
	case "ru", "en":
		return settings.SayLanguage, false
	}
	switch settings.Language {
	case "auto", "ru", "en":
		return settings.Language, false
	}
	return "ru", false
}

// sayUsage writes the command grammar to stderr.
func sayUsage(w io.Writer, label string) {
	if strings.HasSuffix(label, "say-test") {
		outWriteln(w, "usage: "+label+" [--lang auto|ru|en]")
		outWriteln(w, "  -l, -lang, --lang, --l auto|ru|en  speech language")
		return
	}
	outWriteln(w, "usage: "+label+" [--lang auto|ru|en|mixed] [--file FILE] [--out FILE] [--] [TEXT...]")
	outWriteln(w, "  -f, -file, --file, --f FILE   read Markdown or plain text from a regular UTF-8 file")
	outWriteln(w, "  -l, -lang, --lang, --l auto|ru|en|mixed  speech language (mixed = RU/EN tandem)")
	outWriteln(w, "  -o, -out, --out, --wav, -wav FILE  save audio to a new WAV/MP3/OGG file instead of playing")
}

// parseSayArgs parses flags and text arguments for `we say`.
func parseSayArgs(args []string) (file, language, out, text string, code int) {
	var parts []string
	endFlags := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !endFlags && arg == "--" {
			endFlags = true
			continue
		}
		if !endFlags && strings.HasPrefix(arg, "-") && arg != "-" {
			name, value, hasValue, ok := splitOption(arg)
			if !ok {
				return "", "", "", "", 2
			}
			switch name {
			case "file", "f":
				if hasValue {
					file = value
				} else {
					if i+1 >= len(args) {
						return "", "", "", "", 2
					}
					i++
					file = args[i]
				}
				if file == "" || strings.ContainsRune(file, 0) || len(file) > 4096 {
					return "", "", "", "", 2
				}
			case "lang", "l":
				if hasValue {
					language = value
				} else {
					if i+1 >= len(args) {
						return "", "", "", "", 2
					}
					i++
					language = args[i]
				}
				if language != "auto" && language != "ru" && language != "en" && language != "mixed" {
					return "", "", "", "", 2
				}
			case "out", "o", "wav":
				if hasValue {
					out = value
				} else {
					if i+1 >= len(args) {
						return "", "", "", "", 2
					}
					i++
					out = args[i]
				}
				if out == "" || strings.ContainsRune(out, 0) || len(out) > 4096 {
					return "", "", "", "", 2
				}
				for _, r := range out {
					if r < 0x20 || r == 0x7f {
						return "", "", "", "", 2
					}
				}
			default:
				return "", "", "", "", 2
			}
			continue
		}
		parts = append(parts, arg)
	}
	text = strings.Join(parts, " ")
	if file != "" && text != "" {
		return "", "", "", "", 2
	}
	return file, language, out, text, 0
}

// sayHelperArgs builds the restricted helper argv for speech.
func sayHelperArgs(language string, settings saySettings, langSwitch bool) []string {
	args := []string{"tts", "--engine", settings.Engine, "--lang", language, "--player", settings.Player}
	if langSwitch {
		args = append(args, "--lang-switch")
	}
	if settings.OutputDevice != "" {
		args = append(args, "--output-device", settings.OutputDevice)
	}
	if settings.Voice != "" {
		args = append(args, "--voice", settings.Voice)
	}
	model, sha := settings.PiperModel, settings.PiperSHA
	enModel, enSHA := settings.PiperModelEn, settings.PiperSHAEn
	if model == "" && language == "en" && enModel != "" {
		model, sha, enModel, enSHA = enModel, enSHA, "", ""
	}
	if settings.PiperCommand != "" {
		args = append(args, "--piper-command", settings.PiperCommand)
	}
	if model != "" {
		args = append(args, "--piper-model", model)
	}
	if sha != "" {
		args = append(args, "--piper-sha256", sha)
	}
	if enModel != "" {
		args = append(args, "--piper-model-en", enModel)
	}
	if enSHA != "" {
		args = append(args, "--piper-sha256-en", enSHA)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		args = append(args, "--home", home)
	}
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" {
		args = append(args, "--runtime-dir", runtime)
	}
	if server := os.Getenv("PULSE_SERVER"); strings.HasPrefix(server, "unix:/") && !strings.ContainsAny(server, " \t\r\n;{},\x00") {
		args = append(args, "--pulse-server", server)
	}
	return args
}

// writeSayFrame sends one helper command as a bounded JSON line.
func writeSayFrame(w io.Writer, payload map[string]string) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = w.Write(append(data, '\n'))
	return err
}

// expandSayFile resolves a leading tilde and validates the path length.
func expandSayFile(raw string) (string, error) {
	if raw == "" || strings.ContainsRune(raw, 0) || len(raw) > 4096 {
		return "", exec.ErrNotFound
	}
	expanded, err := expandhome.ExpandHome(raw)
	if err != nil {
		return "", err
	}
	return expanded, nil
}

// watchSayInterrupt reads terminal keys while speech is active. Escape and
// Ctrl+C cancel playback; escape sequences for arrows and function keys are
// consumed without cancelling. It returns a stop function for the reader.
func watchSayInterrupt(r *bufio.Reader, fd uintptr, cancel context.CancelFunc, interrupted *atomic.Bool) func() {
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			default:
			}
			b, ok, err := cliui.ReadByteTimeout(r, fd, 100*time.Millisecond)
			if err != nil {
				return
			}
			if !ok {
				continue
			}
			if b == 0x03 {
				interrupted.Store(true)
				cancel()
				return
			}
			if b != 0x1b {
				continue
			}
			next, nextOK, nextErr := cliui.ReadByteTimeout(r, fd, 50*time.Millisecond)
			if nextErr != nil {
				return
			}
			if nextOK && (next == '[' || next == 'O') {
				for {
					ch, chOK, chErr := cliui.ReadByteTimeout(r, fd, 50*time.Millisecond)
					if chErr != nil {
						return
					}
					if !chOK || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '~' {
						break
					}
				}
				continue
			}
			interrupted.Store(true)
			cancel()
			return
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(done) })
	}
}

// Run implements App.
func (a sayCommand) Run(ctx context.Context, streams IO, args []string) int {
	helpPrefix := a.name
	if a.prefix != "" {
		helpPrefix = "voice"
	}
	if handled, code := handleHierHelp(streams, helpPrefix, args); handled {
		return code
	}
	file, languageFlag, outputFlag, text, code := parseSayArgs(args)
	if code != 0 {
		sayUsage(streams.Stderr, a.label())
		return code
	}
	settings := voiceSettings()
	filePath := ""
	if a.name == "say-test" {
		if file != "" || outputFlag != "" || text != "" || languageFlag == "mixed" {
			sayUsage(streams.Stderr, a.label())
			return 2
		}
		if languageFlag == "" {
			languageFlag = settings.Language
		}
		if languageFlag != "en" {
			languageFlag = "ru"
		}
		if languageFlag == "en" {
			text = "Hello! This is a test phrase for checking."
		} else {
			text = "Привет! Это тестовая фраза для проверки."
		}
	}
	if file != "" {
		expanded, err := expandSayFile(file)
		if err != nil {
			outWritef(streams.Stderr, "%s: invalid file path\n", a.label())
			return 2
		}
		filePath = expanded
	}
	outPath := ""
	if outputFlag != "" {
		expanded, err := expandSayFile(outputFlag)
		if err != nil {
			outWritef(streams.Stderr, "%s: invalid output path\n", a.label())
			return 2
		}
		if absolute, aerr := filepath.Abs(expanded); aerr == nil {
			expanded = absolute
		}
		outPath = expanded
	}
	language, langSwitch := sayLanguage(languageFlag, settings)
	if filePath == "" && text == "" {
		if language == "en" {
			text = "Hello! This is a test phrase for checking."
		} else {
			text = "Привет! Это тестовая фраза для проверки."
		}
		language = "ru"
		if text == "Hello! This is a test phrase for checking." {
			language = "en"
		}
	}
	helper, err := exec.LookPath("we-voice-helper")
	if err != nil {
		outWritef(streams.Stderr, "%s: we-voice-helper not found on PATH (install the voice extension helper)\n", a.label())
		return 1
	}
	rootCtx, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	runCtx, cancelRun := context.WithCancel(rootCtx)
	defer cancelRun()
	var interrupted atomic.Bool
	var stopWatch func()
	var restoreInput func()
	if in, ok := streams.Stdin.(*os.File); ok && cliui.IsTerminal(in) {
		if restore, rerr := cliui.MakeCbreak(in); rerr == nil {
			restoreInput = restore
			stopWatch = watchSayInterrupt(bufio.NewReader(in), in.Fd(), cancelRun, &interrupted)
		}
	}
	defer func() {
		if stopWatch != nil {
			stopWatch()
		}
		if restoreInput != nil {
			restoreInput()
		}
	}()
	// #nosec G204 -- helper is we-voice-helper located on PATH; args are built by sayHelperArgs
	cmd := exec.CommandContext(runCtx, helper, sayHelperArgs(language, settings, langSwitch)...)
	cmd.Env = os.Environ()
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 3 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", a.label(), err)
		return 1
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", a.label(), err)
		return 1
	}
	var writeMu sync.Mutex
	writeFrame := func(payload map[string]string) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return writeSayFrame(stdin, payload)
	}
	stopSent := false
	cmd.Cancel = func() error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if stopSent {
			return nil
		}
		stopSent = true
		return writeSayFrame(stdin, map[string]string{"cmd": "stop"})
	}
	if err := cmd.Start(); err != nil {
		outWritef(streams.Stderr, "%s: %v\n", a.label(), err)
		return 1
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), 128*1024)
	result := 1
	done := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var event sayEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			outWritef(streams.Stderr, "%s: malformed helper output\n", a.label())
			result = 1
			break
		}
		switch event.Event {
		case "ready":
			if event.Protocol != 1 {
				outWritef(streams.Stderr, "%s: unsupported helper protocol\n", a.label())
				result = 1
				break
			}
			frame := map[string]string{"cmd": "say"}
			if filePath != "" {
				frame["file"] = filePath
			} else {
				frame["text"] = text
			}
			if outPath != "" {
				frame["out"] = outPath
			}
			if err := writeFrame(frame); err != nil {
				outWritef(streams.Stderr, "%s: write helper failed\n", a.label())
				result = 1
				done = true
			}
		case "chunk":
			if event.Text == "" || strings.ContainsRune(event.Text, 0) || !utf8.ValidString(event.Text) {
				outWritef(streams.Stderr, "%s: invalid helper text\n", a.label())
				result = 1
				done = true
				break
			}
			outWriteln(streams.Stdout, event.Text)
		case "done":
			done = true
			result = 0
		case "stopped", "cancelled":
			done = true
			result = 130
		case "error":
			outWritef(streams.Stderr, "%s: helper error: %s\n", a.label(), event.Code)
			result = 1
			done = true
		}
		if done {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		outWritef(streams.Stderr, "%s: helper output failed\n", a.label())
		result = 1
	}
	wasInterrupted := interrupted.Load() || runCtx.Err() != nil
	if !done && runCtx.Err() != nil {
		result = 130
	}
	if wasInterrupted {
		result = 130
	}
	if done && result == 0 {
		_ = writeFrame(map[string]string{"cmd": "quit"})
	}
	if stopWatch != nil {
		stopWatch()
		stopWatch = nil
	}
	if restoreInput != nil {
		restoreInput()
		restoreInput = nil
	}
	if wasInterrupted {
		outWriteln(streams.Stdout, "")
	}
	_ = stdin.Close()
	waitDone := make(chan struct{})
	go func() { _ = cmd.Wait(); waitDone <- struct{}{} }()
	select {
	case <-waitDone:
	case <-time.After(4 * time.Second):
		_ = cmd.Process.Kill()
		<-waitDone
	}
	return result
}

// EOF: "say.go"
