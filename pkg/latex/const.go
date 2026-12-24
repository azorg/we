// File: "const.go"

package latex

// Internal sentinel runes and input bounds of the renderer.
const (
	// namedOperatorStart opens a named operator (sin, log, ...) until
	// normalizeOutput inserts its spacing.
	namedOperatorStart = "\U000F0004"

	// namedOperatorEnd closes a named operator.
	namedOperatorEnd = "\U000F0005"

	// layoutMarkerStart opens a layout node marker in the rendered text.
	layoutMarkerStart = "\U000F0000"

	// layoutMarkerEnd closes a layout node marker.
	layoutMarkerEnd = "\U000F0001"

	// protectedSpace pads matrix and cases cells without being collapsed.
	protectedSpace = "\U000F0002"

	// negativeSpace marks a negative spacing command (\!) that trims the
	// preceding output.
	negativeSpace = "\x00"
)

// Input and output bounds. pi-tui has no limits; `we` caps the work so hostile
// or accidental input falls back to the raw source instead of hanging or
// allocating without bound (safe-go).
const (
	// maxSourceBytes bounds the LaTeX source accepted by Render.
	maxSourceBytes = 16 << 10

	// maxDepth bounds recursive parser and layout nesting.
	maxDepth = 64

	// maxNodes bounds the layout nodes allocated per Render call.
	maxNodes = 512

	// maxOutputLines bounds the rendered output line count.
	maxOutputLines = 256

	// maxOutputBytes bounds the rendered output size.
	maxOutputBytes = 32 << 10
)

// EOF: "const.go"
