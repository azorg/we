// File: "session_picker.go"

package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

var sessionSortCycle = []string{"recent", "threaded", "name", "messages", "-recent"}

func (s *session) openSessionPickerQuery(query string) string {
	if s.store == nil {
		return "error: session store not configured"
	}
	s.picker = "session"
	s.pickerSessionQuery = strings.TrimSpace(query)
	s.pickerSessionCurrent = false
	s.pickerSessionNamed = false
	s.pickerSessionSort = "recent"
	s.pickerSessionPaths = true
	s.pickerMode = ""
	s.pickerConfirmID = ""
	s.pickerRenameID = ""
	s.pickerRenameInput = nil
	s.pickerNotice = ""
	return s.refreshSessionPicker()
}

func (s *session) sessionSortKey() string {
	switch s.pickerSessionSort {
	case "threaded":
		return "created"
	case "name":
		return "name"
	case "messages":
		return "messages"
	case "-recent":
		return "-updated"
	default:
		return "updated"
	}
}

func (s *session) sessionPickerInfos() ([]sessionpkg.Info, error) {
	opts := sessionpkg.SearchOptions{
		Query:       s.pickerSessionQuery,
		CurrentOnly: s.pickerSessionCurrent,
		CurrentCwd:  s.opts.WorkDir,
		NamedOnly:   s.pickerSessionNamed,
		Sort:        s.sessionSortKey(),
	}
	return s.store.Search(context.Background(), opts)
}

func formatSessionPickerItem(in sessionpkg.Info, showPath bool) string {
	updated := in.Updated.UTC().Format("2006-01-02T15:04:05Z")
	name := ""
	if in.Name != "" {
		name = "  name=" + in.Name
	}
	path := ""
	if showPath && in.Path != "" {
		path = "  path=" + in.Path
	}
	return fmt.Sprintf("%s  %s  model=%s  messages=%d%s%s", in.ID, updated, in.Model, in.Messages, name, path)
}

func (s *session) refreshSessionPicker() string {
	infos, err := s.sessionPickerInfos()
	if err != nil {
		return "error: " + err.Error()
	}
	s.pickerItems = nil
	s.pickerRefs = nil
	s.pickerIdx = 0
	for i, in := range infos {
		s.pickerItems = append(s.pickerItems, formatSessionPickerItem(in, s.pickerSessionPaths))
		s.pickerRefs = append(s.pickerRefs, in.ID)
		if s.sess != nil && in.ID == s.sess.Header.ID {
			s.pickerIdx = i
		}
	}
	if len(infos) == 0 {
		s.pickerNotice = "no matching sessions"
	} else {
		s.pickerNotice = ""
	}
	if s.rawMode {
		return ""
	}
	var lines []string
	lines = append(lines, "sessions (use /resume <id>):")
	if len(infos) == 0 {
		lines = append(lines, "  none")
	}
	scope := "all"
	if s.pickerSessionCurrent {
		scope = "current"
	}
	lines = append(lines, fmt.Sprintf("query=%q scope=%s named=%v sort=%s", s.pickerSessionQuery, scope, s.pickerSessionNamed, s.pickerSessionSort))
	for i, in := range infos {
		mark := " "
		if i == s.pickerIdx {
			mark = "*"
		}
		lines = append(lines, fmt.Sprintf("  %s %d) %s", mark, i+1, formatSessionPickerItem(in, s.pickerSessionPaths)))
	}
	lines = append(lines, "type a number or session id (0 cancels):")
	return strings.Join(lines, "\n")
}

func (s *session) selectedSessionID() string {
	if s.pickerIdx >= 0 && s.pickerIdx < len(s.pickerRefs) {
		return s.pickerRefs[s.pickerIdx]
	}
	return ""
}

