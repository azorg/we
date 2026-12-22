// File: "width.go"

package mermaid

import (
	"strings"

	"github.com/azorg/we/pkg/textwidth"
)

// cluster is one grapheme-like unit of display text paired with its width.
type cluster struct {
	// text is the cluster's source text.
	text string

	// width is the cluster's display width in cells.
	width int
}

// nextCluster uses the shared segmentation with the diagram canvas conventions:
// tabs are one space and explicit emoji presentation reserves two cells.
func nextCluster(s string) cluster {
	n, w := textwidth.Next(s)
	value := s[:n]
	switch {
	case value == "\t":
		w = 1
	case strings.ContainsRune(value, 0xfe0f):
		w = 2
	}
	return cluster{text: value, width: w}
}

// measured returns the clusters of s paired with their display widths.
func measured(s string) []cluster {
	var out []cluster
	for len(s) > 0 {
		c := nextCluster(s)
		out = append(out, c)
		s = s[len(c.text):]
	}
	return out
}

// stringWidth returns the display columns of s.
func stringWidth(s string) int {
	w := 0
	for len(s) > 0 {
		c := nextCluster(s)
		w += c.width
		s = s[len(c.text):]
	}
	return w
}

// EOF: "width.go"
