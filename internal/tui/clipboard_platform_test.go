// File: "clipboard_platform_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
)

// clipboardPNG is a minimal PNG signature used as clipboard image bytes.
var clipboardPNG = []byte("\x89PNG\r\n\x1a\nCLIPBOARD-IMAGE")

// matchClipCommand reports whether an argv matches a command line prefix.
func matchClipCommand(argv []string, prefix string) bool {
	return strings.HasPrefix(strings.Join(argv, " "), prefix)
}

func TestClipboardTextReadFallsThroughOnError(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "xclip") {
			return "", false
		}
		if matchClipCommand(argv, "xsel") {
			return "XSEL-TEXT", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), stub)
	text, ok := readClipboardText(context.Background(), p)
	if !ok || text != "XSEL-TEXT" {
		t.Fatalf("readClipboardText = %q ok=%v, want XSEL-TEXT", text, ok)
	}
	want := []string{
		"xclip -selection clipboard -out",
		"xsel --clipboard --output",
	}
	got := stub.argv()
	if len(got) != len(want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("call[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestClipboardTextEmptyResultStopsChain(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		// A successful but empty read means an empty clipboard.
		return "", true
	}}
	p := clipPlatformWith("linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, t.TempDir(), stub)
	text, ok := readClipboardText(context.Background(), p)
	if ok || text != "" {
		t.Fatalf("readClipboardText = %q ok=%v, want empty", text, ok)
	}
	if got := stub.argv(); len(got) != 1 || !strings.HasPrefix(got[0], "wl-paste --no-newline --type text") {
		t.Fatalf("calls = %v, want only the Wayland text read", got)
	}
}

func TestClipboardTextWaylandFallsThroughOnFailure(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "wl-paste") {
			return "", false
		}
		if matchClipCommand(argv, "xclip") {
			return "X11-TEXT", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, t.TempDir(), stub)
	text, ok := readClipboardText(context.Background(), p)
	if !ok || text != "X11-TEXT" {
		t.Fatalf("readClipboardText = %q ok=%v, want X11-TEXT", text, ok)
	}
}

func TestClipboardFilesPrecedeImageAndText(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "osascript") {
			return "/Users/me/a.txt\n/Users/me/b.png\n", true
		}
		return "", false
	}}
	p := clipPlatformWith("darwin", map[string]string{}, t.TempDir(), stub)
	s := stubClipSession(t, p)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "/Users/me/a.txt\n/Users/me/b.png" {
		t.Fatalf("file paste buffer = %q", got)
	}
	for _, line := range stub.argv() {
		if strings.HasPrefix(line, "pngpaste") || strings.HasPrefix(line, "pbpaste") {
			t.Fatalf("image/text reader consulted after file drop: %v", stub.argv())
		}
	}
}

func TestClipboardFilesControlCharactersRejected(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		return "/tmp/ok.txt\n/tmp/bad\x1b[31m.txt\n", true
	}}
	p := clipPlatformWith("darwin", map[string]string{}, t.TempDir(), stub)
	s := stubClipSession(t, p)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if len(s.editBuffer) != 0 {
		t.Fatalf("control-character path inserted: %q", string(s.editBuffer))
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), clipboardControlCharsNotice) {
		t.Fatalf("missing control-character notice; transcript=%v", s.transcript)
	}
}

func TestClipboardFilesWindowsPowerShell(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "powershell.exe") && strings.Contains(strings.Join(argv, " "), "GetFileDropList") {
			return "C:\\Users\\me\\a.txt\r\nC:\\Users\\me\\b.png\r\n", true
		}
		return "", false
	}}
	p := clipPlatformWith("windows", map[string]string{}, t.TempDir(), stub)
	s := stubClipSession(t, p)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	want := "C:\\Users\\me\\a.txt\nC:\\Users\\me\\b.png"
	if got := string(s.editBuffer); got != want {
		t.Fatalf("Windows file paste buffer = %q, want %q", got, want)
	}
	if stub.called("wslpath") {
		t.Fatalf("wslpath consulted on native Windows: %v", stub.argv())
	}
}

