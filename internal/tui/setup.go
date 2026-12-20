// File: "setup.go"

package tui

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/pkg/i18n"
)

type setupParamDef = config.SetupParamDef
type setupAreaDef = config.SetupAreaDef
type setupStep = config.SetupStep

var setupAreaDefs = config.AreaDefs()

func lookupSetupArea(name string) (setupAreaDef, bool) { return config.LookupArea(name) }

func setupAreaNames() []string { return config.AreaNames() }

func setupPromptChoices() []string { return config.AreaPromptChoices() }

func setupAreaOverview() string { return config.AreaOverview() }

func setupAreaCompletions() []completionItem {
	out := make([]completionItem, 0, len(setupAreaDefs)+len(setupActionNames))
	for _, area := range setupAreaDefs {
		desc := area.Desc
		if len(area.Aliases) > 0 {
			desc += " (alias: " + strings.Join(area.Aliases, ",") + ")"
		}
		out = append(out, commandItem(area.Name, desc))
	}
	out = append(out,
		commandItem("show", "show effective configuration (YAML)"),
		commandItem("reload", "reload configuration from disk"),
		commandItem("cancel", "cancel setup"),
	)
	return out
}

func setupSuggestionSuffix(input string) string { return config.AreaSuggestionSuffix(input) }

func setupParamMatches(param setupParamDef, raw string) bool { return config.ParamMatches(param, raw) }

func lookupSetupParam(area setupAreaDef, raw string) (setupParamDef, bool) {
	return config.LookupParam(area, raw)
}

func setupParamNames(area setupAreaDef) string { return config.ParamNames(area) }

func (s *session) setupState() config.SetupState {
	models := make([]string, 0)
	for _, m := range s.filteredModels() {
		models = append(models, m.Ref)
	}
	return config.SetupState{
		Config:         s.cfg,
		PermissionMode: string(s.mode),
		Theme:          s.themeName,
		DefaultModel:   s.modelRef,
		Themes:         s.themeNames(),
		Models:         models,
	}
}

var setupActionNames = []string{"show", "reload", "cancel"}

// setupActive reports whether /config owns the input line (area prompt or wizard).
func (s *session) setupActive() bool {
	return s.setupAreaPrompt || s.setupWizardActive()
}

func (s *session) setupWizardActive() bool {
	return s.setupArea != "" && s.setupStep >= 0 && s.setupStep < len(s.setupSteps)
}

func (s *session) resetSetupTabs() {
	s.wizardTabMatches = nil
	s.wizardTabIdx = 0
	s.wizardTabLast = ""
}

func (s *session) cancelSetup() {
	s.setupAreaPrompt = false
	s.setupArea = ""
	s.setupSteps = nil
	s.setupStep = 0
	s.setupData = nil
	s.resetSetupTabs()
}

// startSetup implements the /config [<area> [<param>] [<value>]] command.
func (s *session) startSetup(args []string) string {
	s.menu = false
	s.menuStage = ""
	s.cancelSetup()
	if len(args) == 0 {
		s.setupAreaPrompt = true
		return setupAreaOverview()
	}
	name := strings.ToLower(strings.TrimSpace(args[0]))
	switch name {
	case "show":
		return s.setupShowConfig()
	case "reload":
		return s.reloadConfig()
	case "cancel":
		return "config cancelled"
	}
	area, ok := lookupSetupArea(name)
	if !ok {
		return fmt.Sprintf("error: unknown config area %q%s\navailable: %s",
			args[0], setupSuggestionSuffix(args[0]), strings.Join(setupAreaNames(), ", "))
	}
	if area.Special == "provider" {
		if len(args) > 1 {
			return "error: usage: /config provider"
		}
		return s.startWizard()
	}
	if area.Special == "keys" {
		return s.startSetupKeys(args[1:])
	}
	if len(args) == 1 {
		return s.openSetupArea(area)
	}
	if len(area.Params) == 1 {
		param := area.Params[0]
		valueStart := 1
		if len(args) >= 3 && setupParamMatches(param, args[1]) {
			valueStart = 2
		}
		return s.applySetupDirect(area, param, strings.Join(args[valueStart:], " "))
	}
	if area.Name == "redaction" && len(args) == 2 {
		if v := strings.ToLower(strings.TrimSpace(args[1])); v == "on" || v == "off" {
			param, _ := lookupSetupParam(area, "disable")
			disable := "false"
			if v == "off" {
				disable = "true"
			}
			return s.applySetupDirect(area, param, disable)
		}
	}
	param, ok := lookupSetupParam(area, args[1])
	if !ok {
		return fmt.Sprintf("error: unknown parameter %q for area %s (available: %s)",
			args[1], area.Name, setupParamNames(area))
	}
	if len(args) < 3 {
		return fmt.Sprintf("error: missing value for %s.%s; usage: /config %s %s <value>",
			area.Name, param.Name, area.Name, param.Name)
	}
	return s.applySetupDirect(area, param, strings.Join(args[2:], " "))
}

