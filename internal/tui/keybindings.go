// File: "keybindings.go"

package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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
	"app.scroll.top",
	"app.scroll.bottom",
	"app.interrupt",
	"app.clear",
	"app.exit",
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
	"app.model.save",
	"app.search",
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
	"app.scroll.top":                "scroll transcript to top (ctrl+home)",
	"app.scroll.bottom":             "scroll transcript to bottom (ctrl+end)",
	"app.interrupt":                 "escape: clear editor / close overlay",
	"app.clear":                     "ctrl+c: clear editor, then exit",
	"app.exit":                      "ctrl+d: exit when editor empty",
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
	"app.model.save":                "save current model/thinking as default (ctrl+s)",
	"app.search":                    "search transcript overlay (ctrl+shift+f / alt+s)",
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
	"tui.input.newLine":             {"shift+enter", "ctrl+j"},
	"tui.input.tab":                 {"tab"},
	"tui.select.up":                 {"up"},
	"tui.select.down":               {"down"},
	"tui.altScreen.pageUp":          {"pageup", "ctrl+pageup"},
	"tui.altScreen.pageDown":        {"pagedown", "ctrl+pagedown"},
	"tui.altScreen.lineUp":          {"ctrl+up"},
	"tui.altScreen.lineDown":        {"ctrl+down"},
	"app.scroll.top":                {"ctrl+home"},
	"app.scroll.bottom":             {"ctrl+end"},
	"app.interrupt":                 {"escape"},
	"app.clear":                     {"ctrl+c"},
	"app.exit":                      {"ctrl+d"},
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
	"app.model.save":                {"ctrl+s"},
	"app.search":                    {"ctrl+shift+f", "alt+s"},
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

// LoadKeybindings loads keybindings.yaml (JSON keybindings.json accepted as the
// second format) merged over defaults.
func LoadKeybindings(path string) *Keybindings {
	kb := &Keybindings{Bindings: map[string][]string{}, Path: path}
	for action, keys := range defaultKeybindings {
		kb.Bindings[action] = append([]string(nil), keys...)
	}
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

// normalizeKeyName canonicalizes a key combo: lowercase, aliases (esc/return)
// and modifier order (ctrl, alt, shift, super). This lets users write
// shift+ctrl+p or ctrl+shift+p interchangeably.
func normalizeKeyName(key string) string {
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
	if err := os.MkdirAll(filepath.Dir(path), configDirPerm); err != nil {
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
	if err := os.WriteFile(tmp, data, configFilePerm); err != nil {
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

func (kb *Keybindings) keysText(action string) string {
	keys := kb.Bindings[action]
	if len(keys) == 0 {
		return "(disabled)"
	}
	return strings.Join(keys, ", ")
}

func (s *session) keybindingsMenuText() string {
	var b strings.Builder
	b.WriteString("Keybindings (edit action -> keys):\n")
	for i, action := range keyActions {
		fmt.Fprintf(&b, "  %2d  %-34s %-34s %s\n", i+1, action, s.bindings.keysText(action), keyActionDesc[action])
	}
	b.WriteString("Type a number to edit, `defaults` to reset all, 0 to go back:\n")
	return b.String()
}

func (s *session) handleKeybindingsMenu(line string) string {
	line = strings.TrimSpace(line)
	if s.menuStage == "keyedit" {
		action := s.pendingKeyAction
		s.menuStage = ""
		s.pendingKeyAction = ""
		if strings.EqualFold(line, "default") || strings.EqualFold(line, "defaults") || line == "" {
			keys := append([]string(nil), defaultKeybindings[action]...)
			if err := s.bindings.Set(action, keys); err != nil {
				return "error: " + err.Error()
			}
			return "applied: " + action + " = " + s.bindings.keysText(action)
		}
		if strings.EqualFold(line, "disable") || line == "-" {
			if err := s.bindings.Set(action, nil); err != nil {
				return "error: " + err.Error()
			}
			return "applied: " + action + " = (disabled)"
		}
		var keys []string
		for _, p := range strings.Split(line, ",") {
			if norm := normalizeKeyName(p); norm != "" {
				keys = append(keys, norm)
			}
		}
		if len(keys) == 0 {
			return "error: empty key list (use `default`, `disable` or keys like ctrl+l, alt+x)"
		}
		if err := s.bindings.Set(action, keys); err != nil {
			return "error: " + err.Error()
		}
		return "applied: " + action + " = " + s.bindings.keysText(action)
	}
	if s.menuStage == "keyaction" {
		s.menuStage = ""
		if strings.EqualFold(line, "defaults") || strings.EqualFold(line, "reset") {
			s.bindings = LoadKeybindings("")
			s.bindings.Bindings = map[string][]string{}
			for a, k := range defaultKeybindings {
				s.bindings.Bindings[a] = append([]string(nil), k...)
			}
			if err := s.bindings.Save(); err != nil {
				return "error: " + err.Error()
			}
			return "keybindings reset to defaults"
		}
		idx := 0
		if _, err := fmt.Sscanf(line, "%d", &idx); err != nil || idx < 1 || idx > len(keyActions) {
			return "error: choose action number 1-" + fmt.Sprint(len(keyActions))
		}
		action := keyActions[idx-1]
		s.pendingKeyAction = action
		s.menuStage = "keyedit"
		return fmt.Sprintf("edit %s [%s]; enter keys (comma-separated e.g. ctrl+l, alt+x), `default`, `disable`, or empty to cancel:", action, s.bindings.keysText(action))
	}
	if strings.EqualFold(line, "defaults") || strings.EqualFold(line, "reset") {
		s.menuStage = "keyaction"
		return "reset all keybindings to defaults? type `defaults` to confirm, 0 to cancel:"
	}
	if line == "0" || line == "q" {
		s.menu = false
		s.menuStage = ""
		return ""
	}
	if _, err := fmt.Sscanf(line, "%d", new(int)); err != nil {
		return "error: choose action number or 0"
	}
	s.menuStage = "keyaction"
	return s.handleKeybindingsMenu(line)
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

// IsKeyAction reports whether action is a known configurable action id.
func IsKeyAction(action string) bool {
	return isKnownAction(action)
}

// DefaultKeybindings returns a copy of the built-in default key bindings.
func DefaultKeybindings() map[string][]string {
	out := make(map[string][]string, len(defaultKeybindings))
	for action, keys := range defaultKeybindings {
		out[action] = append([]string(nil), keys...)
	}
	return out
}

// ParseKeybindingList parses and normalizes a keybinding list for an action.
func ParseKeybindingList(action, raw string) ([]string, error) {
	return parseSetupKeyList(action, raw)
}

// KeybindingsPath returns the effective keybindings file path.
func KeybindingsPath() string {
	return keybindingsPath()
}

// EOF: "keybindings.go"
