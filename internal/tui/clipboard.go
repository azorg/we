// File: "clipboard.go"

package tui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

const (
	// clipboardTextTimeout bounds one text clipboard utility (wl-paste, xclip,
	// xsel, pbpaste, termux-clipboard-get).
	clipboardTextTimeout = 2 * time.Second

	// clipboardListTimeout bounds a clipboard type list (wl-paste --list-types,
	// xclip -t TARGETS -o, wslpath, osascript file list).
	clipboardListTimeout = time.Second

	// clipboardImageTimeout bounds reading image bytes from the clipboard.
	clipboardImageTimeout = 5 * time.Second

	// clipboardPowerShellTimeout bounds a Windows/WSL PowerShell clipboard round trip.
	clipboardPowerShellTimeout = 5 * time.Second

	// clipboardWriteTimeout bounds a native clipboard write.
	clipboardWriteTimeout = 2 * time.Second

	// clipboardPathTimeout bounds wslpath path conversions.
	clipboardPathTimeout = time.Second

	// clipboardWaitDelay closes the pipes of a daemonized clipboard owner
	// (xclip, wl-copy) after the command itself exited.
	clipboardWaitDelay = 100 * time.Millisecond

	// clipboardOSC52Timeout bounds waiting for an OSC 52 query reply.
	clipboardOSC52Timeout = 150 * time.Millisecond

	// clipboardOSC52Poll bounds one poll while reading the OSC 52 reply.
	clipboardOSC52Poll = 20 * time.Millisecond

	// maxOSC52EncodedLength caps the base64 payload of an OSC 52 write (pi limit).
	maxOSC52EncodedLength = 100_000

	// maxClipboardBytes caps captured clipboard text (1 MiB).
	maxClipboardBytes = 1 << 20

	// maxClipboardImageBytes caps a clipboard image (same bound as @path images).
	maxClipboardImageBytes = llm.MaxImageBytes

	// maxClipboardCommandBytes caps one clipboard command's stdout: the image
	// bound plus slack, so an oversized image is detected before it is saved.
	maxClipboardCommandBytes = llm.MaxImageBytes + (1 << 20)

	// maxClipboardAuxBytes caps short auxiliary output (type lists, paths).
	maxClipboardAuxBytes = 64 << 10

	// maxClipboardReplyBytes caps the raw OSC 52 reply bytes (base64 overhead).
	maxClipboardReplyBytes = maxClipboardBytes*2 + 1024

	// clipboardUnavailableHint is shown when no clipboard source is available.
	clipboardUnavailableHint = "clipboard unavailable: use terminal paste (Ctrl+Shift+V)"

	// clipboardControlCharsNotice is shown when a file-drop path contains
	// control characters (pi rejects such paths).
	clipboardControlCharsNotice = "clipboard: file path contains control characters"

	// osc52ClipboardQuery asks the terminal for the system clipboard.
	osc52ClipboardQuery = "\x1b]52;c;?\x07"

	// powershellExe is the Windows PowerShell binary (native Windows and WSL interop).
	powershellExe = "powershell.exe"
)

// clipboardBackend uses the local display protocol or operating system API.
type clipboardBackend interface {
	Write(context.Context, string) bool
	Read(context.Context) (string, bool)
	Image(context.Context) *clipboardImage
}

// clipboardPlatform carries the injected platform inputs of the clipboard
// capability (OS, environment, temp dir, subprocess runner, kernel release
// reader) so tests can simulate Termux, Wayland, X11, WSL, Windows and macOS
// without touching the process environment.
type clipboardPlatform struct {
	native      clipboardBackend
	GOOS        string
	Getenv      func(string) string
	TempDir     func() string
	Run         func(ctx context.Context, argv []string, stdin []byte, timeout time.Duration, maxBytes int) ([]byte, bool)
	ProcVersion func() ([]byte, error)
}

// clipboardEnv returns the session's clipboard platform, defaulting every
// unset input to the real process environment.
func (s *session) clipboardEnv() clipboardPlatform {
	p := s.clipboard
	if p.GOOS == "" {
		p.GOOS = runtime.GOOS
	}
	if p.Getenv == nil {
		p.Getenv = os.Getenv
	}
	if p.TempDir == nil {
		p.TempDir = os.TempDir
	}
	if p.Run == nil {
		p.Run = runClipboardCommand
		if p.native == nil {
			p.native = nativeClipboard(p)
		}
	}
	return p
}

// run executes one clipboard utility; nil stdin is a read, non-nil stdin is a
// write of those bytes.
func (p clipboardPlatform) run(ctx context.Context, argv []string, stdin []byte, timeout time.Duration, maxBytes int) ([]byte, bool) {
	if len(argv) == 0 {
		return nil, false
	}
	if p.Run == nil {
		return runClipboardCommand(ctx, argv, stdin, timeout, maxBytes)
	}
	return p.Run(ctx, argv, stdin, timeout, maxBytes)
}

