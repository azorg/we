// File: "markdown_image_test.go"

package tui

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKittyGraphicsQueryAndReply(t *testing.T) {
	q := KittyGraphicsQuery()
	if !strings.HasPrefix(q, kittyImagePrefix) || !strings.Contains(q, "a=q") || !strings.HasSuffix(q, "\x1b\\") {
		t.Fatalf("query = %q", q)
	}
	okReplies := []string{
		"\x1b_Gi=1;OK\x1b\\",
		"\x1b_G;OK\x1b\\",
		"\x1b[?62;22c\x1b_Gi=7;OK\x1b\\",
	}
	for _, r := range okReplies {
		if !ParseKittyGraphicsReply(r) {
			t.Errorf("ParseKittyGraphicsReply(%q) = false", r)
		}
	}
	badReplies := []string{"", "\x1b_Gi=1;EINVAL\x1b\\", "\x1b_Gi=1;OK", "OK", "\x1b[?62;22c"}
	for _, r := range badReplies {
		if ParseKittyGraphicsReply(r) {
			t.Errorf("ParseKittyGraphicsReply(%q) = true", r)
		}
	}
}

func TestInlineImageProtocolActiveProbe(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := &session{rawMode: true}
	s.cfg.Terminal.ShowImages = true
	s.cfg.ShowImages = true
	if got := s.inlineImageProtocol(); got != ImageProtocolNone {
		t.Fatalf("without probe = %q, want none", got)
	}
	s.imageProbeKitty = true
	if got := s.inlineImageProtocol(); got != ImageProtocolKitty {
		t.Fatalf("with probe = %q, want kitty", got)
	}
	// tmux/screen keep images off even if a reply arrived.
	useImageTestEnv(t, "TERM", "xterm-256color", "TMUX", "1")
	if got := s.inlineImageProtocol(); got != ImageProtocolNone {
		t.Fatalf("tmux with probe = %q, want none", got)
	}
	// An explicit protocol in the configuration wins over the probe.
	useImageTestEnv(t, "TERM", "xterm-256color")
	s.cfg.Terminal.Images = "iterm2"
	if got := s.inlineImageProtocol(); got != ImageProtocolITerm2 {
		t.Fatalf("configured iterm2 = %q", got)
	}
	s.cfg.Terminal.Images = "false"
	if got := s.inlineImageProtocol(); got != ImageProtocolNone {
		t.Fatalf("configured false = %q", got)
	}
	s.cfg.Terminal.Images = ""
	// showImages=false disables the probe fallback too.
	s.cfg.Terminal.ShowImages = false
	if got := s.inlineImageProtocol(); got != ImageProtocolNone {
		t.Fatalf("showImages=false with probe = %q", got)
	}
}

func TestImageProbeAllowed(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := &session{rawMode: true}
	s.cfg.Terminal.ShowImages = true
	s.cfg.ShowImages = true
	if !s.imageProbeAllowed() {
		t.Fatal("unknown terminal should probe")
	}
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	if s.imageProbeAllowed() {
		t.Fatal("kitty env already detected, probe not needed")
	}
	useImageTestEnv(t, "TERM", "xterm-256color", "TMUX", "1")
	if s.imageProbeAllowed() {
		t.Fatal("tmux must not probe")
	}
	useImageTestEnv(t, "TERM", "xterm-256color")
	s.cfg.Terminal.Images = "kitty"
	if s.imageProbeAllowed() {
		t.Fatal("explicit kitty must not probe")
	}
	s.cfg.Terminal.Images = ""
	s.cfg.Terminal.ShowImages = false
	if s.imageProbeAllowed() {
		t.Fatal("showImages=false must not probe")
	}
	if (&session{}).imageProbeAllowed() {
		t.Fatal("line mode must not probe")
	}
}

