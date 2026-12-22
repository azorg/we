// File: "statements.go"

package mermaid

import (
	"strings"
	"unicode"
)

// flushStatement appends trimmed cur to out when non-empty.
func flushStatement(cur string, out *[]string) string {
	trimmed := strings.TrimSpace(cur)
	if trimmed != "" {
		*out = append(*out, trimmed)
	}
	return ""
}

// splitStatements splits one source line into statements on `;`, stopping at
// a `%%` comment. Quoted spans are opaque.
func splitStatements(line string, out *[]string) {
	chars := []rune(line)
	cur := ""
	inQuotes := false
	for i := 0; i < len(chars); i++ {
		c := chars[i]
		switch {
		case inQuotes:
			if c == '"' {
				inQuotes = false
			}
			cur += string(c)
		case c == '"':
			inQuotes = true
			cur += string(c)
		case c == '%' && i+1 < len(chars) && chars[i+1] == '%':
			i = len(chars)
		case c == ';':
			cur = flushStatement(cur, out)
		default:
			cur += string(c)
		}
	}
	flushStatement(cur, out)
}

// frontmatterEnd returns the index just past a leading YAML frontmatter
// block, or 0 when there is none.
func frontmatterEnd(lines []string) int {
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) || strings.TrimSpace(lines[i]) != "---" {
		return 0
	}
	i++
	for i < len(lines) && strings.TrimSpace(lines[i]) != "---" {
		i++
	}
	return i + 1
}

// statementsOf returns all statements in a source block in order, skipping a
// leading frontmatter block.
func statementsOf(src string) []string {
	lines := srcLines(src)
	out := []string{}
	start := frontmatterEnd(lines)
	if start > len(lines) {
		start = len(lines)
	}
	for _, line := range lines[start:] {
		splitStatements(line, &out)
	}
	return out
}

// frontmatterTitle returns the diagram title from leading frontmatter, or nil.
func frontmatterTitle(src string) *string {
	lines := srcLines(src)
	end := frontmatterEnd(lines)
	if end > len(lines) {
		end = len(lines)
	}
	for _, line := range lines[:end] {
		kv := splitOnce(line, ":")
		if kv == nil || strings.TrimRightFunc(kv[0], unicode.IsSpace) != "title" {
			continue
		}
		t := strings.TrimSpace(kv[1])
		quoted := len(t) > 1 &&
			((strings.HasPrefix(t, `"`) && strings.HasSuffix(t, `"`)) ||
				(strings.HasPrefix(t, `'`) && strings.HasSuffix(t, `'`)))
		title := t
		if quoted {
			title = t[1 : len(t)-1]
		}
		title = strings.TrimSpace(title)
		if title == "" {
			return nil
		}
		return &title
	}
	return nil
}

// quoteMask marks chars lying inside a double-quoted span (quotes included).
func quoteMask(chars []rune) []bool {
	mask := make([]bool, len(chars))
	inQuotes := false
	for i, c := range chars {
		if c == '"' {
			mask[i] = true
			inQuotes = !inQuotes
		} else if inQuotes {
			mask[i] = true
		}
	}
	return mask
}

