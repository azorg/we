// File: "source.go"

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/pkg/proxy"
)

// MenuSource implements menu.Source, menu.Selector and menu.Actioner for the
// schema-addressed we configuration tree.
type MenuSource struct {
	// Themes lists the available TUI themes for config:theme choices. When
	// empty, the sorted built-in theme names are used.
	Themes []string

	// Workspace overrides the workspace used by permissions and trust
	// operations when non-empty (default: current working directory).
	Workspace string

	svc *Service
}

// NewMenuSource returns a Source bound to svc (default service when nil).
func NewMenuSource(svc *Service) *MenuSource {
	if svc == nil {
		svc = NewService("")
	}
	return &MenuSource{svc: svc, Themes: DefaultThemeChoices()}
}

var (
	_ menu.Source   = (*MenuSource)(nil)
	_ menu.Selector = (*MenuSource)(nil)
	_ menu.Actioner = (*MenuSource)(nil)
)

// Service returns the underlying configuration service.
func (s *MenuSource) Service() *Service {
	if s == nil {
		return nil
	}
	return s.svc
}

// SetThemes overrides the theme choices returned by the source.
func (s *MenuSource) SetThemes(themes []string) {
	if s == nil {
		return
	}
	if len(themes) == 0 {
		s.Themes = DefaultThemeChoices()
		return
	}
	s.Themes = append([]string(nil), themes...)
}

func (s *MenuSource) service() *Service {
	if s == nil || s.svc == nil {
		return NewService("")
	}
	return s.svc
}

func (s *MenuSource) dir() string {
	svc := s.service()
	if strings.TrimSpace(svc.Dir) != "" {
		return svc.Dir
	}
	return DefaultDir()
}

func (s *MenuSource) workspace() string {
	if s != nil && strings.TrimSpace(s.Workspace) != "" {
		return strings.TrimSpace(s.Workspace)
	}
	return ""
}

func (s *MenuSource) themes() []string {
	if s != nil && len(s.Themes) > 0 {
		out := append([]string(nil), s.Themes...)
		sort.Strings(out)
		return out
	}
	return DefaultThemeChoices()
}

func (s *MenuSource) keybindingsPath() string {
	return KeybindingsPathForDir(s.dir())
}

func splitMenuPath(path string) (string, string, error) {
	path = menu.NormalizeToken(path)
	if path == "" {
		return "", "", errors.New("config: empty menu path")
	}
	branch, rest, ok := strings.Cut(path, ":")
	if !ok || strings.TrimSpace(branch) == "" {
		return "", "", fmt.Errorf("config: invalid menu path %q (want <branch>:<path>)", path)
	}
	if _, ok := BranchFiles[branch]; !ok {
		return "", "", fmt.Errorf("config: unknown branch %q in path %q", branch, path)
	}
	return branch, rest, nil
}

// Get returns the effective display value for a menu option path. Sensitive
// leaves never return secret values.
func (s *MenuSource) Get(path string) (string, error) {
	branch, rest, err := splitMenuPath(path)
	if err != nil {
		return "", err
	}
	switch branch {
	case BranchConfig:
		return s.getConfig(rest)
	case BranchModels:
		return s.getModels(rest)
	case BranchKeys:
		return s.getKeybinding(rest)
	case BranchMCP:
		return s.getMCP(rest)
	case BranchPermissions:
		return s.getPermissions(rest)
	case BranchTrust:
		return s.getTrust(rest)
	case BranchAuth:
		return s.getAuth(rest)
	case BranchRedaction:
		return s.getRedaction(rest)
	default:
		return "", fmt.Errorf("config: unknown branch %q", branch)
	}
}

// Set validates and applies value to a menu path through the domain service.
func (s *MenuSource) Set(path, value string) error {
	branch, rest, err := splitMenuPath(path)
	if err != nil {
		return err
	}
	switch branch {
	case BranchConfig:
		return s.setConfig(rest, value)
	case BranchModels:
		return s.setModels(rest, value)
	case BranchKeys:
		return s.setKeybinding(rest, value)
	case BranchMCP:
		return s.setMCP(rest, value)
	case BranchPermissions:
		return s.setPermissions(rest, value)
	case BranchTrust:
		return s.setTrust(rest, value)
	case BranchAuth:
		return s.setAuth(rest, value)
	case BranchRedaction:
		return s.setRedaction(rest, value)
	default:
		return fmt.Errorf("config: unknown branch %q", branch)
	}
}

// Unset resets an option to its default value or clears it.
func (s *MenuSource) Unset(path string) error {
	branch, rest, err := splitMenuPath(path)
	if err != nil {
		return err
	}
	switch branch {
	case BranchConfig:
		return s.unsetConfig(rest)
	case BranchModels:
		return s.unsetModels(rest)
	case BranchKeys:
		return s.unsetKeybinding(rest)
	case BranchMCP:
		return s.unsetMCP(rest)
	case BranchPermissions:
		return s.unsetPermissions(rest)
	case BranchTrust:
		return s.unsetTrust(rest)
	case BranchAuth:
		return s.unsetAuth(rest)
	case BranchRedaction:
		return s.unsetRedaction(rest)
	default:
		return fmt.Errorf("config: unknown branch %q", branch)
	}
}

// Choices returns candidate values for an option or selection path.
func (s *MenuSource) Choices(path string) ([]menu.Choice, error) {
	branch, rest, err := splitMenuPath(path)
	if err != nil {
		return nil, err
	}
	switch branch {
	case BranchConfig:
		return s.configChoices(rest)
	case BranchModels:
		return s.modelChoices(rest)
	case BranchKeys:
		return s.keyChoices(rest)
	case BranchMCP:
		return s.mcpChoices(rest)
	case BranchPermissions:
		return s.permissionChoices(rest)
	case BranchTrust:
		return s.trustChoices(rest)
	case BranchAuth:
		return s.authChoices(rest)
	case BranchRedaction:
		return s.redactionChoices(rest)
	default:
		return nil, fmt.Errorf("config: unknown branch %q", branch)
	}
}

// Select is the menu.Selector port. Configuration leaves are edited through
// Set; selection is reserved for non-configuration action menus such as /model.
func (s *MenuSource) Select(path, value string) (string, error) {
	branch, rest, err := splitMenuPath(path)
	if err != nil {
		return "", err
	}
	return "", fmt.Errorf("config: selection is not supported for %s:%s (use set for configuration leaves)", branch, rest)
}

// RunAction implements menu.Actioner for no-argument branch operations.
func (s *MenuSource) RunAction(path string) (string, error) {
	return s.RunActionArgs(path, nil)
}

