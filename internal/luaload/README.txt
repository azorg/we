package luaload // import "github.com/azorg/we/internal/luaload"

Package luaload provides the sandboxed require loader for in-process Lua
extensions (SPEC REQ-EXT-075).

Modules resolve only inside the extension directory: names are relative
slash-separated segments of [A-Za-z0-9_-], files are opened through an os.Root
handle and must be regular files (symlinks are refused), each module and the
total loaded size are bounded, the number of modules and the require nesting
depth are bounded, circular dependencies are rejected and loaded modules are
cached for the runtime lifetime. No bytecode, no paths outside the extension
directory and no filesystem APIs beyond this loader are exposed to the Lua
environment.

Package luaload installs the sandboxed require loader for in-process Lua
extensions. Modules resolve only inside the extension directory through an
os.Root handle, regular files only (symlinks are refused), with per-module,
total size, module count and nesting limits and cycle detection.

CONSTANTS

const (
	// DefaultMaxModuleBytes bounds one required Lua module file.
	DefaultMaxModuleBytes = 1 << 20

	// DefaultMaxTotalBytes bounds the sum of all required modules per runtime.
	DefaultMaxTotalBytes = 4 << 20

	// DefaultMaxModules bounds the number of distinct required modules.
	DefaultMaxModules = 64

	// DefaultMaxDepth bounds nested require calls.
	DefaultMaxDepth = 8
)
    Limits applied when Options leaves a field unset.


FUNCTIONS

func Install(L *lua.LState, opts Options) error
    Install registers the sandboxed require global in L. It fails closed when
    the extension directory is unusable, so a misconfigured runtime never gets a
    loader that could resolve paths elsewhere.

func New(dir string, opts Options) func(*lua.LState) int
    New returns the sandboxed require entry point for one extension directory.
    A loader with an empty directory fails closed on the first require call with
    a structured Lua error instead of reading anywhere.

func ValidateModuleName(name string) (string, error)
    ValidateModuleName validates one require name and returns its normalized
    form without the optional .lua suffix. Only relative slash-separated names
    of [A-Za-z0-9_-] segments are accepted.


TYPES

type Options struct {
	// Dir is the extension directory; modules never resolve outside it.
	Dir string

	// MaxModuleBytes bounds one module file; zero selects DefaultMaxModuleBytes.
	MaxModuleBytes int

	// MaxTotalBytes bounds the loaded modules per runtime; zero selects
	// DefaultMaxTotalBytes.
	MaxTotalBytes int

	// MaxModules bounds the number of loaded modules; zero selects
	// DefaultMaxModules.
	MaxModules int

	// MaxDepth bounds require nesting; zero selects DefaultMaxDepth.
	MaxDepth int
}
    Options configures one sandboxed module loader.

func (o Options) Normalize() (Options, error)
    Normalize fills unset limits with their defaults and validates the
    directory.

