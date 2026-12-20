// File: "terminal_protocol.go"

package tui

import (
	"regexp"
	"strconv"
	"strings"
)

var kittyFlagsRe = regexp.MustCompile(`\x1b\[\?(\d+)u`)

// TerminalCapabilitiesQuery asks for Kitty keyboard protocol status and the
// terminal palette (OSC 10/11/4 + OSC 2031), terminated by a DA1 sentinel.
func TerminalCapabilitiesQuery() string {
	var b strings.Builder
	b.WriteString("\x1b[?u")
	b.WriteString("\x1b]10;?\x1b\\")
	b.WriteString("\x1b]11;?\x1b\\")
	for i := 0; i < 16; i++ {
		b.WriteString("\x1b]4;")
		b.WriteString(strconv.Itoa(i))
		b.WriteString(";?\x1b\\")
	}
	b.WriteString("\x1b]2031;?\x1b\\")
	b.WriteString("\x1b[c")
	return b.String()
}

// KeyProtocolEnable enables the Kitty keyboard protocol with flags 1+2+4
// (disambiguate/event types/alternate keys) or the modifyOtherKeys fallback.
func KeyProtocolEnable(kitty bool) string {
	if kitty {
		return "\x1b[>7u"
	}
	return "\x1b[>4;2m"
}

// KeyProtocolDisable restores the previous keyboard protocol state.
func KeyProtocolDisable(kitty bool) string {
	if kitty {
		return "\x1b[<u"
	}
	return "\x1b[>4;0m"
}

// ParseTerminalCapabilities parses capability/palette replies and reports
// whether Kitty keyboard protocol is supported.
func ParseTerminalCapabilities(data string) (TerminalPalette, bool) {
	kind := kittyFlagsRe.MatchString(data)
	return ParsePaletteResponses(data), kind
}

// EOF: "terminal_protocol.go"
