// File: "fence_test.go"

package markdown

import (
	"strings"
	"testing"
)

// TestRenderNestedFenceKeepsInnerMermaidSource checks CommonMark fence
// lengths: a four-backtick fence wrapping a three-backtick mermaid block
// renders the source as a code block instead of letting the inner fence close
// the outer one and leaking the diagram source as plain text (BUG 0126).
func TestRenderNestedFenceKeepsInnerMermaidSource(t *testing.T) {
	src := "````\n```mermaid\ngraph LR\nA-->B\n```\n````"
	got := Render(src, DefaultStyle(false))
	want := []string{"  ```mermaid", "  graph LR", "  A-->B", "  ```"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("nested fence render = %q, want %q", got, want)
	}
}

// TestRenderFenceClosingRejectsTrailingInfo checks that a fence line with
// trailing text is code content, not a closing delimiter.
func TestRenderFenceClosingRejectsTrailingInfo(t *testing.T) {
	src := "```\n```text\n```"
	got := Render(src, DefaultStyle(false))
	want := []string{"  ```text"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("fence with trailing info render = %q, want %q", got, want)
	}
}

// EOF: "fence_test.go"
