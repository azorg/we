// File: "remote_image.go"

package tui

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/remoteimage"
)

// InlineImageHintFrom returns the inline image instructions for this TUI request.
func InlineImageHintFrom(ctx context.Context) string {
	hint, _ := ctx.Value(inlineImageHintKey{}).(string)
	return hint
}

type inlineImageHintKey struct{}

// inlineImageHint returns the short terminal-image instruction for the active
// protocol; unavailable graphics omit the hint entirely.
func (s *session) inlineImageHint() string {
	var protocol, formats string
	switch s.inlineImageProtocol() {
	case ImageProtocolKitty:
		protocol, formats = "Kitty graphics", "PNG only"
	case ImageProtocolITerm2:
		protocol, formats = "iTerm2", "PNG, JPEG, or GIF"
	default:
		return ""
	}
	hint := "Terminal images: " + protocol + ", " + formats + ". " +
		"Put a local image on its own Markdown line: ![alt](path); other formats are not displayed."
	if !s.regularMode {
		hint += " A web image ![alt](https://…) on its own line is loaded by the user on click or Alt+I."
	}
	return hint
}

func (s *session) requestContext(ctx context.Context) context.Context {
	ctx = context.WithValue(s.webContext(ctx), renderHintKey{}, s.renderingHint())
	if s.thinkingSwitch != nil {
		ctx = core.WithThinkingLevel(ctx, s.thinkingSwitch.Level)
	}
	return tools.WithPrivGuard(context.WithValue(ctx, inlineImageHintKey{}, s.inlineImageHint()), s.privGuard)
}

const maxRemoteImageCache = 4

type remoteImageResult struct {
	url string
	img *transcriptImage
	err error
}

type remoteImageState struct {
	ctx     context.Context
	done    chan remoteImageResult
	pending string
	cache   []remoteImageResult
}

func (s *session) remoteImageRow(row viewRow, src, alt string) viewRow {
	if !s.rawMode || s.regularMode || s.inlineImageProtocol() == ImageProtocolNone || !transcriptHTTPLink(src) {
		return row
	}
	label := strings.TrimSpace(alt)
	if label == "" {
		label = src
	}
	if s.remoteImages.pending == src {
		row.text = s.tr("image.loading") + " " + label
		return row
	}
	row.remoteImageURL = src
	row.text = s.tr("image.load") + " " + label
	for _, item := range s.remoteImages.cache {
		if item.url != src {
			continue
		}
		if item.img != nil {
			img := *item.img
			img.Alt = label
			row.image, row.remoteImageURL = &img, ""
			row.text = img.fallbackLabel()
		} else {
			row.text = s.tr(remoteImageErrorKey(item.err)) + " " + label
		}
		break
	}
	return row
}

func (s *session) startRemoteImage(target string) {
	state := &s.remoteImages
	if state.ctx == nil || state.done == nil || state.pending != "" || s.inlineImageProtocol() == ImageProtocolNone {
		return
	}
	state.pending = target
	s.invalidateTranscriptRender()
	ctx, done := state.ctx, state.done
	go func() {
		img, err := fetchRemoteImage(ctx, target)
		select {
		case done <- remoteImageResult{url: target, img: img, err: err}:
		case <-ctx.Done():
		}
	}()
}

func (s *session) finishRemoteImage(result remoteImageResult) {
	state := &s.remoteImages
	state.pending = ""
	for i, old := range state.cache {
		if old.url == result.url {
			state.cache = append(state.cache[:i], state.cache[i+1:]...)
			break
		}
	}
	if len(state.cache) == maxRemoteImageCache {
		copy(state.cache, state.cache[1:])
		state.cache = state.cache[:len(state.cache)-1]
	}
	state.cache = append(state.cache, result)
	s.invalidateTranscriptRender()
}

func remoteImageErrorKey(err error) string {
	switch {
	case errors.Is(err, remoteimage.ErrTimeout):
		return "image.timeout"
	case errors.Is(err, remoteimage.ErrTooLarge):
		return "image.unsupported"
	case errors.Is(err, remoteimage.ErrInvalidImage):
		return "image.invalid"
	default:
		return "image.retry"
	}
}

func fetchRemoteImage(ctx context.Context, raw string) (*transcriptImage, error) {
	preview, err := remoteimage.Fetch(ctx, raw)
	if err != nil {
		return nil, err
	}
	return &transcriptImage{
		Data:      base64.StdEncoding.EncodeToString(preview.PNG),
		MediaType: "image/png",
		WidthPx:   preview.Width,
		HeightPx:  preview.Height,
		FullWidth: true,
	}, nil
}

// EOF: "remote_image.go"
