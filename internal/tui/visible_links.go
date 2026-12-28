// File: "visible_links.go"

package tui

import (
	"net/url"
	"strings"

	"github.com/azorg/we/pkg/textwidth"
)

type transcriptLink struct {
	url              string
	row, first, last int
	image            bool
}

// terminalHyperlinks reports whether OSC 8 can replace the visible URL.
func (s *session) terminalHyperlinks() bool {
	if !s.colors || !s.rawMode {
		return false
	}
	switch s.cfg.Terminal.Hyperlinks {
	case "true":
		return true
	case "", "auto":
		return supportsTerminalHyperlinks(imageEnv)
	default:
		return false
	}
}

func supportsTerminalHyperlinks(env ImageEnv) bool {
	// Outer-terminal hints can leak through a multiplexer without OSC 8 forwarding.
	if imagesEnvBlocked(env) || env.lookup("STY") != "" || strings.EqualFold(env.lookup("TERMINAL_EMULATOR"), "JetBrains-JediTerm") {
		return false
	}
	switch strings.ToLower(env.lookup("TERM_PROGRAM")) {
	case "alacritty", "ghostty", "iterm.app", "kitty", "vscode", "warpterminal", "wezterm", "zed":
		return true
	}
	switch strings.ToLower(env.lookup("TERM")) {
	case "alacritty", "alacritty-direct", "xterm-ghostty", "xterm-kitty":
		return true
	}
	return env.lookup("ALACRITTY_WINDOW_ID") != "" || env.lookup("GHOSTTY_RESOURCES_DIR") != "" ||
		env.lookup("ITERM_SESSION_ID") != "" || env.lookup("KITTY_WINDOW_ID") != "" ||
		env.lookup("WARP_SESSION_ID") != "" || env.lookup("WEZTERM_PANE") != "" || env.lookup("WT_SESSION") != ""
}

func transcriptHTTPLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https")
}

func scanTranscriptLinks(line string, row int, dst []transcriptLink) []transcriptLink {
	col := 1
	var current transcriptLink
	finish := func() {
		if current.url != "" && current.first < col {
			current.last = col
			dst = append(dst, current)
		}
	}
	for len(line) > 0 {
		if n := textwidth.EscapeLen(line, 0); n > 0 {
			if target, ok := osc8Target(line[:n]); ok {
				finish()
				current = transcriptLink{}
				if transcriptHTTPLink(target) {
					current = transcriptLink{url: target, row: row, first: col}
				}
			}
			line = line[n:]
			continue
		}
		n, w := textwidth.Next(line)
		col += w
		line = line[n:]
	}
	finish()
	return dst
}

func osc8Target(seq string) (string, bool) {
	params, ok := strings.CutPrefix(seq, "\x1b]8;")
	if !ok {
		return "", false
	}
	_, target, ok := strings.Cut(params, ";")
	return strings.TrimSuffix(strings.TrimSuffix(target, "\x07"), "\x1b\\"), ok
}

func stripLinkMetadata(line string) string {
	if !strings.Contains(line, "\x1b]8;") {
		return line
	}
	var out strings.Builder
	for i := 0; i < len(line); {
		if n := textwidth.EscapeLen(line, i); n > 0 {
			if _, ok := osc8Target(line[i : i+n]); !ok {
				out.WriteString(line[i : i+n])
			}
			i += n
			continue
		}
		out.WriteByte(line[i])
		i++
	}
	return out.String()
}

func (s *session) linkActionsAllowed() bool {
	return s.rawMode && !s.regularMode && s.observing == "" && s.handbookPager == nil &&
		(!s.editorModalOpen() || s.picker == "copy-link" || s.picker == "load-image")
}

func (s *session) collectVisibleLinks(rows []string, views []viewRow, visible int, overlays []OverlaySpec) {
	if !s.linkActionsAllowed() {
		return
	}
	for _, overlay := range overlays {
		if overlay.Visible {
			return
		}
	}
	for i, line := range rows[:min(len(rows), visible)] {
		row := i + 1
		if row == s.jumpRow || isTerminalImageRow(line) {
			continue
		}
		if i < len(views) && views[i].remoteImageURL != "" {
			if width := textwidth.Width(strings.TrimRight(textwidth.StripANSI(line), " │┃")); width > 1 {
				s.visibleLinks = append(s.visibleLinks, transcriptLink{url: views[i].remoteImageURL, row: row, first: 2, last: width + 1, image: true})
			}
			continue
		}
		s.visibleLinks = scanTranscriptLinks(line, row, s.visibleLinks)
	}
}

func (s *session) visibleLinksHint() string {
	for _, link := range s.visibleLinks {
		if !link.image {
			return s.tr("link.copy")
		}
	}
	return ""
}

func (s *session) refreshVisibleLinks() {
	s.visibleLinks = s.visibleLinks[:0]
	if !s.linkActionsAllowed() || s.renderedHasOverlay || len(s.renderedAll) == 0 || s.renderedVisible <= 0 {
		return
	}
	start := s.renderedStart
	end := start + s.renderedVisible
	if end > len(s.renderedAll) {
		end = len(s.renderedAll)
	}
	for i := start; i < end; i++ {
		row := i - start + 1
		if row == s.jumpRow {
			continue
		}
		line := s.renderedAll[i]
		if i-start < len(s.renderedViews) && s.renderedViews[i-start].remoteImageURL != "" {
			width := textwidth.Width(strings.TrimRight(textwidth.StripANSI(line), " │┃"))
			if width > 1 {
				s.visibleLinks = append(s.visibleLinks, transcriptLink{url: s.renderedViews[i-start].remoteImageURL, row: row, first: 2, last: width + 1, image: true})
			}
			continue
		}
		s.visibleLinks = scanTranscriptLinks(line, row, s.visibleLinks)
	}
}

func (s *session) useVisibleLink(target string, image bool) {
	if !s.linkActionsAllowed() {
		return
	}
	s.refreshVisibleLinks()
	for _, link := range s.visibleLinks {
		if link.image == image && link.url == target {
			if image {
				s.startRemoteImage(target)
			} else {
				s.copyToClipboard(target)
			}
			return
		}
	}
}

func (s *session) clickVisibleLink(x, y int) bool {
	if s.picker != "" || !s.linkActionsAllowed() {
		return false
	}
	s.refreshVisibleLinks()
	for _, link := range s.visibleLinks {
		if link.row == y && x >= link.first && x < link.last {
			s.useVisibleLink(link.url, link.image)
			return true
		}
	}
	return false
}

func (s *session) pickVisibleLink(image bool) {
	if !s.linkActionsAllowed() || s.picker != "" {
		return
	}
	s.refreshVisibleLinks()
	var items []string
	seen := make(map[string]bool)
	for _, link := range s.visibleLinks {
		if link.image == image && !seen[link.url] {
			items = append(items, link.url)
			seen[link.url] = true
		}
	}
	switch len(items) {
	case 0:
	case 1:
		s.useVisibleLink(items[0], image)
	default:
		s.picker = "copy-link"
		if image {
			s.picker = "load-image"
		}
		s.pickerItems, s.pickerIdx = items, 0
	}
}

// EOF: "visible_links.go"
