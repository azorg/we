// File: "model_menu.go"

package tui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/azorg/we/pkg/menu"
)

// modelMenuState holds the active /model selection session backed by the
// shared pkg/menu Session in selection mode.
type modelMenuState struct {
	source   *modelMenuSource
	sess     *menu.Session
	input    []rune
	selected int
}

// modelMenuSource supplies dynamic model choices and applies active-model
// selection without touching models:default-model.
type modelMenuSource struct {
	s *session
}

func (m *modelMenuSource) Get(path string) (string, error) {
	return m.s.modelRef, nil
}

func (m *modelMenuSource) Set(path, value string) error {
	return errors.New("model selection uses Select, not Set")
}

func (m *modelMenuSource) Unset(path string) error {
	return errors.New("model selection cannot unset a model")
}

func (m *modelMenuSource) Choices(path string) ([]menu.Choice, error) {
	rows := m.s.filteredModels()
	out := make([]menu.Choice, 0, len(rows))
	for _, row := range rows {
		desc := strings.TrimSpace(strings.Join([]string{row.API, row.Name}, " "))
		out = append(out, menu.Choice{
			Value:       row.Ref,
			Label:       row.Ref,
			Description: desc,
			Current:     row.Ref == m.s.modelRef,
		})
	}
	return out, nil
}

func (m *modelMenuSource) Select(path, value string) (string, error) {
	out := m.s.selectModel(value)
	if strings.HasPrefix(out, "error: ") {
		return "", errors.New(strings.TrimPrefix(out, "error: "))
	}
	return out, nil
}

func (s *session) closeModelMenu() {
	s.modelMenu = nil
}

func (s *session) openModelPicker() string {
	rows := s.filteredModels()
	if len(rows) == 0 {
		s.closeModelMenu()
		if len(s.modelPatterns) > 0 {
			return "models: none match --models patterns (configured: " + fmt.Sprint(len(s.cfg.ListModels())) + ")"
		}
		return "models: none configured"
	}
	tree := menu.NewTree()
	if _, err := tree.Add("", menu.Node{
		ID: "model", Kind: menu.KindSelection, Title: "Select model",
		Description: "Active session model (last-model only; default-model is configured via /models default-model)",
		ValueKind:   menu.ValueString,
	}); err != nil {
		return "error: " + err.Error()
	}
	src := &modelMenuSource{s: s}
	sess, err := menu.NewSession(tree, src)
	if err != nil {
		return "error: " + err.Error()
	}
	if _, err := sess.Goto("model"); err != nil {
		return "error: " + err.Error()
	}
	view, err := sess.Enter()
	if err != nil {
		return "error: " + err.Error()
	}
	s.modelMenu = &modelMenuState{source: src, sess: sess, selected: -1}
	if s.rawMode {
		return ""
	}
	return s.modelMenuText(view)
}

func (s *session) modelMenuView() menu.View {
	if s.modelMenu == nil || s.modelMenu.sess == nil {
		return menu.View{}
	}
	st := s.modelMenu
	v := st.sess.View()
	if st.selected >= 0 && st.selected < len(v.Items) {
		v.Selected = st.selected
		v.Position = fmt.Sprintf("(%d/%d)", st.selected+1, len(v.Items))
		for i := range v.Items {
			v.Items[i].Selected = i == st.selected
		}
	}
	return v
}

func (s *session) modelMenuText(view menu.View) string {
	return strings.Join(s.modelMenuPanelLines(view, 0, 24), "\n")
}

func modelMenuClip(line string, cols int) string {
	if cols <= 0 {
		return line
	}
	return markdownTruncatePlain(line, cols)
}

func (s *session) modelMenuPanelLines(view menu.View, cols, rows int) []string {
	return s.modelMenuPanel(view, cols, rows, nil)
}

