// File: "table_test.go"

package luadoc

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/markdown"
)

func TestTextTables(t *testing.T) {
	const source = "Name | Value\n:---|---:\n界 | `one`\nabc |\n"
	d := document{overview: source + "\n```txt\n" + source + "```"}
	const want = "+------+-------+\n| Name | Value |\n+------+-------+\n| 界   | one   |\n| abc  |       |\n+------+-------+"
	if got := d.render(false); !strings.Contains(got, want) || strings.Count(got, "Name | Value\n:---|---:") != 1 {
		t.Fatalf("unexpected text:\n%s", got)
	}
	if !strings.Contains(d.render(true), d.overview) {
		t.Fatal("Markdown changed")
	}
}

func TestTextTableWrap(t *testing.T) {
	word := strings.Repeat("x", 100)
	d := document{overview: "| Key | Description |\n|---|---|\n| short | " + strings.Repeat("testing ", 12) + "|\n| long | " + word + " |"}
	got := d.render(false)
	if strings.Count(got, "testing") != 12 || strings.Count(got, "x") != 100 {
		t.Fatalf("broken words:\n%s", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "|") || strings.HasPrefix(line, "+") {
			if markdown.VisibleWidth(line) != 80 || (line[8] != '|' && line[8] != '+') {
				t.Fatalf("misaligned line: %q", line)
			}
		}
	}
}

// EOF: "table_test.go"
