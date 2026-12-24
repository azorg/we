// File: "panic_restore_test.go"

package tui

import (
	"os"
	"strings"
	"testing"
)

// TestPanicRestoreResetsTerminalModes checks the last-resort hook used when a
// background goroutine panics while the TUI owns the terminal: it must reset
// every enabled mode and restore the tty, also in regular mode.
func TestPanicRestoreResetsTerminalModes(t *testing.T) {
	cases := []struct {
		name    string
		s       *session
		regular bool
		want    []string
		absent  []string
	}{
		{
			name: "fullscreen",
			s:    &session{kittyKeys: true, modifyOtherKeys: true, mouse: true},
			want: []string{
				KeyProtocolDisable(true), KeyProtocolDisable(false),
				"\x1b[?2004l", "\x1b[?1006l\x1b[?1000l", "\x1b[?25h", "\x1b[?1049l",
			},
			absent: []string{KeyProtocolEnable(true), KeyProtocolEnable(false), "\x1b[?1049h"},
		},
		{
			name:    "regular",
			s:       &session{modifyOtherKeys: true, mouse: true},
			regular: true,
			want:    []string{KeyProtocolDisable(false), "\x1b[?2004l", "\x1b[?25h"},
			absent:  []string{"\x1b[?1049l", "\x1b[?1006l"},
		},
	}
	for _, tc := range cases {
		f, err := os.CreateTemp(t.TempDir(), "rawout")
		if err != nil {
			t.Fatal(err)
		}
		restored := 0
		hook := tc.s.panicRestore(f, func() { restored++ }, tc.regular)
		hook()
		if restored != 1 {
			t.Errorf("%s: termios restore called %d times, want 1", tc.name, restored)
		}
		if _, err := f.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		got := string(data)
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: teardown missing %q in %q", tc.name, want, got)
			}
		}
		for _, absent := range tc.absent {
			if strings.Contains(got, absent) {
				t.Errorf("%s: teardown must not contain %q in %q", tc.name, absent, got)
			}
		}
	}
}

// EOF: "panic_restore_test.go"