// RunActionArgs executes a branch operation with optional arguments.
func (s *MenuSource) RunActionArgs(path string, args []string) (string, error) {
	branch, rest, err := splitMenuPath(path)
	if err != nil {
		return "", err
	}
	switch branch {
	case BranchConfig:
		return s.runConfigAction(rest, args)
	case BranchModels:
		return s.runModelsAction(rest, args)
	case BranchKeys:
		return s.runKeysAction(rest, args)
	case BranchMCP:
		return s.runMCPAction(rest, args)
	case BranchPermissions:
		return s.runPermissionsAction(rest, args)
	case BranchTrust:
		return s.runTrustAction(rest, args)
	case BranchAuth:
		return s.runAuthAction(rest, args)
	case BranchRedaction:
		return s.runRedactionAction(rest, args)
	default:
		return "", fmt.Errorf("config: unknown branch %q", branch)
	}
}

func choiceValues(values []string) []menu.Choice {
	out := make([]menu.Choice, 0, len(values))
	for _, v := range values {
		out = append(out, menu.Choice{Value: v, Label: v})
	}
	return out
}

func markCurrentChoices(choices []menu.Choice, current string) []menu.Choice {
	for i := range choices {
		if choices[i].Value == current {
			choices[i].Current = true
		}
	}
	return choices
}

func (s *MenuSource) choiceList(values []string, current string) []menu.Choice {
	return markCurrentChoices(choiceValues(values), current)
}

var configScalarKeys = map[string]bool{
	"provider-auto-resume.disable": true, "provider-auto-resume.delay": true, "provider-auto-resume.max-delay": true,
	"ui.lang": true, "permission-mode": true, "theme": true,
	"redaction.policy": true, "redaction.entities": true, "redaction.allowlist": true,
	"redaction.tags": true, "redaction.style": true,
	"redaction.surrogate-guard": true,
	"redaction.markers.enabled": true, "redaction.markers.prefix": true,
	"redaction.markers.as-is-prefix": true,
	"redaction.markers.close":        true, "redaction.markers.escape": true,
	"mouse": true, "fullscreen-scrollbar": true, "double-escape-action": true,
	"enable-skill-commands": true, "scroll-lines": true, "tps-window-seconds": true,
	"quiet-startup": true, "tui-mode": true, "log-level": true,
	"max-tokens": true, "max-steps": true, "auto-continue-at-usage-limit": true,
	"session-dir": true, "sessionDir": true, "sessions.dir": true, "paths.sessionDir": true,
	"compaction.enabled": true, "compaction.reserve-tokens": true,
	"compaction.keep-recent-tokens": true, "compaction.branch-summary": true,
	"compaction.reserveTokens": true, "compaction.keepRecentTokens": true, "compaction.branchSummary": true,
	"sessions.compaction.enabled": true, "sessions.compaction.reserveTokens": true,
	"sessions.compaction.keepRecentTokens": true,
	"sessions.branchSummary.enabled":       true, "sessions.branchSummary.reserveTokens": true,
	"sessions.branchSummary.keepRecentTokens": true, "sessions.branchSummary.skipPrompt": true,
	"branchSummary.enabled": true, "branchSummary.reserveTokens": true,
	"branchSummary.keepRecentTokens": true, "branchSummary.skipPrompt": true,
	"subagent-max-depth": true, "strict-config": true, "default-project-trust": true,
	"hide-thinking-block": true,
	"output.level":        true, "output.thinking": true, "output.tools": true,
	"output.timings": true, "output.preview-lines": true,
	"output.thinking-lines": true, "output.expand-all": true,
	"http-proxy":             true,
	"limits.bash-timeout-ms": true, "limits.bash-max-output-bytes": true,
	"limits.read-max-bytes": true, "limits.search-max-lines": true,
	"limits.llm-timeout-seconds": true, "limits.extension-timeout-seconds": true,
	"limits.session-max-tokens": true, "limits.session-max-cost": true,
	"limits.session-max-duration-seconds": true, "limits.parallel-subagents": true,
	"limits.bash-memory-mb": true, "limits.bash-process-max": true,
	"limits.bash-file-size-mb": true,
	"defaultProvider":          true, "defaultThinkingLevel": true,
	"thinkingBudgets": true, "modelThinkingLevels": true, "enabledModels": true,
	"tools.defaultTools": true, "tools.allow": true, "tools.deny": true, "tools.expandHome": true, "defaultTools": true,
	"extensions.dir": true, "extensions.paths": true, "extensions.sources": true,
	"extensions.catalogs": true, "extensions.enabled": true, "extensions.disabled": true,
	"extensions.defaultPermissions": true,
	"paths.extensionDir":            true, "paths.agentDir": true,
	"retry.enabled": true, "retry.maxRetries": true, "retry.baseDelayMs": true,
	"retry.maxDelayMs": true, "retry.maxAgentDelayMs": true,
	"retry.provider.timeoutMs": true, "retry.provider.maxRetries": true,
	"retry.provider.maxRetryDelayMs": true,
	"timeout.requestMs":              true, "timeout.connectMs": true, "timeout.idleMs": true,
	"timeout.headerMaxMs": true,
	"offline":             true, "telemetry": true,
	"steeringMode": true, "followUpMode": true, "externalEditor": true, "treeFilterMode": true,
	"fullscreenExitOutput": true, "fullscreenCopyOnSelect": true, "fullscreenWheelScrollLines": true,
	"editorPaddingX": true, "outputPad": true, "autocompleteMaxVisible": true,
	"showHardwareCursor": true, "clearOnShrink": true, "showTerminalProgress": true,
	"shellPath": true, "shellCommandPrefix": true, "httpIdleTimeoutMs": true,
	"showImages": true, "images.autoResize": true, "images.blockImages": true,
	"markdown.codeBlockIndent": true, "markdown.mermaid": true,
	"terminal.showImages": true, "terminal.imageWidthCells": true,
	"terminal.clearOnShrink": true, "terminal.showTerminalProgress": true,
	"terminal.hyperlinks": true, "terminal.images": true, "terminal.trueColor": true,
	"packages": true, "skills": true, "prompts": true, "themes": true,
}

