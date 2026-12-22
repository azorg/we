// File: "keybindings.go"

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	yaml "github.com/goccy/go-yaml"
)

// keyActions is the ordered list of configurable actions.
var keyActions = []string{
	"tui.editor.cursorUp",
	"tui.editor.cursorDown",
	"tui.editor.cursorLeft",
	"tui.editor.cursorRight",
	"tui.editor.cursorWordLeft",
	"tui.editor.cursorWordRight",
	"tui.editor.cursorLineStart",
	"tui.editor.cursorLineEnd",
	"tui.editor.deleteCharBackward",
	"tui.editor.deleteCharForward",
	"tui.editor.deleteWordBackward",
	"tui.editor.deleteWordForward",
	"tui.editor.deleteToLineStart",
	"tui.editor.deleteToLineEnd",
	"tui.editor.yank",
	"tui.editor.undo",
	"tui.editor.redo",
	"tui.input.submit",
	"tui.input.newLine",
	"tui.input.tab",
	"tui.select.up",
	"tui.select.down",
	"tui.altScreen.pageUp",
	"tui.altScreen.pageDown",
	"tui.altScreen.lineUp",
	"tui.altScreen.lineDown",
	"tui.altScreen.halfPageUp",
	"tui.altScreen.halfPageDown",
	"tui.altScreen.promptUp",
	"tui.altScreen.promptDown",
	"app.scroll.top",
	"app.scroll.bottom",
	"app.interrupt",
	"app.clear",
	"app.exit",
	"app.input.paste",
	"app.thinking.cycle",
	"app.message.followUp",
	"app.message.dequeue",
	"app.model.select",
	"app.model.cycle",
	"app.model.cycleBackward",
	"app.message.copy",
	"app.session.new",
	"app.session.tree",
	"app.session.fork",
	"app.session.resume",
	"app.editor.external",
	"app.tool.toggle",
	"app.thinking.toggle",
	"app.search",
	"app.subagent.picker",
	"app.subagent.next",
	"app.subagent.prev",
	"app.subagent.tab1",
	"app.subagent.tab2",
	"app.subagent.tab3",
	"app.subagent.tab4",
	"app.subagent.tab5",
	"app.subagent.tab6",
	"app.subagent.tab7",
	"app.subagent.tab8",
	"app.subagent.tab9",
	"app.subagent.prompt",
	"app.subagent.close",
	"app.subagent.copyPrompt",
}

