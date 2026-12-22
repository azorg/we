// File: "latex_test.go"

package latex

import (
	"strings"
	"testing"
)

// TestRenderSymbolsAndOperators checks symbol table coverage and operator
// spacing against pi-tui 1.10.0 renderLatex output.
func TestRenderSymbolsAndOperators(t *testing.T) {
	cases := []struct {
		src     string
		display bool
		want    string
		wantOk  bool
	}{
		{"", false, "", true},
		{"x", false, "x", true},
		{`\alpha + \beta = \gamma`, false, "α + β = γ", true},
		{`a \cdot b \times c`, false, "a · b × c", true},
		{`x \le y \ne z \to \infty`, false, "x ≤ y ≠ z → ∞", true},
		{`\sin x + \cos y`, false, "sin x + cos y", true},
		{`\mathbb{R}^n`, false, "ℝⁿ", true},
		{`\left( x \right)`, false, "( x )", true},
		{`\left\{ x \right\}`, false, "{ x }", true},
		{`\not=`, false, "≠", true},
		{`\not\in`, false, "∉", true},
		{`\mod n`, false, "mod n", true},
		{`a = b < c > d`, false, "a = b < c > d", true},
		{`\; \, \! x`, false, "x", true},
		{`\operatorname{argmax}_x f(x)`, false, "argmax[x] f(x)", true},
	}
	for _, tc := range cases {
		got, ok := Render(tc.src, Options{Display: tc.display})
		if ok != tc.wantOk || (ok && got != tc.want) {
			t.Errorf("Render(%q, display=%v) = (%q, %v), want (%q, %v)",
				tc.src, tc.display, got, ok, tc.want, tc.wantOk)
		}
	}
}

// TestRenderScripts checks superscript/subscript formatting and display
// stacking.
func TestRenderScripts(t *testing.T) {
	cases := []struct {
		src     string
		display bool
		want    string
	}{
		{"x^2", false, "x²"},
		{"x_i", false, "xᵢ"},
		{"x^{10}", false, "x¹⁰"},
		{"x^{n+1}", false, "xⁿ⁺¹"},
		{"x^{n+1}", true, "xⁿ⁺¹"},
		{"x^{a/b}", true, "x^(a/b)"},
		{"x^{AB}", true, " AB\nx"},
		{"x^{ab}", true, "xᵃᵇ"},
		{"E = mc^2", false, "E = mc²"},
	}
	for _, tc := range cases {
		got, ok := Render(tc.src, Options{Display: tc.display})
		if !ok {
			t.Errorf("Render(%q, display=%v) failed", tc.src, tc.display)
			continue
		}
		if strings.TrimSpace(got) != strings.TrimSpace(tc.want) && got != tc.want {
			t.Errorf("Render(%q, display=%v) = %q, want %q", tc.src, tc.display, got, tc.want)
		}
	}
}

// TestRenderFractionsAndRoots checks stacked display fractions, inline
// fractions and roots.
func TestRenderFractionsAndRoots(t *testing.T) {
	cases := []struct {
		src     string
		display bool
		want    string
	}{
		{`\frac{a}{b}`, false, "a/b"},
		{`\frac{a}{b}`, true, "a\n─\nb"},
		{`\frac{a+b}{c}`, true, "a+b\n───\n c"},
		{`\frac{1}{x+1}`, true, " 1\n───\nx+1"},
		{`\frac{\frac{a}{b}}{c}`, true, "a/b\n───\n c"},
		{`\frac{\frac{a}{b}}{c}`, false, "(a/b)/c"},
		{`\tfrac{a}{b}`, true, "a/b"},
		{`\dfrac{a}{b}`, true, "a\n─\nb"},
		{`\sqrt{x}`, false, "√x"},
		{`\sqrt{x+1}`, false, "√(x+1)"},
		{`\sqrt[3]{x}`, false, "∛x"},
		{`\sqrt[4]{x}`, false, "∜x"},
		{`\sqrt[n]{x}`, false, "ⁿ√x"},
	}
	for _, tc := range cases {
		got, ok := Render(tc.src, Options{Display: tc.display})
		if !ok || got != tc.want {
			t.Errorf("Render(%q, display=%v) = (%q, %v), want %q", tc.src, tc.display, got, ok, tc.want)
		}
	}
}

// TestRenderMatricesAndCases checks matrix delimiters, cell alignment and the
// cases environment.
func TestRenderMatricesAndCases(t *testing.T) {
	cases := []struct {
		src     string
		display bool
		want    string
	}{
		{
			`\begin{matrix} a & b \\ c & d \end{matrix}`,
			false,
			"a │ b\nc │ d",
		},
		{
			`\begin{pmatrix} a & b \\ c & d \end{pmatrix}`,
			false,
			"⎛ a │ b ⎞\n⎝ c │ d ⎠",
		},
		{
			`\begin{bmatrix} 1 & 2 \\ 3 & 4 \end{bmatrix}`,
			false,
			"⎡ 1 │ 2 ⎤\n⎣ 3 │ 4 ⎦",
		},
		{
			`\begin{cases} x & x > 0 \\ -x & x \le 0 \end{cases}`,
			true,
			"⎧ x  if x > 0\n⎨\n⎩ -x if x ≤ 0",
		},
		{
			`\begin{cases} a & b \end{cases}`,
			false,
			"⎧ a if b",
		},
		{
			`\begin{aligned} a &= b \\ c &= d \end{aligned}`,
			true,
			"a = b\nc = d",
		},
	}
	for _, tc := range cases {
		got, ok := Render(tc.src, Options{Display: tc.display})
		if !ok || got != tc.want {
			t.Errorf("Render(%q, display=%v) = (%q, %v), want %q", tc.src, tc.display, got, ok, tc.want)
		}
	}
}

