package idxlua // import "github.com/azorg/we/internal/ext-idx"

Package idxlua runs embedded and user language analyzers without extension
capabilities.

CONSTANTS

const (

	// MaxRows bounds the number of declarations in one reply.
	MaxRows = 220_000

	// MaxReplyBytes bounds the encoded reply sent to the index host.
	MaxReplyBytes = 64 << 20
)

TYPES

type Builtin struct {
	// Has unexported fields.
}
    Builtin dispatches host-classified languages to embedded and user analyzers.
    User analyzers have priority; an embedded analyzer is used as a fallback
    when the selected user analyzer fails. Scripts are compiled lazily and
    reused; embedded analyzers pool their Lua state across clean calls, user
    analyzers always run in a fresh state.

func NewBuiltin() *Builtin
    NewBuiltin creates the system adapter with embedded and lazily loaded user
    analyzers.

func NewEmbedded() *Builtin
    NewEmbedded creates an adapter with embedded analyzers only.

func NewWithUserDir(dir string) *Builtin
    NewWithUserDir creates an adapter loading user analyzers from dir.

func (b *Builtin) AnalysisKinds(language string) string
    AnalysisKinds returns the space-padded kinds accepted for language.

func (b *Builtin) Analyze(ctx context.Context, language, source string) ([]byte, error)
    Analyze runs the selected analyzer for language on source text.

func (b *Builtin) AnalyzerVersion() string
    AnalyzerVersion returns the metadata version including active user
    analyzers.

func (b *Builtin) ClassifyExtension(ext string) string
    ClassifyExtension returns the selected language for a lowercase file
    extension.

func (b *Builtin) Diagnostics() []string
    Diagnostics returns load diagnostics for rejected user analyzer files.

func (b *Builtin) Formats() string
    Formats returns the stored format list including user-declared languages.

func (b *Builtin) SnapshotAnalyzer() (analyze func(context.Context, string, string) ([]byte, error),
	classify, kinds func(string) string, version, formats string,
)
    SnapshotAnalyzer captures one analyzer generation for an index operation.
    The captured maps are immutable; embedded analyzers reuse state only after a
    complete reply, so an interrupted call never carries into the next file.

type Script struct {
	// Has unexported fields.
}
    Script is a compiled analyzer. Embedded analyzers reuse an initialized
    Lua state when the previous call completed normally; a call that fails,
    is cancelled or exceeds a limit discards its state. User analyzers and
    legacy chunks use a fresh Lua state for every call.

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

func (s *Script) AnalyzeLanguage(ctx context.Context, language, source string) ([]byte, error)
    AnalyzeLanguage runs the analyzer for a language declared by its descriptor.

