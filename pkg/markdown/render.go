// File: "render.go"

package markdown

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/pkg/diff"
)

var (
	headingRe       = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	listRe          = regexp.MustCompile(`^(\s*)([-*+]|\d+\.)\s+(.*)$`)
	linkRe          = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	codeRe          = regexp.MustCompile("`([^`]+)`")
	boldRe          = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	strikeRe        = regexp.MustCompile(`~~([^~\n]+)~~`)
	italicStarRe    = regexp.MustCompile(`\*([^*\n]+)\*`)
	italicUnderRe   = regexp.MustCompile(`(^|[^A-Za-z0-9_])_([^_\n]+)_([^A-Za-z0-9_]|$)`)
	tableSepCellRe  = regexp.MustCompile(`^:?-{3,}:?$`)
	highlightWordRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	numberRe        = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?|^0x[0-9A-Fa-f]+`)
)

var syntaxKeywords = map[string]bool{
	"func": true, "package": true, "import": true, "return": true, "if": true,
	"else": true, "for": true, "range": true, "var": true, "const": true,
	"type": true, "struct": true, "interface": true, "go": true, "defer": true,
	"select": true, "case": true, "switch": true, "default": true, "break": true,
	"continue": true, "map": true, "chan": true, "nil": true, "true": true,
	"false": true, "def": true, "class": true, "from": true, "as": true,
	"with": true, "try": true, "except": true, "finally": true, "lambda": true,
	"in": true, "is": true, "not": true, "and": true, "or": true, "pass": true,
	"raise": true, "yield": true, "async": true, "await": true, "let": true,
	"function": true, "export": true, "new": true, "this": true, "null": true,
	"undefined": true, "echo": true, "then": true, "fi": true, "do": true,
	"done": true, "elif": true, "local": true, "until": true, "while": true,
}

// Render converts markdown text into sanitized display lines, applying ANSI
// styling when style.Colors is enabled. Fenced code blocks (including syntax
// highlighting, Mermaid diagrams per style.Mermaid and LaTeX/Mermaid text
// fallback), diff blocks, headings, lists, blockquotes, tables, links/OSC 8,
// hr, inline code and bold/italic/strike are supported.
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
	flushFence := func(closed bool) {
		lang := strings.ToLower(strings.TrimSpace(fenceLang))
		if strings.HasPrefix(lang, "diff") {
			ds := diff.Style{Colors: style.Colors, Plus: style.Plus, Minus: style.Minus, Hunk: style.Hunk}
			for _, dl := range diff.Render(strings.Join(fenceLines, "\n"), ds) {
				emit("  " + dl)
			}
			fenceLines = nil
			return
		}
		if firstField(lang) == "mermaid" && renderMermaidFence(fenceLines, closed, style, emit) {
			fenceLines = nil
			return
		}
		if firstField(lang) == "mermaid" || lang == "latex" || lang == "math" || lang == "tex" {
			emitFallbackFence(lang, fenceLines, style, emit)
			fenceLines = nil
			return
		}
		for _, fl := range fenceLines {
			line := sanitize(fl)
			if style.Colors && lang != "" {
				line = highlightCode(line, lang, style)
			}
			emit(wrapStyled("  "+line, style.CodeBlock, style))
		}
		fenceLines = nil
	}
	for i := 0; i < len(lines); i++ {
		raw := lines[i]
		clean := sanitize(raw)
		trim := strings.TrimSpace(clean)
		if strings.HasPrefix(trim, "```") {
			if inFence {
				flushFence(true)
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
		if match, ok := matchBlockMath(strings.Join(lines[i:], "\n")); ok {
			for _, ml := range renderMathBlock(match, style) {
				emit(sanitize(ml))
			}
			i += match.consumed - 1
			continue
		}
		if header, rows, consumed, ok := parseTable(lines, i); ok {
			for _, tl := range renderTable(header, rows, style) {
				emit(tl)
			}
			i += consumed - 1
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
		flushFence(false)
	}
	return out
}

func inline(text string, style Style) string {
	var codes []string
	text = codeRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := codeRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		idx := len(codes)
		codes = append(codes, sub[1])
		return "\x00" + strconv.Itoa(idx) + "\x00"
	})
	text, mathValues := tokenizeInlineMath(text, style.Width)
	text = boldRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := boldRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return wrapStyled(sub[1], style.Bold, style)
	})
	text = strikeRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := strikeRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return wrapStyled(sub[1], style.Strike, style)
	})
	text = italicStarRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := italicStarRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return wrapStyled(sub[1], style.Italic, style)
	})
	text = italicUnderRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := italicUnderRe.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		return sub[1] + wrapStyled(sub[2], style.Italic, style) + sub[3]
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
		if style.Hyperlinks && style.Colors {
			return wrapStyled(osc8Link(label, url), style.Link, style)
		}
		return wrapStyled(label+" ("+url+")", style.Link, style)
	})
	for i, code := range codes {
		text = strings.ReplaceAll(text, "\x00"+strconv.Itoa(i)+"\x00", wrapStyled(code, style.Code, style))
	}
	return restoreInlineMath(text, mathValues)
}

