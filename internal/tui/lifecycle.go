// File: "lifecycle.go"

package tui

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/textwidth"
)

// capabilityReplyPatterns matches complete terminal replies expected during
// the startup capability query: DA1 and Kitty keyboard flags, cursor position
// reports, palette OSC replies and the Kitty graphics APC reply.
var capabilityReplyPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\x1b\[\?[0-9;]*[cu]`),
	regexp.MustCompile(`\x1b\[\d+;\d+R`),
	regexp.MustCompile(`\x1b](?:10|11|4;\d+|2031);[^\x07\x1b]*(?:\x07|\x1b\x5c)`),
	regexp.MustCompile(`\x1b_G[^\x1b]*\x1b\x5c`),
}

// capabilityInputRemainder removes complete terminal capability replies from
// the startup probe buffer and returns the remaining bytes (user typing or
// pastes), preserving their original order.
func capabilityInputRemainder(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	type span struct {
		start int
		end   int
	}
	var spans []span
	for _, re := range capabilityReplyPatterns {
		for _, loc := range re.FindAllIndex(data, -1) {
			spans = append(spans, span{start: loc[0], end: loc[1]})
		}
	}
	if len(spans) == 0 {
		return append([]byte(nil), data...)
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	remainder := make([]byte, 0, len(data))
	pos := 0
	for _, sp := range spans {
		if sp.start < pos {
			if sp.end > pos {
				pos = sp.end
			}
			continue
		}
		remainder = append(remainder, data[pos:sp.start]...)
		pos = sp.end
	}
	if pos < len(data) {
		remainder = append(remainder, data[pos:]...)
	}
	return remainder
}

// queryTerminalCapabilities sends the combined Kitty/palette query and waits
// briefly for replies; late responses are applied by handleRawEscape.
func (s *session) queryTerminalCapabilities() {
	if !supportsTerminalQueries() || s.rawIn == nil || s.rawOut == nil || s.rawReader == nil {
		return
	}
	if !s.regularMode && os.Getenv("TERM") != "dumb" {
		if err := s.writeRawOut(terminalWidthProbeQuery()); err != nil {
			return
		}
	}
	// Active Kitty graphics probe (D-234): terminals known from the
	// environment matrix are skipped; an answering terminal (cterm, ...)
	// enables Kitty graphics even when no environment variable names it.
	probeKitty := s.imageProbeAllowed()
	if probeKitty {
		if err := s.writeRawOut(KittyGraphicsQuery()); err != nil {
			return
		}
	}
	if err := s.writeRawOut(TerminalCapabilitiesQuery()); err != nil {
		return
	}
	deadline := time.Now().Add(80 * time.Millisecond)
	var buf strings.Builder
	for time.Now().Before(deadline) {
		b, ok, err := readInputByte(s.rawReader, s.rawIn.Fd(), 20*time.Millisecond)
		if err != nil {
			break
		}
		if !ok {
			continue
		}
		buf.WriteByte(b)
		if buf.Len() > 8192 {
			break
		}
		data := buf.String()
		if strings.Contains(data, "\x1b[?") && strings.HasSuffix(data, "c") {
			break
		}
	}
	remainder := capabilityInputRemainder([]byte(buf.String()))
	pal, kitty := ParseTerminalCapabilities(buf.String())
	if probeKitty && ParseKittyGraphicsReply(buf.String()) {
		s.imageProbeKitty = true
	}
	textwidth.SetTerminalProfile(parseTerminalWidthProfile(buf.String()))
	s.kittyKeys = kitty
	s.modifyOtherKeys = !kitty
	s.terminalPalette = pal
	if err := s.writeRawOut(KeyProtocolEnable(kitty)); err != nil {
		return
	}
	// Inline images are scaled from the cell geometry: ask for it (CSI 16 t)
	// only when the terminal can display images. The reply is applied by
	// dispatchEscape without blocking the event loop; until it arrives (or
	// when it never does) the 9x18 px default is used (D-148).
	if s.inlineImageProtocol() != ImageProtocolNone {
		if err := s.writeRawOut(imageCellSizeQuery()); err != nil {
			return
		}
		// Apply the geometry reply before the first frame is rendered so an
		// image is never laid out with the 9x18 fallback cell while the answer
		// is still in flight. Bytes read around the reply are pushed back for
		// the event loop.
		s.waitForImageCellSize(imageCellSizeReplyWait)
	}
	if strings.TrimSpace(s.themeName) == "auto" || strings.TrimSpace(s.themeName) == "automatic" {
		resolved := ResolveAutomaticTheme(s.themeName, pal)
		if th, ok := s.lookupTheme(resolved); ok {
			s.themeName = resolved
			s.theme = th
		}
	}
	if strings.TrimSpace(s.themeName) == "auto" || strings.TrimSpace(s.themeName) == "automatic" {
		// Fallback if theme lookup failed.
		s.themeName = ResolveAutomaticTheme(s.themeName, pal)
	}
	// Typed or pasted input that arrived before the DA1 sentinel is not a
	// capability reply: keep it for the event loop in the original order.
	s.pushBackInput(remainder)
}

// applyLatePaletteResponses applies capability replies that arrived after the
// startup query window.
func (s *session) applyLatePaletteResponses(data string) {
	if strings.TrimSpace(data) == "" {
		return
	}
	pal, kitty := ParseTerminalCapabilities(data)
	if kitty {
		s.enableLateKeyProtocol()
	}
	if pal.Detected {
		s.terminalPalette = pal
		if strings.TrimSpace(s.themeName) == "auto" || strings.TrimSpace(s.themeName) == "automatic" {
			resolved := ResolveAutomaticTheme(s.themeName, pal)
			if th, ok := s.lookupTheme(resolved); ok {
				s.themeName = resolved
				s.theme = th
				s.lastFrame = nil
			}
		}
	}
}

// applyLateKittyGraphics handles a Kitty graphics query reply that arrives
// after the startup capability window: enable inline images through the Kitty
// protocol, ask for the cell geometry and rebuild the transcript so markdown
// images appear without a restart.
func (s *session) applyLateKittyGraphics(data string) {
	if s.imageProbeKitty || !ParseKittyGraphicsReply(data) || !s.imageProbeAllowed() {
		return
	}
	s.imageProbeKitty = true
	_ = s.writeRawOut(imageCellSizeQuery())
	s.invalidateTranscriptRender()
	s.lastFrame = nil
	s.lastImageBlocks = nil
}

// enableLateKeyProtocol switches on the Kitty keyboard protocol when terminal
// support is reported after the startup capability window, so modified keys
// such as Ctrl+Enter still arrive. The modifyOtherKeys fallback enabled at
// startup is switched off in the same step: the terminal must never keep both
// protocols active, otherwise its keyboard mode is left modified after exit.
func (s *session) enableLateKeyProtocol() {
	if s.kittyKeys {
		return
	}
	if s.modifyOtherKeys {
		_ = s.writeRawOut(KeyProtocolDisable(false))
		s.modifyOtherKeys = false
	}
	s.kittyKeys = true
	_ = s.writeRawOut(KeyProtocolEnable(true))
}

// keyProtocolDisable returns the keyboard protocol reset for every protocol
// enabled during the session: the Kitty push is balanced by its pop and the
// modifyOtherKeys fallback is switched off when it was enabled, so the
// terminal never keeps the modified keyboard mode after the TUI exits.
func (s *session) keyProtocolDisable() string {
	var b strings.Builder
	if s.kittyKeys {
		b.WriteString(KeyProtocolDisable(true))
	}
	if s.modifyOtherKeys {
		b.WriteString(KeyProtocolDisable(false))
	}
	return b.String()
}

// keyProtocolEnable returns the keyboard protocol enable sequence matching the
// current protocol state (empty when no protocol was enabled).
func (s *session) keyProtocolEnable() string {
	if s.modifyOtherKeys {
		return KeyProtocolEnable(false)
	}
	if s.kittyKeys {
		return KeyProtocolEnable(true)
	}
	return ""
}

// writeTerminalTeardown resets the terminal modes the TUI enabled (keyboard
// protocols, bracketed paste, mouse reporting, cursor visibility and the
// alternate screen) so the shell receives a clean terminal.
func (s *session) writeTerminalTeardown(out *os.File, regular bool) {
	writeTerminalQuiet(out, s.keyProtocolDisable())
	writeTerminalQuiet(out, "\x1b[?2004l")
	if s.mouse && !regular {
		writeTerminalQuiet(out, "\x1b[?1006l\x1b[?1002l")
	}
	writeTerminalQuiet(out, "\x1b[?25h")
	if !regular {
		writeTerminalQuiet(out, "\x1b[?1049l")
	}
}

// panicRestore returns the last-resort hook registered with the core panic
// hook: on a background-goroutine panic it resets the terminal modes and
// restores the tty before the process aborts.
func (s *session) panicRestore(out *os.File, restore func(), regular bool) func() {
	return func() {
		s.writeTerminalTeardown(out, regular)
		if restore != nil {
			restore()
		}
	}
}

// guardPanic is deferred in background goroutines: a panic there restores the
// terminal through the core panic hook before the process aborts, because the
// event loop's deferred teardown never runs for another goroutine's panic.
func guardPanic() { core.GuardPanic() }

// suspendTerminal restores the terminal, stops the process with SIGTSTP and
// re-enters the TUI modes on resume, redrawing a fresh frame.
func (s *session) suspendTerminal() {
	if s.rawIn == nil || s.rawOut == nil {
		return
	}
	if err := s.writeRawOut(s.keyProtocolDisable()); err != nil {
		return
	}
	if s.rawMode {
		if err := s.writeRawOut("\x1b[?2004l"); err != nil {
			return
		}
		if s.mouse {
			if err := s.writeRawOut("\x1b[?1006l\x1b[?1002l"); err != nil {
				return
			}
		}
		if err := s.writeRawOut("\x1b[?25h\x1b[?1049l"); err != nil {
			return
		}
	}
	if s.restoreTerminal != nil {
		s.restoreTerminal()
	}
	suspendProcess()
	restore, err := makeRaw(s.rawIn)
	if err == nil {
		s.restoreTerminal = restore
	}
	s.rawReader = rawInputReader(s.rawIn)
	if s.rawMode {
		if err := s.writeRawOut("\x1b[?1049h\x1b[?25h\x1b[?2004h"); err != nil {
			return
		}
		if s.mouse {
			if err := s.writeRawOut("\x1b[?1002h\x1b[?1006h"); err != nil {
				return
			}
		}
	}
	if err := s.writeRawOut(s.keyProtocolEnable()); err != nil {
		return
	}
	s.lastFrame = nil
	if s.rawOut != nil {
		s.renderRaw(s.rawOut, s.editBuffer)
	}
}

// imageCellSizeReplyWait bounds the startup wait for the CSI 6;h;wt cell
// geometry reply. Supported terminals answer immediately; terminals that
// ignore CSI 16 t pay at most this delay once before the first frame.
const imageCellSizeReplyWait = 80 * time.Millisecond

// waitForImageCellSize reads terminal input until the cell geometry reply is
// parsed or timeout elapses. Any bytes before/besides the reply are pushed
// back to rawReader so late capability replies and user input are not lost.
func (s *session) waitForImageCellSize(timeout time.Duration) {
	var pending []byte
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		b, ok, err := readInputByte(s.rawReader, s.rawIn.Fd(), 10*time.Millisecond)
		if err != nil {
			break
		}
		if !ok {
			continue
		}
		pending = append(pending, b)
		idx := bytes.LastIndex(pending, []byte("\x1b[6;"))
		if idx >= 0 {
			if cell, parsed := parseCellSizeResponse(string(pending[idx:])); parsed {
				s.applyImageCellSize(cell)
				pending = pending[:idx]
				break
			}
		} else if cell, parsed := parseCellSizeResponse(string(pending)); parsed {
			s.applyImageCellSize(cell)
			pending = nil
			break
		}
		if len(pending) > 512 {
			break
		}
	}
	if len(pending) > 0 {
		s.rawReader = bufio.NewReader(io.MultiReader(bytes.NewReader(pending), s.rawReader))
	}
}

// applyImageCellSize stores the terminal cell geometry reported for the
// cell-size query and forces a redraw so inline images rescale to it.
func (s *session) applyImageCellSize(cell ImageCellSize) {
	if cell.WidthPx <= 0 || cell.HeightPx <= 0 {
		return
	}
	if s.imageCell == cell {
		return
	}
	s.imageCell = cell
	s.imageEscapes = nil
	s.invalidateTranscriptRender()
	s.lastFrame = nil
	s.lastImageBlocks = nil
}

func (s *session) writeRawOut(text string) error {
	if s.rawOut == nil {
		return nil
	}
	_, err := s.rawOut.WriteString(text)
	return err
}

// EOF: "lifecycle.go"
