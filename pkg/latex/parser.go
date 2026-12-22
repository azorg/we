// File: "parser.go"

package latex

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (

	// conditionPrefixRe detects conditions that already start with a keyword
	// such as "if" or "otherwise" in a cases environment.
	conditionPrefixRe = regexp.MustCompile(`(?i)^(?:if|when|for|otherwise)\b`)

	// uppercasedScriptRe matches runes that keep a script inline instead of
	// stacking it in display mode (pi-tui /[A-Z*∗]/).
	uppercasedScriptRe = regexp.MustCompile(`[A-Z*∗]`)
)

// parser is the recursive-descent LaTeX parser ported from pi-tui 1.10.0
// src/latex.ts. Positions are rune offsets so Unicode text inside \text{...}
// is never split.
type parser struct {
	// source is the input split into runes.
	source []rune

	// nodes is the shared layout-node list of the render call.
	nodes *[]layoutNode

	// display enables display-math layout.
	display bool

	// pos is the current rune offset in source.
	pos int

	// supported records whether the input stayed within the supported subset.
	supported bool

	// stackFractions allows nested fractions to stack in display mode.
	stackFractions bool

	// scriptDepth counts nested script arguments.
	scriptDepth int

	// depth bounds recursive parse calls (safe-go).
	depth int
}

// newParser creates a parser over source sharing nodes with nested parsers.
func newParser(source []rune, nodes *[]layoutNode, display bool, depth int) *parser {
	return &parser{
		source:         source,
		nodes:          nodes,
		display:        display,
		supported:      true,
		stackFractions: true,
		depth:          depth,
	}
}

// render parses the whole source and returns the normalized output.
func (p *parser) render() (string, bool) {
	rendered := p.parseSequence(0)
	if !p.supported || p.pos != len(p.source) {
		return "", false
	}
	out := normalizeOutput(rendered)
	if outputTooLarge(out) {
		return "", false
	}
	return out, true
}

// outputTooLarge reports whether value exceeds the output line or byte bound.
func outputTooLarge(value string) bool {
	if len(value) > maxOutputBytes {
		return true
	}
	return strings.Count(value, "\n")+1 > maxOutputLines
}

// addNode appends one layout node while enforcing the node bound.
func (p *parser) addNode(node layoutNode) (int, bool) {
	if len(*p.nodes) >= maxNodes {
		p.supported = false
		return 0, false
	}
	*p.nodes = append(*p.nodes, node)
	return len(*p.nodes) - 1, true
}

// layoutMarker formats the marker of one layout node.
func layoutMarker(index int) string {
	return fmt.Sprintf("%s%d%s", layoutMarkerStart, index, layoutMarkerEnd)
}

// parseSequence parses source until endCharacter (0 at top level).
func (p *parser) parseSequence(endCharacter rune) string {
	p.depth++
	if p.depth > maxDepth {
		p.depth--
		p.supported = false
		return ""
	}
	defer func() { p.depth-- }()
	var result strings.Builder
	for p.pos < len(p.source) {
		character := p.source[p.pos]
		if endCharacter != 0 && character == endCharacter {
			p.pos++
			return result.String()
		}
		if character == '}' {
			p.supported = false
			return result.String()
		}
		if character == '{' {
			p.pos++
			result.WriteString(p.parseSequence('}'))
			continue
		}
		if character == '\\' {
			command := p.parseCommand()
			if command == negativeSpace {
				trimmed := strings.TrimRightFunc(result.String(), unicode.IsSpace)
				if strings.HasSuffix(trimmed, namedOperatorEnd) {
					trimmed = strings.TrimSuffix(trimmed, namedOperatorEnd)
				}
				result.Reset()
				result.WriteString(trimmed)
			} else {
				result.WriteString(command)
			}
			continue
		}
		if character == '^' || character == '_' {
			p.pos++
			trimmed := strings.TrimRightFunc(result.String(), unicode.IsSpace)
			result.Reset()
			result.WriteString(trimmed)
			script := p.parseScripts(character)
			current := result.String()
			if strings.HasSuffix(current, namedOperatorEnd) {
				result.Reset()
				result.WriteString(strings.TrimSuffix(current, namedOperatorEnd))
				result.WriteString(script)
				result.WriteString(namedOperatorEnd)
			} else {
				result.WriteString(script)
			}
			continue
		}
		if unicode.IsSpace(character) {
			result.WriteString(p.parseWhitespace())
			continue
		}
		if character == '=' || character == '<' || character == '>' {
			current := strings.TrimRightFunc(result.String(), unicode.IsSpace)
			result.Reset()
			result.WriteString(current)
			result.WriteByte(' ')
			result.WriteRune(character)
			result.WriteByte(' ')
			p.pos++
			continue
		}
		if character == '&' {
			p.pos++
			continue
		}
		if character == '~' {
			p.pos++
			result.WriteByte(' ')
			continue
		}
		if character == '.' {
			if index, ok := trailingLayoutMarker(result.String()); ok && index >= 0 && index < len(*p.nodes) {
				node := &(*p.nodes)[index]
				if node.kind == nodeLines && len(node.lines) > 0 {
					last := len(node.lines) - 1
					node.lines[last] += "."
					p.pos++
					continue
				}
			}
		}
		result.WriteRune(character)
		p.pos++
	}
	if endCharacter != 0 {
		p.supported = false
	}
	return result.String()
}

