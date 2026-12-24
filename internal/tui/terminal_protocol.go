// File: "terminal_protocol.go"

package tui

import (
	"regexp"
	"strconv"
	"strings"
)

var kittyFlagsRe = regexp.MustCompile(`\x1b\[\?(\d+)u`)

// kittyGraphicsReplyRe matches a positive Kitty graphics reply: the APC G
// sequence carrying the OK status (for example ESC _G i=1;OK ESC\).
var kittyGraphicsReplyRe = regexp.MustCompile(`\x1b_G(?:[^;\x1b]*;)?OK\x1b\\`)

// KittyGraphicsQuery returns the Kitty graphics capability probe: a query
// (a=q) for a 1x1 RGB image. Terminals implementing Kitty graphics (Kitty,
// Ghostty, cterm, ...) answer ESC _G i=1;OK ESC\; other terminals ignore the
// sequence, so the reply has to be handled without waiting for it.
func KittyGraphicsQuery() string {
	return "\x1b_Gi=1,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
}

// ParseKittyGraphicsReply reports whether data carries a positive answer to
// KittyGraphicsQuery (accepted with or without an image id).
func ParseKittyGraphicsReply(data string) bool {
	return kittyGraphicsReplyRe.MatchString(data)
}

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
