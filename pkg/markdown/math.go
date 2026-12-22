// File: "math.go"

package markdown

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/pkg/latex"
)

var (
	// tableDelimiterRowRe matches a GFM table delimiter row (pi-tui
	// TABLE_DELIMITER_ROW_REGEX).
	tableDelimiterRowRe = regexp.MustCompile(`^ {0,3}\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)

	// dollarRejectInnerRe and dollarRejectAfterRe implement the pi-tui
	// currency/identifier disambiguation for inline $...$.
	dollarRejectInnerRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*(?:[^A-Za-z0-9_\s])?$`)
	dollarRejectAfterRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)
)

// mathPlaceholderPrefix tags one inline-math placeholder in the inline
// transform pipeline.
const mathPlaceholderPrefix = "\x00M"

// inlineMathToken is one inline LaTeX token found by the pi-compatible
// tokenizer.
type inlineMathToken struct {
	// raw is the source text consumed by the token.
	raw string

	// text is the LaTeX expression without the delimiters.
	text string

	// pending marks an unterminated formula during streaming.
	pending bool
}

// isEscaped reports whether the delimiter at index has an odd number of
// backslashes before it.
func isEscaped(source string, index int) bool {
	backslashes := 0
	for position := index - 1; position >= 0 && source[position] == '\\'; position-- {
		backslashes++
	}
	return backslashes%2 == 1
}

// findClosingDelimiter finds closing at or after start, skipping escaped
// occurrences.
func findClosingDelimiter(source, closing string, start int) int {
	index := strings.Index(source[start:], closing)
	if index < 0 {
		return -1
	}
	index += start
	for index >= 0 && isEscaped(source, index) {
		next := strings.Index(source[index+len(closing):], closing)
		if next < 0 {
			return -1
		}
		index += len(closing) + next
	}
	return index
}

// looksLikePendingDollarMath ports the pi-tui pending $...$ heuristic (it
// checks for characters that usually indicate a formula still streaming).
func looksLikePendingDollarMath(source string) bool {
	return strings.ContainsAny(source, "_^=+*/<>()[")
}