var keyActionDesc = map[string]string{
	"tui.editor.cursorUp":           "move cursor up / history previous",
	"tui.editor.cursorDown":         "move cursor down / history next",
	"tui.editor.cursorLeft":         "move cursor left",
	"tui.editor.cursorRight":        "move cursor right",
	"tui.editor.cursorWordLeft":     "move cursor word left",
	"tui.editor.cursorWordRight":    "move cursor word right",
	"tui.editor.cursorLineStart":    "move to line start",
	"tui.editor.cursorLineEnd":      "move to line end",
	"tui.editor.deleteCharBackward": "delete character backward",
	"tui.editor.deleteCharForward":  "delete character forward",
	"tui.editor.deleteWordBackward": "delete word backward",
	"tui.editor.deleteWordForward":  "delete word forward",
	"tui.editor.deleteToLineStart":  "delete to line start",
	"tui.editor.deleteToLineEnd":    "delete to line end",
	"tui.editor.yank":               "yank deleted text (repeat/alt+y cycles kill ring)",
	"tui.editor.undo":               "undo editor change",
	"tui.editor.redo":               "redo editor change",
	"tui.input.submit":              "submit input",
	"tui.input.newLine":             "insert newline",
	"tui.input.tab":                 "tab / autocomplete",
	"tui.select.up":                 "history previous",
	"tui.select.down":               "history next",
	"tui.altScreen.pageUp":          "scroll transcript up",
	"tui.altScreen.pageDown":        "scroll transcript down",
	"tui.altScreen.lineUp":          "scroll transcript up by one step (scroll-lines)",
	"tui.altScreen.lineDown":        "scroll transcript down by one step (scroll-lines)",
	"tui.altScreen.halfPageUp":      "scroll transcript up half a page",
	"tui.altScreen.halfPageDown":    "scroll transcript down half a page",
	"tui.altScreen.promptUp":        "jump to previous prompt boundary (OSC 133)",
	"tui.altScreen.promptDown":      "jump to next prompt boundary (OSC 133)",
	"app.scroll.top":                "scroll transcript to top (ctrl+home)",
	"app.scroll.bottom":             "scroll transcript to bottom (ctrl+end)",
	"app.interrupt":                 "escape: clear editor / close overlay",
	"app.clear":                     "ctrl+c: clear editor, then exit",
	"app.exit":                      "ctrl+d: exit when editor empty",
	"app.input.paste":               "paste files on macOS, images, or text from clipboard",
	"app.thinking.cycle":            "cycle thinking level",
	"app.message.followUp":          "queue follow-up message (alt+enter)",
	"app.message.dequeue":           "return queued messages to editor (alt+up)",
	"app.model.select":              "open model selector (/model, ctrl+l)",
	"app.model.cycle":               "cycle scoped models forward (ctrl+p)",
	"app.model.cycleBackward":       "cycle scoped models backward (ctrl+shift+p / alt+p)",
	"app.message.copy":              "copy last assistant message (ctrl+x)",
	"app.session.new":               "start a new session (/new)",
	"app.session.tree":              "open session tree navigator (/tree)",
	"app.session.fork":              "fork current session (/fork)",
	"app.session.resume":            "open session resume picker (/resume)",
	"app.editor.external":           "edit buffer in external editor ($VISUAL/$EDITOR)",
	"app.tool.toggle":               "toggle tool output expansion (ctrl+o)",
	"app.thinking.toggle":           "toggle thinking block expansion (ctrl+t)",
	"app.search":                    "search transcript overlay (ctrl+shift+f / alt+s)",
	"app.subagent.picker":           "open subagent picker (alt+a)",
	"app.subagent.next":             "next subagent tab (alt+])",
	"app.subagent.prev":             "previous subagent tab (alt+[)",
	"app.subagent.tab1":             "switch to main tab (alt+1)",
	"app.subagent.tab2":             "switch to subagent tab 2 (alt+2)",
	"app.subagent.tab3":             "switch to subagent tab 3 (alt+3)",
	"app.subagent.tab4":             "switch to subagent tab 4 (alt+4)",
	"app.subagent.tab5":             "switch to subagent tab 5 (alt+5)",
	"app.subagent.tab6":             "switch to subagent tab 6 (alt+6)",
	"app.subagent.tab7":             "switch to subagent tab 7 (alt+7)",
	"app.subagent.tab8":             "switch to subagent tab 8 (alt+8)",
	"app.subagent.tab9":             "switch to subagent tab 9 (alt+9)",
	"app.subagent.prompt":           "toggle prompt panel (alt+down)",
	"app.subagent.close":            "close finished subagent tab(s) (alt+w)",
	"app.subagent.copyPrompt":       "copy subagent prompt (alt+c)",
}

