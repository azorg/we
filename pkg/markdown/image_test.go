// File: "image_test.go"

package markdown

import (
	"strings"
	"testing"
)

func TestRenderImageLineCallback(t *testing.T) {
	var gotAlt, gotSrc string
	style := DefaultStyle(true)
	style.Text = "32"
	style.Image = func(alt, src string) ([]string, bool) {
		gotAlt, gotSrc = alt, src
		return []string{"\x00img:" + src + "\x00"}, true
	}
	lines := Render("before\n\n  ![alt text](pic.png)  \n\nafter\n", style)
	if gotAlt != "alt text" || gotSrc != "pic.png" {
		t.Fatalf("callback args = %q, %q", gotAlt, gotSrc)
	}
	found := false
	for _, line := range lines {
		if line == "\x00img:pic.png\x00" {
			found = true
			// Callback lines are emitted verbatim: no base SGR wrapping.
			if strings.Contains(line, "\x1b[") {
				t.Fatalf("image line styled: %q", line)
			}
		}
	}
	if !found {
		t.Fatalf("image line missing:\n%q", lines)
	}
	if len(lines) != 5 {
		t.Fatalf("lines = %q, want before/blank/image/blank/after", lines)
	}
	if lines[2] != "\x00img:pic.png\x00" {
		t.Fatalf("image line = %q", lines[2])
	}
}

func TestRenderImageCallbackDeclinedFallsBackToLink(t *testing.T) {
	style := DefaultStyle(false)
	style.Image = func(alt, src string) ([]string, bool) { return nil, false }
	lines := Render("![alt](pic.png)", style)
	if len(lines) != 1 || lines[0] != "alt (pic.png)" {
		t.Fatalf("declined callback = %q", lines)
	}
}

func TestRenderImageWithoutCallbackIsLink(t *testing.T) {
	lines := Render("![alt](pic.png)", DefaultStyle(false))
	if len(lines) != 1 || lines[0] != "alt (pic.png)" {
		t.Fatalf("plain image = %q", lines)
	}
	// An image sharing a line with text renders as a link too.
	lines = Render("text ![alt](pic.png) tail", DefaultStyle(false))
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "alt (pic.png)") || strings.Contains(joined, "!") {
		t.Fatalf("inline image = %q", joined)
	}
}

func TestRenderImageInsideBlocksStaysText(t *testing.T) {
	style := DefaultStyle(false)
	called := false
	style.Image = func(alt, src string) ([]string, bool) {
		called = true
		return []string{"IMG"}, true
	}
	// Fenced code keeps the literal markdown source.
	lines := Render("```\n![alt](pic.png)\n```\n", style)
	if called {
		t.Fatalf("callback called inside a code fence")
	}
	if !strings.Contains(strings.Join(lines, "\n"), "![alt](pic.png)") {
		t.Fatalf("fence content lost: %q", lines)
	}
	// List items and quotes are not standalone image lines.
	called = false
	_ = Render("- ![alt](pic.png)\n> ![alt](pic.png)\n", style)
	if called {
		t.Fatalf("callback called for list/quote image")
	}
}

func TestIsImageLine(t *testing.T) {
	yes := []string{"![alt](pic.png)", "  ![](/redacted-1-9a85/redacted-2-92d5.png)  ", "![a](data:image/png;base64,QUJD)"}
	for _, line := range yes {
		if !IsImageLine(line) {
			t.Errorf("IsImageLine(%q) = false", line)
		}
	}
	no := []string{"", "text ![a](b)", "![a](b) tail", "# ![a](b)", "![](", "![a]()"}
	for _, line := range no {
		if IsImageLine(line) {
			t.Errorf("IsImageLine(%q) = true", line)
		}
	}
}

// EOF: "image_test.go"
