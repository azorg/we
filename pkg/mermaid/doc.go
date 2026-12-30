// File: "doc.go"

// Package mermaid renders Mermaid diagram source as terminal-friendly
// Unicode box-drawing art.
//
// The package is a Go port of lovely-mermaid 1.10.0 (the TypeScript renderer
// shipped with pi 1.10.0, Apache License 2.0). It supports nine diagram
// families — flowchart/graph (including subgraphs), sequence, class, state,
// ER, pie, mindmap, timeline and gitGraph — plus the shared statement layer,
// canvas, labels, source box, class styles and ANSI theme. Cell geometry
// uses the shared textwidth package.
//
// Render is best-effort in every grammar: an unreadable statement is dropped
// and recorded in Art.Warnings, and a diagram over a size cap renders its
// prefix. Unsupported or empty input, oversized input and over-wide output
// report ok=false so callers fall back to the raw source; a horizontal
// graph-family diagram (LR/RL flowchart/graph, state, class, ER) that exceeds
// Options.Width is first re-laid out vertically (TD) and only falls back when
// the vertical art still does not fit.
//
// Provenance and license attribution: lovely-mermaid 1.10.0 (0.3.3),
// Apache License 2.0, Copyright 2023-2026 SpaceXAI, Copyright 2026 Alexey
// Zaytsev (see the upstream LICENSE); the port keeps the upstream module
// layout, parsing rules, layout geometry and output text, and adds Go idioms
// and bounded input/output limits.
package mermaid

// EOF: "doc.go"
