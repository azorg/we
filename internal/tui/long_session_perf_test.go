// File: "long_session_perf_test.go"

package tui

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
)

// longSessionTurns is the number of user/assistant exchanges used by the
// budget test to model a very long session (TD-027: 5k-20k rendered rows).
// One turn contributes a user prompt (2 rows), an assistant markdown answer
// and a tool block whose preview is bounded by output.preview-lines.
const longSessionTurns = 600

// longSessionBenchTurns is the size of the benchmarked very long session
// (about 21k rendered rows); it is larger than the budget test so the
// reported per-op numbers describe the worst realistic case.
const longSessionBenchTurns = 1200

// longSessionBudget bounds the measured work generously so the test catches
// order-of-magnitude regressions (for example losing the transcript cache)
// without flaking on a loaded CI machine.
const (
	// longSessionWrapBudget bounds the cold wrap of the whole transcript.
	longSessionWrapBudget = 20 * time.Second

	// longSessionFrameBudget bounds the mean cost of one cached 80x24 frame.
	longSessionFrameBudget = 250 * time.Millisecond

	// longSessionAppendBudget bounds the whole append pass of the session.
	// It was tightened after BUG 0082 (from 60s): appends are incremental
	// per element, so 600 turns stay in the low milliseconds.
	longSessionAppendBudget = 1 * time.Second

	// longSessionFrameAllocs bounds allocations of one cached frame.
	longSessionFrameAllocs = 4000
)

// newLongSession builds a long transcript session with turns exchanges.
func newLongSession(turns int) *session {
	th, _ := LookupTheme("dark")
	cfg := config.Default()
	s := &session{
		cfg: cfg, mode: core.PermissionChat, modelRef: "local/m", themeName: "dark", theme: th,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp/we-long-session"},
	}
	for i := 0; i < turns; i++ {
		s.appendElement(transcriptElement{
			Kind: entryUser, Group: "user",
			Lines: []string{"You:", fmt.Sprintf("> prompt %d: %s", i, strings.Repeat("detail ", 12))},
			Roles: []string{roleLabelUser, rolePlain},
		})
		s.appendElement(transcriptElement{
			Kind:  entryAssistant,
			Group: "assistant",
			Lines: []string{fmt.Sprintf("answer %d with **bold**, `code` and a list:\n- item one\n- item two\n%s", i, strings.Repeat("wrapped text ", 10))},
		})
		s.appendToolElement(toolEntry{
			Name: "bash", Input: `{"command":"ls -la"}`,
			Output: strings.Repeat("output line\n", 20), Duration: 1234567,
		})
	}
	return s
}

// newLongSessionElements builds a session with exactly n elements shaped like
// newLongSession (user, assistant and tool elements per turn).
func newLongSessionElements(n int) *session {
	s := newLongSession(0)
	for i := 0; len(s.elements) < n; i++ {
		s.appendElement(transcriptElement{
			Kind: entryUser, Group: "user",
			Lines: []string{"You:", fmt.Sprintf("> prompt %d: %s", i, strings.Repeat("detail ", 12))},
			Roles: []string{roleLabelUser, rolePlain},
		})
		if len(s.elements) >= n {
			break
		}
		s.appendElement(transcriptElement{
			Kind:  entryAssistant,
			Group: "assistant",
			Lines: []string{fmt.Sprintf("answer %d with **bold**, `code` and a list:\n- item one\n- item two\n%s", i, strings.Repeat("wrapped text ", 10))},
		})
		if len(s.elements) >= n {
			break
		}
		s.appendToolElement(toolEntry{
			Name: "bash", Input: `{"command":"ls -la"}`,
			Output: strings.Repeat("output line\n", 20), Duration: 1234567,
		})
	}
	return s
}

// longSessionAppendAllocs returns the allocation count of one appendElement.
// It is O(element length) when appends are incremental and O(session length)
// when the flat mirror is rebuilt per append, which makes it a deterministic
// scaling probe (BUG 0082).
func longSessionAppendAllocs(elements int) float64 {
	s := newLongSessionElements(elements)
	return testing.AllocsPerRun(10, func() {
		s.appendElement(transcriptElement{
			Kind: entryService, Lines: []string{"service line"},
			Roles: []string{rolePlain},
		})
	})
}

