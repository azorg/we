// File: "pi_config_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/menu"
)

func writeTestConfig(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPiConfigYAMLAndAliases(t *testing.T) {
	dir := t.TempDir()
	path := writeTestConfig(t, dir, "config.yaml", `defaultProvider: local
defaultThinkingLevel: high
models: ["local/*"]
thinkingBudgets: {medium: 12000}
modelThinkingLevels: {local/m1: low}
enabledModels: [local/*]
defaultTools: [read, bash]
sessionDir: /tmp/sessions-alias
paths:
  extensionDir: /tmp/ext
  agentDir: /tmp/agent
branchSummary:
  enabled: true
  reserveTokens: 8000
  skipPrompt: true
extensions: [./ext1]
skills:
  enableSkillCommands: false
  customDirectories: [/tmp/skills]
prompts: [/tmp/prompts]
themes: /tmp/themes
packages: ["npm:pkg"]
terminal:
  showImages: false
  imageWidthCells: 80
  hyperlinks: false
  images: kitty
  trueColor: auto
showTerminalProgress: true
images:
  autoResize: false
  blockImages: true
markdown:
  codeBlockIndent: "    "
  mermaid: final
retry:
  enabled: false
  maxRetries: 4
  baseDelayMs: 100
  provider:
    timeoutMs: 5000
    maxRetries: 1
    maxRetryDelayMs: 9000
timeout:
  requestMs: 1234
offline: true
telemetry: false
steeringMode: all
followUpMode: all
externalEditor: nano
treeFilterMode: all
fullscreenExitOutput: resume-hint
fullscreenCopyOnSelect: false
fullscreenWheelScrollLines: 7
editorPaddingX: 2
outputPad: 0
autocompleteMaxVisible: 9
showHardwareCursor: true
shellPath: /bin/zsh
shellCommandPrefix: "shopt -s expand_aliases"
httpIdleTimeoutMs: disabled
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", cfg.Warnings)
	}
	if cfg.DefaultProvider != "local" || cfg.DefaultThinkingLevel != "high" {
		t.Errorf("defaults provider/thinking = %q/%q", cfg.DefaultProvider, cfg.DefaultThinkingLevel)
	}
	// "models" is an input-only alias of "enabledModels" (D-130 §5.1):
	// loading merges it into the effective list and leaves one canonical key.
	if len(cfg.Models) != 0 || len(cfg.EnabledModels) != 1 || cfg.EnabledModels[0] != "local/*" {
		t.Errorf("models/enabledModels = %v/%v", cfg.Models, cfg.EnabledModels)
	}
	if cfg.ThinkingBudgets["medium"] != 12000 || cfg.ModelThinkingLevels["local/m1"] != "low" {
		t.Errorf("budgets/thinking levels = %v/%v", cfg.ThinkingBudgets, cfg.ModelThinkingLevels)
	}
	if len(cfg.Tools.DefaultTools) != 2 || cfg.Tools.DefaultTools[0] != "read" || cfg.Tools.DefaultTools[1] != "bash" {
		t.Errorf("tools.defaultTools = %v", cfg.Tools.DefaultTools)
	}
	if cfg.SessionDir != "/tmp/sessions-alias" {
		t.Errorf("sessionDir = %q", cfg.SessionDir)
	}
	if cfg.Paths.ExtensionDir != "/tmp/ext" || cfg.Paths.AgentDir != "/tmp/agent" {
		t.Errorf("paths = %+v", cfg.Paths)
	}
	if !cfg.Compaction.BranchSummary || cfg.BranchSummary.ReserveTokens != 8000 || !cfg.BranchSummary.SkipPrompt {
		t.Errorf("branch summary = %+v compaction=%+v", cfg.BranchSummary, cfg.Compaction)
	}
	if len(cfg.Extensions.Paths) != 1 || cfg.Extensions.Paths[0] != "./ext1" {
		t.Errorf("extensions.paths = %v", cfg.Extensions.Paths)
	}
	if cfg.EnableSkillCommands || len(cfg.Skills) != 1 || cfg.Skills[0] != "/tmp/skills" {
		t.Errorf("skills/enableSkillCommands = %v/%v", cfg.Skills, cfg.EnableSkillCommands)
	}
	if len(cfg.Prompts) != 1 || len(cfg.Themes) != 1 || len(cfg.Packages) != 1 || cfg.Packages[0].Source != "npm:pkg" {
		t.Errorf("prompts/themes/packages = %v/%v/%v", cfg.Prompts, cfg.Themes, cfg.Packages)
	}
	if cfg.ShowImages || cfg.Terminal.ShowImages || cfg.Terminal.ImageWidthCells != 80 ||
		cfg.Terminal.Hyperlinks != "false" || cfg.Terminal.Images != "kitty" || cfg.Terminal.TrueColor != "auto" {
		t.Errorf("terminal = %+v showImages=%v", cfg.Terminal, cfg.ShowImages)
	}
	if !cfg.ShowTerminalProgress || !cfg.Terminal.ShowTerminalProgress {
		t.Errorf("showTerminalProgress not mirrored: top=%v terminal=%v", cfg.ShowTerminalProgress, cfg.Terminal.ShowTerminalProgress)
	}
	if cfg.Images.AutoResize || !cfg.Images.BlockImages {
		t.Errorf("images = %+v", cfg.Images)
	}
	if cfg.Markdown.CodeBlockIndent != "    " || cfg.Markdown.Mermaid != "final" {
		t.Errorf("markdown = %+v", cfg.Markdown)
	}
	if cfg.Retry.Enabled || cfg.Retry.MaxRetries != 4 || cfg.Retry.BaseDelayMs != 100 ||
		cfg.Retry.Provider == nil || cfg.Retry.Provider.TimeoutMs != 5000 ||
		cfg.Retry.Provider.MaxRetries != 1 || cfg.Retry.Provider.MaxRetryDelayMs != 9000 {
		t.Errorf("retry = %+v provider=%+v", cfg.Retry, cfg.Retry.Provider)
	}
	if cfg.Timeout.RequestMs != 1234 || !cfg.Offline || cfg.Telemetry {
		t.Errorf("timeout/offline/telemetry = %+v/%v/%v", cfg.Timeout, cfg.Offline, cfg.Telemetry)
	}
	if cfg.SteeringMode != "all" || cfg.FollowUpMode != "all" || cfg.ExternalEditor != "nano" ||
		cfg.TreeFilterMode != "all" || cfg.FullscreenExitOutput != "resume-hint" ||
		cfg.FullscreenCopyOnSelect || cfg.FullscreenWheelScrollLines != "7" ||
		cfg.EditorPaddingX != 2 || cfg.OutputPad != 0 || cfg.AutocompleteMaxVisible != 9 ||
		!cfg.ShowHardwareCursor || cfg.ShellPath != "/bin/zsh" ||
		cfg.ShellCommandPrefix != "shopt -s expand_aliases" || cfg.HTTPIdleTimeoutMs != "disabled" {
		t.Errorf("pi settings = %+v", cfg)
	}
}

func TestPiConfigNestedSessionsAndCamelAliases(t *testing.T) {
	dir := t.TempDir()
	path := writeTestConfig(t, dir, "config.json", `{
  "defaultModel": "local/m1",
  "providers": {"local": {"api": "ollama", "models": {"m1": {}}}},
  "tuiMode": "regular",
  "quietStartup": true,
  "enableSkillCommands": false,
  "sessionDir": "/tmp/s1",
  "sessions": {
    "compaction": {"enabled": false, "reserveTokens": 2048, "keepRecentTokens": 256},
    "branchSummary": {"enabled": true, "reserveTokens": 4096, "skipPrompt": true}
  },
  "tools": {"defaultTools": ["+web_search", "-bash"]},
  "terminal": {"trueColor": "auto", "hyperlinks": "auto"}
}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load JSON: %v", err)
	}
	if cfg.DefaultModel != "local/m1" || cfg.TuiMode != "regular" || cfg.QuietStartup != "true" || cfg.EnableSkillCommands {
		t.Errorf("camel aliases = %+v", cfg)
	}
	if cfg.SessionDir != "/tmp/s1" || cfg.Compaction.Enabled || cfg.Compaction.ReserveTokens != 2048 ||
		cfg.Compaction.KeepRecentTokens != 256 || !cfg.Compaction.BranchSummary ||
		cfg.BranchSummary.ReserveTokens != 4096 || !cfg.BranchSummary.SkipPrompt {
		t.Errorf("sessions aliases: dir=%q compaction=%+v branch=%+v", cfg.SessionDir, cfg.Compaction, cfg.BranchSummary)
	}
	if len(cfg.Tools.DefaultTools) != 2 || cfg.Tools.DefaultTools[0] != "+web_search" || cfg.Tools.DefaultTools[1] != "-bash" {
		t.Errorf("tools defaultTools = %v", cfg.Tools.DefaultTools)
	}
}

func TestPiConfigToolsAndValidationFailClosed(t *testing.T) {
	for _, bad := range [][]string{
		{"read", "+edit"},
		{"+read*"},
		{"-"},
		{""},
		{"read write"},
	} {
		if err := ValidateDefaultTools(bad); err == nil {
			t.Errorf("ValidateDefaultTools(%v) accepted", bad)
		}
	}
	if err := ValidateDefaultTools([]string{"read", "bash"}); err != nil {
		t.Errorf("plain defaultTools rejected: %v", err)
	}
	if err := ValidateDefaultTools([]string{"+web_search", "-bash"}); err != nil {
		t.Errorf("modifier defaultTools rejected: %v", err)
	}
	if got := MergeDefaultTools([]string{"read", "bash"}, []string{"+edit"}); strings.Join(got, ",") != "read,bash,+edit" {
		t.Errorf("merge modifiers = %v", got)
	}
	if got := MergeDefaultTools([]string{"read", "bash"}, []string{"write"}); strings.Join(got, ",") != "write" {
		t.Errorf("merge plain override = %v", got)
	}
	if got := MergeDefaultTools(nil, []string{"-bash"}); strings.Join(got, ",") != "-bash" {
		t.Errorf("merge empty base = %v", got)
	}
	cfg := Default()
	if cfg.Terminal.ImageWidthCells != 0 {
		t.Errorf("default imageWidthCells = %d, want 0 (full transcript width)", cfg.Terminal.ImageWidthCells)
	}
	cfg.Tools.DefaultTools = []string{"read", "bash"}
	cfg.Tools.Allow = []string{"edit"}
	cfg.Tools.Deny = []string{"bash"}
	specs, err := cfg.ToolSelectionSpecs()
	if err != nil || strings.Join(specs, ",") != "read,bash,+edit,-bash" {
		t.Errorf("ToolSelectionSpecs = %v err=%v", specs, err)
	}

	badCases := []func(*Config){
		func(c *Config) { c.Tools.DefaultTools = []string{"read", "+edit"} },
		func(c *Config) { c.Telemetry = true },
		func(c *Config) { c.SteeringMode = "bogus" },
		func(c *Config) { c.FollowUpMode = "bogus" },
		func(c *Config) { c.TreeFilterMode = "bogus" },
		func(c *Config) { c.FullscreenExitOutput = "bogus" },
		func(c *Config) { c.FullscreenWheelScrollLines = "101" },
		func(c *Config) { c.EditorPaddingX = 4 },
		func(c *Config) { c.OutputPad = 2 },
		func(c *Config) { c.AutocompleteMaxVisible = 2 },
		func(c *Config) { c.HTTPIdleTimeoutMs = "-1" },
		func(c *Config) { c.Terminal.ImageWidthCells = -1 },
		func(c *Config) { c.Terminal.Images = "bogus" },
		func(c *Config) { c.Markdown.Mermaid = "bogus" },
		func(c *Config) { c.ThinkingBudgets = map[string]int{"bogus": 100} },
		func(c *Config) { c.ModelThinkingLevels = map[string]string{"bad": "high"} },
		func(c *Config) { c.DefaultThinkingLevel = "bogus" },
		func(c *Config) { c.Retry.MaxRetries = -1 },
		func(c *Config) { c.Timeout.RequestMs = -1 },
		func(c *Config) { c.Timeout.HeaderMaxMs = -1 },
		func(c *Config) { c.Packages = []PackageConfig{{Source: ""}} },
		func(c *Config) { c.Extensions.Paths = []string{""} },
		func(c *Config) { c.Skills = []string{""} },
	}
	for i, mutate := range badCases {
		c := Default()
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("bad case %d accepted: %+v", i, c)
		}
	}
}

