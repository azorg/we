package menu // import "github.com/azorg/we/pkg/menu"

Package menu provides a UI-independent model for tree menus and selection flows
shared by CLI and TUI adapters.

The package contains only generic navigation and interaction state: a tree of
nodes with canonical paths, optional explicit aliases, a value Source port,
a deterministic Session state machine, a TAB/Shift+TAB candidate cycle, and a
structured View. It does not know about configuration files, terminal rendering,
ANSI, YAML, networking, or secrets storage.

VARIABLES

var ErrCancelled = errors.New("menu: cancelled")
    ErrCancelled reports a cancelled interaction without applying changes.

var ErrNotFound = errors.New("menu: not found")
    ErrNotFound reports an unknown node path.


FUNCTIONS

func NormalizeToken(token string) string
    NormalizeToken trims whitespace and one optional leading slash so the same
    command syntax can be used by TUI slash commands and CLI adapters.


TYPES

type Actioner interface {
	RunAction(path string) (string, error)
}
    Actioner is implemented by sources that execute branch operations.

type ArgActioner interface {
	RunActionArgs(path string, args []string) (string, error)
}
    ArgActioner is an optional extension of Actioner for operations that accept
    structured arguments. Session calls RunActionArgs with nil arguments when no
    interactive form was used.

type ChildrenProvider interface {
	Children(path string) ([]Node, error)
}
    ChildrenProvider is an optional interface for sources that expose dynamic
    child nodes under a node without static children. Returned nodes may omit
    Parent/Path; the session fills them in.

type Choice struct {
	Value       string
	Label       string
	Description string
	Current     bool
}
    Choice describes one candidate value or item.

type Form struct {
	Path        string
	Title       string
	Description string
	Steps       []Step
}
    Form describes an optional multi-step operation form for a node.

type FormProvider interface {
	Form(path string) (*Form, error)
}
    FormProvider is an optional interface for sources that expose forms.

type Item struct {
	Value       string
	Label       string
	Description string
	Current     bool
	Selected    bool
	Index       int
	Total       int
}
    Item is one visible candidate in View.Items.

type Kind string
    Kind classifies a menu tree node.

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
    Node is one node of a menu tree.

type Selector interface {
	Select(path, value string) (string, error)
}
    Selector is implemented by sources that support selecting a
    non-configuration item (for example the active /model action); Session uses
    it for KindSelection nodes when available.

type Session struct {
	// Has unexported fields.
}
    Session is a deterministic, UI-independent navigation/editing state machine.

func NewSession(tree *Tree, source Source) (*Session, error)
    NewSession creates a session starting at the tree root.

func (s *Session) Back() View
    Back moves to the parent, cancels editing, or stays at the root. It never
    writes through Source.

func (s *Session) Cancel() View
    Cancel cancels editing/selection or resets to the root without applying.

func (s *Session) CandidateCount() int
    CandidateCount returns the number of currently visible candidates.

func (s *Session) Current() *Node
    Current returns the active node.

func (s *Session) Cycle(forward bool) View
    Cycle moves the current selection by delta (+1 for TAB, -1 for Shift+Tab),
    wrapping at both ends. On option leaves with choices it updates the input
    value; it never submits or closes the menu.

func (s *Session) Enter() (View, error)
    Enter descends into the selected child, starts editing a leaf, opens a
    collection/selection, or runs an operation. It does not submit an edited
    value; use Submit for that.

func (s *Session) Form() (*Form, error)
    Form returns an optional form description for the current node.

func (s *Session) Goto(token string) (View, error)
    Goto navigates to a node by canonical path or alias.

func (s *Session) Input(text string) View
    Input replaces the filter/editor value and resets the cycle position.

func (s *Session) Resolve(token string) (*Node, error)
    Resolve resolves a canonical path or explicit alias (with optional leading
    slash) to a node.

func (s *Session) Root() View
    Root resets the session to the tree root without calling Source.

func (s *Session) Select(token string) (View, error)
    Select navigates directly to a path/alias and applies value when provided
    through the same validation path as interactive editing.

func (s *Session) SortedPaths() []string
    SortedPaths returns sorted canonical paths of all non-root nodes.

func (s *Session) Submit() (View, error)
    Submit validates and applies the current input for an option/selection,
    or descends/runs the selected item when not editing. Source errors are
    fail-closed: the view reports the error and no value is applied.

func (s *Session) Tree() *Tree
    Tree returns the session tree.

func (s *Session) Unset() (View, error)
    Unset resets the current option via Source without showing secret values.

func (s *Session) View() View
    View returns a structured snapshot safe for plain CLI or themed TUI
    rendering. Sensitive input is never exposed in View.

type Source interface {
	// Get returns the effective display value for an option path. Sensitive
	// leaves must return an empty value or a masked marker, never the secret.
	Get(path string) (string, error)

	// Set validates and applies value to an option path atomically.
	Set(path, value string) error

	// Unset resets/removes an optional value for path.
	Unset(path string) error

	// Choices returns candidates for a leaf or selection node.
	Choices(path string) ([]Choice, error)
}
    Source is the host port supplying values and candidates for menu nodes.
    Implementations own validation, persistence and fail-closed behavior.

type Step struct {
	ID          string
	Title       string
	Description string
	Prompt      string
	Placeholder string
	ValueKind   ValueKind
	Sensitive   bool
	Choices     []Choice
}
    Step is one prompt step of a generic operation form.

type Tree struct {
	// Has unexported fields.
}
    Tree is a validated hierarchy of menu nodes with optional explicit aliases.

func NewTree() *Tree
    NewTree creates an empty tree with a root node.

func (t *Tree) Add(parentPath string, node Node) (*Node, error)
    Add inserts node under parentPath ("" for root) and derives its path.

func (t *Tree) AddAlias(alias, target string) error
    AddAlias registers an explicit alias (for example "/theme") pointing to
    an existing canonical node path (for example "config:theme"). Aliases are
    normalized by trimming whitespace and leading slashes; an alias cannot
    shadow an existing canonical path.

func (t *Tree) AddBranch(id, title, description string) (*Node, error)
    AddBranch adds a top-level branch node.

func (t *Tree) AddOperation(parentPath, id, title, description string) (*Node, error)
    AddOperation adds an operation node under parentPath.

func (t *Tree) AddOption(parentPath, id, title, description string, kind ValueKind) (*Node, error)
    AddOption adds an editable scalar leaf under parentPath.

func (t *Tree) AddSection(parentPath, id, title, description string) (*Node, error)
    AddSection adds a section under parentPath.

func (t *Tree) AddSelection(parentPath, id, title, description string) (*Node, error)
    AddSelection adds a dynamic selection node under parentPath.

func (t *Tree) Aliases() map[string]string
    Aliases returns a sorted copy of registered alias names (without leading
    slash) mapped to canonical targets.

func (t *Tree) Find(path string) (*Node, error)
    Find returns the node at a canonical path (empty path is the root).

func (t *Tree) Paths() []string
    Paths returns all canonical node paths except root, sorted.

func (t *Tree) Resolve(token string) (*Node, error)
    Resolve resolves a canonical path or an explicit alias (with optional
    leading slash) to a node.

func (t *Tree) ResolveAlias(token string) (string, bool)
    ResolveAlias returns the canonical target for an alias token, if any.

func (t *Tree) Root() *Node
    Root returns the root node (never nil).

func (t *Tree) Validate() error
    Validate checks path uniqueness, hierarchy consistency and alias targets.

type ValueKind string
    ValueKind describes the value shape of an option leaf.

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
    View is a UI-independent snapshot of the current interaction state.