func (s *session) handleSessionPickerByte(b byte) bool {
	if s.pickerMode == "rename" {
		switch b {
		case 27:
			s.pickerMode = ""
			s.pickerRenameID = ""
			s.pickerRenameInput = nil
			s.pickerNotice = "rename cancelled"
		case 13, 10:
			id := s.pickerRenameID
			name := strings.TrimSpace(string(s.pickerRenameInput))
			s.pickerMode = ""
			s.pickerRenameID = ""
			s.pickerRenameInput = nil
			if s.store == nil || id == "" {
				s.pickerNotice = "rename: no session selected"
				break
			}
			if sess, err := s.store.Rename(context.Background(), id, name); err != nil {
				s.pickerNotice = "rename: " + err.Error()
			} else {
				if s.sess != nil && s.sess.Header.ID == id {
					s.sess.Header.Name = sess.Header.Name
				}
				s.pickerNotice = "renamed session " + id
				s.refreshSessionPicker()
			}
		case 127, 8:
			if len(s.pickerRenameInput) > 0 {
				s.pickerRenameInput = s.pickerRenameInput[:len(s.pickerRenameInput)-1]
			}
		default:
			if r, ok := decodeRawRune(s, b); ok && r >= 32 {
				s.pickerRenameInput = append(s.pickerRenameInput, r)
			} else if b >= 32 && b < 127 {
				s.pickerRenameInput = append(s.pickerRenameInput, rune(b))
			}
		}
		return true
	}
	if s.pickerMode == "confirm-delete" {
		switch b {
		case 'y', 'Y':
			id := s.pickerConfirmID
			s.pickerMode = ""
			s.pickerConfirmID = ""
			if s.store == nil || id == "" {
				s.pickerNotice = "delete: no session selected"
				break
			}
			if err := s.store.Delete(context.Background(), id); err != nil {
				s.pickerNotice = "delete: " + err.Error()
			} else {
				s.pickerNotice = "deleted session " + id
				if s.sess != nil && s.sess.Header.ID == id {
					s.sess = nil
					s.history = nil
					s.syncPromptHistory()
					s.resetMainPromptPanel()
				}
				s.refreshSessionPicker()
			}
		case 'n', 'N', 27:
			s.pickerMode = ""
			s.pickerConfirmID = ""
			s.pickerNotice = "delete cancelled"
		}
		return true
	}
	switch b {
	case 27:
		s.closePicker()
		return true
	case 13, 10:
		if len(s.pickerItems) > 0 {
			if out := s.selectPickerIndex(s.pickerIdx); out != "" {
				s.sayService(out)
			}
		}
		s.closePicker()
		return true
	case 9:
		s.pickerSessionCurrent = !s.pickerSessionCurrent
		s.refreshSessionPicker()
		return true
	case 16: // ctrl+p: show/hide paths
		s.pickerSessionPaths = !s.pickerSessionPaths
		s.refreshSessionPicker()
		return true
	case 19: // ctrl+s: cycle sort
		s.cycleSessionSort(1)
		return true
	case 14: // ctrl+n: named filter
		s.pickerSessionNamed = !s.pickerSessionNamed
		s.refreshSessionPicker()
		return true
	case 18: // ctrl+r: rename
		if id := s.selectedSessionID(); id != "" {
			s.pickerMode = "rename"
			s.pickerRenameID = id
			s.pickerRenameInput = []rune(s.currentSessionName(id))
			s.pickerNotice = "rename " + id + ": type new name, Enter save, Esc cancel"
		}
		return true
	case 4: // ctrl+d: delete with confirmation
		if id := s.selectedSessionID(); id != "" {
			s.pickerMode = "confirm-delete"
			s.pickerConfirmID = id
			s.pickerNotice = "delete session " + id + "? y/N"
		}
		return true
	case 127, 8:
		rs := []rune(s.pickerSessionQuery)
		if len(rs) > 0 {
			s.pickerSessionQuery = string(rs[:len(rs)-1])
			s.refreshSessionPicker()
		}
		return true
	case 'k':
		if s.pickerIdx > 0 {
			s.pickerIdx--
			return true
		}
	case 'j':
		if s.pickerIdx < len(s.pickerItems)-1 {
			s.pickerIdx++
			return true
		}
	default:
		if b >= 32 && b < 127 {
			s.pickerSessionQuery += string(rune(b))
			s.refreshSessionPicker()
			return true
		}
	}
	return false
}

func (s *session) currentSessionName(id string) string {
	if s.sess != nil && s.sess.Header.ID == id {
		return s.sess.Header.Name
	}
	if s.store != nil {
		if sess, err := s.store.Load(context.Background(), id); err == nil {
			return sess.Header.Name
		}
	}
	return ""
}

func (s *session) cycleSessionSort(dir int) {
	idx := 0
	for i, v := range sessionSortCycle {
		if v == s.pickerSessionSort {
			idx = i
		}
	}
	idx = (idx + dir + len(sessionSortCycle)) % len(sessionSortCycle)
	s.pickerSessionSort = sessionSortCycle[idx]
	s.refreshSessionPicker()
}

