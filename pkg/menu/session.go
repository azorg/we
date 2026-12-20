// File: "session.go"

package menu

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// View is a UI-independent snapshot of the current interaction state.
type View struct {
	Path        string
	Breadcrumb  []string
	Title       string
	Description string
	Prompt      string
	Hint        string
	Usage       string
	Input       string
	Sensitive   bool
	Editing     bool
	Kind        Kind
	ValueKind   ValueKind
	Items       []Item
	Selected    int
	Position    string
	Error       string
	Message     string
	Done        bool
}

// Item is one visible candidate in View.Items.
type Item struct {
	Value       string
	Label       string
	Description string
	Current     bool
	Selected    bool
	Index       int
	Total       int
}

// Session is a deterministic, UI-independent navigation/editing state machine.
type Session struct {
	tree     *Tree
	source   Source
	current  *Node
	parent   *Node
	editing  bool
	choosing bool
	input    string
	choices  []Choice
	selected int
	errMsg   string
	message  string
	done     bool
}

// NewSession creates a session starting at the tree root.
func NewSession(tree *Tree, source Source) (*Session, error) {
	if tree == nil {
		return nil, errors.New("menu: nil tree")
	}
	if source == nil {
		return nil, errors.New("menu: nil source")
	}
	if err := tree.Validate(); err != nil {
		return nil, err
	}
	return &Session{tree: tree, source: source, current: tree.Root(), selected: -1}, nil
}

// Tree returns the session tree.
func (s *Session) Tree() *Tree {
	if s == nil {
		return nil
	}
	return s.tree
}

// Current returns the active node.
func (s *Session) Current() *Node {
	if s == nil {
		return nil
	}
	return s.current
}

// Root resets the session to the tree root without calling Source.
func (s *Session) Root() View {
	s.current = s.tree.Root()
	s.parent = nil
	s.editing = false
	s.choosing = false
	s.input = ""
	s.choices = nil
	s.selected = -1
	s.errMsg = ""
	s.message = ""
	s.done = false
	return s.View()
}

// Resolve resolves a canonical path or explicit alias (with optional leading
// slash) to a node.
func (s *Session) Resolve(token string) (*Node, error) {
	if s == nil || s.tree == nil {
		return nil, errors.New("menu: nil session")
	}
	return s.tree.Resolve(token)
}

// Goto navigates to a node by canonical path or alias.
func (s *Session) Goto(token string) (View, error) {
	node, err := s.Resolve(token)
	if err != nil {
		s.errMsg = err.Error()
		return s.View(), err
	}
	s.current = node
	s.parent = nil
	s.editing = false
	s.choosing = false
	s.input = ""
	s.choices = nil
	s.selected = -1
	s.errMsg = ""
	s.message = ""
	s.done = false
	return s.View(), nil
}

// CandidateCount returns the number of currently visible candidates.
func (s *Session) CandidateCount() int {
	return len(s.candidates())
}

func (s *Session) childrenFiltered() []*Node {
	if s.current == nil {
		return nil
	}
	children := s.current.Children
	if len(children) == 0 {
		if provider, ok := s.source.(ChildrenProvider); ok {
			if dynamic, err := provider.Children(s.current.Path); err == nil {
				for i := range dynamic {
					child := dynamic[i]
					if strings.TrimSpace(child.ID) == "" {
						continue
					}
					if child.Kind == "" {
						child.Kind = KindOption
					}
					if child.Path == "" {
						child.Path = computePath(s.current, child.ID)
					}
					child.Parent = s.current
					child.Children = nil
					children = append(children, &child)
				}
			}
		}
	}
	filter := strings.ToLower(strings.TrimSpace(s.input))
	var out []*Node
	for _, child := range children {
		if filter == "" {
			out = append(out, child)
			continue
		}
		hay := strings.ToLower(child.ID + " " + child.Title + " " + child.Description)
		if strings.Contains(hay, filter) {
			out = append(out, child)
		}
	}
	return out
}

