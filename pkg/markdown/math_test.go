// File: "math_test.go"

package markdown

import (
	"strings"
	"testing"
)

// TestRenderInlineAndBlockMath checks pi-compatible inline and display math.
func TestRenderInlineAndBlockMath(t *testing.T) {
	cases := []struct {
		name  string
		src   string
		width int
		want  []string
	}{
		{"inline dollar", "$E = mc^2$", 0, []string{"E = mc²"}},
		{"inline paren", `The value \(a^2 + b^2\) is`, 0, []string{"The value a² + b² is"}},
		{"inline double dollar", `a $$\frac{a}{b}$$ b`, 0, []string{"a a/b b"}},
		{"inline bracket", `a \[x^2\] b`, 0, []string{"a x² b"}},
		{"block dollar same line", `$$\frac{a}{b}$$`, 0, []string{"a", "─", "b"}},
		{"block dollar multiline", "$$\n\\frac{a+b}{c}\n$$", 0, []string{"a+b", "───", " c"}},
		{"block bracket", `\[ x^2 \]`, 0, []string{"x²"}},
		{"block matrix", "$$\n\\begin{pmatrix} a & b \\\\ c & d \\end{pmatrix}\n$$", 0, []string{"⎛ a │ b ⎞", "⎝ c │ d ⎠"}},
		{"currency stays raw", "costs $5 and $10", 0, []string{"costs $5 and $10"}},
		{"inline code stays code", "`$x^2$`", 0, []string{"$x^2$"}},
	}
	for _, tc := range cases {
		style := DefaultStyle(false)
		style.Width = tc.width
		got := Render(tc.src, style)
		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s: Render(%q) = %q, want %q", tc.name, tc.src, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
}

// TestRenderMathFallback checks raw-source fallback for unsupported formulas
// and for display math wider than the available width.
func TestRenderMathFallback(t *testing.T) {
	plain := DefaultStyle(false)
	if got := strings.Join(Render(`$\unknown$`, plain), "\n"); got != `$\unknown$` {
		t.Errorf("unsupported inline = %q, want raw source", got)
	}
	if got := strings.Join(Render(`$$\unknown$$`, plain), "\n"); got != `$$\unknown$$` {
		t.Errorf("unsupported block = %q, want raw source", got)
	}
	narrow := DefaultStyle(false)
	narrow.Width = 2
	got := strings.Join(Render(`$$\frac{a+b}{c}$$`, narrow), "\n")
	if got != `$$\frac{a+b}{c}$$` {
		t.Errorf("over-wide block = %q, want raw source", got)
	}
	inlineNarrow := DefaultStyle(false)
	inlineNarrow.Width = 2
	if got := strings.Join(Render(`$a+b$`, inlineNarrow), "\n"); got != `$a+b$` {
		t.Errorf("over-wide inline = %q, want raw source", got)
	}
	// A display layout that fits the width is still rendered.
	okStyle := DefaultStyle(false)
	okStyle.Width = 3
	if got := strings.Join(Render(`$$\frac{a+b}{c}$$`, okStyle), "\n"); got != "a+b\n───\n c" {
		t.Errorf("fitting block = %q, want rendered layout", got)
	}
}

// TestRenderMathPendingStreaming checks that unterminated formulas stay raw
// and are not processed as markdown during streaming.
func TestRenderMathPendingStreaming(t *testing.T) {
	colored := DefaultStyle(true)
	got := strings.Join(Render("$x^2 **bold**", colored), "\n")
	if !strings.Contains(got, "$x^2 **bold**") {
		t.Errorf("pending inline did not stay raw: %q", got)
	}
	if strings.Contains(got, "\x1b[1m") {
		t.Errorf("pending inline remainder was markdown-formatted: %q", got)
	}
	block := strings.Join(Render("$$\nx^2 **b**", DefaultStyle(false)), "\n")
	if block != "$$\nx^2 **b**" {
		t.Errorf("pending block = %q, want raw source", block)
	}
	bracket := strings.Join(Render("\\[\nx^2", DefaultStyle(false)), "\n")
	if bracket != "\\[\nx^2" {
		t.Errorf("pending bracket block = %q, want raw source", bracket)
	}
	// A closed formula on one line is not pending.
	if got := strings.Join(Render("$x^2$", DefaultStyle(false)), "\n"); got != "x²" {
		t.Errorf("closed inline = %q", got)
	}
}

// TestRenderMathPlainAndFences checks plain/NO_COLOR output and that fenced
// code blocks stay code, never math (pi semantics).
func TestRenderMathPlainAndFences(t *testing.T) {
	plain := Render("$E = mc^2$\n\n$$\n\\frac{a}{b}\n$$", DefaultStyle(false))
	joined := strings.Join(plain, "\n")
	if !strings.Contains(joined, "E = mc²") || !strings.Contains(joined, "a\n─\nb") {
		t.Errorf("plain math missing: %q", joined)
	}
	if strings.Contains(joined, "\x1b[") {
		t.Errorf("plain math emitted ANSI escapes: %q", joined)
	}
	fencedLatex := strings.Join(Render("```latex\nx^2\n```", DefaultStyle(false)), "\n")
	if !strings.Contains(fencedLatex, "[latex text fallback]") || !strings.Contains(fencedLatex, "x^2") {
		t.Errorf("fenced latex fallback changed: %q", fencedLatex)
	}
	if strings.Contains(fencedLatex, "x²") {
		t.Errorf("fenced latex was rendered as math: %q", fencedLatex)
	}
	fencedMath := strings.Join(Render("```\n$$x^2$$\n```", DefaultStyle(false)), "\n")
	if !strings.Contains(fencedMath, "$$x^2$$") || strings.Contains(fencedMath, "x²") {
		t.Errorf("fenced code was processed as math: %q", fencedMath)
	}
}

// TestRenderInlineMathOnly checks the exported user-prompt helper.
func TestRenderInlineMathOnly(t *testing.T) {
	if got := RenderInlineMath("solve $E = mc^2$!", 40); got != "solve E = mc²!" {
		t.Errorf("RenderInlineMath = %q", got)
	}
	if got := RenderInlineMath("keep $\\unknown$ raw", 40); got != "keep $\\unknown$ raw" {
		t.Errorf("RenderInlineMath unsupported = %q", got)
	}
	if got := RenderInlineMath("wide $a+b$", 2); got != "wide $a+b$" {
		t.Errorf("RenderInlineMath over-wide = %q", got)
	}
	if got := RenderInlineMath("pending $x^2", 40); got != "pending $x^2" {
		t.Errorf("RenderInlineMath pending = %q", got)
	}
}

// EOF: "math_test.go"
