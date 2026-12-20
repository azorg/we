// File: "setup.go"

package tui

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/pkg/i18n"
)

// setupParamDef describes one configurable parameter of a /config area.
type setupParamDef struct {
	Name    string
	Key     string
	Label   string
	Choices []string
	Kind    string
}

// setupAreaDef groups configurable parameters under a /config area.
type setupAreaDef struct {
	Name    string
	Aliases []string
	Desc    string
	Params  []setupParamDef
	Special string
}

// setupStep is one prompt of an interactive /config area wizard.
type setupStep struct {
	Area    string
	Key     string
	Param   string
	Label   string
	Def     string
	Choices []string
	Kind    string
}

var setupAreaDefs = []setupAreaDef{
	{
		Name: "lang", Desc: "interface language",
		Params: []setupParamDef{{Name: "lang", Key: "ui.lang", Label: "Language", Choices: []string{"auto", "ru", "en"}, Kind: "enum"}},
	},
	{
		Name: "mode", Desc: "permission mode",
		Params: []setupParamDef{{Name: "mode", Key: "permission-mode", Label: "Permission mode", Choices: []string{"chat", "ask", "read-all", "accept-edits", "full-access", "all"}, Kind: "mode"}},
	},
	{
		Name: "model", Desc: "default model selector/reference",
		Params: []setupParamDef{{Name: "model", Key: "default-model", Label: "Default model", Kind: "model"}},
	},
	{
		Name: "theme", Desc: "color theme",
		Params: []setupParamDef{{Name: "theme", Key: "theme", Label: "Theme", Kind: "theme"}},
	},
	{
		Name: "redaction", Aliases: []string{"redact"}, Desc: "sensitive data masking",
		Params: []setupParamDef{
			{Name: "disable", Key: "redaction.disable", Label: "Disable redaction", Choices: []string{"true", "false"}, Kind: "bool"},
			{Name: "entities", Key: "redaction.entities", Label: "Redaction entities (comma-separated, none to clear)", Kind: "list"},
			{Name: "allowlist", Key: "redaction.allowlist", Label: "Redaction allowlist (comma-separated, none to clear)", Kind: "list"},
			{Name: "tags", Key: "redaction.tags", Label: "Redaction tags (literal:TAG, comma-separated, none to clear)", Kind: "tags"},
		},
	},
	{
		Name: "keys", Aliases: []string{"keybindings"}, Desc: "TUI hotkeys (all actions)",
		Special: "keys",
	},
	{
		Name: "mouse", Desc: "mouse capture",
		Params: []setupParamDef{{Name: "mouse", Key: "mouse", Label: "Mouse capture", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
	{
		Name: "provider", Desc: "provider/model setup wizard",
		Special: "provider",
	},
	{
		Name: "scrollbar", Desc: "transcript scrollbar mode",
		Params: []setupParamDef{{Name: "scrollbar", Key: "fullscreen-scrollbar", Label: "Scrollbar mode", Choices: []string{"auto", "always", "hidden"}, Kind: "enum"}},
	},
	{
		Name: "double-escape", Desc: "double Escape action",
		Params: []setupParamDef{{Name: "double-escape", Key: "double-escape-action", Label: "Double Escape action", Choices: []string{"tree", "fork", "none"}, Kind: "enum"}},
	},
	{
		Name: "skills", Desc: "skill commands",
		Params: []setupParamDef{{Name: "skills", Key: "enable-skill-commands", Label: "Skill commands", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
	{
		Name: "scroll-lines", Desc: "wheel scroll step",
		Params: []setupParamDef{{Name: "scroll-lines", Key: "scroll-lines", Label: "Scroll lines", Choices: scrollLineChoices(), Kind: "int-positive"}},
	},
	{
		Name: "quiet-startup", Desc: "startup greeting",
		Params: []setupParamDef{{Name: "quiet-startup", Key: "quiet-startup", Label: "Quiet startup", Choices: []string{"false", "true", "header"}, Kind: "enum"}},
	},
	{
		Name: "tui-mode", Desc: "fullscreen or regular TUI",
		Params: []setupParamDef{{Name: "tui-mode", Key: "tui-mode", Label: "TUI mode", Choices: []string{"fullscreen", "regular"}, Kind: "enum"}},
	},
	{
		Name: "log-level", Desc: "logging level",
		Params: []setupParamDef{{Name: "log-level", Key: "log-level", Label: "Log level", Choices: []string{"debug", "info", "warn", "error"}, Kind: "enum"}},
	},
	{
		Name: "max-tokens", Desc: "max output tokens",
		Params: []setupParamDef{{Name: "max-tokens", Key: "max-tokens", Label: "Max tokens", Kind: "int-positive"}},
	},
	{
		Name: "max-steps", Desc: "max agent steps",
		Params: []setupParamDef{{Name: "max-steps", Key: "max-steps", Label: "Max steps", Kind: "int-positive"}},
	},
	{
		Name: "auto-continue", Desc: "auto-continue after usage limit reset",
		Params: []setupParamDef{{Name: "auto-continue", Key: "auto-continue-at-usage-limit", Label: "Auto-continue at usage limit", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
	{
		Name: "session-dir", Desc: "session directory",
		Params: []setupParamDef{{Name: "session-dir", Key: "session-dir", Label: "Session directory (default/- to clear)", Kind: "string"}},
	},
	{
		Name: "compaction", Desc: "automatic context compaction",
		Params: []setupParamDef{
			{Name: "enabled", Key: "compaction.enabled", Label: "Compaction enabled", Choices: []string{"true", "false"}, Kind: "bool"},
			{Name: "reserve-tokens", Key: "compaction.reserve-tokens", Label: "Compaction reserve tokens", Kind: "int-nonneg"},
			{Name: "keep-recent-tokens", Key: "compaction.keep-recent-tokens", Label: "Compaction keep-recent tokens (0=6 messages)", Kind: "int-nonneg"},
			{Name: "branch-summary", Key: "compaction.branch-summary", Label: "Branch summary on fork", Choices: []string{"true", "false"}, Kind: "bool"},
		},
	},
	{
		Name: "subagent-max-depth", Desc: "subagent recursion depth",
		Params: []setupParamDef{{Name: "subagent-max-depth", Key: "subagent-max-depth", Label: "Subagent max depth", Kind: "int-positive"}},
	},
	{
		Name: "limits", Desc: "resource limits (limits.*)",
		Params: []setupParamDef{
			{Name: "bash-timeout-ms", Key: "limits.bash-timeout-ms", Label: "limits.bash-timeout-ms", Kind: "int-positive"},
			{Name: "bash-max-output-bytes", Key: "limits.bash-max-output-bytes", Label: "limits.bash-max-output-bytes", Kind: "int-positive"},
			{Name: "read-max-bytes", Key: "limits.read-max-bytes", Label: "limits.read-max-bytes", Kind: "int-positive"},
			{Name: "search-max-lines", Key: "limits.search-max-lines", Label: "limits.search-max-lines", Kind: "int-positive"},
			{Name: "llm-timeout-seconds", Key: "limits.llm-timeout-seconds", Label: "limits.llm-timeout-seconds", Kind: "int-positive"},
			{Name: "extension-timeout-seconds", Key: "limits.extension-timeout-seconds", Label: "limits.extension-timeout-seconds", Kind: "int-positive"},
			{Name: "session-max-tokens", Key: "limits.session-max-tokens", Label: "limits.session-max-tokens (0=unlimited)", Kind: "int-nonneg"},
			{Name: "session-max-cost", Key: "limits.session-max-cost", Label: "limits.session-max-cost (0=unlimited)", Kind: "float-nonneg"},
			{Name: "session-max-duration-seconds", Key: "limits.session-max-duration-seconds", Label: "limits.session-max-duration-seconds (0=unlimited)", Kind: "int-nonneg"},
			{Name: "parallel-subagents", Key: "limits.parallel-subagents", Label: "limits.parallel-subagents", Kind: "int-positive"},
			{Name: "bash-memory-mb", Key: "limits.bash-memory-mb", Label: "limits.bash-memory-mb (0=unlimited)", Kind: "int-nonneg"},
			{Name: "bash-process-max", Key: "limits.bash-process-max", Label: "limits.bash-process-max (0=unlimited)", Kind: "int-nonneg"},
			{Name: "bash-file-size-mb", Key: "limits.bash-file-size-mb", Label: "limits.bash-file-size-mb (0=unlimited)", Kind: "int-nonneg"},
		},
	},
	{
		Name: "strict-config", Desc: "strict configuration validation",
		Params: []setupParamDef{{Name: "strict-config", Key: "strict-config", Label: "Strict config", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
	{
		Name: "project-trust", Desc: "default project trust decision",
		Params: []setupParamDef{{Name: "project-trust", Key: "default-project-trust", Label: "Project trust", Choices: []string{"ask", "trusted", "denied"}, Kind: "enum"}},
	},
	{
		Name: "hide-thinking", Desc: "hide streaming thinking blocks",
		Params: []setupParamDef{{Name: "hide-thinking", Key: "hide-thinking-block", Label: "Hide thinking", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
}

var setupActionNames = []string{"show", "reload", "cancel"}

func lookupSetupArea(name string) (setupAreaDef, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, area := range setupAreaDefs {
		if area.Name == name {
			return area, true
		}
		for _, alias := range area.Aliases {
			if alias == name {
				return area, true
			}
		}
	}
	return setupAreaDef{}, false
}

func setupAreaNames() []string {
	out := make([]string, 0, len(setupAreaDefs))
	for _, area := range setupAreaDefs {
		out = append(out, area.Name)
	}
	return out
}

func setupPromptChoices() []string {
	out := append([]string(nil), setupAreaNames()...)
	out = append(out, setupActionNames...)
	return out
}

func setupAreaOverview() string {
	var b strings.Builder
	b.WriteString("Config areas (type an area, Tab=complete, Enter=select, Esc=cancel):")
	for _, area := range setupAreaDefs {
		fmt.Fprintf(&b, "\n  %-19s %s", area.Name, area.Desc)
	}
	b.WriteString("\n  actions: show (effective config), reload, cancel")
	return b.String()
}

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

func setupSuggestionSuffix(input string) string {
	type cand struct {
		name string
		dist int
	}
	name := strings.ToLower(strings.TrimSpace(input))
	var cands []cand
	for _, area := range setupAreaDefs {
		d := editDistance(name, area.Name)
		if d <= 3 || strings.HasPrefix(area.Name, name) {
			cands = append(cands, cand{area.Name, d})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].dist != cands[j].dist {
			return cands[i].dist < cands[j].dist
		}
		return cands[i].name < cands[j].name
	})
	if len(cands) > 4 {
		cands = cands[:4]
	}
	var names []string
	for _, c := range cands {
		names = append(names, c.name)
	}
	return "\nDid you mean: " + strings.Join(names, ", ") + "?"
}

func setupParamMatches(param setupParamDef, raw string) bool {
	raw = strings.ToLower(strings.TrimSpace(raw))
	return raw == param.Name || raw == strings.ToLower(param.Key)
}

func lookupSetupParam(area setupAreaDef, raw string) (setupParamDef, bool) {
	for _, param := range area.Params {
		if setupParamMatches(param, raw) {
			return param, true
		}
	}
	return setupParamDef{}, false
}

func setupParamNames(area setupAreaDef) string {
	names := make([]string, 0, len(area.Params))
	for _, param := range area.Params {
		names = append(names, param.Name)
	}
	return strings.Join(names, ", ")
}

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
	switch param.Key {
	case "default-model":
		var out []string
		seen := map[string]bool{}
		add := func(v string) {
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		add("last")
		add("default")
		add("auto")
		for _, m := range s.filteredModels() {
			add(m.Ref)
		}
		return out
	case "theme":
		return s.themeNames()
	}
	if param.Kind == "bool" {
		return []string{"true", "false"}
	}
	return append([]string(nil), param.Choices...)
}

func (s *session) setupCurrentValue(key string) string {
	switch key {
	case "permission-mode":
		if s.mode != "" {
			return string(s.mode)
		}
	case "theme":
		if s.themeName != "" {
			return s.themeName
		}
	case "default-model":
		if strings.TrimSpace(s.cfg.DefaultModel) != "" {
			return s.cfg.DefaultModel
		}
		if strings.TrimSpace(s.modelRef) != "" {
			return s.modelRef
		}
	case "ui.lang":
		if strings.TrimSpace(s.cfg.UI.Lang) == "" {
			return "auto"
		}
	}
	return setupConfigValue(s.cfg, key)
}

func (s *session) openSetupArea(area setupAreaDef) string {
	s.cancelSetup()
	s.setupArea = area.Name
	s.setupData = map[string]string{}
	for _, param := range area.Params {
		choices := s.setupChoicesFor(param)
		step := setupStep{
			Area:    area.Name,
			Key:     param.Key,
			Param:   param.Name,
			Label:   param.Label,
			Def:     s.setupCurrentValue(param.Key),
			Choices: choices,
			Kind:    param.Kind,
		}
		s.setupSteps = append(s.setupSteps, step)
	}
	s.setupStep = 0
	s.resetSetupTabs()
	return ""
}

func (s *session) setupStepPrompt(step setupStep) string {
	def := step.Def
	if def == "" {
		if step.Kind == "keylist" {
			def = "disabled"
		} else {
			def = "empty"
		}
	}
	if step.Kind == "keylist" {
		return fmt.Sprintf("%s [%s]:", step.Label, def)
	}
	if len(step.Choices) > 0 {
		return fmt.Sprintf("%s (%s) [%s]:", step.Label, strings.Join(step.Choices, "|"), def)
	}
	return fmt.Sprintf("%s [%s]:", step.Label, def)
}

func (s *session) setupStepEcho(step setupStep, val string) string {
	if strings.TrimSpace(val) == "" {
		if step.Kind == "keylist" {
			val = "(disabled)"
		} else {
			val = "(empty)"
		}
	}
	return s.setupStepPrompt(step) + " " + val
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
	cfg := s.cfg
	if err := s.applySetupKeyToConfig(&cfg, key, strings.TrimSpace(raw)); err != nil {
		return "", err
	}
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	return setupConfigValue(cfg, key), nil
}

func (s *session) applySetupDirect(area setupAreaDef, param setupParamDef, raw string) string {
	normalized, err := s.normalizeSetupValue(param.Key, raw)
	if err != nil {
		return "error: " + err.Error()
	}
	svc := &config.Service{Dir: config.DefaultDir()}
	updated, err := svc.Update(func(c *config.Config) error {
		return s.applySetupKeyToConfig(c, param.Key, normalized)
	})
	if err != nil {
		return "error: " + err.Error()
	}
	s.applySetupUpdatedConfig(updated)
	value := setupConfigValue(updated, param.Key)
	out := fmt.Sprintf("applied: %s=%s", param.Key, value)
	if param.Key == "tui-mode" || param.Key == "session-dir" {
		out += " (next start)"
	}
	if param.Key == "redaction.disable" && updated.Redaction.Disable {
		out = "warning: redaction disabled; sensitive data may be sent to the LLM provider\n" + out
	}
	_ = area
	return out
}

func (s *session) applySetupWizard() string {
	if s.setupArea == "keys" {
		return s.applySetupKeysWizard()
	}
	svc := &config.Service{Dir: config.DefaultDir()}
	steps := append([]setupStep(nil), s.setupSteps...)
	updated, err := svc.Update(func(c *config.Config) error {
		for _, step := range steps {
			if err := s.applySetupKeyToConfig(c, step.Key, s.setupData[step.Key]); err != nil {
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
		lines = append(lines, fmt.Sprintf("applied: %s=%s", step.Key, setupConfigValue(updated, step.Key)))
		if step.Key == "tui-mode" || step.Key == "session-dir" {
			lines[0] += " (next start)"
		}
	} else {
		lines = append(lines, "applied: "+s.setupArea)
		for _, step := range steps {
			lines = append(lines, fmt.Sprintf("  %s=%s", step.Key, setupConfigValue(updated, step.Key)))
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

func parseSetupBool(key, raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "on", "enable", "enabled":
		return true, nil
	case "false", "0", "no", "off", "disable", "disabled":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false", key)
	}
}

func setupParseInt(key, raw string, min int, nonNegative bool) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < min {
		if nonNegative {
			return 0, fmt.Errorf("%s must be a non-negative integer", key)
		}
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return n, nil
}

func setupParseFloat(key, raw string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%s must be a non-negative number", key)
	}
	return v, nil
}

// scrollLineChoices returns the allowed scroll-lines values as strings.
func scrollLineChoices() []string {
	choices := make([]string, 0, config.MaxScrollLines-config.MinScrollLines+1)
	for n := config.MinScrollLines; n <= config.MaxScrollLines; n++ {
		choices = append(choices, strconv.Itoa(n))
	}
	return choices
}

func setupParseEnum(key, raw string, allowed []string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	for _, a := range allowed {
		if v == strings.ToLower(a) {
			return a, nil
		}
	}
	return "", fmt.Errorf("%s must be %s", key, strings.Join(allowed, ", "))
}

// applySetupKeyToConfig validates and applies one canonical configuration key.
func (s *session) applySetupKeyToConfig(c *config.Config, key, raw string) error {
	raw = strings.TrimSpace(raw)
	switch key {
	case "ui.lang":
		v, err := setupParseEnum(key, raw, []string{"auto", "ru", "en"})
		if err != nil {
			return err
		}
		c.UI.Lang = v
	case "permission-mode":
		m, err := perm.ParseMode(raw)
		if err != nil {
			return err
		}
		if msg := managedModeError(string(m)); msg != "" {
			return errors.New(strings.TrimPrefix(msg, "error: "))
		}
		c.PermissionMode = string(m)
	case "default-model":
		return c.SetDefaultModel(raw)
	case "theme":
		if _, ok := s.lookupTheme(raw); !ok {
			return fmt.Errorf("unknown theme %q (available: %s)", raw, strings.Join(s.themeNames(), ", "))
		}
		c.Theme = raw
	case "redaction.disable":
		b, err := parseSetupBool(key, raw)
		if err != nil {
			return err
		}
		c.Redaction.Disable = b
	case "redaction.entities":
		c.Redaction.Entities = splitSettingList(raw)
	case "redaction.allowlist":
		c.Redaction.Allowlist = splitSettingList(raw)
	case "redaction.tags":
		c.Redaction.Tags = parseRedactionTags(raw)
	case "mouse":
		b, err := parseSetupBool(key, raw)
		if err != nil {
			return err
		}
		c.Mouse = b
	case "fullscreen-scrollbar":
		v, err := setupParseEnum(key, raw, []string{"auto", "always", "hidden"})
		if err != nil {
			return err
		}
		c.FullscreenScrollbar = v
	case "double-escape-action":
		v, err := setupParseEnum(key, raw, []string{"tree", "fork", "none"})
		if err != nil {
			return err
		}
		c.DoubleEscapeAction = v
	case "enable-skill-commands":
		b, err := parseSetupBool(key, raw)
		if err != nil {
			return err
		}
		c.EnableSkillCommands = b
	case "scroll-lines":
		n, err := setupParseInt(key, raw, config.MinScrollLines, false)
		if err != nil || n > config.MaxScrollLines {
			return fmt.Errorf("%s must be %d..%d", key, config.MinScrollLines, config.MaxScrollLines)
		}
		c.ScrollLines = n
	case "quiet-startup":
		v, err := setupParseEnum(key, raw, []string{"false", "true", "header"})
		if err != nil {
			return err
		}
		c.QuietStartup = v
	case "tui-mode":
		v, err := setupParseEnum(key, raw, []string{"fullscreen", "regular"})
		if err != nil {
			return err
		}
		c.TuiMode = v
	case "log-level":
		v, err := setupParseEnum(key, raw, []string{"debug", "info", "warn", "error"})
		if err != nil {
			return err
		}
		c.LogLevel = v
	case "max-tokens":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.MaxTokens = n
	case "max-steps":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.MaxSteps = n
	case "auto-continue-at-usage-limit":
		b, err := parseSetupBool(key, raw)
		if err != nil {
			return err
		}
		c.AutoContinueAtUsageLimit = b
	case "session-dir":
		if raw == "" || strings.EqualFold(raw, "default") || raw == "-" {
			c.SessionDir = ""
		} else {
			c.SessionDir = raw
		}
	case "compaction.enabled":
		b, err := parseSetupBool(key, raw)
		if err != nil {
			return err
		}
		c.Compaction.Enabled = b
	case "compaction.reserve-tokens":
		n, err := setupParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Compaction.ReserveTokens = n
	case "compaction.keep-recent-tokens":
		n, err := setupParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Compaction.KeepRecentTokens = n
	case "compaction.branch-summary":
		b, err := parseSetupBool(key, raw)
		if err != nil {
			return err
		}
		c.Compaction.BranchSummary = b
	case "subagent-max-depth":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.SubagentMaxDepth = n
	case "strict-config":
		b, err := parseSetupBool(key, raw)
		if err != nil {
			return err
		}
		c.StrictConfig = b
	case "default-project-trust":
		v, err := setupParseEnum(key, raw, []string{"ask", "trusted", "denied"})
		if err != nil {
			return err
		}
		c.DefaultProjectTrust = v
	case "hide-thinking-block":
		b, err := parseSetupBool(key, raw)
		if err != nil {
			return err
		}
		c.HideThinkingBlock = b
	case "limits.bash-timeout-ms":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.BashTimeoutMS = n
	case "limits.bash-max-output-bytes":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.BashMaxOutputBytes = n
	case "limits.read-max-bytes":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.ReadMaxBytes = n
	case "limits.search-max-lines":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.SearchMaxLines = n
	case "limits.llm-timeout-seconds":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.LLMTimeoutSeconds = n
	case "limits.extension-timeout-seconds":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.ExtensionTimeoutSeconds = n
	case "limits.session-max-tokens":
		n, err := setupParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.SessionMaxTokens = n
	case "limits.session-max-cost":
		v, err := setupParseFloat(key, raw)
		if err != nil {
			return err
		}
		c.Limits.SessionMaxCost = v
	case "limits.session-max-duration-seconds":
		n, err := setupParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.SessionMaxDurationSeconds = n
	case "limits.parallel-subagents":
		n, err := setupParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.ParallelSubagents = n
	case "limits.bash-memory-mb":
		n, err := setupParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.BashMemoryMB = n
	case "limits.bash-process-max":
		n, err := setupParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.BashProcessMax = n
	case "limits.bash-file-size-mb":
		n, err := setupParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.BashFileSizeMB = n
	default:
		return fmt.Errorf("unknown configuration key %q", key)
	}
	return nil
}

func setupConfigValue(cfg config.Config, key string) string {
	switch key {
	case "ui.lang":
		return cfg.UI.Lang
	case "permission-mode":
		return cfg.PermissionMode
	case "default-model":
		return cfg.DefaultModel
	case "theme":
		return cfg.Theme
	case "redaction.disable":
		return strconv.FormatBool(cfg.Redaction.Disable)
	case "redaction.entities":
		return strings.Join(cfg.Redaction.Entities, ",")
	case "redaction.allowlist":
		return strings.Join(cfg.Redaction.Allowlist, ",")
	case "redaction.tags":
		return formatRedactionTags(cfg.Redaction.Tags)
	case "mouse":
		return strconv.FormatBool(cfg.Mouse)
	case "fullscreen-scrollbar":
		return cfg.FullscreenScrollbar
	case "double-escape-action":
		return cfg.DoubleEscapeAction
	case "enable-skill-commands":
		return strconv.FormatBool(cfg.EnableSkillCommands)
	case "scroll-lines":
		return strconv.Itoa(cfg.ScrollLines)
	case "quiet-startup":
		return cfg.QuietStartup
	case "tui-mode":
		return cfg.TuiMode
	case "log-level":
		return cfg.LogLevel
	case "max-tokens":
		return strconv.Itoa(cfg.MaxTokens)
	case "max-steps":
		return strconv.Itoa(cfg.MaxSteps)
	case "auto-continue-at-usage-limit":
		return strconv.FormatBool(cfg.AutoContinueAtUsageLimit)
	case "session-dir":
		if strings.TrimSpace(cfg.SessionDir) == "" {
			return "default"
		}
		return cfg.SessionDir
	case "compaction.enabled":
		return strconv.FormatBool(cfg.Compaction.Enabled)
	case "compaction.reserve-tokens":
		return strconv.Itoa(cfg.Compaction.ReserveTokens)
	case "compaction.keep-recent-tokens":
		return strconv.Itoa(cfg.Compaction.KeepRecentTokens)
	case "compaction.branch-summary":
		return strconv.FormatBool(cfg.Compaction.BranchSummary)
	case "subagent-max-depth":
		return strconv.Itoa(cfg.SubagentMaxDepth)
	case "strict-config":
		return strconv.FormatBool(cfg.StrictConfig)
	case "default-project-trust":
		return cfg.DefaultProjectTrust
	case "hide-thinking-block":
		return strconv.FormatBool(cfg.HideThinkingBlock)
	case "limits.bash-timeout-ms":
		return strconv.Itoa(cfg.Limits.BashTimeoutMS)
	case "limits.bash-max-output-bytes":
		return strconv.Itoa(cfg.Limits.BashMaxOutputBytes)
	case "limits.read-max-bytes":
		return strconv.Itoa(cfg.Limits.ReadMaxBytes)
	case "limits.search-max-lines":
		return strconv.Itoa(cfg.Limits.SearchMaxLines)
	case "limits.llm-timeout-seconds":
		return strconv.Itoa(cfg.Limits.LLMTimeoutSeconds)
	case "limits.extension-timeout-seconds":
		return strconv.Itoa(cfg.Limits.ExtensionTimeoutSeconds)
	case "limits.session-max-tokens":
		return strconv.Itoa(cfg.Limits.SessionMaxTokens)
	case "limits.session-max-cost":
		return strconv.FormatFloat(cfg.Limits.SessionMaxCost, 'f', -1, 64)
	case "limits.session-max-duration-seconds":
		return strconv.Itoa(cfg.Limits.SessionMaxDurationSeconds)
	case "limits.parallel-subagents":
		return strconv.Itoa(cfg.Limits.ParallelSubagents)
	case "limits.bash-memory-mb":
		return strconv.Itoa(cfg.Limits.BashMemoryMB)
	case "limits.bash-process-max":
		return strconv.Itoa(cfg.Limits.BashProcessMax)
	case "limits.bash-file-size-mb":
		return strconv.Itoa(cfg.Limits.BashFileSizeMB)
	default:
		return ""
	}
}

// completeSetupArgs provides slash-command argument completions for /config.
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
