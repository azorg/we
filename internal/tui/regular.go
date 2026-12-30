// File: "regular.go"

package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/markdown"
)

// styleTranscriptLine paints one transcript row from its typed metadata.
func (s *session) styleTranscriptLine(line string, vr viewRow, group string, cols int) (string, string) {
	rowBG := ""
	// Inline image rows carry terminal graphics escapes: they are never painted.
	if isTerminalImageRow(line) {
		return line, rowBG
	}
	if _, bg := s.messageGroupCodes(group); bg != "" {
		rowBG = bg
	}
	if containsSGR(line) {
		if rowBG != "" {
			line = s.fillMessageBackground(line, rowBG, cols)
		}
		return line, rowBG
	}
	role := vr.role
	if role == rolePlain && vr.text == "" && vr.group == "" {
		role = classifyServiceRole(strings.TrimSpace(stripOSCPrefix(strings.TrimLeft(line, " "))))
	}
	switch role {
	case roleLabelUser, roleLabelAssistant:
		if _, bg := s.messageGroupCodes(group); bg != "" {
			return s.paintMessageLine(line, s.speakerLabelText(), bg, cols), rowBG
		}
		return Paint(line, s.speakerLabelText(), true), rowBG
	case roleToolHeader:
		fg := firstNonEmpty(s.theme.ToolTitle, s.theme.Accent)
		bg := ""
		trimmed := strings.TrimSpace(stripOSCPrefix(line))
		if strings.Contains(trimmed, "(error)") {
			fg = s.theme.Error
			bg = s.theme.ToolErrorBg
		} else if strings.Contains(trimmed, "(running)") {
			bg = s.theme.ToolPendingBg
		} else if strings.Contains(trimmed, "(ok)") {
			bg = s.theme.ToolSuccessBg
		}
		return Paint(line, joinSGR(fg, bg), true), rowBG
	case roleToolErrorBody:
		return Paint(line, s.theme.Error, true), rowBG
	case roleThinking:
		text := firstNonEmpty(s.theme.ThinkingText, s.theme.Muted)
		_, bg := s.messageGroupCodes("intermediate")
		return s.paintMessageLine(line, text, bg, cols), rowBG
	}
	if group == "user" || group == "assistant" || group == "intermediate" {
		text, bg := s.messageGroupCodes(group)
		return s.paintMessageLine(line, text, bg, cols), rowBG
	}
	switch role {
	case roleHeader:
		line = Paint(line, s.theme.Header, true)
	case roleError:
		line = Paint(line, s.theme.Error, true)
	case roleWarning, roleSteering:
		line = Paint(line, s.theme.Warning, true)
	case roleSuccess:
		line = Paint(line, s.theme.Success, true)
	case roleMuted:
		line = Paint(line, s.theme.Muted, true)
	case roleToolBody:
		if code := firstNonEmpty(s.theme.ToolOutput, ""); code != "" {
			line = Paint(line, code, true)
		}
	}
	return line, rowBG
}

// regularNewHistory renders newly finalized typed elements as full-history
// rows for regular-mode append-only scrollback (no preview truncation except
// hidden/quiet policy markers).
func (s *session) regularNewHistory(cols int) []string {
	if cols < 1 {
		cols = 1
	}
	s.ensureElements()
	if s.regularElementIdx > len(s.elements) {
		s.regularElementIdx = 0
	}
	var out []string
	hyperlinks := s.terminalHyperlinks()
	for idx := s.regularElementIdx; idx < len(s.elements); idx++ {
		el := s.elements[idx]
		if el.Printed {
			s.regularElementIdx = idx + 1
			continue
		}
		if el.Kind == entryTool && el.Tool != nil && el.Tool.Running {
			break
		}
		markdownWidth := cols - 2
		if markdownWidth < 1 {
			markdownWidth = 1
		}
		for _, vr := range s.elementViewRowsAt(el, true, markdownWidth) {
			// Inline image rows go to the native scrollback verbatim: no wrap,
			// no prefix, no styling (D-148).
			if vr.image != nil {
				if rows, ok := s.imageGraphicsRows(vr.image, cols); ok {
					out = append(out, rows...)
					continue
				}
			}
			if vr.text == "" {
				out = append(out, "")
				continue
			}
			for _, part := range strings.Split(vr.text, "\n") {
				for _, wl := range markdown.Wrap(part, cols) {
					if wl == "" {
						out = append(out, "")
						continue
					}
					line := " " + wl
					if s.colors {
						line, _ = s.styleTranscriptLine(line, vr, vr.group, cols)
					}
					line = fitTerminalRow(line, cols)
					if !hyperlinks {
						line = stripLinkMetadata(line)
					}
					out = append(out, line)
				}
			}
		}
		s.elements[idx].Printed = true
		s.regularElementIdx = idx + 1
	}
	return out
}