func (s *session) handleSessionPickerKey(key string) bool {
	if s.pickerMode == "rename" {
		switch key {
		case "escape":
			s.pickerMode = ""
			s.pickerRenameID = ""
			s.pickerRenameInput = nil
			s.pickerNotice = "rename cancelled"
		case "enter":
			s.handleSessionPickerByte(13)
		}
		return true
	}
	if s.pickerMode == "confirm-delete" {
		switch key {
		case "escape":
			s.pickerMode = ""
			s.pickerConfirmID = ""
			s.pickerNotice = "delete cancelled"
		case "enter":
			s.handleSessionPickerByte('y')
		}
		return true
	}
	switch key {
	case "up":
		if s.pickerIdx > 0 {
			s.pickerIdx--
		}
		return true
	case "down":
		if s.pickerIdx < len(s.pickerItems)-1 {
			s.pickerIdx++
		}
		return true
	case "pageup":
		s.pickerIdx -= 10
		if s.pickerIdx < 0 {
			s.pickerIdx = 0
		}
		return true
	case "pagedown":
		s.pickerIdx += 10
		if s.pickerIdx >= len(s.pickerItems) {
			s.pickerIdx = len(s.pickerItems) - 1
		}
		if s.pickerIdx < 0 {
			s.pickerIdx = 0
		}
		return true
	case "tab":
		s.pickerSessionCurrent = !s.pickerSessionCurrent
		s.refreshSessionPicker()
		return true
	case "backspace":
		s.handleSessionPickerByte(8)
		return true
	case "ctrl+p":
		s.handleSessionPickerByte(16)
		return true
	case "ctrl+s":
		s.cycleSessionSort(1)
		return true
	case "ctrl+n":
		s.handleSessionPickerByte(14)
		return true
	case "ctrl+r":
		s.handleSessionPickerByte(18)
		return true
	case "ctrl+d":
		s.handleSessionPickerByte(4)
		return true
	case "alt+backspace", "ctrl+backspace":
		if strings.TrimSpace(s.pickerSessionQuery) == "" {
			s.handleSessionPickerByte(4)
		} else {
			s.pickerSessionQuery = ""
			s.refreshSessionPicker()
		}
		return true
	case "enter":
		if len(s.pickerItems) > 0 {
			if out := s.selectPickerIndex(s.pickerIdx); out != "" {
				s.sayService(out)
			}
		}
		s.closePicker()
		return true
	case "escape":
		s.closePicker()
		return true
	}
	return false
}

func (s *session) sessionPickerPanelLines(cols, rows int) []string {
	label := "session> "
	// Panel rows are editor input: they must fit the editor wrap width
	// (REQ-TUI-015) so no row is split into a wrapped orphan.
	wrap := pickerPanelWrap(cols)
	if len(s.pickerItems) == 0 {
		lines := []string{truncateWithEllipsis(label+fmt.Sprintf("query=%q no matches", s.pickerSessionQuery), wrap)}
		if s.pickerNotice != "" && len(lines) < len(lines)+1 {
			lines = append(lines, truncateWithEllipsis(s.pickerNotice, wrap))
		}
		return lines
	}
	idx := s.pickerIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s.pickerItems) {
		idx = len(s.pickerItems) - 1
	}
	scope := "all"
	if s.pickerSessionCurrent {
		scope = "current"
	}
	status := fmt.Sprintf("%s%d/%d %s query=%q scope=%s named=%v sort=%s", label, idx+1, len(s.pickerItems), s.pickerItems[idx], s.pickerSessionQuery, scope, s.pickerSessionNamed, s.pickerSessionSort)
	header := truncateWithEllipsis(status, wrap)
	maxHeight := rows / maxPopupHeightDivisor
	if maxHeight < minPopupHeight {
		maxHeight = minPopupHeight
	}
	itemRows := maxHeight - 1
	if s.pickerNotice != "" {
		itemRows--
	}
	if itemRows < 1 {
		itemRows = 1
	}
	start := 0
	if idx >= itemRows {
		start = idx - itemRows + 1
	}
	end := start + itemRows
	if end > len(s.pickerItems) {
		end = len(s.pickerItems)
	}
	lines := []string{header}
	if s.pickerNotice != "" {
		lines = append(lines, truncateWithEllipsis(s.pickerNotice, wrap))
	}
	for i := start; i < end; i++ {
		mark := "  "
		if i == idx {
			mark = "→ "
		}
		lines = append(lines, mark+truncateWithEllipsis(s.pickerItems[i], pickerPanelItemWidth(wrap)))
	}
	return lines
}

// sessionMessageText returns message text preview used in tree labels.
func sessionMessageText(m llm.Message) string { return messageTreePreview(m) }

// EOF: "session_picker.go"
