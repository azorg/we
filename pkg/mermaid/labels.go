// File: "labels.go"

package mermaid

import (
	"strconv"
	"strings"
	"unicode"
)

// Label wrapping and truncation limits shared by every diagram family.
const (
	// WRAP_WIDTH is the maximum display columns of a node label line.
	WRAP_WIDTH = 24

	// MAX_LINES is the maximum number of lines a node label wraps to.
	MAX_LINES = 4

	// MAX_LABEL is the maximum display columns of an edge label.
	MAX_LABEL = 28
)

// labelBreakChars are preferred break points when a single word is too wide.
var labelBreakChars = []string{"_", "-", ".", "/"}

// namedEntities are the HTML named entities decoded in labels.
var namedEntities = map[string]string{
	"lt":   "<",
	"gt":   ">",
	"amp":  "&",
	"quot": "\"",
	"apos": "'",
}

// htmlFormatTags are inline formatting tags without terminal meaning.
var htmlFormatTags = map[string]bool{
	"b": true, "strong": true, "i": true, "em": true, "u": true, "s": true,
	"strike": true, "del": true, "ins": true, "mark": true, "small": true,
	"big": true, "sub": true, "sup": true, "code": true, "kbd": true,
	"samp": true, "var": true, "tt": true, "span": true, "font": true,
	"q": true, "abbr": true, "cite": true, "pre": true,
}

// asciiLower lowercases ASCII A-Z only, preserving code point count.
func asciiLower(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// asciiUpper uppercases ASCII a-z only, preserving code point count.
func asciiUpper(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// stripControls removes C0/C1 control characters except tab, LF and CR.
func stripControls(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return isStrippedControl(r) }) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if isStrippedControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// isStrippedControl reports whether r is a control removed by stripControls.
func isStrippedControl(r rune) bool {
	if r < 0x20 {
		return r != '\t' && r != '\n' && r != '\r'
	}
	return r == 0x7f || (r >= 0x7f && r <= 0x9f)
}

// srcLines splits source into lines on LF, strips a trailing CR and omits a
// final empty line when the source ends in a newline.
func srcLines(src string) []string {
	out := strings.Split(src, "\n")
	for i, l := range out {
		if strings.HasSuffix(l, "\r") {
			out[i] = l[:len(l)-1]
		}
	}
	if len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// isAlphanumeric reports whether r is a letter or number (Rust
// char::is_alphanumeric approximation).
func isAlphanumeric(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Other_Alphabetic, r)
}

// isIDChar reports whether r may appear in a bare node/state/class id.
func isIDChar(r rune) bool {
	return isAlphanumeric(r) || r == '_'
}

// decodeEntityBody decodes the body between `&` and `;`.
func decodeEntityBody(body string) (string, bool) {
	if named, ok := namedEntities[body]; ok {
		return named, true
	}
	if !strings.HasPrefix(body, "#") {
		return "", false
	}
	num := body[1:]
	hex := strings.HasPrefix(num, "x") || strings.HasPrefix(num, "X")
	digits := num
	if hex {
		digits = num[1:]
	}
	if digits == "" {
		return "", false
	}
	if hex {
		for _, c := range digits {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return "", false
			}
		}
	} else {
		for _, c := range digits {
			if c < '0' || c > '9' {
				return "", false
			}
		}
	}
	base := 10
	if hex {
		base = 16
	}
	code, err := strconv.ParseInt(digits, base, 32)
	if err != nil {
		return "", false
	}
	if code > 0x10ffff || (code >= 0xd800 && code <= 0xdfff) {
		return "", false
	}
	if code < 0x20 || (code >= 0x7f && code <= 0x9f) {
		return "", false
	}
	return string(rune(code)), true
}

// decodeHTMLEntities decodes HTML entities in label text in one pass.
func decodeHTMLEntities(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	chars := []rune(s)
	var b strings.Builder
	i := 0
	for i < len(chars) {
		if chars[i] != '&' {
			b.WriteRune(chars[i])
			i++
			continue
		}
		hi := i + 1 + 10
		if hi > len(chars) {
			hi = len(chars)
		}
		semi := -1
		for j := i + 1; j < hi; j++ {
			if chars[j] == ';' {
				semi = j
				break
			}
		}
		if semi != -1 {
			if decoded, ok := decodeEntityBody(string(chars[i+1 : semi])); ok {
				b.WriteString(decoded)
				i = semi + 1
				continue
			}
		}
		b.WriteByte('&')
		i++
	}
	return b.String()
}

// stripMarkdown removes markdown emphasis from a label string.
func stripMarkdown(s string) string {
	var noCode strings.Builder
	for _, c := range s {
		if c != '`' {
			noCode.WriteRune(c)
		}
	}
	noStrong := strings.ReplaceAll(noCode.String(), "**", "")
	noStrong = strings.ReplaceAll(noStrong, "__", "")
	chars := []rune(noStrong)
	var b strings.Builder
	for i := 0; i < len(chars); i++ {
		c := chars[i]
		inWord := i > 0 && i+1 < len(chars) &&
			isAlphanumeric(chars[i-1]) && isAlphanumeric(chars[i+1])
		if (c == '*' || c == '_') && !inWord {
			continue
		}
		b.WriteRune(c)
	}
	return strings.TrimSpace(b.String())
}

