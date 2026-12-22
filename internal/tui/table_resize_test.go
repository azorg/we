// File: "table_resize_test.go"

package tui

import (
	"strings"
	"testing"
)

func TestMarkdownTableResize(t *testing.T) {
	s := editorTestSession()
	el := transcriptElement{Kind: entryAssistant, Group: "assistant", Markdown: "| ID | Notes |\n| --- | --- |\n| 1 | " + strings.Repeat("слово ", 18) + "|"}
	for _, regular := range []bool{true, false} {
		for _, width := range []int{78, 158, 78} {
			rows := s.elementViewRowsAt(el, regular, width)
			if (len(rows) > 5) != (width == 78) {
				t.Fatalf("rows at %d: %d", width, len(rows))
			}
			for _, row := range rows {
				if VisibleWidthLine(row.text) > width {
					t.Errorf("overflow: %q", row.text)
				}
			}
		}
	}
}

func TestLiveAndPromptTable(t *testing.T) {
	s := editorTestSession()
	const src = "| ID | Notes |\n| --- | --- |\n| 1 | alpha beta gamma delta |"
	s.beginUserGroup(src)
	s.streamText = src
	for _, width := range []int{18, 60, 18} {
		lines, _, _, _ := s.buildTranscriptData(width, false)
		if strings.Count(strings.Join(lines, "\n"), "┌") != 2 {
			t.Fatalf("missing table: %q", lines)
		}
		for _, line := range lines {
			if strings.Contains(line, "┌") && !strings.Contains(line, "┐") {
				t.Errorf("broken frame: %q", line)
			}
		}
	}
}

// EOF: "table_resize_test.go"
