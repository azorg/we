// File: "yaml.go"

package detect

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// yamlLine is one preprocessed line of the supported YAML subset.
type yamlLine struct {
	indent int
	text   string
}

// parseYAML parses the supported YAML subset used by redaction template
// libraries: block mappings, block sequences, plain and quoted scalars,
// empty flow collections and comments. Anchors, aliases, tags, multi-line
// block scalars and multi-line flow collections are rejected.
func parseYAML(data []byte) (any, error) {
	if len(data) > MaxLibraryBytes {
		return nil, errors.New("detect: yaml library is too large")
	}
	if !utf8.Valid(data) {
		return nil, errors.New("detect: yaml library is not valid UTF-8")
	}
	raw := strings.Split(string(data), "\n")
	if len(raw) > MaxYAMLLines {
		return nil, errors.New("detect: yaml library has too many lines")
	}
	lines := make([]yamlLine, 0, len(raw))
	for _, line := range raw {
		line = strings.TrimSuffix(line, "\r")
		if strings.ContainsRune(line, '\t') {
			return nil, errors.New("detect: tabs are not allowed in yaml indentation")
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "---") || strings.HasPrefix(trimmed, "...") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		text := stripInlineComment(strings.TrimRight(line[indent:], " "))
		text = strings.TrimRight(text, " ")
		if text == "" {
			continue
		}
		lines = append(lines, yamlLine{indent: indent, text: text})
	}
	if len(lines) == 0 {
		return map[string]any{}, nil
	}
	p := &yamlParser{lines: lines}
	v, next, err := p.parseNode(0, lines[0].indent, 0)
	if err != nil {
		return nil, err
	}
	if next != len(lines) {
		return nil, errors.New("detect: unexpected yaml content")
	}
	return v, nil
}

func stripInlineComment(s string) string {
	single, double := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'' && !double:
			single = !single
		case c == '"' && !single:
			double = !double
		case c == '#' && !single && !double:
			if i == 0 || s[i-1] == ' ' || s[i-1] == '\t' {
				return strings.TrimRight(s[:i], " \t")
			}
		}
	}
	return s
}

type yamlParser struct {
	lines []yamlLine
}

func (p *yamlParser) parseNode(i, indent, depth int) (any, int, error) {
	if depth > MaxYAMLDepth {
		return nil, i, errors.New("detect: yaml nesting is too deep")
	}
	if i >= len(p.lines) {
		return nil, i, nil
	}
	if strings.HasPrefix(p.lines[i].text, "- ") || p.lines[i].text == "-" {
		return p.parseSequence(i, indent, depth+1)
	}
	return p.parseMapping(i, indent, depth+1)
}

func (p *yamlParser) parseSequence(i, indent, depth int) ([]any, int, error) {
	var out []any
	for i < len(p.lines) {
		line := p.lines[i]
		if line.indent != indent || !(strings.HasPrefix(line.text, "- ") || line.text == "-") {
			break
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line.text, "-"))
		if rest == "" {
			if i+1 < len(p.lines) && p.lines[i+1].indent > indent {
				v, next, err := p.parseNode(i+1, p.lines[i+1].indent, depth+1)
				if err != nil {
					return nil, i, err
				}
				out = append(out, v)
				i = next
				continue
			}
			out = append(out, nil)
			i++
			continue
		}
		if key, val, ok := splitYAMLKey(rest); ok {
			item, next, err := p.parseSequenceMapItem(key, val, i+1, indent, depth+1)
			if err != nil {
				return nil, i, err
			}
			out = append(out, item)
			i = next
			continue
		}
		v, err := parseYAMLScalar(rest)
		if err != nil {
			return nil, i, err
		}
		out = append(out, v)
		i++
	}
	return out, i, nil
}

func (p *yamlParser) parseSequenceMapItem(firstKey, firstVal string, i, dashIndent, depth int) (map[string]any, int, error) {
	if depth > MaxYAMLDepth {
		return nil, i, errors.New("detect: yaml nesting is too deep")
	}
	keyIndent := dashIndent + 2
	m := map[string]any{}
	next, err := p.assignMapValue(m, firstKey, firstVal, i, keyIndent, depth+1)
	if err != nil {
		return nil, i, err
	}
	i = next
	for i < len(p.lines) {
		line := p.lines[i]
		if line.indent < keyIndent {
			break
		}
		if line.indent > keyIndent {
			return nil, i, errors.New("detect: unexpected yaml indentation")
		}
		if strings.HasPrefix(line.text, "- ") || line.text == "-" {
			break
		}
		key, val, ok := splitYAMLKey(line.text)
		if !ok {
			return nil, i, errors.New("detect: invalid yaml mapping entry")
		}
		ni, err := p.assignMapValue(m, key, val, i+1, keyIndent, depth+1)
		if err != nil {
			return nil, i, err
		}
		i = ni
	}
	return m, i, nil
}

func (p *yamlParser) parseMapping(i, indent, depth int) (map[string]any, int, error) {
	if depth > MaxYAMLDepth {
		return nil, i, errors.New("detect: yaml nesting is too deep")
	}
	m := map[string]any{}
	for i < len(p.lines) {
		line := p.lines[i]
		if line.indent < indent {
			break
		}
		if line.indent > indent {
			return nil, i, errors.New("detect: unexpected yaml indentation")
		}
		if strings.HasPrefix(line.text, "- ") || line.text == "-" {
			break
		}
		key, val, ok := splitYAMLKey(line.text)
		if !ok {
			return nil, i, errors.New("detect: invalid yaml mapping entry")
		}
		ni, err := p.assignMapValue(m, key, val, i+1, indent, depth+1)
		if err != nil {
			return nil, i, err
		}
		i = ni
	}
	return m, i, nil
}

