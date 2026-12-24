// File: "handbook.go"

package tui

import (
	"fmt"
	"strings"

	"github.com/azorg/we/internal/handbook"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/textwidth"
)

// handbookPager is the modal read-only less-style pager state shown in the
// transcript area for /handbook (REQ-TUI-046, ADR-0072).
type handbookPager struct {
	// topic is the opened topic/document identifier.
	topic string

	// title is the pager header title.
	title string

	// lang is the resolved handbook language (ru or en).
	lang string

	// content is the markdown source being shown.
	content string

	// width is the wrap width of the cached rendered lines.
	width int

	// lines are rendered markdown lines with the transcript left margin.
	lines []string

	// plain are ANSI-stripped lines used for search matching.
	plain []string

	// offset is the index of the first visible line.
	offset int

	// visible is the number of visible transcript rows from the last render.
	visible int

	// query is the active case-insensitive search pattern.
	query string

	// input is the search prompt being edited.
	input string

	// searching reports whether the less-style search prompt is open.
	searching bool

	// reverse reports whether the last search was a reverse (?) search.
	reverse bool

	// matches are line indexes matching query.
	matches []int

	// matchIdx is the selected match index in matches.
	matchIdx int

	// message is a transient status message (for example no match).
	message string

	// jumpFirst makes the first render jump to the first match.
	jumpFirst bool

	// savedScroll and savedFollow restore the transcript scroll on close.
	savedScroll int
	savedFollow bool
}

// handbookLang resolves the handbook language from the session language and
// configuration.
func (s *session) handbookLang() string {
	if l := handbook.NormalizeLang(string(s.lang)); l != "" {
		return l
	}
	return handbook.ResolveLang(s.cfg.UI.Lang)
}

// completeHandbookArg completes topic and document identifiers for the first
// argument of /handbook.
func (s *session) completeHandbookArg(prior []string, prefix string) []completionItem {
	if len(prior) > 0 {
		return nil
	}
	lang := s.handbookLang()
	low := strings.ToLower(strings.TrimSpace(prefix))
	var out []completionItem
	for _, e := range handbook.List(lang) {
		if low != "" && !strings.HasPrefix(strings.ToLower(e.ID), low) && !strings.HasPrefix(strings.ToLower(e.Title), low) {
			continue
		}
		out = append(out, completionItem{Value: e.ID, Label: e.ID, Desc: e.Title})
	}
	return out
}

// handleHandbookCommand handles the /handbook slash command in raw and line
// modes.
func (s *session) handleHandbookCommand(args []string) string {
	lang := s.handbookLang()
	if !s.rawMode {
		return s.handbookText(args, lang)
	}
	if msg := s.openHandbookPager(args, lang); msg != "" {
		return msg
	}
	return ""
}

// handbookText renders /handbook output for non-raw (line) mode.
func (s *session) handbookText(args []string, lang string) string {
	if len(args) == 0 {
		return handbook.ListMarkdown(lang)
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "search":
		q := strings.Join(rest, " ")
		if strings.TrimSpace(q) == "" {
			return "usage: /handbook search <query>"
		}
		return handbook.SearchMarkdown(lang, q, 10)
	case "full", "all", "export":
		return "handbook " + sub + " is available in the CLI: we handbook " + sub
	case "man":
		content, ok := handbook.ManContent(lang, strings.Join(rest, " "))
		if !ok {
			return "error: handbook: unknown man page"
		}
		return content
	case "manual", "extensions", "extension-user-guide", "faq", "features", "readme", "roadmap":
		content, ok := handbook.Show(lang, sub)
		if !ok {
			return "error: handbook: document unavailable: " + sub
		}
		if len(rest) > 0 {
			filtered := handbook.Section(content, strings.Join(rest, " "))
			if filtered == "" {
				return "error: handbook: section not found: " + strings.Join(rest, " ")
			}
			content = filtered
		}
		return content
	default:
		content, ok := handbook.Show(lang, args[0])
		if !ok {
			return "error: handbook: unknown topic " + args[0] + " (use /handbook for the list)"
		}
		return content
	}
}

