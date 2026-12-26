// File: "transcript_cache_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func newTranscriptCacheSession() *session {
	cfg := config.Default()
	s := &session{cfg: cfg, rawMode: true, colors: true, opts: Options{WorkDir: "/tmp", Config: cfg}}
	for i := 0; i < 150; i++ {
		s.appendElement(transcriptElement{
			Kind: entryUser, Group: "user",
			Lines: []string{"You:", "> " + strings.Repeat("hello world ", 8)},
			Roles: []string{roleLabelUser, rolePlain},
		})
		s.appendElement(transcriptElement{
			Kind: entryAssistant, Group: "assistant",
			Lines: []string{strings.Repeat("answer with **bold** and `code` ", 3)},
		})
		s.appendToolElement(toolEntry{
			Name: "bash", Input: `{"command":"ls -la"}`,
			Output: strings.Repeat("output line\n", 20), Duration: 1234567,
		})
	}
	return s
}

func TestTranscriptRenderCacheAvoidsFullRewrap(t *testing.T) {
	s := newTranscriptCacheSession()
	// Prime the cache for the fixed viewport width.
	s.buildTranscriptData(100, false)
	allocs := testing.AllocsPerRun(10, func() {
		lines, groups, views, starts := s.buildTranscriptData(100, false)
		if len(lines) == 0 || len(groups) != len(lines) || len(views) != len(lines) || len(starts) == 0 {
			t.Fatalf("unexpected transcript shape lines=%d groups=%d views=%d starts=%d", len(lines), len(groups), len(views), len(starts))
		}
	})
	if allocs > 20 {
		t.Fatalf("cached transcript rebuild allocates %.0f objects per render, want <=20", allocs)
	}
}

func TestTranscriptRenderCacheInvalidatesOnMutations(t *testing.T) {
	s := newTranscriptCacheSession()
	before, _, _, _ := s.buildTranscriptData(100, false)
	beforeCount := len(before)

	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"fresh-element"}})
	afterCommit, _, _, _ := s.buildTranscriptData(100, false)
	if len(afterCommit) <= beforeCount || !containsLine(afterCommit, "fresh-element") {
		t.Fatalf("committed element missing from cached render: before=%d after=%d", beforeCount, len(afterCommit))
	}

	s.appendStreamDelta(entryAssistant, "live-delta")
	withLive, _, _, _ := s.buildTranscriptData(100, false)
	if !containsLine(withLive, "live-delta") {
		t.Fatalf("live stream delta missing from render")
	}

	s.toolExpanded = true
	expanded, _, _, _ := s.buildTranscriptData(100, false)
	if len(expanded) <= len(withLive) {
		t.Fatalf("tool expansion did not invalidate cached render: expanded=%d live=%d", len(expanded), len(withLive))
	}
}

func containsLine(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}

// EOF: "transcript_cache_test.go"
