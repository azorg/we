// File: "theme.go"

package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	yaml "github.com/goccy/go-yaml"

	"github.com/azorg/we/internal/config"
)

// Theme is one TUI color scheme expressed as SGR parameter strings.
type Theme struct {
	Name    string `yaml:"name" json:"name"`
	Header  string `yaml:"header" json:"header"`
	Accent  string `yaml:"accent" json:"accent"`
	Muted   string `yaml:"muted" json:"muted"`
	Error   string `yaml:"error" json:"error"`
	Success string `yaml:"success" json:"success"`
	Warning string `yaml:"warning" json:"warning"`
	Prompt  string `yaml:"prompt" json:"prompt"`
	Text    string `yaml:"text" json:"text"`
	Rule    string `yaml:"rule,omitempty" json:"rule,omitempty"`
	Footer  string `yaml:"footer,omitempty" json:"footer,omitempty"`

	// Background is the optional base screen background SGR (for example
	// 48;5;255 for light themes); empty keeps the terminal default.
	Background string `yaml:"background,omitempty" json:"background,omitempty"`

	// Message group styles. Text is a foreground SGR code, Bg is a
	// background SGR code. Empty values fall back to Prompt/Text/Muted
	// (and no background) so existing user themes keep working.
	UserMessageText      string `yaml:"user-message-text,omitempty" json:"user-message-text,omitempty"`
	UserMessageBg        string `yaml:"user-message-bg,omitempty" json:"user-message-bg,omitempty"`
	AssistantMessageText string `yaml:"assistant-message-text,omitempty" json:"assistant-message-text,omitempty"`
	AssistantMessageBg   string `yaml:"assistant-message-bg,omitempty" json:"assistant-message-bg,omitempty"`
	IntermediateText     string `yaml:"intermediate-text,omitempty" json:"intermediate-text,omitempty"`
	IntermediateBg       string `yaml:"intermediate-bg,omitempty" json:"intermediate-bg,omitempty"`

	// Dim is the subdued secondary foreground token.
	Dim string `yaml:"dim,omitempty" json:"dim,omitempty"`

	// Border, BorderAccent and BorderMuted are the frame/border tokens.
	Border       string `yaml:"border,omitempty" json:"border,omitempty"`
	BorderAccent string `yaml:"border-accent,omitempty" json:"border-accent,omitempty"`
	BorderMuted  string `yaml:"border-muted,omitempty" json:"border-muted,omitempty"`

	// ThinkingText colors reasoning/thinking runs.
	ThinkingText string `yaml:"thinking-text,omitempty" json:"thinking-text,omitempty"`

	// SelectedBg is the selected-list-item background.
	SelectedBg string `yaml:"selected-bg,omitempty" json:"selected-bg,omitempty"`

	// SearchMatch and SearchMatchCurrent highlight search matches.
	SearchMatch        string `yaml:"search-match,omitempty" json:"search-match,omitempty"`
	SearchMatchCurrent string `yaml:"search-match-current,omitempty" json:"search-match-current,omitempty"`

	// ScrollbarTrack and ScrollbarThumb style the transcript scrollbar.
	ScrollbarTrack string `yaml:"scrollbar-track,omitempty" json:"scrollbar-track,omitempty"`
	ScrollbarThumb string `yaml:"scrollbar-thumb,omitempty" json:"scrollbar-thumb,omitempty"`

	// CustomMessageText/Bg style custom extension messages.
	CustomMessageText string `yaml:"custom-message-text,omitempty" json:"custom-message-text,omitempty"`
	CustomMessageBg   string `yaml:"custom-message-bg,omitempty" json:"custom-message-bg,omitempty"`

	// Tool component tokens for pending/success/error states, title and output.
	ToolPendingBg string `yaml:"tool-pending-bg,omitempty" json:"tool-pending-bg,omitempty"`
	ToolSuccessBg string `yaml:"tool-success-bg,omitempty" json:"tool-success-bg,omitempty"`
	ToolErrorBg   string `yaml:"tool-error-bg,omitempty" json:"tool-error-bg,omitempty"`
	ToolTitle     string `yaml:"tool-title,omitempty" json:"tool-title,omitempty"`
	ToolOutput    string `yaml:"tool-output,omitempty" json:"tool-output,omitempty"`

	// Markdown tokens.
	MDHeading     string `yaml:"md-heading,omitempty" json:"md-heading,omitempty"`
	MDBold        string `yaml:"md-bold,omitempty" json:"md-bold,omitempty"`
	MDItalic      string `yaml:"md-italic,omitempty" json:"md-italic,omitempty"`
	MDStrike      string `yaml:"md-strike,omitempty" json:"md-strike,omitempty"`
	MDCode        string `yaml:"md-code,omitempty" json:"md-code,omitempty"`
	MDCodeBlock   string `yaml:"md-code-block,omitempty" json:"md-code-block,omitempty"`
	MDLink        string `yaml:"md-link,omitempty" json:"md-link,omitempty"`
	MDQuote       string `yaml:"md-quote,omitempty" json:"md-quote,omitempty"`
	MDList        string `yaml:"md-list,omitempty" json:"md-list,omitempty"`
	MDTableBorder string `yaml:"md-table-border,omitempty" json:"md-table-border,omitempty"`
	MDHr          string `yaml:"md-hr,omitempty" json:"md-hr,omitempty"`

	// Tool diff tokens.
	ToolDiffAdded   string `yaml:"tool-diff-added,omitempty" json:"tool-diff-added,omitempty"`
	ToolDiffRemoved string `yaml:"tool-diff-removed,omitempty" json:"tool-diff-removed,omitempty"`
	ToolDiffContext string `yaml:"tool-diff-context,omitempty" json:"tool-diff-context,omitempty"`

	// Code syntax highlighting tokens.
	SyntaxKeyword     string `yaml:"syntax-keyword,omitempty" json:"syntax-keyword,omitempty"`
	SyntaxString      string `yaml:"syntax-string,omitempty" json:"syntax-string,omitempty"`
	SyntaxComment     string `yaml:"syntax-comment,omitempty" json:"syntax-comment,omitempty"`
	SyntaxNumber      string `yaml:"syntax-number,omitempty" json:"syntax-number,omitempty"`
	SyntaxFunction    string `yaml:"syntax-function,omitempty" json:"syntax-function,omitempty"`
	SyntaxVariable    string `yaml:"syntax-variable,omitempty" json:"syntax-variable,omitempty"`
	SyntaxOperator    string `yaml:"syntax-operator,omitempty" json:"syntax-operator,omitempty"`
	SyntaxType        string `yaml:"syntax-type,omitempty" json:"syntax-type,omitempty"`
	SyntaxPunctuation string `yaml:"syntax-punctuation,omitempty" json:"syntax-punctuation,omitempty"`

	// Thinking level tokens (off..max).
	ThinkingOff     string `yaml:"thinking-off,omitempty" json:"thinking-off,omitempty"`
	ThinkingMinimal string `yaml:"thinking-minimal,omitempty" json:"thinking-minimal,omitempty"`
	ThinkingLow     string `yaml:"thinking-low,omitempty" json:"thinking-low,omitempty"`
	ThinkingMedium  string `yaml:"thinking-medium,omitempty" json:"thinking-medium,omitempty"`
	ThinkingHigh    string `yaml:"thinking-high,omitempty" json:"thinking-high,omitempty"`
	ThinkingXHigh   string `yaml:"thinking-x-high,omitempty" json:"thinking-x-high,omitempty"`
	ThinkingMax     string `yaml:"thinking-max,omitempty" json:"thinking-max,omitempty"`

	// BashMode colors the editor frame in !/!! bash input mode.
	BashMode string `yaml:"bash-mode,omitempty" json:"bash-mode,omitempty"`
}

