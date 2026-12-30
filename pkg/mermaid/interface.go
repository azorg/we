// File: "interface.go"

package mermaid

import "strings"

// Render bounds (safe-go): hostile input is rejected or truncated instead of
// allocating or looping without bound.
const (
	// maxSourceBytes bounds the source accepted by Render and SourceBox.
	maxSourceBytes = 64 << 10

	// maxSourceBoxLines bounds the source lines drawn by SourceBox.
	maxSourceBoxLines = 512

	// maxOutputLines bounds the rendered output line count.
	maxOutputLines = 4096

	// maxOutputBytes bounds the rendered output size.
	maxOutputBytes = 2 << 20
)

// Art is one rendered diagram.
type Art struct {
	// Plain holds the display rows right-trimmed of trailing spaces.
	Plain []string

	// Styled holds the role spans of each row parallel to Plain.
	Styled [][]Span

	// Width is the display columns the widest row needs.
	Width int

	// Kind is the diagram family name, e.g. "flowchart" (empty for SourceBox).
	Kind string

	// Warnings lists dropped statements and cap truncations.
	Warnings []string

	// ClassDefs holds parsed `classDef` declarations per class name.
	ClassDefs map[string]map[string]string
}

// Options configures one Render call.
type Options struct {
	// Width, when positive, is the available display width in cells: a
	// rendered diagram wider than Width first retries horizontal graph-family
	// layouts (LR/RL) in a vertical (TD) layout; if the result still does not
	// fit, it reports ok=false so callers fall back to the raw source. Zero
	// disables the width check.
	Width int
}

// assembleArt converts a rendered canvas into Art, prepending the frontmatter
// title when present and enforcing the output bounds and width limit.
func assembleArt(src, kind string, canvas *Canvas, warnings []string, classDefs map[string]map[string]string, opts Options) (Art, bool) {
	lines := canvas.toLines()
	width := lines.width
	plain := lines.plain
	styled := lines.styled
	if title := frontmatterTitle(src); title != nil {
		tw := stringWidth(*title)
		if tw > width {
			width = tw
		}
		pad := strings.Repeat(" ", (width-tw)/2)
		plain = append([]string{pad + *title, ""}, plain...)
		var row []Span
		if pad == "" {
			row = []Span{{Text: *title, Role: RoleTitle}}
		} else {
			row = []Span{{Text: pad, Role: RoleNone}, {Text: *title, Role: RoleTitle}}
		}
		styled = append([][]Span{row, {}}, styled...)
	}
	if len(plain) > maxOutputLines {
		return Art{}, false
	}
	total := 0
	for _, line := range plain {
		total += len(line)
	}
	if total > maxOutputBytes {
		return Art{}, false
	}
	if opts.Width > 0 && width > opts.Width {
		return Art{}, false
	}
	if classDefs == nil {
		classDefs = map[string]map[string]string{}
	}
	return Art{
		Plain: plain, Styled: styled, Width: width, Kind: kind,
		Warnings: warnings, ClassDefs: classDefs,
	}, true
}

// Render converts Mermaid diagram source into Unicode art. It returns
// ok=false for empty input, an unsupported diagram type, a source in which
// nothing parsed, input or output over the package bounds, or (with
// Options.Width > 0) an art wider than Width after an automatic vertical
// re-layout of an over-wide horizontal graph-family diagram.
func Render(src string, opts Options) (Art, bool) {
	src = stripControls(src)
	if strings.TrimSpace(src) == "" || len(src) > maxSourceBytes {
		return Art{}, false
	}
	spec := diagramFor(src)
	if spec == nil {
		return Art{}, false
	}
	canvas, warnings, classDefs, ok := spec.render(src)
	if !ok || canvas == nil {
		return Art{}, false
	}
	art, ok := assembleArt(src, spec.kind, canvas, warnings, classDefs, opts)
	if ok {
		return art, true
	}
	if opts.Width <= 0 || canvas.toLines().width <= opts.Width {
		return Art{}, false
	}
	canvas, warnings, classDefs, ok = renderVertical(src)
	if !ok || canvas == nil {
		return Art{}, false
	}
	return assembleArt(src, spec.kind, canvas, warnings, classDefs, opts)
}

// EOF: "interface.go"