// splitTop splits s on separator runes outside double quotes and parentheses,
// dropping empty segments.
func splitTop(s string, isSep func(rune) bool) []string {
	var out []string
	var cur strings.Builder
	inQuotes := false
	depth := 0
	for _, c := range s {
		if c == '"' {
			inQuotes = !inQuotes
		} else if !inQuotes && c == '(' {
			depth++
		} else if !inQuotes && c == ')' && depth > 0 {
			depth--
		}
		if !inQuotes && depth == 0 && isSep(c) {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		} else {
			cur.WriteRune(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// colonSplit is the head and tail of a colon split.
type colonSplit struct {
	// head is the text before the colon.
	head string

	// tail is the text after the colon.
	tail string
}

// splitColon splits at the first label colon, skipping `:::` tag runs.
func splitColon(s string) *colonSplit {
	chars := []rune(s)
	for i := 0; i < len(chars); i++ {
		if chars[i] != ':' {
			continue
		}
		run := i
		for run < len(chars) && chars[run] == ':' {
			run++
		}
		if run-i >= 3 {
			i = run - 1
			continue
		}
		return &colonSplit{head: string(chars[:i]), tail: string(chars[i+1:])}
	}
	return nil
}

// tagSplit is an id token split into its id and `:::` class tags.
type tagSplit struct {
	// id is the identifier before any tag separator.
	id string

	// classes are the non-empty tag names.
	classes []string
}

// takeTags strips trailing `:::name` tags from an id token.
func takeTags(token string) tagSplit {
	parts := strings.Split(token, ":::")
	if len(parts) == 1 || parts[0] == "" {
		return tagSplit{id: token}
	}
	out := tagSplit{id: parts[0]}
	for _, c := range parts[1:] {
		if c != "" {
			out.classes = append(out.classes, c)
		}
	}
	return out
}

// splitCommaList splits s on commas, trimming and dropping empty items.
func splitCommaList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		t := strings.TrimSpace(part)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// classAssignment is one `class A,B name` or `cssClass` assignment.
type classAssignment struct {
	// ids are the node identifiers being assigned.
	ids []string

	// names are the class names to attach.
	names []string
}

// parseClassAssign parses the body of a `class A,B name` statement.
func parseClassAssign(rest string) *classAssignment {
	body := strings.TrimSpace(rest)
	ws := strings.LastIndexFunc(body, unicode.IsSpace)
	if ws == -1 {
		return nil
	}
	ids := splitCommaList(body[:ws])
	names := splitCommaList(body[ws:])
	return &classAssignment{ids: ids, names: names}
}

// hrefTarget is one `click A "url"` or `link A "url"` target.
type hrefTarget struct {
	// id is the node identifier.
	id string

	// url is the link target.
	url string
}

// parseHref parses `A "url" [tooltip]` / `A href "url"`; callback forms
// return nil.
func parseHref(rest string) *hrefTarget {
	w := words(rest)
	if len(w) == 0 {
		return nil
	}
	id := w[0]
	if len(w) > 1 && (w[1] == "call" || w[1] == "callback") {
		return nil
	}
	open := strings.Index(rest, `"`)
	if open == -1 {
		return nil
	}
	close := strings.Index(rest[open+1:], `"`)
	if close <= 0 {
		return nil
	}
	return &hrefTarget{id: id, url: rest[open+1 : open+1+close]}
}

// firstWord returns the first whitespace-separated word of s, or "".
func firstWord(s string) string {
	for _, f := range strings.Fields(s) {
		return f
	}
	return ""
}

// words splits s on whitespace, dropping empty tokens.
func words(s string) []string {
	return strings.Fields(s)
}

// splitOnce splits s at the first occurrence of sep.
func splitOnce(s, sep string) []string {
	i := strings.Index(s, sep)
	if i == -1 {
		return nil
	}
	return []string{s[:i], s[i+len(sep):]}
}

// nonEmpty returns a pointer to s, or nil when s is empty.
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// headerKind returns the lowercased first word of the header statement.
func headerKind(statements []string) string {
	if len(statements) == 0 {
		return ""
	}
	kind := firstWord(statements[0])
	if kind == "" {
		return ""
	}
	return asciiLower(kind)
}

// classDef is one parsed `classDef name k:v,...` declaration.
type classDef struct {
	// names are the class names being defined.
	names []string

	// props are the verbatim property pairs.
	props map[string]string
}

// isComma reports whether r is a comma.
func isComma(r rune) bool { return r == ',' }

// parseClassDef parses the body of a `classDef` statement.
func parseClassDef(rest string) *classDef {
	body := strings.TrimSpace(rest)
	ws := strings.IndexFunc(body, unicode.IsSpace)
	if ws == -1 {
		return nil
	}
	names := splitCommaList(body[:ws])
	props := map[string]string{}
	for _, pair := range splitTop(strings.TrimSpace(body[ws:]), isComma) {
		kv := splitOnce(pair, ":")
		if kv == nil {
			continue
		}
		k := strings.TrimSpace(kv[0])
		v := strings.TrimSpace(kv[1])
		if k != "" && v != "" {
			props[k] = v
		}
	}
	if len(names) == 0 {
		return nil
	}
	return &classDef{names: names, props: props}
}

// EOF: "statements.go"
