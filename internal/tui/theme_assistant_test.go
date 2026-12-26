// File: "theme_assistant_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/markdown"
)

func TestSpeakerLabelsShareBrightStyle(t *testing.T) {
	wantLabel := map[string]string{
		"dark": "38;5;45;1",
		"pi":   "38;5;39;1",
	}
	for _, name := range []string{"dark", "pi"} {
		th, ok := LookupTheme(name)
		if !ok {
			t.Fatalf("theme %s missing", name)
		}
		s := &session{colors: true, theme: th}
		if got := s.speakerLabelText(); got != wantLabel[name] {
			t.Errorf("%s speaker label = %q, want %q", name, got, wantLabel[name])
		}
		text, bg := s.assistantMessageCodes()
		if text != "38;5;252" || bg != "48;5;235" {
			t.Errorf("%s assistant body = %q/%q, want normal 38;5;252 on 48;5;235", name, text, bg)
		}
		if strings.Contains(text, ";1") {
			t.Errorf("%s assistant body unexpectedly bold: %q", name, text)
		}
		if bg == th.UserMessageBg {
			t.Errorf("%s assistant background equals user background %q", name, bg)
		}
	}
}

func TestMessageContrastHierarchy(t *testing.T) {
	for _, name := range []string{"dark", "pi"} {
		th, _ := LookupTheme(name)
		s := &session{colors: true, theme: th}
		if th.IntermediateText != th.Muted || th.IntermediateBg != "" {
			t.Errorf("%s intermediate = %q/%q, want muted %q without prominent background", name, th.IntermediateText, th.IntermediateBg, th.Muted)
		}
		text, bg := s.assistantMessageCodes()
		if text != "38;5;252" || bg != "48;5;235" {
			t.Errorf("%s answer style = %q/%q, want normal contrast 38;5;252 on 48;5;235", name, text, bg)
		}
		label := s.speakerLabelText()
		if !strings.Contains(label, ";1") {
			t.Errorf("%s speaker label style %q is not bold/bright", name, label)
		}
		base := luminance(16, 16, 16)
		answerContrast := sgrContrast(joinSGR(text, bg), base)
		intermediateContrast := sgrContrast(th.IntermediateText, base)
		if answerContrast <= intermediateContrast {
			t.Errorf("%s answer contrast %.2f <= intermediate contrast %.2f", name, answerContrast, intermediateContrast)
		}
	}
}

func TestMessageBackgroundFillsFullWidth(t *testing.T) {
	th, _ := LookupTheme("dark")
	s := &session{colors: true, theme: th}
	line := Paint("FINAL", th.AssistantMessageText, true)
	got := s.fillMessageBackground(line, th.AssistantMessageBg, 20)
	if width := markdown.VisibleWidth(got); width != 20 {
		t.Fatalf("filled width = %d, want 20: %q", width, got)
	}
	wantTail := Paint(strings.Repeat(" ", 15), th.AssistantMessageBg, true)
	if !strings.HasSuffix(got, wantTail) {
		t.Fatalf("background spaces missing at line end: %q", got)
	}
	label := s.paintMessageLine("Assistant:", s.speakerLabelText(), th.AssistantMessageBg, 20)
	if width := markdown.VisibleWidth(label); width != 20 {
		t.Fatalf("label width = %d, want 20: %q", width, label)
	}
	if got := s.fillMessageBackground(line, "", 20); got != line {
		t.Fatalf("empty background changed line: %q", got)
	}
}

// EOF: "theme_assistant_test.go"
