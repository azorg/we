// File: "types.go"

package handbook

// CLIFlag describes one CLI option for the generated reference topic.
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

// CLIHelp describes one CLI command or subcommand for the generated
// reference topic.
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

// TUICommand describes one TUI slash command for the generated reference
// topic.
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

// Topic is one layer-1 handbook topic.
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

// Entry describes one handbook topic or layer-2 document.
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

// Hit is one search result (topic or document).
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

// EOF: "types.go"