// ConfigOptionKeys returns the sorted list of config.yaml option keys the
// menu source can read, set and unset. Keys are branch-relative (for example
// "theme" or "ui.lang"), matching the "<path>" of /config and we config.
func ConfigOptionKeys() []string {
	out := make([]string, 0, len(configScalarKeys))
	for key := range configScalarKeys {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func (s *MenuSource) getConfig(key string) (string, error) {
	if !configScalarKeys[key] {
		return "", fmt.Errorf("config: unknown configuration option %q", key)
	}
	cfg, err := s.service().Load()
	if err != nil {
		return "", err
	}
	if key == "http-proxy" {
		return proxy.Redact(cfg.HTTPProxy), nil
	}
	return SetupConfigValue(cfg, key), nil
}

func (s *MenuSource) validateConfigEdit(key string) error {
	if !configScalarKeys[key] {
		return fmt.Errorf("config: unknown configuration option %q", key)
	}
	if strings.HasPrefix(key, providerResumeKey+".") && isProjectConfigEdit(s.workspace(), s.service().Path) {
		return fmt.Errorf("config: %s is user-only", providerResumeKey)
	}
	return nil
}

func (s *MenuSource) setConfig(key, value string) error {
	if err := s.validateConfigEdit(key); err != nil {
		return err
	}
	themes := s.themes()
	_, err := s.service().Update(func(c *Config) error {
		return ApplySetupKey(c, key, value, themes)
	})
	return err
}

func (s *MenuSource) unsetConfig(key string) error {
	if err := s.validateConfigEdit(key); err != nil {
		return err
	}
	_, err := s.service().Update(func(c *Config) error {
		return UnsetSetupKey(c, key)
	})
	return err
}

func (s *MenuSource) configChoices(key string) ([]menu.Choice, error) {
	if !configScalarKeys[key] {
		return nil, fmt.Errorf("config: unknown configuration option %q", key)
	}
	values, err := s.configChoiceValues(key)
	if err != nil {
		return nil, err
	}
	current := ""
	if cfg, lerr := s.service().Load(); lerr == nil {
		current = SetupConfigValue(cfg, key)
	}
	return s.choiceList(values, current), nil
}

func (s *MenuSource) configChoiceValues(key string) ([]string, error) {
	switch key {
	case "theme":
		return s.themes(), nil
	case "ui.lang":
		return []string{"auto", "ru", "en"}, nil
	case "permission-mode":
		return []string{"chat", "ask", "read-all", "accept-edits", "full-access", "all"}, nil
	case "tui-mode":
		return []string{"fullscreen", "regular"}, nil
	case "quiet-startup":
		return []string{"false", "true", "header"}, nil
	case "fullscreen-scrollbar":
		return []string{"auto", "always", "hidden"}, nil
	case "double-escape-action":
		return []string{"tree", "fork", "none"}, nil
	case "log-level":
		return []string{"debug", "info", "warn", "error"}, nil
	case "default-project-trust":
		return []string{"ask", "trusted", "denied"}, nil
	case "redaction.policy":
		return []string{"ask", "mask", "send"}, nil
	case "redaction.style":
		return []string{"placeholder", "surrogate"}, nil
	case "redaction.surrogate-guard":
		return []string{"auto", "off", "warn", "reject"}, nil
	case "defaultThinkingLevel":
		return []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}, nil
	case "output.level":
		return []string{"quiet", "normal", "verbose", "debug"}, nil
	case "output.thinking", "output.tools":
		return []string{"inherit", "hidden", "head", "full"}, nil
	case "output.timings":
		return []string{"off", "steps", "steps+tools", "full"}, nil
	case "steeringMode", "followUpMode":
		return []string{"one-at-a-time", "all"}, nil
	case "treeFilterMode":
		return []string{"default", "no-tools", "user-only", "labeled-only", "all"}, nil
	case "fullscreenExitOutput":
		return []string{"transcript", "resume-hint"}, nil
	case "markdown.mermaid":
		return []string{"off", "final", "streaming"}, nil
	case "terminal.hyperlinks", "terminal.trueColor":
		return []string{"auto", "true", "false"}, nil
	case "terminal.images":
		return []string{"auto", "kitty", "iterm2", "false"}, nil
	case "fullscreenWheelScrollLines":
		return []string{"auto"}, nil
	case "editorPaddingX":
		return []string{"0", "1", "2", "3"}, nil
	case "outputPad":
		return []string{"0", "1"}, nil
	case "autocompleteMaxVisible":
		out := make([]string, 0, MaxAutocompleteMaxVisible-MinAutocompleteMaxVisible+1)
		for n := MinAutocompleteMaxVisible; n <= MaxAutocompleteMaxVisible; n++ {
			out = append(out, strconv.Itoa(n))
		}
		return out, nil
	case "scroll-lines":
		return ScrollLineChoices(), nil
	case "tps-window-seconds":
		out := make([]string, 0, MaxTpsWindowSeconds-MinTpsWindowSeconds+1)
		for n := MinTpsWindowSeconds; n <= MaxTpsWindowSeconds; n++ {
			out = append(out, strconv.Itoa(n))
		}
		return out, nil
	}
	if configBoolKeys[key] {
		return []string{"true", "false"}, nil
	}
	return nil, nil
}

var configBoolKeys = map[string]bool{
	"provider-auto-resume.disable": true,
	"redaction.policy":             true, "redaction.markers.enabled": true, "mouse": true,
	"enable-skill-commands": true, "auto-continue-at-usage-limit": true,
	"compaction.enabled": true, "compaction.branch-summary": true, "compaction.branchSummary": true,
	"sessions.compaction.enabled":    true,
	"sessions.branchSummary.enabled": true, "sessions.branchSummary.skipPrompt": true,
	"branchSummary.enabled": true, "branchSummary.skipPrompt": true,
	"strict-config": true, "hide-thinking-block": true, "output.expand-all": true,
	"offline": true, "telemetry": true, "fullscreenCopyOnSelect": true,
	"showHardwareCursor": true, "clearOnShrink": true, "showTerminalProgress": true,
	"showImages": true, "images.autoResize": true, "images.blockImages": true,
	"retry.enabled": true, "terminal.showImages": true, "terminal.clearOnShrink": true,
	"terminal.showTerminalProgress": true,
}

func (s *MenuSource) runConfigAction(op string, args []string) (string, error) {
	switch op {
	case "show":
		cfg, err := s.service().Load()
		if err != nil {
			return "", err
		}
		data, err := Render(cfg, "yaml", false)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	case "validate":
		cfg, err := s.service().Load()
		if err != nil {
			return "", err
		}
		if err := cfg.Validate(); err != nil {
			return "", err
		}
		return "configuration valid", nil
	case "reload":
		cfg, err := s.service().Load()
		if err != nil {
			return "", err
		}
		if err := cfg.Validate(); err != nil {
			return "", err
		}
		return "configuration reloaded", nil
	default:
		return "", fmt.Errorf("config: unknown operation %q", op)
	}
}

// ---- models.yaml ----

var providerFieldKinds = map[string]string{
	"api": "string", "base-url": "string", "auth-ref": "string",
	"api-key-env": "string", "proxy": "string", "tls-insecure": "bool",
	"headers": "map",
}

var modelFieldKinds = map[string]string{
	"name": "string", "api": "string", "base-url": "string", "auth-ref": "string",
	"api-key-env": "string", "proxy": "string", "headers": "map", "context-window": "tokens",
	"max-tokens": "tokens", "input": "list", "output": "list",
	"thinking": "bool", "tools": "bool", "tls-insecure": "bool", "compat": "map",
	"input-cost": "float", "output-cost": "float", "cache-read-cost": "float",
	"cache-write-cost": "float", "currency": "string", "power-watts": "float",
	"energy-price-kwh": "float", "energy-j-per-token": "float",
}

func matchKnownSuffix(tail string, kinds map[string]string) (string, string, bool) {
	var best string
	for field := range kinds {
		if strings.HasSuffix(tail, "."+field) && len(field) > len(best) {
			best = field
		}
	}
	if best == "" {
		return "", "", false
	}
	name := strings.TrimSuffix(tail, "."+best)
	if name == "" {
		return "", "", false
	}
	return name, best, true
}

func parseModelFieldPath(rest string) (provider, model, field string, ok bool) {
	if !strings.HasPrefix(rest, "providers.") {
		return "", "", "", false
	}
	tail := strings.TrimPrefix(rest, "providers.")
	if idx := strings.Index(tail, ".models."); idx >= 0 {
		provider = tail[:idx]
		modelTail := tail[idx+len(".models."):]
		id, field, found := matchKnownSuffix(modelTail, modelFieldKinds)
		if !found || provider == "" || id == "" {
			return "", "", "", false
		}
		return provider, id, field, true
	}
	name, field, found := matchKnownSuffix(tail, providerFieldKinds)
	if !found || name == "" {
		return "", "", "", false
	}
	return name, "", field, true
}

func parseProviderEntryPath(rest string) (provider, sub string, ok bool) {
	if !strings.HasPrefix(rest, "providers.") {
		return "", "", false
	}
	tail := strings.TrimPrefix(rest, "providers.")
	if tail == "" {
		return "", "", false
	}
	if idx := strings.Index(tail, ".models."); idx >= 0 {
		id := tail[idx+len(".models."):]
		if id == "" {
			return "", "", false
		}
		return tail[:idx], "models." + id, true
	}
	if strings.HasSuffix(tail, ".models") {
		return strings.TrimSuffix(tail, ".models"), "models", true
	}
	if _, _, found := matchKnownSuffix(tail, providerFieldKinds); found {
		return "", "", false
	}
	return tail, "entry", true
}

func (s *MenuSource) getModels(rest string) (string, error) {
	switch rest {
	case "default-model", "default-ref", "last-model":
		cfg, err := s.service().Load()
		if err != nil {
			return "", err
		}
		switch rest {
		case "default-model":
			return cfg.DefaultModel, nil
		case "default-ref":
			return cfg.DefaultRef, nil
		default:
			return cfg.LastModel, nil
		}
	case "providers":
		cfg, err := s.service().Load()
		if err != nil {
			return "", err
		}
		return strings.Join(cfg.ProviderNames(), ", "), nil
	}
	if provider, model, field, ok := parseModelFieldPath(rest); ok {
		cfg, err := s.service().Load()
		if err != nil {
			return "", err
		}
		if model == "" {
			return getProviderField(cfg, provider, field)
		}
		return getModelFieldCfg(cfg, provider, model, field)
	}
	if provider, sub, ok := parseProviderEntryPath(rest); ok {
		cfg, err := s.service().Load()
		if err != nil {
			return "", err
		}
		return getModelEntrySummary(cfg, provider, sub)
	}
	return "", fmt.Errorf("config: unknown models path %q", rest)
}

func getProviderField(cfg Config, provider, field string) (string, error) {
	p, ok := cfg.Providers[provider]
	if !ok {
		return "", fmt.Errorf("config: unknown provider %q", provider)
	}
	switch field {
	case "api":
		return p.API, nil
	case "base-url":
		return p.BaseURL, nil
	case "auth-ref":
		return p.AuthRef, nil
	case "api-key-env":
		return p.APIKeyEnv, nil
	case "proxy":
		return proxy.Redact(p.Proxy), nil
	case "tls-insecure":
		return strconv.FormatBool(p.TLSInsecure), nil
	case "headers":
		return "", nil
	default:
		return "", fmt.Errorf("config: unknown provider field %q", field)
	}
}

func getModelFieldCfg(cfg Config, provider, model, field string) (string, error) {
	p, ok := cfg.Providers[provider]
	if !ok {
		return "", fmt.Errorf("config: unknown provider %q", provider)
	}
	m, ok := p.Models[model]
	if !ok {
		return "", fmt.Errorf("config: unknown model %q in provider %q", model, provider)
	}
	return formatModelField(m, field)
}

func providerSummary(name string, p Provider) string {
	models := make([]string, 0, len(p.Models))
	for id := range p.Models {
		models = append(models, id)
	}
	sort.Strings(models)
	return fmt.Sprintf("%s api=%s models=%s", name, p.API, strings.Join(models, ","))
}

func getModelEntrySummary(cfg Config, provider, sub string) (string, error) {
	p, ok := cfg.Providers[provider]
	if !ok {
		return "", fmt.Errorf("config: unknown provider %q", provider)
	}
	if sub == "entry" {
		return providerSummary(provider, p), nil
	}
	if sub == "models" {
		ids := make([]string, 0, len(p.Models))
		for id := range p.Models {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		return strings.Join(ids, ", "), nil
	}
	id := strings.TrimPrefix(sub, "models.")
	m, ok := p.Models[id]
	if !ok {
		return "", fmt.Errorf("config: unknown model %q in provider %q", id, provider)
	}
	parts := []string{
		"name=" + m.Name, "context-window=" + strconv.Itoa(m.ContextWindow),
		"max-tokens=" + strconv.Itoa(m.MaxTokens),
	}
	return provider + "/" + id + " " + strings.Join(parts, " "), nil
}

func formatModelField(m Model, field string) (string, error) {
	switch field {
	case "name":
		return m.Name, nil
	case "api":
		return m.API, nil
	case "base-url":
		return m.BaseURL, nil
	case "auth-ref":
		return m.AuthRef, nil
	case "api-key-env":
		return m.APIKeyEnv, nil
	case "proxy":
		return proxy.Redact(m.Proxy), nil
	case "tls-insecure":
		return strconv.FormatBool(m.TLSInsecure), nil
	case "headers":
		return "", nil
	case "context-window":
		return strconv.Itoa(m.ContextWindow), nil
	case "max-tokens":
		return strconv.Itoa(m.MaxTokens), nil
	case "input":
		return strings.Join(m.Input, ","), nil
	case "output":
		return strings.Join(m.Output, ","), nil
	case "thinking":
		return strconv.FormatBool(m.Thinking), nil
	case "tools":
		return strconv.FormatBool(m.Tools), nil
	case "compat":
		return formatStringMap(m.Compat), nil
	case "input-cost":
		return strconv.FormatFloat(m.InputCost, 'f', -1, 64), nil
	case "output-cost":
		return strconv.FormatFloat(m.OutputCost, 'f', -1, 64), nil
	case "cache-read-cost":
		return strconv.FormatFloat(m.CacheReadCost, 'f', -1, 64), nil
	case "cache-write-cost":
		return strconv.FormatFloat(m.CacheWriteCost, 'f', -1, 64), nil
	case "currency":
		return m.Currency, nil
	case "power-watts":
		return strconv.FormatFloat(m.PowerWatts, 'f', -1, 64), nil
	case "energy-price-kwh":
		return strconv.FormatFloat(m.EnergyPriceKWh, 'f', -1, 64), nil
	case "energy-j-per-token":
		return strconv.FormatFloat(m.EnergyJPerToken, 'f', -1, 64), nil
	default:
		return "", fmt.Errorf("config: unknown model field %q", field)
	}
}

func formatStringMap(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+m[k])
	}
	return strings.Join(parts, ",")
}