func TestClipboardFilesWSLConvertsPaths(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		switch {
		case matchClipCommand(argv, "powershell.exe") && strings.Contains(strings.Join(argv, " "), "GetFileDropList"):
			return "C:\\Users\\me\\a.txt\r\n", true
		case matchClipCommand(argv, "wslpath -u C:\\Users\\me\\a.txt"):
			return "/mnt/c/Users/me/a.txt\n", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, t.TempDir(), stub)
	s := stubClipSession(t, p)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "/mnt/c/Users/me/a.txt" {
		t.Fatalf("WSL file paste buffer = %q, want /mnt/c/Users/me/a.txt", got)
	}
}

func TestClipboardFileInsertKeepsSurroundingSpaces(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		return "/tmp/one.txt\n", true
	}}
	p := clipPlatformWith("darwin", map[string]string{}, t.TempDir(), stub)
	s := stubClipSession(t, p)
	s.insertText("abc")
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "abc /tmp/one.txt" {
		t.Fatalf("buffer after adjacent file paste = %q", got)
	}
	// A non-space character after the cursor gets a trailing space too.
	s2 := stubClipSession(t, p)
	s2.insertText("xy")
	s2.cursor = 1
	s2.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s2.editBuffer); got != "x /tmp/one.txt y" {
		t.Fatalf("buffer after inner file paste = %q", got)
	}
}

func TestClipboardImageWlPastePrefersPng(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		switch strings.Join(argv, " ") {
		case "wl-paste --list-types":
			return "text/plain\nimage/jpeg\nimage/png\n", true
		case "wl-paste --type image/png --no-newline":
			return string(clipboardPNG), true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, t.TempDir(), stub)
	attempt := readClipboardImageWlPaste(context.Background(), p)
	if attempt.State != clipboardImageFound {
		t.Fatalf("state = %v, want found", attempt.State)
	}
	if attempt.Image.Mime != "image/png" || string(attempt.Image.Data) != string(clipboardPNG) {
		t.Fatalf("image = %q %q", attempt.Image.Mime, attempt.Image.Data)
	}
	if got := stub.argv(); len(got) != 2 || got[1] != "wl-paste --type image/png --no-newline" {
		t.Errorf("calls = %v", got)
	}
}

func TestClipboardImageXclipPrefersWebpOverGif(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		switch strings.Join(argv, " ") {
		case "xclip -selection clipboard -t TARGETS -o":
			return "TARGETS\nimage/gif\nimage/webp\n", true
		case "xclip -selection clipboard -t image/webp -o":
			return string(clipboardPNG), true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), stub)
	attempt := readClipboardImageXclip(context.Background(), p)
	if attempt.State != clipboardImageFound || attempt.Image.Mime != "image/webp" {
		t.Fatalf("attempt = %+v", attempt)
	}
	if got := stub.argv(); len(got) != 2 || got[1] != "xclip -selection clipboard -t image/webp -o" {
		t.Errorf("calls = %v", got)
	}
}

func TestClipboardImageWaylandEmptyDoesNotFallThroughToX11(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "wl-paste --list-types") {
			return "text/plain\n", true
		}
		if matchClipCommand(argv, "xclip") {
			return "xclip -selection clipboard -t TARGETS -o\nimage/png\n", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, t.TempDir(), stub)
	if img := readClipboardImage(context.Background(), p); img != nil {
		t.Fatalf("stale X11 image used on an empty Wayland clipboard: %+v", img)
	}
	if stub.called("xclip") {
		t.Fatalf("xclip consulted after a working wl-paste reported no image: %v", stub.argv())
	}
}

func TestClipboardImageWlPasteFailureFallsThroughToXclip(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		switch strings.Join(argv, " ") {
		case "xclip -selection clipboard -t TARGETS -o":
			return "TARGETS\nimage/png\n", true
		case "xclip -selection clipboard -t image/png -o":
			return string(clipboardPNG), true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, t.TempDir(), stub)
	img := readClipboardImage(context.Background(), p)
	if img == nil || img.Mime != "image/png" {
		t.Fatalf("image = %+v, want X11 PNG fallback", img)
	}
}

func TestClipboardImageWSLPowerShellFallback(t *testing.T) {
	tempDir := t.TempDir()
	var linuxPath string
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		line := strings.Join(argv, " ")
		switch {
		case strings.HasPrefix(line, "wslpath -w "):
			linuxPath = strings.TrimPrefix(line, "wslpath -w ")
			return "C:\\Temp\\we-clipboard.png", true
		case strings.HasPrefix(line, "powershell.exe") && strings.Contains(line, "ImageFormat]::Png"):
			// PowerShell writes the PNG to the Windows path that maps to linuxPath.
			if !strings.Contains(line, "C:\\Temp\\we-clipboard.png") {
				return "", false
			}
			if err := os.WriteFile(linuxPath, clipboardPNG, 0o600); err != nil {
				return "", false
			}
			return "ok", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, tempDir, stub)
	img := readClipboardImage(context.Background(), p)
	if img == nil || img.Mime != "image/png" || string(img.Data) != string(clipboardPNG) {
		t.Fatalf("image = %+v, want WSL PowerShell PNG", img)
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("intermediate temp files left behind: %v", entries)
	}
}

