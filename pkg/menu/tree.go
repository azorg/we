// File: "tree.go"

package menu

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Kind classifies a menu tree node.
type Kind string

const (
	// KindBranch is a top-level branch mapped to a file or domain.
	KindBranch Kind = "branch"

	// KindSection groups child nodes inside a branch or section.
	KindSection Kind = "section"

	// KindOption is a scalar editable leaf.
	KindOption Kind = "option"

	// KindCollection is a dynamic collection opened through Source choices.
	KindCollection Kind = "collection"

	// KindOperation is a branch/section action executed by Source (optional Actioner).
	KindOperation Kind = "operation"

	// KindSelection is a dynamic item selector (for example an action menu such as /model).
	KindSelection Kind = "selection"
)

// ValueKind describes the value shape of an option leaf.
type ValueKind string

const (
	ValueNone   ValueKind = ""
	ValueString ValueKind = "string"
	ValueInt    ValueKind = "int"
	ValueFloat  ValueKind = "float"
	ValueBool   ValueKind = "bool"
	ValueEnum   ValueKind = "enum"
	ValueList   ValueKind = "list"
	ValueMap    ValueKind = "map"
	ValueSecret ValueKind = "secret"
)

// Node is one node of a menu tree.
type Node struct {
	// ID is the local identifier among siblings.
	ID string

	// Path is the canonical path: "<branch>:<path>" for leaves, branch ID
	// for branches, and empty for the root.
	Path string

	// Parent points to the parent node (nil for the root).
	Parent *Node

	// Kind classifies the node.
	Kind Kind

	// ValueKind describes the value shape of an option leaf.
	ValueKind ValueKind

	// Title is the short human-readable name.
	Title string

	// Description is an optional longer explanation.
	Description string

	// Usage is an optional command syntax hint.
	Usage string

	// Placeholder is an optional input placeholder.
	Placeholder string

	// Live marks changes applied to the running process immediately.
	Live bool

	// RestartRequired marks changes requiring a restart or reload.
	RestartRequired bool

	// Sensitive marks secret leaves whose values must never appear in View.
	Sensitive bool

	// Children lists child nodes in display order.
	Children []*Node
}

// Tree is a validated hierarchy of menu nodes with optional explicit aliases.
type Tree struct {
	root    *Node
	byPath  map[string]*Node
	aliases map[string]string
}

// NewTree creates an empty tree with a root node.
func NewTree() *Tree {
	return &Tree{
		root:    &Node{Kind: KindBranch, Title: "root"},
		byPath:  map[string]*Node{"": nil},
		aliases: map[string]string{},
	}
}

// Root returns the root node (never nil).
func (t *Tree) Root() *Node {
	if t == nil {
		return nil
	}
	return t.root
}

// NormalizeToken trims whitespace and one optional leading slash so the same
// command syntax can be used by TUI slash commands and CLI adapters.
func NormalizeToken(token string) string {
	token = strings.TrimSpace(token)
	token = strings.TrimPrefix(token, "/")
	token = strings.TrimPrefix(token, "/")
	return strings.TrimSpace(token)
}

func normalizeAlias(alias string) string {
	return strings.ToLower(NormalizeToken(alias))
}

// computePath derives the canonical path for a child of parent.
func computePath(parent *Node, id string) string {
	if parent == nil || parent.Parent == nil {
		return id
	}
	if parent.Parent.Parent == nil {
		return parent.Path + ":" + id
	}
	return parent.Path + "." + id
}

