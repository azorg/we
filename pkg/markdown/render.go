// File: "render.go"

package markdown

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/pkg/diff"
)

var (
	headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	listRe    = regexp.MustCompile(`^(\s*)([-*+]|\d+\.)\s+(.*)$`)
	linkRe    = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	codeRe    = regexp.MustCompile("`([^`]+)`")
	boldRe    = regexp.MustCompile(`\*\*([^*]+)\*\*`)
)

// Render converts markdown text into sanitized display lines, applying ANSI
// styling when style.Colors is enabled. Fenced code blocks, diff blocks,
// headings, lists, blockquotes, links, inline code and bold are supported.
func Render(text string, style Style) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var out []string
	inFence := false
	fenceLang := ""
	var fenceLines []string
	flushFence := func() {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(fenceLang)), "diff") {
			base := style.CodeBlock
			for _, fl := range fenceLines {
				out = append(out, wrap("  "+sanitize(fl), base, style.Colors))
			}
			fenceLines = nil
			return
		}
		ds := diff.Style{Colors: style.Colors, Plus: style.Plus, Minus: style.Minus, Hunk: style.Hunk}
		for _, dl := range diff.Render(strings.Join(fenceLines, "\n"), ds) {
			out = append(out, "  "+dl)
		}
		fenceLines = nil
	}
	for _, raw := range lines {
		clean := sanitize(raw)
		trim := strings.TrimSpace(clean)
		if strings.HasPrefix(trim, "```") {
			if inFence {
				flushFence()
				inFence = false
				fenceLang = ""
			} else {
				inFence = true
				fenceLang = strings.TrimSpace(strings.TrimPrefix(trim, "```"))
			}
			continue
		}
		if inFence {
			fenceLines = append(fenceLines, clean)
			continue
		}
		if trim == "" {
			out = append(out, "")
			continue
		}
		if strings.HasPrefix(trim, "---") || strings.HasPrefix(trim, "***") {
			out = append(out, wrap("────────────────", style.Muted, style.Colors))
			continue
		}
		if m := headingRe.FindStringSubmatch(trim); m != nil {
			out = append(out, wrap(inline(m[2], style), style.Heading, style.Colors))
			continue
		}
		if strings.HasPrefix(trim, "> ") || trim == ">" {
			out = append(out, wrap("│ "+inline(strings.TrimSpace(strings.TrimPrefix(trim, ">")), style), style.Muted, style.Colors))
			continue
		}
		if m := listRe.FindStringSubmatch(clean); m != nil {
			indent := m[1]
			bullet := "•"
			if strings.HasSuffix(m[2], ".") {
				bullet = m[2]
			}
			out = append(out, wrap(indent+bullet+" "+inline(m[3], style), style.Muted, style.Colors))
			continue
		}
		out = append(out, inline(clean, style))
	}
	if inFence {
		flushFence()
	}
	return out
}

func inline(text string, style Style) string {
	// Protect code spans first by masking markers so bold/link rules do not
	// touch them.
	text = codeRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := codeRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return wrap(sub[1], style.Code, style.Colors)
	})
	text = boldRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := boldRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return wrap(sub[1], style.Bold, style.Colors)
	})
	text = linkRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := linkRe.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		label := sub[1]
		url := sub[2]
		if url == "" || url == label {
			return wrap(label, style.Link, style.Colors)
		}
		return wrap(label+" ("+url+")", style.Link, style.Colors)
	})
	return text
}

func sanitize(line string) string {
	var b strings.Builder
	for _, r := range line {
		if r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func wrap(text, sgr string, colors bool) string {
	if !colors || sgr == "" || text == "" {
		return text
	}
	return "\x1b[" + sgr + "m" + text + "\x1b[0m"
}

// VisibleWidth returns the display width of a line ignoring ANSI SGR escapes.
func VisibleWidth(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				i = j + 1
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		if size == 0 {
			size = 1
		}
		n++
		i += size
	}
	return n
}

// Truncate cuts a styled line to at most width visible runes, preserving
// ANSI SGR sequences and appending a reset if any escape was emitted.
func Truncate(s string, width int) string {
	if width <= 0 || VisibleWidth(s) <= width {
		return s
	}
	var b strings.Builder
	visible := 0
	sawANSI := false
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				b.WriteString(s[i : j+1])
				sawANSI = true
				i = j + 1
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if size == 0 {
			size = 1
		}
		if visible >= width {
			break
		}
		b.WriteRune(r)
		visible++
		i += size
	}
	if sawANSI {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

// Wrap splits a (possibly ANSI-styled) line into display lines no wider than
// width visible runes. Long words are broken to fit the width.
func Wrap(s string, width int) []string {
	if width <= 0 || VisibleWidth(s) <= width {
		return []string{s}
	}
	var out []string
	var cur strings.Builder
	curWidth := 0
	active := ""
	i := 0
	for i < len(s) {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				seq := s[i : j+1]
				cur.WriteString(seq)
				if strings.HasSuffix(seq, "m") {
					if seq == "\x1b[0m" || seq == "\x1b[m" {
						active = ""
					} else {
						active = seq
					}
				}
				i = j + 1
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if size == 0 {
			size = 1
		}
		rw := 1
		if r == '\t' {
			rw = 4
		}
		if curWidth+rw > width {
			out = append(out, cur.String())
			cur.Reset()
			curWidth = 0
			if active != "" {
				cur.WriteString(active)
			}
		}
		if r == '\n' {
			out = append(out, cur.String())
			cur.Reset()
			curWidth = 0
			if active != "" {
				cur.WriteString(active)
			}
			i += size
			continue
		}
		cur.WriteRune(r)
		curWidth += rw
		i += size
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// EOF: "render.go"
