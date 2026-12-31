// File: "render.go"

package markdown

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/azorg/we/pkg/diff"
	"github.com/azorg/we/pkg/textwidth"
)

var (
	headingRe       = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	listRe          = regexp.MustCompile(`^(\s*)([-*+]|\d+\.)\s+(.*)$`)
	linkRe          = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	bareHTTPRe      = regexp.MustCompile(`https?://[^\s<>"\x00]+`)
	codeRe          = regexp.MustCompile("`([^`]+)`")
	imageLineRe     = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)]+)\)$`)
	imageInlineRe   = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]+)\)`)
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

// fenceBackticks reports whether a trimmed line starts with a backtick code
// fence run of at least three backticks and returns the run length.
func fenceBackticks(trimmed string) (int, bool) {
	n := 0
	for n < len(trimmed) && trimmed[n] == '`' {
		n++
	}
	if n < 3 {
		return 0, false
	}
	return n, true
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
	fenceLen := 0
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
		if n, ok := fenceBackticks(trim); ok {
			if inFence {
				// CommonMark: a closing fence is at least as long as the
				// opening one and carries no info string; shorter runs (for
				// example a nested ```mermaid block inside a ```` fence)
				// stay literal code content.
				if n >= fenceLen && strings.TrimSpace(trim[n:]) == "" {
					flushFence(true)
					inFence = false
					fenceLang = ""
					fenceLen = 0
				} else {
					fenceLines = append(fenceLines, clean)
				}
				continue
			}
			inFence = true
			fenceLen = n
			fenceLang = strings.TrimSpace(trim[n:])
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
		if style.Image != nil {
			if m := imageLineRe.FindStringSubmatch(trim); m != nil {
				if outLines, ok := style.Image(strings.TrimSpace(m[1]), strings.TrimSpace(m[2])); ok {
					out = append(out, outLines...)
					continue
				}
			}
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
	// Images that share a line with other text render as ordinary links: drop
	// the leading "!" so the link rule below formats alt (src)/OSC 8.
	text = imageInlineRe.ReplaceAllString(text, "[$1]($2)")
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
	// Match links in the source, not in generated CSI sequences. Apply
	// emphasis to visible text only, never to URLs.
	var out strings.Builder
	start := 0
	for _, loc := range linkRe.FindAllStringSubmatchIndex(text, -1) {
		out.WriteString(inlineText(text[start:loc[0]], style))
		label, target := text[loc[2]:loc[3]], text[loc[4]:loc[5]]
		value := emphasis(label, style)
		if target != "" && target != label && (!style.Hyperlinks || !style.Colors) {
			value += " (" + target + ")"
		}
		if (style.LinkMetadata && httpLink(target)) || (target != label && style.Hyperlinks && style.Colors) {
			value = osc8Link(value, target)
		}
		out.WriteString(wrapStyled(value, style.Link, style))
		start = loc[1]
	}
	out.WriteString(inlineText(text[start:], style))
	text = out.String()
	for i, code := range codes {
		text = strings.ReplaceAll(text, "\x00"+strconv.Itoa(i)+"\x00", wrapStyled(code, style.Code, style))
	}
	return restoreInlineMath(text, mathValues)
}

func inlineText(text string, style Style) string {
	if !style.LinkMetadata {
		return emphasis(text, style)
	}
	var out strings.Builder
	start := 0
	for _, loc := range bareHTTPRe.FindAllStringIndex(text, -1) {
		out.WriteString(emphasis(text[start:loc[0]], style))
		raw := text[loc[0]:loc[1]]
		target := strings.TrimRight(raw, ".,;:!?、。！？；，”’»")
		for strings.HasSuffix(target, ")") && strings.Count(target, ")") > strings.Count(target, "(") {
			target = strings.TrimSuffix(target, ")")
		}
		if httpLink(target) {
			out.WriteString(osc8Link(target, target))
			out.WriteString(raw[len(target):])
		} else {
			out.WriteString(raw)
		}
		start = loc[1]
	}
	out.WriteString(emphasis(text[start:], style))
	return out.String()
}

func httpLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "http" || u.Scheme == "https")
}

func emphasis(text string, style Style) string {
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
	return text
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

// splitTableRow splits a GFM table row on unescaped pipes and unescapes
// `\|` inside cells, so a code span can hold a literal pipe without
// fragmenting the row (BUG-0181).
func splitTableRow(trim string) []string {
	trim = strings.TrimSpace(trim)
	out := make([]string, 0, strings.Count(trim, "|")+1)
	var cell strings.Builder
	flush := func() {
		out = append(out, strings.TrimSpace(cell.String()))
		cell.Reset()
	}
	for i := 0; i < len(trim); i++ {
		switch trim[i] {
		case '\\':
			if i+1 < len(trim) && trim[i+1] == '|' {
				cell.WriteByte('|')
				i++
			} else {
				cell.WriteByte('\\')
			}
		case '|':
			flush()
		default:
			cell.WriteByte(trim[i])
		}
	}
	flush()
	if len(out) > 0 && out[0] == "" {
		out = out[1:]
	}
	if len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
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

func sanitize(line string) string {
	line = textwidth.StripANSI(line)
	var b strings.Builder
	for _, r := range line {
		if r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < minPrintableRune || (r >= maxASCIIRune && r <= 0x9f) || HiddenRune(r) {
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

// IsImageLine reports whether a line is a standalone markdown image
// `![alt](src)` (optional surrounding spaces), the form Render hands to
// Style.Image instead of formatting it as a link.
func IsImageLine(line string) bool {
	return imageLineRe.MatchString(strings.TrimSpace(line))
}

func VisibleWidth(s string) int { return textwidth.Width(s) }

// Truncate limits a styled line to complete graphemes within the cell budget.
func Truncate(s string, width int) string { return textwidth.Truncate(s, width) }

// EOF: "render.go"
