// File: "latex_test.go"

package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/markdown"
)

// TestTranscriptLatexMathRendering checks math rendering in user and
// assistant transcript text (not thinking), plain/NO_COLOR safe.
func TestTranscriptLatexMathRendering(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.beginUserGroup("solve $E = mc^2$")
	s.beginAssistantGroup()
	s.sayMarkdown(`Result:

$$
\frac{a}{b}
$$

inline $x^2$`)
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"> solve E = mc²", "inline x²", "─"} {
		if !strings.Contains(joined, want) {
			t.Errorf("transcript missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, `\frac`) || strings.Contains(joined, "$x^2$") {
		t.Errorf("raw LaTeX leaked into transcript:\n%s", joined)
	}
	if strings.Contains(joined, "\x1b[") {
		t.Errorf("plain transcript emitted ANSI escapes:\n%q", joined)
	}
	filed, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = filed.Close() }()
	s.out = filed
	s.renderRawAt(filed, nil, 80, 24)
	for _, line := range lines {
		if markdown.VisibleWidth(line) > 80 {
			t.Errorf("transcript row wider than 80: %q", line)
		}
	}

	// Thinking text stays raw (math is not rendered there).
	thinking := newTranscriptTestSession(t)
	thinking.appendThinkingElement("formula $x^2$")
	rows := thinking.thinkingViewRows("formula $x^2$", true, "full", false)
	if len(rows) == 0 || !strings.Contains(rows[0].text, "$x^2$") || strings.Contains(rows[0].text, "x²") {
		t.Errorf("thinking math must stay raw: %+v", rows)
	}
}

// TestTranscriptLatexMathWidthFallback checks that a display layout wider
// than the transcript falls back to raw source instead of overflowing.
func TestTranscriptLatexMathWidthFallback(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.beginAssistantGroup()
	s.sayMarkdown(`$$
\frac{a+b}{c}
$$`)
	wide, _, _, _ := s.buildTranscriptData(80, false)
	if !strings.Contains(strings.Join(wide, "\n"), "───") {
		t.Errorf("display math missing at width 80: %q", wide)
	}
	narrow := s.renderMarkdownLinesWidth("$$\n"+`\frac{a+b}{c}`+"\n$$", "assistant", 2)
	joined := strings.Join(narrow, "\n")
	if !strings.Contains(joined, `\frac{a+b}{c}`) {
		t.Errorf("narrow markdown did not fall back to raw source: %q", joined)
	}
	if strings.Contains(joined, "───") {
		t.Errorf("over-wide math layout leaked at narrow width: %q", joined)
	}
}

// EOF: "latex_test.go"
