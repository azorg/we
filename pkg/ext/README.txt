package ext // import "github.com/azorg/we/pkg/ext"


FUNCTIONS

func DescriptionText(d any) string
    DescriptionText returns a readable description (string or {ru,en}).

func ExpandPrompt(content, args string) string
    ExpandPrompt substitutes $ARGUMENTS and $1..$N placeholders.

func Install(packPath, destRoot string, overwrite bool) (Info, Manifest, error)
    Install verifies and extracts a .we-pack into destRoot/<name> without
    executing its contents. Existing destination requires overwrite=true.

func Lint(dir string) (Manifest, []Diagnostic, error)
    Lint validates the manifest and entry file in dir.

func ManifestPath(dir string) string
    ManifestPath returns the manifest path in dir (YAML default, JSON second).

func New(baseDir, name, runtime string) (string, error)
    New scaffolds a new extension directory with manifest, entry and README.

func ParseFrontmatter(text string) (map[string]string, string, error)
    ParseFrontmatter splits optional YAML-like frontmatter (--- ... ---) from
    markdown content and returns simple key:value fields.

func Runtimes() []string
    Runtimes lists supported extension runtimes.


TYPES

type Diagnostic struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}
    Diagnostic is one lint/validation message.

func Validate(m Manifest) []Diagnostic
    Validate checks manifest fields and permission safety (deny-by-default).

type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Runtime   string `json:"runtime"`
	Path      string `json:"path"`
	Valid     bool   `json:"valid"`
	Entry     string `json:"entry,omitempty"`
	ErrorText string `json:"error,omitempty"`
}
    Info describes a discovered extension.

func List(roots ...string) []Info
    List discovers extensions in roots (directories containing
    manifest.yaml/json).

type Manifest struct {
	// Name is the extension identifier.
	Name string `yaml:"name" json:"name"`
	// Version is the SemVer version.
	Version string `yaml:"version" json:"version"`
	// APIVersion must be "1".
	APIVersion string `yaml:"api_version" json:"api_version"`
	// Runtime is prompt, lua, go, python, mcp, or skill.
	Runtime string `yaml:"runtime" json:"runtime"`
	// Description is a string or {ru,en} mapping.
	Description any `yaml:"description,omitempty" json:"description,omitempty"`
	// Entry is the entry file relative to the extension directory.
	Entry string `yaml:"entry,omitempty" json:"entry,omitempty"`
	// Permissions lists explicit capabilities (default deny).
	Permissions map[string]any `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	// Provides lists tools/commands/hooks/providers.
	Provides map[string]any `yaml:"provides,omitempty" json:"provides,omitempty"`
	// Flags lists registered long flags.
	Flags []string `yaml:"flags,omitempty" json:"flags,omitempty"`
}
    Manifest is the extension manifest (manifest.yaml|json).

func LoadManifest(path string) (Manifest, error)
    LoadManifest reads a manifest.yaml|json file.

func Pack(dir, outPath string) (string, Manifest, error)
    Pack writes a .we-pack (tar.gz) with manifest, files and MANIFEST.sha256.

type Prompt struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Path    string `json:"path"`
}
    Prompt is a loaded markdown prompt template (/name).

func LoadPrompts(roots ...string) []Prompt
    LoadPrompts discovers markdown prompt templates under roots/*.md.

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Content     string `json:"content"`
	Path        string `json:"path"`
}
    Skill is a loaded SKILL.md resource.

func LoadSkills(roots ...string) []Skill
    LoadSkills discovers SKILL.md files under roots/<name>/SKILL.md and
    root/<name>.md? (skills are directories with SKILL.md). Sorted by name.

