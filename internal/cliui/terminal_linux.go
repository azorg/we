//go:build linux

// File: "terminal_linux.go"

package cliui

import (
	"bufio"
	"os"
	"os/signal"
	"syscall"
	"time"
	"unsafe"
)

// IsTerminal reports whether f is connected to a terminal.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	var termios syscall.Termios
	// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&termios)), 0, 0, 0)
	return errno == 0
}

// MakeRaw switches f into raw mode and returns a restore function.
func MakeRaw(f *os.File) (func(), error) {
	var old syscall.Termios
	// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&old)), 0, 0, 0); errno != 0 {
		return nil, errno
	}
	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&raw)), 0, 0, 0); errno != 0 {
		return nil, errno
	}
	return func() { restoreTermios(f, &old) }, nil
}

// MakeCbreak disables canonical input and echo while keeping ISIG and output
// processing, so Ctrl+C still raises SIGINT and Escape is delivered at once.
// The returned function restores the previous terminal state.
func MakeCbreak(f *os.File) (func(), error) {
	var old syscall.Termios
	// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&old)), 0, 0, 0); errno != 0 {
		return nil, errno
	}
	cbreak := old
	cbreak.Iflag &^= syscall.ICRNL | syscall.IXON
	cbreak.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON
	cbreak.Cc[syscall.VMIN] = 1
	cbreak.Cc[syscall.VTIME] = 0
	// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&cbreak)), 0, 0, 0); errno != 0 {
		return nil, errno
	}
	return func() { restoreTermios(f, &old) }, nil
}

// disableEcho turns off terminal echo while keeping canonical line input.
func disableEcho(f *os.File) (func(), error) {
	var old syscall.Termios
	// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&old)), 0, 0, 0); errno != 0 {
		return nil, errno
	}
	noEcho := old
	noEcho.Lflag &^= syscall.ECHO | syscall.ECHONL
	// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&noEcho)), 0, 0, 0); errno != 0 {
		return nil, errno
	}
	return func() { restoreTermios(f, &old) }, nil
}

// restoreTermios puts the saved terminal state back on f.
func restoreTermios(f *os.File, old *syscall.Termios) {
	// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(old)), 0, 0, 0)
	if errno != 0 {
		// Best-effort: the terminal may already be gone and the restore
		// closure has no error channel.
		return
	}
}

// ReadByteTimeout waits up to timeout for one input byte; ok=false means timeout.
func ReadByteTimeout(in *bufio.Reader, fd uintptr, timeout time.Duration) (byte, bool, error) {
	if in.Buffered() > 0 {
		b, err := in.ReadByte()
		return b, err == nil, err
	}
	var rfds syscall.FdSet
	rfds.Bits[fd/64] |= 1 << (uint(fd) % 64)
	tv := syscall.NsecToTimeval(timeout.Nanoseconds())
	n, err := syscall.Select(int(fd)+1, &rfds, nil, nil, &tv)
	if err != nil {
		if err == syscall.EINTR {
			return 0, false, nil
		}
		return 0, false, err
	}
	if n == 0 {
		return 0, false, nil
	}
	b, err := in.ReadByte()
	return b, err == nil, err
}

// NotifyResize delivers SIGWINCH notifications for terminal redraws.
func NotifyResize() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	return ch, func() { signal.Stop(ch) }
}

// TermSize returns terminal width/height with safe defaults.
func TermSize(f *os.File) (int, int) {
	type winsize struct {
		Row, Col, X, Y uint16
	}
	var ws winsize
	if f != nil {
		// #nosec G103 -- termios and winsize ioctl require syscall with unsafe.Pointer
		_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws)), 0, 0, 0)
		if errno == 0 && ws.Col > 0 && ws.Row > 0 {
			return int(ws.Col), int(ws.Row)
		}
	}
	return DefaultTermCols, DefaultTermRows
}

// EOF: "terminal_linux.go"
