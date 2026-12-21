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
	if len(cfg.Models) != 1 || cfg.Models[0] != "local/*" || len(cfg.EnabledModels) != 1 || cfg.EnabledModels[0] != "local/*" {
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
		func(c *Config) { c.Terminal.ImageWidthCells = 0 },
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
		"config:defaultProvider", "config:defaultThinkingLevel", "config:models",
		"config:thinkingBudgets", "config:modelThinkingLevels", "config:enabledModels",
		"config:tools.defaultTools", "config:tools.allow", "config:tools.deny",
		"config:sessions.dir", "config:sessions.compaction.enabled",
		"config:sessions.compaction.reserveTokens", "config:sessions.compaction.keepRecentTokens",
		"config:sessions.branchSummary.enabled", "config:sessions.branchSummary.reserveTokens",
		"config:sessions.branchSummary.skipPrompt",
		"config:branchSummary.enabled", "config:extensions.paths", "config:extensions.enabled",
		"config:paths.sessionDir", "config:paths.extensionDir", "config:paths.agentDir",
		"config:retry.enabled", "config:retry.maxRetries", "config:retry.provider.timeoutMs",
		"config:timeout.requestMs", "config:timeout.headerMaxMs", "config:offline", "config:telemetry",
		"config:steeringMode", "config:followUpMode", "config:externalEditor",
		"config:treeFilterMode", "config:fullscreenExitOutput", "config:fullscreenCopyOnSelect",
		"config:fullscreenWheelScrollLines", "config:editorPaddingX", "config:outputPad",
		"config:autocompleteMaxVisible", "config:showHardwareCursor", "config:clearOnShrink",
		"config:showTerminalProgress", "config:shellPath", "config:shellCommandPrefix",
		"config:httpIdleTimeoutMs", "config:showImages", "config:images.autoResize",
		"config:images.blockImages", "config:markdown.codeBlockIndent", "config:markdown.mermaid",
		"config:terminal.showImages", "config:terminal.imageWidthCells",
		"config:terminal.clearOnShrink", "config:terminal.showTerminalProgress",
		"config:terminal.hyperlinks", "config:terminal.images", "config:terminal.trueColor",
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
		{"config:defaultProvider", "local", "local"},
		{"config:defaultThinkingLevel", "high", "high"},
		{"config:thinkingBudgets", "medium=12000,high=24000", "high=24000,medium=12000"},
		{"config:modelThinkingLevels", "local/m1=low", "local/m1=low"},
		{"config:enabledModels", "local/*", "local/*"},
		{"config:tools.defaultTools", "read,bash", "read,bash"},
		{"config:defaultTools", "+web_search,-bash", "+web_search,-bash"},
		{"config:sessions.dir", "/tmp/sessions", "/tmp/sessions"},
		{"config:sessions.compaction.reserveTokens", "4096", "4096"},
		{"config:branchSummary.skipPrompt", "true", "true"},
		{"config:extensions.paths", "./ext1", "./ext1"},
		{"config:paths.extensionDir", "/tmp/ext", "/tmp/ext"},
		{"config:retry.maxRetries", "5", "5"},
		{"config:retry.provider.timeoutMs", "2500", "2500"},
		{"config:timeout.requestMs", "1500", "1500"},
		{"config:timeout.headerMaxMs", "250000", "250000"},
		{"config:offline", "true", "true"},
		{"config:steeringMode", "all", "all"},
		{"config:externalEditor", "nano", "nano"},
		{"config:fullscreenWheelScrollLines", "auto", "auto"},
		{"config:editorPaddingX", "2", "2"},
		{"config:outputPad", "0", "0"},
		{"config:httpIdleTimeoutMs", "disabled", "disabled"},
		{"config:showImages", "false", "false"},
		{"config:terminal.showImages", "true", "true"},
		{"config:images.blockImages", "true", "true"},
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
	for _, path := range []string{"config:tools.defaultTools", "config:defaultProvider", "config:markdown.mermaid", "config:packages"} {
		if err := src.Unset(path); err != nil {
			t.Errorf("Unset(%s): %v", path, err)
		}
	}
	for _, bad := range []struct{ path, value string }{
		{"config:tools.defaultTools", "read,+bash"},
		{"config:telemetry", "true"},
		{"config:editorPaddingX", "4"},
		{"config:outputPad", "2"},
		{"config:autocompleteMaxVisible", "2"},
		{"config:fullscreenWheelScrollLines", "101"},
		{"config:steeringMode", "bogus"},
	} {
		if err := src.Set(bad.path, bad.value); err == nil {
			t.Errorf("Set(%s,%s) unexpectedly succeeded", bad.path, bad.value)
		}
	}
}

// EOF: "pi_config_test.go"