func TestClipboardImageWindowsPowerShell(t *testing.T) {
	tempDir := t.TempDir()
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		line := strings.Join(argv, " ")
		if !strings.HasPrefix(line, "powershell.exe") || !strings.Contains(line, "ImageFormat]::Png") {
			return "", false
		}
		// The Windows temp path is embedded as $path = '<winpath>'.
		start := strings.Index(line, "$path = '")
		if start < 0 {
			return "", false
		}
		rest := line[start+len("$path = '"):]
		path := rest[:strings.Index(rest, "'")]
		if err := os.WriteFile(path, clipboardPNG, 0o600); err != nil {
			return "", false
		}
		return "ok", true
	}}
	p := clipPlatformWith("windows", map[string]string{}, tempDir, stub)
	img := readClipboardImage(context.Background(), p)
	if img == nil || img.Mime != "image/png" {
		t.Fatalf("image = %+v, want Windows PowerShell PNG", img)
	}
	if stub.called("wslpath") {
		t.Fatalf("wslpath consulted on native Windows: %v", stub.argv())
	}
}

func TestClipboardImageMacOSAppleScript(t *testing.T) {
	tempDir := t.TempDir()
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "pngpaste") {
			return "", false
		}
		line := strings.Join(argv, " ")
		if !strings.HasPrefix(line, "osascript -e ") || !strings.Contains(line, "PNGf") {
			return "", false
		}
		start := strings.Index(line, "outPath to \"")
		if start < 0 {
			return "", false
		}
		rest := line[start+len("outPath to \""):]
		path := rest[:strings.Index(rest, "\"")]
		if err := os.WriteFile(path, clipboardPNG, 0o600); err != nil {
			return "", false
		}
		return "ok", true
	}}
	p := clipPlatformWith("darwin", map[string]string{}, tempDir, stub)
	img := readClipboardImage(context.Background(), p)
	if img == nil || img.Mime != "image/png" || string(img.Data) != string(clipboardPNG) {
		t.Fatalf("image = %+v, want macOS osascript PNG", img)
	}
}

func TestClipboardImageTermuxHasNone(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "wl-paste --list-types") {
			return "image/png\n", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"TERMUX_VERSION": "0.118", "WAYLAND_DISPLAY": "wayland-0"}, t.TempDir(), stub)
	if img := readClipboardImage(context.Background(), p); img != nil {
		t.Fatalf("Termux clipboard image = %+v, want none", img)
	}
	if len(stub.argv()) != 0 {
		t.Fatalf("Termux consulted external tools: %v", stub.argv())
	}
}

