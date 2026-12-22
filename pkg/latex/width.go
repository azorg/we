// File: "width.go"

package latex

import "github.com/azorg/we/pkg/textwidth"

// RuneWidth measures a single rune using the terminal cell policy.
func RuneWidth(r rune) int { return textwidth.RuneWidth(r) }

// VisibleWidth measures plain math layout text in terminal cells.
func VisibleWidth(s string) int { return textwidth.Width(s) }

// EOF: "width.go"