// BuiltinThemeNames lists the built-in themes (cterm-inspired palette set).
var BuiltinThemeNames = []string{
	"dark", "light", "gost", "green-unix", "youth", "cyberpunk", "dracula",
	"gruvbox", "nord", "catppuccin", "tokyo-night", "one-dark", "one-half",
	"pi",
}

var builtinThemes = map[string]Theme{
	"dark":        {Name: "dark", Header: "38;5;39;1", Accent: "38;5;214", Muted: "38;5;244", Error: "38;5;203;1", Success: "38;5;78", Warning: "38;5;221", Prompt: "38;5;45;1", Text: "38;5;252", Rule: "38;5;214;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"light":       {Name: "light", Header: "38;5;25;1", Accent: "38;5;166", Muted: "38;5;244", Error: "38;5;160;1", Success: "38;5;28", Warning: "38;5;130", Prompt: "38;5;25;1", Text: "38;5;235", Rule: "38;5;25;1", UserMessageBg: "48;5;254", AssistantMessageBg: "48;5;255", Background: "48;5;255", ToolTitle: "38;5;25;1", ToolPendingBg: "48;5;253", ToolSuccessBg: "48;5;194", ToolErrorBg: "48;5;224", SyntaxKeyword: "38;5;127", SyntaxString: "38;5;28", SyntaxNumber: "38;5;130"},
	"gost":        {Name: "gost", Header: "38;5;250;1", Accent: "38;5;244", Muted: "38;5;247", Error: "38;5;203;1", Success: "38;5;114", Warning: "38;5;222", Prompt: "38;5;250;1", Text: "38;5;253", Rule: "38;5;250;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235", ToolSuccessBg: "48;5;236"},
	"green-unix":  {Name: "green-unix", Header: "38;5;46;1", Accent: "38;5;34", Muted: "38;5;28", Error: "38;5;196;1", Success: "38;5;46", Warning: "38;5;190", Prompt: "38;5;46;1", Text: "38;5;46", Rule: "38;5;46;1", UserMessageBg: "48;5;22", AssistantMessageBg: "48;5;22", ToolSuccessBg: "48;5;236"},
	"youth":       {Name: "youth", Header: "38;5;213;1", Accent: "38;5;117", Muted: "38;5;141", Error: "38;5;204;1", Success: "38;5;120", Warning: "38;5;228", Prompt: "38;5;213;1", Text: "38;5;255", Rule: "38;5;213;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"cyberpunk":   {Name: "cyberpunk", Header: "38;5;201;1", Accent: "38;5;51", Muted: "38;5;99", Error: "38;5;197;1", Success: "38;5;46", Warning: "38;5;226", Prompt: "38;5;51;1", Text: "38;5;231", Rule: "38;5;51;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"dracula":     {Name: "dracula", Header: "38;5;141;1", Accent: "38;5;212", Muted: "38;5;103", Error: "38;5;203;1", Success: "38;5;84", Warning: "38;5;228", Prompt: "38;5;117;1", Text: "38;5;255", Rule: "38;5;212;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"gruvbox":     {Name: "gruvbox", Header: "38;5;214;1", Accent: "38;5;109", Muted: "38;5;243", Error: "38;5;167;1", Success: "38;5;142", Warning: "38;5;214", Prompt: "38;5;214;1", Text: "38;5;223", Rule: "38;5;214;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"nord":        {Name: "nord", Header: "38;5;111;1", Accent: "38;5;116", Muted: "38;5;245", Error: "38;5;167;1", Success: "38;5;150", Warning: "38;5;222", Prompt: "38;5;111;1", Text: "38;5;255", Rule: "38;5;116;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"catppuccin":  {Name: "catppuccin", Header: "38;5;183;1", Accent: "38;5;216", Muted: "38;5;146", Error: "38;5;211;1", Success: "38;5;151", Warning: "38;5;223", Prompt: "38;5;117;1", Text: "38;5;189", Rule: "38;5;216;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"tokyo-night": {Name: "tokyo-night", Header: "38;5;111;1", Accent: "38;5;149", Muted: "38;5;61", Error: "38;5;204;1", Success: "38;5;114", Warning: "38;5;179", Prompt: "38;5;141;1", Text: "38;5;189", Rule: "38;5;149;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"one-dark":    {Name: "one-dark", Header: "38;5;75;1", Accent: "38;5;173", Muted: "38;5;243", Error: "38;5;204;1", Success: "38;5;107", Warning: "38;5;180", Prompt: "38;5;75;1", Text: "38;5;253", Rule: "38;5;75;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235", ToolSuccessBg: "48;5;236"},
	"one-half":    {Name: "one-half", Header: "38;5;110;1", Accent: "38;5;216", Muted: "38;5;246", Error: "38;5;204;1", Success: "38;5;108", Warning: "38;5;222", Prompt: "38;5;110;1", Text: "38;5;253", Rule: "38;5;110;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	// pi is a pi-inspired palette (not a byte-for-byte copy): bright accents,
	// occasional background highlights for header/prompt/rules/footer.
	"pi": {Name: "pi", Header: "38;5;75;48;5;236;1", Accent: "38;5;213;1", Muted: "38;5;245", Error: "38;5;203;48;5;236;1", Success: "38;5;114", Warning: "38;5;221", Prompt: "38;5;39;48;5;236;1", Text: "38;5;252", Rule: "38;5;75;48;5;235;1", Footer: "38;5;250;48;5;235", UserMessageText: "38;5;39;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
}

func themesDir() string {
	return filepath.Join(config.DefaultDir(), "themes")
}

// LookupTheme resolves a built-in or user theme by name. User themes are
// YAML files in ~/.we/themes (JSON is accepted as the second format).
func LookupTheme(name string) (Theme, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = config.DefaultTheme
	}
	if t, ok := builtinThemes[name]; ok {
		fillThemeDefaults(&t)
		return t, true
	}
	dir := themesDir()
	for _, ext := range []string{".yaml", ".yml", ".json"} {
		path := filepath.Join(dir, name+ext)
		if t, ok := parseThemeFile(path, name); ok {
			return t, true
		}
	}
	return Theme{}, false
}

// MigrateThemeFile rewrites legacy camelCase theme keys to canonical
// kebab-case while preserving comments and formatting. It returns whether the
// file changed.
func MigrateThemeFile(path string) (bool, error) {
	// #nosec G304 -- theme file path from explicit theme directory
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	lines := strings.Split(string(data), "\n")
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		indent := line[:len(line)-len(trimmed)]
		key, rest, ok := strings.Cut(trimmed, ":")
		if !ok || key == "" {
			continue
		}
		kebab := themeKeyToKebab(key)
		if kebab != key {
			lines[i] = indent + kebab + ":" + rest
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	info, _ := os.Stat(path)
	mode := os.FileMode(0o644)
	if info != nil {
		mode = info.Mode().Perm()
	}
	// #nosec G304 G703 -- explicit theme file path from the theme directory
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")), mode)
}

// MigrateThemeDir migrates every theme file in dir, returning the number of
// changed files.
func MigrateThemeDir(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".yaml", ".yml", ".json":
		default:
			continue
		}
		changed, err := MigrateThemeFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return count, err
		}
		if changed {
			count++
		}
	}
	return count, nil
}

// themeKeyToKebab converts a legacy camelCase theme key to kebab-case.
func themeKeyToKebab(key string) string {
	if key == "" || strings.ToLower(key) == key {
		return key
	}
	if !strings.ContainsAny(key, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return key
	}
	if strings.HasPrefix(key, "MD") {
		key = "md" + key[2:]
	}
	var b strings.Builder
	for i, r := range key {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r + ('a' - 'A'))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// parseThemeFile loads one YAML/JSON theme file into a Theme with fallback
// defaults applied.
func parseThemeFile(path, fallbackName string) (Theme, bool) {
	// #nosec G304 -- theme file path is explicit from config/theme selection
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, false
	}
	var raw map[string]string
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(data, &raw); err != nil {
			return Theme{}, false
		}
	} else {
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return Theme{}, false
		}
	}
	t := Theme{Name: fallbackName}
	for k, v := range raw {
		code := sgrFromColor(v)
		// Accept canonical kebab-case keys and legacy camelCase keys.
		k = strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(k))
		switch k {
		case "name":
			if v != "" {
				t.Name = v
			}
		case "header":
			t.Header = code
		case "accent":
			t.Accent = code
		case "muted":
			t.Muted = code
		case "error":
			t.Error = code
		case "success":
			t.Success = code
		case "warning":
			t.Warning = code
		case "prompt":
			t.Prompt = code
		case "text":
			t.Text = code
		case "rule":
			t.Rule = code
		case "footer":
			t.Footer = code
		case "background":
			t.Background = sgrBgFromColor(v)
		case "usermessagetext":
			t.UserMessageText = code
		case "usermessagebg":
			t.UserMessageBg = sgrBgFromColor(v)
		case "assistantmessagetext":
			t.AssistantMessageText = code
		case "assistantmessagebg":
			t.AssistantMessageBg = sgrBgFromColor(v)
		case "intermediatetext":
			t.IntermediateText = code
		case "intermediatebg":
			t.IntermediateBg = sgrBgFromColor(v)
		case "dim":
			t.Dim = code
		case "border":
			t.Border = code
		case "borderaccent":
			t.BorderAccent = code
		case "bordermuted":
			t.BorderMuted = code
		case "thinkingtext":
			t.ThinkingText = code
		case "selectedbg":
			t.SelectedBg = sgrBgFromColor(v)
		case "searchmatch":
			t.SearchMatch = code
		case "searchmatchcurrent":
			t.SearchMatchCurrent = code
		case "scrollbartrack":
			t.ScrollbarTrack = code
		case "scrollbarthumb":
			t.ScrollbarThumb = code
		case "custommessagetext":
			t.CustomMessageText = code
		case "custommessagebg":
			t.CustomMessageBg = sgrBgFromColor(v)
		case "toolpendingbg":
			t.ToolPendingBg = sgrBgFromColor(v)
		case "toolsuccessbg":
			t.ToolSuccessBg = sgrBgFromColor(v)
		case "toolerrorbg":
			t.ToolErrorBg = sgrBgFromColor(v)
		case "tooltitle":
			t.ToolTitle = code
		case "tooloutput":
			t.ToolOutput = code
		case "mdheading":
			t.MDHeading = code
		case "mdbold":
			t.MDBold = code
		case "mditalic":
			t.MDItalic = code
		case "mdstrike":
			t.MDStrike = code
		case "mdcode":
			t.MDCode = code
		case "mdcodeblock":
			t.MDCodeBlock = code
		case "mdlink":
			t.MDLink = code
		case "mdquote":
			t.MDQuote = code
		case "mdlist":
			t.MDList = code
		case "mdtableborder":
			t.MDTableBorder = code
		case "mdhr":
			t.MDHr = code
		case "tooldiffadded":
			t.ToolDiffAdded = code
		case "tooldiffremoved":
			t.ToolDiffRemoved = code
		case "tooldiffcontext":
			t.ToolDiffContext = code
		case "syntaxkeyword":
			t.SyntaxKeyword = code
		case "syntaxstring":
			t.SyntaxString = code
		case "syntaxcomment":
			t.SyntaxComment = code
		case "syntaxnumber":
			t.SyntaxNumber = code
		case "syntaxfunction":
			t.SyntaxFunction = code
		case "syntaxvariable":
			t.SyntaxVariable = code
		case "syntaxoperator":
			t.SyntaxOperator = code
		case "syntaxtype":
			t.SyntaxType = code
		case "syntaxpunctuation":
			t.SyntaxPunctuation = code
		case "thinkingoff":
			t.ThinkingOff = code
		case "thinkingminimal":
			t.ThinkingMinimal = code
		case "thinkinglow":
			t.ThinkingLow = code
		case "thinkingmedium":
			t.ThinkingMedium = code
		case "thinkinghigh":
			t.ThinkingHigh = code
		case "thinkingxhigh":
			t.ThinkingXHigh = code
		case "thinkingmax":
			t.ThinkingMax = code
		case "bashmode":
			t.BashMode = code
		}
	}
	fillThemeDefaults(&t)
	return t, true
}

// LoadThemePaths loads explicit theme files or directories (--theme).
// Directories contribute direct .yaml/.yml/.json files; the result is sorted
// by theme name with first definition winning.
func LoadThemePaths(paths ...string) []Theme {
	var out []Theme
	seen := map[string]bool{}
	add := func(t Theme, ok bool) {
		if !ok || t.Name == "" || seen[t.Name] {
			return
		}
		seen[t.Name] = true
		out = append(out, t)
	}
	for _, root := range paths {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		info, err := os.Stat(root)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			name := strings.TrimSuffix(filepath.Base(root), filepath.Ext(root))
			add(parseThemeFile(root, name))
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext != ".yaml" && ext != ".yml" && ext != ".json" {
				continue
			}
			name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			add(parseThemeFile(filepath.Join(root, e.Name()), name))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func fillThemeDefaults(t *Theme) {
	def := builtinThemes["dark"]
	fillBaseExtendedTokens(&def)
	if t.Header == "" {
		t.Header = def.Header
	}
	if t.Accent == "" {
		t.Accent = def.Accent
	}
	if t.Muted == "" {
		t.Muted = def.Muted
	}
	if t.Error == "" {
		t.Error = def.Error
	}
	if t.Success == "" {
		t.Success = def.Success
	}
	if t.Warning == "" {
		t.Warning = def.Warning
	}
	if t.Prompt == "" {
		t.Prompt = def.Prompt
	}
	if t.Text == "" {
		t.Text = def.Text
	}
	if t.Rule == "" {
		if t.Accent != "" {
			t.Rule = t.Accent
		} else {
			t.Rule = def.Rule
		}
	}
	if t.Footer == "" {
		t.Footer = def.Muted
	}
	if t.UserMessageText == "" {
		t.UserMessageText = t.Prompt
	}
	if t.AssistantMessageText == "" {
		t.AssistantMessageText = t.Text
	}
	if t.IntermediateText == "" {
		t.IntermediateText = t.Muted
	}
	fillExtendedThemeTokens(t, def)
}

func fillBaseExtendedTokens(t *Theme) {
	set := func(dst *string, v string) {
		if strings.TrimSpace(*dst) == "" {
			*dst = v
		}
	}
	set(&t.Dim, "38;5;240")
	set(&t.Border, "38;5;214;1")
	set(&t.BorderAccent, "38;5;39;1")
	set(&t.BorderMuted, "38;5;244")
	set(&t.ThinkingText, "38;5;244")
	set(&t.SelectedBg, "48;5;238")
	set(&t.SearchMatch, "38;5;16;48;5;221")
	set(&t.SearchMatchCurrent, "38;5;16;48;5;214;1")
	set(&t.ScrollbarTrack, "38;5;244")
	set(&t.ScrollbarThumb, "38;5;214")
	set(&t.CustomMessageText, "38;5;221")
	set(&t.CustomMessageBg, "48;5;236")
	set(&t.ToolPendingBg, "48;5;236")
	set(&t.ToolSuccessBg, "48;5;22")
	set(&t.ToolErrorBg, "48;5;52")
	set(&t.ToolTitle, "38;5;39;1")
	set(&t.ToolOutput, "38;5;252")
	set(&t.MDHeading, "38;5;39;1")
	set(&t.MDBold, "1")
	set(&t.MDItalic, "3")
	set(&t.MDStrike, "9")
	set(&t.MDCode, "38;5;221")
	set(&t.MDCodeBlock, "38;5;252")
	set(&t.MDLink, "38;5;45")
	set(&t.MDQuote, "38;5;244")
	set(&t.MDList, "38;5;244")
	set(&t.MDTableBorder, "38;5;244")
	set(&t.MDHr, "38;5;244")
	set(&t.ToolDiffAdded, "38;5;78")
	set(&t.ToolDiffRemoved, "38;5;203")
	set(&t.ToolDiffContext, "38;5;244")
	set(&t.SyntaxKeyword, "38;5;141")
	set(&t.SyntaxString, "38;5;114")
	set(&t.SyntaxComment, "38;5;244")
	set(&t.SyntaxNumber, "38;5;179")
	set(&t.SyntaxFunction, "38;5;45")
	set(&t.SyntaxVariable, "38;5;252")
	set(&t.SyntaxOperator, "38;5;214")
	set(&t.SyntaxType, "38;5;39;1")
	set(&t.SyntaxPunctuation, "38;5;244")
	set(&t.ThinkingOff, "38;5;244")
	set(&t.ThinkingMinimal, "38;5;244")
	set(&t.ThinkingLow, "38;5;39;1")
	set(&t.ThinkingMedium, "38;5;45;1")
	set(&t.ThinkingHigh, "38;5;214")
	set(&t.ThinkingXHigh, "38;5;221")
	set(&t.ThinkingMax, "38;5;203;1")
	set(&t.BashMode, "38;5;221")
}

func fillExtendedThemeTokens(t *Theme, def Theme) {
	fallback := func(dst *string, vals ...string) {
		if strings.TrimSpace(*dst) != "" {
			return
		}
		for _, v := range vals {
			if strings.TrimSpace(v) != "" {
				*dst = v
				return
			}
		}
	}
	fallback(&t.Dim, t.Muted, def.Dim)
	fallback(&t.Border, t.Rule, def.Border)
	fallback(&t.BorderAccent, t.Accent, def.BorderAccent)
	fallback(&t.BorderMuted, t.Muted, def.BorderMuted)
	fallback(&t.ThinkingText, t.Muted, def.ThinkingText)
	fallback(&t.SelectedBg, t.UserMessageBg, def.SelectedBg)
	fallback(&t.SearchMatch, def.SearchMatch)
	fallback(&t.SearchMatchCurrent, def.SearchMatchCurrent)
	fallback(&t.ScrollbarTrack, t.Muted, def.ScrollbarTrack)
	fallback(&t.ScrollbarThumb, t.Accent, def.ScrollbarThumb)
	fallback(&t.CustomMessageText, t.Warning, def.CustomMessageText)
	fallback(&t.CustomMessageBg, t.UserMessageBg, def.CustomMessageBg)
	fallback(&t.ToolPendingBg, def.ToolPendingBg)
	fallback(&t.ToolSuccessBg, def.ToolSuccessBg)
	fallback(&t.ToolErrorBg, def.ToolErrorBg)
	fallback(&t.ToolTitle, t.Accent, def.ToolTitle)
	fallback(&t.ToolOutput, t.Text, def.ToolOutput)
	fallback(&t.MDHeading, t.Header, def.MDHeading)
	fallback(&t.MDBold, "1", def.MDBold)
	fallback(&t.MDItalic, "3", def.MDItalic)
	fallback(&t.MDStrike, "9", def.MDStrike)
	fallback(&t.MDCode, t.Warning, def.MDCode)
	fallback(&t.MDCodeBlock, t.Text, def.MDCodeBlock)
	fallback(&t.MDLink, t.Prompt, def.MDLink)
	fallback(&t.MDQuote, t.Muted, def.MDQuote)
	fallback(&t.MDList, t.Muted, def.MDList)
	fallback(&t.MDTableBorder, t.Muted, def.MDTableBorder)
	fallback(&t.MDHr, t.Muted, def.MDHr)
	fallback(&t.ToolDiffAdded, t.Success, def.ToolDiffAdded)
	fallback(&t.ToolDiffRemoved, t.Error, def.ToolDiffRemoved)
	fallback(&t.ToolDiffContext, t.Muted, def.ToolDiffContext)
	fallback(&t.SyntaxKeyword, def.SyntaxKeyword)
	fallback(&t.SyntaxString, def.SyntaxString)
	fallback(&t.SyntaxComment, t.Muted, def.SyntaxComment)
	fallback(&t.SyntaxNumber, def.SyntaxNumber)
	fallback(&t.SyntaxFunction, t.Prompt, def.SyntaxFunction)
	fallback(&t.SyntaxVariable, t.Text, def.SyntaxVariable)
	fallback(&t.SyntaxOperator, t.Accent, def.SyntaxOperator)
	fallback(&t.SyntaxType, t.Header, def.SyntaxType)
	fallback(&t.SyntaxPunctuation, t.Muted, def.SyntaxPunctuation)
	fallback(&t.ThinkingOff, t.Muted, def.ThinkingOff)
	fallback(&t.ThinkingMinimal, t.Muted, def.ThinkingMinimal)
	fallback(&t.ThinkingLow, t.Header, def.ThinkingLow)
	fallback(&t.ThinkingMedium, t.Prompt, def.ThinkingMedium)
	fallback(&t.ThinkingHigh, t.Accent, def.ThinkingHigh)
	fallback(&t.ThinkingXHigh, t.Warning, def.ThinkingXHigh)
	fallback(&t.ThinkingMax, t.Error, def.ThinkingMax)
	fallback(&t.BashMode, t.Warning, def.BashMode)
}

// sgrBgFromColor converts a theme background value (256-color number, #rrggbb,
// or raw SGR parameters) to background SGR parameters.
func sgrBgFromColor(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "#") && len(v) == hexColorLen {
		r, err1 := strconv.ParseInt(v[1:3], 16, 64)
		g, err2 := strconv.ParseInt(v[3:5], 16, 64)
		b, err3 := strconv.ParseInt(v[5:7], 16, 64)
		if err1 == nil && err2 == nil && err3 == nil {
			return fmt.Sprintf("48;2;%d;%d;%d", r, g, b)
		}
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= maxSGRColor {
		return fmt.Sprintf("48;5;%d", n)
	}
	return v
}

// joinSGR joins non-empty SGR parameter strings with semicolons.
func joinSGR(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), ";")
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ";")
}

