package redactcli // import "github.com/azorg/we/redact/cli"

Package redactcli implements the redact command: a local reversible text and
Markdown redaction filter using the shared pkg/redact engine, the same redaction
configuration as We Extend (we), a human-readable YAML dictionary with JSON
fallback, opt-in Markdown rendering via --render, two-tier help and xlog logging
to stderr by default.

CONSTANTS

const MaxDictionaryBytes = 64 << 20
    MaxDictionaryBytes bounds one dictionary file read.

const MaxInputBytes = 64 << 20
    MaxInputBytes bounds the total input read by one invocation.


FUNCTIONS

func Main(args []string, streams IO) int
    Main runs the redact command dispatcher and returns a process exit code.


TYPES

type IO struct {
	// Stdin is the input stream.
	Stdin io.Reader

	// Stdout is the output stream.
	Stdout io.Writer

	// Stderr is the diagnostic stream.
	Stderr io.Writer
}
    IO carries standard streams for testable CLI execution.