// openHandbookPager opens the modal pager for the /handbook arguments.
func (s *session) openHandbookPager(args []string, lang string) string {
	content := ""
	title := "we handbook"
	topic := "list"
	initQuery := ""
	if len(args) == 0 {
		content = handbook.ListMarkdown(lang)
	} else {
		sub := strings.ToLower(args[0])
		rest := args[1:]
		switch sub {
		case "full", "all", "export":
			return "/handbook " + sub + " is available in the CLI: we handbook " + sub
		case "search":
			q := strings.Join(rest, " ")
			if strings.TrimSpace(q) == "" {
				return "usage: /handbook search <query>"
			}
			content = handbook.SearchMarkdown(lang, q, 10)
			title = "handbook search: " + q
			topic = "search"
			initQuery = q
		case "man":
			page := strings.Join(rest, " ")
			c, ok := handbook.ManContent(lang, page)
			if !ok {
				return "error: handbook: unknown man page " + page
			}
			content = c
			topic = "man"
			title = "we(1) man"
			if page != "" {
				title = "man " + page
			}
		case "manual", "extensions", "extension-user-guide", "faq", "features", "readme", "roadmap":
			c, ok := handbook.Show(lang, sub)
			if !ok {
				return "error: handbook: document unavailable: " + sub
			}
			if len(rest) > 0 {
				filtered := handbook.Section(c, strings.Join(rest, " "))
				if filtered == "" {
					return "error: handbook: section not found: " + strings.Join(rest, " ")
				}
				c = filtered
				title = sub + ": " + strings.Join(rest, " ")
			} else {
				title = sub
			}
			content = c
			topic = sub
		default:
			c, ok := handbook.Show(lang, args[0])
			if !ok {
				return "error: handbook: unknown topic " + args[0] + " (use /handbook for the list)"
			}
			content = c
			topic = args[0]
			title = args[0]
			for _, e := range handbook.List(lang) {
				if e.ID == args[0] {
					title = e.Title
					break
				}
			}
		}
	}
	p := s.handbookPager
	if p == nil {
		p = &handbookPager{savedScroll: s.scroll, savedFollow: s.followPaused}
	}
	p.topic = topic
	p.title = title
	p.lang = lang
	p.content = content
	p.width = 0
	p.lines = nil
	p.plain = nil
	p.offset = 0
	p.query = ""
	p.input = ""
	p.searching = false
	p.reverse = false
	p.matches = nil
	p.matchIdx = 0
	p.message = ""
	p.jumpFirst = false
	if initQuery != "" {
		p.query = strings.ToLower(initQuery)
		p.jumpFirst = true
	}
	s.handbookPager = p
	s.searchOpen = false
	return ""
}

// closeHandbookPager closes the pager and restores transcript scrolling.
func (s *session) closeHandbookPager() {
	p := s.handbookPager
	if p == nil {
		return
	}
	s.scroll = p.savedScroll
	s.followPaused = p.savedFollow
	s.handbookPager = nil
}

// ensureHandbookLines wraps and renders pager content for the given width
// and recomputes search matches.
func (s *session) ensureHandbookLines(width int) {
	p := s.handbookPager
	if p == nil {
		return
	}
	if width < 4 {
		width = 4
	}
	if p.width == width && p.lines != nil {
		return
	}
	p.width = width
	rendered := s.renderMarkdownLinesWidth(p.content, "", width-1)
	p.lines = make([]string, 0, len(rendered))
	p.plain = make([]string, 0, len(rendered))
	for _, line := range rendered {
		plain := strings.TrimSpace(textwidth.StripANSI(line))
		p.plain = append(p.plain, plain)
		if line == "" {
			p.lines = append(p.lines, "")
		} else {
			p.lines = append(p.lines, " "+line)
		}
	}
	p.recomputeMatches()
	if p.jumpFirst {
		p.jumpFirst = false
		if len(p.matches) > 0 {
			p.matchIdx = 0
			p.offset = p.matches[0]
		}
	}
	s.clampHandbookOffset()
}