func TestPiConfigTreeAndMenuSourceRoundTrip(t *testing.T) {
	tree := BuildMenuTree()
	for _, path := range []string{
		"config:default-provider", "config:default-thinking-level",
		"config:thinking-budgets", "config:model-thinking-levels", "config:enabled-models",
		"config:tools.default-tools", "config:tools.allow", "config:tools.deny",
		"config:session-dir", "config:compaction.enabled",
		"config:compaction.reserve-tokens", "config:compaction.keep-recent-tokens",
		"config:branch-summary.enabled", "config:branch-summary.reserve-tokens",
		"config:branch-summary.skip-prompt",
		"config:branch-summary.enabled", "config:extensions.paths", "config:extensions.enabled",
		"config:session-dir", "config:paths.extension-dir", "config:paths.agent-dir",
		"config:retry.enabled", "config:retry.max-retries", "config:retry.provider.timeout-ms",
		"config:timeout.request-ms", "config:timeout.header-max-ms", "config:offline", "config:telemetry",
		"config:steering-mode", "config:follow-up-mode", "config:external-editor",
		"config:tree-filter-mode", "config:fullscreen-exit-output", "config:fullscreen-copy-on-select",
		"config:fullscreen-wheel-scroll-lines", "config:editor-padding-x", "config:output-pad",
		"config:autocomplete-max-visible", "config:show-hardware-cursor", "config:clear-on-shrink",
		"config:show-terminal-progress", "config:shell-path", "config:shell-command-prefix",
		"config:http-idle-timeout-ms", "config:show-images", "config:images.auto-resize",
		"config:images.block-images", "config:markdown.code-block-indent", "config:markdown.mermaid",
		"config:terminal.show-images", "config:terminal.image-width-cells",
		"config:terminal.clear-on-shrink", "config:terminal.show-terminal-progress",
		"config:terminal.hyperlinks", "config:terminal.images", "config:terminal.true-color",
		"config:packages", "config:skills", "config:prompts", "config:themes",
	} {
		node, err := tree.Find(path)
		if err != nil || node == nil || node.Kind != menu.KindOption {
			t.Errorf("missing option path %q: node=%v err=%v", path, node, err)
		}
	}

	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	src := NewMenuSource(NewService(dir))
	for _, tc := range []struct{ path, value, want string }{
		{"config:default-provider", "local", "local"},
		{"config:default-thinking-level", "high", "high"},
		{"config:thinking-budgets", "medium=12000,high=24000", "high=24000,medium=12000"},
		{"config:model-thinking-levels", "local/m1=low", "local/m1=low"},
		{"config:enabled-models", "local/*", "local/*"},
		{"config:tools.default-tools", "read,bash", "read,bash"},
		{"config:tools.default-tools", "+web_search,-bash", "+web_search,-bash"},
		{"config:session-dir", "/tmp/sessions", "/tmp/sessions"},
		{"config:compaction.reserve-tokens", "4096", "4096"},
		{"config:branch-summary.skip-prompt", "true", "true"},
		{"config:extensions.paths", "./ext1", "./ext1"},
		{"config:paths.extension-dir", "/tmp/ext", "/tmp/ext"},
		{"config:retry.max-retries", "5", "5"},
		{"config:retry.provider.timeout-ms", "2500", "2500"},
		{"config:timeout.request-ms", "1500", "1500"},
		{"config:timeout.header-max-ms", "250000", "250000"},
		{"config:offline", "true", "true"},
		{"config:steering-mode", "all", "all"},
		{"config:external-editor", "nano", "nano"},
		{"config:fullscreen-wheel-scroll-lines", "auto", "auto"},
		{"config:editor-padding-x", "2", "2"},
		{"config:output-pad", "0", "0"},
		{"config:http-idle-timeout-ms", "disabled", "disabled"},
		{"config:show-images", "false", "false"},
		{"config:terminal.show-images", "true", "true"},
		{"config:images.block-images", "true", "true"},
		{"config:markdown.mermaid", "final", "final"},
		{"config:terminal.hyperlinks", "auto", "auto"},
		{"config:packages", "npm:pkg1,npm:pkg2", "npm:pkg1,npm:pkg2"},
		{"config:skills", "/tmp/skills", "/tmp/skills"},
	} {
		if err := src.Set(tc.path, tc.value); err != nil {
			t.Errorf("Set(%s,%s): %v", tc.path, tc.value, err)
			continue
		}
		got, err := src.Get(tc.path)
		if err != nil || got != tc.want {
			t.Errorf("Get(%s) = %q err=%v want %q", tc.path, got, err, tc.want)
		}
	}
	loaded, err := Load(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("Load after set: %v", err)
	}
	if loaded.DefaultProvider != "local" || loaded.DefaultThinkingLevel != "high" ||
		len(loaded.Tools.DefaultTools) != 2 || loaded.Tools.DefaultTools[1] != "-bash" ||
		loaded.Markdown.Mermaid != "final" || loaded.Retry.Provider == nil ||
		loaded.Retry.Provider.TimeoutMs != 2500 {
		t.Errorf("persisted config not updated: %+v", loaded)
	}
	for _, path := range []string{"config:tools.default-tools", "config:default-provider", "config:markdown.mermaid", "config:packages"} {
		if err := src.Unset(path); err != nil {
			t.Errorf("Unset(%s): %v", path, err)
		}
	}
	for _, bad := range []struct{ path, value string }{
		{"config:tools.default-tools", "read,+bash"},
		{"config:telemetry", "true"},
		{"config:editor-padding-x", "4"},
		{"config:output-pad", "2"},
		{"config:autocomplete-max-visible", "2"},
		{"config:fullscreen-wheel-scroll-lines", "101"},
		{"config:steering-mode", "bogus"},
	} {
		if err := src.Set(bad.path, bad.value); err == nil {
			t.Errorf("Set(%s,%s) unexpectedly succeeded", bad.path, bad.value)
		}
	}
}

