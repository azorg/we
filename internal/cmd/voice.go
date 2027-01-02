// File: "voice.go"

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/internal/perm"
)

// flatVoiceApp implements one flat voice command: we voice-* or we say-*.
// Names match TUI slash commands one-to-one (voice-stop <-> /voice-stop)
// so users learn one naming scheme for both interfaces.
type flatVoiceApp struct {
	name string
}

// Name implements App.
func (a flatVoiceApp) Name() string { return a.name }

// Description implements App.
func (a flatVoiceApp) Description() string {
	return flatVoiceDescriptions[a.name]
}

// flatVoiceDescriptions maps each flat voice applet to its one-line help.
var flatVoiceDescriptions = map[string]string{
	"voice":                  "start or stop dictation (TUI); settings and diagnostics via voice-settings",
	"voice-stop":             "cancel active dictation",
	"voice-level":            "toggle the microphone level probe",
	"voice-lang":             "show or set the shared input/output language",
	"voice-model":            "show or set the dictation model",
	"voice-settings":         "show input settings and diagnostics",
	"say":                    "speak text, a Markdown/text file, or the current-language test phrase",
	"say-test":               "speak a deterministic test phrase",
	"say-list":               "list installed narrator voices",
	"say-select":             "select an installed narrator voice",
	"say-read":               "show or set spoken answers",
	"say-lang":               "show or set the saved output language",
	"say-engine":             "show or set the TTS engine",
	"say-player":             "show or set the local player",
	"say-settings":           "show output settings and diagnostics",
	"say-stop":               "stop active playback",
	"transcribe":             "transcribe a WAV or FLAC audio file to a UTF-8 text file",
	"voice-shortcuts":        "list, set or reset voice/say shortcuts",
	"voice-shortcuts-wizard": "step-by-step voice/say shortcuts wizard",
}

// Run implements App.
func (a flatVoiceApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, a.name, args); handled {
		return code
	}
	switch a.name {
	case "say":
		return sayCommand{name: "say"}.Run(ctx, streams, args)
	case "say-test":
		return sayCommand{name: "say-test"}.Run(ctx, streams, args)
	case "transcribe":
		return transcribeCommand{}.Run(ctx, streams, args)
	case "voice":
		if len(args) != 0 {
			outWritef(streams.Stderr, "usage: we voice\n")
			return 2
		}
		outWriteln(streams.Stderr, "we voice: dictation is available in the TUI (/voice); use we voice-settings and other voice-* commands here")
		return 1
	case "voice-stop":
		if len(args) != 0 {
			outWriteln(streams.Stderr, "usage: we voice-stop")
			return 2
		}
		outWriteln(streams.Stderr, "we voice-stop: dictation runs in the TUI (/voice-stop)")
		return 1
	case "voice-level":
		if len(args) != 0 {
			outWriteln(streams.Stderr, "usage: we voice-level")
			return 2
		}
		outWriteln(streams.Stderr, "we voice-level: the microphone level probe runs in the TUI (/voice-level)")
		return 1
	case "voice-lang":
		return voiceSettingCLI(streams, "we voice-lang", "Voice lang", "language", []string{"auto", "ru", "en"}, args)
	case "voice-model":
		return voiceSettingCLI(streams, "we voice-model", "Voice model", "model", []string{"base", "small"}, args)
	case "voice-settings":
		if len(args) != 0 {
			outWriteln(streams.Stderr, "usage: we voice-settings")
			return 2
		}
		settings := voiceSettings()
		outWritef(streams.Stdout, "Voice settings: language=%s model=%s max_seconds=%d\n",
			settings.Language, settings.Model, settings.MaxSeconds)
		return 0
	case "say-list":
		if len(args) != 0 {
			outWriteln(streams.Stderr, "usage: we say-list")
			return 2
		}
		return voiceListCLI(ctx, streams)
	case "say-select":
		return voiceSelectCLI(ctx, streams, args)
	case "say-read":
		return voiceReadCLI(streams, args)
	case "say-engine":
		return voiceSettingCLI(streams, "we say-engine", "Say engine", "tts_engine", []string{"espeak", "piper"}, args)
	case "say-lang":
		return voiceSettingCLI(streams, "we say-lang", "Say lang", "say_language", []string{"auto", "ru", "en", "mixed"}, args)
	case "say-player":
		return voiceSettingCLI(streams, "we say-player", "Say player", "player", []string{"paplay", "aplay", "pw-play"}, args)
	case "say-settings":
		if len(args) != 0 {
			outWriteln(streams.Stderr, "usage: we say-settings")
			return 2
		}
		settings := voiceSettings()
		mode, _ := voiceReadMode()
		outWritef(streams.Stdout, "Say settings: language=%s read=%s engine=%s player=%s voice=%s\n",
			settings.Language, mode, settings.Engine, settings.Player, settings.Voice)
		return 0
	case "say-stop":
		if len(args) != 0 {
			outWriteln(streams.Stderr, "usage: we say-stop")
			return 2
		}
		outWriteln(streams.Stderr, "we say-stop: active playback is stopped by the TUI (/say-stop) or by interrupting we say")
		return 1
	case "voice-shortcuts":
		return voiceShortcutsCLI(streams, args)
	case "voice-shortcuts-wizard":
		return voiceShortcutsWizardCLI(streams, args)
	}
	outWritef(streams.Stderr, "we %s: unknown voice command\n", a.name)
	return 2
}