// tokenizeInlineLatex ports tokenizeInlineLatex from pi-tui markdown.js for
// the source starting at a candidate delimiter.
func tokenizeInlineLatex(source string) (inlineMathToken, bool) {
	opening := ""
	closing := ""
	switch {
	case strings.HasPrefix(source, "$$"):
		opening, closing = "$$", "$$"
	case strings.HasPrefix(source, `\(`):
		opening, closing = `\(`, `\)`
	case strings.HasPrefix(source, `\[`):
		opening, closing = `\[`, `\]`
	case strings.HasPrefix(source, "$") && !startsWithDollarSpace(source):
		opening, closing = "$", "$"
	default:
		return inlineMathToken{}, false
	}
	closingIndex := findClosingDelimiter(source, closing, len(opening))
	if closingIndex >= 0 && opening == "$" {
		inner := source[len(opening):closingIndex]
		if inner == "" || endsWithSpace(inner) ||
			startsWithDigit(source[closingIndex+len(closing):]) ||
			(dollarRejectInnerRe.MatchString(inner) && dollarRejectAfterRe.MatchString(source[closingIndex+len(closing):])) ||
			strings.ContainsAny(inner, "`\x00") {
			return inlineMathToken{}, false
		}
	}
	if closingIndex < 0 {
		pendingSource := source[len(opening):]
		if strings.HasPrefix(opening, `\`) ||
			(!startsWithDigit(pendingSource) && !strings.Contains(pendingSource, "\n") && looksLikePendingDollarMath(pendingSource)) {
			return inlineMathToken{raw: source, text: pendingSource, pending: true}, true
		}
		return inlineMathToken{}, false
	}
	text := source[len(opening):closingIndex]
	if text == "" || strings.Contains(text, "\n") {
		return inlineMathToken{}, false
	}
	raw := source[:closingIndex+len(closing)]
	return inlineMathToken{raw: raw, text: text}, true
}

// startsWithDollarSpace reports whether source starts with "$" followed by
// whitespace (pi-tui /^\$\s/).
func startsWithDollarSpace(source string) bool {
	if !strings.HasPrefix(source, "$") {
		return false
	}
	rest := source[1:]
	if rest == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return unicode.IsSpace(r)
}

// startsWithDigit reports whether source starts with an ASCII digit.
func startsWithDigit(source string) bool {
	return len(source) > 0 && source[0] >= '0' && source[0] <= '9'
}

// endsWithSpace reports whether source ends with whitespace.
func endsWithSpace(source string) bool {
	if source == "" {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(source)
	return unicode.IsSpace(r)
}

// nextInlineMathCandidate returns the index of the next "$", `\(` or `\[`
// at or after start, or -1.
func nextInlineMathCandidate(source string, start int) int {
	for i := start; i < len(source); i++ {
		switch source[i] {
		case '$':
			if !isEscaped(source, i) {
				return i
			}
		case '\\':
			if i+1 < len(source) && (source[i+1] == '(' || source[i+1] == '[') && !isEscaped(source, i) {
				return i
			}
		}
	}
	return -1
}

// renderInlineLatex renders one closed inline formula, falling back to its
// raw source when unsupported or wider than the available width.
func renderInlineLatex(token inlineMathToken, width int) string {
	if token.pending {
		return token.raw
	}
	rendered, ok := latex.Render(token.text, latex.Options{Display: false})
	if !ok || mathTooWide(rendered, width) {
		return token.raw
	}
	return rendered
}

// mathTooWide reports whether any rendered line exceeds width (width <= 0
// disables the check).
func mathTooWide(rendered string, width int) bool {
	if width <= 0 {
		return false
	}
	for _, line := range strings.Split(rendered, "\n") {
		if VisibleWidth(line) > width {
			return true
		}
	}
	return false
}

// tokenizeInlineMath replaces inline math tokens with placeholders and
// returns the transformed text plus the placeholder values in index order.
func tokenizeInlineMath(text string, width int) (string, []string) {
	var out strings.Builder
	var values []string
	placeholder := func(value string) string {
		index := len(values)
		values = append(values, value)
		return mathPlaceholderPrefix + strconv.Itoa(index) + "\x00"
	}
	for i := 0; i < len(text); {
		candidate := nextInlineMathCandidate(text, i)
		if candidate < 0 {
			out.WriteString(text[i:])
			break
		}
		out.WriteString(text[i:candidate])
		token, ok := tokenizeInlineLatex(text[candidate:])
		if !ok {
			_, size := utf8.DecodeRuneInString(text[candidate:])
			if size == 0 {
				size = 1
			}
			out.WriteString(text[candidate : candidate+size])
			i = candidate + size
			continue
		}
		out.WriteString(placeholder(renderInlineLatex(token, width)))
		if token.pending {
			break
		}
		i = candidate + len(token.raw)
	}
	return out.String(), values
}

// restoreInlineMath substitutes inline math placeholders with their values.
func restoreInlineMath(text string, values []string) string {
	for index, value := range values {
		text = strings.ReplaceAll(text, mathPlaceholderPrefix+strconv.Itoa(index)+"\x00", value)
	}
	return text
}

// RenderInlineMath renders inline LaTeX math in plain text (no markdown
// formatting) at most width cells wide; width <= 0 disables the width check.
// Unsupported, malformed, pending or over-wide formulas stay as raw source.
// TUI user prompts use it to show math while keeping the `> ` prompt format.
func RenderInlineMath(text string, width int) string {
	transformed, values := tokenizeInlineMath(text, width)
	return restoreInlineMath(transformed, values)
}

// containsTableStart reports whether source contains a GFM table header and
// delimiter row (pi-tui containsTableStart); display math never spans a table.
func containsTableStart(source string) bool {
	lines := strings.Split(source, "\n")
	for index := 0; index < len(lines)-1; index++ {
		delimiterRow := lines[index+1]
		if (strings.Contains(delimiterRow, "|") || strings.Contains(lines[index], "|")) &&
			tableDelimiterRowRe.MatchString(delimiterRow) {
			return true
		}
	}
	return false
}

// blockMathMatch describes a matched display-math block.
type blockMathMatch struct {
	// raw is the consumed source text.
	raw string

	// text is the formula without delimiters.
	text string

	// pending marks an unterminated block during streaming.
	pending bool

	// consumed is the number of input lines consumed.
	consumed int
}

// countConsumedLines converts a matched raw block into consumed input lines.
func countConsumedLines(raw string) int {
	consumed := strings.Count(raw, "\n")
	if !strings.HasSuffix(raw, "\n") {
		consumed++
	}
	if consumed < 1 {
		consumed = 1
	}
	return consumed
}

// skipSpaceTab skips spaces and tabs in source at index.
func skipSpaceTab(source string, index int) int {
	for index < len(source) && (source[index] == ' ' || source[index] == '\t') {
		index++
	}
	return index
}

// leadingIndent returns the number of leading spaces up to three and whether
// the line prefix qualifies as a display-math start (pi `^ {0,3}`).
func leadingIndent(source string) (int, bool) {
	spaces := 0
	for spaces < len(source) && spaces < 4 && source[spaces] == ' ' {
		spaces++
	}
	if spaces > 3 {
		return 0, false
	}
	return spaces, true
}

// matchBlockMath ports tokenizeBlockLatex from pi-tui markdown.js over the
// remaining line-based source.
func matchBlockMath(source string) (blockMathMatch, bool) {
	indent, ok := leadingIndent(source)
	if !ok {
		return blockMathMatch{}, false
	}
	rest := source[indent:]
	// Closed $$...$$ block.
	if strings.HasPrefix(rest, "$$") {
		bodyStart := skipSpaceTab(source, indent+2)
		if bodyStart < len(source) && source[bodyStart] == '\n' {
			bodyStart++
		}
		search := bodyStart
		for {
			closeIndex := strings.Index(source[search:], "$$")
			if closeIndex < 0 {
				break
			}
			closeIndex += search
			after := skipSpaceTab(source, closeIndex+2)
			if after == len(source) || source[after] == '\n' {
				captured := source[bodyStart:closeIndex]
				if captured == "" || containsTableStart(captured) {
					break
				}
				rawEnd := after
				if rawEnd < len(source) && source[rawEnd] == '\n' {
					rawEnd++
				}
				raw := source[:rawEnd]
				return blockMathMatch{raw: raw, text: strings.TrimSpace(captured), consumed: countConsumedLines(raw)}, true
			}
			search = closeIndex + 2
		}
	}
	// Closed \[...] block.
	if strings.HasPrefix(rest, `\[`) {
		bodyStart := skipSpaceTab(source, indent+2)
		if bodyStart < len(source) && source[bodyStart] == '\n' {
			bodyStart++
		}
		search := bodyStart
		for {
			closeIndex := strings.Index(source[search:], `\]`)
			if closeIndex < 0 {
				break
			}
			closeIndex += search
			after := skipSpaceTab(source, closeIndex+2)
			if after == len(source) || source[after] == '\n' {
				captured := source[bodyStart:closeIndex]
				if captured == "" || containsTableStart(captured) {
					break
				}
				rawEnd := after
				if rawEnd < len(source) && source[rawEnd] == '\n' {
					rawEnd++
				}
				raw := source[:rawEnd]
				return blockMathMatch{raw: raw, text: strings.TrimSpace(captured), consumed: countConsumedLines(raw)}, true
			}
			search = closeIndex + 2
		}
	}
	// Pending \[... block.
	if strings.HasPrefix(rest, `\[`) {
		bodyStart := skipSpaceTab(source, indent+2)
		if bodyStart < len(source) && source[bodyStart] == '\n' {
			bodyStart++
		}
		captured := source[bodyStart:]
		if captured != "" && !containsTableStart(captured) {
			return blockMathMatch{raw: source, text: captured, pending: true, consumed: countConsumedLines(source)}, true
		}
	}
	// Pending $$... block.
	if strings.HasPrefix(rest, "$$") {
		bodyStart := skipSpaceTab(source, indent+2)
		if bodyStart < len(source) && source[bodyStart] == '\n' {
			bodyStart++
		}
		captured := source[bodyStart:]
		if captured != "" && looksLikePendingDollarMath(captured) && !containsTableStart(captured) {
			return blockMathMatch{raw: source, text: captured, pending: true, consumed: countConsumedLines(source)}, true
		}
	}
	return blockMathMatch{}, false
}

// renderMathBlock returns the display-math lines for a matched block,
// falling back to the raw source when unsupported or too wide.
func renderMathBlock(match blockMathMatch, style Style) []string {
	if match.pending {
		return strings.Split(strings.TrimSpace(match.raw), "\n")
	}
	rendered, ok := latex.Render(match.text, latex.Options{Display: true})
	if !ok || mathTooWide(rendered, style.Width) {
		rendered = strings.TrimSpace(match.raw)
	}
	return strings.Split(rendered, "\n")
}

// EOF: "math.go"