// renderRegularRawAt redraws only the bottom input/status block and appends
// newly committed transcript rows to the native terminal scrollback.
func (s *session) renderRegularRawAt(out *os.File, inputRunes []rune, cur, cols, rows int, uiSnap uiSnapshot, panelLines []string) {
	s.viewCols = cols
	s.scrollbarShown = false
	if cols < 1 {
		cols = 1
	}
	if rows < 2 {
		rows = 2
	}
	history := s.regularNewHistory(cols)

	editorLines, cursorRow, cursorCol := wrapEditorInput(inputRunes, cur, editorWrapWidthFor(cols))
	maxEditor := rows - 2
	if maxEditor < 1 {
		maxEditor = 1
	}
	editorWinStart := 0
	editorHeight := len(editorLines)
	if editorHeight > maxEditor {
		editorHeight = maxEditor
		if cursorRow >= editorHeight {
			editorWinStart = cursorRow - editorHeight + 1
		}
		if editorWinStart+editorHeight > len(editorLines) {
			editorWinStart = len(editorLines) - editorHeight
		}
		if editorWinStart < 0 {
			editorWinStart = 0
		}
	}
	if editorHeight < 1 {
		editorHeight = 1
	}
	editorColor := s.theme.Text
	var bottom []string
	for i := 0; i < editorHeight; i++ {
		idx := editorWinStart + i
		text := ""
		if idx < len(editorLines) {
			text = editorLines[idx]
		}
		if markdown.VisibleWidth(text) > cols {
			text = markdown.Truncate(text, cols)
		}
		if s.colors && text != "" {
			text = Paint(text, editorColor, true)
		}
		bottom = append(bottom, text)
	}
	editorIndex := cursorRow - editorWinStart
	if editorIndex < 0 {
		editorIndex = 0
	}
	if editorIndex >= len(bottom) {
		editorIndex = len(bottom) - 1
	}
	compItems := s.syncCompletions()
	if s.picker != "" || s.pendingApproval != nil || s.pendingRedaction != nil || s.trustMenu != nil || s.wizard || s.cfgMenu != nil || s.modelMenu != nil || s.observationSubagent() != nil {
		compItems = nil
	}
	fullLayout := cols >= fullTerminalCols && rows >= fullTerminalRows
	var footerLines []string
	if s.observationSubagent() != nil {
		footerLines = s.observationFooterLines(cols, rows)
	} else if fullLayout {
		footerLines = s.fullFooterLines(cols)
	} else {
		footerLines = s.compactFooterLines(cols, rows)
	}
	if s.compacting != nil {
		footerLines[len(footerLines)-1] = s.compactionFooter(cols)
	} else if s.minillmRun != nil {
		footerLines[len(footerLines)-1] = s.minillmDownloadFooter(cols)
	} else if uiSnap.footer != "" {
		footerLines = strings.Split(uiSnap.footer, "\n")
	}
	if uiSnap.status != "" {
		footerLines = append(footerLines, " "+uiSnap.status)
	}
	if s.busy && (uiSnap.workingMessage != "" || uiSnap.workingIndicator != "") {
		footerLines = append(footerLines, " "+strings.TrimSpace(uiSnap.workingIndicator+" "+uiSnap.workingMessage))
	}
	// Keep space for the editor and footer before adding any auxiliary rows.
	available := max(0, rows-len(bottom)-len(footerLines))
	pending := s.pendingZoneLines()
	pending = pending[:min(len(pending), available)]
	available -= len(pending)
	isCompletion := panelLines == nil
	if isCompletion {
		panelLines = s.completionDisplayLines(compItems, cols)
	}
	panelGap := len(panelLines) > 0 && available >= 2
	if panelGap {
		available--
	}
	panelLines = panelLines[:min(len(panelLines), available)]
	if isCompletion {
		for i, line := range panelLines {
			panelLines[i] = s.paintCompletionLine(line)
		}
	}
	above := append(pending, editorWidgetLines(uiSnap, available-len(panelLines))...)
	if panelGap {
		above = append(above, "")
	}
	above = append(above, panelLines...)
	for i, line := range above {
		if markdown.VisibleWidth(line) > cols {
			above[i] = markdown.Truncate(line, cols)
		}
	}
	editorTop := len(above) + 1
	editorIndex += len(above)
	bottom = append(above, bottom...)
	for _, fl := range footerLines {
		if markdown.VisibleWidth(fl) > cols {
			fl = markdown.Truncate(fl, cols)
		}
		if s.colors && !strings.Contains(fl, "\x1b[") {
			fl = Paint(fl, s.footerCode(), true)
		}
		bottom = append(bottom, fl)
	}
	if len(bottom) > rows {
		bottom = bottom[:rows]
		if editorIndex >= len(bottom) {
			editorIndex = len(bottom) - 1
		}
	}
	for i := range bottom {
		bottom[i] = fitTerminalRow(bottom[i], cols)
	}
	var b strings.Builder
	b.WriteString("\x1b[?2026h")
	if s.regularClearPending {
		b.WriteString("\x1b[2J\x1b[H")
		s.regularClearPending = false
	} else if s.regularStarted {
		if s.regularEditorIndex > 0 {
			fmt.Fprintf(&b, "\x1b[%dA", s.regularEditorIndex)
		}
		b.WriteString("\r\x1b[J")
	} else {
		b.WriteString("\r")
	}
	for _, l := range history {
		b.WriteString(l)
		b.WriteString("\r\n")
	}
	for i, l := range bottom {
		b.WriteString(l)
		if i < len(bottom)-1 {
			b.WriteString("\r\n")
		}
	}
	b.WriteString("\r")
	if len(bottom) > 1 {
		if up := len(bottom) - 1 - editorIndex; up > 0 {
			fmt.Fprintf(&b, "\x1b[%dA", up)
		}
	}
	if cursorCol > 0 {
		fmt.Fprintf(&b, "\x1b[%dC", cursorCol)
	}
	if !s.cfg.ShowHardwareCursor {
		b.WriteString("\x1b[?25l")
	} else {
		b.WriteString("\x1b[?25h")
	}
	b.WriteString("\x1b[?2026l")
	s.writeFrame(out, b.String())
	s.regularStarted = true
	s.regularBottomRows = len(bottom)
	s.regularEditorIndex = editorIndex
	s.editorRow = len(bottom)
	s.editorCol = cursorCol + 1
	s.editorTop = editorTop
}

var _ = config.DefaultOutputLevel

// EOF: "regular.go"