// extSettingsHandle wraps extension settings for CLI subcommands.
type extSettingsHandle struct {
	store interface {
		Get(string) (any, string, error)
		Set(string, any) error
	}
}

// voiceStore loads the installed voice extension settings for writes.
func voiceStore() (*extSettingsHandle, error) {
	_, store, err := userSettings("voice")
	if err != nil || store == nil {
		return nil, errors.New("voice extension settings unavailable (install extensions/voice)")
	}
	return &extSettingsHandle{store: store}, nil
}

// voiceDir returns the configured or derived installed-voices directory.
func voiceDir(settings saySettings) string {
	if settings.VoiceDir != "" {
		return settings.VoiceDir
	}
	for _, value := range []string{settings.PiperModel, settings.PiperModelEn} {
		if value != "" {
			if index := strings.LastIndex(value, "/"); index > 0 {
				return value[:index]
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home + "/.local/share/we-voice/voices"
	}
	return ""
}

// voiceListResult is the helper voices JSON result.
type voiceListResult struct {
	OK     bool     `json:"ok"`
	Dir    string   `json:"dir"`
	Name   string   `json:"name"`
	Lang   string   `json:"lang"`
	Path   string   `json:"path"`
	SHA256 string   `json:"sha256"`
	Issues []string `json:"issues"`
	Voices []struct {
		Name string `json:"name"`
		Lang string `json:"lang"`
	} `json:"voices"`
}

// lookupVoiceHelper resolves the optional external we-voice-helper on PATH.
// When it is missing the error names the usual install location or the fix.
func lookupVoiceHelper() (string, error) {
	helper, err := exec.LookPath("we-voice-helper")
	if err == nil {
		return helper, nil
	}
	const prefix = "we-voice-helper not found on PATH"
	home, herr := os.UserHomeDir()
	if herr != nil || home == "" {
		return "", errors.New(prefix + `; install it with "make install-lua-extensions" and add ~/.local/bin to PATH`)
	}
	installed := filepath.Join(home, ".local", "bin", "we-voice-helper")
	if info, statErr := os.Stat(installed); statErr == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
		return "", fmt.Errorf("%s; found %s - add %s to PATH", prefix, installed, filepath.Dir(installed))
	}
	return "", errors.New(prefix + `; install it with "make install-lua-extensions" and add ~/.local/bin to PATH`)
}

// runVoiceHelperJSON runs the local helper voices mode and decodes its JSON.
func runVoiceHelperJSON(ctx context.Context, args ...string) (voiceListResult, error) {
	var result voiceListResult
	helper, err := lookupVoiceHelper()
	if err != nil {
		return result, err
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return result, errors.New("home directory unavailable")
	}
	full := []string{"voices", "--home", home}
	full = append(full, args...)
	// #nosec G204 -- helper is we-voice-helper located on PATH; args are fixed subcommands
	cmd := exec.CommandContext(ctx, helper, full...)
	cmd.Env = os.Environ()
	cmd.Stderr = io.Discard
	output, err := cmd.Output()
	if err != nil {
		return result, errors.New("helper voices command failed")
	}
	if len(output) > 64*1024 || !utf8.Valid(output) {
		return result, errors.New("invalid helper output")
	}
	if err := json.Unmarshal(output, &result); err != nil || !result.OK {
		if len(result.Issues) > 0 && result.Issues[0] != "" {
			return result, errors.New(result.Issues[0])
		}
		return result, errors.New("voice list unavailable")
	}
	return result, nil
}

// voiceSettingCLI shows or sets one enumerated extension setting.
func voiceSettingCLI(streams IO, prefix, label, key string, choices []string, args []string) int {
	if len(args) > 1 {
		outWritef(streams.Stderr, "usage: %s [%s]\n", prefix, strings.Join(choices, "|"))
		return 2
	}
	if len(args) == 0 {
		settings := voiceSettings()
		current := ""
		switch key {
		case "language":
			current = settings.Language
		case "say_language":
			current = settings.SayLanguage
		case "model":
			current = settings.Model
		case "tts_engine":
			current = settings.Engine
		case "player":
			current = settings.Player
		}
		outWritef(streams.Stdout, "%s: %s\n", label, current)
		return 0
	}
	allowed := false
	for _, choice := range choices {
		if args[0] == choice {
			allowed = true
			break
		}
	}
	if !allowed {
		outWritef(streams.Stderr, "usage: %s [%s]\n", prefix, strings.Join(choices, "|"))
		return 2
	}
	handle, err := voiceStore()
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", prefix, err)
		return 1
	}
	if err := handle.store.Set(key, args[0]); err != nil {
		outWritef(streams.Stderr, "%s: settings write failed\n", prefix)
		return 1
	}
	if key == "language" {
		_ = handle.store.Set("read_language", args[0])
	}
	outWritef(streams.Stdout, "%s: %s\n", label, args[0])
	return 0
}