func (s *Session) choicesForCurrent() []Choice {
	if s.current == nil {
		return nil
	}
	if s.current.Sensitive && s.current.Kind == KindOption {
		return nil
	}
	var list []Choice
	if s.choosing || s.current.Kind == KindSelection || s.current.Kind == KindCollection {
		if len(s.choices) > 0 {
			list = append([]Choice(nil), s.choices...)
		} else {
			var err error
			list, err = s.source.Choices(s.current.Path)
			if err != nil {
				return nil
			}
		}
	} else if s.current.Kind == KindOption {
		var err error
		list, err = s.source.Choices(s.current.Path)
		if err != nil {
			return nil
		}
	}
	if s.current.Kind == KindOption {
		return list
	}
	filter := strings.ToLower(strings.TrimSpace(s.input))
	if filter == "" {
		return list
	}
	var out []Choice
	for _, c := range list {
		hay := strings.ToLower(c.Value + " " + c.Label + " " + c.Description)
		if strings.Contains(hay, filter) || strings.EqualFold(c.Value, s.input) {
			out = append(out, c)
		}
	}
	return out
}

func (s *Session) submitValue() string {
	if s.current != nil && (s.current.Kind == KindSelection || s.current.Kind == KindCollection) {
		choices := s.choicesForCurrent()
		if s.selected >= 0 && s.selected < len(choices) {
			return choices[s.selected].Value
		}
		for _, c := range choices {
			if c.Value == s.input {
				return c.Value
			}
		}
		if len(choices) == 1 {
			return choices[0].Value
		}
	}
	return s.input
}

func (s *Session) candidates() []Item {
	if s == nil || s.current == nil {
		return nil
	}
	if s.editing || s.current.Kind == KindOption || s.current.Kind == KindSelection || s.current.Kind == KindCollection {
		choices := s.choicesForCurrent()
		if len(choices) == 0 {
			return nil
		}
		items := make([]Item, 0, len(choices))
		for i, c := range choices {
			label := c.Label
			if label == "" {
				label = c.Value
			}
			items = append(items, Item{
				Value: c.Value, Label: label, Description: c.Description,
				Current: c.Current, Selected: i == s.selected,
				Index: i + 1, Total: len(choices),
			})
		}
		return items
	}
	if s.current.Kind == KindOperation {
		return []Item{{
			Value: s.current.ID, Label: s.current.Title,
			Description: s.current.Description, Selected: true,
			Index: 1, Total: 1,
		}}
	}
	children := s.childrenFiltered()
	if len(children) == 0 {
		return nil
	}
	items := make([]Item, 0, len(children))
	for i, child := range children {
		label := child.Title
		if label == "" {
			label = child.ID
		}
		items = append(items, Item{
			Value: child.ID, Label: label, Description: child.Description,
			Selected: i == s.selected, Index: i + 1, Total: len(children),
		})
	}
	return items
}

func (s *Session) selectedNode() *Node {
	if s == nil || s.current == nil || s.editing || s.choosing ||
		s.current.Kind == KindOption || s.current.Kind == KindSelection ||
		s.current.Kind == KindCollection || s.current.Kind == KindOperation {
		return nil
	}
	children := s.childrenFiltered()
	if len(children) == 0 {
		return nil
	}
	idx := s.selected
	if idx < 0 || idx >= len(children) {
		idx = 0
	}
	return children[idx]
}

// Cycle moves the current selection by delta (+1 for TAB, -1 for Shift+Tab),
// wrapping at both ends. On option leaves with choices it updates the input
// value; it never submits or closes the menu.
func (s *Session) Cycle(forward bool) View {
	items := s.candidates()
	if len(items) == 0 {
		return s.View()
	}
	delta := 1
	if !forward {
		delta = -1
	}
	if s.selected < 0 {
		start := -1
		if s.editing || s.current.Kind == KindOption || s.current.Kind == KindSelection {
			for i, item := range items {
				if item.Value == s.input || item.Current {
					start = i
					break
				}
			}
		}
		if start >= 0 {
			s.selected = (start + delta + len(items)) % len(items)
		} else if delta > 0 {
			s.selected = 0
		} else {
			s.selected = len(items) - 1
		}
	} else {
		s.selected = (s.selected + delta + len(items)) % len(items)
	}
	s.errMsg = ""
	if (s.editing || s.current.Kind == KindOption || s.current.Kind == KindSelection) && len(items) > 0 {
		if !s.current.Sensitive {
			s.input = items[s.selected].Value
		} else {
			s.input = ""
		}
	}
	return s.View()
}

// Input replaces the filter/editor value and resets the cycle position.
func (s *Session) Input(text string) View {
	s.input = text
	s.selected = -1
	s.errMsg = ""
	return s.View()
}

