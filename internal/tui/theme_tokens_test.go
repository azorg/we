// File: "theme_tokens_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeFullSemanticTokenSet(t *testing.T) {
	for _, name := range BuiltinThemeNames {
		th, ok := LookupTheme(name)
		if !ok {
			t.Fatalf("theme %s missing", name)
		}
		fields := map[string]string{
			"dim": th.Dim, "border": th.Border, "borderAccent": th.BorderAccent,
			"borderMuted": th.BorderMuted, "thinkingText": th.ThinkingText,
			"selectedBg": th.SelectedBg, "searchMatch": th.SearchMatch,
			"searchMatchCurrent": th.SearchMatchCurrent, "scrollbarTrack": th.ScrollbarTrack,
			"scrollbarThumb": th.ScrollbarThumb, "customMessageText": th.CustomMessageText,
			"customMessageBg": th.CustomMessageBg, "toolPendingBg": th.ToolPendingBg,
			"toolSuccessBg": th.ToolSuccessBg, "toolErrorBg": th.ToolErrorBg,
			"toolTitle": th.ToolTitle, "toolOutput": th.ToolOutput,
			"mdHeading": th.MDHeading, "mdBold": th.MDBold, "mdItalic": th.MDItalic,
			"mdStrike": th.MDStrike, "mdCode": th.MDCode, "mdCodeBlock": th.MDCodeBlock,
			"mdLink": th.MDLink, "mdQuote": th.MDQuote, "mdList": th.MDList,
			"mdTableBorder": th.MDTableBorder, "mdHr": th.MDHr,
			"toolDiffAdded": th.ToolDiffAdded, "toolDiffRemoved": th.ToolDiffRemoved,
			"toolDiffContext": th.ToolDiffContext, "syntaxKeyword": th.SyntaxKeyword,
			"syntaxString": th.SyntaxString, "syntaxComment": th.SyntaxComment,
			"syntaxNumber": th.SyntaxNumber, "syntaxFunction": th.SyntaxFunction,
			"syntaxVariable": th.SyntaxVariable, "syntaxOperator": th.SyntaxOperator,
			"syntaxType": th.SyntaxType, "syntaxPunctuation": th.SyntaxPunctuation,
			"thinkingOff": th.ThinkingOff, "thinkingMinimal": th.ThinkingMinimal,
			"thinkingLow": th.ThinkingLow, "thinkingMedium": th.ThinkingMedium,
			"thinkingHigh": th.ThinkingHigh, "thinkingXHigh": th.ThinkingXHigh,
			"thinkingMax": th.ThinkingMax, "bashMode": th.BashMode,
		}
		for field, code := range fields {
			if strings.TrimSpace(code) == "" {
				t.Errorf("%s.%s empty", name, field)
			}
		}
	}
}

func TestThemeUserFileExtendedTokens(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	themes := filepath.Join(dir, "themes")
	if err := os.MkdirAll(themes, 0o755); err != nil {
		t.Fatal(err)
	}
	data := "dim: 240\nborderAccent: \"#102030\"\nselectedBg: \"235\"\nsearchMatch: 220\nthinkingMax: \"#ff0000\"\nbashMode: 214\n"
	if err := os.WriteFile(filepath.Join(themes, "extended.yaml"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	th, ok := LookupTheme("extended")
	if !ok {
		t.Fatal("extended theme missing")
	}
	if th.Dim != "38;5;240" || !strings.Contains(th.BorderAccent, "38;2;16;32;48") || th.SelectedBg != "48;5;235" || !strings.Contains(th.ThinkingMax, "38;2;255;0;0") || th.BashMode != "38;5;214" {
		t.Fatalf("parsed extended tokens = %+v", th)
	}
	if th.MDHeading == "" || th.SyntaxKeyword == "" || th.ToolSuccessBg == "" {
		t.Fatalf("extended defaults missing: %+v", th)
	}
}

// EOF: "theme_tokens_test.go"