// htmlTagAt reads a tag starting at start, returning its name and the index
// after `>`.
func htmlTagAt(chars []rune, start int) (string, int, bool) {
	i := start + 1
	if i < len(chars) && chars[i] == '/' {
		i++
	}
	nameStart := i
	for i < len(chars) && ((chars[i] >= '0' && chars[i] <= '9') ||
		(chars[i] >= 'a' && chars[i] <= 'z') || (chars[i] >= 'A' && chars[i] <= 'Z')) {
		i++
	}
	if i == nameStart {
		return "", 0, false
	}
	name := string(chars[nameStart:i])
	for i < len(chars) && chars[i] != '>' {
		if chars[i] == '<' {
			return "", 0, false
		}
		i++
	}
	if i >= len(chars) || chars[i] != '>' {
		return "", 0, false
	}
	return name, i + 1, true
}

// stripHTMLTags removes inline formatting tags, turning <br> into a space.
func stripHTMLTags(s string) string {
	chars := []rune(s)
	var b strings.Builder
	i := 0
	for i < len(chars) {
		if chars[i] == '<' {
			if name, end, ok := htmlTagAt(chars, i); ok {
				lower := strings.ToLower(name)
				if lower == "br" {
					b.WriteByte(' ')
					i = end
					continue
				}
				if htmlFormatTags[lower] {
					i = end
					continue
				}
			}
		}
		b.WriteRune(chars[i])
		i++
	}
	return b.String()
}

// unwrap strips one matching pair of delimiters from s when present.
func unwrap(s, open, close string) (string, bool) {
	if len(s) >= len(open)+len(close) && strings.HasPrefix(s, open) && strings.HasSuffix(s, close) {
		return s[len(open) : len(s)-len(close)], true
	}
	return "", false
}

// cleanLabel normalises raw label text: strips markup, unquotes and decodes
// entities.
func cleanLabel(raw string) string {
	trimmed := strings.TrimSpace(stripHTMLTags(strings.TrimSpace(raw)))
	unquoted := trimmed
	if v, ok := unwrap(trimmed, `"`, `"`); ok {
		unquoted = v
	} else if v, ok := unwrap(trimmed, `'`, `'`); ok {
		unquoted = v
	}
	unquoted = strings.TrimSpace(unquoted)
	if md, ok := unwrap(unquoted, "`", "`"); ok {
		return decodeHTMLEntities(stripMarkdown(strings.TrimSpace(md)))
	}
	return decodeHTMLEntities(unquoted)
}

// displayGenerics converts Mermaid generics `List~T~` to `List<T>`.
func displayGenerics(s string) string {
	var b strings.Builder
	open := false
	for _, c := range s {
		if c == '~' {
			if open {
				b.WriteByte('>')
			} else {
				b.WriteByte('<')
			}
			open = !open
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// lastBreak returns the index of the last identifier boundary in s, or -1.
func lastBreak(s string) int {
	best := -1
	for _, c := range labelBreakChars {
		if i := strings.LastIndex(s, c); i > best {
			best = i
		}
	}
	return best
}

// wrapLabel wraps a label to width columns over at most maxLines lines,
// truncating the last line with an ellipsis on overflow.
func wrapLabel(label string, width, maxLines int) []string {
	if width < 1 {
		width = 1
	}
	var lines []string
	cur := ""
	curW := 0
	for _, word := range strings.Fields(label) {
		ww := stringWidth(word)
		if ww > width {
			if cur != "" {
				lines = append(lines, cur)
				cur = ""
				curW = 0
			}
			chunk := ""
			chunkW := 0
			for _, cl := range measured(word) {
				if chunkW+cl.width > width && chunk != "" {
					p := lastBreak(chunk)
					if p == -1 {
						lines = append(lines, chunk)
						chunk = ""
					} else {
						// Break chars are single-byte ASCII, so a byte index
						// is safe to slice with.
						carry := chunk[p+1:]
						lines = append(lines, chunk[:p+1])
						chunk = carry
					}
					chunkW = stringWidth(chunk)
				}
				chunk += cl.text
				chunkW += cl.width
			}
			cur = chunk
			curW = chunkW
		} else if cur == "" {
			cur = word
			curW = ww
		} else if curW+1+ww <= width {
			cur += " " + word
			curW += 1 + ww
		} else {
			lines = append(lines, cur)
			cur = word
			curW = ww
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		target := width - 1
		if target < 1 {
			target = 1
		}
		s := ""
		sw := 0
		for _, cl := range measured(lines[len(lines)-1]) {
			if sw+cl.width > target {
				break
			}
			s += cl.text
			sw += cl.width
		}
		lines[len(lines)-1] = s + "…"
	}
	return lines
}

// fitLabel truncates label to inner columns, leaving room for the ellipsis.
func fitLabel(label string, inner int) string {
	if stringWidth(label) <= inner {
		return label
	}
	var b strings.Builder
	used := 0
	for _, cl := range measured(label) {
		if used+cl.width+1 > inner {
			break
		}
		b.WriteString(cl.text)
		used += cl.width
	}
	b.WriteString("…")
	return b.String()
}

// EOF: "labels.go"