func (s *session) setupShowConfig() string {
	cfg, err := config.LoadWorkspace("", s.opts.WorkDir, s.projectTrusted())
	if err != nil {
		return "error: " + err.Error()
	}
	data, err := config.Render(cfg, "yaml", false)
	if err != nil {
		return "error: " + err.Error()
	}
	return string(data)
}

func (s *session) setupChoicesFor(param setupParamDef) []string {
	return config.SetupChoices(param, s.setupState())
}

func (s *session) setupCurrentValue(key string) string {
	return config.SetupCurrentValue(key, s.setupState())
}

func (s *session) openSetupArea(area setupAreaDef) string {
	s.cancelSetup()
	s.setupArea = area.Name
	s.setupData = map[string]string{}
	s.setupSteps = config.PrepareSetupArea(area, s.setupState())
	s.setupStep = 0
	s.resetSetupTabs()
	return ""
}

func (s *session) setupStepPrompt(step setupStep) string {
	return config.SetupStepPrompt(step)
}

func (s *session) setupStepEcho(step setupStep, val string) string {
	return config.SetupStepEcho(step, val)
}

// handleSetupInput processes one line while the /config area prompt or wizard is active.
func (s *session) handleSetupInput(line string) string {
	line = strings.TrimSpace(line)
	if s.setupAreaPrompt {
		if line == "" {
			return setupAreaOverview()
		}
		switch strings.ToLower(line) {
		case "cancel", "/cancel":
			s.cancelSetup()
			return "config cancelled"
		case "show":
			return s.setupShowConfig()
		case "reload":
			return s.reloadConfig()
		}
		area, ok := lookupSetupArea(line)
		if !ok {
			return fmt.Sprintf("error: unknown config area %q%s\navailable: %s",
				line, setupSuggestionSuffix(line), strings.Join(setupAreaNames(), ", "))
		}
		return s.openSetupArea(area)
	}
	if !s.setupWizardActive() {
		return ""
	}
	if strings.EqualFold(line, "cancel") || line == "/cancel" {
		s.cancelSetup()
		return "config cancelled"
	}
	step := s.setupSteps[s.setupStep]
	val := line
	if val == "" {
		val = step.Def
	}
	normalized, display, err := s.normalizeSetupStepValue(step, val)
	if err != nil {
		return "error: " + err.Error()
	}
	return s.answerSetupStep(normalized, display)
}

// answerSetupStep stores the normalized answer and advances or applies the
// active /config wizard.
func (s *session) answerSetupStep(normalized, display string) string {
	step := s.setupSteps[s.setupStep]
	echo := ""
	if s.rawMode {
		echo = s.setupStepEcho(step, display)
	}
	s.setupData[step.Key] = normalized
	s.resetSetupTabs()
	if s.setupStep+1 < len(s.setupSteps) {
		s.setupStep++
		return echo
	}
	out := s.applySetupWizard()
	if strings.HasPrefix(out, "error: ") {
		delete(s.setupData, step.Key)
		if echo != "" {
			return echo + "\n" + out
		}
		return out
	}
	if echo != "" {
		return echo + "\n" + out
	}
	return out
}

func (s *session) normalizeSetupStepValue(step setupStep, val string) (string, string, error) {
	if step.Kind == "keylist" {
		if strings.TrimSpace(val) == "" {
			return "", "(disabled)", nil
		}
		keys, err := parseSetupKeyList(step.Key, val)
		if err != nil {
			return "", "", err
		}
		normalized := strings.Join(keys, ", ")
		display := normalized
		if display == "" {
			display = "(disabled)"
		}
		return normalized, display, nil
	}
	normalized, err := s.normalizeSetupValue(step.Key, val)
	if err != nil {
		return "", "", err
	}
	display := normalized
	if display == "" {
		display = "(empty)"
	}
	return normalized, display, nil
}

func (s *session) normalizeSetupValue(key, raw string) (string, error) {
	return config.NormalizeSetupValue(key, raw, s.setupState())
}

