// File: "live_stream_cache_test.go"

package tui

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

// liveRenderedLines returns a joined view of the current transcript render.
func liveRenderedLines(s *session, width int) string {
	lines, _, _, _ := s.buildTranscriptData(width, false)
	return strings.Join(lines, "\n")
}

// measureLiveFrameAllocBytes renders frames while a live stream is active and
// returns the average bytes allocated per frame.
func measureLiveFrameAllocBytes(t *testing.T, s *session, frames int) uint64 {
	t.Helper()
	out := longSessionDevNull(t)
	s.renderRawAt(out, nil, 80, 24)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < frames; i++ {
		s.renderRawAt(out, nil, 80, 24)
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / uint64(frames)
}

// measureLiveDeltaAllocBytes rewrites the live tail and rebuilds the wrapped
// transcript, returning the average bytes allocated per update.
func measureLiveDeltaAllocBytes(s *session, width, updates int) uint64 {
	s.buildTranscriptData(width, false)
	s.streamSegments = nil
	s.streamText = ""
	s.appendStreamDelta(entryAssistant, "warmup")
	s.buildTranscriptData(width, false)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < updates; i++ {
		s.streamSegments = nil
		s.streamText = ""
		s.appendStreamDelta(entryAssistant, "live delta")
		s.buildTranscriptData(width, false)
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / uint64(updates)
}

// TestLongSessionLiveStreamCachedFrame pins the live-stream long-session
// performance contract: updating the Working spinner while stream text is
// unchanged must not re-copy the whole committed transcript.
func TestLongSessionLiveStreamCachedFrame(t *testing.T) {
	s := newLongSession(600)
	base, _, _, _ := s.buildTranscriptData(80, false)
	s.appendStreamDelta(entryAssistant, "live delta")
	withLive, _, _, _ := s.buildTranscriptData(80, false)
	if !strings.Contains(liveRenderedLines(s, 80), "live delta") {
		t.Fatal("live stream delta missing from cached render")
	}
	if len(withLive) <= len(base) {
		t.Fatalf("live stream added no rows: base=%d live=%d", len(base), len(withLive))
	}
	bytesPerFrame := measureLiveFrameAllocBytes(t, s, 30)
	if bytesPerFrame > 256*1024 {
		t.Fatalf("cached live-stream frame allocates %d bytes, want <= 262144 (base rows %d; old full copy was megabytes)", bytesPerFrame, len(base))
	}
	t.Logf("live-stream cached frame: baseRows=%d liveRows=%d bytes/frame=%d", len(base), len(withLive)-len(base), bytesPerFrame)
}

// TestLongSessionLiveDeltaDoesNotCopyBase checks that changing the live tail
// costs O(live tail), not O(committed transcript), so allocation bytes per
// delta stay flat as the session grows (BUG 0082 follow-up).
func TestLongSessionLiveDeltaDoesNotCopyBase(t *testing.T) {
	small := newLongSessionElements(402)
	large := newLongSessionElements(3202)
	smallBytes := measureLiveDeltaAllocBytes(small, 80, 40)
	largeBytes := measureLiveDeltaAllocBytes(large, 80, 40)
	if largeBytes > smallBytes*2+64*1024 {
		t.Fatalf("live delta allocation grows with session: 402 elements=%d bytes/update 3202 elements=%d bytes/update", smallBytes, largeBytes)
	}
	t.Logf("live delta update: 402 elements=%d bytes 3202 elements=%d bytes", smallBytes, largeBytes)
}

// TestLiveStreamCacheStaleness checks that the combined live cache follows
// live deltas, base appends and stream clear without stale rows.
func TestLiveStreamCacheStaleness(t *testing.T) {
	s := newTranscriptCacheSession()
	s.appendStreamDelta(entryAssistant, "old-delta")
	if got := liveRenderedLines(s, 100); !strings.Contains(got, "old-delta") {
		t.Fatal("initial live delta missing")
	}
	s.streamSegments = nil
	s.streamText = ""
	s.appendStreamDelta(entryAssistant, "new-delta")
	got := liveRenderedLines(s, 100)
	if !strings.Contains(got, "new-delta") || strings.Contains(got, "old-delta") {
		t.Fatalf("stale live delta survived cache update")
	}
	if _, _, _, starts1 := s.buildTranscriptData(100, false); len(starts1) == 0 {
		t.Fatal("user prompt starts missing with live stream")
	} else {
		_, _, _, starts2 := s.buildTranscriptData(100, false)
		if len(starts1) != len(starts2) || starts1[0] != starts2[0] {
			t.Fatalf("prompt starts changed across cached live renders: %v vs %v", starts1, starts2)
		}
	}
	s.appendElement(transcriptElement{Kind: entryService, Lines: []string{"fresh-element"}})
	got = liveRenderedLines(s, 100)
	if !strings.Contains(got, "fresh-element") || !strings.Contains(got, "new-delta") {
		t.Fatal("base append lost committed or live rows")
	}
	s.streamSegments = nil
	s.streamText = ""
	got = liveRenderedLines(s, 100)
	if strings.Contains(got, "new-delta") || !strings.Contains(got, "fresh-element") {
		t.Fatal("clearing live stream left stale rows")
	}
	_ = os.DevNull
}

// EOF: "live_stream_cache_test.go"
