// File: "lifecycle.go"

package tui

import (
	"bufio"
	"strings"
	"time"
)

// queryTerminalCapabilities sends the combined Kitty/palette query and waits
// briefly for replies; late responses are applied by handleRawEscape.
func (s *session) queryTerminalCapabilities() {
	if s.rawIn == nil || s.rawOut == nil || s.rawReader == nil {
		return
	}
	if err := s.writeRawOut(TerminalCapabilitiesQuery()); err != nil {
		return
	}
	deadline := time.Now().Add(80 * time.Millisecond)
	var buf strings.Builder
	for time.Now().Before(deadline) {
		b, ok, err := readInputByte(s.rawReader, s.rawIn.Fd(), 20*time.Millisecond)
		if err != nil || !ok {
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
	pal, kitty := ParseTerminalCapabilities(buf.String())
	s.kittyKeys = kitty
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

// enableLateKeyProtocol switches on the Kitty keyboard protocol when terminal
// support is reported after the startup capability window, so modified keys
// such as Ctrl+Enter still arrive.
func (s *session) enableLateKeyProtocol() {
	if s.kittyKeys {
		return
	}
	s.kittyKeys = true
	_ = s.writeRawOut(KeyProtocolEnable(true))
}

// suspendTerminal restores the terminal, stops the process with SIGTSTP and
// re-enters the TUI modes on resume, redrawing a fresh frame.
func (s *session) suspendTerminal() {
	if s.rawIn == nil || s.rawOut == nil {
		return
	}
	if err := s.writeRawOut(KeyProtocolDisable(s.kittyKeys)); err != nil {
		return
	}
	if s.rawMode {
		if err := s.writeRawOut("\x1b[?2004l"); err != nil {
			return
		}
		if s.mouse {
			if err := s.writeRawOut("\x1b[?1006l\x1b[?1000l"); err != nil {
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
	s.rawReader = bufio.NewReader(s.rawIn)
	if s.rawMode {
		if err := s.writeRawOut("\x1b[?1049h\x1b[?25h\x1b[?2004h"); err != nil {
			return
		}
		if s.mouse {
			if err := s.writeRawOut("\x1b[?1000h\x1b[?1006h"); err != nil {
				return
			}
		}
	}
	if err := s.writeRawOut(KeyProtocolEnable(s.kittyKeys)); err != nil {
		return
	}
	s.lastFrame = nil
	if s.rawOut != nil {
		s.renderRaw(s.rawOut, s.editBuffer)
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
}

func (s *session) writeRawOut(text string) error {
	if s.rawOut == nil {
		return nil
	}
	_, err := s.rawOut.WriteString(text)
	return err
}

// EOF: "lifecycle.go"
