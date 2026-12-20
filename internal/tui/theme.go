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
	UserMessageText      string `yaml:"userMessageText,omitempty" json:"userMessageText,omitempty"`
	UserMessageBg        string `yaml:"userMessageBg,omitempty" json:"userMessageBg,omitempty"`
	AssistantMessageText string `yaml:"assistantMessageText,omitempty" json:"assistantMessageText,omitempty"`
	AssistantMessageBg   string `yaml:"assistantMessageBg,omitempty" json:"assistantMessageBg,omitempty"`
	IntermediateText     string `yaml:"intermediateText,omitempty" json:"intermediateText,omitempty"`
	IntermediateBg       string `yaml:"intermediateBg,omitempty" json:"intermediateBg,omitempty"`
}

// BuiltinThemeNames lists the built-in themes (cterm-inspired palette set).
var BuiltinThemeNames = []string{
	"dark", "light", "gost", "green-unix", "youth", "cyberpunk", "dracula",
	"gruvbox", "nord", "catppuccin", "tokyo-night", "one-dark", "one-half",
	"pi",
}

var builtinThemes = map[string]Theme{
	"dark":        {Name: "dark", Header: "38;5;39;1", Accent: "38;5;214", Muted: "38;5;244", Error: "38;5;203;1", Success: "38;5;78", Warning: "38;5;221", Prompt: "38;5;45;1", Text: "38;5;252", Rule: "38;5;214;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"light":       {Name: "light", Header: "38;5;25;1", Accent: "38;5;166", Muted: "38;5;244", Error: "38;5;160;1", Success: "38;5;28", Warning: "38;5;130", Prompt: "38;5;25;1", Text: "38;5;235", Rule: "38;5;25;1", UserMessageBg: "48;5;254", AssistantMessageBg: "48;5;255", Background: "48;5;255"},
	"gost":        {Name: "gost", Header: "38;5;250;1", Accent: "38;5;244", Muted: "38;5;247", Error: "38;5;203;1", Success: "38;5;114", Warning: "38;5;222", Prompt: "38;5;250;1", Text: "38;5;253", Rule: "38;5;250;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"green-unix":  {Name: "green-unix", Header: "38;5;46;1", Accent: "38;5;34", Muted: "38;5;28", Error: "38;5;196;1", Success: "38;5;46", Warning: "38;5;190", Prompt: "38;5;46;1", Text: "38;5;46", Rule: "38;5;46;1", UserMessageBg: "48;5;22", AssistantMessageBg: "48;5;22"},
	"youth":       {Name: "youth", Header: "38;5;213;1", Accent: "38;5;117", Muted: "38;5;141", Error: "38;5;204;1", Success: "38;5;120", Warning: "38;5;228", Prompt: "38;5;213;1", Text: "38;5;255", Rule: "38;5;213;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"cyberpunk":   {Name: "cyberpunk", Header: "38;5;201;1", Accent: "38;5;51", Muted: "38;5;99", Error: "38;5;197;1", Success: "38;5;46", Warning: "38;5;226", Prompt: "38;5;51;1", Text: "38;5;231", Rule: "38;5;51;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"dracula":     {Name: "dracula", Header: "38;5;141;1", Accent: "38;5;212", Muted: "38;5;103", Error: "38;5;203;1", Success: "38;5;84", Warning: "38;5;228", Prompt: "38;5;117;1", Text: "38;5;255", Rule: "38;5;212;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"gruvbox":     {Name: "gruvbox", Header: "38;5;214;1", Accent: "38;5;109", Muted: "38;5;243", Error: "38;5;167;1", Success: "38;5;142", Warning: "38;5;214", Prompt: "38;5;214;1", Text: "38;5;223", Rule: "38;5;214;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"nord":        {Name: "nord", Header: "38;5;111;1", Accent: "38;5;116", Muted: "38;5;245", Error: "38;5;167;1", Success: "38;5;150", Warning: "38;5;222", Prompt: "38;5;111;1", Text: "38;5;255", Rule: "38;5;116;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"catppuccin":  {Name: "catppuccin", Header: "38;5;183;1", Accent: "38;5;216", Muted: "38;5;146", Error: "38;5;211;1", Success: "38;5;151", Warning: "38;5;223", Prompt: "38;5;117;1", Text: "38;5;189", Rule: "38;5;216;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"tokyo-night": {Name: "tokyo-night", Header: "38;5;111;1", Accent: "38;5;149", Muted: "38;5;61", Error: "38;5;204;1", Success: "38;5;114", Warning: "38;5;179", Prompt: "38;5;141;1", Text: "38;5;189", Rule: "38;5;149;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
	"one-dark":    {Name: "one-dark", Header: "38;5;75;1", Accent: "38;5;173", Muted: "38;5;243", Error: "38;5;204;1", Success: "38;5;107", Warning: "38;5;180", Prompt: "38;5;75;1", Text: "38;5;253", Rule: "38;5;75;1", UserMessageBg: "48;5;236", AssistantMessageBg: "48;5;235"},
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

// parseThemeFile loads one YAML/JSON theme file into a Theme with fallback
// defaults applied.
func parseThemeFile(path, fallbackName string) (Theme, bool) {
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
		switch strings.ToLower(k) {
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
