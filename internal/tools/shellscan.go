// File: "shellscan.go"

package tools

import "strings"

// activeShellConstructs reports shell metacharacter constructs that the bash
// guard must reject before execution.
type activeShellConstructs struct {
	// dollarParen is an active "$(" command substitution.
	dollarParen bool

	// backtick is an active ` command substitution.
	backtick bool

	// processSub is an active "<(" process substitution.
	processSub bool

	// ansiCQuote is an active unquoted "$'" ANSI-C quoting token.
	ansiCQuote bool
}

// scanActiveShellConstructs scans command with shell quote and heredoc rules
// so literal text inside single quotes, quoted heredoc bodies, and regex
// anchors such as '...$' do not trigger the guard. Active substitutions stay
// fail-closed: command substitution is active outside single quotes (including
// double quotes), backticks are active outside single quotes and quoted
// heredocs, process substitution is active only outside quotes, and ANSI-C
// quoting is active only when unquoted.
func scanActiveShellConstructs(command string) activeShellConstructs {
	var out activeShellConstructs
	var pending []pendingHeredoc
	inSingle, inDouble := false, false
	for i := 0; i < len(command); i++ {
		c := command[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			switch c {
			case '\\':
				if i+1 < len(command) {
					i++
				}
			case '"':
				inDouble = false
			case '`':
				out.backtick = true
			case '$':
				if strings.HasPrefix(command[i:], "$(") {
					out.dollarParen = true
				}
			}
			continue
		}
		switch c {
		case '\n':
			if len(pending) > 0 {
				i = consumeHeredocs(command, i+1, pending, &out) - 1
				pending = nil
			}
		case '\\':
			if i+1 < len(command) {
				i++
			}
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '#':
			if isShellCommentStart(command, i) {
				for i < len(command) && command[i] != '\n' {
					i++
				}
				i-- // the newline is handled on the next iteration
			}
		case '`':
			out.backtick = true
		case '$':
			if strings.HasPrefix(command[i:], "$(") {
				out.dollarParen = true
			} else if strings.HasPrefix(command[i:], "$'") {
				out.ansiCQuote = true
			}
		case '<':
			if strings.HasPrefix(command[i:], "<<<") {
				i += 2
				continue
			}
			if strings.HasPrefix(command[i:], "<<") {
				if h, end, ok := parseHeredocStart(command, i); ok {
					pending = append(pending, h)
					i = end - 1
				}
				continue
			}
			if strings.HasPrefix(command[i:], "<(") {
				out.processSub = true
			}
		}
	}
	return out
}

// pendingHeredoc describes one heredoc redirection whose body starts after the
// next unquoted newline.
type pendingHeredoc struct {
	// delimiter is the unquoted terminator word.
	delimiter string

	// quoted reports whether the delimiter was quoted or backslash-escaped, so
	// the body is literal and must not be scanned for expansions.
	quoted bool

	// stripTabs enables leading-tab stripping for <<- redirections.
	stripTabs bool
}

// isShellCommentStart reports whether the '#' at index starts a shell comment
// (it must begin a word).
func isShellCommentStart(command string, index int) bool {
	if index == 0 {
		return true
	}
	switch command[index-1] {
	case ' ', '\t', '\r', '\n', ';', '|', '&', '(', ')':
		return true
	}
	return false
}

// parseHeredocStart parses "<<", "<<-", delimiter and optional quotes at index.
// It returns the pending heredoc and the index just after the delimiter word.
func parseHeredocStart(command string, index int) (pendingHeredoc, int, bool) {
	i := index + 2
	if i < len(command) && command[i] == '-' {
		i++
	}
	for i < len(command) && (command[i] == ' ' || command[i] == '\t') {
		i++
	}
	if i >= len(command) || command[i] == '\n' {
		return pendingHeredoc{}, index, false
	}
	if strings.ContainsRune(";|&<>()", rune(command[i])) {
		return pendingHeredoc{}, index, false
	}
	h := pendingHeredoc{stripTabs: i > index+2 && command[index+2] == '-'}
	var delim strings.Builder
	hasToken := false
	for i < len(command) {
		c := command[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || strings.ContainsRune(";|&<>()", rune(c)) {
			break
		}
		hasToken = true
		switch c {
		case '\'', '"':
			h.quoted = true
			quote := c
			i++
			for i < len(command) && command[i] != quote {
				if command[i] == '\n' {
					break
				}
				delim.WriteByte(command[i])
				i++
			}
			if i < len(command) && command[i] == quote {
				i++
			}
			continue
		case '\\':
			h.quoted = true
			if i+1 < len(command) {
				delim.WriteByte(command[i+1])
				i += 2
				continue
			}
		default:
			delim.WriteByte(c)
			i++
		}
	}
	if !hasToken || delim.Len() == 0 {
		return pendingHeredoc{}, index, false
	}
	h.delimiter = delim.String()
	return h, i, true
}

// consumeHeredocs skips or scans heredoc bodies that begin at start. Quoted
// bodies are literal; unquoted bodies may expand "$(" and backticks. It
// returns the index just after the last consumed body (or len(command)).
func consumeHeredocs(command string, start int, pending []pendingHeredoc, out *activeShellConstructs) int {
	pos := start
	for _, h := range pending {
		for pos <= len(command) {
			lineStart := pos
			lineEnd := strings.IndexByte(command[pos:], '\n')
			next := len(command)
			if lineEnd >= 0 {
				lineEnd += pos
				next = lineEnd + 1
			} else {
				lineEnd = len(command)
			}
			line := strings.TrimSuffix(command[lineStart:lineEnd], "\r")
			if h.stripTabs {
				line = strings.TrimLeft(line, "\t")
			}
			if line == h.delimiter {
				pos = next
				break
			}
			if !h.quoted {
				scanHeredocExpansions(command[lineStart:lineEnd], out)
			}
			if next == len(command) {
				pos = len(command)
				break
			}
			pos = next
		}
	}
	return pos
}

// scanHeredocExpansions marks active "$(" and backtick substitutions inside an
// unquoted heredoc body. Quotes are literal there and do not suppress them.
func scanHeredocExpansions(body string, out *activeShellConstructs) {
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '\\':
			if i+1 < len(body) {
				i++
			}
		case '`':
			out.backtick = true
		case '$':
			if strings.HasPrefix(body[i:], "$(") {
				out.dollarParen = true
			}
		}
	}
}

// shellHasOutputRedirect reports whether command contains an unquoted ">"
// output redirection outside comments.
func shellHasOutputRedirect(command string) bool {
	inSingle, inDouble := false, false
	for i := 0; i < len(command); i++ {
		c := command[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			switch c {
			case '\\':
				if i+1 < len(command) {
					i++
				}
			case '"':
				inDouble = false
			case '>':
				return true
			}
			continue
		}
		switch c {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '\\':
			if i+1 < len(command) {
				i++
			}
		case '#':
			if isShellCommentStart(command, i) {
				for i < len(command) && command[i] != '\n' {
					i++
				}
			}
		case '>':
			return true
		}
	}
	return false
}

// EOF: "shellscan.go"
