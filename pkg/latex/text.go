// File: "text.go"

package latex

import (
	"regexp"
	"strings"
	"unicode"
)

// Patterns ported from pi-tui 1.10.0 src/latex.ts.
var (
	// scriptSpaceRe normalizes whitespace around a script operator.
	scriptSpaceRe = regexp.MustCompile(`\s*([=+-])\s*`)

	// simpleValueRe matches a value that needs no parentheses in a fraction
	// numerator or under a root sign.
	simpleValueRe = regexp.MustCompile(`^[\p{L}\p{N}.]+$`)

	// simpleNumberRe matches a numeric fraction denominator.
	simpleNumberRe = regexp.MustCompile(`^[\p{N}.]+$`)

	// asciiLettersRe matches a multi-letter subscript that stays inline.
	asciiLettersRe = regexp.MustCompile(`^[A-Za-z]+$`)
)

// replaceCharacters maps every rune of value through replacements and reports
// false when a rune has no mapping.
func replaceCharacters(value string, replacements map[string]string) (string, bool) {
	var b strings.Builder
	for _, r := range value {
		rep, ok := replacements[string(r)]
		if !ok {
			return "", false
		}
		b.WriteString(rep)
	}
	return b.String(), true
}

// normalizeScriptValue trims and drops whitespace around script operators.
func normalizeScriptValue(value string) string {
	return scriptSpaceRe.ReplaceAllString(strings.TrimSpace(value), "$1")
}

// formatUnicodeScript converts value into Unicode superscript or subscript
// runes and reports false when a rune cannot be converted.
func formatUnicodeScript(value, kind string) (string, bool) {
	table := superscripts
	if kind == "sub" {
		table = subscripts
	}
	return replaceCharacters(normalizeScriptValue(value), table)
}

// formatScript renders a superscript or subscript, falling back to the caret
// or underscore notation when no Unicode rune exists.
func formatScript(value, kind string) string {
	value = normalizeScriptValue(value)
	if unicodeValue, ok := formatUnicodeScript(value, kind); ok {
		return unicodeValue
	}
	prefix := "^"
	if kind == "sub" {
		prefix = "_"
	}
	if len([]rune(value)) == 1 || (kind == "sub" && asciiLettersRe.MatchString(value)) {
		return prefix + value
	}
	return prefix + "(" + value + ")"
}

// formatFraction renders an inline fraction, parenthesizing compound parts.
func formatFraction(numerator, denominator string) string {
	numerator = strings.TrimSpace(numerator)
	denominator = strings.TrimSpace(denominator)
	if !simpleValueRe.MatchString(numerator) {
		numerator = "(" + numerator + ")"
	}
	if !simpleNumberRe.MatchString(denominator) && len([]rune(denominator)) != 1 {
		denominator = "(" + denominator + ")"
	}
	return numerator + "/" + denominator
}

// formatRoot renders an inline root, parenthesizing a compound value.
func formatRoot(value, symbol string) string {
	value = strings.TrimSpace(value)
	if simpleValueRe.MatchString(value) {
		return symbol + value
	}
	return symbol + "(" + value + ")"
}

// isOperandRune reports whether r is an operand end that separates a named
// operator with a space (lookbehind of the upstream spacing pattern).
func isOperandRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == ')' || r == ']' || r == '}' || r == 0xF0001
}

// isOperandStartRune reports whether r is an operand star that separates a
// named operator with a space (lookahead of the upstream spacing pattern).
func isOperandStartRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '√' || r == 0xF0000
}

// collapseSpaces collapses space/tab runs into one space and trims the line.
func collapseSpaces(line string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimSpace(line) {
		if r == ' ' || r == '\t' {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// normalizeOutput applies named operator spacing, drops the internal sentinels,
// collapses whitespace and trims blank edge lines.
func normalizeOutput(value string) string {
	runes := []rune(value)
	var b strings.Builder
	for i, r := range runes {
		if r == 0xF0004 {
			if i > 0 && isOperandRune(runes[i-1]) {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteRune(r)
	}
	runes = []rune(b.String())
	b.Reset()
	for i, r := range runes {
		if r == 0xF0005 {
			if i+1 < len(runes) && isOperandStartRune(runes[i+1]) {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteRune(r)
	}
	lines := strings.Split(b.String(), "\n")
	kept := make([]string, 0, len(lines))
	for i, line := range lines {
		line = collapseSpaces(line)
		if line != "" || (i > 0 && i < len(lines)-1) {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// EOF: "text.go"
