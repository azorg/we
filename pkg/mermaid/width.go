// File: "width.go"

package mermaid

import "unicode"

// cluster is one grapheme-like unit of display text paired with its width.
type cluster struct {
	// text is the cluster's source text.
	text string

	// width is the cluster's display width in cells.
	width int
}

// codePointWidth returns the display width of a single code point from the
// generated table.
func codePointWidth(cp rune) int {
	lo := 0
	hi := len(widths) - 1
	for lo <= hi {
		mid := (lo + hi) >> 1
		run := widths[mid]
		if cp < run.lo {
			hi = mid - 1
		} else if cp > run.hi {
			lo = mid + 1
		} else {
			return run.width
		}
	}
	return 1
}

// isRegionalIndicator reports whether r is a regional indicator symbol.
func isRegionalIndicator(r rune) bool {
	return r >= 0x1f1e6 && r <= 0x1f1ff
}

// isExtend reports whether r attaches to the preceding cluster (combining
// marks, variation selectors, format controls, skin tone modifiers and ZWJ).
func isExtend(r rune) bool {
	if r == 0xfe0f || r == 0xfe0e || r == 0x200d {
		return true
	}
	if r >= 0x1f3fb && r <= 0x1f3ff {
		return true
	}
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r)
}

// clusterWidth measures a cluster, taking the widest code point and forcing
// two cells for an emoji presentation selector or a regional indicator pair.
func clusterWidth(text string) int {
	w := 0
	vs16 := false
	regional := 0
	for _, r := range text {
		if r == 0xfe0f {
			vs16 = true
		}
		if isRegionalIndicator(r) {
			regional++
		}
		if cw := codePointWidth(r); cw > w {
			w = cw
		}
	}
	if vs16 || regional >= 2 {
		return 2
	}
	return w
}

// splitClusters splits s into display clusters approximating UAX #29: base
// code points absorb following combining/format marks and join across ZWJ,
// variation selectors and regional indicator pairs.
func splitClusters(s string) []cluster {
	if s == "" {
		return nil
	}
	out := make([]cluster, 0, len(s))
	var b []rune
	joinNext := false
	flush := func() {
		if len(b) == 0 {
			return
		}
		text := string(b)
		out = append(out, cluster{text: text, width: clusterWidth(text)})
		b = b[:0]
	}
	for _, r := range s {
		if len(b) > 0 {
			if joinNext || isExtend(r) {
				b = append(b, r)
				joinNext = r == 0x200d
				// A regional indicator pair is one cluster; a third starts new.
				if isRegionalIndicator(r) && len(b) > 2 {
					last := []rune(string(b))
					if isRegionalIndicator(last[len(last)-2]) && isRegionalIndicator(r) {
						// Count regional indicators in the buffer.
						count := 0
						for _, x := range b {
							if isRegionalIndicator(x) {
								count++
							}
						}
						if count > 2 {
							prev := string(b[:len(b)-1])
							b = b[:0]
							out = append(out, cluster{text: prev, width: clusterWidth(prev)})
							b = append(b, r)
						}
					}
				}
				continue
			}
			// Two adjacent regional indicators pair up.
			if isRegionalIndicator(r) {
				regional := 0
				for _, x := range b {
					if isRegionalIndicator(x) {
						regional++
					}
				}
				if regional == 1 {
					b = append(b, r)
					continue
				}
			}
		}
		flush()
		b = append(b, r)
		joinNext = r == 0x200d
	}
	flush()
	return out
}

// measured returns the clusters of s paired with their display widths.
func measured(s string) []cluster {
	return splitClusters(s)
}

// stringWidth returns the display columns of s.
func stringWidth(s string) int {
	w := 0
	for _, c := range splitClusters(s) {
		w += c.width
	}
	return w
}

// EOF: "width.go"