var defaultKeybindings = map[string][]string{
	"tui.editor.cursorUp":           {"up"},
	"tui.editor.cursorDown":         {"down"},
	"tui.editor.cursorLeft":         {"left", "ctrl+b"},
	"tui.editor.cursorRight":        {"right", "ctrl+f"},
	"tui.editor.cursorWordLeft":     {"alt+left", "ctrl+left", "alt+b"},
	"tui.editor.cursorWordRight":    {"alt+right", "ctrl+right", "alt+f"},
	"tui.editor.cursorLineStart":    {"home", "ctrl+a"},
	"tui.editor.cursorLineEnd":      {"end", "ctrl+e"},
	"tui.editor.deleteCharBackward": {"backspace", "shift+backspace"},
	"tui.editor.deleteCharForward":  {"delete", "shift+delete", "ctrl+d"},
	"tui.editor.deleteWordBackward": {"ctrl+w", "alt+backspace"},
	"tui.editor.deleteWordForward":  {"alt+d", "alt+delete"},
	"tui.editor.deleteToLineStart":  {"ctrl+u"},
	"tui.editor.deleteToLineEnd":    {"ctrl+k"},
	"tui.editor.yank":               {"ctrl+y", "alt+y"},
	"tui.editor.undo":               {"ctrl+z", "ctrl+-"},
	"tui.editor.redo":               {"ctrl+shift+z"},
	"tui.input.submit":              {"enter"},
	"tui.input.newLine":             {"shift+enter", "ctrl+j", "ctrl+enter"},
	"tui.input.tab":                 {"tab"},
	"tui.select.up":                 {"up"},
	"tui.select.down":               {"down"},
	"tui.altScreen.pageUp":          {"pageup", "ctrl+pageup"},
	"tui.altScreen.pageDown":        {"pagedown", "ctrl+pagedown"},
	"tui.altScreen.lineUp":          {"ctrl+up"},
	"tui.altScreen.lineDown":        {"ctrl+down"},
	"tui.altScreen.halfPageUp":      {"shift+pageup"},
	"tui.altScreen.halfPageDown":    {"shift+pagedown"},
	"tui.altScreen.promptUp":        {"ctrl+shift+up"},
	"tui.altScreen.promptDown":      {"ctrl+shift+down"},
	"app.scroll.top":                {"ctrl+home"},
	"app.scroll.bottom":             {"ctrl+end"},
	"app.interrupt":                 {"escape"},
	"app.clear":                     {"ctrl+c"},
	"app.exit":                      {"ctrl+d"},
	"app.input.paste":               {"ctrl+v"},
	"app.thinking.cycle":            {"shift+tab"},
	"app.message.followUp":          {"alt+enter"},
	"app.message.dequeue":           {"alt+up"},
	"app.model.select":              {"ctrl+l"},
	"app.model.cycle":               {"ctrl+p"},
	"app.model.cycleBackward":       {"ctrl+shift+p", "alt+p"},
	"app.message.copy":              {"ctrl+x"},
	"app.session.new":               {},
	"app.session.tree":              {},
	"app.session.fork":              {},
	"app.session.resume":            {},
	"app.editor.external":           {"ctrl+g"},
	"app.tool.toggle":               {"ctrl+o"},
	"app.thinking.toggle":           {"ctrl+t"},
	"app.search":                    {"ctrl+shift+f", "alt+s"},
	"app.subagent.picker":           {"alt+a"},
	"app.subagent.next":             {"alt+]"},
	"app.subagent.prev":             {"alt+["},
	"app.subagent.tab1":             {"alt+1"},
	"app.subagent.tab2":             {"alt+2"},
	"app.subagent.tab3":             {"alt+3"},
	"app.subagent.tab4":             {"alt+4"},
	"app.subagent.tab5":             {"alt+5"},
	"app.subagent.tab6":             {"alt+6"},
	"app.subagent.tab7":             {"alt+7"},
	"app.subagent.tab8":             {"alt+8"},
	"app.subagent.tab9":             {"alt+9"},
	"app.subagent.prompt":           {"alt+down"},
	"app.subagent.close":            {"alt+w"},
	"app.subagent.copyPrompt":       {"alt+c"},
}

// Keybindings maps action ids to key combinations.
type Keybindings struct {
	Bindings map[string][]string
	Path     string
}

func keybindingsPath() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return filepath.Join(dir, "keybindings.yaml")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".we", "keybindings.yaml")
	}
	return filepath.Join(".we", "keybindings.yaml")
}

// KeybindingsPathForDir returns the effective keybindings file path in dir.
func KeybindingsPathForDir(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return keybindingsPath()
	}
	return filepath.Join(dir, "keybindings.yaml")
}

// LoadKeybindings loads keybindings.yaml (JSON keybindings.json accepted as the
// second format) merged over defaults.
func LoadKeybindings(path string) *Keybindings {
	kb := &Keybindings{Bindings: DefaultKeybindings(), Path: path}
	if path == "" {
		path = keybindingsPath()
		kb.Path = path
	}
	// Prefer YAML, fall back to legacy JSON.
	actual := path
	if _, err := os.Stat(actual); err != nil {
		if strings.HasSuffix(strings.ToLower(actual), ".yaml") {
			alt := strings.TrimSuffix(actual, ".yaml") + ".json"
			if _, err := os.Stat(alt); err == nil {
				actual = alt
				kb.Path = actual
			}
		}
	}
	data, err := os.ReadFile(actual)
	if err != nil {
		return kb
	}
	raw := map[string]any{}
	if strings.HasSuffix(strings.ToLower(actual), ".json") {
		if err := json.Unmarshal(data, &raw); err != nil {
			return kb
		}
	} else {
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return kb
		}
	}
	for action, v := range raw {
		if !isKnownAction(action) {
			continue
		}
		keys := parseKeyValue(v)
		kb.Bindings[action] = keys
	}
	return kb
}