const (
	voiceReadEnabledPrefix = "read-enabled:"
	voiceReadOncePrefix    = "read-once:"
)

// voiceReadStorage returns the per-extension storage and canonical workspace
// used by the workspace-scoped /say-read setting.
func voiceReadStorage() (*extensionStorage, string, error) {
	ws, err := perm.CanonicalWorkspace("")
	if err != nil {
		return nil, "", err
	}
	cfg := loadDefaultConfig()
	store, err := newExtensionStorage(cfg.EffectiveAgentDir(), "voice")
	if err != nil {
		return nil, "", err
	}
	return store, ws, nil
}

// voiceReadState reports the workspace-scoped read flags.
func voiceReadState() (enabled, once bool, err error) {
	store, ws, err := voiceReadStorage()
	if err != nil {
		return false, false, err
	}
	if value, ok, err := store.get(voiceReadEnabledPrefix + ws); err != nil {
		return false, false, err
	} else if ok && value == true {
		enabled = true
	}
	if value, ok, err := store.get(voiceReadOncePrefix + ws); err != nil {
		return false, false, err
	} else if ok && value == true {
		once = true
	}
	return enabled, once, nil
}

// voiceReadMode returns the effective spoken-answer mode: off, on, or once.
func voiceReadMode() (string, error) {
	enabled, once, err := voiceReadState()
	if err != nil {
		return "off", err
	}
	if once {
		return "once", nil
	}
	if enabled {
		return "on", nil
	}
	return "off", nil
}

// setVoiceReadFlag writes or clears one workspace-scoped flag.
func setVoiceReadFlag(store *extensionStorage, key string, active bool) error {
	if active {
		return store.set(key, true)
	}
	_, err := store.delete(key)
	return err
}

// voiceSetReadMode applies on, off, once or toggle to the current workspace.
func voiceSetReadMode(action string) (string, error) {
	store, ws, err := voiceReadStorage()
	if err != nil {
		return "", err
	}
	enabledKey, onceKey := voiceReadEnabledPrefix+ws, voiceReadOncePrefix+ws
	mode := action
	if mode == "toggle" {
		enabled, once, err := voiceReadState()
		if err != nil {
			return "", err
		}
		if enabled || once {
			mode = "off"
		} else {
			mode = "on"
		}
	}
	switch mode {
	case "on":
		if err := setVoiceReadFlag(store, enabledKey, true); err != nil {
			return "", err
		}
		if err := setVoiceReadFlag(store, onceKey, false); err != nil {
			return "", err
		}
		return "on", nil
	case "off":
		if err := setVoiceReadFlag(store, enabledKey, false); err != nil {
			return "", err
		}
		if err := setVoiceReadFlag(store, onceKey, false); err != nil {
			return "", err
		}
		return "off", nil
	case "once":
		if err := setVoiceReadFlag(store, enabledKey, false); err != nil {
			return "", err
		}
		if err := setVoiceReadFlag(store, onceKey, true); err != nil {
			return "", err
		}
		return "once", nil
	default:
		return "", errors.New("invalid reading mode")
	}
}