// parseScripts parses a superscript/subscript pair and formats it.
func (p *parser) parseScripts(initialMarker rune) string {
	scripts := map[string]string{}
	present := map[string]bool{}
	var order []string
	parse := func(marker rune) {
		kind := "sup"
		if marker == '_' {
			kind = "sub"
		}
		p.scriptDepth++
		value := p.parseRequiredArgument(false)
		p.scriptDepth--
		scripts[kind] = value
		present[kind] = true
		order = append(order, kind)
	}
	parse(initialMarker)
	nextPosition := p.pos
	for nextPosition < len(p.source) && unicode.IsSpace(p.source[nextPosition]) {
		nextPosition++
	}
	if nextPosition < len(p.source) {
		nextMarker := p.source[nextPosition]
		if (nextMarker == '^' || nextMarker == '_') && nextMarker != initialMarker {
			p.pos = nextPosition + 1
			parse(nextMarker)
		}
	}
	var subUnicode, supUnicode string
	var hasSubUnicode, hasSupUnicode bool
	if present["sub"] {
		subUnicode, hasSubUnicode = formatUnicodeScript(scripts["sub"], "sub")
	}
	if present["sup"] {
		supUnicode, hasSupUnicode = formatUnicodeScript(scripts["sup"], "sup")
	}
	canUseLayout := true
	for _, kind := range []string{"sub", "sup"} {
		if !present[kind] {
			continue
		}
		value := scripts[kind]
		if strings.Contains(value, "/") ||
			(!strings.Contains(value, layoutMarkerStart) &&
				utf8.RuneCountInString(value) > 1 &&
				!uppercasedScriptRe.MatchString(value)) {
			canUseLayout = false
		}
	}
	needsLayout := p.display && canUseLayout &&
		(p.scriptDepth > 0 ||
			(present["sub"] && !hasSubUnicode) ||
			(present["sup"] && !hasSupUnicode))
	if !needsLayout {
		var b strings.Builder
		for _, kind := range order {
			if kind == "sub" {
				if hasSubUnicode {
					b.WriteString(subUnicode)
				} else {
					b.WriteString(formatScript(scripts[kind], kind))
				}
			} else {
				if hasSupUnicode {
					b.WriteString(supUnicode)
				} else {
					b.WriteString(formatScript(scripts[kind], kind))
				}
			}
		}
		return b.String()
	}
	node := layoutNode{kind: nodeScript}
	if present["sub"] {
		value := normalizeOutput(scripts["sub"])
		node.lower = &value
	}
	if present["sup"] {
		value := normalizeOutput(scripts["sup"])
		node.upper = &value
	}
	index, ok := p.addNode(node)
	if !ok {
		return ""
	}
	return layoutMarker(index)
}

// parseWhitespace consumes a whitespace run and returns one space.
func (p *parser) parseWhitespace() string {
	for p.pos < len(p.source) && unicode.IsSpace(p.source[p.pos]) {
		p.pos++
	}
	return " "
}

