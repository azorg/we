package idxlua // import "github.com/azorg/we/internal/idxlua"

Package idxlua runs embedded source analyzers without extension capabilities.

CONSTANTS

const (

	// MaxRows bounds the number of declarations in one reply.
	MaxRows = 1000

	// MaxReplyBytes bounds the encoded reply sent to the index host.
	MaxReplyBytes = 1 << 20
)

TYPES

type Builtin struct {
	// Has unexported fields.
}
    Builtin dispatches host-classified languages to the embedded analyzers.
    Scripts are compiled lazily and reused, while every analysis uses its own
    Lua state.

func NewBuiltin() *Builtin
    NewBuiltin creates a host adapter for the embedded source analyzers.

func (b *Builtin) Analyze(ctx context.Context, language, source string) ([]byte, error)
    Analyze runs the embedded analyzer for language on source text.

type Script struct {
	// Has unexported fields.
}
    Script is a compiled, immutable analyzer. Each call uses its own Lua state.

func NewBash() (*Script, error)
    NewBash compiles the embedded Bash analyzer without reading the workspace.

func NewCFamily(language string) (*Script, error)
    NewCFamily compiles the C-family analyzer for a host-classified language.
    Headers use the same parser as C++, with support for C declarations.

func NewCSharp() (*Script, error)
    NewCSharp compiles the embedded C# source analyzer without reading the
    workspace.

func NewJavaScript() (*Script, error)
    NewJavaScript compiles the embedded JavaScript source analyzer.

func NewLua() (*Script, error)
    NewLua compiles the embedded Lua source analyzer without reading the
    workspace.

func NewPython() (*Script, error)
    NewPython compiles the embedded Python source analyzer without reading
    the workspace. It extracts classes, functions and methods from UTF-8 text
    with LF or CRLF line endings. It is not a syntax checker: it does not
    validate expressions, recover past a detected structural break, normalize
    identifiers, or emit imports and assignments. Partial replies contain only
    closed ranges.

func NewRust() (*Script, error)
    NewRust compiles the embedded Rust analyzer without reading the workspace.

func NewTypeScript() (*Script, error)
    NewTypeScript compiles the embedded TypeScript source analyzer.

func (s *Script) Analyze(ctx context.Context, source string) ([]byte, error)
    Analyze runs the analyzer on source text and returns the internal reply
    envelope.