// voiceReadCLI shows or changes spoken-answers reading for new turns.
func voiceReadCLI(streams IO, args []string) int {
	if len(args) > 1 {
		outWriteln(streams.Stderr, "usage: we say-read [on|off|once|toggle|status]")
		return 2
	}
	action := "status"
	if len(args) == 1 {
		action = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch action {
	case "status":
		mode, err := voiceReadMode()
		if err != nil {
			outWritef(streams.Stderr, "we say-read: %v\n", err)
			return 1
		}
		outWritef(streams.Stdout, "Voice reading: %s\n", mode)
		return 0
	case "on", "off", "once", "toggle":
	default:
		outWriteln(streams.Stderr, "usage: we say-read [on|off|once|toggle|status]")
		return 2
	}
	mode, err := voiceSetReadMode(action)
	if err != nil {
		outWritef(streams.Stderr, "we say-read: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "Voice reading: %s\n", mode)
	return 0
}

// voiceListCLI lists installed voices for the configured engine.
func voiceListCLI(ctx context.Context, streams IO) int {
	settings := voiceSettings()
	if settings.Engine != "piper" {
		voice := settings.Voice
		if voice == "" {
			voice = "default"
		}
		outWritef(streams.Stdout, "Voice: espeak voice=%s; use we say-select NAME or we ext config voice voice NAME\n", voice)
		return 0
	}
	result, err := runVoiceHelperJSON(ctx, "--dir", voiceDir(settings))
	if err != nil {
		outWritef(streams.Stderr, "we say-list: %v\n", err)
		return 1
	}
	var names []string
	for _, item := range result.Voices {
		if item.Name != "" && (item.Lang == "ru" || item.Lang == "en") {
			names = append(names, item.Name+" ("+item.Lang+")")
		}
	}
	if len(names) == 0 {
		outWritef(streams.Stderr, "we say-list: no piper voices in %s\n", voiceDir(settings))
		return 1
	}
	outWritef(streams.Stdout, "Voices: %s\n", strings.Join(names, ", "))
	return 0
}

// voiceSelectCLI selects an installed Piper voice or an eSpeak voice.
func voiceSelectCLI(ctx context.Context, streams IO, args []string) int {
	language, name := "", ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--lang" || arg == "-l" || arg == "-lang" || arg == "--l" {
			if i+1 >= len(args) || language != "" {
				outWriteln(streams.Stderr, "usage: we say-select [--lang ru|en] NAME")
				return 2
			}
			i++
			language = args[i]
			if language != "ru" && language != "en" {
				outWriteln(streams.Stderr, "usage: we say-select [--lang ru|en] NAME")
				return 2
			}
			continue
		}
		if strings.HasPrefix(arg, "-") || name != "" {
			outWriteln(streams.Stderr, "usage: we say-select [--lang ru|en] NAME")
			return 2
		}
		name = arg
	}
	if name == "" || strings.ContainsAny(name, " \t\r\n/\\") || len(name) > 128 {
		outWriteln(streams.Stderr, "usage: we say-select [--lang ru|en] NAME")
		return 2
	}
	settings := voiceSettings()
	handle, err := voiceStore()
	if err != nil {
		outWritef(streams.Stderr, "we say-select: %v\n", err)
		return 1
	}
	if settings.Engine != "piper" {
		if err := handle.store.Set("voice", name); err != nil {
			outWritef(streams.Stderr, "we say-select: settings write failed\n")
			return 1
		}
		outWritef(streams.Stdout, "Voice: espeak voice %s\n", name)
		return 0
	}
	result, err := runVoiceHelperJSON(ctx, "--dir", voiceDir(settings), "--name", name)
	if err != nil {
		outWritef(streams.Stderr, "we say-select: %v\n", err)
		return 1
	}
	if result.Path == "" || len(result.SHA256) != 64 {
		outWritef(streams.Stderr, "we say-select: voice list unavailable\n")
		return 1
	}
	if language == "" {
		language = result.Lang
	}
	if language != "ru" && language != "en" {
		outWritef(streams.Stderr, "we say-select: voice language unavailable\n")
		return 1
	}
	modelKey, shaKey := "piper_model", "piper_sha256"
	if language == "en" {
		modelKey, shaKey = "piper_model_en", "piper_sha256_en"
	}
	path := result.Path
	if home, herr := os.UserHomeDir(); herr == nil && home != "" && strings.HasPrefix(path, home+"/") {
		path = "~" + strings.TrimPrefix(path, home)
	}
	if err := handle.store.Set(modelKey, path); err != nil {
		outWritef(streams.Stderr, "we say-select: settings write failed\n")
		return 1
	}
	if err := handle.store.Set(shaKey, result.SHA256); err != nil {
		outWritef(streams.Stderr, "we say-select: settings write failed\n")
		return 1
	}
	if err := handle.store.Set("tts_engine", "piper"); err != nil {
		outWritef(streams.Stderr, "we say-select: settings write failed\n")
		return 1
	}
	outWritef(streams.Stdout, "Voice: %s (%s)\n", name, language)
	return 0
}

// voiceShortcutDef is one configurable voice/say shortcut setting.
type voiceShortcutDef struct {
	name  string
	key   string
	label string
	def   string
}

// voiceShortcutKeys is the single ordered list of configurable shortcuts.
var voiceShortcutKeys = []voiceShortcutDef{
	{"dictation", "dictation_shortcut", "Dictation", "alt+v"},
	{"cancel", "cancel_shortcut", "Cancel", "alt+x"},
	{"read", "read_shortcut", "Read answers", "alt+r"},
}

// voiceShortcutKeyRe validates shortcut keys accepted by the extension schema.
var voiceShortcutKeyRe = regexp.MustCompile(`^(ctrl|alt)\+[a-z]$`)

// voiceShortcutValues returns the effective shortcuts with fail-closed defaults.
func voiceShortcutValues(settings saySettings) map[string]string {
	values := map[string]string{}
	for _, def := range voiceShortcutKeys {
		raw := ""
		switch def.name {
		case "dictation":
			raw = settings.DictationShortcut
		case "cancel":
			raw = settings.CancelShortcut
		case "read":
			raw = settings.ReadShortcut
		}
		raw = strings.ToLower(raw)
		if voiceShortcutKeyRe.MatchString(raw) {
			values[def.name] = raw
		} else {
			values[def.name] = def.def
		}
	}
	return values
}

// voiceShortcutSummary formats current shortcut values in display order.
func voiceShortcutSummary(values map[string]string) string {
	parts := make([]string, 0, len(voiceShortcutKeys))
	for _, def := range voiceShortcutKeys {
		parts = append(parts, def.name+"="+values[def.name])
	}
	return strings.Join(parts, " ")
}

// voiceShortcutDefByName resolves a shortcut name or setting key.
func voiceShortcutDefByName(name string) (voiceShortcutDef, bool) {
	for _, def := range voiceShortcutKeys {
		if def.name == name || def.key == name {
			return def, true
		}
	}
	return voiceShortcutDef{}, false
}

// voiceShortcutConflict reports another shortcut that already uses key.
func voiceShortcutConflict(values map[string]string, name, key string) string {
	for _, def := range voiceShortcutKeys {
		if def.name != name && values[def.name] == key {
			return def.name
		}
	}
	return ""
}

// voiceShortcutsCLI lists, shows, sets or resets voice/say shortcuts.
func voiceShortcutsCLI(streams IO, args []string) int {
	usage := "usage: we voice-shortcuts [NAME [KEY]|reset|--defaults]"
	values := voiceShortcutValues(voiceSettings())
	if len(args) == 0 {
		outWritef(streams.Stdout, "Voice shortcuts: %s\n", voiceShortcutSummary(values))
		outWritef(streams.Stdout, "Defaults: dictation=%s cancel=%s read=%s\n",
			voiceShortcutKeys[0].def, voiceShortcutKeys[1].def, voiceShortcutKeys[2].def)
		outWriteln(streams.Stdout, "Escape is the fixed TUI interrupt key and is not configurable.")
		outWriteln(streams.Stdout, "Set: we voice-shortcuts NAME KEY; reset: we voice-shortcuts --defaults; wizard: we voice-shortcuts-wizard.")
		return 0
	}
	if len(args) == 1 {
		if args[0] == "reset" || args[0] == "--defaults" {
			handle, err := voiceStore()
			if err != nil {
				outWritef(streams.Stderr, "we voice-shortcuts: %v\n", err)
				return 1
			}
			for _, def := range voiceShortcutKeys {
				if err := handle.store.Set(def.key, def.def); err != nil {
					outWriteln(streams.Stderr, "we voice-shortcuts: settings write failed")
					return 1
				}
			}
			outWriteln(streams.Stdout, "Voice shortcuts: defaults restored (restart TUI to apply)")
			return 0
		}
		def, ok := voiceShortcutDefByName(args[0])
		if !ok {
			outWriteln(streams.Stderr, usage)
			return 2
		}
		outWritef(streams.Stdout, "Voice shortcut %s: %s\n", def.name, values[def.name])
		return 0
	}
	if len(args) != 2 {
		outWriteln(streams.Stderr, usage)
		return 2
	}
	def, ok := voiceShortcutDefByName(args[0])
	if !ok {
		outWriteln(streams.Stderr, usage)
		return 2
	}
	key := strings.ToLower(args[1])
	if !voiceShortcutKeyRe.MatchString(key) {
		outWriteln(streams.Stderr, "Voice shortcuts: invalid key (use ctrl+[a-z] or alt+[a-z])")
		return 2
	}
	if conflict := voiceShortcutConflict(values, def.name, key); conflict != "" {
		outWritef(streams.Stderr, "Voice shortcuts: duplicate of %s\n", conflict)
		return 2
	}
	handle, err := voiceStore()
	if err != nil {
		outWritef(streams.Stderr, "we voice-shortcuts: %v\n", err)
		return 1
	}
	if err := handle.store.Set(def.key, key); err != nil {
		outWriteln(streams.Stderr, "we voice-shortcuts: settings write failed")
		return 1
	}
	values[def.name] = key
	outWritef(streams.Stdout, "Voice shortcuts: %s (restart TUI to apply)\n", voiceShortcutSummary(values))
	return 0
}

// voiceShortcutsWizardCLI prompts for each shortcut and saves all at the end.
func voiceShortcutsWizardCLI(streams IO, args []string) int {
	if len(args) != 0 {
		outWriteln(streams.Stderr, "usage: we voice-shortcuts-wizard")
		return 2
	}
	prompt := newCLIPrompter(streams)
	values := voiceShortcutValues(voiceSettings())
	planned := map[string]string{}
	for index, def := range voiceShortcutKeys {
		for {
			line, err := prompt.Line(fmt.Sprintf("Voice shortcut %d/%d %s [%s]: ", index+1, len(voiceShortcutKeys), def.name, values[def.name]), nil)
			if err != nil {
				outWriteln(streams.Stderr, "voice-shortcuts-wizard: cancelled")
				return 1
			}
			value := strings.TrimSpace(line)
			if value == "" {
				value = values[def.name]
			}
			if strings.EqualFold(value, "cancel") || strings.EqualFold(value, "stop") {
				outWriteln(streams.Stderr, "voice-shortcuts-wizard: cancelled")
				return 1
			}
			if strings.EqualFold(value, "skip") {
				value = values[def.name]
			}
			value = strings.ToLower(value)
			if !voiceShortcutKeyRe.MatchString(value) {
				outWriteln(streams.Stderr, "Voice shortcuts: invalid key (use ctrl+[a-z] or alt+[a-z])")
				continue
			}
			prospective := map[string]string{}
			for _, other := range voiceShortcutKeys {
				if other.name == def.name {
					prospective[other.name] = value
				} else if planned[other.name] != "" {
					prospective[other.name] = planned[other.name]
				} else {
					prospective[other.name] = values[other.name]
				}
			}
			if conflict := voiceShortcutConflict(prospective, def.name, value); conflict != "" {
				outWritef(streams.Stderr, "Voice shortcuts: duplicate of %s\n", conflict)
				continue
			}
			planned[def.name] = value
			break
		}
	}
	handle, err := voiceStore()
	if err != nil {
		outWritef(streams.Stderr, "we voice-shortcuts-wizard: %v\n", err)
		return 1
	}
	for _, def := range voiceShortcutKeys {
		if err := handle.store.Set(def.key, planned[def.name]); err != nil {
			outWriteln(streams.Stderr, "we voice-shortcuts-wizard: settings write failed")
			return 1
		}
	}
	outWritef(streams.Stdout, "Voice shortcuts saved: %s (restart TUI to apply)\n", voiceShortcutSummary(planned))
	return 0
}

// EOF: "voice.go"