func osc8Link(label, url string) string {
	url = sanitize(url)
	return "\x1b]8;;" + url + "\x1b\\" + label + "\x1b]8;;\x1b\\"
}

func highlightCode(line, lang string, style Style) string {
	commentPrefix := "//"
	switch lang {
	case "python", "py", "sh", "shell", "bash", "yaml", "yml", "ruby", "rb", "toml":
		commentPrefix = "#"
	}
	var b strings.Builder
	for i := 0; i < len(line); {
		if strings.HasPrefix(line[i:], commentPrefix) {
			b.WriteString(wrapStyled(line[i:], style.SyntaxComment, style))
			break
		}
		c := line[i]
		if c == '"' || c == '\'' || c == '`' {
			j := i + 1
			for j < len(line) {
				if line[j] == '\\' && c != '`' && j+1 < len(line) {
					j += 2
					continue
				}
				if line[j] == c {
					j++
					break
				}
				j++
			}
			b.WriteString(wrapStyled(line[i:j], style.SyntaxString, style))
			i = j
			continue
		}
		if (c >= '0' && c <= '9') && (i == 0 || !isIdentByte(line[i-1])) {
			if loc := numberRe.FindStringIndex(line[i:]); loc != nil && loc[0] == 0 {
				b.WriteString(wrapStyled(line[i:i+loc[1]], style.SyntaxNumber, style))
				i += loc[1]
				continue
			}
		}
		if isIdentStart(c) {
			loc := highlightWordRe.FindStringIndex(line[i:])
			if loc != nil && loc[0] == 0 {
				word := line[i : i+loc[1]]
				if syntaxKeywords[strings.ToLower(word)] {
					b.WriteString(wrapStyled(word, style.SyntaxKeyword, style))
				} else {
					b.WriteString(word)
				}
				i += loc[1]
				continue
			}
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentByte(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func isTableSeparator(trim string) bool {
	cells := splitTableRow(trim)
	if len(cells) < 2 {
		return false
	}
	for _, cell := range cells {
		if !tableSepCellRe.MatchString(strings.TrimSpace(cell)) {
			return false
		}
	}
	return true
}

func splitTableRow(trim string) []string {
	trim = strings.TrimSpace(trim)
	trim = strings.TrimPrefix(trim, "|")
	trim = strings.TrimSuffix(trim, "|")
	parts := strings.Split(trim, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

func parseTable(lines []string, i int) ([]string, [][]string, int, bool) {
	if i+1 >= len(lines) {
		return nil, nil, 0, false
	}
	headerLine := strings.TrimSpace(sanitize(lines[i]))
	sepLine := strings.TrimSpace(sanitize(lines[i+1]))
	if !strings.Contains(headerLine, "|") || !isTableSeparator(sepLine) {
		return nil, nil, 0, false
	}
	header := splitTableRow(headerLine)
	sep := splitTableRow(sepLine)
	if len(header) < 2 || len(header) != len(sep) {
		return nil, nil, 0, false
	}
	rows := [][]string{}
	consumed := 2
	for j := i + 2; j < len(lines); j++ {
		trim := strings.TrimSpace(sanitize(lines[j]))
		if trim == "" || !strings.Contains(trim, "|") || strings.HasPrefix(trim, "```") {
			break
		}
		cells := splitTableRow(trim)
		for len(cells) < len(header) {
			cells = append(cells, "")
		}
		if len(cells) > len(header) {
			cells = cells[:len(header)]
		}
		rows = append(rows, cells)
		consumed++
	}
	return header, rows, consumed, true
}

func renderTable(header []string, rows [][]string, style Style) []string {
	cols := len(header)
	widths := make([]int, cols)
	for c, cell := range header {
		widths[c] = maxInt(1, VisibleWidth(inline(cell, style)))
	}
	for _, row := range rows {
		for c := 0; c < cols && c < len(row); c++ {
			widths[c] = maxInt(widths[c], VisibleWidth(inline(row[c], style)))
		}
	}
	border := func(left, mid, right string) string {
		var b strings.Builder
		b.WriteString(left)
		for c, w := range widths {
			b.WriteString(strings.Repeat("─", w+2))
			if c < cols-1 {
				b.WriteString(mid)
			}
		}
		b.WriteString(right)
		return wrapStyled(b.String(), style.Muted, style)
	}
	renderRow := func(cells []string, headerRow bool) string {
		var b strings.Builder
		for c := 0; c < cols; c++ {
			cell := ""
			if c < len(cells) {
				cell = cells[c]
			}
			styled := inline(cell, style)
			if headerRow && style.Colors && style.Bold != "" {
				styled = wrapStyled(styled, style.Bold, style)
			}
			w := VisibleWidth(styled)
			pad := widths[c] - w
			if pad < 0 {
				pad = 0
			}
			b.WriteString("│ ")
			b.WriteString(styled)
			b.WriteString(strings.Repeat(" ", pad))
			b.WriteString(" ")
		}
		b.WriteString("│")
		return b.String()
	}
	out := []string{border("┌", "┬", "┐"), renderRow(header, true)}
	if len(rows) > 0 {
		out = append(out, border("├", "┼", "┤"))
		for _, row := range rows {
			out = append(out, renderRow(row, false))
		}
	}
	out = append(out, border("└", "┴", "┘"))
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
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

// escapeLen returns the byte length of a CSI or OSC escape sequence starting
// at i, or zero when no complete sequence starts there.
func escapeLen(s string, i int) int {
	if i+1 >= len(s) || s[i] != 0x1b {
		return 0
	}
	switch s[i+1] {
	case '[':
		j := i + 2
		for j < len(s) {
			if s[j] >= 0x40 && s[j] <= 0x7e {
				return j - i + 1
			}
			j++
		}
	case ']':
		for j := i + 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j - i + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j - i + 2
			}
		}
	}
	return 0
}

// VisibleWidth returns the display width of a line ignoring ANSI SGR and OSC
// escape sequences.
func VisibleWidth(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if skip := escapeLen(s, i); skip > 0 {
			i += skip
			continue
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
// ANSI SGR/OSC sequences and appending a reset if any SGR escape was emitted.
func Truncate(s string, width int) string {
	if width <= 0 || VisibleWidth(s) <= width {
		return s
	}
	var b strings.Builder
	visible := 0
	sawSGR := false
	for i := 0; i < len(s); {
		if skip := escapeLen(s, i); skip > 0 {
			seq := s[i : i+skip]
			b.WriteString(seq)
			if strings.HasPrefix(seq, "\x1b[") {
				sawSGR = true
			}
			i += skip
			continue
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
	if sawSGR {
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
		if skip := escapeLen(line, i); skip > 0 {
			atoms = append(atoms, wrapAtom{text: line[i : i+skip], ansi: true})
			i += skip
			continue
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

// wrapLine word-wraps one logical line at width, respecting ANSI SGR/OSC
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
