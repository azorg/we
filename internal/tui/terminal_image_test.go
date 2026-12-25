// File: "terminal_image_test.go"

package tui

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/markdown"
)

// imageTestEnv builds a fake terminal environment from key/value pairs.
func imageTestEnv(pairs ...string) ImageEnv {
	values := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		values[pairs[i]] = pairs[i+1]
	}
	return ImageEnv{Getenv: func(name string) string { return values[name] }, GOOS: "linux"}
}

// useImageTestEnv installs a fake terminal environment for the duration of a
// test so capability detection does not depend on the host terminal.
func useImageTestEnv(t *testing.T, pairs ...string) {
	t.Helper()
	prev := imageEnv
	imageEnv = imageTestEnv(pairs...)
	t.Cleanup(func() { imageEnv = prev })
}

// testPNGBase64 returns base64 PNG data with the given pixel dimensions: the
// header is valid PNG (signature + IHDR) so the dimension decoder accepts it.
func testPNGBase64(w, h int) string {
	raw := make([]byte, 33)
	copy(raw, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	binary.BigEndian.PutUint32(raw[8:12], 13)
	copy(raw[12:16], "IHDR")
	binary.BigEndian.PutUint32(raw[16:20], uint32(w))
	binary.BigEndian.PutUint32(raw[20:24], uint32(h))
	return base64.StdEncoding.EncodeToString(raw)
}

// renderFrameRaw renders one frame and returns the raw stream (escapes kept).
func renderFrameRaw(t *testing.T, s *session, cols, rows int) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "frame-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.renderRawAt(f, s.editBuffer, cols, rows)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInlineImageDefaultsToFullWidth(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newImageTestSession(t, "image/png", testPNGBase64(400, 300))
	if got := s.inlineImageWidthCells(); got != 0 {
		t.Fatalf("default imageWidthCells = %d, want 0 (full width)", got)
	}
	img := &transcriptImage{Data: testPNGBase64(400, 300), MediaType: "image/png", WidthPx: 400, HeightPx: 300}
	rows, ok := s.imageGraphicsRows(img, 80)
	if !ok {
		t.Fatal("default full-width image did not emit graphics")
	}
	controls, _ := kittyRowControls(rows[0])
	if got := kittyControlValue(controls, "c"); got != 45 {
		t.Fatalf("default image columns = %d, want natural width 45", got)
	}
	s.cfg.Terminal.ImageWidthCells = 20
	rows, ok = s.imageGraphicsRows(img, 80)
	if !ok {
		t.Fatal("configured image did not emit graphics")
	}
	controls, _ = kittyRowControls(rows[0])
	if got := kittyControlValue(controls, "c"); got != 20 {
		t.Fatalf("configured image columns = %d, want 20", got)
	}
}

func TestInlineImageNaturalSizeAndDownscale(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newImageTestSession(t, "image/png", testPNGBase64(16, 16))
	for _, tc := range []struct {
		name     string
		widthPx  int
		heightPx int
		maxCells int
		wantCols int
		wantRows int
	}{
		{name: "small emoji stays small", widthPx: 16, heightPx: 16, maxCells: 0, wantCols: 2, wantRows: 1},
		{name: "small ignores configured cap", widthPx: 16, heightPx: 16, maxCells: 40, wantCols: 2, wantRows: 1},
		{name: "large scales down to width", widthPx: 1600, heightPx: 900, maxCells: 0, wantCols: 80, wantRows: 23},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.cfg.Terminal.ImageWidthCells = tc.maxCells
			img := &transcriptImage{
				Data: testPNGBase64(tc.widthPx, tc.heightPx), MediaType: "image/png",
				WidthPx: tc.widthPx, HeightPx: tc.heightPx,
			}
			rows, ok := s.imageGraphicsRows(img, 80)
			if !ok {
				t.Fatal("graphics rows not built")
			}
			controls, _ := kittyRowControls(rows[0])
			if got := kittyControlValue(controls, "c"); got != tc.wantCols {
				t.Errorf("columns = %d, want %d", got, tc.wantCols)
			}
			if got := kittyControlValue(controls, "r"); got != tc.wantRows {
				t.Errorf("rows = %d, want %d", got, tc.wantRows)
			}
		})
	}
}

