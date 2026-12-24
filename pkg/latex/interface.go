// File: "interface.go"

package latex

// Options configures one Render call.
type Options struct {
	// Display selects display-math layout: fractions stack, operator limits
	// move above and below the operator, and multi-line layouts are aligned.
	Display bool
}

// Render converts one LaTeX math expression into terminal-friendly Unicode
// text. It returns ok=false when the source uses unsupported or malformed
// syntax or exceeds the package input or output bounds; callers then fall
// back to the raw LaTeX source.
//
// The renderer is deterministic and does not touch the terminal: the result
// contains plain Unicode text with '\n' between lines and no ANSI escapes.
func Render(source string, opts Options) (string, bool) {
	return render(source, opts)
}

// EOF: "interface.go"
