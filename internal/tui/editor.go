// File: "editor.go"

package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azorg/we/internal/core"
)

var slashCommands = []string{
	"/help", "/hotkeys", "/settings", "/model", "/thinking", "/scoped-models",
	"/login", "/logout", "/new", "/resume", "/name", "/session", "/tree",
	"/fork", "/clone", "/compact", "/import", "/copy", "/export", "/trust",
	"/mcp", "/reload", "/changelog", "/theme", "/permissions", "/redaction", "/search", "/wizard",
	"/mode", "/full-access", "/quit",
}

var thinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}

func (s *session) insertText(text string) {
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor > len(s.editBuffer) {
		s.cursor = len(s.editBuffer)
	}
	rs := []rune(text)
	out := make([]rune, 0, len(s.editBuffer)+len(rs))
	out = append(out, s.editBuffer[:s.cursor]...)
	out = append(out, rs...)
	out = append(out, s.editBuffer[s.cursor:]...)
	s.editBuffer = out
	s.cursor += len(rs)
}

func (s *session) deleteBack() {
	if s.cursor <= 0 {
		return
	}
	s.yank = string(s.editBuffer[s.cursor-1])
	s.editBuffer = append(s.editBuffer[:s.cursor-1], s.editBuffer[s.cursor:]...)
	s.cursor--
}

func (s *session) deleteForward() {
	if s.cursor >= len(s.editBuffer) {
		return
	}
	s.yank = string(s.editBuffer[s.cursor])
	s.editBuffer = append(s.editBuffer[:s.cursor], s.editBuffer[s.cursor+1:]...)
}

func (s *session) lineStart() int {
	for i := s.cursor - 1; i >= 0; i-- {
		if s.editBuffer[i] == '\n' {
			return i + 1
		}
	}
	return 0
}

func (s *session) lineEnd() int {
	for i := s.cursor; i < len(s.editBuffer); i++ {
		if s.editBuffer[i] == '\n' {
			return i
		}
	}
	return len(s.editBuffer)
}

func (s *session) deleteToStart() {
	start := s.lineStart()
	if start == s.cursor {
		return
	}
	s.yank = string(s.editBuffer[start:s.cursor])
	s.editBuffer = append(s.editBuffer[:start], s.editBuffer[s.cursor:]...)
	s.cursor = start
}

func (s *session) deleteToEnd() {
	end := s.lineEnd()
	if end == s.cursor {
		return
	}
	s.yank = string(s.editBuffer[s.cursor:end])
	s.editBuffer = append(s.editBuffer[:s.cursor], s.editBuffer[end:]...)
}

func (s *session) wordLeft() int {
	i := s.cursor
	for i > 0 && s.editBuffer[i-1] == ' ' {
		i--
	}
	for i > 0 && s.editBuffer[i-1] != ' ' && s.editBuffer[i-1] != '\n' {
		i--
	}
	return i
}

func (s *session) wordRight() int {
	i := s.cursor
	for i < len(s.editBuffer) && s.editBuffer[i] != ' ' && s.editBuffer[i] != '\n' {
		i++
	}
	for i < len(s.editBuffer) && s.editBuffer[i] == ' ' {
		i++
	}
	return i
}

func (s *session) deleteWordBack() {
	start := s.wordLeft()
	if start == s.cursor {
		return
	}
	s.yank = string(s.editBuffer[start:s.cursor])
	s.editBuffer = append(s.editBuffer[:start], s.editBuffer[s.cursor:]...)
	s.cursor = start
}

func (s *session) deleteWordForward() {
	end := s.wordRight()
	if end == s.cursor {
		return
	}
	s.yank = string(s.editBuffer[s.cursor:end])
	s.editBuffer = append(s.editBuffer[:s.cursor], s.editBuffer[end:]...)
}