// recomputeMatches rebuilds search match line indexes for query.
func (p *handbookPager) recomputeMatches() {
	p.matches = nil
	q := strings.ToLower(strings.TrimSpace(p.query))
	if q == "" {
		p.matchIdx = 0
		return
	}
	for i, line := range p.plain {
		if strings.Contains(strings.ToLower(line), q) {
			p.matches = append(p.matches, i)
		}
	}
	if p.matchIdx >= len(p.matches) {
		p.matchIdx = len(p.matches) - 1
	}
	if p.matchIdx < 0 {
		p.matchIdx = 0
	}
}

// clampHandbookOffset keeps the pager offset within the rendered lines.
func (s *session) clampHandbookOffset() {
	p := s.handbookPager
	if p == nil {
		return
	}
	maxOff := len(p.lines) - p.visible
	if maxOff < 0 {
		maxOff = 0
	}
	if p.offset > maxOff {
		p.offset = maxOff
	}
	if p.offset < 0 {
		p.offset = 0
	}
}

// scrollHandbook adjusts the pager offset by delta clamped to the content.
func (s *session) scrollHandbook(delta int) {
	p := s.handbookPager
	if p == nil {
		return
	}
	p.offset += delta
	s.clampHandbookOffset()
}

// findHandbookMatch jumps to the next (forward) or previous match and wraps.
func (s *session) findHandbookMatch(forward bool) {
	p := s.handbookPager
	if p == nil {
		return
	}
	if len(p.matches) == 0 {
		p.message = "Pattern not found"
		return
	}
	p.message = ""
	if forward {
		for i, line := range p.matches {
			if line >= p.offset+p.visible || line > p.offset {
				if line > p.offset {
					p.matchIdx = i
					p.offset = line
					s.clampHandbookOffset()
					return
				}
			}
		}
		p.matchIdx = 0
		p.offset = p.matches[0]
		s.clampHandbookOffset()
		return
	}
	idx := len(p.matches) - 1
	for i := len(p.matches) - 1; i >= 0; i-- {
		if p.matches[i] < p.offset {
			idx = i
			break
		}
	}
	p.matchIdx = idx
	p.offset = p.matches[idx]
	s.clampHandbookOffset()
}

// commitHandbookSearch applies the search prompt input and jumps to the
// first match in the search direction.
func (s *session) commitHandbookSearch() {
	p := s.handbookPager
	if p == nil {
		return
	}
	input := strings.TrimSpace(p.input)
	p.searching = false
	p.input = ""
	if input != "" {
		p.query = strings.ToLower(input)
	}
	if p.query == "" {
		return
	}
	p.recomputeMatches()
	if len(p.matches) == 0 {
		p.message = "Pattern not found"
		return
	}
	p.message = ""
	if p.reverse {
		idx := len(p.matches) - 1
		for i := len(p.matches) - 1; i >= 0; i-- {
			if p.matches[i] <= p.offset {
				idx = i
				break
			}
		}
		p.matchIdx = idx
	} else {
		idx := 0
		for i, line := range p.matches {
			if line >= p.offset {
				idx = i
				break
			}
		}
		p.matchIdx = idx
	}
	p.offset = p.matches[p.matchIdx]
	s.clampHandbookOffset()
}

// handleHandbookRawByte handles one raw byte while the pager is modal.
func (s *session) handleHandbookRawByte(b byte) {
	p := s.handbookPager
	if p == nil {
		return
	}
	if p.searching {
		switch b {
		case 3:
			p.searching = false
			p.input = ""
		case 127, 8:
			rs := []rune(p.input)
			if len(rs) > 0 {
				p.input = string(rs[:len(rs)-1])
			}
		case 13, 10:
			s.commitHandbookSearch()
		default:
			if b >= 32 && b < 127 {
				p.input += string(b)
			} else if b >= 0xC0 {
				if r, ok := decodeRawRune(s, b); ok {
					p.input += string(r)
				}
			}
		}
		return
	}
	switch b {
	case 3, 'q':
		s.closeHandbookPager()
	case '/':
		p.searching = true
		p.input = ""
		p.reverse = false
		p.message = ""
	case '?':
		p.searching = true
		p.input = ""
		p.reverse = true
		p.message = ""
	case 'n':
		s.findHandbookMatch(!p.reverse)
	case 'N':
		s.findHandbookMatch(p.reverse)
	case 'j':
		s.scrollHandbook(1)
	case 'k':
		s.scrollHandbook(-1)
	case 'f', ' ':
		s.scrollHandbook(maxInt(1, p.visible-1))
	case 'b':
		s.scrollHandbook(-maxInt(1, p.visible-1))
	case 'd':
		s.scrollHandbook(maxInt(1, p.visible/2))
	case 'u':
		s.scrollHandbook(-maxInt(1, p.visible/2))
	case 'g':
		p.offset = 0
	case 'G':
		p.offset = len(p.lines)
		s.clampHandbookOffset()
	}
}

