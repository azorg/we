// File: "visible_links_test.go"

package tui

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestTranscriptLinkFallback(t *testing.T) {
	const target = "https://example.org/reference"
	for _, tc := range []struct {
		name, setting string
		env           []string
		plain, osc8   bool
	}{
		{name: "unknown", setting: "auto", env: []string{"TERM", "xterm-256color"}},
		{name: "unset"},
		{name: "kitty", setting: "auto", env: []string{"TERM_PROGRAM", "kitty"}, osc8: true},
		{name: "tmux", setting: "auto", env: []string{"TMUX", "present", "TERM_PROGRAM", "kitty"}},
		{name: "tmux term", setting: "auto", env: []string{"TERM", "tmux-256color", "TERM_PROGRAM", "kitty"}},
		{name: "screen env", setting: "auto", env: []string{"STY", "present", "TERM", "xterm-256color", "TERM_PROGRAM", "kitty"}},
		{name: "screen", setting: "auto", env: []string{"TERM", "screen-256color", "TERM_PROGRAM", "kitty"}},
		{name: "disabled", setting: "false", env: []string{"TERM_PROGRAM", "kitty"}},
		{name: "forced", setting: "true", osc8: true},
		{name: "plain", setting: "true", plain: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useImageTestEnv(t, tc.env...)
			s := newTranscriptTestSession(t)
			s.colors = !tc.plain
			s.cfg.Terminal.Hyperlinks = tc.setting
			s.sayMarkdown("[1](" + target + ")")
			frame := renderFrameRaw(t, s, 80, 24)
			if got := strings.Contains(frame, "\x1b]8;;"+target); got != tc.osc8 {
				t.Errorf("OSC 8 emitted = %v, want %v", got, tc.osc8)
			}
			if got := strings.Contains(frame, "1 ("+target+")"); got == tc.osc8 {
				t.Errorf("text fallback visible = %v, want %v", got, !tc.osc8)
			}
			if len(s.visibleLinks) != 1 || s.visibleLinks[0].url != target {
				t.Errorf("copy candidates = %+v", s.visibleLinks)
			}
		})
	}
}

func TestTranscriptLinkFallbackOutputs(t *testing.T) {
	useImageTestEnv(t, "TMUX", "present", "TERM_PROGRAM", "kitty")
	const target = "https://example.org/reference"
	for _, regular := range []bool{false, true} {
		s := newTranscriptTestSession(t)
		s.colors = true
		s.regularMode = regular
		s.cfg.Terminal.Hyperlinks = "true"
		s.beginUserGroup("[Source](" + target + ")")
		s.sayMarkdown("[Answer](" + target + ")")
		s.cfg.Terminal.Hyperlinks = "auto"
		var output string
		if regular {
			output = strings.Join(s.regularNewHistory(80), "\n")
		} else {
			// A tool can start without first synchronizing the flat mirror.
			s.elements = append(s.elements, transcriptElement{Kind: entryTool, Tool: &toolEntry{Running: true}})
			output = s.fullscreenExitOutput("memory")
		}
		if strings.Contains(output, "\x1b]8;") || !strings.Contains(output, "Source ("+target+")") ||
			!strings.Contains(output, "Answer ("+target+")") {
			t.Errorf("regular=%v: expected visible URLs without OSC 8: %q", regular, output)
		}
	}
}

func TestTranscriptLinkSettingRefreshesCachedRows(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newTranscriptTestSession(t)
	s.colors = true
	s.cfg.Terminal.Hyperlinks = "auto"
	const target = "https://example.org/reference"
	s.beginUserGroup("[Source](" + target + ")")
	s.sayMarkdown("[Answer](" + target + ")")
	for _, regular := range []bool{false, true} {
		s.regularMode = regular
		for _, setting := range []string{"auto", "false", "auto"} {
			s.cfg.Terminal.Hyperlinks = setting
			rows, _, _, _ := s.buildTranscriptData(79, regular)
			plain := strings.Join(rows, "\n")
			for _, label := range []string{"Source", "Answer"} {
				if got := strings.Contains(plain, label+" ("+target+")"); got != (setting == "false") {
					t.Errorf("%s, regular=%v: %s fallback = %v", setting, regular, label, got)
				}
			}
		}
	}
}