func (s *session) modelMenuPanel(view menu.View, cols, rows int, input *string) []string {
	if cols > 0 && cols < minPopupWidth {
		cols = minPopupWidth
	}
	if rows < minLayoutRows {
		rows = minLayoutRows
	}
	pos := view.Position
	if len(view.Items) > 0 {
		if view.Selected < 0 {
			for i, it := range view.Items {
				if it.Current {
					pos = fmt.Sprintf("(%d/%d)", i+1, len(view.Items))
					break
				}
			}
		}
		if pos == "" {
			pos = fmt.Sprintf("(1/%d)", len(view.Items))
		}
	}
	header := "model> " + view.Title
	if pos != "" {
		header += " " + pos
	}
	if strings.TrimSpace(s.modelRef) != "" {
		header += " current=" + s.modelRef
	}
	lines := []string{modelMenuClip(header, cols)}
	if view.Description != "" {
		lines = append(lines, modelMenuClip("  "+view.Description, cols))
	}
	if view.Error != "" {
		lines = append(lines, modelMenuClip("  error: "+view.Error, cols))
	}
	filter := "  filter: "
	if s.modelMenu != nil {
		filter += string(s.modelMenu.input)
	}
	if input != nil {
		*input = modelMenuClip(filter, cols)
	} else if s.modelMenu != nil && len(s.modelMenu.input) > 0 {
		lines = append(lines, modelMenuClip(filter, cols))
	}
	maxItems := rows / maxPopupHeightDivisor
	if maxItems < minPopupHeight {
		maxItems = minPopupHeight
	}
	maxItems -= len(lines)
	if maxItems < 2 {
		maxItems = 2
	}
	selected := view.Selected
	if len(view.Items) > 0 {
		if selected < 0 {
			for i, it := range view.Items {
				if it.Selected || it.Current {
					selected = i
					break
				}
			}
		}
		start := 0
		if selected >= maxItems {
			start = selected - maxItems + 1
		}
		end := start + maxItems
		if end > len(view.Items) {
			end = len(view.Items)
		}
		for i := start; i < end; i++ {
			item := view.Items[i]
			mark := "  "
			if i == selected {
				mark = "→ "
			} else if item.Current {
				mark = "* "
			}
			label := item.Value
			if item.Label != "" && item.Label != item.Value {
				label += " — " + item.Label
			}
			if item.Current {
				label += " (current)"
			}
			if item.Description != "" {
				label += "  " + item.Description
			}
			lines = append(lines, modelMenuClip(fmt.Sprintf("%s%d) %s", mark, item.Index, label), cols))
		}
	}
	hint := "TAB/Shift+Tab cycle, Enter select, Esc cancel, type to filter"
	lines = append(lines, modelMenuClip("  "+hint, cols))
	return lines
}

func (s *session) modelMenuKey(key string) string {
	if s.modelMenu == nil {
		return ""
	}
	st := s.modelMenu
	key = normalizeKeyName(key)
	switch key {
	case "ctrl+c", "escape":
		s.closeModelMenu()
		return "model selection cancelled"
	case "tab", "down":
		s.cycleModelMenu(1)
		return ""
	case "shift+tab", "up":
		s.cycleModelMenu(-1)
		return ""
	case "backspace", "delete":
		if len(st.input) > 0 {
			st.input = st.input[:len(st.input)-1]
			st.sess.Input(string(st.input))
			st.selected = -1
		}
		return ""
	case "enter":
		return s.submitModelMenuSelection()
	}
	return ""
}

func (s *session) modelMenuChar(r rune) bool {
	if s.modelMenu == nil {
		return false
	}
	st := s.modelMenu
	st.input = append(st.input, r)
	st.selected = -1
	st.sess.Input(string(st.input))
	return true
}

func (s *session) cycleModelMenu(delta int) {
	st := s.modelMenu
	if st == nil {
		return
	}
	view := st.sess.View()
	n := len(view.Items)
	if n == 0 {
		return
	}
	if st.selected < 0 {
		if delta > 0 {
			st.selected = 0
		} else {
			st.selected = n - 1
		}
		return
	}
	st.selected = (st.selected + delta + n) % n
}

func (s *session) submitModelMenuSelection() string {
	st := s.modelMenu
	if st == nil {
		return ""
	}
	view := st.sess.View()
	if st.selected >= 0 && st.selected < len(view.Items) {
		value := view.Items[st.selected].Value
		st.input = []rune(value)
		st.sess.Input(value)
	} else if len(st.input) == 0 && len(view.Items) > 0 {
		value := ""
		for _, it := range view.Items {
			if it.Current {
				value = it.Value
				break
			}
		}
		if value == "" {
			value = view.Items[0].Value
		}
		st.input = []rune(value)
		st.sess.Input(value)
	}
	v, err := st.sess.Submit()
	if err != nil || v.Error != "" {
		msg := v.Error
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return "error: " + msg
	}
	out := v.Message
	if strings.TrimSpace(out) == "" {
		out = "model: " + s.modelRef
	}
	s.closeModelMenu()
	return out
}

func (s *session) handleModelMenuLine(line string) string {
	if s.modelMenu == nil {
		return ""
	}
	st := s.modelMenu
	trimmed := strings.TrimSpace(line)
	lower := strings.ToLower(trimmed)
	if lower == "/quit" || lower == "/exit" {
		s.closeModelMenu()
		s.exited = true
		return ""
	}
	if trimmed == "" {
		if out := s.submitModelMenuSelection(); out != "" {
			if s.modelMenu == nil {
				return out
			}
			return out + "\n" + s.modelMenuText(s.modelMenuView())
		}
	}
	if lower == "0" || lower == "q" || lower == "cancel" || lower == "esc" || lower == "escape" {
		s.closeModelMenu()
		return "model selection cancelled"
	}
	view := st.sess.View()
	value := trimmed
	if n := atoiPositive(trimmed); n >= 1 && n <= len(view.Items) {
		value = view.Items[n-1].Value
	}
	st.input = []rune(value)
	st.sess.Input(value)
	out := s.submitModelMenuSelection()
	if s.modelMenu == nil {
		return out
	}
	if out != "" {
		return out + "\n" + s.modelMenuText(s.modelMenuView())
	}
	return s.modelMenuText(s.modelMenuView())
}

// EOF: "model_menu.go"
