// File: "theme_assistant_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/markdown"
)

func TestAssistantThemeBrightHighlighted(t *testing.T) {
	for _, name := range []string{"dark", "pi"} {
		th, ok := LookupTheme(name)
		if !ok {
			t.Fatalf("theme %s missing", name)
		}
		if th.AssistantMessageText != "38;5;231;1" {
			t.Errorf("%s assistantMessageText = %q, want bright bold white", name, th.AssistantMessageText)
		}
		if th.AssistantMessageBg != "48;5;237" {
			t.Errorf("%s assistantMessageBg = %q, want highlighted 48;5;237", name, th.AssistantMessageBg)
		}
		if th.AssistantMessageBg == th.UserMessageBg {
			t.Errorf("%s assistant background equals user background %q", name, th.AssistantMessageBg)
		}
	}
}

func TestMessageBackgroundFillsFullWidth(t *testing.T) {
	th, _ := LookupTheme("dark")
	s := &session{colors: true, theme: th}
	line := "\x1b[38;5;231;1;48;5;237mFINAL\x1b[0m"
	got := s.fillMessageBackground(line, th.AssistantMessageBg, 20)
	if width := markdown.VisibleWidth(got); width != 20 {
		t.Fatalf("filled width = %d, want 20: %q", width, got)
	}
	wantTail := Paint(strings.Repeat(" ", 15), th.AssistantMessageBg, true)
	if !strings.HasSuffix(got, wantTail) {
		t.Fatalf("background spaces missing at line end: %q", got)
	}
	label := s.paintMessageLine("Assistant:", th.AssistantMessageText, th.AssistantMessageBg, 20)
	if width := markdown.VisibleWidth(label); width != 20 {
		t.Fatalf("label width = %d, want 20: %q", width, label)
	}
	if got := s.fillMessageBackground(line, "", 20); got != line {
		t.Fatalf("empty background changed line: %q", got)
	}
}
