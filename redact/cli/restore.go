// File: "restore.go"

package redactcli

import (
	"regexp"
	"sort"
	"strings"

	"github.com/azorg/we/pkg/redact"
)

var unresolvedPlaceholderRE = regexp.MustCompile(`__WE_[0-9a-fA-F]+_[A-Za-z0-9_.-]+_[0-9]+__`)

// tokenIndex is a longest-match token replacement index.
type tokenIndex struct {
	byFirst [256][]string
	tokens  map[string]string
}

// newTokenIndex builds a replacement index from vault entries.
func newTokenIndex(entries []redact.VaultEntry) *tokenIndex {
	idx := &tokenIndex{tokens: make(map[string]string, len(entries))}
	for _, entry := range entries {
		if entry.Token == "" {
			continue
		}
		if _, exists := idx.tokens[entry.Token]; exists {
			continue
		}
		idx.tokens[entry.Token] = entry.Source
		idx.byFirst[entry.Token[0]] = append(idx.byFirst[entry.Token[0]], entry.Token)
	}
	for b := range idx.byFirst {
		list := idx.byFirst[b]
		sort.Slice(list, func(i, j int) bool {
			if len(list[i]) != len(list[j]) {
				return len(list[i]) > len(list[j])
			}
			return list[i] < list[j]
		})
	}
	return idx
}

// replace restores known tokens with a single left-to-right scan, longest
// token first, so replacement text is never rescanned or corrupted.
func (idx *tokenIndex) replace(text string) string {
	if idx == nil || len(idx.tokens) == 0 || text == "" {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		matched := ""
		for _, token := range idx.byFirst[text[i]] {
			if len(token) > len(text)-i {
				continue
			}
			if strings.HasPrefix(text[i:], token) {
				matched = token
				break
			}
		}
		if matched != "" {
			b.WriteString(idx.tokens[matched])
			i += len(matched)
			continue
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

// restoreText restores known tokens and returns the count of unresolved
// placeholder-shaped tokens remaining.
func restoreText(text string, entries []redact.VaultEntry) (string, int) {
	idx := newTokenIndex(entries)
	out := idx.replace(text)
	unresolved := 0
	for _, match := range unresolvedPlaceholderRE.FindAllString(text, -1) {
		if _, ok := idx.tokens[match]; !ok {
			unresolved++
		}
	}
	return out, unresolved
}

// EOF: "restore.go"
