package handbook // import "github.com/azorg/we/internal/handbook"

Package handbook exposes the embedded bilingual we handbook: compact layer-1
topics (authored and generated reference), full layer-2 user manuals and term
aliases. It works offline without configuration.

FUNCTIONS

func Export(lang, format, versionInfo string) ([]byte, string)
    Export renders the full handbook in md or txt format.

func Full(lang, versionInfo string) string
    Full builds the complete handbook for lang (layer 1 + layer 2) with a
    deterministic header and table of contents.

func Languages() []string
    Languages returns the supported handbook languages in display order.

func ListMarkdown(lang string) string
    ListMarkdown renders the topic and document list as markdown for the TUI and
    CLI helpers.

func ManContent(lang, page string) (string, bool)
    ManContent returns the roff content of a man page for lang.

func ManPages(lang string) []string
    ManPages returns the available man page identifiers for lang.

func NormalizeLang(raw string) string
    NormalizeLang returns "ru" or "en" for recognized raw values, else "".

func PlainText(md string) string
    PlainText converts markdown to a readable plain-text form for export.

func ResolveLang(setting string) string
    ResolveLang resolves an explicit setting (auto/ru/en) with WE_LANG and
    locale fallback to "ru" or "en".

func SearchMarkdown(lang, query string, limit int) string
    SearchMarkdown renders search hits as markdown.

func Section(content, filter string) string
    section extracts markdown sections whose heading contains filter
    (case-insensitive); an empty filter returns content unchanged.

func SectionText(lang, id, filter string) string
    SectionText extracts a matching section from a topic or document, or "" when
    the filter does not match.

func Show(lang, id string) (string, bool)
    Show returns the markdown content of a topic or layer-2 document.


TYPES

type CLIFlag struct {
	// Name is the option name without leading dashes.
	Name string

	// Type is the option type label.
	Type string

	// Default is the default value text.
	Default string

	// Desc is the one-line description.
	Desc string
}
    CLIFlag describes one CLI option for the generated reference topic.

type CLIHelp struct {
	// Name is the command name ("we", "run", "config models", ...).
	Name string

	// Usage is the usage line.
	Usage string

	// Summary is the one-line summary.
	Summary string

	// Description is the detailed description.
	Description string

	// Commands lists subcommands as {name, summary}.
	Commands [][2]string

	// Env lists environment variables as {name, description}.
	Env [][2]string

	// Flags lists options.
	Flags []CLIFlag

	// Examples lists example invocations.
	Examples []string
}
    CLIHelp describes one CLI command or subcommand for the generated reference
    topic.

type Entry struct {
	// ID is the stable identifier.
	ID string

	// Title is the display title.
	Title string

	// Kind is "topic" or "doc".
	Kind string

	// Summary is a one-line description.
	Summary string
}
    Entry describes one handbook topic or layer-2 document.

func List(lang string) []Entry
    List returns all layer-1 topics and layer-2 documents for lang.

type Hit struct {
	// ID is the topic or document identifier.
	ID string

	// Title is the display title.
	Title string

	// Kind is "topic" or "doc".
	Kind string

	// Lines are matching plain-text lines.
	Lines []string
}
    Hit is one search result (topic or document).

func Search(lang, query string, limit int) []Hit
    Search searches layer-1 topics and layer-2 documents for query, expanding
    glossary aliases (for example "бинарь" -> "исполняемый файл").

type TUICommand struct {
	// Name is the slash command name.
	Name string

	// Category is the command category.
	Category string

	// Short is the one-line summary.
	Short string

	// Description is the detailed description.
	Description string

	// Usage is the usage line.
	Usage string

	// Args lists positional arguments as {name, description}.
	Args [][2]string

	// Examples lists example usages.
	Examples []string
}
    TUICommand describes one TUI slash command for the generated reference
    topic.

type Topic struct {
	// ID is the stable topic identifier.
	ID string

	// Title is the topic title.
	Title string

	// Summary is a one-line description.
	Summary string

	// Tags are search keywords.
	Tags []string

	// Content is the markdown body without front matter.
	Content string
}
    Topic is one layer-1 handbook topic.

func Topics(lang string) []Topic
    Topics returns the layer-1 topics for lang in display order.

