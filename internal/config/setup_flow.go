// File: "setup_flow.go"

package config

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/pkg/proxy"
)

// setupActionNames lists the pseudo-areas accepted at the area prompt.
var setupActionNames = []string{"show", "reload", "cancel"}

// SetupParamDef describes one configurable parameter of a /config area.
type SetupParamDef struct {
	Name    string
	Key     string
	Label   string
	Choices []string
	Kind    string
}

// SetupAreaDef groups configurable parameters under a /config area.
type SetupAreaDef struct {
	Name    string
	Aliases []string
	Desc    string
	Params  []SetupParamDef
	Special string
}

// SetupStep is one prompt of an interactive area wizard.
type SetupStep struct {
	Area    string
	Key     string
	Param   string
	Label   string
	Def     string
	Choices []string
	Kind    string
}

// SetupState carries the effective values used for defaults and validation.
type SetupState struct {
	Config         Config
	PermissionMode string
	Theme          string
	DefaultModel   string
	Themes         []string
	Models         []string
}

var setupAreaDefs = []SetupAreaDef{
	{
		Name: "lang", Desc: "interface language",
		Params: []SetupParamDef{{Name: "lang", Key: "ui.lang", Label: "Language", Choices: []string{"auto", "ru", "en"}, Kind: "enum"}},
	},
	{
		Name: "mode", Desc: "permission mode",
		Params: []SetupParamDef{{Name: "mode", Key: "permission-mode", Label: "Permission mode", Choices: []string{"chat", "ask", "read-all", "accept-edits", "full-access", "all"}, Kind: "mode"}},
	},
	{
		Name: "model", Desc: "default model selector/reference",
		Params: []SetupParamDef{{Name: "model", Key: "default-model", Label: "Default model", Kind: "model"}},
	},
	{
		Name: "theme", Desc: "color theme",
		Params: []SetupParamDef{{Name: "theme", Key: "theme", Label: "Theme", Kind: "theme"}},
	},
	{
		Name: "redaction", Aliases: []string{"redact"}, Desc: "sensitive data masking",
		Params: []SetupParamDef{
			{Name: "policy", Key: "redaction.policy", Label: "Redaction policy", Choices: []string{"ask", "mask", "send"}, Kind: "enum"},
			{Name: "entities", Key: "redaction.entities", Label: "Redaction entities (comma-separated, none to clear)", Kind: "list"},
			{Name: "allowlist", Key: "redaction.allowlist", Label: "Redaction allowlist (comma-separated, none to clear)", Kind: "list"},
			{Name: "tags", Key: "redaction.tags", Label: "Redaction tags (literal:TAG, comma-separated, none to clear)", Kind: "tags"},
			{Name: "surrogate-guard", Key: "redaction.surrogate-guard", Label: "Surrogate guard", Choices: []string{"auto", "off", "warn", "reject"}, Kind: "enum"},
		},
	},
	{
		Name: "keys", Aliases: []string{"keybindings"}, Desc: "TUI hotkeys (all actions)",
		Special: "keys",
	},
	{
		Name: "mouse", Desc: "mouse capture",
		Params: []SetupParamDef{{Name: "mouse", Key: "mouse", Label: "Mouse capture", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
	{
		Name: "provider", Desc: "provider/model setup wizard",
		Special: "provider",
	},
	{
		Name: "scrollbar", Desc: "transcript scrollbar mode",
		Params: []SetupParamDef{{Name: "scrollbar", Key: "fullscreen-scrollbar", Label: "Scrollbar mode", Choices: []string{"auto", "always", "hidden"}, Kind: "enum"}},
	},
	{
		Name: "double-escape", Desc: "double Escape action",
		Params: []SetupParamDef{{Name: "double-escape", Key: "double-escape-action", Label: "Double Escape action", Choices: []string{"tree", "fork", "none"}, Kind: "enum"}},
	},
	{
		Name: "skills", Desc: "skill commands",
		Params: []SetupParamDef{{Name: "skills", Key: "enable-skill-commands", Label: "Skill commands", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
	{
		Name: "scroll-lines", Desc: "wheel scroll step",
		Params: []SetupParamDef{{Name: "scroll-lines", Key: "scroll-lines", Label: "Scroll lines", Choices: ScrollLineChoices(), Kind: "int-positive"}},
	},
	{
		Name: "tps-window", Desc: "Working tokens/sec sliding window",
		Params: []SetupParamDef{{Name: "tps-window", Key: "tps-window-seconds", Label: "Tokens/sec window (seconds)", Kind: "int-positive"}},
	},
	{
		Name: "quiet-startup", Desc: "startup greeting",
		Params: []SetupParamDef{{Name: "quiet-startup", Key: "quiet-startup", Label: "Quiet startup", Choices: []string{"false", "true", "header"}, Kind: "enum"}},
	},
	{
		Name: "tui-mode", Desc: "fullscreen or regular TUI",
		Params: []SetupParamDef{{Name: "tui-mode", Key: "tui-mode", Label: "TUI mode", Choices: []string{"fullscreen", "regular"}, Kind: "enum"}},
	},
	{
		Name: "log-level", Desc: "logging level",
		Params: []SetupParamDef{{Name: "log-level", Key: "log-level", Label: "Log level", Choices: []string{"debug", "info", "warn", "error"}, Kind: "enum"}},
	},
	{
		Name: "max-tokens", Desc: "max output tokens",
		Params: []SetupParamDef{{Name: "max-tokens", Key: "max-tokens", Label: "Max tokens", Kind: "int-positive"}},
	},
	{
		Name: "max-steps", Desc: "step checkpoint interval",
		Params: []SetupParamDef{{Name: "max-steps", Key: "max-steps", Label: "Max steps", Kind: "int-positive"}},
	},
	{
		Name: "auto-continue", Desc: "auto-continue after usage limit reset",
		Params: []SetupParamDef{{Name: "auto-continue", Key: "auto-continue-at-usage-limit", Label: "Auto-continue at usage limit", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
	{
		Name: "session-dir", Desc: "session directory",
		Params: []SetupParamDef{{Name: "session-dir", Key: "session-dir", Label: "Session directory (default/- to clear)", Kind: "string"}},
	},
	{
		Name: "http-proxy", Aliases: []string{"proxy"}, Desc: "global LLM HTTP/SOCKS5 proxy (http://user:password@host:port or socks5://user:password@host:port; anonymous omit credentials; default ports 3128/1080; empty=none; not needed by default)",
		Params: []SetupParamDef{{Name: "http-proxy", Key: "http-proxy", Label: "HTTP proxy (formats http://user:password@host:port or socks5://user:password@host:port; anonymous omit user:password@; default ports 3128/1080; empty=none; not needed by default)", Kind: "string"}},
	},
	{
		Name: "compaction", Desc: "automatic context compaction",
		Params: []SetupParamDef{
			{Name: "enabled", Key: "compaction.enabled", Label: "Compaction enabled", Choices: []string{"true", "false"}, Kind: "bool"},
			{Name: "reserve-tokens", Key: "compaction.reserve-tokens", Label: "Compaction reserve tokens", Kind: "int-nonneg"},
			{Name: "keep-recent-tokens", Key: "compaction.keep-recent-tokens", Label: "Compaction keep-recent tokens (0=6 messages)", Kind: "int-nonneg"},
			{Name: "branch-summary", Key: "compaction.branch-summary", Label: "Branch summary on fork", Choices: []string{"true", "false"}, Kind: "bool"},
		},
	},
	{
		Name: "subagent-max-depth", Desc: "subagent recursion depth",
		Params: []SetupParamDef{{Name: "subagent-max-depth", Key: "subagent-max-depth", Label: "Subagent max depth", Kind: "int-positive"}},
	},
	{
		Name: "limits", Desc: "resource limits (limits.*)",
		Params: []SetupParamDef{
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
		Params: []SetupParamDef{{Name: "strict-config", Key: "strict-config", Label: "Strict config", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
	{
		Name: "project-trust", Desc: "default project trust decision",
		Params: []SetupParamDef{{Name: "project-trust", Key: "default-project-trust", Label: "Project trust", Choices: []string{"ask", "trusted", "denied"}, Kind: "enum"}},
	},
	{
		Name: "hide-thinking", Desc: "hide streaming thinking blocks",
		Params: []SetupParamDef{{Name: "hide-thinking", Key: "hide-thinking-block", Label: "Hide thinking", Choices: []string{"true", "false"}, Kind: "bool"}},
	},
}

// AreaDefs returns a copy of the configured settings areas.
func AreaDefs() []SetupAreaDef {
	out := make([]SetupAreaDef, len(setupAreaDefs))
	for i, area := range setupAreaDefs {
		out[i] = area
		out[i].Aliases = append([]string(nil), area.Aliases...)
		out[i].Params = make([]SetupParamDef, len(area.Params))
		for j, param := range area.Params {
			param.Choices = append([]string(nil), param.Choices...)
			out[i].Params[j] = param
		}
	}
	return out
}

// LookupArea resolves an area name or alias.
func LookupArea(name string) (SetupAreaDef, bool) {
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
	return SetupAreaDef{}, false
}

// AreaNames returns all area names in display order.
func AreaNames() []string {
	out := make([]string, 0, len(setupAreaDefs))
	for _, area := range setupAreaDefs {
		out = append(out, area.Name)
	}
	return out
}

// AreaPromptChoices returns the area names plus show/reload/cancel actions.
func AreaPromptChoices() []string {
	out := AreaNames()
	out = append(out, setupActionNames...)
	return out
}

// AreaOverview renders the area selection overview text.
func AreaOverview() string {
	var b strings.Builder
	b.WriteString("Config areas (type an area, Tab=complete, Enter=select, Esc=cancel):")
	for _, area := range setupAreaDefs {
		fmt.Fprintf(&b, "\n  %-19s %s", area.Name, area.Desc)
	}
	b.WriteString("\n  actions: show (effective config), reload, cancel")
	return b.String()
}

// AreaSuggestionSuffix returns a "Did you mean" hint for an unknown area.
func AreaSuggestionSuffix(input string) string {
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
	if len(cands) > maxAreaSuggestions {
		cands = cands[:maxAreaSuggestions]
	}
	var names []string
	for _, c := range cands {
		names = append(names, c.name)
	}
	return "\nDid you mean: " + strings.Join(names, ", ") + "?"
}

const maxAreaSuggestions = 4

func editDistance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	dp := make([]int, len(br)+1)
	for j := range dp {
		dp[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		prev := dp[0]
		dp[0] = i
		for j := 1; j <= len(br); j++ {
			cur := dp[j]
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			v := dp[j] + 1
			if dp[j-1]+1 < v {
				v = dp[j-1] + 1
			}
			if prev+cost < v {
				v = prev + cost
			}
			dp[j] = v
			prev = cur
		}
	}
	return dp[len(br)]
}

// ParamMatches reports whether raw names the parameter by name or key.
func ParamMatches(param SetupParamDef, raw string) bool {
	raw = strings.ToLower(strings.TrimSpace(raw))
	return raw == param.Name || raw == strings.ToLower(param.Key)
}

// LookupParam resolves a parameter in an area by name or key.
func LookupParam(area SetupAreaDef, raw string) (SetupParamDef, bool) {
	for _, param := range area.Params {
		if ParamMatches(param, raw) {
			return param, true
		}
	}
	return SetupParamDef{}, false
}

// ParamNames returns the comma-separated parameter names of an area.
func ParamNames(area SetupAreaDef) string {
	names := make([]string, 0, len(area.Params))
	for _, param := range area.Params {
		names = append(names, param.Name)
	}
	return strings.Join(names, ", ")
}

// SetupChoices returns completion choices for one parameter.
func SetupChoices(param SetupParamDef, st SetupState) []string {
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
		add(DefaultModelLast)
		add(DefaultModelDefault)
		add(DefaultModelAuto)
		for _, ref := range st.Models {
			add(ref)
		}
		return out
	case "theme":
		return append([]string(nil), st.Themes...)
	}
	if param.Kind == "bool" {
		return []string{"true", "false"}
	}
	return append([]string(nil), param.Choices...)
}

// SetupCurrentValue returns the effective value shown as the default answer.
func SetupCurrentValue(key string, st SetupState) string {
	switch key {
	case "permission-mode":
		if st.PermissionMode != "" {
			return st.PermissionMode
		}
	case "theme":
		if st.Theme != "" {
			return st.Theme
		}
	case "default-model":
		if strings.TrimSpace(st.Config.DefaultModel) != "" {
			return st.Config.DefaultModel
		}
		if strings.TrimSpace(st.DefaultModel) != "" {
			return st.DefaultModel
		}
	case "ui.lang":
		if strings.TrimSpace(st.Config.UI.Lang) == "" {
			return "auto"
		}
	}
	return SetupConfigValue(st.Config, key)
}

// PrepareSetupArea builds the wizard steps for one area from the state.
func PrepareSetupArea(area SetupAreaDef, st SetupState) []SetupStep {
	steps := make([]SetupStep, 0, len(area.Params))
	for _, param := range area.Params {
		steps = append(steps, SetupStep{
			Area:    area.Name,
			Key:     param.Key,
			Param:   param.Name,
			Label:   param.Label,
			Def:     SetupCurrentValue(param.Key, st),
			Choices: SetupChoices(param, st),
			Kind:    param.Kind,
		})
	}
	return steps
}

// SetupStepPrompt renders the prompt for one area wizard step.
func SetupStepPrompt(step SetupStep) string {
	def := step.Def
	if step.Key == "http-proxy" {
		def = proxy.Redact(def)
	}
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

// SetupStepEcho formats an answered area wizard line.
func SetupStepEcho(step SetupStep, val string) string {
	if strings.TrimSpace(val) == "" {
		if step.Kind == "keylist" {
			val = "(disabled)"
		} else {
			val = "(empty)"
		}
	} else if step.Key == "http-proxy" {
		val = proxy.Redact(val)
	}
	return SetupStepPrompt(step) + " " + val
}

// NormalizeSetupValue validates and canonicalizes a value for a config key.
func NormalizeSetupValue(key, raw string, st SetupState) (string, error) {
	cfg := st.Config
	if err := ApplySetupKey(&cfg, key, raw, st.Themes); err != nil {
		return "", err
	}
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	return SetupConfigValue(cfg, key), nil
}

// ApplySetupKey validates and applies one canonical configuration key.
func ApplySetupKey(c *Config, key, raw string, themes []string) error {
	key = CanonicalConfigKey(key)
	switch key {
	case "provider-auto-resume.disable", "provider-auto-resume.delay", "provider-auto-resume.max-delay":
		return applyResumeOption(c, strings.TrimPrefix(key, providerResumeKey+"."), raw)
	}
	raw = strings.TrimSpace(raw)
	switch key {
	case "ui.lang":
		v, err := ParseEnum(key, raw, []string{"auto", "ru", "en"})
		if err != nil {
			return err
		}
		c.UI.Lang = v
	case "ui.status-timeout-seconds":
		n, err := ParseInt(key, raw, MinUIStatusTimeoutSeconds, true)
		if err != nil || n > MaxUIStatusTimeoutSeconds {
			return fmt.Errorf("%s must be %d..%d", key, MinUIStatusTimeoutSeconds, MaxUIStatusTimeoutSeconds)
		}
		c.UI.StatusTimeoutSeconds = n
	case "permission-mode":
		m, err := perm.ParseMode(raw)
		if err != nil {
			return err
		}
		if msg := ManagedModeError(string(m)); msg != "" {
			return errors.New(strings.TrimPrefix(msg, "error: "))
		}
		c.PermissionMode = string(m)
	case "default-model":
		return c.SetDefaultModel(raw)
	case "theme":
		if !setupThemeAllowed(raw, themes) {
			return fmt.Errorf("unknown theme %q (available: %s)", raw, strings.Join(themes, ", "))
		}
		c.Theme = raw
	case "redaction.policy":
		v, err := ParseEnum(key, raw, []string{"ask", "mask", "send"})
		if err != nil {
			return err
		}
		c.Redaction.Policy = v
	case "redaction.entities":
		c.Redaction.Entities = SplitList(raw)
	case "redaction.allowlist":
		c.Redaction.Allowlist = SplitList(raw)
	case "redaction.tags":
		c.Redaction.Tags = ParseRedactionTags(raw)
	case "redaction.style":
		v, err := ParseEnum(key, raw, []string{"placeholder", "surrogate"})
		if err != nil {
			return err
		}
		c.Redaction.Style = v
	case "redaction.surrogate-guard":
		v, err := ParseEnum(key, raw, []string{"auto", "off", "warn", "reject"})
		if err != nil {
			return err
		}
		c.Redaction.SurrogateGuard = v
	case "redaction.markers.enabled":
		b, err := ParseBool(key, raw)
		if err != nil {
			return err
		}
		if c.Redaction.Markers == nil {
			c.Redaction.Markers = &RedactionMarkersConfig{}
		}
		c.Redaction.Markers.Enabled = &b
	case "redaction.markers.prefix":
		if raw == "" {
			return fmt.Errorf("%s must be non-empty", key)
		}
		if c.Redaction.Markers == nil {
			c.Redaction.Markers = &RedactionMarkersConfig{}
		}
		c.Redaction.Markers.Prefix = raw
	case "redaction.markers.as-is-prefix":
		if raw == "" {
			return fmt.Errorf("%s must be non-empty", key)
		}
		if c.Redaction.Markers == nil {
			c.Redaction.Markers = &RedactionMarkersConfig{}
		}
		c.Redaction.Markers.AsIsPrefix = raw
	case "redaction.markers.close":
		if raw == "" {
			return fmt.Errorf("%s must be non-empty", key)
		}
		if c.Redaction.Markers == nil {
			c.Redaction.Markers = &RedactionMarkersConfig{}
		}
		c.Redaction.Markers.Close = raw
	case "redaction.markers.escape":
		if raw == "" {
			return fmt.Errorf("%s must be non-empty", key)
		}
		if c.Redaction.Markers == nil {
			c.Redaction.Markers = &RedactionMarkersConfig{}
		}
		c.Redaction.Markers.Escape = raw
	case "mouse":
		b, err := ParseBool(key, raw)
		if err != nil {
			return err
		}
		c.Mouse = b
	case "fullscreen-scrollbar":
		v, err := ParseEnum(key, raw, []string{"auto", "always", "hidden"})
		if err != nil {
			return err
		}
		c.FullscreenScrollbar = v
	case "double-escape-action":
		v, err := ParseEnum(key, raw, []string{"tree", "fork", "none"})
		if err != nil {
			return err
		}
		c.DoubleEscapeAction = v
	case "enable-skill-commands":
		b, err := ParseBool(key, raw)
		if err != nil {
			return err
		}
		c.EnableSkillCommands = b
	case "scroll-lines":
		n, err := ParseInt(key, raw, MinScrollLines, false)
		if err != nil || n > MaxScrollLines {
			return fmt.Errorf("%s must be %d..%d", key, MinScrollLines, MaxScrollLines)
		}
		c.ScrollLines = n
	case "tps-window-seconds":
		n, err := ParseInt(key, raw, MinTpsWindowSeconds, false)
		if err != nil || n > MaxTpsWindowSeconds {
			return fmt.Errorf("%s must be %d..%d", key, MinTpsWindowSeconds, MaxTpsWindowSeconds)
		}
		c.TpsWindowSeconds = n
	case "quiet-startup":
		v, err := ParseEnum(key, raw, []string{"false", "true", "header"})
		if err != nil {
			return err
		}
		c.QuietStartup = v
	case "tui-mode":
		v, err := ParseEnum(key, raw, []string{"fullscreen", "regular"})
		if err != nil {
			return err
		}
		c.TuiMode = v
	case "log-level":
		v, err := ParseEnum(key, raw, []string{"debug", "info", "warn", "error"})
		if err != nil {
			return err
		}
		c.LogLevel = v
	case "max-tokens":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.MaxTokens = n
	case "max-steps":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.MaxSteps = n
	case "auto-continue-at-usage-limit":
		b, err := ParseBool(key, raw)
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
	case "http-proxy":
		if raw == "" || raw == "-" || strings.EqualFold(raw, "none") || strings.EqualFold(raw, "unset") {
			c.HTTPProxy = ""
		} else {
			if _, perr := proxy.Parse(raw); perr != nil {
				return fmt.Errorf("http-proxy: %w", perr)
			}
			c.HTTPProxy = raw
		}
	case "compaction.enabled":
		b, err := ParseBool(key, raw)
		if err != nil {
			return err
		}
		c.Compaction.Enabled = b
	case "compaction.reserve-tokens":
		n, err := ParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Compaction.ReserveTokens = n
	case "compaction.keep-recent-tokens":
		n, err := ParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Compaction.KeepRecentTokens = n
	case "compaction.branch-summary":
		b, err := ParseBool(key, raw)
		if err != nil {
			return err
		}
		c.Compaction.BranchSummary = b
	case "subagent-max-depth":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.SubagentMaxDepth = n
	case "strict-config":
		b, err := ParseBool(key, raw)
		if err != nil {
			return err
		}
		c.StrictConfig = b
	case "default-project-trust":
		v, err := ParseEnum(key, raw, []string{"ask", "trusted", "denied"})
		if err != nil {
			return err
		}
		c.DefaultProjectTrust = v
	case "hide-thinking-block":
		b, err := ParseBool(key, raw)
		if err != nil {
			return err
		}
		c.HideThinkingBlock = b
	case "limits.bash-timeout-ms":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.BashTimeoutMS = n
	case "limits.bash-max-output-bytes":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.BashMaxOutputBytes = n
	case "limits.read-max-bytes":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.ReadMaxBytes = n
	case "limits.search-max-lines":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.SearchMaxLines = n
	case "limits.llm-timeout-seconds":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.LLMTimeoutSeconds = n
	case "limits.extension-timeout-seconds":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.ExtensionTimeoutSeconds = n
	case "limits.session-max-tokens":
		n, err := ParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.SessionMaxTokens = n
	case "limits.session-max-cost":
		v, err := ParseFloat(key, raw)
		if err != nil {
			return err
		}
		c.Limits.SessionMaxCost = v
	case "limits.session-max-duration-seconds":
		n, err := ParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.SessionMaxDurationSeconds = n
	case "limits.parallel-subagents":
		n, err := ParseInt(key, raw, 1, false)
		if err != nil {
			return err
		}
		c.Limits.ParallelSubagents = n
	case "limits.bash-memory-mb":
		n, err := ParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.BashMemoryMB = n
	case "limits.bash-process-max":
		n, err := ParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.BashProcessMax = n
	case "limits.bash-file-size-mb":
		n, err := ParseInt(key, raw, 0, true)
		if err != nil {
			return err
		}
		c.Limits.BashFileSizeMB = n
	default:
		if handled, err := applyExtendedSetupKey(c, key, raw); handled {
			return err
		}
		return fmt.Errorf("unknown configuration key %q", key)
	}
	return nil
}

// SetupConfigValue returns a canonical string representation of a config key.
func SetupConfigValue(cfg Config, key string) string {
	key = CanonicalConfigKey(key)
	switch key {
	case "ui.lang":
		return cfg.UI.Lang
	case "ui.status-timeout-seconds":
		return strconv.Itoa(cfg.UI.StatusTimeoutSeconds)
	case "permission-mode":
		return cfg.PermissionMode
	case "default-model":
		return cfg.DefaultModel
	case "theme":
		return cfg.Theme
	case "redaction.policy":
		return cfg.Redaction.EffectivePolicy()
	case "redaction.entities":
		return strings.Join(cfg.Redaction.Entities, ",")
	case "redaction.allowlist":
		return strings.Join(cfg.Redaction.Allowlist, ",")
	case "redaction.tags":
		return FormatRedactionTags(cfg.Redaction.Tags)
	case "redaction.style":
		if strings.TrimSpace(cfg.Redaction.Style) == "" {
			return "surrogate"
		}
		return cfg.Redaction.Style
	case "redaction.surrogate-guard":
		if strings.TrimSpace(cfg.Redaction.SurrogateGuard) == "" {
			return "auto"
		}
		return cfg.Redaction.SurrogateGuard
	case "redaction.markers.enabled":
		enabled, _, _, _, _ := cfg.Redaction.EffectiveRedactionMarkers()
		return strconv.FormatBool(enabled)
	case "redaction.markers.prefix":
		_, prefix, _, _, _ := cfg.Redaction.EffectiveRedactionMarkers()
		return prefix
	case "redaction.markers.as-is-prefix":
		_, _, asIsPrefix, _, _ := cfg.Redaction.EffectiveRedactionMarkers()
		return asIsPrefix
	case "redaction.markers.close":
		_, _, _, closeSeq, _ := cfg.Redaction.EffectiveRedactionMarkers()
		return closeSeq
	case "redaction.markers.escape":
		_, _, _, _, escape := cfg.Redaction.EffectiveRedactionMarkers()
		return escape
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
	case "tps-window-seconds":
		return strconv.Itoa(cfg.TpsWindowSeconds)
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
	case "provider-auto-resume.disable":
		return strconv.FormatBool(cfg.ProviderAutoResume.Disable)
	case "provider-auto-resume.delay":
		d, _ := cfg.ProviderAutoResume.Delays()
		return d.String()
	case "provider-auto-resume.max-delay":
		_, d := cfg.ProviderAutoResume.Delays()
		return d.String()
	case "auto-continue-at-usage-limit":
		return strconv.FormatBool(cfg.AutoContinueAtUsageLimit)
	case "session-dir":
		if strings.TrimSpace(cfg.SessionDir) == "" {
			return "default"
		}
		return cfg.SessionDir
	case "http-proxy":
		return cfg.HTTPProxy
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
		if v, ok := extendedSetupValue(cfg, key); ok {
			return v
		}
		return ""
	}
}

// UnsetSetupKey resets one canonical configuration key to its default value.
func UnsetSetupKey(c *Config, key string) error {
	if c == nil {
		return errors.New("config: nil config")
	}
	key = CanonicalConfigKey(key)
	def := Default()
	switch key {
	case "ui.lang":
		c.UI.Lang = def.UI.Lang
	case "ui.status-timeout-seconds":
		c.UI.StatusTimeoutSeconds = def.UI.StatusTimeoutSeconds
	case "permission-mode":
		c.PermissionMode = def.PermissionMode
	case "default-model":
		c.DefaultModel = def.DefaultModel
		c.DefaultRef = def.DefaultRef
	case "theme":
		c.Theme = def.Theme
	case "redaction.policy":
		c.Redaction.Policy = def.Redaction.Policy
	case "redaction.entities":
		c.Redaction.Entities = nil
	case "redaction.allowlist":
		c.Redaction.Allowlist = nil
	case "redaction.tags":
		c.Redaction.Tags = nil
	case "redaction.style":
		c.Redaction.Style = ""
	case "redaction.surrogate-guard":
		c.Redaction.SurrogateGuard = ""
	case "redaction.markers":
		c.Redaction.Markers = nil
	case "redaction.markers.enabled":
		if c.Redaction.Markers != nil {
			c.Redaction.Markers.Enabled = nil
			c.clearEmptyRedactionMarkers()
		}
	case "redaction.markers.prefix":
		if c.Redaction.Markers != nil {
			c.Redaction.Markers.Prefix = ""
			c.clearEmptyRedactionMarkers()
		}
	case "redaction.markers.as-is-prefix":
		if c.Redaction.Markers != nil {
			c.Redaction.Markers.AsIsPrefix = ""
			c.clearEmptyRedactionMarkers()
		}
	case "redaction.markers.close":
		if c.Redaction.Markers != nil {
			c.Redaction.Markers.Close = ""
			c.clearEmptyRedactionMarkers()
		}
	case "redaction.markers.escape":
		if c.Redaction.Markers != nil {
			c.Redaction.Markers.Escape = ""
			c.clearEmptyRedactionMarkers()
		}
	case "mouse":
		c.Mouse = def.Mouse
	case "fullscreen-scrollbar":
		c.FullscreenScrollbar = def.FullscreenScrollbar
	case "double-escape-action":
		c.DoubleEscapeAction = def.DoubleEscapeAction
	case "enable-skill-commands":
		c.EnableSkillCommands = def.EnableSkillCommands
	case "scroll-lines":
		c.ScrollLines = def.ScrollLines
	case "tps-window-seconds":
		c.TpsWindowSeconds = def.TpsWindowSeconds
	case "quiet-startup":
		c.QuietStartup = def.QuietStartup
	case "tui-mode":
		c.TuiMode = def.TuiMode
	case "log-level":
		c.LogLevel = def.LogLevel
	case "max-tokens":
		c.MaxTokens = def.MaxTokens
	case "max-steps":
		c.MaxSteps = def.MaxSteps
	case "provider-auto-resume.disable":
		return applyResumeOption(c, "disable", "false")
	case "provider-auto-resume.delay", "provider-auto-resume.max-delay":
		return applyResumeOption(c, strings.TrimPrefix(key, providerResumeKey+"."), "0")
	case "auto-continue-at-usage-limit":
		c.AutoContinueAtUsageLimit = def.AutoContinueAtUsageLimit
	case "session-dir":
		c.SessionDir = ""
	case "http-proxy":
		c.HTTPProxy = def.HTTPProxy
	case "compaction.enabled":
		c.Compaction.Enabled = def.Compaction.Enabled
	case "compaction.reserve-tokens":
		c.Compaction.ReserveTokens = def.Compaction.ReserveTokens
	case "compaction.keep-recent-tokens":
		c.Compaction.KeepRecentTokens = def.Compaction.KeepRecentTokens
	case "compaction.branch-summary":
		c.Compaction.BranchSummary = def.Compaction.BranchSummary
	case "subagent-max-depth":
		c.SubagentMaxDepth = def.SubagentMaxDepth
	case "strict-config":
		c.StrictConfig = def.StrictConfig
	case "default-project-trust":
		c.DefaultProjectTrust = def.DefaultProjectTrust
	case "hide-thinking-block":
		c.HideThinkingBlock = def.HideThinkingBlock
	case "limits.bash-timeout-ms":
		c.Limits.BashTimeoutMS = def.Limits.BashTimeoutMS
	case "limits.bash-max-output-bytes":
		c.Limits.BashMaxOutputBytes = def.Limits.BashMaxOutputBytes
	case "limits.read-max-bytes":
		c.Limits.ReadMaxBytes = def.Limits.ReadMaxBytes
	case "limits.search-max-lines":
		c.Limits.SearchMaxLines = def.Limits.SearchMaxLines
	case "limits.llm-timeout-seconds":
		c.Limits.LLMTimeoutSeconds = def.Limits.LLMTimeoutSeconds
	case "limits.extension-timeout-seconds":
		c.Limits.ExtensionTimeoutSeconds = def.Limits.ExtensionTimeoutSeconds
	case "limits.session-max-tokens":
		c.Limits.SessionMaxTokens = def.Limits.SessionMaxTokens
	case "limits.session-max-cost":
		c.Limits.SessionMaxCost = def.Limits.SessionMaxCost
	case "limits.session-max-duration-seconds":
		c.Limits.SessionMaxDurationSeconds = def.Limits.SessionMaxDurationSeconds
	case "limits.parallel-subagents":
		c.Limits.ParallelSubagents = def.Limits.ParallelSubagents
	case "limits.bash-memory-mb":
		c.Limits.BashMemoryMB = def.Limits.BashMemoryMB
	case "limits.bash-process-max":
		c.Limits.BashProcessMax = def.Limits.BashProcessMax
	case "limits.bash-file-size-mb":
		c.Limits.BashFileSizeMB = def.Limits.BashFileSizeMB
	default:
		if handled, err := unsetExtendedSetupKey(c, key); handled {
			return err
		}
		return fmt.Errorf("unknown configuration key %q", key)
	}
	return nil
}

func (c *Config) clearEmptyRedactionMarkers() {
	m := c.Redaction.Markers
	if m == nil {
		return
	}
	if m.Enabled == nil && m.Prefix == "" && m.AsIsPrefix == "" && m.Close == "" && m.Escape == "" {
		c.Redaction.Markers = nil
	}
}

func setupThemeAllowed(name string, themes []string) bool {
	for _, theme := range themes {
		if theme == name {
			return true
		}
	}
	return false
}

// ManagedModeError reports a managed-policy cap conflict for a mode.
func ManagedModeError(mode string) string {
	p, err := policy.Load()
	if err != nil {
		return "error: " + err.Error()
	}
	if p != nil {
		if capped := p.CapMode(mode); capped != mode {
			return fmt.Sprintf("error: managed policy caps permission mode to %s", capped)
		}
	}
	return ""
}

// ScrollLineChoices returns the allowed scroll-lines values as strings.
func ScrollLineChoices() []string {
	choices := make([]string, 0, MaxScrollLines-MinScrollLines+1)
	for n := MinScrollLines; n <= MaxScrollLines; n++ {
		choices = append(choices, strconv.Itoa(n))
	}
	return choices
}

func ParseBool(key, raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "on", "enable", "enabled":
		return true, nil
	case "false", "0", "no", "off", "disable", "disabled":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false", key)
	}
}

// ParseInt parses a signed integer with a lower bound.
func ParseInt(key, raw string, min int, nonNegative bool) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < min {
		if nonNegative {
			return 0, fmt.Errorf("%s must be a non-negative integer", key)
		}
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return n, nil
}

// ParseFloat parses a non-negative float.
func ParseFloat(key, raw string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%s must be a non-negative number", key)
	}
	return v, nil
}

// ParseEnum normalizes raw to one of allowed (case-insensitive).
func ParseEnum(key, raw string, allowed []string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	for _, a := range allowed {
		if v == strings.ToLower(a) {
			return a, nil
		}
	}
	return "", fmt.Errorf("%s must be %s", key, strings.Join(allowed, ", "))
}

// SplitList splits a comma-separated list; none/-/empty yield nil.
func SplitList(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || trimmed == "-" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(trimmed, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ParseRedactionTags parses literal:TAG or key=value lists into a tag map.
func ParseRedactionTags(raw string) map[string]string {
	items := SplitList(raw)
	if len(items) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, part := range items {
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			k, v, ok = strings.Cut(part, "=")
		}
		if !ok {
			k, v = part, "CUSTOM"
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "" {
			continue
		}
		if v == "" {
			v = "CUSTOM"
		}
		out[k] = strings.ToUpper(v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// FormatRedactionTags formats a redaction tag map in stable order.
func FormatRedactionTags(tags map[string]string) string {
	if len(tags) == 0 {
		return ""
	}
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+":"+tags[k])
	}
	return strings.Join(parts, ",")
}

// EOF: "setup_flow.go"