// parseCommand parses one backslash command starting at its backslash.
func (p *parser) parseCommand() string {
	p.depth++
	if p.depth > maxDepth {
		p.depth--
		p.supported = false
		return ""
	}
	defer func() { p.depth-- }()
	p.pos++
	if p.pos >= len(p.source) {
		p.supported = false
		return ""
	}
	first := p.source[p.pos]
	if first == '\n' || first == '\r' {
		p.pos++
		if first == '\r' && p.pos < len(p.source) && p.source[p.pos] == '\n' {
			p.pos++
		}
		return " "
	}
	var command string
	if isASCIILetter(first) {
		start := p.pos
		for p.pos < len(p.source) && isASCIILetter(p.source[p.pos]) {
			p.pos++
		}
		command = string(p.source[start:p.pos])
	} else {
		command = string(first)
		p.pos++
	}
	if command == `\` {
		return "\n"
	}
	if spacingCommands[command] {
		return " "
	}
	if negativeSpacingCommands[command] {
		return negativeSpace
	}
	if fontSwitchCommands[command] {
		for p.pos < len(p.source) && unicode.IsSpace(p.source[p.pos]) {
			p.pos++
		}
		return ""
	}
	if ignoredCommands[command] {
		return ""
	}
	if command == "{" || command == "}" || command == "$" || command == "%" ||
		command == "#" || command == "_" || command == "&" {
		return command
	}
	if command == "|" {
		return "‖"
	}
	if command == "not" {
		value := strings.TrimSpace(p.parseRequiredArgument(false))
		if negated, ok := negatedSymbols[value]; ok {
			return " " + negated + " "
		}
		characters := []rune(value)
		if len(characters) == 0 {
			p.supported = false
			return ""
		}
		return " " + string(characters[0]) + "\u0338" + string(characters[1:]) + " "
	}
	if limitOperators[command] {
		return p.parseOperator(command, "bracket", true, true)
	}
	if symbol, ok := symbols[command]; ok {
		if displayLimitSymbols[command] {
			return p.parseOperator(symbol, "script", true, false)
		}
		if command == "cdot" || command == "times" || relationCommands[command] {
			return " " + symbol + " "
		}
		return symbol
	}
	if namedOperators[command] {
		return namedOperatorStart + command + namedOperatorEnd
	}
	if sizeCommands[command] {
		return ""
	}
	if command == "left" || command == "middle" || command == "right" {
		if p.pos < len(p.source) && p.source[p.pos] == '.' {
			p.pos++
		}
		return ""
	}
	if command == "frac" || command == "dfrac" || command == "tfrac" {
		shouldStack := p.display && p.stackFractions && command != "tfrac"
		numerator := p.parseRequiredArgument(!shouldStack)
		denominator := p.parseRequiredArgument(!shouldStack)
		if shouldStack {
			index, ok := p.addNode(layoutNode{
				kind:        nodeFraction,
				numerator:   normalizeOutput(numerator),
				denominator: normalizeOutput(denominator),
			})
			if !ok {
				return ""
			}
			return layoutMarker(index)
		}
		return formatFraction(numerator, denominator)
	}
	if command == "sqrt" {
		degree, hasDegree := p.parseOptionalArgument()
		degree = strings.TrimSpace(degree)
		value := p.parseRequiredArgument(true)
		if !hasDegree || degree == "2" {
			return formatRoot(value, "√")
		}
		if degree == "3" {
			return formatRoot(value, "∛")
		}
		if degree == "4" {
			return formatRoot(value, "∜")
		}
		return formatScript(degree, "sup") + formatRoot(value, "√")
	}
	if command == "boxed" || command == "fbox" {
		return "[" + strings.TrimSpace(p.parseRequiredArgument(true)) + "]"
	}
	if command == "binom" || command == "dbinom" || command == "tbinom" {
		first := p.parseRequiredArgument(true)
		second := p.parseRequiredArgument(true)
		return "(" + first + " choose " + second + ")"
	}
	if accent, ok := accents[command]; ok {
		value := p.parseRequiredArgument(true)
		if utf8.RuneCountInString(value) == 1 {
			return value + accent
		}
		return command + "(" + value + ")"
	}
	if command == "mathbb" {
		value := p.parseRequiredArgument(true)
		var b strings.Builder
		for _, r := range value {
			if mapped, ok := blackboard[string(r)]; ok {
				b.WriteString(mapped)
			} else {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	if command == "operatorname" {
		starred := p.pos < len(p.source) && p.source[p.pos] == '*'
		if starred {
			p.pos++
		}
		operator := strings.TrimSpace(normalizeOutput(p.parseRequiredArgument(true)))
		return p.parseOperator(operator, "bracket", starred, true)
	}
	if command == "mod" || command == "bmod" {
		return " mod "
	}
	if command == "pmod" || command == "pod" {
		value := strings.TrimSpace(p.parseRequiredArgument(true))
		if command == "pmod" {
			return " (mod " + value + ")"
		}
		return " (" + value + ")"
	}
	if command == "overset" || command == "stackrel" {
		upper := p.parseRequiredArgument(true)
		value := strings.TrimSpace(p.parseRequiredArgument(true))
		return value + formatScript(upper, "sup")
	}
	if command == "underset" {
		lower := p.parseRequiredArgument(true)
		value := strings.TrimSpace(p.parseRequiredArgument(true))
		return value + formatScript(lower, "sub")
	}
	if plainWrappers[command] {
		value := p.parseRequiredArgument(true)
		if strings.HasPrefix(command, "text") || command == "mbox" {
			return value
		}
		return strings.TrimSpace(value)
	}
	if command == "begin" {
		return p.parseEnvironment()
	}
	if command == "end" {
		p.supported = false
		return ""
	}
	p.supported = false
	return `\` + command
}

// parseOperator parses limits and scripts attached to an operator.
func (p *parser) parseOperator(operator, inlineLowerStyle string, displayLimits, spaced bool) string {
	useDisplayLimits := displayLimits
	modifierPosition := p.pos
	for modifierPosition < len(p.source) && (p.source[modifierPosition] == ' ' || p.source[modifierPosition] == '\t') {
		modifierPosition++
	}
	if matched, limits := matchOperatorModifier(p.source[modifierPosition:]); matched != "" {
		useDisplayLimits = limits
		p.pos = modifierPosition + len([]rune(matched))
	}
	var lower, upper string
	var hasLower, hasUpper bool
	for {
		scriptPosition := p.pos
		for scriptPosition < len(p.source) && (p.source[scriptPosition] == ' ' || p.source[scriptPosition] == '\t') {
			scriptPosition++
		}
		if scriptPosition >= len(p.source) {
			break
		}
		kind := p.source[scriptPosition]
		if kind != '_' && kind != '^' {
			break
		}
		p.pos = scriptPosition + 1
		value := strings.ReplaceAll(normalizeOutput(p.parseRequiredArgument(false)), " ", "")
		if kind == '_' {
			if hasLower {
				p.supported = false
			}
			lower = value
			hasLower = true
		} else {
			if hasUpper {
				p.supported = false
			}
			upper = value
			hasUpper = true
		}
	}
	if p.display && useDisplayLimits && (hasLower || hasUpper) {
		node := layoutNode{kind: nodeOperator, operator: operator}
		if hasLower {
			value := lower
			node.lower = &value
		}
		if hasUpper {
			value := upper
			node.upper = &value
		}
		index, ok := p.addNode(node)
		if !ok {
			return ""
		}
		return layoutMarker(index)
	}
	rendered := operator
	if hasLower {
		if inlineLowerStyle == "bracket" {
			rendered += "[" + lower + "]"
		} else {
			rendered += formatScript(lower, "sub")
		}
	}
	if hasUpper {
		rendered += formatScript(upper, "sup")
	}
	if spaced {
		return " " + rendered + " "
	}
	return rendered
}

// matchOperatorModifier matches a leading (limits) or (nolimits) modifier and
// returns the matched text (including the parenthesis) plus whether limits
// were enabled.
func matchOperatorModifier(source []rune) (string, bool) {
	if len(source) == 0 || source[0] != '(' {
		return "", false
	}
	for _, name := range []string{"limits", "nolimits"} {
		nameRunes := []rune(name)
		if len(source) < 1+len(nameRunes) {
			continue
		}
		match := true
		for i, r := range nameRunes {
			if source[1+i] != r {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		next := 1 + len(nameRunes)
		if next < len(source) && isASCIILetter(source[next]) {
			continue
		}
		return string(source[:next]), name == "limits"
	}
	return "", false
}

// parseRequiredArgument parses a braced group, command or single rune.
func (p *parser) parseRequiredArgument(stackFractions bool) string {
	previous := p.stackFractions
	p.stackFractions = previous && stackFractions
	value := p.parseRequiredArgumentValue()
	p.stackFractions = previous
	return value
}

// parseRequiredArgumentValue parses one required argument value.
func (p *parser) parseRequiredArgumentValue() string {
	for p.pos < len(p.source) && unicode.IsSpace(p.source[p.pos]) {
		p.pos++
	}
	if p.pos >= len(p.source) {
		p.supported = false
		return ""
	}
	if p.source[p.pos] == '{' {
		p.pos++
		return p.parseSequence('}')
	}
	if p.source[p.pos] == '\\' {
		return p.parseCommand()
	}
	value := p.source[p.pos]
	p.pos++
	return string(value)
}

// parseOptionalArgument parses a bracketed optional argument.
func (p *parser) parseOptionalArgument() (string, bool) {
	for p.pos < len(p.source) && (p.source[p.pos] == ' ' || p.source[p.pos] == '\t') {
		p.pos++
	}
	if p.pos >= len(p.source) || p.source[p.pos] != '[' {
		return "", false
	}
	end := -1
	for i := p.pos + 1; i < len(p.source); i++ {
		if p.source[i] == ']' {
			end = i
			break
		}
	}
	if end < 0 {
		p.supported = false
		return "", false
	}
	value := string(p.source[p.pos+1 : end])
	p.pos = end + 1
	return p.renderNested(value, true), true
}

// readRawGroup reads a braced group without interpreting its contents.
func (p *parser) readRawGroup() (string, bool) {
	for p.pos < len(p.source) && (p.source[p.pos] == ' ' || p.source[p.pos] == '\t') {
		p.pos++
	}
	if p.pos >= len(p.source) || p.source[p.pos] != '{' {
		p.supported = false
		return "", false
	}
	p.pos++
	start := p.pos
	depth := 1
	for p.pos < len(p.source) {
		character := p.source[p.pos]
		if character == '\\' {
			p.pos += 2
			continue
		}
		if character == '{' {
			depth++
		}
		if character == '}' {
			depth--
		}
		if depth == 0 {
			value := string(p.source[start:p.pos])
			p.pos++
			return value, true
		}
		p.pos++
	}
	p.supported = false
	return "", false
}

// splitEnvironmentRows splits a matrix or cases body on row separators: two
// backslashes plus an optional [spacing] argument (pi-tui splitEnvironmentRows).
func splitEnvironmentRows(body string) []string {
	runes := []rune(body)
	rows := make([]string, 0, 1)
	start := 0
	for i := 0; i+1 < len(runes); i++ {
		if runes[i] != '\\' || runes[i+1] != '\\' {
			continue
		}
		rows = append(rows, string(runes[start:i]))
		i += 2
		if i < len(runes) && runes[i] == '[' {
			j := i + 1
			for j < len(runes) && runes[j] != ']' && runes[j] != '\n' {
				j++
			}
			if j < len(runes) && runes[j] == ']' {
				i = j + 1
			}
		}
		start = i
		i--
	}
	rows = append(rows, string(runes[start:]))
	return rows
}

// stripLeadingBraceArg removes a leading {column-spec} argument (array).
func stripLeadingBraceArg(body string) string {
	runes := []rune(body)
	index := 0
	for index < len(runes) && unicode.IsSpace(runes[index]) {
		index++
	}
	if index >= len(runes) || runes[index] != '{' {
		return body
	}
	end := index + 1
	for end < len(runes) && runes[end] != '}' {
		end++
	}
	if end >= len(runes) {
		return body
	}
	return string(runes[end+1:])
}

// parseEnvironment parses a \begin{env}...\end{env} environment.
func (p *parser) parseEnvironment() string {
	environment, ok := p.readRawGroup()
	if !ok {
		return ""
	}
	endMarker := []rune(`\end{` + environment + `}`)
	end := indexOfRunes(p.source, endMarker, p.pos)
	if end < 0 {
		p.supported = false
		return ""
	}
	body := string(p.source[p.pos:end])
	p.pos = end + len(endMarker)
	if environment == "equation" || environment == "equation*" || environment == "displaymath" {
		return strings.TrimSpace(p.renderNested(body, true))
	}
	switch environment {
	case "aligned", "align", "align*", "alignedat", "alignat", "alignat*",
		"gather", "gathered", "multline", "multline*", "split":
		alignedAt := environment == "alignedat" || environment == "alignat" || environment == "alignat*"
		alignedBody := body
		if alignedAt {
			alignedBody = stripLeadingBraceArg(body)
		}
		rows := splitEnvironmentRows(alignedBody)
		var out []string
		for _, row := range rows {
			cells := strings.Split(row, "&")
			source := ""
			if alignedAt {
				var parts []string
				for index := 0; index < len(cells); index += 2 {
					end := index + 2
					if end > len(cells) {
						end = len(cells)
					}
					parts = append(parts, strings.Join(cells[index:end], ""))
				}
				source = strings.Join(parts, " ")
			} else {
				source = strings.Join(cells, "")
			}
			rendered := strings.TrimSpace(p.renderNested(source, true))
			if rendered != "" {
				out = append(out, rendered)
			}
		}
		return strings.Join(out, "\n")
	case "cases", "cases*":
		return p.renderCases(body)
	case "array", "matrix", "smallmatrix", "pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix":
		matrixBody := body
		if environment == "array" {
			matrixBody = stripLeadingBraceArg(body)
		}
		return p.renderMatrix(environment, matrixBody)
	}
	p.supported = false
	return body
}

// renderCases renders a cases environment as a single layout block.
func (p *parser) renderCases(body string) string {
	var rows [][]string
	for _, row := range splitEnvironmentRows(body) {
		cells := strings.Split(row, "&")
		trimmed := make([]string, len(cells))
		any := false
		for i, cell := range cells {
			trimmed[i] = strings.TrimSpace(p.renderNested(cell, false))
			if trimmed[i] != "" {
				any = true
			}
		}
		if any {
			rows = append(rows, trimmed)
		}
	}
	valueWidth := 0
	for _, row := range rows {
		value := trimTrailingComma(cellAt(row, 0))
		if w := VisibleWidth(value); w > valueWidth {
			valueWidth = w
		}
	}
	contents := make([]string, 0, len(rows))
	for _, row := range rows {
		value := trimTrailingComma(cellAt(row, 0))
		condition := cellAt(row, 1)
		if condition == "" {
			contents = append(contents, value)
			continue
		}
		conditionPrefix := " if "
		if conditionPrefixRe.MatchString(condition) {
			conditionPrefix = " "
		}
		pad := valueWidth - VisibleWidth(value)
		if pad < 0 {
			pad = 0
		}
		contents = append(contents, value+strings.Repeat(protectedSpace, pad)+conditionPrefix+condition)
	}
	if len(contents) <= 1 {
		if len(contents) == 0 {
			return ""
		}
		return "⎧ " + contents[0]
	}
	middle := len(contents) / 2
	visualRows := make([]string, 0, len(contents)+1)
	visualRows = append(visualRows, contents...)
	missing := make([]bool, len(contents)+1)
	if len(contents)%2 == 0 {
		insert := make([]string, 0, len(visualRows)+1)
		insert = append(insert, visualRows[:middle]...)
		insert = append(insert, "")
		insert = append(insert, visualRows[middle:]...)
		visualRows = insert
		missing = make([]bool, len(visualRows))
		missing[middle] = true
	}
	lines := make([]string, 0, len(visualRows))
	for index, content := range visualRows {
		delimiter := "⎨"
		if index == 0 {
			delimiter = "⎧"
		} else if index == len(visualRows)-1 {
			delimiter = "⎩"
		}
		if missing[index] {
			lines = append(lines, delimiter)
		} else {
			lines = append(lines, delimiter+" "+content)
		}
	}
	index, ok := p.addNode(layoutNode{kind: nodeLines, lines: lines, baseline: middle})
	if !ok {
		return ""
	}
	return layoutMarker(index)
}

// renderMatrix renders one matrix-family environment.
func (p *parser) renderMatrix(environment, body string) string {
	var matrix [][]string
	for _, row := range splitEnvironmentRows(body) {
		cells := strings.Split(row, "&")
		trimmed := make([]string, len(cells))
		any := false
		for i, cell := range cells {
			trimmed[i] = strings.TrimSpace(p.renderNested(cell, false))
			if trimmed[i] != "" {
				any = true
			}
		}
		if any {
			matrix = append(matrix, trimmed)
		}
	}
	columnCount := 0
	for _, row := range matrix {
		if len(row) > columnCount {
			columnCount = len(row)
		}
	}
	columnWidths := make([]int, columnCount)
	for _, row := range matrix {
		for column := 0; column < columnCount; column++ {
			if w := VisibleWidth(cellAt(row, column)); w > columnWidths[column] {
				columnWidths[column] = w
			}
		}
	}
	rows := make([]string, 0, len(matrix))
	for _, row := range matrix {
		cells := make([]string, 0, columnCount)
		for column := 0; column < columnCount; column++ {
			cell := cellAt(row, column)
			pad := columnWidths[column] - VisibleWidth(cell)
			if pad < 0 {
				pad = 0
			}
			cells = append(cells, cell+strings.Repeat(protectedSpace, pad))
		}
		rows = append(rows, strings.Join(cells, " │ "))
	}
	var lines []string
	if environment == "array" || environment == "matrix" || environment == "smallmatrix" {
		lines = rows
	} else {
		delimiters := map[string][6]string{
			"pmatrix": {"⎛", "⎞", "⎜", "⎟", "⎝", "⎠"},
			"bmatrix": {"⎡", "⎤", "⎢", "⎥", "⎣", "⎦"},
			"Bmatrix": {"⎧", "⎫", "⎨", "⎬", "⎩", "⎭"},
			"vmatrix": {"│", "│", "│", "│", "│", "│"},
			"Vmatrix": {"║", "║", "║", "║", "║", "║"},
		}
		delimiter, ok := delimiters[environment]
		if !ok {
			p.supported = false
			return strings.Join(rows, "\n")
		}
		lines = make([]string, 0, len(rows))
		for index, row := range rows {
			left := delimiter[2]
			right := delimiter[3]
			if index == 0 {
				left = delimiter[0]
				right = delimiter[1]
			} else if index == len(rows)-1 {
				left = delimiter[4]
				right = delimiter[5]
			}
			lines = append(lines, left+" "+row+" "+right)
		}
	}
	if len(lines) <= 1 {
		if len(lines) == 0 {
			return ""
		}
		return lines[0]
	}
	index, ok := p.addNode(layoutNode{kind: nodeLines, lines: lines, baseline: 0})
	if !ok {
		return ""
	}
	return layoutMarker(index)
}

// renderNested parses a nested sub-expression sharing the layout nodes.
func (p *parser) renderNested(source string, stackFractions bool) string {
	if p.depth+1 > maxDepth {
		p.supported = false
		return source
	}
	child := newParser([]rune(source), p.nodes, p.display && stackFractions, p.depth+1)
	rendered, ok := child.render()
	if !ok {
		p.supported = false
		return source
	}
	return rendered
}

// cellAt returns one trimmed cell or the empty string when out of range.
func cellAt(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return row[index]
}

// trimTrailingComma removes one trailing comma and the whitespace after it.
func trimTrailingComma(value string) string {
	runes := []rune(value)
	end := len(runes)
	for end > 0 && unicode.IsSpace(runes[end-1]) {
		end--
	}
	if end > 0 && runes[end-1] == ',' {
		return string(runes[:end-1])
	}
	return value
}

// indexOfRunes returns the rune index of needle in haystack at or after from,
// or -1 when not found.
func indexOfRunes(haystack, needle []rune, from int) int {
	if len(needle) == 0 {
		return from
	}
	for i := from; i+len(needle) <= len(haystack); i++ {
		match := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// isASCIILetter reports whether r is an ASCII letter.
func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// render is the entry point behind Render and enforces the source bound.
func render(source string, opts Options) (string, bool) {
	if len(source) > maxSourceBytes {
		return "", false
	}
	var nodes []layoutNode
	p := newParser([]rune(source), &nodes, opts.Display, 0)
	rendered, ok := p.render()
	if !ok {
		return "", false
	}
	if len(nodes) == 0 {
		out := strings.ReplaceAll(rendered, protectedSpace, " ")
		if outputTooLarge(out) {
			return "", false
		}
		return out, true
	}
	laid := renderLayout(rendered, nodes)
	lines := laid.lines
	if len(lines) > maxOutputLines {
		return "", false
	}
	indentation := -1
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		trimmed := strings.TrimLeftFunc(line, unicode.IsSpace)
		indent := utf8.RuneCountInString(line) - utf8.RuneCountInString(trimmed)
		if indentation < 0 || indent < indentation {
			indentation = indent
		}
	}
	if indentation < 0 {
		indentation = 0
	}
	mapped := make([]string, 0, len(lines))
	for _, line := range lines {
		runes := []rune(line)
		if indentation < len(runes) {
			line = string(runes[indentation:])
		} else {
			line = ""
		}
		mapped = append(mapped, strings.TrimRightFunc(line, unicode.IsSpace))
	}
	out := strings.TrimRightFunc(strings.Join(mapped, "\n"), unicode.IsSpace)
	out = strings.ReplaceAll(out, protectedSpace, " ")
	if outputTooLarge(out) {
		return "", false
	}
	return out, true
}

// EOF: "parser.go"