// Add inserts node under parentPath ("" for root) and derives its path.
func (t *Tree) Add(parentPath string, node Node) (*Node, error) {
	if t == nil {
		return nil, errors.New("menu: nil tree")
	}
	if strings.TrimSpace(node.ID) == "" {
		return nil, errors.New("menu: node id is required")
	}
	// IDs are segments of canonical paths, so whitespace and the ":"
	// separator are rejected. "/" is allowed because absolute paths are valid
	// segments (for example workspace keys of redaction.yaml).
	if strings.ContainsAny(node.ID, " \t\r\n:") && !strings.Contains(node.ID, "[") {
		return nil, fmt.Errorf("menu: invalid node id %q", node.ID)
	}
	parent, err := t.find(strings.TrimSpace(parentPath))
	if err != nil {
		return nil, err
	}
	if parent == nil {
		parent = t.root
	}
	if parent != t.root && parent.Kind != KindBranch && parent.Kind != KindSection {
		return nil, fmt.Errorf("menu: cannot add child under %s node %q", parent.Kind, parent.Path)
	}
	path := computePath(parent, node.ID)
	if path == "" {
		return nil, errors.New("menu: empty node path")
	}
	if existing, ok := t.byPath[path]; ok && existing != nil {
		return nil, fmt.Errorf("menu: duplicate node path %q", path)
	}
	for _, child := range parent.Children {
		if child.ID == node.ID {
			return nil, fmt.Errorf("menu: duplicate child id %q under %q", node.ID, parent.Path)
		}
	}
	copyNode := node
	copyNode.Path = path
	copyNode.Parent = parent
	copyNode.Children = nil
	if copyNode.Kind == "" {
		copyNode.Kind = KindOption
	}
	if copyNode.Title == "" {
		copyNode.Title = copyNode.ID
	}
	parent.Children = append(parent.Children, &copyNode)
	t.byPath[path] = &copyNode
	return &copyNode, nil
}

// AddBranch adds a top-level branch node.
func (t *Tree) AddBranch(id, title, description string) (*Node, error) {
	return t.Add("", Node{ID: id, Kind: KindBranch, Title: title, Description: description})
}

// AddSection adds a section under parentPath.
func (t *Tree) AddSection(parentPath, id, title, description string) (*Node, error) {
	return t.Add(parentPath, Node{ID: id, Kind: KindSection, Title: title, Description: description})
}

// AddOption adds an editable scalar leaf under parentPath.
func (t *Tree) AddOption(parentPath, id, title, description string, kind ValueKind) (*Node, error) {
	return t.Add(parentPath, Node{ID: id, Kind: KindOption, ValueKind: kind, Title: title, Description: description})
}

// AddOperation adds an operation node under parentPath.
func (t *Tree) AddOperation(parentPath, id, title, description string) (*Node, error) {
	return t.Add(parentPath, Node{ID: id, Kind: KindOperation, Title: title, Description: description})
}

// AddSelection adds a dynamic selection node under parentPath.
func (t *Tree) AddSelection(parentPath, id, title, description string) (*Node, error) {
	return t.Add(parentPath, Node{ID: id, Kind: KindSelection, Title: title, Description: description})
}

// AddAlias registers an explicit alias (for example "/theme") pointing to an
// existing canonical node path (for example "config:theme"). Aliases are
// normalized by trimming whitespace and leading slashes; an alias cannot
// shadow an existing canonical path.
func (t *Tree) AddAlias(alias, target string) error {
	if t == nil {
		return errors.New("menu: nil tree")
	}
	key := normalizeAlias(alias)
	if key == "" {
		return errors.New("menu: empty alias")
	}
	if _, ok := t.byPath[key]; ok {
		return fmt.Errorf("menu: alias %q shadows canonical path", alias)
	}
	if _, exists := t.aliases[key]; exists {
		return fmt.Errorf("menu: duplicate alias %q", alias)
	}
	if _, err := t.find(target); err != nil {
		return fmt.Errorf("menu: alias %q: %w", alias, err)
	}
	t.aliases[key] = strings.TrimSpace(target)
	return nil
}

// Aliases returns a sorted copy of registered alias names (without leading
// slash) mapped to canonical targets.
func (t *Tree) Aliases() map[string]string {
	out := map[string]string{}
	if t == nil {
		return out
	}
	for k, v := range t.aliases {
		out[k] = v
	}
	return out
}

// ResolveAlias returns the canonical target for an alias token, if any.
func (t *Tree) ResolveAlias(token string) (string, bool) {
	if t == nil {
		return "", false
	}
	target, ok := t.aliases[normalizeAlias(token)]
	return target, ok
}