// longSessionAppendCost returns the best mean appendElement duration over
// three rounds of appends appends.
func longSessionAppendCost(elements, appends int) time.Duration {
	s := newLongSessionElements(elements)
	best := time.Duration(math.MaxInt64)
	for round := 0; round < 3; round++ {
		start := time.Now()
		for i := 0; i < appends; i++ {
			s.appendElement(transcriptElement{
				Kind: entryService, Lines: []string{"service line"},
				Roles: []string{rolePlain},
			})
		}
		if mean := time.Since(start) / time.Duration(appends); mean < best {
			best = mean
		}
	}
	return best
}

// TestLongSessionAppendScaling pins BUG 0082: appending one element must not
// cost work proportional to the session length. The allocation check is exact
// and deterministic; the timing ratio is a generous order-of-magnitude guard
// (a quadratic mirror grows ~9x between 402 and 3202 elements).
func TestLongSessionAppendScaling(t *testing.T) {
	const (
		smallElements = 402
		largeElements = 3202
		// A long append window smooths per-round scheduler and GC jitter:
		// with 200 appends a single ~100µs stall pushed the timing ratio
		// past 4 (BUG 0127) even though allocations stayed constant.
		appends = 20000
	)
	allocSmall := longSessionAppendAllocs(smallElements)
	allocLarge := longSessionAppendAllocs(largeElements)
	if allocSmall > 24 || allocLarge > 24 || allocLarge > allocSmall+8 {
		t.Fatalf("append allocations grow with session size: %d elements=%.0f %d elements=%.0f, want both <=24 and constant",
			smallElements, allocSmall, largeElements, allocLarge)
	}
	small := longSessionAppendCost(smallElements, appends)
	large := longSessionAppendCost(largeElements, appends)
	ratio := float64(large) / float64(small)
	t.Logf("append scaling: %d elements=%s/append %d elements=%s/append ratio=%.2f allocs=%0.f/%0.f",
		smallElements, small.Round(time.Nanosecond), largeElements, large.Round(time.Nanosecond), ratio, allocSmall, allocLarge)
	if ratio > 4 {
		t.Fatalf("append cost grows with session size: %d elements=%s %d elements=%s ratio=%.2f, want <=4",
			smallElements, small, largeElements, large, ratio)
	}
}

// longSessionDevNull returns a discard file for frame renders that measures
// the renderer instead of the disk.
func longSessionDevNull(t *testing.T) *os.File {
	t.Helper()
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// TestLongSessionRenderBudget pins the long-session behaviour of TD-027: a
// very long transcript (thousands of rows) must stay responsive to redraw and
// scroll, the typed transcript cache must prevent a full re-wrap per frame,
// and memory must stay bounded. Measured numbers are logged for the QA
// protocol.
func TestLongSessionRenderBudget(t *testing.T) {
	start := time.Now()
	s := newLongSession(longSessionTurns)
	appendDur := time.Since(start)
	if appendDur > longSessionAppendBudget {
		t.Fatalf("long-session append of %d turns took %s, budget %s", longSessionTurns, appendDur, longSessionAppendBudget)
	}

	out := longSessionDevNull(t)

	wrapStart := time.Now()
	lines, groups, views, starts := s.buildTranscriptData(80, false)
	wrapDur := time.Since(wrapStart)
	if wrapDur > longSessionWrapBudget {
		t.Fatalf("cold transcript wrap took %s, budget %s", wrapDur, longSessionWrapBudget)
	}
	if len(lines) < 5000 {
		t.Fatalf("long session rendered only %d rows, want >=5000 (5k-20k range)", len(lines))
	}
	if len(groups) != len(lines) || len(views) != len(lines) || len(starts) == 0 {
		t.Fatalf("unexpected transcript shape lines=%d groups=%d views=%d starts=%d", len(lines), len(groups), len(views), len(starts))
	}

	var mem runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&mem)
	heapAfterWrap := mem.HeapAlloc

	// Cached frames: the cache is primed above, so a redraw must not re-wrap.
	s.renderRawAt(out, nil, 80, 24)
	frames := 40
	frameStart := time.Now()
	for i := 0; i < frames; i++ {
		s.scroll = i * 3
		s.renderRawAt(out, nil, 80, 24)
	}
	frameDur := time.Since(frameStart) / time.Duration(frames)
	if frameDur > longSessionFrameBudget {
		t.Fatalf("cached 80x24 frame mean %s, budget %s", frameDur, longSessionFrameBudget)
	}

	allocs := testing.AllocsPerRun(5, func() {
		s.scroll = 0
		s.renderRawAt(out, nil, 80, 24)
	})
	if allocs > longSessionFrameAllocs {
		t.Fatalf("cached frame allocates %.0f objects, budget %d", allocs, longSessionFrameAllocs)
	}

	// Scroll to the end and back: the viewport cost must stay flat.
	scrollStart := time.Now()
	for i := 0; i < frames; i++ {
		s.scroll = len(lines) - 24
		s.renderRawAt(out, nil, 80, 24)
		s.scroll = 0
		s.renderRawAt(out, nil, 80, 24)
	}
	scrollDur := time.Since(scrollStart) / time.Duration(2*frames)

	t.Logf("long session: turns=%d rows=%d heap=%.1fMiB append=%s coldWrap=%s frameMean=%s scrollStep=%s allocs/frame=%.0f",
		longSessionTurns, len(lines), float64(heapAfterWrap)/(1<<20), appendDur.Round(time.Millisecond),
		wrapDur.Round(time.Millisecond), frameDur.Round(time.Microsecond), scrollDur.Round(time.Microsecond), allocs)
}

