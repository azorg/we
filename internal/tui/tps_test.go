// File: "tps_test.go"

package tui

import (
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
)

func TestTokenRateTrackerSlidingWindow(t *testing.T) {
	t0 := time.Unix(1000, 0)
	var tr tokenRateTracker
	tr.AddBytes(t0, 4, 5*time.Second)
	if _, ok := tr.Rate(t0, 5*time.Second); ok {
		t.Fatal("rate reported at zero elapsed time")
	}
	tr.AddBytes(t0.Add(time.Second), 16, 5*time.Second)
	rate, ok := tr.Rate(t0.Add(2*time.Second), 5*time.Second)
	if !ok || math.Abs(rate-2.5) > 0.001 {
		t.Fatalf("rate = %v ok=%v, want 2.5", rate, ok)
	}
	// At t0+5.5s the first sample leaves the 5s window; only t0+1s remains.
	rate, ok = tr.Rate(t0.Add(5500*time.Millisecond), 5*time.Second)
	if !ok || math.Abs(rate-4.0/4.5) > 0.001 {
		t.Fatalf("pruned rate = %v ok=%v, want %.4f", rate, ok, 4.0/4.5)
	}
	if _, ok := tr.Rate(t0.Add(6100*time.Millisecond), 5*time.Second); ok {
		t.Fatal("stale samples still reported a rate")
	}

	// Cumulative byte rounding must not inflate many tiny deltas.
	var small tokenRateTracker
	for i := 0; i < 4; i++ {
		small.AddBytes(t0.Add(time.Duration(i)*100*time.Millisecond), 1, 5*time.Second)
	}
	if len(small.samples) != 1 || small.samples[0].tokens != 1 {
		t.Fatalf("tiny-delta samples = %+v, want one 1-token sample", small.samples)
	}
	rate, ok = small.Rate(t0.Add(time.Second), 5*time.Second)
	if !ok || math.Abs(rate-1.0) > 0.001 {
		t.Fatalf("tiny-delta rate = %v ok=%v, want 1.0", rate, ok)
	}
	small.Reset()
	if _, ok := small.Rate(t0.Add(2*time.Second), 5*time.Second); ok {
		t.Fatal("reset tracker still reported a rate")
	}
}

func TestWorkingStatusShowsTokenRateAfterWorking(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: f, cfg: config.Default(), mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		busy: true, busyStart: time.Now(), iterRXToks: 1500, iterTXToks: 2000, iterRXBytes: 1048576, iterTXBytes: 1536,
		usage: core.Usage{InputTokens: 2000, OutputTokens: 1500, RequestBytes: 1536, ResponseBytes: 1048576},
	}
	now := time.Now()
	s.tps.AddBytes(now.Add(-2*time.Second), 16, s.tpsWindow())
	s.tps.AddBytes(now.Add(-time.Second), 16, s.tpsWindow())
	s.renderRawAt(f, nil, 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	rate := regexp.MustCompile(`[0-9]+\.[0-9]tok/s`).FindString(text)
	if rate == "" {
		t.Fatalf("Working status missing tok/s: %q", text)
	}
	workingAt := strings.Index(text, "Working")
	rateAt := strings.Index(text, rate)
	rtokAt := strings.Index(text, "↑2K")
	if workingAt < 0 || rateAt < workingAt || rtokAt < rateAt {
		t.Fatalf("tok/s order wrong in status: Working=%d rate=%d ↑2K=%d text=%q", workingAt, rateAt, rtokAt, text)
	}

	// Compact footer keeps the indicator after Working and before ↑ tokens.
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.renderRawAt(f, nil, 40, 10)
	data, _ = os.ReadFile(f.Name())
	compact := string(data)
	if !strings.Contains(compact, "Working") || !strings.Contains(compact, "tok/s") {
		t.Fatalf("compact Working status missing tok/s: %q", compact)
	}
	if strings.Index(compact, "tok/s") > strings.Index(compact, "↑2K") {
		t.Fatalf("compact tok/s not before ↑ tokens: %q", compact)
	}

	// Idle footer and busy state without streamed tokens omit tok/s.
	s.busy = false
	if got := strings.Join(s.fullFooterLines(200), "\n"); strings.Contains(got, "tok/s") {
		t.Fatalf("idle footer leaked tok/s: %q", got)
	}
	s.busy = true
	s.tps.Reset()
	if got := strings.Join(s.fullFooterLines(200), "\n"); strings.Contains(got, "tok/s") {
		t.Fatalf("empty-window Working status leaked tok/s: %q", got)
	}
}

func TestStreamDeltasFeedTokenRateTracker(t *testing.T) {
	s := &session{
		bindings: LoadKeybindings(""), cfg: config.Default(), mode: core.PermissionChat,
		thinking: "off", redaction: redact.NewDefault(),
	}
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "12345678"})
	s.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, Delta: "abcdefgh"})
	rate, ok := s.tps.Rate(time.Now().Add(100*time.Millisecond), s.tpsWindow())
	if !ok || rate <= 0 {
		t.Fatalf("stream deltas did not feed token rate: rate=%v ok=%v samples=%+v", rate, ok, s.tps.samples)
	}
	s.cfg.TpsWindowSeconds = 0
	if s.tpsWindow() != time.Duration(config.DefaultTpsWindowSeconds)*time.Second {
		t.Fatalf("zero tps window fallback = %v", s.tpsWindow())
	}
}

// EOF: "tps_test.go"