// NormalizeKeyName canonicalizes a key combo: lowercase, aliases (esc/return)
// and modifier order (ctrl, alt, shift, super). This lets users write
// shift+ctrl+p or ctrl+shift+p interchangeably.
func NormalizeKeyName(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return ""
	}
	parts := strings.Split(key, "+")
	mods := map[string]bool{}
	var main string
	for i, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if i == len(parts)-1 {
			main = p
			continue
		}
		switch p {
		case "control":
			mods["ctrl"] = true
		case "meta", "option":
			mods["alt"] = true
		case "cmd", "command":
			mods["super"] = true
		default:
			mods[p] = true
		}
	}
	switch main {
	case "esc":
		main = "escape"
	case "return":
		main = "enter"
	}
	order := []string{"ctrl", "alt", "shift", "super"}
	out := make([]string, 0, len(mods)+1)
	for _, m := range order {
		if mods[m] {
			out = append(out, m)
			delete(mods, m)
		}
	}
	if len(mods) > 0 {
		rest := make([]string, 0, len(mods))
		for m := range mods {
			rest = append(rest, m)
		}
		sort.Strings(rest)
		out = append(out, rest...)
	}
	if main != "" {
		out = append(out, main)
	}
	return strings.Join(out, "+")
}

func normalizeKeyName(key string) string {
	return NormalizeKeyName(key)
}

func parseKeyValue(v any) []string {
	switch val := v.(type) {
	case string:
		if strings.TrimSpace(val) == "" {
			return nil
		}
		var out []string
		for _, p := range strings.Split(val, ",") {
			if norm := normalizeKeyName(p); norm != "" {
				out = append(out, norm)
			}
		}
		return out
	case []any:
		var out []string
		for _, item := range val {
			if s, ok := item.(string); ok {
				if norm := normalizeKeyName(s); norm != "" {
					out = append(out, norm)
				}
			}
		}
		return out
	case []string:
		return val
	default:
		return nil
	}
}

func isKnownAction(action string) bool {
	_, ok := keyActionDesc[action]
	return ok
}

// Save writes bindings to the configured path (YAML by default; JSON if path
// ends with .json), creating parent directories with 0700/0600 permissions.
func (kb *Keybindings) Save() error {
	if kb == nil {
		return nil
	}
	path := kb.Path
	if path == "" {
		path = keybindingsPath()
		kb.Path = path
	}
	if err := os.MkdirAll(filepath.Dir(path), ConfigDirPerm); err != nil {
		return err
	}
	out := map[string]any{}
	for _, action := range keyActions {
		keys := kb.Bindings[action]
		if len(keys) == 1 {
			out[action] = keys[0]
		} else if len(keys) == 0 {
			out[action] = []string{}
		} else {
			out[action] = keys
		}
	}
	var data []byte
	var err error
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		data, err = json.MarshalIndent(out, "", "  ")
		if err == nil {
			data = append(data, '\n')
		}
	} else {
		data, err = yaml.Marshal(out)
		if err == nil {
			var b strings.Builder
			b.WriteString("# we keybindings (action ids; empty list disables)\n")
			b.Write(data)
			data = []byte(b.String())
		}
	}
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, ConfigFilePerm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Action returns the action bound to a normalized key name, or "".
func (kb *Keybindings) Action(key string) string {
	key = normalizeKeyName(key)
	if kb == nil {
		return ""
	}
	// Later actions win only if the user assigned duplicates explicitly; the
	// order matches the settings screen listing.
	for _, action := range keyActions {
		for _, bound := range kb.Bindings[action] {
			if strings.ToLower(bound) == key {
				return action
			}
		}
	}
	return ""
}

