// File: "wrap.go"

package markdown

import "github.com/azorg/we/pkg/textwidth"

// Wrap splits styled text at word and Unicode boundaries in terminal cells.
func Wrap(s string, width int) []string { return textwidth.Wrap(s, width) }

// EOF: "wrap.go"
