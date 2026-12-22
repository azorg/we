package latex // import "github.com/azorg/we/pkg/latex"

Package latex renders a subset of LaTeX math as terminal-friendly Unicode text.

The package is a Go port of the math renderer shipped with pi 1.10.0
(@earendil-works/pi-tui 1.10.0, src/latex.ts, MIT License). Symbol tables,
the parser and the two-dimensional layout of fractions, roots, matrices, scripts
and operators follow the original so `we` produces the same text as pi for the
same input (SPEC-T §5.13).

Render returns ok=false when the source uses unsupported or malformed syntax,
so callers fall back to the raw LaTeX source. Inputs are bounded: a source
larger than a fixed byte budget, parser nesting deeper than a fixed limit,
or output above a fixed line/byte budget also report ok=false.

Provenance and license attribution: pi-tui 1.10.0, MIT License, Copyright (c)
the pi authors; the port keeps the upstream symbol names and layout rules and
adds only Go idioms and input bounds.

FUNCTIONS

func Render(source string, opts Options) (string, bool)
    Render converts one LaTeX math expression into terminal-friendly Unicode
    text. It returns ok=false when the source uses unsupported or malformed
    syntax or exceeds the package input or output bounds; callers then fall back
    to the raw LaTeX source.

    The renderer is deterministic and does not touch the terminal: the result
    contains plain Unicode text with '\n' between lines and no ANSI escapes.

func RuneWidth(r rune) int
    RuneWidth measures a single rune using the terminal cell policy.

func VisibleWidth(s string) int
    VisibleWidth measures plain math layout text in terminal cells.


TYPES

type Options struct {
	// Display selects display-math layout: fractions stack, operator limits
	// move above and below the operator, and multi-line layouts are aligned.
	Display bool
}
    Options configures one Render call.