func (s *session) moveUp() {
	// If multiline, move to the previous line preserving the column.
	start := s.lineStart()
	if start > 0 {
		col := s.cursor - start
		prevEnd := start - 1
		prevStart := 0
		for i := prevEnd - 1; i >= 0; i-- {
			if s.editBuffer[i] == '\n' {
				prevStart = i + 1
				break
			}
		}
		if prevStart+col > prevEnd {
			col = prevEnd - prevStart
		}
		s.cursor = prevStart + col
		return
	}
	// Browsing history at the top.
	if len(s.hist) == 0 {
		return
	}
	if s.histIdx == len(s.hist) {
		s.draft = string(s.editBuffer)
	}
	if s.histIdx > 0 {
		s.histIdx--
		s.editBuffer = []rune(s.hist[s.histIdx])
		s.cursor = len(s.editBuffer)
	}
}

func (s *session) moveDown() {
	start := s.lineStart()
	end := s.lineEnd()
	if end < len(s.editBuffer) {
		col := s.cursor - start
		nextStart := end + 1
		nextEnd := len(s.editBuffer)
		for i := nextStart; i < len(s.editBuffer); i++ {
			if s.editBuffer[i] == '\n' {
				nextEnd = i
				break
			}
		}
		if nextStart+col > nextEnd {
			col = nextEnd - nextStart
		}
		s.cursor = nextStart + col
		return
	}
	if s.histIdx < len(s.hist)-1 {
		s.histIdx++
		s.editBuffer = []rune(s.hist[s.histIdx])
		s.cursor = len(s.editBuffer)
		return
	}
	if s.histIdx < len(s.hist) {
		s.histIdx = len(s.hist)
		s.editBuffer = []rune(s.draft)
		s.cursor = len(s.editBuffer)
	}
}

func (s *session) recordHistory(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if len(s.hist) == 0 || s.hist[len(s.hist)-1] != text {
		s.hist = append(s.hist, text)
	}
	s.histIdx = len(s.hist)
	s.draft = ""
}

func (s *session) cycleThinking(dir int) string {
	idx := 0
	for i, l := range thinkingLevels {
		if l == s.thinking {
			idx = i
		}
	}
	idx = (idx + dir + len(thinkingLevels)) % len(thinkingLevels)
	s.thinking = thinkingLevels[idx]
	return s.thinking
}

func (s *session) effectiveModelRef() string {
	ref := s.modelRef
	if s.thinking != "" && s.thinking != "off" && !strings.Contains(ref, ":") {
		// Only append if the model ref has no explicit thinking suffix and
		// the provider/model supports the suffix syntax.
		ref = ref + ":" + s.thinking
	}
	return ref
}

func (s *session) complete() {
	buf := string(s.editBuffer)
	pos := s.cursor
	if strings.HasPrefix(buf, "/") && !strings.ContainsAny(strings.TrimPrefix(buf, "/"), " \n") {
		prefix := buf[:pos]
		var matches []string
		for _, c := range slashCommands {
			if strings.HasPrefix(c, prefix) {
				matches = append(matches, c)
			}
		}
		s.applyCompletions(prefix, matches)
		return
	}
	// @file completion in the current token.
	before := buf[:pos]
	start := strings.LastIndexAny(before, " \t\n")
	token := before[start+1:]
	if !strings.HasPrefix(token, "@") {
		return
	}
	prefix := strings.TrimPrefix(token, "@")
	baseDir := s.opts.WorkDir
	if baseDir == "" {
		baseDir = "."
	}
	dirPrefix := ""
	filePrefix := prefix
	if idx := strings.LastIndex(prefix, "/"); idx >= 0 {
		dirPrefix = prefix[:idx+1]
		filePrefix = prefix[idx+1:]
	}
	entries, err := os.ReadDir(filepath.Join(baseDir, filepath.FromSlash(dirPrefix)))
	if err != nil {
		return
	}
	var matches []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(filePrefix, ".") {
			continue
		}
		if strings.HasPrefix(name, filePrefix) {
			m := "@" + dirPrefix + name
			if e.IsDir() {
				m += "/"
			}
			matches = append(matches, m)
		}
	}
	sort.Strings(matches)
	s.applyCompletions(token, matches)
}

