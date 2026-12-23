// File: "tree_picker.go"

package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	sessionpkg "github.com/azorg/we/internal/session"
)

var treeFilterCycle = []string{"default", "noTools", "userOnly", "labeledOnly", "tools", "all"}

func (s *session) effectiveTreeFilter(req string) string {
	f := strings.ToLower(strings.TrimSpace(req))
	if f == "" {
		if s.treeFilterMode != "" {
			return strings.ToLower(s.treeFilterMode)
		}
		return "default"
	}
	if f == "cycle" {
		cur := strings.ToLower(s.treeFilterMode)
		idx := 0
		for i, v := range treeFilterCycle {
			if strings.ToLower(v) == cur || (cur == "notools" && v == "noTools") || (cur == "user" && v == "userOnly") || (cur == "useronly" && v == "userOnly") || (cur == "labeledonly" && v == "labeledOnly") {
				idx = i
				break
			}
		}
		return treeFilterCycle[(idx+1)%len(treeFilterCycle)]
	}
	return f
}

func (s *session) treeLabel(index int) (string, string) {
	label := ""
	at := ""
	if s.sess != nil {
		if l, ok := s.sess.Labels()[index]; ok {
			label = l.Label
			at = l.Time
		}
	}
	if s.treeLabels != nil {
		if v := s.treeLabels[index]; v != "" {
			label = v
		}
	}
	if s.treeLabelTimes != nil {
		if v := s.treeLabelTimes[index]; v != "" {
			at = v
		}
	}
	return label, at
}

func (s *session) toggleTreeLabel(index int) {
	if index <= 0 {
		return
	}
	if s.treeLabels == nil {
		s.treeLabels = map[int]string{}
	}
	if s.treeLabelTimes == nil {
		s.treeLabelTimes = map[int]string{}
	}
	current, _ := s.treeLabel(index)
	label := "★"
	if current != "" {
		label = ""
	}
	if label == "" {
		delete(s.treeLabels, index)
		delete(s.treeLabelTimes, index)
	} else {
		s.treeLabels[index] = label
		s.treeLabelTimes[index] = timeNowRFC3339()
	}
	if s.sess != nil {
		_ = s.sess.SetLabel(index, label)
		if s.store != nil {
			s.applyPendingSessionID()
			_ = s.store.Save(context.Background(), s.sess)
		}
	}
}

func timeNowRFC3339() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05Z")
}

func (s *session) treePickerPanelLines(cols, rows int) []string {
	label := "tree> "
	// Panel rows are editor input: they must fit the editor wrap width
	// (REQ-TUI-015) so no row is split into a wrapped orphan.
	wrap := pickerPanelWrap(cols)
	if len(s.pickerItems) == 0 {
		return []string{truncateWithEllipsis(label+"no matching messages", wrap)}
	}
	idx := s.pickerIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s.pickerItems) {
		idx = len(s.pickerItems) - 1
	}
	filter := s.treeFilterMode
	if filter == "" {
		filter = "default"
	}
	header := fmt.Sprintf("%s%d/%d filter=%s folded=%v time=%v query=%q", label, idx+1, len(s.pickerItems), filter, s.treeFold, s.treeShowTime, s.treeQuery)
	lines := []string{truncateWithEllipsis(header, wrap)}
	maxHeight := rows / maxPopupHeightDivisor
	if maxHeight < minPopupHeight {
		maxHeight = minPopupHeight
	}
	itemRows := maxHeight - 1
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
	for i := start; i < end; i++ {
		mark := "  "
		if i == idx {
			mark = "→ "
		}
		lines = append(lines, mark+truncateWithEllipsis(s.pickerItems[i], pickerPanelItemWidth(wrap)))
	}
	return lines
}

func (s *session) treePickerSelectedIndex() int {
	if s.pickerIdx >= 0 && s.pickerIdx < len(s.pickerTree) {
		return s.pickerTree[s.pickerIdx]
	}
	return 0
}

func (s *session) refreshTreePicker() {
	if s.picker != "tree" {
		return
	}
	if s.treeFilterMode == "" {
		s.treeFilterMode = "default"
	}
	indices, entries, err := s.treeEntriesFiltered(s.treeFilterMode)
	if err != nil {
		s.pickerItems = []string{"error: " + err.Error()}
		s.pickerTree = nil
		s.pickerIdx = 0
		return
	}
	prevIdx := s.pickerIdx
	s.pickerItems = entries
	s.pickerTree = indices
	if len(entries) == 0 {
		s.pickerIdx = 0
		return
	}
	if prevIdx >= len(entries) {
		s.pickerIdx = len(entries) - 1
	}
	if s.pickerIdx < 0 {
		s.pickerIdx = 0
	}
}

