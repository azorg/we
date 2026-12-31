package idxmaps // import "github.com/azorg/we/internal/idxmaps"

Package idxmaps renders the static workspace index maps (PACKAGES.txt, DOCS.txt
and README.txt) from a repository tree without depending on the SQLite workspace
index.

The generation policy matches the workspace index: the same skipped directories,
generated artifacts, secret-like file names and symlinks are excluded.
Rendering is deterministic except for the volatile commit/build header line,
which Check ignores so only real drift fails (SPEC REQ-IDX-007).

FUNCTIONS

func Check(root string) ([]string, error)
    Check compares the static maps rendered from the tree at root with the
    map files on disk and returns one "<map path>: <reason>" line per drifted
    or missing map file. The volatile commit/build header line is ignored;
    nothing is written.

func MapsDir(root string) string
    MapsDir returns the static index maps directory under root.

func Write(root string) error
    Write renders and writes the static maps of the workspace at root.


TYPES

type Maps struct {
	Packages string
	Docs     string
	Readme   string
}
    Maps holds the rendered static index maps of a workspace.

func Render(root string) (Maps, error)
    Render renders the static maps of the workspace at root without writing
    files.

