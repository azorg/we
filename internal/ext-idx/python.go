// File: "python.go"

package idxlua

import _ "embed"

//go:embed idx-python.lua
var pythonSource string

// NewPython compiles the embedded Python source analyzer without reading the workspace.
// It extracts classes, functions and methods from UTF-8 text with LF or CRLF
// line endings. It is not a syntax checker: it does not validate expressions,
// recover past a detected structural break, normalize identifiers, or emit
// imports and assignments. Partial replies contain only closed ranges.
func NewPython() (*Script, error) {
	return loadEmbedded(pythonSource, "idx-python.lua", "python")
}

// EOF: "python.go"
