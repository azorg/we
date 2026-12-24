// File: "doc.go"

// Package latex renders a subset of LaTeX math as terminal-friendly Unicode
// text.
//
// The package is a Go port of the math renderer shipped with pi 1.10.0
// (@earendil-works/pi-tui 1.10.0, src/latex.ts, MIT License). Symbol tables,
// the parser and the two-dimensional layout of fractions, roots, matrices,
// scripts and operators follow the original so `we` produces the same text as
// pi for the same input (SPEC-T §5.13).
//
// Render returns ok=false when the source uses unsupported or malformed
// syntax, so callers fall back to the raw LaTeX source. Inputs are bounded:
// a source larger than a fixed byte budget, parser nesting deeper than a
// fixed limit, or output above a fixed line/byte budget also report ok=false.
//
// Provenance and license attribution: pi-tui 1.10.0, MIT License, Copyright
// (c) the pi authors; the port keeps the upstream symbol names and layout
// rules and adds only Go idioms and input bounds.
package latex

// EOF: "doc.go"