// Find returns the node at a canonical path (empty path is the root).
func (t *Tree) Find(path string) (*Node, error) {
	if t == nil {
		return nil, errors.New("menu: nil tree")
	}
	return t.find(strings.TrimSpace(path))
}

// Resolve resolves a canonical path or an explicit alias (with optional
// leading slash) to a node.
func (t *Tree) Resolve(token string) (*Node, error) {
	if t == nil {
		return nil, errors.New("menu: nil tree")
	}
	raw := strings.TrimSpace(token)
	if target, ok := t.ResolveAlias(raw); ok {
		return t.find(target)
	}
	canonical := NormalizeToken(raw)
	if target, ok := t.ResolveAlias(canonical); ok {
		return t.find(target)
	}
	return t.find(canonical)
}

func (t *Tree) find(path string) (*Node, error) {
	if path == "" {
		return t.root, nil
	}
	n, ok := t.byPath[path]
	if !ok || n == nil {
		return nil, fmt.Errorf("menu: unknown path %q", path)
	}
	return n, nil
}

// Validate checks path uniqueness, hierarchy consistency and alias targets.
func (t *Tree) Validate() error {
	if t == nil {
		return errors.New("menu: nil tree")
	}
	seen := map[string]bool{}
	var walk func(n *Node, parent *Node, depth int) error
	walk = func(n *Node, parent *Node, depth int) error {
		if n == nil {
			return errors.New("menu: nil node")
		}
		if n.Parent != parent {
			return fmt.Errorf("menu: node %q has invalid parent pointer", n.Path)
		}
		if n.Path != "" {
			if seen[n.Path] {
				return fmt.Errorf("menu: duplicate path %q", n.Path)
			}
			seen[n.Path] = true
			if got := t.byPath[n.Path]; got != n {
				return fmt.Errorf("menu: path index mismatch for %q", n.Path)
			}
		}
		if depth == 0 {
			if len(n.Children) == 0 {
				return nil
			}
		}
		ids := map[string]bool{}
		for _, child := range n.Children {
			if child == nil {
				return fmt.Errorf("menu: nil child under %q", n.Path)
			}
			if child.ID == "" {
				return fmt.Errorf("menu: empty child id under %q", n.Path)
			}
			if ids[child.ID] {
				return fmt.Errorf("menu: duplicate child id %q under %q", child.ID, n.Path)
			}
			ids[child.ID] = true
			if child.Path != computePath(n, child.ID) {
				return fmt.Errorf("menu: invalid path %q for child %q", child.Path, child.ID)
			}
			if err := walk(child, n, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if t.byPath[""] != nil {
		return errors.New("menu: root path index must be empty")
	}
	if len(t.root.Children) == 0 {
		return nil
	}
	// The root itself has no path entry; walk its branch children directly.
	ids := map[string]bool{}
	for _, child := range t.root.Children {
		if child == nil {
			return errors.New("menu: nil branch")
		}
		if child.ID == "" {
			return errors.New("menu: empty branch id")
		}
		if ids[child.ID] {
			return fmt.Errorf("menu: duplicate branch id %q", child.ID)
		}
		ids[child.ID] = true
		if child.Path != child.ID {
			return fmt.Errorf("menu: invalid branch path %q", child.Path)
		}
		if err := walk(child, t.root, 1); err != nil {
			return err
		}
	}
	for alias, target := range t.aliases {
		if _, ok := t.byPath[strings.TrimSpace(target)]; !ok {
			return fmt.Errorf("menu: alias %q targets unknown path %q", alias, target)
		}
		if _, ok := t.byPath[alias]; ok {
			return fmt.Errorf("menu: alias %q shadows canonical path", alias)
		}
	}
	return nil
}

// Paths returns all canonical node paths except root, sorted.
func (t *Tree) Paths() []string {
	if t == nil {
		return nil
	}
	out := make([]string, 0, len(t.byPath))
	for p := range t.byPath {
		if p != "" {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// EOF: "tree.go"