func (p *yamlParser) assignMapValue(m map[string]any, key, val string, next, indent, depth int) (int, error) {
	if _, exists := m[key]; exists {
		return next, errors.New("detect: duplicate yaml key")
	}
	if strings.TrimSpace(val) != "" {
		v, err := parseYAMLScalar(val)
		if err != nil {
			return next, err
		}
		m[key] = v
		return next, nil
	}
	if next >= len(p.lines) {
		m[key] = nil
		return next, nil
	}
	nxt := p.lines[next]
	if nxt.indent > indent {
		v, ni, err := p.parseNode(next, nxt.indent, depth+1)
		if err != nil {
			return next, err
		}
		m[key] = v
		return ni, nil
	}
	if nxt.indent == indent && (strings.HasPrefix(nxt.text, "- ") || nxt.text == "-") {
		v, ni, err := p.parseSequence(next, indent, depth+1)
		if err != nil {
			return next, err
		}
		m[key] = v
		return ni, nil
	}
	m[key] = nil
	return next, nil
}

// splitYAMLKey splits "key: value" outside quotes. The colon must be followed
// by a space or end the line.
func splitYAMLKey(s string) (key, val string, ok bool) {
	single, double := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'' && !double:
			single = !single
		case c == '"' && !single:
			double = !double
		case c == ':' && !single && !double:
			if i+1 == len(s) || s[i+1] == ' ' {
				key, err := parseYAMLKeyString(strings.TrimSpace(s[:i]))
				if err != nil || key == "" {
					return "", "", false
				}
				return key, strings.TrimSpace(s[i+1:]), true
			}
		}
	}
	return "", "", false
}

func parseYAMLKeyString(s string) (string, error) {
	if s == "" {
		return "", errors.New("detect: empty yaml key")
	}
	if s[0] == '\'' || s[0] == '"' {
		v, err := parseYAMLScalar(s)
		if err != nil {
			return "", err
		}
		key, ok := v.(string)
		if !ok {
			return "", errors.New("detect: non-string yaml key")
		}
		return key, nil
	}
	return s, nil
}

func parseYAMLScalar(s string) (any, error) {
	s = strings.TrimSpace(s)
	if len(s) > MaxYAMLValueLen {
		return nil, errors.New("detect: yaml scalar is too long")
	}
	if s == "" {
		return "", nil
	}
	if s == "[]" {
		return []any{}, nil
	}
	if s == "{}" {
		return map[string]any{}, nil
	}
	if strings.HasPrefix(s, "[") || strings.HasPrefix(s, "{") {
		if !strings.HasSuffix(s, "]") && !strings.HasSuffix(s, "}") {
			return nil, errors.New("detect: multi-line flow collections are not supported")
		}
		return parseYAMLFlow(s)
	}
	if s[0] == '\'' {
		if len(s) < 2 || s[len(s)-1] != '\'' {
			return nil, errors.New("detect: unterminated single-quoted scalar")
		}
		body := s[1 : len(s)-1]
		return strings.ReplaceAll(body, "''", "'"), nil
	}
	if s[0] == '"' {
		if len(s) < 2 || s[len(s)-1] != '"' {
			return nil, errors.New("detect: unterminated double-quoted scalar")
		}
		body := s[1 : len(s)-1]
		u, err := strconv.Unquote(`"` + body + `"`)
		if err != nil {
			return nil, errors.New("detect: invalid double-quoted scalar")
		}
		return u, nil
	}
	switch s {
	case "null", "Null", "NULL", "~":
		return nil, nil
	case "true", "True", "TRUE":
		return true, nil
	case "false", "False", "FALSE":
		return false, nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f, nil
	}
	return s, nil
}

func parseYAMLFlow(s string) (any, error) {
	if strings.HasPrefix(s, "[") {
		if !strings.HasSuffix(s, "]") {
			return nil, errors.New("detect: invalid flow sequence")
		}
		body := strings.TrimSpace(s[1 : len(s)-1])
		if body == "" {
			return []any{}, nil
		}
		parts, err := splitYAMLFlow(body)
		if err != nil {
			return nil, err
		}
		out := make([]any, 0, len(parts))
		for _, part := range parts {
			v, err := parseYAMLScalar(part)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}
	if !strings.HasSuffix(s, "}") {
		return nil, errors.New("detect: invalid flow mapping")
	}
	body := strings.TrimSpace(s[1 : len(s)-1])
	if body == "" {
		return map[string]any{}, nil
	}
	parts, err := splitYAMLFlow(body)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for _, part := range parts {
		key, val, ok := splitYAMLKey(strings.TrimSpace(part))
		if !ok {
			return nil, errors.New("detect: invalid flow mapping entry")
		}
		v, err := parseYAMLScalar(val)
		if err != nil {
			return nil, err
		}
		out[key] = v
	}
	return out, nil
}

func splitYAMLFlow(body string) ([]string, error) {
	var parts []string
	start := 0
	single, double := false, false
	depth := 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case c == '\'' && !double:
			single = !single
		case c == '"' && !single:
			double = !double
		case !single && !double && (c == '[' || c == '{'):
			depth++
		case !single && !double && (c == ']' || c == '}'):
			depth--
		case c == ',' && !single && !double && depth == 0:
			parts = append(parts, strings.TrimSpace(body[start:i]))
			start = i + 1
		}
	}
	parts = append(parts, strings.TrimSpace(body[start:]))
	for _, p := range parts {
		if p == "" {
			return nil, errors.New("detect: empty flow collection item")
		}
	}
	return parts, nil
}

// EOF: "yaml.go"
