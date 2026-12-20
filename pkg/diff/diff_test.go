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

// EOF: "diff_test.go"