func (s *session) applyCompletions(prefix string, matches []string) {
	if len(matches) == 0 {
		return
	}
	if len(matches) == 1 {
		s.replaceToken(len([]rune(prefix)), matches[0])
		return
	}
	common := matches[0]
	for _, m := range matches[1:] {
		for !strings.HasPrefix(m, common) && len(common) > 0 {
			common = common[:len(common)-1]
		}
	}
	if len(common) > len(prefix) {
		s.replaceToken(len([]rune(prefix)), common)
		return
	}
	s.say("completions: " + strings.Join(matches, "  "))
}

func (s *session) replaceToken(prefixLen int, text string) {
	start := s.cursor - prefixLen
	if start < 0 {
		start = 0
	}
	rs := []rune(text)
	out := make([]rune, 0, len(s.editBuffer)+len(rs))
	out = append(out, s.editBuffer[:start]...)
	out = append(out, rs...)
	out = append(out, s.editBuffer[s.cursor:]...)
	s.editBuffer = out
	s.cursor = start + len(rs)
}

func byteKeyName(b byte) string {
	switch b {
	case 1:
		return "ctrl+a"
	case 2:
		return "ctrl+b"
	case 3:
		return "ctrl+c"
	case 4:
		return "ctrl+d"
	case 5:
		return "ctrl+e"
	case 6:
		return "ctrl+f"
	case 8, 127:
		return "backspace"
	case 9:
		return "tab"
	case 10:
		return "ctrl+j"
	case 11:
		return "ctrl+k"
	case 13:
		return "enter"
	case 21:
		return "ctrl+u"
	case 23:
		return "ctrl+w"
	case 25:
		return "ctrl+y"
	}
	return ""
}

func (s *session) handleRawKey(ctx context.Context, b byte, fd uintptr, out *os.File) {
	if s.picker != "" {
		if b == 27 {
			s.handleRawEscape(ctx, fd, out)
			return
		}
		s.handlePickerRawKey(b)
		return
	}
	if key := byteKeyName(b); key != "" {
		s.handleKeyName(ctx, key, fd, out)
		return
	}
	if b == 27 {
		s.handleRawEscape(ctx, fd, out)
		return
	}
	if b >= 32 && b < 127 || b >= 0xC0 {
		r := rune(b)
		if b >= 0xC0 {
			n := 1
			switch {
			case b&0xE0 == 0xC0:
				n = 1
			case b&0xF0 == 0xE0:
				n = 2
			case b&0xF8 == 0xF0:
				n = 3
			}
			buf := []byte{b}
			for i := 0; i < n; i++ {
				cb, err := s.rawReader.ReadByte()
				if err != nil {
					break
				}
				buf = append(buf, cb)
			}
			if rr, size := utf8.DecodeRune(buf); rr != utf8.RuneError || size > 1 {
				r = rr
			}
		}
		if r >= 32 {
			s.insertText(string(r))
		}
	}
}