// sgrFromColor converts a theme color value (256-color number, #rrggbb, or
// raw SGR parameters) to SGR parameters.
func sgrFromColor(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "#") && len(v) == hexColorLen {
		r, err1 := strconv.ParseInt(v[1:3], 16, 64)
		g, err2 := strconv.ParseInt(v[3:5], 16, 64)
		b, err3 := strconv.ParseInt(v[5:7], 16, 64)
		if err1 == nil && err2 == nil && err3 == nil {
			return fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
		}
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= maxSGRColor {
		return fmt.Sprintf("38;5;%d", n)
	}
	return v
}

// ThemeNames lists built-in and user theme names (sorted).
func ThemeNames() []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range BuiltinThemeNames {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	entries, err := os.ReadDir(themesDir())
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			for _, ext := range []string{".yaml", ".yml", ".json"} {
				if strings.HasSuffix(name, ext) {
					base := strings.TrimSuffix(name, ext)
					if base != "" && !seen[base] {
						seen[base] = true
						out = append(out, base)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// IsKnownTheme reports whether name resolves to a built-in or user theme.
func IsKnownTheme(name string) bool {
	_, ok := LookupTheme(name)
	return ok
}

// Paint wraps text in an SGR sequence; it returns plain text when code is
// empty or colors are disabled.
func Paint(text, code string, colors bool) string {
	if !colors || code == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// EOF: "theme.go"
