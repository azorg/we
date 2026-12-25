// File: "golden_test.go"

package tui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/version"
)

var ansiAnyRE = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
var cursorPosRE = regexp.MustCompile(`\x1b\[(\d+);(\d+)H\x1b\[\?25h$`)

func renderGoldenScreen(t *testing.T, s *session, cols, rows int) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "golden-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.out = f
	s.colors = false
	s.renderRawAt(f, s.editBuffer, cols, rows)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	cursor := "cursor=0,0"
	if m := cursorPosRE.FindStringSubmatch(out); len(m) == 3 {
		cursor = "cursor=" + m[1] + "," + m[2]
	}
	screen := ansiAnyRE.ReplaceAllString(out, "")
	screen = strings.ReplaceAll(screen, "\r\n", "\n")
	screen = strings.TrimRight(screen, "\n")
	return screen + "\n" + cursor + "\n"
}

func goldenBaseSession() *session {
	th, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	return &session{
		cfg: cfg, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: th,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp/we-golden-ws"},
	}
}

func TestGoldenFrames(t *testing.T) {
	oldV, oldH, oldT := version.Version, version.GitHash, version.BuildTime
	version.Version, version.GitHash, version.BuildTime = "0.0.1", "abc1234", "2026-12-19T00:00:00Z"
	t.Cleanup(func() { version.Version, version.GitHash, version.BuildTime = oldV, oldH, oldT })
	dir := filepath.Join("testdata", "golden")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	frames := map[string]struct {
		build func() *session
		cols  int
		rows  int
	}{
		"startup-80x24": {func() *session {
			s := goldenBaseSession()
			s.transcript = startupWelcomeLines(false)
			return s
		}, 80, 24},
		"help-80x24": {func() *session {
			s := goldenBaseSession()
			help := (&session{opts: Options{WorkDir: "/tmp/we-golden-ws"}}).helpText()
			s.transcript = strings.Split(help, "\n")
			return s
		}, 80, 24},
		"autocomplete-80x24": {func() *session {
			s := goldenBaseSession()
			s.transcript = []string{"we 0.0.1", "Type /help for commands"}
			s.editBuffer = []rune("/th")
			s.cursor = 3
			return s
		}, 80, 24},
		"scrolled-80x24": {func() *session {
			s := goldenBaseSession()
			for i := 1; i <= 30; i++ {
				s.transcript = append(s.transcript, "transcript line "+itoa3(i))
			}
			s.scrollbarMode = "always" // Keep the geometry fixture independent of time.
			s.scroll = 12
			return s
		}, 80, 24},
	}
	for name, frame := range frames {
		t.Run(name, func(t *testing.T) {
			s := frame.build()
			got := renderGoldenScreen(t, s, frame.cols, frame.rows)
			path := filepath.Join(dir, name+".txt")
			if os.Getenv("UPDATE_GOLDEN") == "1" {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("golden missing (run UPDATE_GOLDEN=1 go test ./internal/tui -run TestGoldenFrames): %v", err)
			}
			if got != string(want) {
				t.Errorf("golden %s mismatch\n--- want ---\n%s\n--- got ---\n%s", name, string(want), got)
			}
		})
	}
}

func itoa3(n int) string {
	return string([]byte{byte('0' + (n/100)%10), byte('0' + (n/10)%10), byte('0' + n%10)})
}

// EOF: "golden_test.go"