func TestClipboardPasteImageBecomesAtMention(t *testing.T) {
	tempDir := t.TempDir()
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		switch strings.Join(argv, " ") {
		case "xclip -selection clipboard -t TARGETS -o":
			return "TARGETS\nimage/png\n", true
		case "xclip -selection clipboard -t image/png -o":
			return string(clipboardPNG), true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, tempDir, stub)
	s := stubClipSession(t, p)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	buffer := string(s.editBuffer)
	if !strings.HasPrefix(buffer, "@/") || !strings.HasSuffix(buffer, ".png") {
		t.Fatalf("image paste buffer = %q, want @<tmp>.png", buffer)
	}
	path := strings.TrimPrefix(buffer, "@")
	if filepath.Dir(path) != tempDir {
		t.Errorf("clipboard image temp dir = %q, want %q", filepath.Dir(path), tempDir)
	}
	if !strings.HasPrefix(filepath.Base(path), "we-clipboard-") {
		t.Errorf("clipboard image name = %q, want we-clipboard-*", filepath.Base(path))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("clipboard image temp file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("clipboard image mode = %o, want 600", perm)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(clipboardPNG) {
		t.Fatalf("clipboard image bytes = %q err=%v", data, err)
	}
	// The @mention makes the image an attachment on submit.
	_, attachments, err := expandAtMentions(buffer, ".")
	if err != nil {
		t.Fatalf("expandAtMentions: %v", err)
	}
	if len(attachments) != 1 || attachments[0].Type != "image" || attachments[0].MediaType != "image/png" {
		t.Fatalf("attachments = %+v, want one image block", attachments)
	}
}

func TestClipboardPasteImageSizeBound(t *testing.T) {
	tempDir := t.TempDir()
	oversized := strings.Repeat("x", llm.MaxImageBytes+1)
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		switch strings.Join(argv, " ") {
		case "xclip -selection clipboard -t TARGETS -o":
			return "TARGETS\nimage/png\n", true
		case "xclip -selection clipboard -t image/png -o":
			return oversized, true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, tempDir, stub)
	s := stubClipSession(t, p)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if len(s.editBuffer) != 0 {
		t.Fatalf("oversized image inserted: %d runes", len(s.editBuffer))
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "clipboard: image exceeds") {
		t.Fatalf("missing oversized image notice; transcript=%v", s.transcript)
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("oversized image saved to temp dir: %v", entries)
	}
}

func TestClipboardPasteTextWhenImageEmpty(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		switch strings.Join(argv, " ") {
		case "xclip -selection clipboard -t TARGETS -o":
			return "TARGETS\ntext/plain\n", true
		case "xclip -selection clipboard -out":
			return "PLAIN-TEXT", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), stub)
	s := stubClipSession(t, p)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	if got := string(s.editBuffer); got != "PLAIN-TEXT" {
		t.Fatalf("text paste buffer = %q, want PLAIN-TEXT", got)
	}
}

func TestClipboardPasteAsyncDelivery(t *testing.T) {
	release := make(chan struct{})
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "xclip -selection clipboard -out") {
			<-release
			return "ASYNC-TEXT", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), stub)
	s := stubClipSession(t, p)
	s.clipboardPasteCh = make(chan clipboardPaste, 1)
	s.handleKeyName(context.Background(), "ctrl+v", 0, nil)
	// The key handler returned without waiting for the clipboard read.
	if len(s.editBuffer) != 0 {
		t.Fatalf("clipboard read blocked the key handler: %q", string(s.editBuffer))
	}
	close(release)
	select {
	case res := <-s.clipboardPasteCh:
		s.applyClipboardPaste(0, res)
	case <-time.After(5 * time.Second):
		t.Fatal("clipboard result was not delivered to the event loop")
	}
	if got := string(s.editBuffer); got != "ASYNC-TEXT" {
		t.Fatalf("async paste buffer = %q, want ASYNC-TEXT", got)
	}
}

// clipCopyResult runs the copy path with a captured OSC 52 callback.
func clipCopyResult(t *testing.T, p clipboardPlatform, text string) (clipboardCopyResult, string, error) {
	t.Helper()
	var emitted string
	res, err := copyToSystemClipboard(context.Background(), p, text, func(s string) bool {
		emitted = s
		return true
	})
	return res, emitted, err
}

func TestClipboardCopyNativeFirstOnX11(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, stdin []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "xclip -selection clipboard") {
			return "", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), stub)
	res, emitted, err := clipCopyResult(t, p, "COPY-ME")
	if err != nil {
		t.Fatalf("copy error: %v", err)
	}
	if !res.Native || res.OSC52 {
		t.Fatalf("result = %+v, want native only on a desktop session", res)
	}
	if emitted != "" {
		t.Errorf("OSC 52 emitted on a desktop session: %q", emitted)
	}
	if stdin, ok := stub.stdinFor("xclip -selection clipboard"); !ok || stdin != "COPY-ME" {
		t.Errorf("xclip stdin = %q ok=%v, want COPY-ME", stdin, ok)
	}
}

func TestClipboardCopyWaylandAndTermuxCandidates(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		return "", matchClipCommand(argv, "wl-copy")
	}}
	p := clipPlatformWith("linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, t.TempDir(), stub)
	res, _, err := clipCopyResult(t, p, "WAYLAND-COPY")
	if err != nil || !res.Native {
		t.Fatalf("Wayland copy: res=%+v err=%v", res, err)
	}
	if !stub.called("wl-copy -t text/plain") {
		t.Fatalf("calls = %v, want wl-copy -t text/plain", stub.argv())
	}

	termux := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		return "", matchClipCommand(argv, "termux-clipboard-set")
	}}
	tp := clipPlatformWith("linux", map[string]string{"TERMUX_VERSION": "0.118"}, t.TempDir(), termux)
	if _, _, err := clipCopyResult(t, tp, "TERMUX-COPY"); err != nil {
		t.Fatalf("Termux copy error: %v", err)
	}
	if stdin, ok := termux.stdinFor("termux-clipboard-set"); !ok || stdin != "TERMUX-COPY" {
		t.Errorf("termux-clipboard-set stdin = %q ok=%v", stdin, ok)
	}
}