func TestVisibleLinkActions(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.cfg.FullscreenCopyOnSelect = false
	var copies []string
	s.clipboard = clipboardPlatform{GOOS: "linux", Getenv: func(key string) string {
		if key == "DISPLAY" {
			return ":1"
		}
		return ""
	}, Run: func(_ context.Context, _ []string, stdin []byte, _ time.Duration, _ int) ([]byte, bool) {
		copies = append(copies, string(stdin))
		return nil, true
	}}
	s.beginUserGroup("show links")
	s.sayMarkdown("[A](https://example.com/a) and https://example.org/b.\n\n`https://example.net/code`")
	screen := renderTestScreen(t, s, 80, 24)
	if !strings.Contains(screen, "Alt+L") || len(s.visibleLinks) != 2 {
		t.Fatalf("screen / targets: %q / %+v", screen, s.visibleLinks)
	}
	s.handleKeyName(context.Background(), "alt+l", 0, nil)
	if s.picker != "copy-link" || len(s.pickerItems) != 2 {
		t.Fatalf("picker = %q %v", s.picker, s.pickerItems)
	}
	renderTestScreen(t, s, 80, 24)
	s.handleKeyName(context.Background(), "down", 0, nil)
	s.handleKeyName(context.Background(), "enter", 0, nil)
	if len(copies) != 1 || copies[0] != "https://example.org/b" {
		t.Fatalf("copy = %v", copies)
	}
	renderTestScreen(t, s, 80, 24)
	first := s.visibleLinks[0]
	s.handleMouse(0, first.first, first.row, true, nil)
	s.handleMouse(0, first.first, first.row, false, nil)
	if len(copies) != 2 || copies[1] != first.url {
		t.Fatalf("click = %v", copies)
	}
	s.handleMouse(0, first.first, first.row, true, nil)
	s.handleMouse(32, first.first+1, first.row, true, nil)
	s.handleMouse(0, first.first+1, first.row, false, nil)
	if len(copies) != 2 {
		t.Fatalf("drag copied a URL: %v", copies)
	}
	s.pickVisibleLink(false)
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if s.picker != "" || len(copies) != 2 {
		t.Fatal("cancel acted on a URL")
	}
	s.pickVisibleLink(false)
	s.renderedAll = nil
	s.handleKeyName(context.Background(), "enter", 0, nil)
	if len(copies) != 2 {
		t.Fatalf("hidden URL copied: %v", copies)
	}
}

func TestVisibleImageActions(t *testing.T) {
	t.Setenv("WE_OFFLINE", "1")
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := newTranscriptTestSession(t)
	s.imageProbeKitty = true
	s.remoteImages = remoteImageState{ctx: context.Background(), done: make(chan remoteImageResult, 1)}
	s.beginUserGroup("show photos")
	s.sayMarkdown("![offscreen](https://example.com/hidden.jpg)\n\n" + strings.Repeat("spacer\n\n", 30) + "![visible](https://example.com/shown.jpg)")
	screen := renderTestScreen(t, s, 80, 24)
	if !strings.Contains(screen, "Alt+I") || len(s.visibleLinks) != 1 || !s.visibleLinks[0].image || s.remoteImages.pending != "" {
		t.Fatalf("before action: %q / %+v / %q", screen, s.visibleLinks, s.remoteImages.pending)
	}
	s.useVisibleLink("https://example.com/hidden.jpg", true)
	if s.remoteImages.pending != "" {
		t.Fatal("started a hidden download")
	}
	s.handleKeyName(context.Background(), "alt+i", 0, nil)
	select {
	case result := <-s.remoteImages.done:
		if result.url != "https://example.com/shown.jpg" || result.err == nil {
			t.Fatalf("result = %+v", result)
		}
		s.finishRemoteImage(result)
	case <-time.After(time.Second):
		t.Fatal("visible action did not start")
	}
	if screen = renderTestScreen(t, s, 80, 24); !strings.Contains(screen, "retry") {
		t.Fatalf("failure not visible: %q", screen)
	}
	s.imageProbeKitty = false
	s.invalidateTranscriptRender()
	if screen = renderTestScreen(t, s, 80, 24); strings.Contains(screen, "Alt+I") || len(s.visibleLinks) != 0 {
		t.Fatalf("action without graphics: %q / %+v", screen, s.visibleLinks)
	}
}

func TestInlineImageRequestHint(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := newTranscriptTestSession(t)
	if got := InlineImageHintFrom(s.requestContext(context.Background())); got != "" {
		t.Fatalf("hint without graphics: %q", got)
	}
	s.imageProbeKitty = true
	got := InlineImageHintFrom(s.requestContext(context.Background()))
	for _, want := range []string{"Kitty graphics", "PNG only", "![alt](path)", "https://", "Alt+I"} {
		if !strings.Contains(got, want) {
			t.Errorf("fullscreen hint missing %q: %q", want, got)
		}
	}
	if strings.Contains(got, "JPEG") {
		t.Errorf("Kitty hint advertises an unsupported format: %q", got)
	}
	s.regularMode = true
	got = InlineImageHintFrom(s.requestContext(context.Background()))
	for _, want := range []string{"Kitty graphics", "PNG only", "![alt](path)"} {
		if !strings.Contains(got, want) {
			t.Errorf("regular hint missing %q: %q", want, got)
		}
	}
	if strings.Contains(got, "https://") {
		t.Errorf("regular hint mentions web loading: %q", got)
	}
	s.regularMode = false
	s.cfg.Terminal.Images = "iterm2"
	got = InlineImageHintFrom(s.requestContext(context.Background()))
	for _, want := range []string{"iTerm2", "PNG, JPEG, or GIF", "![alt](path)", "https://"} {
		if !strings.Contains(got, want) {
			t.Errorf("iTerm2 hint missing %q: %q", want, got)
		}
	}
	s.cfg.Terminal.Images = "false"
	if got := InlineImageHintFrom(s.requestContext(context.Background())); got != "" {
		t.Fatalf("hint with images disabled: %q", got)
	}
}

// EOF: "visible_links_test.go"
