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
	base := joinSGR(style.Text, style.Background)
	emit := func(line string) {
		if line != "" && style.Colors && base != "" {
			line = strings.ReplaceAll(line, "\x1b[0m", "\x1b[0m\x1b["+base+"m")
			line = "\x1b[" + base + "m" + line + "\x1b[0m"
		}
		out = append(out, line)
	}
	inFence := false
	fenceLang := ""
	var fenceLines []string
	flushFence := func() {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(fenceLang)), "diff") {
			for _, fl := range fenceLines {
				emit(wrapStyled("  "+sanitize(fl), style.CodeBlock, style))
			}
			fenceLines = nil
			return
		}
		ds := diff.Style{Colors: style.Colors, Plus: style.Plus, Minus: style.Minus, Hunk: style.Hunk}
		for _, dl := range diff.Render(strings.Join(fenceLines, "\n"), ds) {
			emit("  " + dl)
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
			emit("")
			continue
		}
		if strings.HasPrefix(trim, "---") || strings.HasPrefix(trim, "***") {
			emit(wrapStyled("────────────────", style.Muted, style))
			continue
		}
		if m := headingRe.FindStringSubmatch(trim); m != nil {
			emit(wrapStyled(inline(m[2], style), style.Heading, style))
			continue
		}
		if strings.HasPrefix(trim, "> ") || trim == ">" {
			emit(wrapStyled("│ "+inline(strings.TrimSpace(strings.TrimPrefix(trim, ">")), style), style.Muted, style))
			continue
		}
		if m := listRe.FindStringSubmatch(clean); m != nil {
			indent := m[1]
			bullet := "•"
			if strings.HasSuffix(m[2], ".") {
				bullet = m[2]
			}
			emit(wrapStyled(indent+bullet+" "+inline(m[3], style), style.Muted, style))
			continue
		}
		emit(inline(clean, style))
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
		return wrapStyled(sub[1], style.Code, style)
	})
	text = boldRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := boldRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return wrapStyled(sub[1], style.Bold, style)
	})
	text = linkRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := linkRe.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		label := sub[1]
		url := sub[2]
		if url == "" || url == label {
			return wrapStyled(label, style.Link, style)
		}
		return wrapStyled(label+" ("+url+")", style.Link, style)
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
		if r < minPrintableRune || r == maxASCIIRune || HiddenRune(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func joinSGR(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), ";")
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ";")
}

func wrapStyled(text, sgr string, style Style) string {
	if !style.Colors || text == "" {
		return text
	}
	code := joinSGR(sgr, style.Text, style.Background)
	if code == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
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
		r, size := utf8.DecodeRuneInString(s[i:])
		if size == 0 {
			size = 1
		}
		n += RuneWidth(r)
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
		rw := RuneWidth(r)
		if visible+rw > width {
			break
		}
		b.WriteRune(r)
		visible += rw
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
	if width <= 0 {
		return []string{s}
	}
	parts := strings.Split(s, "\n")
	var out []string
	for i, part := range parts {
		if part == "" {
			if i < len(parts)-1 || len(parts) == 1 {
				out = append(out, "")
			}
			continue
		}
		out = append(out, wrapLine(part, width)...)
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

type wrapAtom struct {
	text  string
	width int
	brk   bool
	ansi  bool
}

func wrapAtoms(line string) []wrapAtom {
	var atoms []wrapAtom
	for i := 0; i < len(line); {
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && line[j] != 'm' {
				j++
			}
			if j < len(line) {
				atoms = append(atoms, wrapAtom{text: line[i : j+1], ansi: true})
				i = j + 1
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(line[i:])
		if size == 0 {
			size = 1
		}
		w := RuneWidth(r)
		if r < 32 && r != '\t' {
			i += size
			continue
		}
		atoms = append(atoms, wrapAtom{text: line[i : i+size], width: w, brk: r == ' ' || r == '\t'})
		i += size
	}
	return atoms
}

func atomsString(atoms []wrapAtom) string {
	var b strings.Builder
	for _, a := range atoms {
		b.WriteString(a.text)
	}
	return b.String()
}

func atomsWidth(atoms []wrapAtom) int {
	w := 0
	for _, a := range atoms {
		w += a.width
	}
	return w
}

func trimTrailingBreaks(atoms []wrapAtom) []wrapAtom {
	end := len(atoms)
	for end > 0 && atoms[end-1].brk {
		end--
	}
	return atoms[:end]
}

func lastBreak(atoms []wrapAtom) int {
	for i := len(atoms) - 1; i >= 0; i-- {
		if atoms[i].brk {
			return i
		}
	}
	return -1
}

// wrapLine word-wraps one logical line at width, respecting ANSI SGR
// sequences (width zero) and breaking long words only when unavoidable.
func wrapLine(line string, width int) []string {
	if VisibleWidth(line) <= width {
		return []string{line}
	}
	atoms := wrapAtoms(line)
	var out []string
	var cur []wrapAtom
	curW := 0
	active := ""
	emit := func(a []wrapAtom) {
		lineAtoms := trimTrailingBreaks(a)
		if atomsWidth(lineAtoms) == 0 && len(lineAtoms) == 0 {
			return
		}
		out = append(out, atomsString(lineAtoms))
	}
	newLine := func() []wrapAtom {
		if active == "" {
			return nil
		}
		return []wrapAtom{{text: active, ansi: true}}
	}
	for _, a := range atoms {
		if a.ansi {
			cur = append(cur, a)
			if strings.HasPrefix(a.text, "\x1b[") && strings.HasSuffix(a.text, "m") {
				if a.text == "\x1b[0m" || a.text == "\x1b[m" {
					active = ""
				} else {
					active = a.text
				}
			}
			continue
		}
		for {
			if curW+a.width <= width {
				cur = append(cur, a)
				curW += a.width
				break
			}
			if a.brk {
				// Drop the whitespace at the wrap boundary.
				emit(cur)
				cur = newLine()
				curW = atomsWidth(cur)
				break
			}
			if brk := lastBreak(cur); brk > 0 {
				left := cur[:brk]
				right := append([]wrapAtom(nil), cur[brk+1:]...)
				emit(left)
				cur = append(newLine(), right...)
				curW = atomsWidth(cur)
				continue
			}
			if len(cur) > 0 && atomsWidth(cur) > 0 {
				emit(cur)
				cur = newLine()
				curW = atomsWidth(cur)
				continue
			}
			// A single atom wider than the remaining width (wide rune); put it
			// on its own line to make progress.
			cur = append(cur, a)
			curW += a.width
			break
		}
	}
	cur = trimTrailingBreaks(cur)
	if len(cur) > 0 || len(out) == 0 {
		out = append(out, atomsString(cur))
	}
	// Avoid emitting empty lines caused by accidental double breaks.
	filtered := make([]string, 0, len(out))
	for i, l := range out {
		if l == "" && i < len(out)-1 && len(filtered) > 0 && filtered[len(filtered)-1] == "" {
			continue
		}
		filtered = append(filtered, l)
	}
	return filtered
}

// EOF: "render.go"
