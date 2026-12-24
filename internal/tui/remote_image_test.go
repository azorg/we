// File: "remote_image_test.go"

package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/remoteimage"
)

func TestRemoteImagePreviewFitsWidth(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := newTranscriptTestSession(t)
	s.imageProbeKitty = true
	img := &transcriptImage{Data: testPNGBase64(480, 320), MediaType: "image/png", WidthPx: 480, HeightPx: 320, FullWidth: true}
	s.finishRemoteImage(remoteImageResult{url: "https://example.com/image.jpg", img: img})
	s.sayMarkdown("![preview](https://example.com/image.jpg)")
	for _, tc := range []struct {
		width int
		want  string
	}{{80, "c=54"}, {42, "c=42"}} {
		rows, _, _, _ := s.buildTranscriptData(tc.width, false)
		if out := strings.Join(rows, "\n"); !strings.Contains(out, kittyImagePrefix) || !strings.Contains(out, tc.want) {
			t.Fatalf("preview not fitted to %d cells: %q", tc.width, out)
		}
	}
	small := &transcriptImage{Data: testPNGBase64(16, 16), MediaType: "image/png", WidthPx: 16, HeightPx: 16, FullWidth: true}
	s.finishRemoteImage(remoteImageResult{url: "https://example.com/small.png", img: small})
	s.sayMarkdown("![small](https://example.com/small.png)")
	rows, _, _, _ := s.buildTranscriptData(80, false)
	if out := strings.Join(rows, "\n"); !strings.Contains(out, "c=2") || !strings.Contains(out, "r=1") {
		t.Fatalf("small preview was upscaled: %q", out)
	}
}

func TestFetchRemoteImageOffline(t *testing.T) {
	t.Setenv("WE_OFFLINE", "1")
	if img, err := fetchRemoteImage(context.Background(), "https://example.com/a.png"); err == nil || img != nil {
		t.Fatalf("offline fetch: %+v %v", img, err)
	}
}

func TestRemoteImageFailureShowsReason(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := newTranscriptTestSession(t)
	s.imageProbeKitty = true
	s.finishRemoteImage(remoteImageResult{url: "https://example.com/image.png", err: remoteimage.ErrTimeout})
	s.sayMarkdown("![preview](https://example.com/image.png)")
	screen := renderTestScreen(t, s, 80, 24)
	if !strings.Contains(screen, "timed out") || !strings.Contains(screen, "Alt+I") {
		t.Fatalf("timeout reason not shown: %q", screen)
	}
}

func TestRemoteImageErrorKey(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"timeout", remoteimage.ErrTimeout, "image.timeout"},
		{"unsupported", remoteimage.ErrTooLarge, "image.unsupported"},
		{"invalid", remoteimage.ErrInvalidImage, "image.invalid"},
		{"other", errors.New("other"), "image.retry"},
	} {
		if got := remoteImageErrorKey(tc.err); got != tc.want {
			t.Errorf("%s: key = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// EOF: "remote_image_test.go"
