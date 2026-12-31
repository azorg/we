// File: "transcribe.go"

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

	"github.com/azorg/we/internal/cliui"
)

// transcribeCommand implements the CLI voice transcription command
// `we transcribe` (parity with TUI `/transcribe`).
type transcribeCommand struct{}

// Name implements App.
func (transcribeCommand) Name() string { return "transcribe" }

// Description implements App.
func (transcribeCommand) Description() string { return flatVoiceDescriptions["transcribe"] }

// transcribeRequest holds the parsed arguments of `we transcribe`.
type transcribeRequest struct {
	file  string
	lang  string
	model string
	out   string
}

// transcribeEvent is one JSONL event emitted by we-voice-helper transcribe.
type transcribeEvent struct {
	Event    string `json:"event"`
	Protocol int    `json:"protocol"`
	Stage    string `json:"stage"`
	Text     string `json:"text"`
	Code     string `json:"code"`
	Path     string `json:"path"`
	Bytes    int    `json:"bytes"`
}

// transcribeUsage writes the command grammar to stderr.
func transcribeUsage(w io.Writer) {
	outWriteln(w, "usage: we transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE")
	outWriteln(w, "  -l, -lang, --lang, --l auto|ru|en  transcription language")
	outWriteln(w, "  -model, --model, --m base|small    recognition model (default base)")
	outWriteln(w, "  -o, -out, --out FILE               UTF-8 text output file (default: input with .txt)")
}

// validTranscribePath validates a path argument before home expansion.
func validTranscribePath(value string) bool {
	if value == "" || len(value) > 4096 || strings.ContainsRune(value, 0) {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// parseTranscribeArgs parses flags and the single input file for `we transcribe`.
func parseTranscribeArgs(args []string) (transcribeRequest, bool) {
	var req transcribeRequest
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
				return req, false
			}
			next := func() (string, bool) {
				if hasValue {
					return value, true
				}
				if i+1 >= len(args) {
					return "", false
				}
				i++
				return args[i], true
			}
			switch name {
			case "lang", "l":
				v, ok := next()
				if !ok || (v != "auto" && v != "ru" && v != "en") {
					return req, false
				}
				req.lang = v
			case "model", "m":
				v, ok := next()
				if !ok || (v != "base" && v != "small") {
					return req, false
				}
				req.model = v
			case "out", "o":
				v, ok := next()
				if !ok || !validTranscribePath(v) {
					return req, false
				}
				req.out = v
			default:
				return req, false
			}
			continue
		}
		if req.file != "" || !validTranscribePath(arg) {
			return req, false
		}
		req.file = arg
	}
	if req.file == "" {
		return req, false
	}
	lower := strings.ToLower(req.file)
	if !strings.HasSuffix(lower, ".wav") && !strings.HasSuffix(lower, ".flac") {
		return req, false
	}
	if req.out != "" && req.out == req.file {
		return req, false
	}
	return req, true
}

// transcribeHelperArgs builds the restricted helper argv for transcription.
func transcribeHelperArgs(language string, home, modelPath, vadPath string) []string {
	args := []string{
		"transcribe", "--lang", language,
		"--model-path", modelPath, "--vad-model", vadPath, "--home", home,
	}
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" {
		args = append(args, "--runtime-dir", runtime)
	}
	if server := os.Getenv("PULSE_SERVER"); strings.HasPrefix(server, "unix:/") && !strings.ContainsAny(server, " \t\r\n;{},\x00") {
		args = append(args, "--pulse-server", server)
	}
	return args
}

// transcribeModelPaths resolves the effective model and VAD model paths.
func transcribeModelPaths(model string, settings saySettings, home string) (string, string) {
	modelPath := settings.ModelPath
	if model != settings.Model || modelPath == "" {
		modelPath = filepath.Join(home, ".cache", "we-voice", "ggml-"+model+".bin")
	}
	vadPath := settings.VadModelPath
	if vadPath == "" {
		vadPath = filepath.Join(home, ".cache", "we-voice", "ggml-silero-v6.2.0.bin")
	}
	return modelPath, vadPath
}

