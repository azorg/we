// File: "diff_test.go"

package diff

import (
	"strings"
	"testing"
)

func TestRenderUnifiedDiff(t *testing.T) {
	src := "--- a\n+++ b\n@@ -1 +1 @@\n-old\n+new\n context\n"
	plain := strings.Join(Render(src, DefaultStyle(false)), "\n")
	for _, want := range []string{"--- a", "+++ b", "@@ -1 +1 @@", "-old", "+new", " context"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain diff missing %q:\n%s", want, plain)
		}
	}
	colored := strings.Join(Render(src, DefaultStyle(true)), "\n")
	if !strings.Contains(colored, "\x1b[") {
		t.Errorf("colored diff has no ANSI")
	}
	if strings.Contains(strings.Join(Render("+x\x1b[31m", DefaultStyle(false)), ""), "\x1b") {
		t.Errorf("diff sanitization failed")
	}
}

func TestRenderStripsWholeAnsiSequences(t *testing.T) {
	src := "\x1b[38;5;244m+++ b/file.go\x1b[0m\n+x\x1b[31m\x1b[0m\n\x1b]0;title\x07 context\n"
	joined := strings.Join(Render(src, DefaultStyle(false)), "\n")
	for _, want := range []string{"+++ b/file.go", "+x", " context"} {
		if !strings.Contains(joined, want) {
			t.Errorf("plain diff missing %q: %q", want, joined)
		}
	}
	for _, leaked := range []string{"[38;5;244m", "[0m", "[31m", "0;title"} {
		if strings.Contains(joined, leaked) {
			t.Errorf("escape remnant %q leaked: %q", leaked, joined)
		}
	}
}

func TestRenderStripsC1Controls(t *testing.T) {
	joined := strings.Join(Render("+a\u0085b\u009cc", DefaultStyle(false)), "\n")
	if joined != "+abc" {
		t.Errorf("C1 controls not stripped: %q", joined)
	}
}

// EOF: "diff_test.go"
