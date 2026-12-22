// File: "clipboard_native_windows.go"

package tui

import (
	"bytes"
	"context"
	"encoding/binary"
	"runtime"
	"syscall"
	"unsafe"
)

const winClipUnicodeText = 13 // CF_UNICODETEXT

var (
	winClipUser     = syscall.NewLazyDLL("user32.dll")
	winClipOpen     = winClipUser.NewProc("OpenClipboard")
	winClipClose    = winClipUser.NewProc("CloseClipboard")
	winClipEmpty    = winClipUser.NewProc("EmptyClipboard")
	winClipSet      = winClipUser.NewProc("SetClipboardData")
	winClipGet      = winClipUser.NewProc("GetClipboardData")
	winClipRegister = winClipUser.NewProc("RegisterClipboardFormatW")
	winClipCreate   = winClipUser.NewProc("CreateWindowExW")
	winClipDestroy  = winClipUser.NewProc("DestroyWindow")
	winClipKernel   = syscall.NewLazyDLL("kernel32.dll")
	winClipAlloc    = winClipKernel.NewProc("GlobalAlloc")
	winClipFree     = winClipKernel.NewProc("GlobalFree")
	winClipSize     = winClipKernel.NewProc("GlobalSize")
	winClipLock     = winClipKernel.NewProc("GlobalLock")
	winClipUnlock   = winClipKernel.NewProc("GlobalUnlock")
	winClipCopy     = winClipKernel.NewProc("RtlMoveMemory")
)

type windowsClipboard struct{}

func nativeClipboard(p clipboardPlatform) clipboardBackend {
	if p.GOOS != "" && p.GOOS != "windows" {
		return nil
	}
	return windowsClipboard{}
}

func winClipboardTextBlock(text string) uintptr {
	if len(text) > maxClipboardBytes {
		return 0
	}
	wide, err := syscall.UTF16FromString(text)
	if err != nil {
		return 0
	}
	n := uintptr(len(wide)) * 2
	h, _, _ := winClipAlloc.Call(0x42, n) // GMEM_MOVEABLE | GMEM_ZEROINIT
	if h == 0 {
		return 0
	}
	ptr, _, _ := winClipLock.Call(h)
	if ptr == 0 {
		winClipFree.Call(h)
		return 0
	}
	winClipCopy.Call(ptr, uintptr(unsafe.Pointer(&wide[0])), n)
	winClipUnlock.Call(h)
	return h
}

func (windowsClipboard) Write(ctx context.Context, text string) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	h := winClipboardTextBlock(text)
	if h == 0 {
		return false
	}
	defer func() {
		if h != 0 {
			winClipFree.Call(h)
		}
	}()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// EmptyClipboard needs a non-null owner. Use a message-only STATIC window.
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, _ := winClipCreate.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if hwnd == 0 {
		return false
	}
	defer winClipDestroy.Call(hwnd)
	if ok, _, _ := winClipOpen.Call(hwnd); ok == 0 {
		return false
	}
	defer winClipClose.Call()
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if ok, _, _ := winClipEmpty.Call(); ok == 0 {
		return false
	}
	if result, _, _ := winClipSet.Call(winClipUnicodeText, h); result == 0 {
		return false
	}
	h = 0 // Ownership transferred to the system.
	return true
}

// winClipboardBytes copies bounded data before the clipboard handle expires.
func winClipboardBytes(h, limit uintptr) []byte {
	n, _, _ := winClipSize.Call(h)
	if n == 0 || n > limit {
		return nil
	}
	ptr, _, _ := winClipLock.Call(h)
	if ptr == 0 {
		return nil
	}
	defer winClipUnlock.Call(h)
	data := make([]byte, n)
	winClipCopy.Call(uintptr(unsafe.Pointer(&data[0])), ptr, n)
	return data
}

func winClipboardRead(ctx context.Context, format, limit uintptr) []byte {
	if format == 0 || (ctx != nil && ctx.Err() != nil) {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, _ := winClipOpen.Call(0); ok == 0 {
		return nil
	}
	defer winClipClose.Call()
	h, _, _ := winClipGet.Call(format)
	if h == 0 || (ctx != nil && ctx.Err() != nil) {
		return nil
	}
	return winClipboardBytes(h, limit)
}

func winClipboardDecode(data []byte) (string, bool) {
	wide := make([]uint16, len(data)/2)
	for i := range wide {
		wide[i] = binary.LittleEndian.Uint16(data[2*i:])
		if wide[i] == 0 {
			text := syscall.UTF16ToString(wide[:i])
			if len(text) <= maxClipboardBytes {
				return text, text != ""
			}
			break
		}
	}
	return "", false
}

func (windowsClipboard) Read(ctx context.Context) (string, bool) {
	// Allow for a UTF-16 terminator and allocation padding.
	return winClipboardDecode(winClipboardRead(ctx, winClipUnicodeText, 2*maxClipboardBytes+16))
}

func (windowsClipboard) Image(ctx context.Context) *clipboardImage {
	if ctx != nil && ctx.Err() != nil {
		return nil
	}
	name, _ := syscall.UTF16PtrFromString("PNG")
	format, _, _ := winClipRegister.Call(uintptr(unsafe.Pointer(name)))
	return winClipboardPNG(winClipboardRead(ctx, format, maxClipboardImageBytes))
}

func winClipboardPNG(data []byte) *clipboardImage {
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return nil
	}
	return &clipboardImage{Data: data, Mime: "image/png"}
}

// EOF: "clipboard_native_windows.go"
