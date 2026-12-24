//go:build linux

// File: "terminal_linux_test.go"

package cliui

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func openTestPTY(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.ENODEV) {
		t.Skipf("PTY unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := master.Close(); err != nil {
			t.Error(err)
		}
	})
	var unlock, number uint32
	testTTYIoctl(t, master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock))
	testTTYIoctl(t, master, syscall.TIOCGPTN, unsafe.Pointer(&number))
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := slave.Close(); err != nil {
			t.Error(err)
		}
	})
	return master, slave
}

func testTTYIoctl(t *testing.T, f *os.File, request uintptr, arg unsafe.Pointer) {
	t.Helper()
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), request, uintptr(arg)); errno != 0 {
		t.Fatalf("ioctl %#x: %v", request, errno)
	}
}

func testTermios(t *testing.T, f *os.File) syscall.Termios {
	t.Helper()
	var mode syscall.Termios
	testTTYIoctl(t, f, syscall.TCGETS, unsafe.Pointer(&mode))
	return mode
}

type cliTestWriter func([]byte) (int, error)

func (w cliTestWriter) Write(p []byte) (int, error) { return w(p) }

type cliTestErrorReader struct{ err error }

func (r cliTestErrorReader) Read([]byte) (int, error) { return 0, r.err }

func TestInteractiveLineOnPTY(t *testing.T) {
	_, slave := openTestPTY(t)
	if !IsTerminal(slave) {
		t.Fatal("PTY slave not recognized as a terminal")
	}
	size := [4]uint16{24, 12, 0, 0}
	testTTYIoctl(t, slave, syscall.TIOCSWINSZ, unsafe.Pointer(&size))
	if cols, rows := TermSize(slave); cols != 12 || rows != 24 {
		t.Fatalf("size = %d x %d", cols, rows)
	}
	original := testTermios(t, slave)
	failure := errors.New("test I/O failure")
	for _, tc := range []struct {
		name, input, want string
		readErr, wantErr  error
		failWrite         int
	}{
		{name: "edit and submit", input: "\x00hé界\x1b[DX\n", want: "héX界"},
		{name: "partial EOF", input: "draft", want: "draft"},
		{name: "empty EOF", wantErr: io.EOF},
		{name: "interrupt", input: "x\x03", wantErr: ErrInterrupted},
		{name: "Ctrl-D", input: "\x04", wantErr: io.EOF},
		{name: "reader failure", readErr: failure, wantErr: failure},
		{name: "prompt failure", failWrite: 1, wantErr: failure},
		{name: "redraw failure", input: "x", failWrite: 2, wantErr: failure},
		{name: "submit newline failure", input: "\n", failWrite: 2, wantErr: failure},
		{name: "EOF newline failure", failWrite: 2, wantErr: failure},
		{name: "interrupt newline failure", input: "\x03", failWrite: 2, wantErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input io.Reader = strings.NewReader(tc.input)
			if tc.readErr != nil {
				input = cliTestErrorReader{tc.readErr}
			}
			var output bytes.Buffer
			writes := 0
			out := cliTestWriter(func(p []byte) (int, error) {
				mode := testTermios(t, slave)
				if mode.Lflag&(syscall.ECHO|syscall.ICANON|syscall.ISIG) != 0 || mode.Cc[syscall.VMIN] != 1 || mode.Cc[syscall.VTIME] != 0 {
					t.Errorf("terminal not in raw mode: %+v", mode)
				}
				writes++
				if writes == tc.failWrite {
					return 0, failure
				}
				return output.Write(p)
			})
			history := NewHistory(2)
			line, err := ReadInteractiveLine(slave, bufio.NewReader(input), out, "> ", history, nil)
			if line != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("line = %q, %v; want %q, %v", line, err, tc.want, tc.wantErr)
			}
			if got := testTermios(t, slave); got != original {
				t.Errorf("terminal mode not restored: %+v, want %+v", got, original)
			}
			var recorded string
			if tc.name == "edit and submit" {
				recorded = tc.want
			}
			entries := history.Entries()
			if recorded == "" && len(entries) != 0 || recorded != "" && (len(entries) != 1 || entries[0] != recorded) {
				t.Errorf("history = %q, want only %q if nonempty", entries, recorded)
			}
			if tc.failWrite != 0 {
				if writes != tc.failWrite {
					t.Errorf("writes = %d, want %d", writes, tc.failWrite)
				}
			} else {
				if !strings.HasPrefix(output.String(), "\r\x1b[J> ") {
					t.Errorf("missing initial prompt redraw: %q", &output)
				}
				if got, want := strings.HasSuffix(output.String(), "\r\n"), tc.readErr == nil; got != want {
					t.Errorf("unexpected line ending: %q", &output)
				}
			}
		})
	}
}

func TestReadSecretDisablesAndRestoresTerminalEcho(t *testing.T) {
	master, slave := openTestPTY(t)
	original := testTermios(t, slave)
	original.Lflag |= syscall.ECHO | syscall.ICANON
	testTTYIoctl(t, slave, syscall.TCSETS, unsafe.Pointer(&original))
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "output failure"
		}
		t.Run(name, func(t *testing.T) {
			const input = "  sample input  \n"
			if err := slave.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			writeErr := errors.New("newline output failed")
			var observed strings.Builder
			out := cliTestWriter(func(p []byte) (int, error) {
				mode := testTermios(t, slave)
				switch string(p) {
				case "Secret: ":
					if mode != original {
						t.Errorf("mode at prompt = %+v, want %+v", mode, original)
					}
					if n, err := io.WriteString(master, input); err != nil || n != len(input) {
						t.Fatalf("test input write = %d, %v", n, err)
					}
				case "\n":
					want := original
					want.Lflag &^= syscall.ECHO | syscall.ECHONL
					if mode != want {
						t.Errorf("mode while reading = %+v, want %+v", mode, want)
					}
					if fail {
						return 0, writeErr
					}
				default:
					t.Errorf("unexpected output %q", p)
				}
				return observed.Write(p)
			})
			line, err := ReadSecret(slave, out, "Secret: ")
			if fail {
				if line != "" || !errors.Is(err, writeErr) || observed.String() != "Secret: " {
					t.Errorf("failed secret read = %q, %v; output %q", line, err, &observed)
				}
			} else if line != "sample input" || err != nil || observed.String() != "Secret: \n" {
				t.Errorf("secret read = %q, %v; output %q", line, err, &observed)
			}
			if got := testTermios(t, slave); got != original {
				t.Errorf("terminal mode not restored: %+v, want %+v", got, original)
			}
		})
	}
}

func TestReadByteTimeoutWithPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	in := bufio.NewReader(r)
	check := func(wantByte byte, wantOK bool, wantErr error) {
		t.Helper()
		b, ok, err := ReadByteTimeout(in, r.Fd(), 0)
		if b != wantByte || ok != wantOK || !errors.Is(err, wantErr) {
			t.Errorf("ReadByteTimeout = %q, %v, %v; want %q, %v, %v", b, ok, err, wantByte, wantOK, wantErr)
		}
	}
	check(0, false, nil)
	n, err := io.WriteString(w, "ab")
	closeErr := w.Close()
	if n != 2 || err != nil || closeErr != nil {
		t.Fatalf("pipe write = %d, %v; close = %v", n, err, closeErr)
	}
	check('a', true, nil)
	check('b', true, nil)
	check(0, false, io.EOF)
}

// EOF: "terminal_linux_test.go"
