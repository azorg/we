package tools // import "github.com/azorg/we/internal/tools"

Package tools provides built-in file and shell tools for the we agent.

The package exposes a small registry of JSON-Schema tools. It performs no
permission checks itself: core/agent code decides whether a tool is allowed
under the active permission mode before calling Execute.

TYPES

type Handler func(ctx context.Context, workDir string, input json.RawMessage) (Result, error)
    Handler executes a tool with raw JSON input.

type Registry struct {
	// Has unexported fields.
}
    Registry is the tool registry component used by the agent loop.

func NewBuiltins() *Registry
    NewBuiltins returns a registry with read, write, edit, bash, grep, find, ls.

func NewRegistry() *Registry
    NewRegistry returns an empty tool registry.

func (r *Registry) Execute(ctx context.Context, workDir, name string, input json.RawMessage) (Result, error)
    Execute runs a tool with raw JSON input.

func (r *Registry) Get(name string) (Tool, bool)
    Get returns a tool by name.

func (r *Registry) Names() []string
    Names returns registered tool names in registration order.

func (r *Registry) Register(tool Tool)
    Register adds or replaces a tool by name.

func (r *Registry) SortedNames() []string
    SortedNames returns registered tool names sorted alphabetically.

type Result struct {
	// Output is the textual tool result returned to the model.
	Output string

	// IsError marks a failed tool result.
	IsError bool
}
    Result is the outcome of one tool execution.

type Tool struct {
	// Name is the unique tool name.
	Name string

	// Description is shown to the model.
	Description string

	// Schema is the JSON Schema for tool input.
	Schema map[string]any

	// Handler executes the tool.
	Handler Handler
}
    Tool is one registered tool.