func (s *session) handleTreePickerByte(b byte) bool {
	if s.picker != "tree" {
		return false
	}
	switch b {
	case 27, 13, 10:
		return false
	case 4: // ctrl+d default
		s.treeFilterMode = "default"
		s.refreshTreePicker()
		return true
	case 20: // ctrl+t noTools
		s.treeFilterMode = "noTools"
		s.refreshTreePicker()
		return true
	case 21: // ctrl+u userOnly
		s.treeFilterMode = "userOnly"
		s.refreshTreePicker()
		return true
	case 12: // ctrl+l labeledOnly
		s.treeFilterMode = "labeledOnly"
		s.refreshTreePicker()
		return true
	case 1: // ctrl+a all
		s.treeFilterMode = "all"
		s.refreshTreePicker()
		return true
	case 15: // ctrl+o cycle
		s.treeFilterMode = s.effectiveTreeFilter("cycle")
		s.refreshTreePicker()
		return true
	case 'L':
		s.toggleTreeLabel(s.treePickerSelectedIndex())
		s.refreshTreePicker()
		return true
	case 'T':
		s.treeShowTime = !s.treeShowTime
		s.refreshTreePicker()
		return true
	case 'k':
		if s.pickerIdx > 0 {
			s.pickerIdx--
		}
		return true
	case 'j':
		if s.pickerIdx < len(s.pickerItems)-1 {
			s.pickerIdx++
		}
		return true
	case 127, 8:
		rs := []rune(s.treeQuery)
		if len(rs) > 0 {
			s.treeQuery = string(rs[:len(rs)-1])
			s.refreshTreePicker()
		}
		return true
	default:
		if b >= 32 && b < 127 {
			s.treeQuery += string(rune(b))
			s.refreshTreePicker()
			return true
		}
	}
	return false
}

func (s *session) handleTreePickerKey(key string) bool {
	if s.picker != "tree" {
		return false
	}
	switch key {
	case "ctrl+left", "alt+left":
		s.treeFold = true
		s.refreshTreePicker()
		return true
	case "ctrl+right", "alt+right":
		s.treeFold = false
		s.refreshTreePicker()
		return true
	case "ctrl+shift+o":
		s.treeFilterMode = s.effectiveTreeFilter("cycle")
		s.refreshTreePicker()
		return true
	case "shift+l", "ctrl+l":
		s.toggleTreeLabel(s.treePickerSelectedIndex())
		s.refreshTreePicker()
		return true
	case "shift+t":
		s.treeShowTime = !s.treeShowTime
		s.refreshTreePicker()
		return true
	case "ctrl+d":
		s.treeFilterMode = "default"
		s.refreshTreePicker()
		return true
	case "ctrl+t":
		s.treeFilterMode = "noTools"
		s.refreshTreePicker()
		return true
	case "ctrl+u":
		s.treeFilterMode = "userOnly"
		s.refreshTreePicker()
		return true
	case "ctrl+a":
		s.treeFilterMode = "all"
		s.refreshTreePicker()
		return true
	case "ctrl+o":
		s.treeFilterMode = s.effectiveTreeFilter("cycle")
		s.refreshTreePicker()
		return true
	case "backspace":
		s.handleTreePickerByte(8)
		return true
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
	}
	return false
}

func (s *session) treeEntriesFiltered(filter string) ([]int, []string, error) {
	f := strings.ToLower(strings.TrimSpace(filter))
	switch f {
	case "", "default", "all", "user", "useronly", "assistant", "notools", "tools", "labeledonly":
	default:
		return nil, nil, fmt.Errorf("unknown tree filter %q (default|all|user|assistant|noTools|labeledOnly|tools|cycle)", filter)
	}
	query := strings.ToLower(strings.TrimSpace(s.treeQuery))
	var indices []int
	var entries []string
	for i, m := range s.history {
		idx := i + 1
		hasTools := messageHasToolBlock(m)
		label, at := s.treeLabel(idx)
		include := true
		switch f {
		case "user", "useronly":
			include = m.Role == "user" && !hasTools
		case "assistant":
			include = m.Role == "assistant"
		case "notools":
			include = !hasTools
		case "tools":
			include = hasTools
		case "labeledonly":
			include = label != ""
		}
		if include && s.treeFold && hasTools {
			include = false
		}
		preview := s.unmaskForDisplay(messageTreePreview(m))
		if include && query != "" {
			hay := strings.ToLower(fmt.Sprintf("%d %s %s", idx, m.Role, preview))
			include = strings.Contains(hay, query)
		}
		if !include {
			continue
		}
		indices = append(indices, idx)
		line := fmt.Sprintf("%d %-9s %s", idx, m.Role, preview)
		if label != "" {
			line += " [" + label + "]"
			if s.treeShowTime && at != "" {
				line += " @" + at
			}
		}
		entries = append(entries, line)
	}
	return indices, entries, nil
}

// treeLabelData exposes labels for tests and tree rendering.
func (s *session) treeLabelData() map[int]sessionpkg.Label {
	out := map[int]sessionpkg.Label{}
	if s.sess == nil {
		return out
	}
	return s.sess.Labels()
}

// EOF: "tree_picker.go"