// Set replaces the key list for an action and saves the file.
func (kb *Keybindings) Set(action string, keys []string) error {
	if !isKnownAction(action) {
		return fmt.Errorf("unknown keybinding action %q", action)
	}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if norm := normalizeKeyName(k); norm != "" {
			out = append(out, norm)
		}
	}
	kb.Bindings[action] = out
	return kb.Save()
}

// KeysText returns the display form of an action's keys.
func (kb *Keybindings) KeysText(action string) string {
	keys := kb.Bindings[action]
	if len(keys) == 0 {
		return "(disabled)"
	}
	return strings.Join(keys, ", ")
}

func (kb *Keybindings) keysText(action string) string {
	return kb.KeysText(action)
}

func sortedKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// KeyActions returns the ordered configurable keybinding actions.
func KeyActions() []string {
	return append([]string(nil), keyActions...)
}

// KeyActionDesc returns the human description of a keybinding action.
func KeyActionDesc(action string) string {
	return keyActionDesc[action]
}

// KeyActionDescriptions returns a copy of the action description map.
func KeyActionDescriptions() map[string]string {
	out := make(map[string]string, len(keyActionDesc))
	for action, desc := range keyActionDesc {
		out[action] = desc
	}
	return out
}

// IsKeyAction reports whether action is a known configurable action id.
func IsKeyAction(action string) bool {
	return isKnownAction(action)
}

// DefaultKeybindings returns a copy of the built-in default key bindings for
// the current platform.
func DefaultKeybindings() map[string][]string {
	return defaultKeybindingsFor(runtime.GOOS, os.Getenv, readProcVersion)
}

// defaultKeybindingsFor returns the built-in defaults for the given platform
// and environment: Windows and WSL also paste with alt+v (pi
// useWindowsKeybindings()).
func defaultKeybindingsFor(goos string, getenv func(string) string, procVersion func() ([]byte, error)) map[string][]string {
	out := make(map[string][]string, len(defaultKeybindings))
	for action, keys := range defaultKeybindings {
		out[action] = append([]string(nil), keys...)
	}
	if UseWindowsKeybindings(goos, getenv, procVersion) {
		out["app.input.paste"] = []string{"ctrl+v", "alt+v"}
	}
	return out
}

// ParseKeybindingList parses and normalizes a keybinding list for an action.
func ParseKeybindingList(action, raw string) ([]string, error) {
	if !isKnownAction(action) {
		return nil, fmt.Errorf("unknown keybinding action %q", action)
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty key list (use default, disable, or keys like ctrl+l, alt+x)")
	}
	switch strings.ToLower(raw) {
	case "default", "defaults":
		return append([]string(nil), DefaultKeybindings()[action]...), nil
	case "disable", "disabled", "-", "none":
		return nil, nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		norm := normalizeKeyName(p)
		if err := ValidateKeybindingCombo(norm); err != nil {
			return nil, fmt.Errorf("invalid key %q: %v", p, err)
		}
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty key list (use default, disable, or keys like ctrl+l, alt+x)")
	}
	return out, nil
}

// ValidateKeybindingCombo validates a normalized key combination.
func ValidateKeybindingCombo(norm string) error {
	if strings.TrimSpace(norm) == "" {
		return errors.New("empty key")
	}
	parts := strings.Split(norm, "+")
	main := parts[len(parts)-1]
	for _, mod := range parts[:len(parts)-1] {
		switch mod {
		case "ctrl", "alt", "shift", "super":
		default:
			return fmt.Errorf("unknown modifier %q", mod)
		}
	}
	if main == "" {
		return errors.New("missing key")
	}
	if isKnownKeyMain(main) {
		return nil
	}
	return fmt.Errorf("unknown key %q", main)
}

func isKnownKeyMain(main string) bool {
	switch main {
	case "up", "down", "left", "right", "home", "end", "pageup", "pagedown",
		"backspace", "delete", "insert", "enter", "tab", "escape", "space":
		return true
	}
	if len([]rune(main)) == 1 {
		return true
	}
	if strings.HasPrefix(main, "f") {
		if n, err := strconv.Atoi(strings.TrimPrefix(main, "f")); err == nil && n >= 1 && n <= 24 {
			return true
		}
	}
	return false
}

// KeybindingsPath returns the effective keybindings file path.
func KeybindingsPath() string {
	return keybindingsPath()
}

// EOF: "keybindings.go"