// Enter descends into the selected child, starts editing a leaf, opens a
// collection/selection, or runs an operation. It does not submit an edited
// value; use Submit for that.
func (s *Session) Enter() (View, error) {
	if s == nil || s.current == nil {
		return View{}, errors.New("menu: nil session")
	}
	s.errMsg = ""
	if s.editing {
		return s.Submit()
	}
	switch s.current.Kind {
	case KindOperation:
		if runner, ok := s.source.(ArgActioner); ok {
			msg, err := runner.RunActionArgs(s.current.Path, nil)
			if err != nil {
				s.errMsg = err.Error()
				return s.View(), err
			}
			s.message = msg
			s.done = true
			return s.View(), nil
		}
		if runner, ok := s.source.(Actioner); ok {
			msg, err := runner.RunAction(s.current.Path)
			if err != nil {
				s.errMsg = err.Error()
				return s.View(), err
			}
			s.message = msg
			s.done = true
			return s.View(), nil
		}
		err := fmt.Errorf("menu: operation %q is not supported by source", s.current.Path)
		s.errMsg = err.Error()
		return s.View(), err
	case KindOption, KindSelection, KindCollection:
		s.choosing = s.current.Kind == KindSelection || s.current.Kind == KindCollection
		if s.current.Kind == KindOption {
			if val, err := s.source.Get(s.current.Path); err == nil && !s.current.Sensitive {
				s.input = val
			}
		}
		s.editing = true
		s.selected = -1
		if s.current.Kind == KindSelection || s.current.Kind == KindCollection {
			list, err := s.source.Choices(s.current.Path)
			if err != nil {
				s.errMsg = err.Error()
				s.editing = false
				return s.View(), err
			}
			s.choices = list
		}
		return s.View(), nil
	default:
		child := s.selectedNode()
		if child == nil {
			return s.View(), nil
		}
		s.parent = s.current
		s.current = child
		s.input = ""
		s.selected = -1
		s.editing = false
		s.choosing = false
		if child.Kind == KindOption || child.Kind == KindSelection || child.Kind == KindCollection {
			return s.Enter()
		}
		return s.View(), nil
	}
}

// Back moves to the parent, cancels editing, or stays at the root. It never
// writes through Source.
func (s *Session) Back() View {
	if s == nil {
		return View{}
	}
	s.errMsg = ""
	if s.editing || s.choosing {
		s.editing = false
		s.choosing = false
		s.input = ""
		s.choices = nil
		s.selected = -1
		if s.current != nil && s.current.Parent != nil && s.current.Parent != s.tree.Root() {
			s.current = s.current.Parent
		}
		return s.View()
	}
	if s.current != nil && s.current.Parent != nil && s.current.Parent.Parent != nil {
		s.current = s.current.Parent
		s.input = ""
		s.selected = -1
		return s.View()
	}
	if s.current != nil && s.current.Parent != nil && s.current.Parent == s.tree.Root() {
		s.current = s.tree.Root()
		s.input = ""
		s.selected = -1
	}
	return s.View()
}

// Cancel cancels editing/selection or resets to the root without applying.
func (s *Session) Cancel() View {
	if s == nil {
		return View{}
	}
	s.editing = false
	s.choosing = false
	s.input = ""
	s.choices = nil
	s.selected = -1
	s.errMsg = ""
	s.message = ""
	return s.View()
}

// Submit validates and applies the current input for an option/selection, or
// descends/runs the selected item when not editing. Source errors are
// fail-closed: the view reports the error and no value is applied.
func (s *Session) Submit() (View, error) {
	if s == nil || s.current == nil {
		return View{}, errors.New("menu: nil session")
	}
	if !s.editing && !s.choosing {
		return s.Enter()
	}
	value := s.submitValue()
	if s.current.Kind == KindSelection || (s.choosing && s.current.Kind == KindSelection) {
		if sel, ok := s.source.(Selector); ok {
			msg, err := sel.Select(s.current.Path, value)
			if err != nil {
				s.errMsg = err.Error()
				return s.View(), err
			}
			s.editing = false
			s.choosing = false
			s.choices = nil
			s.selected = -1
			s.input = ""
			s.message = msg
			s.done = true
			return s.View(), nil
		}
	}
	err := s.source.Set(s.current.Path, value)
	if err != nil {
		s.errMsg = err.Error()
		return s.View(), err
	}
	sensitive := s.current.Sensitive || s.current.ValueKind == ValueSecret
	s.editing = false
	s.choosing = false
	s.choices = nil
	s.selected = -1
	if sensitive {
		s.input = ""
	} else {
		s.input = value
	}
	s.message = "applied: " + s.current.Path
	return s.View(), nil
}

