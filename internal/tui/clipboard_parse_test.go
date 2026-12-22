// File: "clipboard_parse_test.go"

package tui

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

func TestClipboardTextCandidatesByPlatform(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		goos string
		want [][]string
	}{
		{"linux x11", map[string]string{"DISPLAY": ":0"}, "linux", [][]string{
			{"xclip", "-selection", "clipboard", "-out"},
			{"xsel", "--clipboard", "--output"},
		}},
		{"linux wayland", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "linux", [][]string{
			{"wl-paste", "--no-newline", "--type", "text"},
		}},
		{"linux wayland and x11", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, "linux", [][]string{
			{"wl-paste", "--no-newline", "--type", "text"},
			{"xclip", "-selection", "clipboard", "-out"},
			{"xsel", "--clipboard", "--output"},
		}},
		{"termux", map[string]string{"TERMUX_VERSION": "0.118", "DISPLAY": ":0"}, "linux", [][]string{
			{"termux-clipboard-get"},
			{"xclip", "-selection", "clipboard", "-out"},
			{"xsel", "--clipboard", "--output"},
		}},
		{"linux headless", map[string]string{}, "linux", nil},
		{"linux wsl without display", map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, "linux", [][]string{
			powershellGetClipboardTextArgs(),
		}},
		{"linux wsl with x11", map[string]string{"WSL_DISTRO_NAME": "Ubuntu", "DISPLAY": ":0"}, "linux", [][]string{
			{"xclip", "-selection", "clipboard", "-out"},
			{"xsel", "--clipboard", "--output"},
			powershellGetClipboardTextArgs(),
		}},
		{"windows", map[string]string{}, "windows", [][]string{
			powershellGetClipboardTextArgs(),
		}},
		{"darwin", map[string]string{}, "darwin", [][]string{{"pbpaste"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := clipboardTextCandidates(clipPlatform(tc.goos, tc.env, t.TempDir()))
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("candidates = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClipboardTextCandidatesIgnoreNonWSLKernel(t *testing.T) {
	p := clipPlatform("linux", map[string]string{}, t.TempDir())
	p.ProcVersion = func() ([]byte, error) { return []byte("Linux version 6.8.0-generic"), nil }
	if wsl := p.isWSL(); wsl {
		t.Fatal("non-WSL kernel reported WSL")
	}
	p.ProcVersion = func() ([]byte, error) { return []byte("Linux version 5.15.153.1-microsoft-standard-WSL2"), nil }
	if wsl := p.isWSL(); !wsl {
		t.Fatal("WSL kernel release not detected")
	}
}

func TestPreferredClipboardImageMime(t *testing.T) {
	cases := []struct {
		name  string
		types []string
		want  string
	}{
		{"png preferred over jpeg", []string{"text/plain", "image/jpeg", "image/png"}, "image/png"},
		{"jpeg preferred over webp and gif", []string{"image/gif", "image/webp", "image/jpeg"}, "image/jpeg"},
		{"webp preferred over gif", []string{"image/gif", "image/webp"}, "image/webp"},
		{"gif only", []string{"TARGETS", "image/gif"}, "image/gif"},
		{"parameters preserved", []string{"image/png;charset=utf-8"}, "image/png;charset=utf-8"},
		{"other image type", []string{"image/bmp"}, "image/bmp"},
		{"no image type", []string{"TARGETS", "text/plain", "UTF8_STRING"}, ""},
		{"no types", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := preferredClipboardImageMime(tc.types); got != tc.want {
				t.Errorf("preferredClipboardImageMime(%v) = %q, want %q", tc.types, got, tc.want)
			}
		})
	}
}

func TestClipboardImageMimeHelpers(t *testing.T) {
	if !isSupportedClipboardImageMime("image/PNG") || !isSupportedClipboardImageMime("image/jpeg; q=1") {
		t.Error("supported image types rejected")
	}
	if isSupportedClipboardImageMime("image/bmp") {
		t.Error("unsupported image type accepted")
	}
	for mime, want := range map[string]string{
		"image/png":  "png",
		"image/jpeg": "jpg",
		"image/webp": "webp",
		"image/gif":  "gif",
	} {
		if got := clipboardImageExt(mime); got != want {
			t.Errorf("clipboardImageExt(%s) = %q, want %q", mime, got, want)
		}
	}
}

func TestClipboardAtMention(t *testing.T) {
	if got := clipboardAtMention("/tmp/we-clipboard-1.png"); got != "@/tmp/we-clipboard-1.png" {
		t.Errorf("plain mention = %q", got)
	}
	if got := clipboardAtMention("/tmp/with space/we-clipboard-1.png"); got != `@"/tmp/with space/we-clipboard-1.png"` {
		t.Errorf("quoted mention = %q", got)
	}
}

func TestClipboardPathsUnsafe(t *testing.T) {
	if clipboardPathsUnsafe([]string{"/tmp/ok.txt", "/tmp/also ok.txt"}) {
		t.Error("safe paths reported unsafe")
	}
	for _, path := range []string{"/tmp/bad\nname.txt", "/tmp/bad\x1b[31m.txt", "/tmp/bad\x7f.txt", "/tmp/bad\tname.txt"} {
		if !clipboardPathsUnsafe([]string{"/tmp/ok.txt", path}) {
			t.Errorf("path %q with control characters accepted", path)
		}
	}
}

func TestClipboardLines(t *testing.T) {
	got := clipboardLines([]byte("image/png\r\n  image/jpeg \n\n text/plain\n"))
	want := []string{"image/png", "image/jpeg", "text/plain"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("clipboardLines = %v, want %v", got, want)
	}
}

func TestPowershellClipboardScripts(t *testing.T) {
	text := strings.Join(powershellGetClipboardTextArgs(), " ")
	if !strings.Contains(text, "Get-Clipboard -Raw") || !strings.Contains(text, "Console]::OutputEncoding") {
		t.Errorf("powershell text read = %q", text)
	}
	files := strings.Join(powershellFileDropListArgs(), " ")
	if !strings.Contains(files, "GetFileDropList") {
		t.Errorf("powershell file list = %q", files)
	}
	image := strings.Join(powershellGetImageArgs(`C:\Temp\o'brien.png`), " ")
	if !strings.Contains(image, `C:\Temp\o''brien.png`) || !strings.Contains(image, "GetImage()") ||
		!strings.Contains(image, "ImageFormat]::Png") {
		t.Errorf("powershell image read = %q", image)
	}
}

func TestEscapeAppleScript(t *testing.T) {
	if got := escapeAppleScript(`/tmp/a"b\c.png`); got != `/tmp/a\"b\\c.png` {
		t.Errorf("escapeAppleScript = %q", got)
	}
	if script := macClipboardImageScript("/tmp/we-clipboard-1.png"); !strings.Contains(script, `outPath to "/tmp/we-clipboard-1.png"`) ||
		!strings.Contains(script, "PNGf") {
		t.Errorf("macOS image script = %q", script)
	}
}

func TestExtractOSC52Reply(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("hello"))
	cases := []struct {
		name      string
		data      string
		wantText  string
		wantDone  bool
		wantLeft  string
		wantFound bool
	}{
		{
			name:      "BEL reply with leftover",
			data:      "ab\x1b]52;c;" + encoded + "\x07cd",
			wantText:  "hello",
			wantDone:  true,
			wantLeft:  "abcd",
			wantFound: true,
		},
		{
			name:      "ST reply",
			data:      "\x1b]52;c;" + encoded + "\x1b\\",
			wantText:  "hello",
			wantDone:  true,
			wantFound: true,
		},
		{
			name:      "invalid base64",
			data:      "\x1b]52;c;!!!\x07",
			wantDone:  true,
			wantFound: false,
		},
		{
			name:      "empty payload",
			data:      "\x1b]52;c;\x07",
			wantDone:  true,
			wantFound: false,
		},
		{
			name:      "incomplete reply",
			data:      "\x1b]52;c;" + encoded,
			wantDone:  false,
			wantFound: false,
		},
		{
			name:      "no reply",
			data:      "plain user input",
			wantDone:  false,
			wantFound: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text, leftover, done := extractOSC52Reply([]byte(tc.data))
			if done != tc.wantDone {
				t.Fatalf("done = %v, want %v", done, tc.wantDone)
			}
			if text != tc.wantText {
				t.Fatalf("text = %q, want %q", text, tc.wantText)
			}
			if tc.wantFound && string(leftover) != tc.wantLeft {
				t.Fatalf("leftover = %q, want %q", string(leftover), tc.wantLeft)
			}
		})
	}
}

func TestCappedBufferLimit(t *testing.T) {
	var b cappedBuffer
	b.limit = 4
	if n, err := b.Write([]byte("ab")); err != nil || n != 2 {
		t.Fatalf("write 1: n=%d err=%v", n, err)
	}
	if b.overflow || string(b.data) != "ab" {
		t.Fatalf("after write 1: data=%q overflow=%v", b.data, b.overflow)
	}
	if n, err := b.Write([]byte("cdef")); err != nil || n != 4 {
		t.Fatalf("write 2: n=%d err=%v", n, err)
	}
	if !b.overflow || string(b.data) != "abcd" {
		t.Fatalf("after write 2: data=%q overflow=%v", b.data, b.overflow)
	}
	if n, err := b.Write([]byte("z")); err != nil || n != 1 {
		t.Fatalf("write 3: n=%d err=%v", n, err)
	}
	if !b.overflow || string(b.data) != "abcd" {
		t.Fatalf("after write 3: data=%q overflow=%v", b.data, b.overflow)
	}
}

// EOF: "clipboard_parse_test.go"