// maxInt returns the larger of a and b.
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// handleHandbookKey handles named keys while the pager is modal.
func (s *session) handleHandbookKey(key string) {
	p := s.handbookPager
	if p == nil {
		return
	}
	switch key {
	case "escape", "esc":
		if p.searching {
			p.searching = false
			p.input = ""
			p.message = ""
		} else {
			s.closeHandbookPager()
		}
	case "enter":
		if p.searching {
			s.commitHandbookSearch()
		}
	case "backspace":
		if p.searching {
			rs := []rune(p.input)
			if len(rs) > 0 {
				p.input = string(rs[:len(rs)-1])
			}
		}
	case "up":
		s.scrollHandbook(-1)
	case "down":
		s.scrollHandbook(1)
	case "pageup":
		s.scrollHandbook(-maxInt(1, p.visible-1))
	case "pagedown":
		s.scrollHandbook(maxInt(1, p.visible-1))
	case "home":
		p.offset = 0
	case "end":
		p.offset = len(p.lines)
		s.clampHandbookOffset()
	case "ctrl+c":
		s.closeHandbookPager()
	}
}

// handbookStatusLine renders the pager status bar (less-style).
func (s *session) handbookStatusLine(cols int) string {
	p := s.handbookPager
	if p == nil {
		return ""
	}
	pos := 0
	if len(p.lines) > 0 {
		pos = p.offset + 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "handbook: %s  %d/%d", p.title, pos, len(p.lines))
	if p.searching {
		marker := "/"
		if p.reverse {
			marker = "?"
		}
		fmt.Fprintf(&b, "  %s%s_", marker, p.input)
	} else {
		if p.query != "" {
			cur := 0
			if len(p.matches) > 0 {
				cur = p.matchIdx + 1
			}
			fmt.Fprintf(&b, "  /%s (%d/%d)", p.query, cur, len(p.matches))
		}
		if p.message != "" {
			fmt.Fprintf(&b, "  [%s]", p.message)
		}
		b.WriteString("  /search  n/N next/prev  j/k Space/b  g/G  q close")
	}
	line := b.String()
	if cols > 0 && markdown.VisibleWidth(line) > cols {
		line = markdown.Truncate(line, cols)
	}
	return line
}

// handbookPagerBuild returns rendered pager lines, groups and view rows for
// the transcript area.
func (s *session) handbookPagerBuild(width int) ([]string, []string, []viewRow) {
	p := s.handbookPager
	if p == nil {
		return nil, nil, nil
	}
	s.ensureHandbookLines(width)
	lines := make([]string, len(p.lines))
	views := make([]viewRow, len(p.lines))
	curLine := -1
	if len(p.matches) > 0 && p.matchIdx >= 0 && p.matchIdx < len(p.matches) {
		curLine = p.matches[p.matchIdx]
	}
	matchSet := map[int]bool{}
	for _, m := range p.matches {
		matchSet[m] = true
	}
	q := strings.TrimSpace(p.query)
	for i, line := range p.lines {
		if q != "" && matchSet[i] {
			if i == curLine {
				line = Paint(line, s.theme.Prompt, s.colors)
			} else {
				line = Paint(line, s.theme.Warning, s.colors)
			}
		}
		lines[i] = line
		views[i] = viewRow{text: p.plain[i], role: rolePlain}
		if views[i].text == "" {
			views[i].text = " "
		}
	}
	return lines, nil, views
}

// EOF: "handbook.go"