func (s *session) handleKeyName(ctx context.Context, key string, fd uintptr, out *os.File) {
	if s.handlePickerRawKeySeq(key) {
		return
	}
	// Context-sensitive pi semantics: Ctrl+D exits when the editor is empty,
	// otherwise deletes the character under the cursor (deleteCharForward).
	if key == "ctrl+d" && len(s.editBuffer) == 0 {
		s.exited = true
		return
	}
	action := ""
	if s.bindings != nil {
		action = s.bindings.Action(key)
	}
	if action == "" {
		// Fallback defaults if bindings were not initialized (e.g. tests).
		for a, keys := range defaultKeybindings {
			for _, k := range keys {
				if k == key {
					action = a
				}
			}
		}
	}
	switch action {
	case "tui.editor.cursorUp", "tui.select.up":
		s.moveUp()
	case "tui.editor.cursorDown", "tui.select.down":
		s.moveDown()
	case "tui.editor.cursorLeft":
		if s.cursor > 0 {
			s.cursor--
		}
	case "tui.editor.cursorRight":
		if s.cursor < len(s.editBuffer) {
			s.cursor++
		}
	case "tui.editor.cursorWordLeft":
		s.cursor = s.wordLeft()
	case "tui.editor.cursorWordRight":
		s.cursor = s.wordRight()
	case "tui.editor.cursorLineStart":
		s.cursor = s.lineStart()
	case "tui.editor.cursorLineEnd":
		s.cursor = s.lineEnd()
	case "tui.editor.deleteCharBackward":
		s.deleteBack()
	case "tui.editor.deleteCharForward":
		s.deleteForward()
	case "tui.editor.deleteWordBackward":
		s.deleteWordBack()
	case "tui.editor.deleteWordForward":
		s.deleteWordForward()
	case "tui.editor.deleteToLineStart":
		s.deleteToStart()
	case "tui.editor.deleteToLineEnd":
		s.deleteToEnd()
	case "tui.editor.yank":
		if s.yank != "" {
			s.insertText(s.yank)
		}
	case "tui.input.submit":
		line := string(s.editBuffer)
		s.editBuffer = nil
		s.cursor = 0
		s.scroll = 0
		if strings.TrimSpace(line) != "" {
			s.recordHistory(line)
		}
		s.submit(ctx, line)
	case "tui.input.newLine":
		s.insertText("\n")
	case "tui.input.tab":
		s.complete()
	case "tui.altScreen.pageUp":
		s.scrollUp()
	case "tui.altScreen.pageDown":
		s.scrollDown()
	case "app.interrupt":
		if s.busy {
			if s.execCancel != nil {
				s.execCancel()
			}
			if len(s.queued) > 0 || len(s.followUps) > 0 {
				s.say(s.dequeueToEditor())
			}
			s.say("aborting...")
			return
		}
		s.editBuffer = nil
		s.cursor = 0
		s.menu = false
		s.menuStage = ""
	case "app.clear":
		if len(s.editBuffer) > 0 || s.menuStage != "" {
			s.editBuffer = nil
			s.cursor = 0
			s.menuStage = ""
			s.lastCtrlC = time.Now()
		} else if time.Since(s.lastCtrlC) < 2*time.Second {
			s.exited = true
		} else {
			s.lastCtrlC = time.Now()
			s.say("Press Ctrl+C again or Ctrl+D to exit.")
		}
	case "app.exit":
		if len(s.editBuffer) == 0 {
			s.exited = true
		} else {
			s.deleteForward()
		}
	case "app.thinking.cycle":
		s.thinking = s.cycleThinking(1)
		s.say("thinking: " + s.thinking)
	case "app.message.followUp":
		line := string(s.editBuffer)
		s.editBuffer = nil
		s.cursor = 0
		if strings.TrimSpace(line) == "" {
			return
		}
		if s.busy {
			s.queueInput(line, true)
		} else {
			s.recordHistory(line)
			if s.rawMode && s.approvalCh != nil {
				s.startExec(ctx, line)
			} else {
				s.submit(ctx, line)
			}
		}
	case "app.message.dequeue":
		s.say(s.dequeueToEditor())
	default:
		switch key {
		case "delete":
			s.deleteForward()
		case "home":
			s.cursor = s.lineStart()
		case "end":
			s.cursor = s.lineEnd()
		case "left":
			if s.cursor > 0 {
				s.cursor--
			}
		case "right":
			if s.cursor < len(s.editBuffer) {
				s.cursor++
			}
		case "up":
			s.moveUp()
		case "down":
			s.moveDown()
		case "pageup":
			s.scrollUp()
		case "pagedown":
			s.scrollDown()
		}
	}
}

