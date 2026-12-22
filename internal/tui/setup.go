// File: "setup.go"

package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/pkg/i18n"
)

func (s *session) applySetupUpdatedConfig(updated config.Config) {
	s.applyConfigLive("", updated)
}

// applyConfigLive applies a newly loaded configuration to live session state.
// path limits modelRef updates to model/default-model changes so editing an
// unrelated setting does not switch the active session model.
func (s *session) applyConfigLive(path string, updated config.Config) {
	prevMouse := s.mouse
	s.cfg = updated
	s.lang = i18n.Resolve(updated.UI.Lang)
	s.setupIncomplete = config.MissingSetup(updated, updated.EffectiveAgentDir()) != nil
	if strings.TrimSpace(updated.Theme) != "" {
		if t, ok := s.lookupTheme(updated.Theme); ok {
			s.themeName = updated.Theme
			s.theme = t
		}
	}
	updateModel := path == "" || strings.HasPrefix(path, "models:")
	if updateModel {
		if ref, err := updated.DefaultModelRef(); err == nil && strings.TrimSpace(ref) != "" {
			s.modelRef = ref
		} else if strings.TrimSpace(updated.DefaultModel) != "" {
			s.modelRef = updated.DefaultModel
		}
	}
	if m, err := perm.ParseMode(updated.PermissionMode); err == nil {
		s.mode = core.PermissionMode(m)
	}
	if s.redaction != nil {
		s.applyRedactionOptions(updated)
	}
	s.scrollbarMode = normalizeScrollbarMode(updated.FullscreenScrollbar)
	s.doubleEscapeAction = normalizeDoubleEscapeAction(updated.DoubleEscapeAction)
	s.hideThinking = updated.HideThinkingBlock
	s.mouse = updated.Mouse
	if s.rawMode && s.out != nil && prevMouse != s.mouse {
		seq := "\x1b[?1006l\x1b[?1000l"
		if s.mouse {
			seq = "\x1b[?1000h\x1b[?1006h"
		}
		if _, err := fmt.Fprint(s.out, seq); err != nil {
			s.sayService("error: terminal mouse mode: " + err.Error())
		}
	}
}

func (s *session) refreshConfigFromDisk(path string) {
	cfg, err := config.LoadWorkspace("", s.opts.WorkDir, s.projectTrusted())
	if err != nil {
		loaded, lerr := (&config.Service{Dir: config.DefaultDir()}).Load()
		if lerr != nil {
			return
		}
		cfg = loaded
	}
	s.applyConfigLive(path, cfg)
}

func parseSetupBool(key, raw string) (bool, error) { return config.ParseBool(key, raw) }

func scrollLineChoices() []string { return config.ScrollLineChoices() }

func setupParseEnum(key, raw string, allowed []string) (string, error) {
	return config.ParseEnum(key, raw, allowed)
}

// applySetupKeyToConfig validates and applies one canonical configuration key.
func (s *session) applySetupKeyToConfig(c *config.Config, key, raw string) error {
	return config.ApplySetupKey(c, key, raw, s.themeNames())
}

func setupConfigValue(cfg config.Config, key string) string {
	return config.SetupConfigValue(cfg, key)
}

// ---- keybindings helpers ----

func (s *session) setupKeysDefaults() string {
	kb := LoadKeybindings("")
	if strings.TrimSpace(kb.Path) == "" {
		kb.Path = keybindingsPath()
	}
	kb.Bindings = map[string][]string{}
	for action, keys := range defaultKeybindings {
		kb.Bindings[action] = append([]string(nil), keys...)
	}
	if err := kb.Save(); err != nil {
		return "error: " + err.Error()
	}
	s.bindings = kb
	return "keybindings defaults written: " + kb.Path
}

func (s *session) ensureKeybindingsFile() (*Keybindings, bool, error) {
	kb := s.bindings
	if kb == nil {
		kb = LoadKeybindings("")
		s.bindings = kb
	}
	if strings.TrimSpace(kb.Path) == "" {
		kb.Path = keybindingsPath()
	}
	if _, err := os.Stat(kb.Path); err == nil {
		return kb, false, nil
	}
	if kb.Bindings == nil {
		kb.Bindings = map[string][]string{}
	}
	for action, keys := range defaultKeybindings {
		if _, ok := kb.Bindings[action]; !ok {
			kb.Bindings[action] = append([]string(nil), keys...)
		}
	}
	if err := kb.Save(); err != nil {
		return kb, false, err
	}
	return kb, true, nil
}

func cloneKeybindings(kb *Keybindings) *Keybindings {
	out := &Keybindings{Bindings: map[string][]string{}}
	if kb != nil {
		out.Path = kb.Path
	}
	for action, keys := range defaultKeybindings {
		out.Bindings[action] = append([]string(nil), keys...)
	}
	if kb != nil {
		for action, keys := range kb.Bindings {
			if isKnownAction(action) {
				out.Bindings[action] = append([]string(nil), keys...)
			}
		}
	}
	return out
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func keybindingsText(keys []string) string {
	if len(keys) == 0 {
		return "(disabled)"
	}
	return strings.Join(keys, ", ")
}

// isCapturableSetupKey reports whether a raw key event can be captured as a
// hotkey combination instead of editing the symbolic key list.
func isCapturableSetupKey(key string) bool {
	key = normalizeKeyName(key)
	if key == "" {
		return false
	}
	switch key {
	case "enter", "tab", "escape", "backspace", "ctrl+c", "shift+tab", "up", "down", "left", "right", "delete":
		return false
	}
	return true
}

// EOF: "setup.go"