func parseStringMap(raw string) (map[string]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || trimmed == "-" {
		return nil, nil
	}
	out := map[string]string{}
	parts := strings.FieldsFunc(trimmed, func(r rune) bool { return r == ',' || r == ';' || r == '\n' })
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return nil, fmt.Errorf("expected key=value, got %q", part)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "" {
			return nil, fmt.Errorf("empty key in %q", part)
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func (s *MenuSource) setModels(rest, value string) error {
	value = strings.TrimSpace(value)
	switch rest {
	case "default-model":
		_, err := s.service().Update(func(c *Config) error {
			return c.SetDefaultModel(value)
		})
		return err
	case "default-ref":
		return errors.New("config: default-ref is managed by default-model and model operations")
	case "last-model":
		return errors.New("config: last-model is managed by /model selection")
	}
	if provider, model, field, ok := parseModelFieldPath(rest); ok {
		if model == "" {
			return s.setProviderField(provider, field, value)
		}
		return s.setModelFieldValue(provider, model, field, value)
	}
	return fmt.Errorf("config: unknown or non-editable models path %q", rest)
}

func (s *MenuSource) setProviderField(provider, field, value string) error {
	_, err := s.service().Update(func(c *Config) error {
		p, ok := c.Providers[provider]
		if !ok {
			return fmt.Errorf("config: unknown provider %q", provider)
		}
		switch field {
		case "api":
			p.API = value
		case "base-url":
			p.BaseURL = value
		case "auth-ref":
			p.AuthRef = value
		case "api-key-env":
			p.APIKeyEnv = value
		case "proxy":
			raw := strings.TrimSpace(value)
			if raw != "" {
				if _, perr := proxy.Parse(raw); perr != nil {
					return fmt.Errorf("config: provider %q: invalid proxy: %w", provider, perr)
				}
			}
			p.Proxy = raw
		case "tls-insecure":
			b, berr := ParseBool(field, value)
			if berr != nil {
				return berr
			}
			p.TLSInsecure = b
		case "headers":
			m, err := parseStringMap(value)
			if err != nil {
				return err
			}
			p.Headers = m
		default:
			return fmt.Errorf("config: unknown provider field %q", field)
		}
		return c.UpdateProvider(provider, p)
	})
	if err != nil {
		return err
	}
	if cfg, lerr := s.service().Load(); lerr == nil {
		if p, ok := cfg.Providers[provider]; ok && providerFieldEmpty(p, field) {
			modelsPath := ModelsPathFor(s.service().FilePath())
			_ = withConfigLock(modelsPath, func() error {
				return removeKeyPathParts(modelsPath, "providers", provider, field)
			})
		}
	}
	return nil
}

func providerFieldEmpty(p Provider, field string) bool {
	switch field {
	case "base-url":
		return p.BaseURL == ""
	case "auth-ref":
		return p.AuthRef == ""
	case "api-key-env":
		return p.APIKeyEnv == ""
	case "proxy":
		return p.Proxy == ""
	case "tls-insecure":
		return !p.TLSInsecure
	case "headers":
		return len(p.Headers) == 0
	default:
		return false
	}
}

func (s *MenuSource) setModelFieldValue(provider, model, field, value string) error {
	_, err := s.service().Update(func(c *Config) error {
		p, ok := c.Providers[provider]
		if !ok {
			return fmt.Errorf("config: unknown provider %q", provider)
		}
		m, ok := p.Models[model]
		if !ok {
			return fmt.Errorf("config: unknown model %q in provider %q", model, provider)
		}
		if err := applyModelField(&m, field, value); err != nil {
			if field == "proxy" {
				return fmt.Errorf("config: provider %q model %q: %w", provider, model, err)
			}
			return err
		}
		return c.UpdateModel(provider, model, m)
	})
	if err != nil {
		return err
	}
	if cfg, lerr := s.service().Load(); lerr == nil {
		if p, ok := cfg.Providers[provider]; ok {
			if m, ok := p.Models[model]; ok && modelFieldEmpty(m, field) {
				modelsPath := ModelsPathFor(s.service().FilePath())
				_ = withConfigLock(modelsPath, func() error {
					return removeKeyPathParts(modelsPath, "providers", provider, "models", model, field)
				})
			}
		}
	}
	return nil
}

func modelFieldEmpty(m Model, field string) bool {
	switch field {
	case "name", "api", "base-url", "auth-ref", "api-key-env", "proxy", "currency":
		switch field {
		case "name":
			return m.Name == ""
		case "api":
			return m.API == ""
		case "base-url":
			return m.BaseURL == ""
		case "auth-ref":
			return m.AuthRef == ""
		case "api-key-env":
			return m.APIKeyEnv == ""
		case "proxy":
			return m.Proxy == ""
		case "currency":
			return m.Currency == ""
		}
	case "headers":
		return len(m.Headers) == 0
	case "compat":
		return len(m.Compat) == 0
	case "context-window":
		return m.ContextWindow == 0
	case "max-tokens":
		return m.MaxTokens == 0
	case "input":
		return len(m.Input) == 0
	case "output":
		return len(m.Output) == 0
	case "thinking":
		return !m.Thinking
	case "tools":
		return !m.Tools
	case "tls-insecure":
		return !m.TLSInsecure
	case "input-cost":
		return m.InputCost == 0
	case "output-cost":
		return m.OutputCost == 0
	case "cache-read-cost":
		return m.CacheReadCost == 0
	case "cache-write-cost":
		return m.CacheWriteCost == 0
	case "power-watts":
		return m.PowerWatts == 0
	case "energy-price-kwh":
		return m.EnergyPriceKWh == 0
	case "energy-j-per-token":
		return m.EnergyJPerToken == 0
	}
	return false
}

func applyModelField(m *Model, field, value string) error {
	switch field {
	case "name":
		m.Name = value
	case "api":
		m.API = value
	case "base-url":
		m.BaseURL = value
	case "auth-ref":
		m.AuthRef = value
	case "api-key-env":
		m.APIKeyEnv = value
	case "proxy":
		raw := strings.TrimSpace(value)
		if raw != "" {
			if _, perr := proxy.Parse(raw); perr != nil {
				return perr
			}
		}
		m.Proxy = raw
	case "headers":
		mm, err := parseStringMap(value)
		if err != nil {
			return err
		}
		m.Headers = mm
	case "context-window":
		n, err := ParseTokenCount(value)
		if err != nil {
			return fmt.Errorf("config: context-window: %w", err)
		}
		m.ContextWindow = n
	case "max-tokens":
		n, err := ParseTokenCount(value)
		if err != nil {
			return fmt.Errorf("config: max-tokens: %w", err)
		}
		m.MaxTokens = n
	case "input":
		m.Input = SplitList(value)
	case "output":
		m.Output = SplitList(value)
	case "thinking":
		b, err := ParseBool(field, value)
		if err != nil {
			return err
		}
		m.Thinking = b
	case "tools":
		b, err := ParseBool(field, value)
		if err != nil {
			return err
		}
		m.Tools = b
	case "tls-insecure":
		b, err := ParseBool(field, value)
		if err != nil {
			return err
		}
		m.TLSInsecure = b
	case "compat":
		mm, err := parseStringMap(value)
		if err != nil {
			return err
		}
		m.Compat = mm
	case "input-cost", "output-cost", "cache-read-cost", "cache-write-cost",
		"power-watts", "energy-price-kwh", "energy-j-per-token":
		v, err := ParseFloat(field, value)
		if err != nil {
			return err
		}
		switch field {
		case "input-cost":
			m.InputCost = v
		case "output-cost":
			m.OutputCost = v
		case "cache-read-cost":
			m.CacheReadCost = v
		case "cache-write-cost":
			m.CacheWriteCost = v
		case "power-watts":
			m.PowerWatts = v
		case "energy-price-kwh":
			m.EnergyPriceKWh = v
		case "energy-j-per-token":
			m.EnergyJPerToken = v
		}
	case "currency":
		v, err := NormalizeCurrency(value)
		if err != nil {
			return err
		}
		m.Currency = v
	default:
		return fmt.Errorf("config: unknown model field %q", field)
	}
	return nil
}

func resetModelField(m *Model, field string) error {
	switch field {
	case "name", "api", "base-url", "auth-ref", "api-key-env", "proxy", "currency":
		switch field {
		case "name":
			m.Name = ""
		case "api":
			m.API = ""
		case "base-url":
			m.BaseURL = ""
		case "auth-ref":
			m.AuthRef = ""
		case "api-key-env":
			m.APIKeyEnv = ""
		case "proxy":
			m.Proxy = ""
		case "currency":
			m.Currency = ""
		}
	case "headers":
		m.Headers = nil
	case "compat":
		m.Compat = nil
	case "context-window":
		m.ContextWindow = 0
	case "max-tokens":
		m.MaxTokens = 0
	case "input":
		m.Input = nil
	case "output":
		m.Output = nil
	case "thinking":
		m.Thinking = false
	case "tools":
		m.Tools = false
	case "tls-insecure":
		m.TLSInsecure = false
	case "input-cost":
		m.InputCost = 0
	case "output-cost":
		m.OutputCost = 0
	case "cache-read-cost":
		m.CacheReadCost = 0
	case "cache-write-cost":
		m.CacheWriteCost = 0
	case "power-watts":
		m.PowerWatts = 0
	case "energy-price-kwh":
		m.EnergyPriceKWh = 0
	case "energy-j-per-token":
		m.EnergyJPerToken = 0
	default:
		return fmt.Errorf("config: unknown model field %q", field)
	}
	return nil
}

func (s *MenuSource) unsetModels(rest string) error {
	switch rest {
	case "default-model":
		_, err := s.service().Update(func(c *Config) error {
			c.DefaultModel = ""
			c.DefaultRef = ""
			return nil
		})
		return err
	case "default-ref":
		_, err := s.service().Update(func(c *Config) error {
			c.DefaultRef = ""
			return nil
		})
		return err
	case "last-model":
		return errors.New("config: last-model is managed by /model selection")
	}
	if provider, model, field, ok := parseModelFieldPath(rest); ok {
		if model == "" {
			return s.unsetProviderField(provider, field)
		}
		return s.unsetModelField(provider, model, field)
	}
	return fmt.Errorf("config: unknown or non-editable models path %q", rest)
}

func (s *MenuSource) unsetProviderField(provider, field string) error {
	_, err := s.service().Update(func(c *Config) error {
		p, ok := c.Providers[provider]
		if !ok {
			return fmt.Errorf("config: unknown provider %q", provider)
		}
		switch field {
		case "api":
			p.API = ""
		case "base-url":
			p.BaseURL = ""
		case "auth-ref":
			p.AuthRef = ""
		case "api-key-env":
			p.APIKeyEnv = ""
		case "proxy":
			p.Proxy = ""
		case "tls-insecure":
			p.TLSInsecure = false
		case "headers":
			p.Headers = nil
		default:
			return fmt.Errorf("config: unknown provider field %q", field)
		}
		return c.UpdateProvider(provider, p)
	})
	if err != nil {
		return err
	}
	modelsPath := ModelsPathFor(s.service().FilePath())
	return withConfigLock(modelsPath, func() error {
		return removeKeyPathParts(modelsPath, "providers", provider, field)
	})
}

func (s *MenuSource) unsetModelField(provider, model, field string) error {
	_, err := s.service().Update(func(c *Config) error {
		p, ok := c.Providers[provider]
		if !ok {
			return fmt.Errorf("config: unknown provider %q", provider)
		}
		m, ok := p.Models[model]
		if !ok {
			return fmt.Errorf("config: unknown model %q in provider %q", model, provider)
		}
		if err := resetModelField(&m, field); err != nil {
			return err
		}
		return c.UpdateModel(provider, model, m)
	})
	if err != nil {
		return err
	}
	modelsPath := ModelsPathFor(s.service().FilePath())
	return withConfigLock(modelsPath, func() error {
		return removeKeyPathParts(modelsPath, "providers", provider, "models", model, field)
	})
}

func (s *MenuSource) modelChoices(rest string) ([]menu.Choice, error) {
	cfg, _ := s.service().Load()
	switch rest {
	case "default-model":
		values := []string{DefaultModelLast, DefaultModelDefault, DefaultModelAuto}
		for _, e := range cfg.ListModels() {
			values = append(values, e.Ref)
		}
		return s.choiceList(values, cfg.DefaultModel), nil
	}
	if provider, model, field, ok := parseModelFieldPath(rest); ok {
		if model == "" {
			if field == "api" {
				current := ""
				if p, exists := cfg.Providers[provider]; exists {
					current = p.API
				}
				return s.choiceList(menuAPIChoices(), current), nil
			}
			if field == "tls-insecure" {
				return choiceValues([]string{"true", "false"}), nil
			}
			return nil, nil
		}
		switch field {
		case "api":
			current := ""
			if p, exists := cfg.Providers[provider]; exists {
				if m, ok := p.Models[model]; ok && m.API != "" {
					current = m.API
				} else {
					current = p.API
				}
			}
			return s.choiceList(menuAPIChoices(), current), nil
		case "input":
			return choiceValues([]string{"text", "image", "audio"}), nil
		case "output":
			return choiceValues([]string{"text", "audio"}), nil
		case "thinking", "tools", "tls-insecure":
			return choiceValues([]string{"true", "false"}), nil
		}
		return nil, nil
	}
	if strings.HasPrefix(rest, "providers.") && strings.HasSuffix(rest, ".models") {
		provider := strings.TrimSuffix(rest, ".models")
		provider = strings.TrimPrefix(provider, "providers.")
		ids := []string{}
		if p, ok := cfg.Providers[provider]; ok {
			for id := range p.Models {
				ids = append(ids, id)
			}
			sort.Strings(ids)
		}
		return choiceValues(ids), nil
	}
	return nil, nil
}

func (s *MenuSource) runModelsAction(op string, args []string) (string, error) {
	switch op {
	case "list":
		return s.modelsList(args)
	case "add", "edit", "remove", "energy", "calibrate":
		return s.modelsMutation(op, args)
	default:
		return "", fmt.Errorf("config: unknown models operation %q", op)
	}
}

func (s *MenuSource) modelsList(args []string) (string, error) {
	asJSON := false
	for _, a := range args {
		name, _, hasValue, isOption := splitOption(a)
		if isOption {
			if name == "json" && !hasValue {
				asJSON = true
				continue
			}
			return "", fmt.Errorf("models list: unknown option %q", a)
		}
		return "", fmt.Errorf("models list: unexpected argument %q", a)
	}
	cfg, err := s.service().Load()
	if err != nil {
		return "", err
	}
	if asJSON {
		data, err := jsonMarshalIndent(cfg.ListModels())
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	models := cfg.ListModels()
	if len(models) == 0 {
		return "no models configured", nil
	}
	var b strings.Builder
	b.WriteString("Models:")
	for _, e := range models {
		marker := ""
		if e.Default {
			marker = " (default)"
		}
		fmt.Fprintf(&b, "\n  %s\tapi=%s%s", e.Ref, e.API, marker)
	}
	return b.String(), nil
}

func (s *MenuSource) modelsMutation(op string, args []string) (string, error) {
	values, err := parseOperationFlags(args)
	if err != nil {
		return "", err
	}
	provider := values["provider"]
	if provider == "" {
		provider = values["server"]
	}
	modelID := values["model"]
	switch op {
	case "remove":
		if provider == "" {
			return "", errors.New("models remove: --provider is required")
		}
		if modelID == "" {
			_, err := s.service().Update(func(c *Config) error { return c.RemoveProvider(provider) })
			if err != nil {
				return "", err
			}
			modelsPath := ModelsPathFor(s.service().FilePath())
			if err := withConfigLock(modelsPath, func() error {
				return removeKeyPathParts(modelsPath, "providers", provider)
			}); err != nil {
				return "", err
			}
			return "provider removed: " + provider, nil
		}
		_, err := s.service().Update(func(c *Config) error { return c.RemoveModel(provider, modelID) })
		if err != nil {
			return "", err
		}
		modelsPath := ModelsPathFor(s.service().FilePath())
		if err := withConfigLock(modelsPath, func() error {
			return removeKeyPathParts(modelsPath, "providers", provider, "models", modelID)
		}); err != nil {
			return "", err
		}
		return "model removed: " + provider + "/" + modelID, nil
	case "energy":
		if provider == "" || modelID == "" {
			return "", errors.New("models energy: --provider and --model are required")
		}
		if clear, ok := values["clear"]; ok && clear == "true" {
			_, err := s.service().Update(func(c *Config) error {
				return c.PatchModelEnergy(provider+"/"+modelID, EnergyPatch{Clear: true})
			})
			if err != nil {
				return "", err
			}
			return "energy cleared: " + provider + "/" + modelID, nil
		}
		patch := EnergyPatch{}
		if v, ok := values["power-watts"]; ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return "", fmt.Errorf("models energy: power-watts: %w", err)
			}
			patch.PowerWatts = &f
		}
		if v, ok := values["energy-price-kwh"]; ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return "", fmt.Errorf("models energy: energy-price-kwh: %w", err)
			}
			patch.EnergyPriceKWh = &f
		}
		if v, ok := values["energy-j-per-token"]; ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return "", fmt.Errorf("models energy: energy-j-per-token: %w", err)
			}
			patch.EnergyJPerToken = &f
		}
		if v, ok := values["currency"]; ok {
			patch.Currency = &v
		}
		ref := provider + "/" + modelID
		_, err := s.service().Update(func(c *Config) error { return c.PatchModelEnergy(ref, patch) })
		if err != nil {
			return "", err
		}
		return "energy updated: " + ref, nil
	case "add", "edit":
		if provider == "" {
			return "", fmt.Errorf("models %s: --provider is required", op)
		}
		if modelID == "" {
			return "", fmt.Errorf("models %s: --model is required", op)
		}
		opts := WizardOptions{
			Provider: provider, Model: modelID,
			API: values["api"], BaseURL: values["base-url"], AuthRef: values["auth-ref"],
			APIKeyEnv: values["api-key-env"], Name: values["display-name"],
			ModelAPI: values["model-api"], DefaultModel: values["default-model"],
		}
		if opts.Name == "" && values["provider"] != "" {
			opts.Name = values["name"]
		}
		if len(values["headers"]) > 0 {
			headers, err := parseStringMap(values["headers"])
			if err != nil {
				return "", err
			}
			opts.Headers = headers
		}
		if v, ok := values["context-window"]; ok {
			n, err := ParseTokenCount(v)
			if err != nil {
				return "", fmt.Errorf("models %s: context-window: %w", op, err)
			}
			opts.ContextWindow = n
		}
		if v, ok := values["max-tokens"]; ok {
			n, err := ParseTokenCount(v)
			if err != nil {
				return "", fmt.Errorf("models %s: max-tokens: %w", op, err)
			}
			opts.MaxTokens = n
		}
		if v, ok := values["thinking"]; ok {
			b, err := ParseBool("thinking", v)
			if err != nil {
				return "", err
			}
			opts.Thinking = b
			opts.ThinkingSet = true
		}
		if v, ok := values["tools"]; ok {
			b, err := ParseBool("tools", v)
			if err != nil {
				return "", err
			}
			opts.Tools = b
			opts.ToolsSet = true
		}
		if v, ok := values["input-cost"]; ok {
			f, err := ParseFloat("input-cost", v)
			if err != nil {
				return "", err
			}
			opts.InputCost = f
		}
		if v, ok := values["output-cost"]; ok {
			f, err := ParseFloat("output-cost", v)
			if err != nil {
				return "", err
			}
			opts.OutputCost = f
		}
		if v, ok := values["cache-read-cost"]; ok {
			f, err := ParseFloat("cache-read-cost", v)
			if err != nil {
				return "", err
			}
			opts.CacheReadCost = f
		}
		if v, ok := values["cache-write-cost"]; ok {
			f, err := ParseFloat("cache-write-cost", v)
			if err != nil {
				return "", err
			}
			opts.CacheWriteCost = f
		}
		opts.Currency = values["currency"]
		if v, ok := values["power-watts"]; ok {
			f, err := ParseFloat("power-watts", v)
			if err != nil {
				return "", err
			}
			opts.PowerWatts = f
		}
		if v, ok := values["energy-price-kwh"]; ok {
			f, err := ParseFloat("energy-price-kwh", v)
			if err != nil {
				return "", err
			}
			opts.EnergyPriceKWh = f
		}
		if v, ok := values["energy-j-per-token"]; ok {
			f, err := ParseFloat("energy-j-per-token", v)
			if err != nil {
				return "", err
			}
			opts.EnergyJPerToken = f
		}
		if v, ok := values["default-model"]; ok {
			opts.DefaultModel = v
		}
		if v, ok := values["proxy"]; ok {
			opts.Proxy = strings.TrimSpace(v)
			opts.ProxySet = true
		}
		if v, ok := values["provider-proxy"]; ok {
			opts.ProviderProxy = strings.TrimSpace(v)
			opts.ProviderProxySet = true
		}
		if v, ok := values["tls-insecure"]; ok {
			b, berr := ParseBool("tls-insecure", v)
			if berr != nil {
				return "", berr
			}
			opts.TLSInsecure = b
			opts.TLSInsecureSet = true
		}
		if v, ok := values["provider-tls-insecure"]; ok {
			b, berr := ParseBool("provider-tls-insecure", v)
			if berr != nil {
				return "", berr
			}
			opts.ProviderTLSInsecure = b
			opts.ProviderTLSInsecureSet = true
		}
		opts.SetDefault = values["set-default"] == "true" || op == "add" && len(values) == 0
		if err := s.wizardUpdate(op, opts); err != nil {
			return "", err
		}
		return "model saved: " + provider + "/" + modelID, nil
	case "calibrate":
		return "", errors.New("models calibrate requires runtime benchmark context; use the calibrate helper")
	default:
		return "", fmt.Errorf("models: unknown operation %q", op)
	}
}