func (s *session) handleRawEscape(ctx context.Context, fd uintptr, out *os.File) {
	next, ok, err := readInputByte(s.rawReader, fd, 30*time.Millisecond)
	if err != nil || !ok {
		s.handleKeyName(ctx, "escape", fd, out)
		return
	}
	switch next {
	case '\r', '\n':
		s.handleKeyName(ctx, "shift+enter", fd, out)
		return
	case 127, 8:
		s.handleKeyName(ctx, "alt+backspace", fd, out)
		return
	case 'b', 'B':
		s.handleKeyName(ctx, "alt+b", fd, out)
		return
	case 'f', 'F':
		s.handleKeyName(ctx, "alt+f", fd, out)
		return
	case 'd':
		s.handleKeyName(ctx, "alt+d", fd, out)
		return
	case 'y':
		s.handleKeyName(ctx, "alt+y", fd, out)
		return
	case '[', 'O':
		var seq strings.Builder
		for i := 0; i < 16; i++ {
			cb, ok, err := readInputByte(s.rawReader, fd, 30*time.Millisecond)
			if err != nil || !ok {
				break
			}
			seq.WriteByte(cb)
			if (cb >= 'A' && cb <= 'Z') || (cb >= 'a' && cb <= 'z') || cb == '~' || cb == 'M' || cb == 'm' {
				break
			}
		}
		s.dispatchEscape(ctx, seq.String(), fd, out)
		return
	}
}

func (s *session) dispatchEscape(ctx context.Context, seq string, fd uintptr, out *os.File) {
	if strings.HasPrefix(seq, "<") {
		if b, x, y, press, ok := parseSGRMouse(seq); ok {
			s.handleMouse(b, x, y, press, out)
		}
		return
	}
	key := ""
	switch seq {
	case "A":
		key = "up"
	case "B":
		key = "down"
	case "C":
		key = "right"
	case "D":
		key = "left"
	case "H", "1~", "7~", "1;5H":
		key = "home"
	case "F", "4~", "8~", "1;5F":
		key = "end"
	case "3~":
		key = "delete"
	case "5~", "1;5A", "1;6A":
		key = "pageup"
	case "6~", "1;5B", "1;6B":
		key = "pagedown"
	case "Z":
		key = "shift+tab"
	case "1;3D", "1;5D":
		key = "alt+left"
	case "1;3C", "1;5C":
		key = "alt+right"
	case "1;2A":
		key = "shift+up"
	case "1;2B":
		key = "shift+down"
	case "1;3A", "1;4A":
		key = "alt+up"
	case "1;3B", "1;4B":
		key = "alt+down"
	case "13;2u", "27;2;13~":
		key = "shift+enter"
	case "13;3u", "27;3;13~":
		key = "alt+enter"
	case "2~":
		key = "insert"
	}
	if key == "" && strings.HasSuffix(seq, "~") {
		key = seq
	}
	if key != "" {
		s.handleKeyName(ctx, key, fd, out)
	}
}

// parseSGRMouse parses SGR mouse sequence "<b;x;yM/m".
func parseSGRMouse(seq string) (button, x, y int, press bool, ok bool) {
	if len(seq) < 2 || seq[0] != '<' {
		return 0, 0, 0, false, false
	}
	press = seq[len(seq)-1] == 'M'
	parts := strings.Split(seq[1:len(seq)-1], ";")
	if len(parts) != 3 {
		return 0, 0, 0, false, false
	}
	if _, err := fmt.Sscanf(parts[0], "%d", &button); err != nil {
		return 0, 0, 0, false, false
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &x); err != nil {
		return 0, 0, 0, false, false
	}
	if _, err := fmt.Sscanf(parts[2], "%d", &y); err != nil {
		return 0, 0, 0, false, false
	}
	return button, x, y, press, true
}

func (s *session) handleMouse(button, x, y int, press bool, out *os.File) {
	if !press {
		return
	}
	// Wheel events: 64 = up, 65 = down; ignore motion bit (32).
	if button&64 != 0 {
		switch button & 3 {
		case 0:
			s.scrollUp()
		case 1:
			s.scrollDown()
		}
		return
	}
	// Left click in the editor row positions the cursor.
	if button&3 == 0 && y == s.editorRow && x >= 1 {
		idx := x - 3
		if idx < 0 {
			idx = 0
		}
		if idx > len(s.editBuffer) {
			idx = len(s.editBuffer)
		}
		s.cursor = idx
	}
}