func TestClipboardCopyOSC52ForRemoteSession(t *testing.T) {
	for _, env := range []map[string]string{
		{"DISPLAY": ":0", "SSH_CONNECTION": "1.2.3.4 1 5.6.7.8 22"},
		{"DISPLAY": ":0", "SSH_CLIENT": "1.2.3.4 1 22"},
		{"DISPLAY": ":0", "MOSH_CONNECTION": "1.2.3.4 1 5.6.7.8 22"},
		{"DISPLAY": ":0", "WE_CLIPBOARD_OSC52": "1"},
	} {
		stub := &clipStub{}
		p := clipPlatformWith("linux", env, t.TempDir(), stub)
		res, emitted, err := clipCopyResult(t, p, "REMOTE-COPY")
		if err != nil {
			t.Fatalf("env %v: copy error: %v", env, err)
		}
		if !res.OSC52 || emitted != "REMOTE-COPY" {
			t.Fatalf("env %v: result=%+v emitted=%q, want OSC 52", env, res, emitted)
		}
	}
}

func TestClipboardCopyOSC52ForHeadlessSession(t *testing.T) {
	stub := &clipStub{}
	p := clipPlatformWith("linux", map[string]string{}, t.TempDir(), stub)
	res, emitted, err := clipCopyResult(t, p, "HEADLESS-COPY")
	if err != nil {
		t.Fatalf("headless copy error: %v", err)
	}
	if !res.OSC52 || res.Native || emitted != "HEADLESS-COPY" {
		t.Fatalf("result=%+v emitted=%q, want OSC 52 only", res, emitted)
	}
}

func TestClipboardCopyUnavailableErrors(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"x11", map[string]string{"DISPLAY": ":0"}, "Clipboard unavailable: install `xclip` or `xsel`, or check X11 access"},
		{"wayland", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "Clipboard unavailable: install `wl-clipboard` (`wl-copy`) or check Wayland access"},
		{"termux", map[string]string{"TERMUX_VERSION": "0.118"}, "Clipboard unavailable: install the Termux:API app and `termux-api` package"},
		{"windows", map[string]string{}, "Clipboard unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			goos := "linux"
			if tc.name == "windows" {
				goos = "windows"
			}
			p := clipPlatformWith(goos, tc.env, t.TempDir(), &clipStub{})
			res, emitted, err := clipCopyResult(t, p, "TEXT")
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if res.Native || res.OSC52 || emitted != "" {
				t.Fatalf("result = %+v emitted = %q, want nothing copied", res, emitted)
			}
		})
	}
}

func TestClipboardCopyOSC52SizeLimit(t *testing.T) {
	p := clipPlatformWith("linux", map[string]string{"WE_CLIPBOARD_OSC52": "1"}, t.TempDir(), &clipStub{})
	s, out := clipboardTestSession(t)
	s.clipboard = p
	s.rawMode = true
	s.lastResp = strings.Repeat("x", maxOSC52EncodedLength)
	if got := s.handleCopy(); !strings.Contains(got, "Clipboard unavailable: text exceeds the OSC 52 size limit") {
		t.Fatalf("oversized copy message = %q", got)
	}
	if strings.Contains(out.String(), "\x1b]52;c;") {
		t.Errorf("oversized copy emitted OSC 52: %q", out.String())
	}
	if s.emitOSC52(s.lastResp) {
		t.Error("emitOSC52 accepted a payload over the base64 limit")
	}
	if !s.emitOSC52(strings.Repeat("x", maxOSC52EncodedLength/4*3)) {
		t.Error("emitOSC52 rejected a payload within the base64 limit")
	}
}