func (s *MenuSource) wizardUpdate(op string, opts WizardOptions) error {
	if op == "edit" {
		_, err := s.service().Update(func(c *Config) error {
			if _, ok := c.Providers[opts.Provider]; !ok {
				return fmt.Errorf("config: unknown provider %q", opts.Provider)
			}
			p := c.Providers[opts.Provider]
			if _, ok := p.Models[opts.Model]; !ok {
				return fmt.Errorf("config: unknown model %q in provider %q", opts.Model, opts.Provider)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	_, err := s.service().Wizard(opts)
	return err
}

// ---- keybindings.yaml ----

func (s *MenuSource) getKeybinding(action string) (string, error) {
	if !IsKeyAction(action) {
		return "", fmt.Errorf("config: unknown keybinding action %q", action)
	}
	kb := LoadKeybindings(s.keybindingsPath())
	return strings.Join(kb.Bindings[action], ", "), nil
}

func (s *MenuSource) setKeybinding(action, value string) error {
	if !IsKeyAction(action) {
		return fmt.Errorf("config: unknown keybinding action %q", action)
	}
	keys, err := ParseKeybindingList(action, value)
	if err != nil {
		return err
	}
	kb := LoadKeybindings(s.keybindingsPath())
	kb.Path = s.keybindingsPath()
	return kb.Set(action, keys)
}

func (s *MenuSource) unsetKeybinding(action string) error {
	if !IsKeyAction(action) {
		return fmt.Errorf("config: unknown keybinding action %q", action)
	}
	kb := LoadKeybindings(s.keybindingsPath())
	kb.Path = s.keybindingsPath()
	defaults := DefaultKeybindings()
	return kb.Set(action, defaults[action])
}

func (s *MenuSource) keyChoices(rest string) ([]menu.Choice, error) {
	if !IsKeyAction(rest) {
		return nil, fmt.Errorf("config: unknown keybinding action %q", rest)
	}
	return choiceValues([]string{"default", "disable"}), nil
}

func (s *MenuSource) runKeysAction(op string, args []string) (string, error) {
	switch op {
	case "list":
		asJSON := false
		for _, a := range args {
			name, _, hasValue, isOption := splitOption(a)
			if isOption && name == "json" && !hasValue {
				asJSON = true
				continue
			}
			return "", fmt.Errorf("keys list: unexpected argument %q", a)
		}
		kb := LoadKeybindings(s.keybindingsPath())
		if asJSON {
			data, err := jsonMarshalIndent(kb.Bindings)
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		var b strings.Builder
		b.WriteString("Keybindings:")
		for _, action := range KeyActions() {
			fmt.Fprintf(&b, "\n  %-34s %-34s %s", action, kb.KeysText(action), KeyActionDesc(action))
		}
		return b.String(), nil
	case "reset":
		if len(args) > 0 {
			return "", fmt.Errorf("keys reset: unexpected argument %q", args[0])
		}
		kb := LoadKeybindings(s.keybindingsPath())
		kb.Path = s.keybindingsPath()
		kb.Bindings = DefaultKeybindings()
		if err := kb.Save(); err != nil {
			return "", err
		}
		return "keybindings reset: " + kb.Path, nil
	default:
		return "", fmt.Errorf("config: unknown keys operation %q", op)
	}
}

// ---- shared operation helpers ----

func jsonMarshalIndent(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// splitOption parses an option token written with one or two leading dashes
// (the Go flag package convention): -name, --name, -name=value and
// --name=value. It returns ok=false for operands, the bare "-" argument, the
// "--" separator and malformed dash prefixes.
func splitOption(arg string) (name, value string, hasValue, ok bool) {
	if len(arg) < 2 || arg[0] != '-' || arg == "--" {
		return "", "", false, false
	}
	body := arg[1:]
	if body[0] == '-' {
		body = body[1:]
	}
	if body == "" || body[0] == '-' {
		return "", "", false, false
	}
	name, value, hasValue = strings.Cut(body, "=")
	if name == "" {
		return "", "", false, false
	}
	return name, value, hasValue, true
}

func parseOperationFlags(args []string) (map[string]string, error) {
	out := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			i++
			if i < len(args) {
				return nil, fmt.Errorf("unexpected argument %q", args[i])
			}
			break
		}
		name, value, hasValue, isOption := splitOption(a)
		if !isOption || (!strings.HasPrefix(a, "--") && len(name) == 1) {
			return nil, fmt.Errorf("unexpected argument %q", a)
		}
		if hasValue {
			out[name] = value
			continue
		}
		if name == "json" || name == "clear" || name == "disabled" {
			out[name] = "true"
			continue
		}
		if i+1 >= len(args) {
			return nil, fmt.Errorf("--%s requires a value", name)
		}
		i++
		if existing, ok := out[name]; ok && existing != "" {
			out[name] = existing + "," + args[i]
		} else {
			out[name] = args[i]
		}
	}
	return out, nil
}

// EOF: "source.go"