// TestModelsAliasMergedOnLoadAndNormalizedOnWrite is the D-130 §5.1 contract:
// "models" is only an input YAML alias of "enabledModels" — it is merged into
// the effective list on load and never written back (W-REQ-13).
func TestModelsAliasMergedOnLoadAndNormalizedOnWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("models: [\"alias/*\", \"both/*\"]\nenabledModels: [\"both/*\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Models) != 0 {
		t.Errorf("alias key kept in Models: %v", cfg.Models)
	}
	got := cfg.EffectiveModelPatterns()
	if len(got) != 2 || got[0] != "both/*" || got[1] != "alias/*" {
		t.Fatalf("effective model patterns = %v, want [both/* alias/*]", got)
	}
	svc := &Service{Dir: dir, Path: path}
	if _, err := svc.Update(func(c *Config) error {
		c.Theme = "gost"
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "\nmodels:") || strings.HasPrefix(text, "models:") {
		t.Errorf("written config still uses the alias key:\n%s", text)
	}
	if !strings.Contains(text, "enabled-models:") || !strings.Contains(text, "alias/*") || !strings.Contains(text, "both/*") {
		t.Errorf("written config lost the merged enabledModels list:\n%s", text)
	}
	// The removed menu leaf stays unknown; only enabledModels is addressable.
	src := NewMenuSource(&Service{Dir: dir, Path: path})
	if _, err := src.Get("config:models"); err == nil {
		t.Error("config:models is still addressable through MenuSource")
	}
	if _, err := src.Get("config:enabled-models"); err != nil {
		t.Errorf("config:enabled-models not addressable: %v", err)
	}
}

func Test_ToolsExpandHomeConfig(t *testing.T) {
	if !Default().Tools.ExpandHome {
		t.Fatal("default tools.expandHome must be true")
	}
	dir := t.TempDir()
	path := writeTestConfig(t, dir, "config.yaml", "tools:\n  expandHome: false\n")
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Tools.ExpandHome {
		t.Errorf("tools.expandHome = true, want false")
	}
}

// EOF: "pi_config_test.go"