// simulateFrame applies cursor positioning, line clears and printable cells
// from one raw TUI frame to a simple screen grid; non-text terminal escapes
// (Kitty APC, iTerm2 OSC, SGR) are ignored.
func simulateFrame(raw string, cols, rows int) [][]rune {
	grid := make([][]rune, rows)
	for y := range grid {
		grid[y] = make([]rune, cols)
		for x := range grid[y] {
			grid[y][x] = ' '
		}
	}
	cx, cy := 0, 0
	put := func(r rune) {
		if cy < 0 || cy >= rows || cx < 0 || cx >= cols {
			return
		}
		w := markdown.VisibleWidth(string(r))
		if w < 1 {
			w = 1
		}
		grid[cy][cx] = r
		for i := 1; i < w && cx+i < cols; i++ {
			grid[cy][cx+i] = ' '
		}
		if cx+w < cols {
			cx += w
		}
	}
	for i := 0; i < len(raw); {
		if raw[i] == '\r' {
			cx = 0
			i++
			continue
		}
		if raw[i] == '\n' {
			if cy < rows-1 {
				cy++
			}
			cx = 0
			i++
			continue
		}
		if raw[i] != 0x1b {
			r, size := utf8.DecodeRuneInString(raw[i:])
			put(r)
			i += size
			continue
		}
		if i+1 >= len(raw) {
			break
		}
		switch raw[i+1] {
		case '[':
			j := i + 2
			for j < len(raw) && (raw[j] < 0x40 || raw[j] > 0x7e) {
				j++
			}
			if j >= len(raw) {
				i = j
				continue
			}
			params := raw[i+2 : j]
			final := raw[j]
			i = j + 1
			switch final {
			case 'H':
				cy, cx = 0, 0
				parts := strings.Split(params, ";")
				if len(parts) > 0 {
					_, _ = fmt.Sscanf(parts[0], "%d", &cy)
				}
				if len(parts) > 1 {
					_, _ = fmt.Sscanf(parts[1], "%d", &cx)
				}
				if cy > 0 {
					cy--
				}
				if cx > 0 {
					cx--
				}
			case 'J':
				if params == "2" || params == "3" {
					for y := range grid {
						for x := range grid[y] {
							grid[y][x] = ' '
						}
					}
				}
			case 'K':
				if cy >= 0 && cy < rows {
					for x := range grid[cy] {
						grid[cy][x] = ' '
					}
				}
			}
		case '_':
			j := i + 2
			for j+1 < len(raw) && (raw[j] != 0x1b || raw[j+1] != '\\') {
				j++
			}
			if j+1 < len(raw) {
				j += 2
			}
			i = j
		case ']':
			j := i + 2
			for j < len(raw) {
				if raw[j] == 0x07 {
					j++
					break
				}
				if raw[j] == 0x1b && j+1 < len(raw) && raw[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j
		default:
			i += 2
		}
	}
	return grid
}

func TestInlineImageScrollbarColumnStaysIntact(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newTranscriptTestSession(t)
	s.bindings = LoadKeybindings("")
	s.scrollbarMode = "always"
	for i := 0; i < 40; i++ {
		s.say(fmt.Sprintf("line-%03d", i))
	}
	s.beginUserGroup("look @pic.png")
	s.appendUserImages([]llm.ContentBlock{{Type: "image", MediaType: "image/png", Data: testPNGBase64(100, 100)}})
	const cols, rows = 80, 24
	checkScrollbar := func(stage string) {
		t.Helper()
		raw := renderFrameRaw(t, s, cols, rows)
		grid := simulateFrame(raw, cols, rows)
		if len(s.lastImageBlocks) == 0 {
			t.Fatalf("%s: no inline image block rendered", stage)
		}
		// The last column of every visible transcript row, including rows
		// occupied by the image, carries the scrollbar track or thumb.
		for row := 0; row < s.renderedVisible; row++ {
			got := grid[row][cols-1]
			if got != '│' && got != '┃' {
				t.Fatalf("%s: row %d scrollbar cell = %q, want track/thumb (image=%v)",
					stage, row, got, isImageCovered(s.lastImageBlocks, row))
			}
		}
	}
	checkScrollbar("initial")
	s.scrollWheel(1)
	checkScrollbar("scrolled")
}

func TestInlineImageScrollbarCellsClearOnIdle(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newTranscriptTestSession(t)
	s.rawMode = true
	s.scrollbarMode = "auto"
	for range 40 {
		s.say("transcript line")
	}
	s.beginUserGroup("look @pic.png")
	s.appendUserImages([]llm.ContentBlock{{Type: "image", MediaType: "image/png", Data: testPNGBase64(100, 100)}})
	const cols, rows = 80, 24
	s.scrollBottom()
	shown := renderFrameRaw(t, s, cols, rows)
	if len(s.lastImageBlocks) == 0 || !s.scrollbarShown {
		t.Fatal("test requires a visible image and scrollbar")
	}
	s.scrollbarVisibleUntil = time.Now().Add(-time.Second)
	hidden := renderFrameRaw(t, s, cols, rows)
	grid := simulateFrame(shown+hidden, cols, rows)
	for row := 0; row < s.renderedVisible; row++ {
		if cell := grid[row][cols-1]; cell == '│' || cell == '┃' {
			t.Errorf("row %d still has scrollbar cell %q (image=%v)", row, cell, isImageCovered(s.lastImageBlocks, row))
		}
	}
}

func isImageCovered(blocks []frameImageBlock, row int) bool {
	for _, blk := range blocks {
		if row >= blk.First && row <= blk.Last {
			return true
		}
	}
	return false
}

func TestDetectImageProtocolEnvironments(t *testing.T) {
	cases := []struct {
		name string
		env  ImageEnv
		want ImageProtocol
	}{
		{"unknown terminal", imageTestEnv("TERM", "xterm-256color"), ImageProtocolNone},
		{"empty environment", imageTestEnv(), ImageProtocolNone},
		{"tmux env", imageTestEnv("TMUX", "/tmp/tmux-1000/default,1,0", "TERM_PROGRAM", "kitty", "KITTY_WINDOW_ID", "1"), ImageProtocolNone},
		{"tmux TERM", imageTestEnv("TERM", "tmux-256color", "TERM_PROGRAM", "kitty"), ImageProtocolNone},
		{"screen TERM", imageTestEnv("TERM", "screen-256color", "TERM_PROGRAM", "kitty"), ImageProtocolNone},
		{"kitty TERM_PROGRAM", imageTestEnv("TERM_PROGRAM", "kitty"), ImageProtocolKitty},
		{"kitty window id", imageTestEnv("KITTY_WINDOW_ID", "3"), ImageProtocolKitty},
		{"ghostty TERM_PROGRAM", imageTestEnv("TERM_PROGRAM", "ghostty"), ImageProtocolKitty},
		{"ghostty TERM", imageTestEnv("TERM", "xterm-ghostty"), ImageProtocolKitty},
		{"ghostty resources", imageTestEnv("GHOSTTY_RESOURCES_DIR", "/usr/share/ghostty"), ImageProtocolKitty},
		{"wezterm pane", imageTestEnv("WEZTERM_PANE", "0"), ImageProtocolKitty},
		{"wezterm TERM_PROGRAM", imageTestEnv("TERM_PROGRAM", "wezterm"), ImageProtocolKitty},
		{"warp TERM_PROGRAM", imageTestEnv("TERM_PROGRAM", "warpterminal"), ImageProtocolKitty},
		{"warp session", imageTestEnv("WARP_SESSION_ID", "abc"), ImageProtocolKitty},
		{"warp terminal session", imageTestEnv("WARP_TERMINAL_SESSION_UUID", "abc"), ImageProtocolKitty},
		{"herdr", imageTestEnv("TERM_PROGRAM", "herdr"), ImageProtocolKitty},
		{"rex", imageTestEnv("TERM_PROGRAM", "rex"), ImageProtocolKitty},
		{"orca without protocol", imageTestEnv("TERM_PROGRAM", "orca"), ImageProtocolNone},
		{"orca kitty protocol", imageTestEnv("TERM_PROGRAM", "orca", "ORCA_IMAGE_PROTOCOL", "kitty"), ImageProtocolKitty},
		{"orca leaked kitty window", imageTestEnv("TERM_PROGRAM", "orca", "KITTY_WINDOW_ID", "1"), ImageProtocolKitty},
		{"iterm TERM_PROGRAM", imageTestEnv("TERM_PROGRAM", "iTerm.app"), ImageProtocolITerm2},
		{"iterm session", imageTestEnv("ITERM_SESSION_ID", "w0t0p0"), ImageProtocolITerm2},
		{"windows terminal", imageTestEnv("WT_SESSION", "abc"), ImageProtocolNone},
		{"vscode", imageTestEnv("TERM_PROGRAM", "vscode"), ImageProtocolNone},
		{"zed", imageTestEnv("TERM_PROGRAM", "zed"), ImageProtocolNone},
		{"alacritty TERM", imageTestEnv("TERM", "alacritty"), ImageProtocolNone},
		{"alacritty window", imageTestEnv("ALACRITTY_WINDOW_ID", "1"), ImageProtocolNone},
		{"jetbrains", imageTestEnv("TERMINAL_EMULATOR", "jetbrains-jediterm"), ImageProtocolNone},
		{"windows console", ImageEnv{Getenv: func(string) string { return "" }, GOOS: "windows"}, ImageProtocolNone},
	}
	for _, tc := range cases {
		if got := detectImageProtocol(tc.env, "auto", true); got != tc.want {
			t.Errorf("%s: detectImageProtocol = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestDetectImageProtocolConfigOverrides(t *testing.T) {
	tmux := imageTestEnv("TMUX", "1", "TERM_PROGRAM", "kitty")
	kitty := imageTestEnv("TERM_PROGRAM", "kitty")
	plain := imageTestEnv("TERM", "xterm-256color")
	cases := []struct {
		name   string
		env    ImageEnv
		images string
		show   bool
		want   ImageProtocol
	}{
		{"auto kitty", kitty, "auto", true, ImageProtocolKitty},
		{"auto empty", kitty, "", true, ImageProtocolKitty},
		{"auto plain", plain, "auto", true, ImageProtocolNone},
		{"forced kitty on plain", plain, "kitty", true, ImageProtocolKitty},
		{"forced iterm2", plain, "iterm2", true, ImageProtocolITerm2},
		{"forced false", kitty, "false", true, ImageProtocolNone},
		{"showImages off", kitty, "auto", false, ImageProtocolNone},
		{"showImages off with kitty", kitty, "kitty", false, ImageProtocolNone},
		{"configured kitty in tmux", tmux, "kitty", true, ImageProtocolKitty},
		{"auto in tmux", tmux, "auto", true, ImageProtocolNone},
	}
	for _, tc := range cases {
		if got := detectImageProtocol(tc.env, tc.images, tc.show); got != tc.want {
			t.Errorf("%s: detectImageProtocol = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestEncodeKittyImageChunks(t *testing.T) {
	small := encodeKittyImage("QUJD", 12, 6, 4242)
	want := "\x1b_Ga=T,f=100,q=2,C=1,c=12,r=6,i=4242;QUJD\x1b\\"
	if small != want {
		t.Fatalf("small kitty escape = %q, want %q", small, want)
	}
	payload := strings.Repeat("A", kittyImageChunkSize*2+10)
	esc := encodeKittyImage(payload, 40, 20, 7)
	chunks := strings.Split(esc, "\x1b\\")
	if len(chunks) != 4 || chunks[3] != "" {
		t.Fatalf("want 3 chunks, got %d", len(chunks)-1)
	}
	if !strings.HasPrefix(chunks[0], "\x1b_Ga=T,f=100,q=2,C=1,c=40,r=20,i=7,m=1;") {
		t.Fatalf("first chunk controls wrong: %q", chunks[0][:60])
	}
	if !strings.HasPrefix(chunks[1], "\x1b_Gm=1;") {
		t.Fatalf("middle chunk wrong: %q", chunks[1][:20])
	}
	if !strings.HasPrefix(chunks[2], "\x1b_Gm=0;") {
		t.Fatalf("last chunk wrong: %q", chunks[2][:20])
	}
	restored := ""
	for _, chunk := range chunks[:3] {
		_, body, ok := strings.Cut(chunk, ";")
		if !ok {
			t.Fatalf("chunk without payload: %q", chunk)
		}
		restored += body
	}
	if restored != payload {
		t.Fatalf("chunked payload differs: %d vs %d bytes", len(restored), len(payload))
	}
}

func TestEncodeITerm2ImageParams(t *testing.T) {
	esc := encodeITerm2Image("QUJD", 30)
	wantPrefix := "\x1b]1337;File=inline=1;size=3;width=30;height=auto:QUJD"
	if !strings.HasPrefix(esc, wantPrefix) || !strings.HasSuffix(esc, "\x07") {
		t.Fatalf("iterm2 escape = %q", esc)
	}
	// Padding is not counted in the decoded size.
	if got := base64DecodedLen("QUJDRA=="); got != 4 {
		t.Fatalf("base64DecodedLen = %d, want 4", got)
	}
}

func TestParseCellSizeResponseCases(t *testing.T) {
	cell, ok := parseCellSizeResponse("6;18;9t")
	if !ok || cell.WidthPx != 9 || cell.HeightPx != 18 {
		t.Fatalf("bare CSI tail = %+v ok=%v", cell, ok)
	}
	cell, ok = parseCellSizeResponse("\x1b[6;20;10t")
	if !ok || cell.WidthPx != 10 || cell.HeightPx != 20 {
		t.Fatalf("full sequence = %+v ok=%v", cell, ok)
	}
	for _, bad := range []string{"", "t", "6;18t", "6;0;9t", "6;18;0t", "5;18;9t", "6;x;9t", "A"} {
		if _, ok := parseCellSizeResponse(bad); ok {
			t.Errorf("parseCellSizeResponse(%q) accepted", bad)
		}
	}
}

func TestCalculateImageCellSizeCases(t *testing.T) {
	cell := ImageCellSize{WidthPx: 9, HeightPx: 18}
	columns, rows := calculateImageCellSize(800, 600, 60, 30, cell, false)
	if columns != 60 || rows != 23 {
		t.Errorf("800x600 in 60x30 = %dx%d, want 60x23", columns, rows)
	}
	columns, rows = calculateImageCellSize(800, 600, 60, 30, cell, true)
	if columns != 60 || rows != 23 {
		t.Errorf("800x600 optimized = %dx%d, want 60x23", columns, rows)
	}
	// A 4:1 image stays at least one row high and one column wide.
	columns, rows = calculateImageCellSize(4000, 100, 60, 30, cell, false)
	if columns != 60 || rows < 1 {
		t.Errorf("4000x100 = %dx%d", columns, rows)
	}
	// Tall images are bounded by the row cap.
	columns, rows = calculateImageCellSize(100, 9000, 60, 30, cell, false)
	if rows != 30 || columns < 1 {
		t.Errorf("100x9000 = %dx%d, want rows 30", columns, rows)
	}
	// Small images keep their natural pixel size instead of stretching.
	columns, rows = calculateImageCellSize(18, 36, 60, 30, cell, false)
	if columns != 2 || rows != 2 {
		t.Errorf("18x36 natural size = %dx%d, want 2x2", columns, rows)
	}
	// Degenerate geometry falls back to the default cell size without dividing
	// by zero.
	if columns, rows := calculateImageCellSize(0, 0, 60, 30, ImageCellSize{}, false); columns < 1 || rows < 1 {
		t.Errorf("zero geometry = %dx%d", columns, rows)
	}
}

func TestDecodeImageDimensionsFormats(t *testing.T) {
	if w, h, ok := decodeImageDimensions(testPNGBase64(120, 80), "image/png"); !ok || w != 120 || h != 80 {
		t.Errorf("png = %dx%d ok=%v, want 120x80", w, h, ok)
	}
	jpeg := []byte{0xff, 0xd8, 0xff, 0xc0, 0x00, 0x11, 0x08, 0x00, 0x40, 0x00, 0x50, 0x03}
	if w, h, ok := decodeImageDimensions(base64.StdEncoding.EncodeToString(jpeg), "image/jpeg"); !ok || w != 80 || h != 64 {
		t.Errorf("jpeg = %dx%d ok=%v, want 80x64", w, h, ok)
	}
	gif := []byte("GIF89a\x20\x00\x10\x00")
	if w, h, ok := decodeImageDimensions(base64.StdEncoding.EncodeToString(gif), "image/gif"); !ok || w != 32 || h != 16 {
		t.Errorf("gif = %dx%d ok=%v, want 32x16", w, h, ok)
	}
	webp := make([]byte, 30)
	copy(webp, "RIFF")
	copy(webp[8:], "WEBP")
	copy(webp[12:], "VP8X")
	webp[24], webp[27] = 0x1f, 0x0f
	if w, h, ok := decodeImageDimensions(base64.StdEncoding.EncodeToString(webp), "image/webp"); !ok || w != 32 || h != 16 {
		t.Errorf("webp = %dx%d ok=%v, want 32x16", w, h, ok)
	}
	for _, bad := range []struct{ data, mime string }{
		{"", "image/png"},
		{"not-base64!", "image/png"},
		{base64.StdEncoding.EncodeToString([]byte("short")), "image/png"},
		{testPNGBase64(1, 1), "image/bmp"},
		{base64.StdEncoding.EncodeToString([]byte("GIF87a")), "image/gif"},
	} {
		if _, _, ok := decodeImageDimensions(bad.data, bad.mime); ok {
			t.Errorf("decodeImageDimensions(%q, %q) accepted", bad.data, bad.mime)
		}
	}
}

// newImageTestSession builds a raw-mode session with one user image element.
func newImageTestSession(t *testing.T, mediaType, data string) *session {
	t.Helper()
	s := newTranscriptTestSession(t)
	s.beginUserGroup("look @pic.png")
	s.appendUserImages([]llm.ContentBlock{{Type: "image", MediaType: mediaType, Data: data}})
	return s
}

func TestTranscriptInlineImageKittyEscape(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newImageTestSession(t, "image/png", testPNGBase64(400, 300))
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	idx := strings.Index(joined, kittyImagePrefix)
	if idx < 0 {
		t.Fatalf("no Kitty escape in transcript:\n%q", joined)
	}
	row := lines[0]
	for i, line := range lines {
		if strings.Contains(line, kittyImagePrefix) {
			row = line
			if i+1 < len(lines) {
				// The rows below the escape are reserved for the placement.
				if lines[i+1] != "" {
					t.Errorf("row after the Kitty escape is not blank: %q", lines[i+1])
				}
			}
			break
		}
	}
	for _, want := range []string{"a=T", "f=100", "q=2", "C=1", "c=", "r=", "i="} {
		if !strings.Contains(row, want) {
			t.Errorf("Kitty escape missing %q: %q", want, row[:80])
		}
	}
	if strings.Contains(joined, "]1337;") {
		t.Errorf("iTerm2 escape emitted on a Kitty terminal")
	}
	if strings.Contains(joined, "[image image/png]") {
		t.Errorf("fallback label rendered next to the graphics image")
	}
	// The escape must be one row: no wrap or prefix may break the sequence.
	if strings.HasPrefix(row, " ") || !strings.HasPrefix(row, kittyImagePrefix) {
		t.Errorf("Kitty row is not a bare escape: %q", row[:20])
	}
	if strings.Count(row, "\x1b\\") == 0 {
		t.Errorf("Kitty escape is not terminated")
	}
}

func TestTranscriptInlineImageITerm2Escape(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "iTerm.app")
	s := newImageTestSession(t, "image/png", testPNGBase64(400, 300))
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	idx := strings.Index(joined, iterm2ImagePrefix)
	if idx < 0 {
		t.Fatalf("no iTerm2 escape in transcript:\n%q", joined)
	}
	if strings.Contains(joined, kittyImagePrefix) {
		t.Errorf("Kitty escape emitted on an iTerm2 terminal")
	}
	escapeRow := ""
	for i, line := range lines {
		if strings.Contains(line, iterm2ImagePrefix) {
			escapeRow = line
			if i > 0 && lines[i-1] != "" {
				t.Errorf("row above the iTerm2 escape is not blank: %q", lines[i-1])
			}
			break
		}
	}
	if !strings.HasPrefix(escapeRow, "\x1b[") || !strings.HasSuffix(escapeRow, "\x07") {
		t.Fatalf("iTerm2 row = %q", escapeRow[:40])
	}
	for _, want := range []string{"inline=1", "size=", "width=", "height=auto"} {
		if !strings.Contains(escapeRow, want) {
			t.Errorf("iTerm2 escape missing %q", want)
		}
	}
	if span := terminalImageRowSpan(escapeRow); span < 1 {
		t.Errorf("iTerm2 row span = %d", span)
	}
}

func TestTranscriptInlineImageFallback(t *testing.T) {
	png := testPNGBase64(400, 300)
	cases := []struct {
		name      string
		env       []string
		mediaType string
		data      string
		images    string
		show      bool
	}{
		{name: "tmux", env: []string{"TMUX", "1", "TERM_PROGRAM", "kitty"}, mediaType: "image/png", data: png, images: "auto", show: true},
		{name: "screen", env: []string{"TERM", "screen-256color"}, mediaType: "image/png", data: png, images: "auto", show: true},
		{name: "unknown terminal", env: []string{"TERM", "xterm-256color"}, mediaType: "image/png", data: png, images: "auto", show: true},
		{name: "showImages false", env: []string{"TERM_PROGRAM", "kitty"}, mediaType: "image/png", data: png, images: "auto", show: false},
		{name: "images false", env: []string{"TERM_PROGRAM", "kitty"}, mediaType: "image/png", data: png, images: "false", show: true},
		{name: "kitty with jpeg payload", env: []string{"TERM_PROGRAM", "kitty"}, mediaType: "image/jpeg", data: png, images: "auto", show: true},
		{name: "iterm2 with webp payload", env: []string{"TERM_PROGRAM", "iTerm.app"}, mediaType: "image/webp", data: png, images: "auto", show: true},
		{name: "unknown geometry", env: []string{"TERM_PROGRAM", "kitty"}, mediaType: "image/png", data: base64.StdEncoding.EncodeToString([]byte("not an image")), images: "auto", show: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useImageTestEnv(t, tc.env...)
			s := newImageTestSession(t, tc.mediaType, tc.data)
			s.cfg.Terminal.Images = tc.images
			s.cfg.Terminal.ShowImages = tc.show
			lines, _, _, _ := s.buildTranscriptData(80, false)
			joined := strings.Join(lines, "\n")
			if strings.Contains(joined, kittyImagePrefix) || strings.Contains(joined, "]1337;") {
				t.Fatalf("graphics escape emitted: %q", joined)
			}
			if !strings.Contains(joined, "[image "+tc.mediaType+"]") {
				t.Fatalf("fallback label missing:\n%s", joined)
			}
			if !strings.Contains(joined, "> look @pic.png") {
				t.Fatalf("@path label missing:\n%s", joined)
			}
		})
	}
}

func TestInlineImageNoEscapesUnderTmux(t *testing.T) {
	useImageTestEnv(t, "TMUX", "/tmp/tmux-1000/default,1,0", "TERM_PROGRAM", "kitty", "KITTY_WINDOW_ID", "1")
	s := newImageTestSession(t, "image/png", testPNGBase64(400, 300))
	frame := renderFrameRaw(t, s, 80, 24)
	if strings.Contains(frame, kittyImagePrefix) || strings.Contains(frame, "]1337;") {
		t.Fatalf("graphics escape reached the tmux frame")
	}
	if !strings.Contains(frame, "[image image/png]") {
		t.Fatalf("fallback label missing from the frame")
	}
}

func TestInlineImageFrameDrawsKittyLastAndRedraws(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newImageTestSession(t, "image/png", testPNGBase64(100, 50))
	s.cfg.Terminal.ImageWidthCells = 20
	first := renderFrameRaw(t, s, 80, 24)
	if !strings.Contains(first, kittyImagePrefix) {
		t.Fatalf("first frame has no Kitty escape")
	}
	// The placement is sent after the footer rows: no clear follows it.
	idx := strings.LastIndex(first, kittyImagePrefix)
	if idx < 0 {
		t.Fatalf("Kitty escape missing")
	}
	tail := first[idx:]
	if strings.Contains(tail, "\x1b[2K") {
		t.Errorf("a row clear follows the Kitty placement")
	}
	// An unchanged frame does not re-send the placement.
	second := renderFrameRaw(t, s, 80, 24)
	if strings.Contains(second, kittyImagePrefix) {
		t.Errorf("unchanged frame re-sent the Kitty placement")
	}
	// A change in a row the placement covers re-sends it: enough output pushes
	// the image anchor out of the viewport, so the placement is dropped and
	// re-sent at its cropped position.
	for i := 0; i < 30; i++ {
		s.say("tail line pushes the image")
	}
	third := renderFrameRaw(t, s, 80, 24)
	if strings.Contains(third, "\x1b[2J") {
		t.Fatalf("frame was fully redrawn")
	}
	if !strings.Contains(third, deleteAllKittyPlacements) {
		t.Errorf("stale Kitty placements were not deleted")
	}
	if !strings.Contains(third, kittyImagePrefix) {
		t.Errorf("moved Kitty placement was not re-sent")
	}
}

func TestInlineImageTopCropWhenScrolled(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newImageTestSession(t, "image/png", testPNGBase64(100, 50))
	s.cfg.Terminal.ImageWidthCells = 20
	rows, ok := s.imageGraphicsRows(&transcriptImage{Data: testPNGBase64(100, 50), MediaType: "image/png", WidthPx: 100, HeightPx: 50}, 80)
	if !ok || len(rows) < 3 {
		t.Fatalf("graphics rows = %d ok=%v, want at least 3", len(rows), ok)
	}
	span := terminalImageRowSpan(rows[0])
	full := []string{"You:", "> look @pic.png"}
	full = append(full, rows...)
	// The window starts below the anchor: the placement is re-anchored at the
	// top of the viewport with the hidden rows cropped away.
	window := full[4:]
	blocks := frameImageLayout(full, window, 4, len(window))
	kits := kittyImageBlocks(blocks)
	if len(kits) != 1 {
		t.Fatalf("blocks = %+v, want one top-cropped placement", blocks)
	}
	if kits[0].Anchor != 0 || kits[0].First != 0 {
		t.Errorf("top-cropped placement anchored at %d (first %d), want row 0", kits[0].Anchor, kits[0].First)
	}
	if got := terminalImageRowSpan(kits[0].Line); got != span-2 {
		t.Errorf("cropped span = %d, want %d", got, span-2)
	}
	if !strings.Contains(kits[0].Line, ",y=") {
		t.Errorf("cropped escape has no source offset: %q", kits[0].Line)
	}
	// A window entirely below the placement keeps no block from it.
	withTail := append(append([]string(nil), full...), "tail after the image")
	below := frameImageLayout(withTail, []string{"tail after the image"}, len(withTail)-1, 1)
	if len(kittyImageBlocks(below)) != 0 {
		t.Errorf("blocks = %+v, want none", below)
	}
}

func TestInlineImageClippedToTranscriptViewport(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	// A 100x2000 image scaled to 60 cells is far taller than a 24-row screen.
	s := newImageTestSession(t, "image/png", testPNGBase64(100, 2000))
	s.cfg.Terminal.ImageWidthCells = 60
	rows, ok := s.imageGraphicsRows(&transcriptImage{Data: testPNGBase64(100, 2000), MediaType: "image/png", WidthPx: 100, HeightPx: 2000}, 80)
	if !ok {
		t.Fatalf("image graphics rows not built")
	}
	span := terminalImageRowSpan(rows[0])
	if span < 2 {
		t.Fatalf("tall image span = %d, want > 1", span)
	}
	clipped := clipKittyImageRow(rows[0], 0, 3)
	if got := terminalImageRowSpan(clipped); got != 3 {
		t.Fatalf("clipped span = %d, want 3", got)
	}
	if !strings.Contains(clipped, ",h=") || !strings.Contains(clipped, ",y=0") {
		t.Errorf("clipped escape lacks the source crop controls: %q", clipped)
	}
	if !strings.HasSuffix(clipped, rows[0][len(rows[0])-1:]) {
		t.Errorf("clipped escape lost its payload tail")
	}
	blocks := frameImageLayout([]string{rows[0]}, []string{rows[0]}, 0, 3)
	if len(blocks) != 1 || blocks[0].Last != 2 {
		t.Fatalf("frame blocks = %+v, want a 3-row block", blocks)
	}
	for _, row := range []int{0, 1, 2} {
		if !frameImageSuppressed(blocks, row) {
			t.Errorf("covered row %d is not suppressed: %+v", row, blocks)
		}
	}
	if frameImageSuppressed(blocks, 3) {
		t.Errorf("row below the placement is suppressed: %+v", blocks)
	}
}

func TestInlineImageCellSizeQueryApplied(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newImageTestSession(t, "image/png", testPNGBase64(400, 300))
	before, ok := s.imageGraphicsRows(&transcriptImage{Data: testPNGBase64(400, 300), MediaType: "image/png", WidthPx: 400, HeightPx: 300}, 80)
	if !ok {
		t.Fatalf("no graphics rows")
	}
	s.applyImageCellSize(ImageCellSize{WidthPx: 20, HeightPx: 10})
	after, ok := s.imageGraphicsRows(&transcriptImage{Data: testPNGBase64(400, 300), MediaType: "image/png", WidthPx: 400, HeightPx: 300}, 80)
	if !ok {
		t.Fatalf("no graphics rows after the cell size change")
	}
	if terminalImageRowSpan(after[0]) == terminalImageRowSpan(before[0]) {
		t.Errorf("cell size change did not rescale the image: %d rows", terminalImageRowSpan(after[0]))
	}
	if s.imageCell.WidthPx != 20 || s.imageCell.HeightPx != 10 {
		t.Errorf("cell size not stored: %+v", s.imageCell)
	}
	// A zero reply is ignored.
	s.applyImageCellSize(ImageCellSize{})
	if s.imageCell.WidthPx != 20 {
		t.Errorf("invalid cell size overwrote the geometry")
	}
}

func TestInlineImageBadPayloadNeverPanics(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	cases := []string{
		"!!!!",
		base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G'}),
		testPNGBase64(0, 0),
	}
	for _, data := range cases {
		s := newImageTestSession(t, "image/png", data)
		lines, _, _, _ := s.buildTranscriptData(80, false)
		joined := strings.Join(lines, "\n")
		if strings.Contains(joined, kittyImagePrefix) {
			t.Errorf("graphics emitted for a broken payload %q", data)
		}
		if !strings.Contains(joined, "[image image/png]") {
			t.Errorf("fallback label missing for a broken payload %q", data)
		}
	}
}

func TestInlineImageOversizedPayloadFallsBack(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	img := &transcriptImage{Data: testPNGBase64(10, 10), MediaType: "image/png", WidthPx: 10, HeightPx: 10}
	// Pretend the payload exceeds llm.MaxImageBytes without allocating it.
	img.Data = strings.Repeat("A", (llm.MaxImageBytes/3+2)*4)
	if _, ok := (&session{rawMode: true}).imageGraphicsRows(img, 80); ok {
		t.Errorf("oversized payload accepted")
	}
}

func TestInlineImageRegularModeRows(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newImageTestSession(t, "image/png", testPNGBase64(400, 300))
	history := s.regularNewHistory(80)
	joined := strings.Join(history, "\n")
	if !strings.Contains(joined, kittyImagePrefix) {
		t.Fatalf("regular scrollback has no Kitty escape:\n%q", joined)
	}
	for _, line := range history {
		if strings.Contains(line, kittyImagePrefix) && !strings.HasPrefix(line, kittyImagePrefix) {
			t.Errorf("regular-mode image row was wrapped or prefixed: %q", line[:20])
		}
	}
	// The fallback label stays in the flat mirror used by copy/snapshot.
	if flat := strings.Join(s.renderElementsFlat(), "\n"); !strings.Contains(flat, "[image image/png]") || strings.Contains(flat, kittyImagePrefix) {
		t.Errorf("flat mirror rows = %q", flat)
	}
}

func TestInlineImageDisabledInLineMode(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	s := newImageTestSession(t, "image/png", testPNGBase64(400, 300))
	s.rawMode = false
	if _, ok := s.imageGraphicsRows(&transcriptImage{Data: testPNGBase64(400, 300), MediaType: "image/png", WidthPx: 400, HeightPx: 300}, 80); ok {
		t.Errorf("graphics rows requested outside raw mode")
	}
	lines, _, _, _ := s.buildTranscriptData(80, false)
	if joined := strings.Join(lines, "\n"); strings.Contains(joined, kittyImagePrefix) {
		t.Errorf("graphics escape in line mode")
	}
}

func TestQueryTerminalCapabilitiesWaitsForCellGeometry(t *testing.T) {
	useImageTestEnv(t, "TERM_PROGRAM", "kitty")
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.CreateTemp(t.TempDir(), "caps-*")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{
		rawIn: inR, rawOut: out, rawReader: bufio.NewReader(inR),
		rawMode: true, themeName: "dark", noThemes: true,
	}
	s.cfg.ShowImages = true
	s.cfg.Terminal.ShowImages = true
	s.cfg.Terminal.Images = "kitty"
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		_, _ = inW.Write([]byte("\x1b[?62;22c"))
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			data, _ := os.ReadFile(out.Name())
			if strings.Contains(string(data), "\x1b[16t") {
				// Delay the geometry reply so a renderer that does not wait
				// for it would start with the 9x18 fallback cell.
				time.Sleep(20 * time.Millisecond)
				_, _ = inW.Write([]byte("\x1b[1;1R\x1b[6;22;11t"))
				_ = inW.Close()
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
		_ = inW.Close()
	}()
	s.queryTerminalCapabilities()
	got := s.imageCell
	wantPending := "\x1b[1;1R"
	pending, _ := s.rawReader.Peek(len(wantPending))
	_ = inR.Close()
	<-writerDone
	if got != (ImageCellSize{WidthPx: 11, HeightPx: 22}) {
		t.Fatalf("cell geometry = %+v, want 11x22 before first render", got)
	}
	if string(pending) != wantPending {
		t.Fatalf("preserved input = %q, want %q", pending, wantPending)
	}
}