// invalidTranscribeEventText reports NUL or invalid UTF-8 helper text fields.
func invalidTranscribeEventText(event transcribeEvent) bool {
	for _, value := range []string{event.Event, event.Stage, event.Text, event.Code, event.Path} {
		if strings.ContainsRune(value, 0) || !utf8.ValidString(value) {
			return true
		}
	}
	return false
}

// Run implements App.
func (a transcribeCommand) Run(ctx context.Context, streams IO, args []string) int {
	const label = "we transcribe"
	if handled, code := handleHierHelp(streams, "transcribe", args); handled {
		return code
	}
	req, ok := parseTranscribeArgs(args)
	if !ok {
		transcribeUsage(streams.Stderr)
		return 2
	}
	const usageErr = 2
	expanded, err := expandSayFile(req.file)
	if err != nil || !validTranscribePath(expanded) {
		transcribeUsage(streams.Stderr)
		return usageErr
	}
	absFile, err := filepath.Abs(expanded)
	if err != nil {
		transcribeUsage(streams.Stderr)
		return usageErr
	}
	outPath := ""
	if req.out != "" {
		expandedOut, oerr := expandSayFile(req.out)
		if oerr != nil || !validTranscribePath(expandedOut) {
			transcribeUsage(streams.Stderr)
			return usageErr
		}
		absOut, aerr := filepath.Abs(expandedOut)
		if aerr != nil {
			transcribeUsage(streams.Stderr)
			return usageErr
		}
		if filepath.Clean(absOut) == filepath.Clean(absFile) {
			transcribeUsage(streams.Stderr)
			return usageErr
		}
		outPath = absOut
	} else {
		outPath = strings.TrimSuffix(absFile, filepath.Ext(absFile)) + ".txt"
	}
	settings := voiceSettings()
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		outWritef(streams.Stderr, "%s: home directory unavailable\n", label)
		return 1
	}
	language := req.lang
	if language == "" {
		language = settings.Language
	}
	switch language {
	case "auto", "ru", "en":
	default:
		language = "auto"
	}
	model := req.model
	if model == "" {
		model = settings.Model
	}
	if model != "base" && model != "small" {
		model = "base"
	}
	modelPath, vadPath := transcribeModelPaths(model, settings, home)
	helper, err := exec.LookPath("we-voice-helper")
	if err != nil {
		outWritef(streams.Stderr, "%s: we-voice-helper not found on PATH (install the voice extension helper)\n", label)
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
	// #nosec G204 -- helper is we-voice-helper located on PATH; args are built by transcribeHelperArgs
	cmd := exec.CommandContext(runCtx, helper, transcribeHelperArgs(language, home, modelPath, vadPath)...)
	cmd.Env = os.Environ()
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 3 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
		return 1
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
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
		return writeSayFrame(stdin, map[string]string{"cmd": "cancel"})
	}
	if err := cmd.Start(); err != nil {
		outWritef(streams.Stderr, "%s: %v\n", label, err)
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
		if !utf8.ValidString(line) {
			outWritef(streams.Stderr, "%s: invalid helper text\n", label)
			result = 1
			done = true
			break
		}
		var event transcribeEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			outWritef(streams.Stderr, "%s: malformed helper output\n", label)
			result = 1
			done = true
			break
		}
		if invalidTranscribeEventText(event) {
			outWritef(streams.Stderr, "%s: invalid helper text\n", label)
			result = 1
			done = true
			break
		}
		switch event.Event {
		case "ready":
			if event.Protocol != 1 {
				outWritef(streams.Stderr, "%s: unsupported helper protocol\n", label)
				result = 1
				done = true
				break
			}
			frame := map[string]string{"cmd": "transcribe", "file": absFile, "out": outPath}
			if err := writeFrame(frame); err != nil {
				outWritef(streams.Stderr, "%s: write helper failed\n", label)
				result = 1
				done = true
			}
		case "progress":
		case "done":
			path := event.Path
			if path == "" {
				path = outPath
			}
			outWriteln(streams.Stdout, path)
			result = 0
			done = true
		case "cancelled", "stopped":
			result = 130
			done = true
		case "error":
			outWritef(streams.Stderr, "%s: helper error: %s\n", label, event.Code)
			result = 1
			done = true
		}
		if done {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		outWritef(streams.Stderr, "%s: malformed helper output\n", label)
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

// EOF: "transcribe.go"
