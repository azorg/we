// File: "remote_image_test.go"

package tui

import (
	"context"
	"strings"
	"testing"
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
	}{{80, "c=80"}, {42, "c=42"}} {
		rows, _, _, _ := s.buildTranscriptData(tc.width, false)
		if out := strings.Join(rows, "\n"); !strings.Contains(out, kittyImagePrefix) || !strings.Contains(out, tc.want) {
			t.Fatalf("preview not fitted to %d cells: %q", tc.width, out)
		}
	}
}

func TestFetchRemoteImageOffline(t *testing.T) {
	t.Setenv("WE_OFFLINE", "1")
	if img, err := fetchRemoteImage(context.Background(), "https://example.com/a.png"); err == nil || img != nil {
		t.Fatalf("offline fetch: %+v %v", img, err)
	}
}

// EOF: "remote_image_test.go"
