// File: "console_windows.go"

// Package terminal provides Windows console operations for the shared TUI.
package terminal

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	wine    = syscall.NewLazyDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil
	kernel  = syscall.NewLazyDLL("kernel32.dll")
	setMode = kernel.NewProc("SetConsoleMode")
	getInfo = kernel.NewProc("GetConsoleScreenBufferInfo")
)

// Console operates on the standard console handles.
type Console struct {
	input    *inputStream
	sizePath string
}

// New recognizes only the Wine launcher with two redirected pipe handles.
func New() *Console {
	path := os.Getenv("WE_WINE_TERMINAL")
	_ = os.Unsetenv("WE_WINE_TERMINAL")
	if wine && strings.HasPrefix(path, "Z:/tmp/we-vt-") && filepath.Base(path) == "size" && !strings.Contains(path, "..") {
		in, _ := syscall.GetFileType(syscall.Handle(os.Stdin.Fd()))
		out, _ := syscall.GetFileType(syscall.Handle(os.Stdout.Fd()))
		if in == syscall.FILE_TYPE_PIPE && out == syscall.FILE_TYPE_PIPE {
			return &Console{sizePath: path}
		}
	}
	return &Console{}
}

func mode(f *os.File) (uint32, error) {
	var m uint32
	err := syscall.GetConsoleMode(syscall.Handle(f.Fd()), &m)
	return m, err
}

func set(f *os.File, m uint32) error {
	ok, _, err := setMode.Call(f.Fd(), uintptr(m))
	if ok == 0 {
		return err
	}
	return nil
}

// IsTerminal excludes redirected streams.
func (c *Console) IsTerminal(f *os.File) bool {
	if c.sizePath != "" {
		return f == os.Stdin || f == os.Stdout
	}
	_, err := mode(f)
	return err == nil
}

// DisableEcho leaves line input enabled for password prompts.
func (c *Console) DisableEcho(f *os.File) (func(), error) {
	if c.sizePath != "" {
		return func() {}, nil
	}
	m, err := mode(f)
	if err != nil {
		return nil, err
	}
	if err := set(f, m&^4); err != nil {
		return nil, err
	}
	return func() { _ = set(f, m) }, nil
}

// MakeRaw enables virtual terminal sequences and restores both handles on exit.
func (c *Console) MakeRaw(f *os.File) (func(), error) {
	if c.sizePath != "" {
		return func() {}, nil
	}
	in, err := mode(f)
	if err != nil {
		return nil, err
	}
	out, err := mode(os.Stdout)
	if err != nil {
		return nil, err
	}
	const vtOutput = 0x0004
	const vtInput = 0x0200
	const extendedFlags = 0x0080
	if err := set(os.Stdout, out|vtOutput); err != nil {
		return nil, err
	}
	if err := set(f, vtInput|extendedFlags); err != nil {
		_ = set(os.Stdout, out)
		return nil, err
	}
	// Wine inserts line breaks inside escape sequences at the buffer edge.
	// Expand only its backing buffer, retaining the visible viewport.
	restoreBuffer := func() {}
	if wine {
		var info [11]uint16
		if ok, _, _ := getInfo.Call(os.Stdout.Fd(), uintptr(unsafe.Pointer(&info))); ok != 0 && info[1] <= 512 {
			resize := kernel.NewProc("SetConsoleScreenBufferSize")
			old := uintptr(info[0]) | uintptr(info[1])<<16
			if ok, _, _ := resize.Call(os.Stdout.Fd(), 32760|uintptr(info[1])<<16); ok != 0 {
				restoreBuffer = func() { resize.Call(os.Stdout.Fd(), old) }
			}
		}
	}
	return func() {
		restoreBuffer()
		_ = set(f, in)
		_ = set(os.Stdout, out)
	}, nil
}

// Reader gives the raw loop exclusive access to its buffered bytes. Only the
// underlying file is read asynchronously, never the shared bufio.Reader.
func (c *Console) Reader(f *os.File) *bufio.Reader {
	if c.input == nil {
		c.input = &inputStream{file: f}
	}
	return bufio.NewReader(c.input)
}

type inputStream struct {
	file    *os.File
	pending chan struct{}
	buf     [4096]byte
	data    []byte
	err     error
}

func (r *inputStream) start() {
	if r.pending != nil || len(r.data) != 0 || r.err != nil {
		return
	}
	r.pending = make(chan struct{})
	go func() { n, err := r.file.Read(r.buf[:]); r.data, r.err = r.buf[:n], err; close(r.pending) }()
}

func (r *inputStream) Read(p []byte) (int, error) {
	r.start()
	if r.pending != nil {
		<-r.pending
		r.pending = nil
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	if n > 0 {
		return n, nil
	}
	return 0, r.err
}

// ReadByteTimeout polls the input handle when the byte buffer is empty.
func (c *Console) ReadByteTimeout(in *bufio.Reader, fd uintptr, timeout time.Duration) (byte, bool, error) {
	if in.Buffered() == 0 && c.input != nil && c.input.file.Fd() == fd {
		r := c.input
		r.start()
		if r.pending != nil {
			select {
			case <-r.pending:
				r.pending = nil
			case <-time.After(timeout):
				return 0, false, nil
			}
		}
	} else if in.Buffered() == 0 {
		ms := max(0, timeout.Milliseconds())
		status, err := syscall.WaitForSingleObject(syscall.Handle(fd), uint32(min(ms, 1<<31-1)))
		if err != nil || status == syscall.WAIT_TIMEOUT {
			return 0, false, err
		}
	}
	b, err := in.ReadByte()
	return b, err == nil, err
}

// TermSize reads the visible window, not the scrollback buffer.
func (c *Console) TermSize(f *os.File) (int, int) {
	if c.sizePath != "" {
		if file, err := os.Open(c.sizePath); err == nil {
			defer file.Close()
			var x, y int
			if _, err := fmt.Fscan(io.LimitReader(file, 32), &x, &y); err == nil && x > 0 && y > 0 && x <= 4096 && y <= 1024 {
				return x, y
			}
		}
		return 80, 24
	}
	var info struct {
		X, Y, CursorX, CursorY               int16
		Attributes                           uint16
		Left, Top, Right, Bottom, MaxX, MaxY int16
	}
	ok, _, _ := getInfo.Call(f.Fd(), uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return 80, 24
	}
	return int(info.Right) - int(info.Left) + 1, int(info.Bottom) - int(info.Top) + 1
}

// NotifyResize coalesces visible size changes without consuming input events.
func (c *Console) NotifyResize() (<-chan os.Signal, func()) {
	events := make(chan os.Signal, 1)
	stop := make(chan struct{})
	w, h := c.TermSize(os.Stdout)
	go func() {
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				x, y := c.TermSize(os.Stdout)
				if w != x || h != y {
					w, h = x, y
					select {
					case events <- nil:
					default:
					}
				}
			}
		}
	}()
	return events, sync.OnceFunc(func() { close(stop) })
}

// EOF: "console_windows.go"