func TestClipboardCopyWSLPowerShellTempFile(t *testing.T) {
	tempDir := t.TempDir()
	var inputPath, inputMode string
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		line := strings.Join(argv, " ")
		switch {
		case strings.HasPrefix(line, "wslpath -w "):
			inputPath = strings.TrimPrefix(line, "wslpath -w ")
			if info, err := os.Stat(inputPath); err == nil {
				inputMode = info.Mode().Perm().String()
			}
			return "C:\\Temp\\we-clipboard.txt", true
		case strings.HasPrefix(line, "powershell.exe") && strings.Contains(line, "Set-Clipboard"):
			if !strings.Contains(line, "C:\\Temp\\we-clipboard.txt") ||
				!strings.Contains(line, "[System.Text.Encoding]::UTF8") {
				return "", false
			}
			return "", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, tempDir, stub)
	res, emitted, err := clipCopyResult(t, p, "WSL-COPY-\u00e9")
	if err != nil || !res.Native || emitted != "" {
		t.Fatalf("WSL copy: res=%+v emitted=%q err=%v", res, emitted, err)
	}
	if inputPath == "" {
		t.Fatalf("wslpath not consulted: %v", stub.argv())
	}
	if inputMode != "-rw-------" {
		t.Errorf("WSL clipboard temp file mode = %q, want -rw-------", inputMode)
	}
	if _, err := os.Stat(inputPath); !os.IsNotExist(err) {
		t.Errorf("WSL clipboard temp file not removed: %v", err)
	}
}

func TestClipboardCopyWSLWindowsTerminalUsesOSC52(t *testing.T) {
	stub := &clipStub{}
	p := clipPlatformWith("linux", map[string]string{"WSL_DISTRO_NAME": "Ubuntu", "WT_SESSION": "abc"}, t.TempDir(), stub)
	res, emitted, err := clipCopyResult(t, p, "WT-COPY")
	if err != nil || !res.OSC52 || res.Native || emitted != "WT-COPY" {
		t.Fatalf("result=%+v emitted=%q err=%v, want OSC 52", res, emitted, err)
	}
	if stub.called("powershell.exe") {
		t.Fatalf("PowerShell consulted in Windows Terminal: %v", stub.argv())
	}
}

func TestClipboardCopyWindowsClipFallback(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		return "", matchClipCommand(argv, "clip")
	}}
	p := clipPlatformWith("windows", map[string]string{}, t.TempDir(), stub)
	res, emitted, err := clipCopyResult(t, p, "WIN-COPY")
	if err != nil || !res.Native || emitted != "" {
		t.Fatalf("Windows copy: res=%+v emitted=%q err=%v", res, emitted, err)
	}
	if stdin, ok := stub.stdinFor("clip"); !ok || stdin != "WIN-COPY" {
		t.Errorf("clip stdin = %q ok=%v", stdin, ok)
	}
}

func TestHandleCopyRoutesAndMessages(t *testing.T) {
	stub := &clipStub{handle: func(argv []string, _ []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "xclip -selection clipboard") {
			return "", true
		}
		return "", false
	}}
	p := clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), stub)
	s, out := clipboardTestSession(t)
	s.clipboard = p
	s.rawMode = true
	s.lastResp = "ASSISTANT-TEXT"
	if got := s.handleCopy(); got != "copied last assistant message" {
		t.Fatalf("native copy message = %q", got)
	}
	if strings.Contains(out.String(), "\x1b]52;c;") {
		t.Errorf("native copy also emitted OSC 52: %q", out.String())
	}
	s.clipboard = clipPlatformWith("linux", map[string]string{}, t.TempDir(), &clipStub{})
	out.Reset()
	if got := s.handleCopy(); got != "copied last assistant message (OSC 52)" {
		t.Fatalf("headless copy message = %q", got)
	}
	if !strings.Contains(out.String(), "\x1b]52;c;") {
		t.Errorf("headless copy did not emit OSC 52: %q", out.String())
	}
	s.clipboard = clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), &clipStub{})
	if got := s.handleCopy(); !strings.HasPrefix(got, "copy: Clipboard unavailable:") {
		t.Fatalf("failed copy message = %q", got)
	}
	s.rawMode = false
	if got := s.handleCopy(); got != "copy: clipboard copy is available in TUI raw mode; use /export in line mode" {
		t.Fatalf("line-mode copy message = %q", got)
	}
	s.rawMode = true
	s.lastResp = ""
	if got := s.handleCopy(); got != "copy: no assistant message yet" {
		t.Fatalf("empty copy message = %q", got)
	}
}

// EOF: "clipboard_platform_test.go"