// Form returns an optional form description for the current node.
func (s *Session) Form() (*Form, error) {
	if s == nil || s.current == nil {
		return nil, errors.New("menu: nil session")
	}
	provider, ok := s.source.(FormProvider)
	if !ok {
		return nil, ErrNotFound
	}
	return provider.Form(s.current.Path)
}

// Unset resets the current option via Source without showing secret values.
func (s *Session) Unset() (View, error) {
	if s == nil || s.current == nil {
		return View{}, errors.New("menu: nil session")
	}
	if err := s.source.Unset(s.current.Path); err != nil {
		s.errMsg = err.Error()
		return s.View(), err
	}
	s.editing = false
	s.input = ""
	s.message = "reset: " + s.current.Path
	return s.View(), nil
}

// Select navigates directly to a path/alias and applies value when provided
// through the same validation path as interactive editing.
func (s *Session) Select(token string) (View, error) {
	if _, err := s.Goto(token); err != nil {
		return s.View(), err
	}
	if s.current.Kind != KindOption && s.current.Kind != KindSelection {
		return s.View(), nil
	}
	view, err := s.Enter()
	if err != nil {
		return view, err
	}
	if v := s.View(); v.Editing {
		s.input = ""
	}
	return view, nil
}

// View returns a structured snapshot safe for plain CLI or themed TUI
// rendering. Sensitive input is never exposed in View.
func (s *Session) View() View {
	if s == nil || s.current == nil {
		return View{}
	}
	v := View{
		Path:        s.current.Path,
		Title:       s.current.Title,
		Description: s.current.Description,
		Usage:       s.current.Usage,
		Sensitive:   s.current.Sensitive || s.current.ValueKind == ValueSecret,
		Editing:     s.editing || s.choosing,
		Kind:        s.current.Kind,
		ValueKind:   s.current.ValueKind,
		Selected:    s.selected,
		Error:       s.errMsg,
		Message:     s.message,
		Done:        s.done,
		Items:       s.candidates(),
	}
	for n := s.current; n != nil && n.Path != ""; n = n.Parent {
		title := n.Title
		if title == "" {
			title = n.ID
		}
		v.Breadcrumb = append([]string{title}, v.Breadcrumb...)
	}
	if len(v.Breadcrumb) == 0 {
		v.Breadcrumb = []string{"config"}
	}
	if s.editing || s.choosing {
		v.Prompt = s.current.Title
		if v.Prompt == "" {
			v.Prompt = s.current.Path
		}
		if s.current.Sensitive || s.current.ValueKind == ValueSecret {
			v.Hint = "value is hidden"
		} else if len(v.Items) > 0 {
			v.Hint = "TAB cycles choices, Enter applies, Esc cancels"
		} else {
			v.Hint = "Enter applies, Esc cancels"
		}
		if !v.Sensitive {
			v.Input = s.input
		}
	} else if len(v.Items) > 0 {
		v.Hint = "TAB/arrows cycle, Enter opens, Esc goes back"
	}
	if len(v.Items) > 0 && s.selected >= 0 && s.selected < len(v.Items) {
		item := &v.Items[s.selected]
		item.Selected = true
		v.Position = fmt.Sprintf("(%d/%d)", schoiceIndex(v.Items, s.selected), len(v.Items))
	} else if len(v.Items) > 0 {
		v.Position = fmt.Sprintf("(1/%d)", len(v.Items))
	}
	return v
}

func schoiceIndex(items []Item, idx int) int {
	if idx >= 0 && idx < len(items) {
		return idx + 1
	}
	return 1
}

// SortedPaths returns sorted canonical paths of all non-root nodes.
func (s *Session) SortedPaths() []string {
	if s == nil || s.tree == nil {
		return nil
	}
	out := s.tree.Paths()
	sort.Strings(out)
	return out
}

// EOF: "session.go"