func (s *session) applySetupDirect(area setupAreaDef, param setupParamDef, raw string) string {
	_ = area
	normalized, err := s.normalizeSetupValue(param.Key, raw)
	if err != nil {
		return "error: " + err.Error()
	}
	svc := &config.Service{Dir: config.DefaultDir()}
	state := s.setupState()
	updated, err := svc.Update(func(c *config.Config) error {
		return config.ApplySetupKey(c, param.Key, normalized, state.Themes)
	})
	if err != nil {
		return "error: " + err.Error()
	}
	s.applySetupUpdatedConfig(updated)
	value := config.SetupConfigValue(updated, param.Key)
	out := fmt.Sprintf("applied: %s=%s", param.Key, value)
	if param.Key == "tui-mode" || param.Key == "session-dir" {
		out += " (next start)"
	}
	if param.Key == "redaction.disable" && updated.Redaction.Disable {
		out = "warning: redaction disabled; sensitive data may be sent to the LLM provider\n" + out
	}
	return out
}

func (s *session) applySetupWizard() string {
	if s.setupArea == "keys" {
		return s.applySetupKeysWizard()
	}
	svc := &config.Service{Dir: config.DefaultDir()}
	steps := append([]setupStep(nil), s.setupSteps...)
	state := s.setupState()
	updated, err := svc.Update(func(c *config.Config) error {
		for _, step := range steps {
			if err := config.ApplySetupKey(c, step.Key, s.setupData[step.Key], state.Themes); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "error: " + err.Error()
	}
	s.applySetupUpdatedConfig(updated)
	var lines []string
	if len(steps) == 1 {
		step := steps[0]
		lines = append(lines, fmt.Sprintf("applied: %s=%s", step.Key, config.SetupConfigValue(updated, step.Key)))
		if step.Key == "tui-mode" || step.Key == "session-dir" {
			lines[0] += " (next start)"
		}
	} else {
		lines = append(lines, "applied: "+s.setupArea)
		for _, step := range steps {
			lines = append(lines, fmt.Sprintf("  %s=%s", step.Key, config.SetupConfigValue(updated, step.Key)))
		}
	}
	if updated.Redaction.Disable {
		lines = append([]string{"warning: redaction disabled; sensitive data may be sent to the LLM provider"}, lines...)
	}
	s.cancelSetup()
	return strings.Join(lines, "\n")
}

func (s *session) applySetupUpdatedConfig(updated config.Config) {
	prevMouse := s.mouse
	s.cfg = updated
	s.lang = i18n.Resolve(updated.UI.Lang)
	s.setupIncomplete = config.MissingSetup(updated, config.DefaultDir()) != nil
	if strings.TrimSpace(updated.Theme) != "" {
		if t, ok := s.lookupTheme(updated.Theme); ok {
			s.themeName = updated.Theme
			s.theme = t
		}
	}
	if ref, err := updated.DefaultModelRef(); err == nil && strings.TrimSpace(ref) != "" {
		s.modelRef = ref
	} else if strings.TrimSpace(updated.DefaultModel) != "" {
		s.modelRef = updated.DefaultModel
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

func (s *session) completeSetupArgs(prior []string, prefix string) []completionItem {
	if len(prior) == 0 {
		return setupAreaCompletions()
	}
	area, ok := lookupSetupArea(prior[0])
	if !ok {
		return nil
	}
	if area.Special == "keys" {
		if len(prior) == 1 {
			out := []completionItem{commandItem("--defaults", "write built-in defaults without wizard")}
			for _, action := range keyActions {
				out = append(out, commandItem(action, keyActionDesc[action]))
			}
			return out
		}
		if len(prior) == 2 && isKnownAction(prior[1]) {
			return []completionItem{
				commandItem("default", "reset action to built-in default"),
				commandItem("disable", "disable action"),
			}
		}
		return nil
	}
	if area.Special == "provider" {
		return nil
	}
	if len(area.Params) == 1 {
		param := area.Params[0]
		if len(prior) == 1 {
			return setupChoiceItems(s.setupChoicesFor(param))
		}
		return nil
	}
	if len(prior) == 1 {
		out := make([]completionItem, 0, len(area.Params))
		for _, param := range area.Params {
			out = append(out, commandItem(param.Name, param.Label))
		}
		return out
	}
	param, ok := lookupSetupParam(area, prior[1])
	if !ok {
		return nil
	}
	if len(prior) == 2 {
		return setupChoiceItems(s.setupChoicesFor(param))
	}
	return nil
}

func setupChoiceItems(choices []string) []completionItem {
	out := make([]completionItem, 0, len(choices))
	for _, c := range choices {
		out = append(out, commandItem(c, "value"))
	}
	return out
}

// ---- keybindings area ----

func (s *session) startSetupKeys(args []string) string {
	if len(args) == 1 && strings.EqualFold(args[0], "--defaults") {
		return s.setupKeysDefaults()
	}
	if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		return "error: usage: /config keys [--defaults|<action> <keys|default|disable>]"
	}
	if len(args) == 0 {
		return s.openSetupKeys()
	}
	if len(args) < 2 {
		return "error: missing keys for action; usage: /config keys <action> <keys|default|disable>"
	}
	return s.applySetupKeysDirect(args[0], strings.Join(args[1:], " "))
}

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

func (s *session) openSetupKeys() string {
	kb, created, err := s.ensureKeybindingsFile()
	if err != nil {
		return "error: " + err.Error()
	}
	s.cancelSetup()
	s.menu = false
	s.menuStage = ""
	s.setupArea = "keys"
	s.setupData = map[string]string{}
	for _, action := range keyActions {
		keys := kb.Bindings[action]
		def := strings.Join(keys, ", ")
		label := fmt.Sprintf("%s (%s; type keys, press combo to capture, default, disable)", action, keyActionDesc[action])
		s.setupSteps = append(s.setupSteps, setupStep{
			Area:    "keys",
			Key:     action,
			Param:   action,
			Label:   label,
			Def:     def,
			Choices: []string{"default", "disable"},
			Kind:    "keylist",
		})
	}
	s.setupStep = 0
	s.resetSetupTabs()
	overview := s.hotkeysText()
	if created {
		return "keybindings created: " + kb.Path + "\n\n" + overview
	}
	return overview
}

func (s *session) applySetupKeysDirect(action, raw string) string {
	action = strings.TrimSpace(action)
	if !isKnownAction(action) {
		return fmt.Sprintf("error: unknown keybinding action %q (use /hotkeys to list actions)", action)
	}
	kb := s.bindings
	if kb == nil {
		kb = LoadKeybindings("")
	}
	keys, err := parseSetupKeyList(action, raw)
	if err != nil {
		return "error: " + err.Error()
	}
	clone := cloneKeybindings(kb)
	clone.Bindings[action] = keys
	if strings.TrimSpace(clone.Path) == "" {
		clone.Path = keybindingsPath()
	}
	if err := clone.Save(); err != nil {
		return "error: " + err.Error()
	}
	s.bindings = clone
	return "applied: keybindings " + action + "=" + keybindingsText(keys)
}

func (s *session) applySetupKeysWizard() string {
	if s.bindings == nil {
		s.bindings = LoadKeybindings("")
	}
	clone := cloneKeybindings(s.bindings)
	if strings.TrimSpace(clone.Path) == "" {
		clone.Path = keybindingsPath()
	}
	changed := 0
	for _, step := range s.setupSteps {
		action := step.Key
		want := []string(nil)
		stored := strings.TrimSpace(s.setupData[action])
		if stored != "" {
			for _, part := range strings.Split(stored, ",") {
				if norm := normalizeKeyName(part); norm != "" {
					want = append(want, norm)
				}
			}
		}
		if !equalStringSlices(clone.Bindings[action], want) {
			clone.Bindings[action] = want
			changed++
		}
	}
	if changed == 0 {
		s.cancelSetup()
		return "applied: keybindings unchanged"
	}
	if err := clone.Save(); err != nil {
		return "error: " + err.Error()
	}
	s.bindings = clone
	s.cancelSetup()
	return fmt.Sprintf("applied: keybindings changed=%d path=%s", changed, clone.Path)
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

func parseSetupKeyList(action, raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty key list (use default, disable, or keys like ctrl+l, alt+x)")
	}
	switch strings.ToLower(raw) {
	case "default", "defaults":
		return append([]string(nil), defaultKeybindings[action]...), nil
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
		if err := validateSetupKeyCombo(norm); err != nil {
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

func validateSetupKeyCombo(norm string) error {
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
	if isKnownSetupMainKey(main) {
		return nil
	}
	return fmt.Errorf("unknown key %q", main)
}

func isKnownSetupMainKey(main string) bool {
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

// isCapturableSetupKey reports whether a raw key event can be captured as a
// hotkey combination instead of editing the symbolic key list.
func isCapturableSetupKey(key string) bool {
	key = normalizeKeyName(key)
	if key == "" {
		return false
	}
	switch key {
	case "enter", "tab", "escape", "backspace", "ctrl+c":
		return false
	}
	return true
}

// captureSetupKey captures a pressed key combination for the current hotkey
// wizard step. It is active only while the editor buffer is empty so that
// symbolic names like "ctrl+l, alt+x" can still be typed normally.
func (s *session) captureSetupKey(key string) bool {
	if !s.setupWizardActive() || len(s.editBuffer) > 0 {
		return false
	}
	step := s.setupSteps[s.setupStep]
	if step.Kind != "keylist" || !isCapturableSetupKey(key) {
		return false
	}
	norm := normalizeKeyName(key)
	if err := validateSetupKeyCombo(norm); err != nil {
		s.sayService("error: " + err.Error())
		return true
	}
	if out := s.answerSetupStep(norm, norm); out != "" {
		s.sayService(out)
	}
	return true
}

// EOF: "setup.go"
