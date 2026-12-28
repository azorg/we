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

type Script struct {
	// Has unexported fields.
}
    Script is a compiled, immutable analyzer. Each call uses its own Lua state.

func NewBash() (*Script, error)
    NewBash compiles the embedded Bash analyzer without reading the workspace.

func NewLua() (*Script, error)
    NewLua compiles the embedded Lua source analyzer without reading the
    workspace.

func (s *Script) Analyze(ctx context.Context, source string) ([]byte, error)
    Analyze runs the analyzer on source text and returns the internal reply
    envelope.