// TestRenderOperatorsAndLimits checks display limits and inline fallbacks.
func TestRenderOperatorsAndLimits(t *testing.T) {
	cases := []struct {
		src     string
		display bool
		want    string
	}{
		{`\sum_{i=1}^{n} i`, false, "∑ᵢ₌₁ⁿ i"},
		{`\sum_{i=1}^{n} i`, true, " n\n ∑  i\ni=1"},
		{`\int_0^1 x dx`, true, "1\n∫ x dx\n0"},
		{`\lim_{x \to 0} f(x)`, true, "lim f(x)\nx→0"},
		{`\operatorname*{argmax}_x f(x)`, true, "argmax f(x)\n  x"},
		{`\overset{a}{b}`, false, "bᵃ"},
		{`\underset{a}{b}`, false, "bₐ"},
	}
	for _, tc := range cases {
		got, ok := Render(tc.src, Options{Display: tc.display})
		if !ok || strings.TrimSpace(got) != strings.TrimSpace(tc.want) {
			t.Errorf("Render(%q, display=%v) = (%q, %v), want %q", tc.src, tc.display, got, ok, tc.want)
		}
	}
}

// TestRenderTextAndWrappers checks \text, font wrappers, accents and binom.
func TestRenderTextAndWrappers(t *testing.T) {
	cases := []struct {
		src     string
		display bool
		want    string
	}{
		{`\text{hello world}`, false, "hello world"},
		{`\text{Привет мир}`, false, "Привет мир"},
		{`\mathbf{v}`, false, "v"},
		{`\vec{x}`, false, "x⃗"},
		{`\hat{xy}`, false, "hat(xy)"},
		{`\binom{n}{k}`, false, "(n choose k)"},
		{`\boxed{x}`, false, "[x]"},
		{`\pmod{n}`, false, "(mod n)"},
	}
	for _, tc := range cases {
		got, ok := Render(tc.src, Options{Display: tc.display})
		if !ok || got != tc.want {
			t.Errorf("Render(%q, display=%v) = (%q, %v), want %q", tc.src, tc.display, got, ok, tc.want)
		}
	}
}

// TestRenderUnsupportedAndMalformed verifies ok=false for unsupported commands
// and malformed syntax.
func TestRenderUnsupportedAndMalformed(t *testing.T) {
	for _, src := range []string{
		`\unknown`,
		`\textcolor{red}{x}`,
		`{a`,
		`a}`,
		`\frac{a}`,
		`a^`,
		`\begin{unknown}x\end{unknown}`,
		`\begin{matrix} a \end{pmatrix}`,
	} {
		if got, ok := Render(src, Options{}); ok {
			t.Errorf("Render(%q) = (%q, true), want ok=false", src, got)
		}
	}
}

// TestRenderBoundsAndNoPanic checks bounded input, deep nesting and arbitrary
// bytes never panic and fall back when over budget.
func TestRenderBoundsAndNoPanic(t *testing.T) {
	if _, ok := Render(strings.Repeat("x", maxSourceBytes+1), Options{}); ok {
		t.Errorf("oversized source accepted")
	}
	deep := strings.Repeat("{", 200) + "x" + strings.Repeat("}", 200)
	if got, ok := Render(deep, Options{}); ok {
		t.Errorf("deeply nested source accepted: %q", got)
	}
	many := strings.Repeat(`\frac{a}{b} `, maxNodes+1)
	if got, ok := Render(many, Options{Display: true}); ok {
		t.Errorf("node overflow accepted: %q", got)
	}
	for i := 0; i < 256; i++ {
		src := string([]byte{byte(i), '\'', '\\', '^', '_', '{', '}', '$'})
		_, _ = Render(src, Options{Display: i%2 == 0})
	}
}

// FuzzRender checks that arbitrary input never panics and stays bounded.
func FuzzRender(f *testing.F) {
	for _, seed := range []string{`x^2`, `\frac{a}{b}`, `\begin{matrix}a&b\\c&d\end{matrix}`, `\text{hi}`, `\unknown`} {
		f.Add(seed, false)
		f.Add(seed, true)
	}
	f.Fuzz(func(t *testing.T, src string, display bool) {
		out, ok := Render(src, Options{Display: display})
		if !ok {
			return
		}
		if len(out) > maxOutputBytes || strings.Count(out, "\n")+1 > maxOutputLines {
			t.Fatalf("output exceeds bounds")
		}
	})
}

// EOF: "latex_test.go"