// env reads one environment variable of the platform.
func (p clipboardPlatform) env(key string) string {
	if p.Getenv == nil {
		return ""
	}
	return p.Getenv(key)
}

// tempDir returns the directory for clipboard temp files.
func (p clipboardPlatform) tempDir() string {
	if p.TempDir != nil {
		if dir := p.TempDir(); dir != "" {
			return dir
		}
	}
	return os.TempDir()
}

// isWSL reports whether the platform runs inside Windows Subsystem for Linux.
func (p clipboardPlatform) isWSL() bool {
	return config.IsWSL(p.GOOS, p.env, p.ProcVersion)
}

// runClipboardCommand runs one clipboard utility with a timeout, a bounded
// stdout and optional stdin. It runs from the filesystem root (pi: cwd "/"),
// so a WSL interop binary never inherits an over-long \wsl.localhost path and
// clipboard daemons cannot pin the working directory. Write commands get no
// stdout pipe, so a daemonized clipboard owner (xclip, wl-copy) that outlives
// the command cannot block the wait. Any failure reports ok=false and the
// caller tries the next source; an empty stdout is a successful read.
func runClipboardCommand(ctx context.Context, argv []string, stdin []byte, timeout time.Duration, maxBytes int) ([]byte, bool) {
	if len(argv) == 0 {
		return nil, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// #nosec G204 -- clipboard utility command from the fixed allowlist with a context timeout
	cmd := exec.CommandContext(runCtx, argv[0], argv[1:]...)
	cmd.Dir = "/"
	cmd.WaitDelay = clipboardWaitDelay
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out := &cappedBuffer{limit: maxBytes}
	if stdin == nil {
		cmd.Stdout = out
	}
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	if stdin == nil && (out.overflow || maxBytes <= 0) {
		return nil, false
	}
	return out.data, true
}

// cappedBuffer collects at most limit bytes and records any overflow.
type cappedBuffer struct {
	data     []byte
	limit    int
	overflow bool
}

// Write implements io.Writer, truncating storage at the limit without
// blocking the child process.
func (b *cappedBuffer) Write(p []byte) (int, error) {
	room := b.limit - len(b.data)
	if room > 0 {
		n := len(p)
		if n > room {
			n = room
			b.overflow = true
		}
		b.data = append(b.data, p[:n]...)
	} else if len(p) > 0 {
		b.overflow = true
	}
	return len(p), nil
}

// powershellOutputScript prefixes a PowerShell snippet with UTF-8 console
// output so non-ASCII clipboard text survives the pipe.
func powershellOutputScript(script string) string {
	return "[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; " + script
}

// powershellArgs wraps a PowerShell script as an argv list.
func powershellArgs(script string) []string {
	return []string{powershellExe, "-NoProfile", "-Command", script}
}

// powershellGetClipboardTextArgs returns the Windows/WSL text read command.
func powershellGetClipboardTextArgs() []string {
	return powershellArgs(powershellOutputScript("Get-Clipboard -Raw"))
}

// powershellFileDropListArgs returns the Windows/WSL file-drop read command.
func powershellFileDropListArgs() []string {
	return powershellArgs(powershellOutputScript(
		"Add-Type -AssemblyName System.Windows.Forms; " +
			"$files = [System.Windows.Forms.Clipboard]::GetFileDropList(); " +
			"if ($files) { foreach ($f in $files) { Write-Output $f } }"))
}

// powershellGetImageArgs returns the Windows/WSL image read command: the
// clipboard image is saved as PNG into the given Windows path, and "ok" or
// "empty" is printed.
func powershellGetImageArgs(winPath string) []string {
	quoted := strings.ReplaceAll(winPath, "'", "''")
	return powershellArgs(powershellOutputScript(
		"Add-Type -AssemblyName System.Windows.Forms; " +
			"Add-Type -AssemblyName System.Drawing; " +
			"$path = '" + quoted + "'; " +
			"$img = [System.Windows.Forms.Clipboard]::GetImage(); " +
			"if ($img) { $img.Save($path, [System.Drawing.Imaging.ImageFormat]::Png); Write-Output 'ok' } else { Write-Output 'empty' }"))
}

// clipboardTextCandidates returns the plain-text read commands in pi's order:
// Termux, Linux Wayland/X11, Windows/WSL PowerShell, macOS pbpaste.
func clipboardTextCandidates(p clipboardPlatform) [][]string {
	var out [][]string
	if p.env("TERMUX_VERSION") != "" {
		out = append(out, []string{"termux-clipboard-get"})
	}
	switch p.GOOS {
	case "linux":
		if p.env("WAYLAND_DISPLAY") != "" {
			out = append(out, []string{"wl-paste", "--no-newline", "--type", "text"})
		}
		if p.env("DISPLAY") != "" {
			out = append(out, []string{"xclip", "-selection", "clipboard", "-out"})
			out = append(out, []string{"xsel", "--clipboard", "--output"})
		}
		if p.isWSL() {
			out = append(out, powershellGetClipboardTextArgs())
		}
	case "windows":
		out = append(out, powershellGetClipboardTextArgs())
	case "darwin":
		out = append(out, []string{"pbpaste"})
	}
	return out
}

// readClipboardText reads plain text from the first working clipboard utility.
// A successful empty read means an empty clipboard: the remaining utilities
// are not consulted (no stale fallback to another clipboard backend) and the
// caller continues with the OSC 52 query and the terminal-paste hint.
func readClipboardText(ctx context.Context, p clipboardPlatform) (string, bool) {
	if p.native != nil {
		if text, ok := p.native.Read(ctx); ok {
			return string(bytes.ToValidUTF8([]byte(text), []byte("\uFFFD"))), text != ""
		}
	}
	for _, argv := range clipboardTextCandidates(p) {
		out, ok := p.run(ctx, argv, nil, clipboardTextTimeout, maxClipboardBytes)
		if !ok {
			continue
		}
		text := string(bytes.ToValidUTF8(out, []byte("\uFFFD")))
		return text, text != ""
	}
	return "", false
}

// clipboardLines splits clipboard command output into trimmed non-empty lines.
func clipboardLines(data []byte) []string {
	var out []string
	for _, line := range strings.Split(string(bytes.ToValidUTF8(data, []byte("\uFFFD"))), "\n") {
		line = strings.TrimRight(line, "\r")
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// macClipboardFilesScript prints the POSIX paths of file references on the
// macOS pasteboard, one per line; it returns an empty string when the
// clipboard holds no files (for example plain text).
const macClipboardFilesScript = `try
  set out to ""
  repeat with f in (the clipboard as list)
    set out to out & (POSIX path of f) & linefeed
  end repeat
  return out
on error
  return ""
end try`

// readClipboardFilePaths reads file-drop paths from the clipboard, pi's first
// paste source. macOS uses osascript (Finder copies); Windows and WSL use the
// PowerShell FileDropList (WSL converts the Windows paths with wslpath -u).
// Linux sessions without WSL have no native file drop and report none.
func readClipboardFilePaths(ctx context.Context, p clipboardPlatform) []string {
	switch {
	case p.GOOS == "darwin":
		out, ok := p.run(ctx, []string{"osascript", "-e", macClipboardFilesScript}, nil, clipboardListTimeout, maxClipboardAuxBytes)
		if !ok {
			return nil
		}
		return clipboardLines(out)
	case p.GOOS == "windows":
		out, ok := p.run(ctx, powershellFileDropListArgs(), nil, clipboardPowerShellTimeout, maxClipboardAuxBytes)
		if !ok {
			return nil
		}
		return clipboardLines(out)
	case p.GOOS == "linux" && p.isWSL():
		out, ok := p.run(ctx, powershellFileDropListArgs(), nil, clipboardPowerShellTimeout, maxClipboardAuxBytes)
		if !ok {
			return nil
		}
		return convertWSLPaths(ctx, p, clipboardLines(out))
	}
	return nil
}

// convertWSLPaths maps Windows paths from the WSL interop clipboard to Linux
// paths; a path that wslpath cannot convert is dropped.
func convertWSLPaths(ctx context.Context, p clipboardPlatform, paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		converted, ok := p.run(ctx, []string{"wslpath", "-u", path}, nil, clipboardPathTimeout, maxClipboardAuxBytes)
		if !ok {
			continue
		}
		if unix := strings.TrimSpace(string(converted)); unix != "" {
			out = append(out, unix)
		}
	}
	return out
}

// clipboardPathsUnsafe reports whether a file-drop path contains control
// characters; pi rejects such paths instead of inserting them.
func clipboardPathsUnsafe(paths []string) bool {
	for _, path := range paths {
		if strings.ContainsFunc(path, unicode.IsControl) {
			return true
		}
	}
	return false
}

// clipboardImage is image bytes read from the clipboard with their MIME type.
type clipboardImage struct {
	Data []byte
	Mime string
}

// clipboardImageState distinguishes an unavailable backend (try the next
// one), a working backend holding no image (stop: no stale fallback) and a
// read image.
type clipboardImageState int

const (
	// clipboardImageUnavailable marks a backend that could not run.
	clipboardImageUnavailable clipboardImageState = iota

	// clipboardImageEmpty marks a backend that works but holds no image.
	clipboardImageEmpty

	// clipboardImageFound marks a backend that read image bytes.
	clipboardImageFound
)

// clipboardImageAttempt is one image backend's result (pi's undefined/null/image
// triple: unavailable, empty, found).
type clipboardImageAttempt struct {
	State clipboardImageState
	Image clipboardImage
}

// supportedClipboardImageMimes is pi's preference order for clipboard images.
var supportedClipboardImageMimes = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}

// baseClipboardMime strips parameters and lowercases a MIME type.
func baseClipboardMime(mime string) string {
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	return strings.ToLower(strings.TrimSpace(mime))
}

// preferredClipboardImageMime selects the best supported image MIME from a
// clipboard type list: pi's order png, jpeg, webp, gif, then any image/*. It
// returns the original type string so it can be passed back to the clipboard
// tool (parameters preserved), or "" when no image type is offered.
func preferredClipboardImageMime(types []string) string {
	for _, want := range supportedClipboardImageMimes {
		for _, candidate := range types {
			if baseClipboardMime(candidate) == want {
				return candidate
			}
		}
	}
	for _, candidate := range types {
		if strings.HasPrefix(baseClipboardMime(candidate), "image/") {
			return candidate
		}
	}
	return ""
}

// isSupportedClipboardImageMime reports whether we can attach an image of
// this MIME type (we has no image converter, so other formats are rejected
// like pi rejects a failed conversion).
func isSupportedClipboardImageMime(mime string) bool {
	base := baseClipboardMime(mime)
	for _, want := range supportedClipboardImageMimes {
		if base == want {
			return true
		}
	}
	return false
}

// clipboardImageExt maps a supported image MIME type to a file extension.
func clipboardImageExt(mime string) string {
	switch baseClipboardMime(mime) {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	default:
		return "png"
	}
}

// isWaylandSession reports whether a Linux session has a Wayland display
// (pi isWaylandSession).
func isWaylandSession(p clipboardPlatform) bool {
	return p.env("WAYLAND_DISPLAY") != "" || p.env("XDG_SESSION_TYPE") == "wayland"
}

// readClipboardImageWlPaste reads an image through wl-paste: the clipboard
// type list picks the preferred image MIME. An empty Wayland clipboard does
// not fall through to stale X11 clipboard contents (pi).
func readClipboardImageWlPaste(ctx context.Context, p clipboardPlatform) clipboardImageAttempt {
	list, ok := p.run(ctx, []string{"wl-paste", "--list-types"}, nil, clipboardListTimeout, maxClipboardAuxBytes)
	if !ok {
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	mime := preferredClipboardImageMime(clipboardLines(list))
	if mime == "" {
		return clipboardImageAttempt{State: clipboardImageEmpty}
	}
	data, ok := p.run(ctx, []string{"wl-paste", "--type", mime, "--no-newline"}, nil, clipboardImageTimeout, maxClipboardCommandBytes)
	if !ok {
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	if len(data) == 0 {
		return clipboardImageAttempt{State: clipboardImageEmpty}
	}
	return clipboardImageAttempt{State: clipboardImageFound, Image: clipboardImage{Data: data, Mime: baseClipboardMime(mime)}}
}

// readClipboardImageXclip reads an image through xclip: the TARGETS list picks
// the preferred image MIME.
func readClipboardImageXclip(ctx context.Context, p clipboardPlatform) clipboardImageAttempt {
	targets, ok := p.run(ctx, []string{"xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"}, nil, clipboardListTimeout, maxClipboardAuxBytes)
	if !ok {
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	mime := preferredClipboardImageMime(clipboardLines(targets))
	if mime == "" {
		return clipboardImageAttempt{State: clipboardImageEmpty}
	}
	data, ok := p.run(ctx, []string{"xclip", "-selection", "clipboard", "-t", mime, "-o"}, nil, clipboardImageTimeout, maxClipboardCommandBytes)
	if !ok {
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	if len(data) == 0 {
		return clipboardImageAttempt{State: clipboardImageEmpty}
	}
	return clipboardImageAttempt{State: clipboardImageFound, Image: clipboardImage{Data: data, Mime: baseClipboardMime(mime)}}
}

// readClipboardImagePowerShell reads an image from the Windows clipboard
// through PowerShell (native Windows, or WSL interop): the clipboard image is
// saved as PNG into a temporary file and read back. The intermediate file is
// removed in every case.
func readClipboardImagePowerShell(ctx context.Context, p clipboardPlatform) clipboardImageAttempt {
	f, err := os.CreateTemp(p.tempDir(), "we-clipboard-*.png")
	if err != nil {
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	path := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	defer func() {
		_ = os.Remove(path)
	}()
	winPath := path
	if p.isWSL() {
		out, ok := p.run(ctx, []string{"wslpath", "-w", path}, nil, clipboardPathTimeout, maxClipboardAuxBytes)
		if !ok {
			return clipboardImageAttempt{State: clipboardImageUnavailable}
		}
		winPath = strings.TrimSpace(string(out))
		if winPath == "" {
			return clipboardImageAttempt{State: clipboardImageUnavailable}
		}
	}
	out, ok := p.run(ctx, powershellGetImageArgs(winPath), nil, clipboardPowerShellTimeout, maxClipboardAuxBytes)
	if !ok {
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	if strings.TrimSpace(string(out)) != "ok" {
		return clipboardImageAttempt{State: clipboardImageEmpty}
	}
	data := readClipboardImageFile(path)
	if len(data) == 0 {
		return clipboardImageAttempt{State: clipboardImageEmpty}
	}
	return clipboardImageAttempt{State: clipboardImageFound, Image: clipboardImage{Data: data, Mime: "image/png"}}
}

// readClipboardImageFile reads a clipboard image temp file, refusing files
// above the clipboard command cap.
func readClipboardImageFile(path string) []byte {
	// #nosec G304 -- clipboard file path from the explicit clipboard image read
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() {
		_ = f.Close()
	}()
	data, err := io.ReadAll(io.LimitReader(f, maxClipboardCommandBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxClipboardCommandBytes {
		return nil
	}
	return data
}

// escapeAppleScript quotes a string literal for an AppleScript script.
func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

// macClipboardImageScript writes the macOS pasteboard PNG data («class PNGf»)
// into outPath and returns "ok"; an empty pasteboard returns "empty".
func macClipboardImageScript(outPath string) string {
	return fmt.Sprintf(`set outPath to "%s"
try
  set pngData to (the clipboard as «class PNGf»)
on error
  return "empty"
end try
try
  set f to open for access (POSIX file outPath) with write permission
  set eof of f to 0
  write pngData to f
  close access f
on error
  return "empty"
end try
return "ok"`, escapeAppleScript(outPath))
}

// readClipboardImageMacOS reads a macOS pasteboard image: pngpaste when
// installed, otherwise osascript writing «class PNGf» into a temp file.
func readClipboardImageMacOS(ctx context.Context, p clipboardPlatform) clipboardImageAttempt {
	f, err := os.CreateTemp(p.tempDir(), "we-clipboard-*.png")
	if err != nil {
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	path := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	defer func() {
		_ = os.Remove(path)
	}()
	// pngpaste is an optional helper; it fails when the pasteboard has no PNG.
	if _, ok := p.run(ctx, []string{"pngpaste", path}, nil, clipboardImageTimeout, maxClipboardAuxBytes); ok {
		if data := readClipboardImageFile(path); len(data) > 0 {
			return clipboardImageAttempt{State: clipboardImageFound, Image: clipboardImage{Data: data, Mime: "image/png"}}
		}
	}
	out, ok := p.run(ctx, []string{"osascript", "-e", macClipboardImageScript(path)}, nil, clipboardImageTimeout, maxClipboardAuxBytes)
	if !ok {
		return clipboardImageAttempt{State: clipboardImageUnavailable}
	}
	if strings.TrimSpace(string(out)) != "ok" {
		return clipboardImageAttempt{State: clipboardImageEmpty}
	}
	data := readClipboardImageFile(path)
	if len(data) == 0 {
		return clipboardImageAttempt{State: clipboardImageEmpty}
	}
	return clipboardImageAttempt{State: clipboardImageFound, Image: clipboardImage{Data: data, Mime: "image/png"}}
}

// readClipboardImage reads an image from the clipboard using pi's backend
// order and its empty/unavailable distinction: Termux has none; Linux tries
// wl-paste (Wayland or WSL), then xclip, then the WSL PowerShell fallback;
// Windows uses PowerShell; macOS uses osascript/pngpaste.
func readClipboardImage(ctx context.Context, p clipboardPlatform) *clipboardImage {
	if p.env("TERMUX_VERSION") != "" {
		return nil
	}
	if p.native != nil {
		if img := p.native.Image(ctx); img != nil {
			return img
		}
	}
	wsl := p.isWSL()
	attempt := clipboardImageAttempt{State: clipboardImageUnavailable}
	switch p.GOOS {
	case "linux":
		if isWaylandSession(p) || wsl {
			attempt = readClipboardImageWlPaste(ctx, p)
		}
		if attempt.State == clipboardImageUnavailable {
			attempt = readClipboardImageXclip(ctx, p)
		}
		// The Linux clipboard does not receive Windows screenshots (Win+Shift+S),
		// so PowerShell reads the Windows clipboard as the WSL fallback.
		if attempt.State != clipboardImageFound && wsl {
			if ps := readClipboardImagePowerShell(ctx, p); ps.State == clipboardImageFound {
				attempt = ps
			}
		}
	case "windows":
		attempt = readClipboardImagePowerShell(ctx, p)
	case "darwin":
		attempt = readClipboardImageMacOS(ctx, p)
	}
	if attempt.State != clipboardImageFound {
		return nil
	}
	if !isSupportedClipboardImageMime(attempt.Image.Mime) {
		return nil
	}
	img := attempt.Image
	return &img
}

// clipboardPasteKind identifies what a clipboard paste resolved to.
type clipboardPasteKind int

const (
	// clipboardPasteNone means the clipboard held nothing; the caller falls
	// back to the OSC 52 query and the terminal-paste hint.
	clipboardPasteNone clipboardPasteKind = iota

	// clipboardPasteFiles carries file-drop paths.
	clipboardPasteFiles

	// clipboardPasteImage carries a saved image temp file.
	clipboardPasteImage

	// clipboardPasteText carries plain text.
	clipboardPasteText

	// clipboardPasteRejected carries a user-visible notice instead of content.
	clipboardPasteRejected
)

// clipboardPaste is a resolved clipboard read: file paths, an image temp
// file, plain text, or a rejection notice. It is produced off the event loop
// and applied on it.
type clipboardPaste struct {
	Kind   clipboardPasteKind
	Paths  []string
	Path   string
	Text   string
	Notice string
}

// saveClipboardImage writes clipboard image bytes to a 0600 temp file named
// we-clipboard-<rand>.<ext> in the platform temp dir. The file outlives the
// paste because the @mention reads it on submit (pi keeps its
// pi-clipboard-<uuid> files the same way).
func saveClipboardImage(p clipboardPlatform, img clipboardImage) (string, error) {
	f, err := os.CreateTemp(p.tempDir(), "we-clipboard-*."+clipboardImageExt(img.Mime))
	if err != nil {
		return "", err
	}
	if _, err := f.Write(img.Data); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// readClipboardPaste resolves the clipboard content in pi's precedence order:
// file paths, then an image, then plain text. It never touches session state,
// so it can run off the TUI event loop.
func readClipboardPaste(ctx context.Context, p clipboardPlatform) clipboardPaste {
	if paths := readClipboardFilePaths(ctx, p); len(paths) > 0 {
		if clipboardPathsUnsafe(paths) {
			return clipboardPaste{Kind: clipboardPasteRejected, Notice: clipboardControlCharsNotice}
		}
		return clipboardPaste{Kind: clipboardPasteFiles, Paths: paths}
	}
	if img := readClipboardImage(ctx, p); img != nil {
		if len(img.Data) > maxClipboardImageBytes {
			return clipboardPaste{Kind: clipboardPasteRejected, Notice: fmt.Sprintf("clipboard: image exceeds %d bytes", maxClipboardImageBytes)}
		}
		path, err := saveClipboardImage(p, *img)
		if err != nil {
			return clipboardPaste{Kind: clipboardPasteRejected, Notice: "clipboard: " + err.Error()}
		}
		return clipboardPaste{Kind: clipboardPasteImage, Path: path}
	}
	if text, ok := readClipboardText(ctx, p); ok {
		return clipboardPaste{Kind: clipboardPasteText, Text: text}
	}
	return clipboardPaste{Kind: clipboardPasteNone}
}

// clipboardAtMention renders an image temp file as an @mention so the submit
// path attaches it (expandAtMentions); paths with whitespace are quoted.
func clipboardAtMention(path string) string {
	if strings.ContainsAny(path, " \t") {
		return "@\"" + path + "\""
	}
	return "@" + path
}

// insertClipboardText inserts a clipboard token (file paths or an @mention)
// with pi's surrounding-space fix: a leading or trailing space is added when
// the neighbouring character is not whitespace, so the token stays delimited.
func (s *session) insertClipboardText(token string) {
	if token == "" {
		return
	}
	leading, trailing := "", ""
	if s.cursor > 0 && s.cursor <= len(s.editBuffer) && !unicode.IsSpace(s.editBuffer[s.cursor-1]) {
		leading = " "
	}
	if s.cursor >= 0 && s.cursor < len(s.editBuffer) && !unicode.IsSpace(s.editBuffer[s.cursor]) {
		trailing = " "
	}
	s.insertText(leading + token + trailing)
}

// pasteClipboard implements app.input.paste. The clipboard read runs off the
// TUI event loop (a Windows/WSL PowerShell round trip takes seconds) and the
// result is applied on it; without an event-loop channel (unit tests, direct
// callers) the read runs inline.
func (s *session) pasteClipboard(ctx context.Context, fd uintptr) {
	p := s.clipboardEnv()
	if s.clipboardPasteCh == nil {
		s.applyClipboardPaste(fd, readClipboardPaste(ctx, p))
		return
	}
	ch := s.clipboardPasteCh
	go func() {
		defer guardPanic()
		res := readClipboardPaste(ctx, p)
		select {
		case ch <- res:
		case <-ctx.Done():
		}
	}()
}

// applyClipboardPaste inserts a resolved clipboard paste or shows its
// rejection notice. With no clipboard content it queries the terminal over
// OSC 52 and finally shows the terminal-paste hint.
func (s *session) applyClipboardPaste(fd uintptr, res clipboardPaste) {
	switch res.Kind {
	case clipboardPasteRejected:
		s.sayService(res.Notice)
	case clipboardPasteFiles:
		s.insertClipboardText(strings.Join(res.Paths, "\n"))
	case clipboardPasteImage:
		s.insertClipboardText(clipboardAtMention(res.Path))
	case clipboardPasteText:
		s.insertPaste(res.Text)
	default:
		if text, ok := s.queryOSC52Clipboard(fd); ok {
			s.insertPaste(text)
			return
		}
		s.sayService(clipboardUnavailableHint)
	}
}

// emitOSC52 writes text to the terminal clipboard over OSC 52; it reports
// false when the base64 payload exceeds pi's limit or no output is attached.
func (s *session) emitOSC52(text string) bool {
	if s.out == nil {
		return false
	}
	enc := base64.StdEncoding.EncodeToString([]byte(text))
	if len(enc) > maxOSC52EncodedLength {
		return false
	}
	writeTerminalQuiet(s.out, "\x1b]52;c;"+enc+"\x07")
	return true
}

// clipboardWriteCandidates returns the Linux/macOS native clipboard writers
// in pi's order.
func clipboardWriteCandidates(p clipboardPlatform) [][]string {
	switch p.GOOS {
	case "darwin":
		return [][]string{{"pbcopy"}}
	case "linux":
		var out [][]string
		if p.env("TERMUX_VERSION") != "" {
			out = append(out, []string{"termux-clipboard-set"})
		}
		if p.env("WAYLAND_DISPLAY") != "" {
			out = append(out, []string{"wl-copy", "-t", "text/plain"})
		}
		if p.env("DISPLAY") != "" {
			out = append(out, []string{"xclip", "-selection", "clipboard"})
			out = append(out, []string{"xsel", "--clipboard", "--input"})
		}
		return out
	default:
		return nil
	}
}

// isRemoteClipboardSession reports whether the terminal client needs OSC 52:
// SSH, mosh, or an explicit WE_CLIPBOARD_OSC52=1 for multiplexer attaches and
// IDE daemons (pi's PI_CLIPBOARD_OSC52).
func isRemoteClipboardSession(p clipboardPlatform) bool {
	if p.env("WE_CLIPBOARD_OSC52") == "1" {
		return true
	}
	return p.env("SSH_CONNECTION") != "" || p.env("SSH_CLIENT") != "" || p.env("MOSH_CONNECTION") != ""
}

// copyViaWindowsClipboard writes text to the Windows clipboard through
// PowerShell. The text travels in a 0600 temp file because clip.exe and
// PowerShell decode piped bytes with the console code page, which mangles
// non-ASCII UTF-8 (pi). On WSL the file path is converted with wslpath -w.
func copyViaWindowsClipboard(ctx context.Context, p clipboardPlatform, text string) bool {
	f, err := os.CreateTemp(p.tempDir(), "we-clipboard-*.txt")
	if err != nil {
		return false
	}
	path := f.Name()
	defer func() {
		_ = os.Remove(path)
	}()
	if _, err := f.WriteString(text); err != nil {
		_ = f.Close()
		return false
	}
	if err := f.Close(); err != nil {
		return false
	}
	winPath := path
	if p.isWSL() {
		out, ok := p.run(ctx, []string{"wslpath", "-w", path}, nil, clipboardPathTimeout, maxClipboardAuxBytes)
		if !ok {
			return false
		}
		winPath = strings.TrimSpace(string(out))
		if winPath == "" {
			return false
		}
	}
	script := "Set-Clipboard -Value ([System.IO.File]::ReadAllText('" +
		strings.ReplaceAll(winPath, "'", "''") + "', [System.Text.Encoding]::UTF8))"
	_, ok := p.run(ctx, powershellArgs(script), nil, clipboardPowerShellTimeout, maxClipboardAuxBytes)
	return ok
}

// clipboardCopyResult reports how a copy reached the clipboard.
type clipboardCopyResult struct {
	Native bool
	OSC52  bool
}

// clipboardError carries a pi-parity clipboard failure message
// ("Clipboard unavailable: ...") verbatim.
type clipboardError string

// Error implements error.
func (e clipboardError) Error() string { return string(e) }

// copyToSystemClipboard prefers direct access, then optional utilities
// and finally terminal transport. Remote clients also receive OSC 52.
func copyToSystemClipboard(ctx context.Context, p clipboardPlatform, text string, emitOSC52 func(string) bool) (clipboardCopyResult, error) {
	var res clipboardCopyResult
	wsl := p.isWSL()
	res.Native = p.native != nil && p.native.Write(ctx, text)
	if !res.Native {
		for _, argv := range clipboardWriteCandidates(p) {
			if _, ok := p.run(ctx, argv, []byte(text), clipboardWriteTimeout, 0); ok {
				res.Native = true
				break
			}
		}
	}
	if !res.Native && (p.GOOS == "windows" || wsl) {
		// Windows Terminal supports OSC 52; prefer it over the slower
		// PowerShell round trip on WSL (pi).
		if p.GOOS == "linux" && p.env("WT_SESSION") != "" {
			res.OSC52 = emitOSC52(text)
		}
		if !res.OSC52 {
			if copyViaWindowsClipboard(ctx, p, text) {
				res.Native = true
			} else if p.GOOS == "windows" {
				if _, ok := p.run(ctx, []string{"clip"}, []byte(text), clipboardWriteTimeout, 0); ok {
					res.Native = true
				}
			}
		}
	}
	// OSC 52 is best effort. Keep diagnostics for non-terminal desktops.
	term := p.env("TERM")
	headless := p.env("DISPLAY") == "" && p.env("WAYLAND_DISPLAY") == ""
	fallback := p.GOOS == "linux" && p.env("TERMUX_VERSION") == "" && (headless || term != "" && term != "dumb")
	oversized := false
	if !res.OSC52 && (isRemoteClipboardSession(p) || (!res.Native && fallback)) {
		if emitOSC52(text) {
			res.OSC52 = true
		} else {
			oversized = true
		}
	}
	if res.Native || res.OSC52 {
		return res, nil
	}
	if oversized {
		return res, clipboardError("Clipboard unavailable: text exceeds the OSC 52 size limit")
	}
	if p.env("TERMUX_VERSION") != "" {
		return res, clipboardError("Clipboard unavailable: install the Termux:API app and `termux-api` package")
	}
	if p.GOOS == "linux" {
		if p.env("WAYLAND_DISPLAY") != "" {
			return res, clipboardError("Clipboard unavailable: install `wl-clipboard` (`wl-copy`) or check Wayland access")
		}
		if p.env("DISPLAY") != "" {
			return res, clipboardError("Clipboard unavailable: install `xclip` or `xsel`, or check X11 access")
		}
	}
	return res, clipboardError("Clipboard unavailable")
}

// extractOSC52Reply scans data for a complete OSC 52 clipboard reply
// (ESC ] 52 ; <selection> ; <base64> BEL or ST) and decodes it. leftover keeps
// every byte that is not part of the reply in the original order.
func extractOSC52Reply(data []byte) (text string, leftover []byte, done bool) {
	const prefix = "\x1b]52;"
	idx := bytes.Index(data, []byte(prefix))
	if idx < 0 {
		return "", nil, false
	}
	start := idx + len(prefix)
	rest := data[start:]
	end := -1
	next := 0
	if i := bytes.IndexByte(rest, 0x07); i >= 0 {
		end = start + i
		next = end + 1
	}
	if i := bytes.Index(rest, []byte("\x1b\\")); i >= 0 {
		stEnd := start + i
		if end < 0 || stEnd < end {
			end = stEnd
			next = stEnd + 2
		}
	}
	if end < 0 {
		return "", nil, false
	}
	leftover = make([]byte, 0, idx+len(data)-next)
	leftover = append(leftover, data[:idx]...)
	leftover = append(leftover, data[next:]...)
	parts := strings.SplitN(string(data[start:end]), ";", 2)
	if len(parts) != 2 {
		return "", leftover, true
	}
	payload := strings.TrimSpace(parts[1])
	if payload == "" || payload == "?" {
		return "", leftover, true
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(payload)
	}
	if err != nil || len(decoded) == 0 || len(decoded) > maxClipboardBytes {
		return "", leftover, true
	}
	return string(decoded), leftover, true
}

// pushBackInput restores unread bytes so normal key processing sees them in
// the original order after an OSC 52 reply wait.
func (s *session) pushBackInput(data []byte) {
	if len(data) == 0 || s.rawReader == nil {
		return
	}
	if n := s.rawReader.Buffered(); n > 0 {
		extra := make([]byte, n)
		if _, err := io.ReadFull(s.rawReader, extra); err == nil {
			data = append(append([]byte(nil), data...), extra...)
		}
	}
	size := len(data) + 1
	if size < 4096 {
		size = 4096
	}
	r := bufio.NewReaderSize(io.MultiReader(bytes.NewReader(data), s.rawReader), size)
	if _, err := r.Peek(len(data)); err != nil {
		return
	}
	s.rawReader = r
}

// queryOSC52Clipboard writes an OSC 52 clipboard query and waits briefly for
// the terminal reply. Non-reply input read during the wait is pushed back.
func (s *session) queryOSC52Clipboard(fd uintptr) (string, bool) {
	if s.rawReader == nil || s.out == nil {
		return "", false
	}
	writeTerminalQuiet(s.out, osc52ClipboardQuery)
	deadline := time.Now().Add(clipboardOSC52Timeout)
	var buf []byte
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		poll := remaining
		if poll > clipboardOSC52Poll {
			poll = clipboardOSC52Poll
		}
		b, ok, err := readInputByte(s.rawReader, fd, poll)
		if err != nil {
			break
		}
		if !ok {
			continue
		}
		buf = append(buf, b)
		if len(buf) > maxClipboardReplyBytes {
			break
		}
		terminated := b == 0x07 || (b == '\\' && len(buf) >= 2 && buf[len(buf)-2] == 0x1b)
		if terminated {
			text, leftover, done := extractOSC52Reply(buf)
			if done {
				s.pushBackInput(leftover)
				return text, text != ""
			}
		}
	}
	s.pushBackInput(buf)
	return "", false
}

// EOF: "clipboard.go"
