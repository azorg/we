// File: "ext_completion.go"

package tui

import (
	"strings"
	"time"

	"github.com/azorg/we/pkg/ext"
)

const (
	// extensionCompletionTTL bounds reuse of one dynamic completion result.
	extensionCompletionTTL = 5 * time.Second

	// extensionCompletionCacheLimit bounds cached completion queries.
	extensionCompletionCacheLimit = 64
)

// extCompletionEntry caches one extension command completion result.
type extCompletionEntry struct {
	items []completionItem
	at    time.Time
}

// extensionCommandCompletions runs one dynamic completion callback with a
// short-lived cache keyed by command and prior arguments; the caller filters
// candidates by the current prefix.
func (s *session) extensionCommandCompletions(name string, fn func([]string, string) []ext.CommandCompletion, prior []string, prefix string) []completionItem {
	key := name + "\x00" + strings.Join(prior, "\x00") + "\x00" + prefix
	s.extCompletionMu.Lock()
	if entry, ok := s.extCompletionCache[key]; ok && time.Since(entry.at) < extensionCompletionTTL {
		items := append([]completionItem(nil), entry.items...)
		s.extCompletionMu.Unlock()
		return items
	}
	s.extCompletionMu.Unlock()
	raw := fn(append([]string(nil), prior...), prefix)
	items := make([]completionItem, 0, len(raw))
	for _, c := range raw {
		if strings.TrimSpace(c.Name) == "" {
			continue
		}
		items = append(items, commandItem(c.Name, c.Description))
	}
	s.extCompletionMu.Lock()
	if s.extCompletionCache == nil || len(s.extCompletionCache) >= extensionCompletionCacheLimit {
		s.extCompletionCache = make(map[string]extCompletionEntry)
	}
	s.extCompletionCache[key] = extCompletionEntry{items: append([]completionItem(nil), items...), at: time.Now()}
	s.extCompletionMu.Unlock()
	return items
}

// invalidateExtensionCompletions drops cached completion results after a command.
func (s *session) invalidateExtensionCompletions() {
	s.extCompletionMu.Lock()
	s.extCompletionCache = nil
	s.extCompletionMu.Unlock()
}

// EOF: "ext_completion.go"