func writeTestPNGFile(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(testPNGBase64(w, h))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestApplyLateKittyGraphics(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := &session{rawMode: true}
	s.cfg.Terminal.ShowImages = true
	s.cfg.ShowImages = true
	out, err := os.CreateTemp(t.TempDir(), "raw-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	s.rawOut = out
	s.applyLateKittyGraphics("\x1b_Gi=1;EINVAL\x1b\\")
	if s.imageProbeKitty {
		t.Fatal("negative reply enabled the probe")
	}
	s.applyLateKittyGraphics("\x1b_Gi=1;OK\x1b\\")
	if !s.imageProbeKitty {
		t.Fatal("positive reply did not enable the probe")
	}
	if got := s.inlineImageProtocol(); got != ImageProtocolKitty {
		t.Fatalf("protocol after late reply = %q", got)
	}
}

func TestMarkdownImageKittyInAssistant(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := newTranscriptTestSession(t)
	s.imageProbeKitty = true
	writeTestPNGFile(t, s.opts.WorkDir, "shot.png", 400, 300)
	s.beginUserGroup("show me")
	s.sayMarkdown("Here it is:\n\n![my shot](shot.png)\n\ndone")
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	idx := -1
	for i, line := range lines {
		if strings.Contains(line, kittyImagePrefix) {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("no Kitty escape for a markdown image:\n%q", joined)
	}
	row := lines[idx]
	for _, want := range []string{"a=T", "f=100", "c=", "r=", "i="} {
		if !strings.Contains(row, want) {
			t.Errorf("Kitty escape missing %q", want)
		}
	}
	if strings.Contains(joined, "[image: my shot]") {
		t.Errorf("fallback label present while graphics works:\n%q", joined)
	}
	if strings.Contains(joined, "shot.png") {
		t.Errorf("raw markdown source leaked into the transcript:\n%q", joined)
	}
	if !strings.Contains(joined, "Here it is:") || !strings.Contains(joined, "done") {
		t.Errorf("surrounding text lost:\n%q", joined)
	}
	// The flat mirror keeps only the text label.
	flat := strings.Join(s.renderElementsFlat(), "\n")
	if !strings.Contains(flat, "[image: my shot]") || strings.Contains(flat, kittyImagePrefix) {
		t.Errorf("flat mirror = %q", flat)
	}
}

func TestMarkdownImageFallbackLabels(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := newTranscriptTestSession(t)
	writeTestPNGFile(t, s.opts.WorkDir, "shot.png", 400, 300)
	notImage := filepath.Join(s.opts.WorkDir, "notes.txt")
	if err := os.WriteFile(notImage, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.beginUserGroup("show")
	s.sayMarkdown("![alt text](shot.png)\n\n![](missing.png)\n\n![remote](https://example.com/x.png)\n\n![bad](notes.txt)")
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, kittyImagePrefix) || strings.Contains(joined, "]1337;") {
		t.Fatalf("graphics escape emitted without graphics support:\n%q", joined)
	}
	for _, want := range []string{"[image: alt text]", "[image: missing.png]", "[image: remote]", "[image: bad]"} {
		if !strings.Contains(joined, want) {
			t.Errorf("fallback label %q missing:\n%q", want, joined)
		}
	}
	if strings.Contains(joined, "example.com") {
		t.Errorf("remote URL leaked into the transcript:\n%q", joined)
	}
}

func TestMarkdownImageDataURIAndUserPrompt(t *testing.T) {
	useImageTestEnv(t, "TERM", "xterm-256color")
	s := newTranscriptTestSession(t)
	s.imageProbeKitty = true
	dataURI := "data:image/png;base64," + testPNGBase64(200, 100)
	s.beginUserGroup("look:\n" + "![pic](" + dataURI + ")")
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, kittyImagePrefix) {
		t.Fatalf("no Kitty escape for a user prompt data URI image:\n%q", joined)
	}
	if !strings.Contains(joined, "> look:") {
		t.Errorf("user prompt text lost:\n%q", joined)
	}
	// Inline images inside a paragraph stay a text link.
	s2 := newTranscriptTestSession(t)
	s2.imageProbeKitty = true
	s2.beginUserGroup("x")
	s2.sayMarkdown("see ![pic](shot.png) inline")
	lines2, _, _, _ := s2.buildTranscriptData(80, false)
	joined2 := strings.Join(lines2, "\n")
	if strings.Contains(joined2, kittyImagePrefix) {
		t.Errorf("inline image rendered as graphics:\n%q", joined2)
	}
	if !strings.Contains(joined2, "pic (shot.png)") {
		t.Errorf("inline image link text missing:\n%q", joined2)
	}
}

func TestMarkdownImageHelpers(t *testing.T) {
	marker := markdownImageMarker("a.png", "alt text")
	src, alt, ok := parseMarkdownImageMarker(marker)
	if !ok || src != "a.png" || alt != "alt text" {
		t.Fatalf("marker round trip = %q, %q, %v", src, alt, ok)
	}
	for _, bad := range []string{"", "plain", "\x00weimg:zz:\x00", "\x00weimg:6162:zz\x00", "\x00weimg:noseparator\x00"} {
		if _, _, ok := parseMarkdownImageMarker(bad); ok {
			t.Errorf("parseMarkdownImageMarker(%q) accepted", bad)
		}
	}
	if got := imageMimeFromBytes([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}); got != "image/png" {
		t.Errorf("png mime = %q", got)
	}
	if got := imageMimeFromBytes([]byte{0xff, 0xd8, 0xff, 0xe0}); got != "image/jpeg" {
		t.Errorf("jpeg mime = %q", got)
	}
	if got := imageMimeFromBytes([]byte("GIF89a")); got != "image/gif" {
		t.Errorf("gif mime = %q", got)
	}
	if got := imageMimeFromBytes([]byte("RIFF\x00\x00\x00\x00WEBP")); got != "image/webp" {
		t.Errorf("webp mime = %q", got)
	}
	if got := imageMimeFromBytes([]byte("text")); got != "" {
		t.Errorf("plain text mime = %q", got)
	}
	if img := (&session{rawMode: true}).resolveMarkdownImage("", ""); img != nil {
		t.Errorf("empty src resolved: %+v", img)
	}
	if img := (&session{rawMode: true}).resolveMarkdownImage("data:text/plain,abc", ""); img != nil {
		t.Errorf("non-image data URI resolved: %+v", img)
	}
	if img := (&session{rawMode: true}).resolveMarkdownImage("file:///etc/passwd", ""); img != nil {
		t.Errorf("/etc/passwd resolved as image: %+v", img)
	}
	if img := (&session{rawMode: true}).resolveMarkdownImage("http://example.com/a.png", ""); img != nil {
		t.Errorf("remote URL resolved: %+v", img)
	}
	if got := (&transcriptImage{}).fallbackLabel(); got != "[image image]" {
		t.Errorf("empty label = %q", got)
	}
	if got := (&transcriptImage{Alt: "pic"}).fallbackLabel(); got != "[image: pic]" {
		t.Errorf("alt label = %q", got)
	}
}

// EOF: "markdown_image_test.go"