// TestLongSessionSlowTerminalNoHang pins the slow-terminal behaviour of
// TD-027 without a real slow SSH line: the frame stream goes through a pipe
// whose reader drains 4 KiB at a time, and the reader is then closed to model
// a vanished terminal. Rendering must not hang, panic or block forever, and a
// closed terminal must be dropped silently (REQ-TUI-011 best-effort output).
func TestLongSessionSlowTerminalNoHang(t *testing.T) {
	s := newLongSession(60)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	done := make(chan int64, 1)
	go func() {
		var total int64
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			total += int64(n)
			if err != nil {
				done <- total
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()

	renderDone := make(chan struct{})
	go func() {
		for i := 0; i < 30; i++ {
			s.scroll = i
			s.renderRawAt(w, nil, 80, 24)
		}
		close(renderDone)
	}()
	select {
	case <-renderDone:
	case <-time.After(20 * time.Second):
		_ = r.Close()
		_ = w.Close()
		t.Fatal("render blocked on a slow terminal reader")
	}
	_ = r.Close()
	// A vanished terminal must not abort or block the next render.
	closed := make(chan struct{})
	go func() {
		s.renderRawAt(w, nil, 80, 24)
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		_ = w.Close()
		t.Fatal("render blocked after the terminal disappeared")
	}
	_ = w.Close()
	total := <-done
	if total == 0 {
		t.Fatal("slow terminal reader received no frame bytes")
	}
	t.Logf("slow terminal: %d bytes drained in throttled 4 KiB reads", total)
}

// BenchmarkLongSessionWrapCold measures the one-off wrap of a long transcript.
func BenchmarkLongSessionWrapCold(b *testing.B) {
	s := newLongSession(longSessionBenchTurns)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		s.transcriptCache = nil
		s.transcriptCacheSig = transcriptRenderSignature{}
		b.StartTimer()
		s.buildTranscriptData(80, false)
	}
}

// BenchmarkLongSessionFrame measures one cached 80x24 frame of a long session.
func BenchmarkLongSessionFrame(b *testing.B) {
	s := newLongSession(longSessionBenchTurns)
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer func() { _ = f.Close() }()
	s.buildTranscriptData(80, false)
	s.renderRawAt(f, nil, 80, 24)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.scroll = i % 1000
		s.renderRawAt(f, nil, 80, 24)
	}
}

// BenchmarkLongSessionAppend measures one element append at the end of a long
// session (the per-turn cost a live long session pays).
func BenchmarkLongSessionAppend(b *testing.B) {
	s := newLongSession(longSessionBenchTurns)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.appendElement(transcriptElement{
			Kind: entryService, Lines: []string{fmt.Sprintf("service line %d", i)},
			Roles: []string{rolePlain},
		})
	}
}

// BenchmarkLongSessionScrollWheel measures a wheel scroll step (4 lines) that
// invalidates nothing but the viewport offset.
func BenchmarkLongSessionScrollWheel(b *testing.B) {
	s := newLongSession(longSessionBenchTurns)
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer func() { _ = f.Close() }()
	s.renderRawAt(f, nil, 80, 24)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.scrollWheel(s.scrollStep())
		s.renderRawAt(f, nil, 80, 24)
	}
}

// EOF: "long_session_perf_test.go"
