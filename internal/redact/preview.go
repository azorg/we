// File: "preview.go"

package redact

import "unicode"

// previewShortRunes is the maximum rune length that hides the trailing rune
// as well in PreviewValue.
const previewShortRunes = 4

// PreviewValue returns a masked hint for value: the first and last rune with
// the middle replaced by "***"; short values keep only the first rune. The
// result never contains the full raw value and is meant for interactive
// redaction prompts (BUG 0063).
func PreviewValue(value string) string {
	runes := []rune(value)
	if len(runes) == 0 {
		return ""
	}
	first := previewRune(runes[0])
	if len(runes) <= previewShortRunes {
		return first + "***"
	}
	return first + "***" + previewRune(runes[len(runes)-1])
}

func previewRune(r rune) string {
	if !unicode.IsPrint(r) || unicode.IsSpace(r) {
		return "?"
	}
	return string(r)
}

// EOF: "preview.go"