func (s *session) scrollUp() {
	page := 10
	if f, ok := s.out.(*os.File); ok {
		_, rows := termSize(f)
		page = rows - 5
		if page < 1 {
			page = 1
		}
	}
	s.scroll += page
	if max := len(s.transcript); s.scroll > max {
		s.scroll = max
	}
}

func (s *session) scrollDown() {
	page := 10
	if f, ok := s.out.(*os.File); ok {
		_, rows := termSize(f)
		page = rows - 5
		if page < 1 {
			page = 1
		}
	}
	s.scroll -= page
	if s.scroll < 0 {
		s.scroll = 0
	}
}

func (s *session) openModelPicker() string {
	rows := s.cfg.ListModels()
	s.picker = "model"
	s.pickerItems = nil
	s.pickerIdx = 0
	for i, m := range rows {
		s.pickerItems = append(s.pickerItems, m.Ref)
		if m.Ref == s.modelRef {
			s.pickerIdx = i
		}
	}
	if len(s.pickerItems) == 0 {
		s.picker = ""
		return "models: none configured"
	}
	if s.rawMode {
		return ""
	}
	var lines []string
	lines = append(lines, "select model (type number or ref, 0 cancel):")
	for i, ref := range s.pickerItems {
		mark := " "
		if i == s.pickerIdx {
			mark = "*"
		}
		lines = append(lines, fmt.Sprintf("  %s %d) %s", mark, i+1, ref))
	}
	return strings.Join(lines, "\n")
}

func (s *session) handlePickerInput(line string) string {
	line = strings.TrimSpace(line)
	if line == "" || line == "0" || strings.EqualFold(line, "q") || strings.EqualFold(line, "cancel") {
		s.picker = ""
		return "model selection cancelled"
	}
	var idx int
	if _, err := fmt.Sscanf(line, "%d", &idx); err == nil && idx >= 1 && idx <= len(s.pickerItems) {
		s.modelRef = s.pickerItems[idx-1]
		s.picker = ""
		return "model: " + s.modelRef
	}
	if _, err := s.cfg.Resolve(line); err != nil {
		return "error: " + err.Error() + " (use number or provider/model[:thinking])"
	}
	s.modelRef = line
	s.picker = ""
	return "model: " + s.modelRef
}

func (s *session) handlePickerRawKey(b byte) {
	switch b {
	case 27:
		s.picker = ""
	case 13:
		if len(s.pickerItems) > 0 && s.pickerIdx >= 0 && s.pickerIdx < len(s.pickerItems) {
			s.modelRef = s.pickerItems[s.pickerIdx]
			s.say("model: " + s.modelRef)
		}
		s.picker = ""
	case 'k':
		if s.pickerIdx > 0 {
			s.pickerIdx--
		}
	case 'j':
		if s.pickerIdx < len(s.pickerItems)-1 {
			s.pickerIdx++
		}
	}
}

func (s *session) handlePickerRawKeySeq(key string) bool {
	if s.picker == "" {
		return false
	}
	switch key {
	case "up":
		if s.pickerIdx > 0 {
			s.pickerIdx--
		}
	case "down":
		if s.pickerIdx < len(s.pickerItems)-1 {
			s.pickerIdx++
		}
	case "enter":
		if len(s.pickerItems) > 0 && s.pickerIdx >= 0 && s.pickerIdx < len(s.pickerItems) {
			s.modelRef = s.pickerItems[s.pickerIdx]
			s.say("model: " + s.modelRef)
		}
		s.picker = ""
	case "escape":
		s.picker = ""
	}
	return true
}

func (s *session) handleApprovalKey(b byte) {
	call := s.pendingApproval
	if call == nil {
		return
	}
	d := core.ApprovalDeny
	switch b {
	case 'o', 'y':
		d = core.ApprovalOnce
	case 's':
		d = core.ApprovalSession
	case 'p':
		d = core.ApprovalProject
	case 'g', 'a':
		d = core.ApprovalGlobal
	}
	s.pendingApproval = nil
	select {
	case call.resp <- d:
	default:
	}
}

// EOF: "editor.go"
