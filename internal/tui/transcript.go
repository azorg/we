// File: "transcript.go"

package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/diff"
	"github.com/azorg/we/pkg/i18n"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/textwidth"
)

// transcriptKind identifies the category of one transcript element
// (ADR-0035 §3.1.1).
type transcriptKind int

const (
	// entryService is a status/service line or block.
	entryService transcriptKind = iota

	// entryUser is a user prompt block.
	entryUser

	// entryThinking is a reasoning block.
	entryThinking

	// entryTool is one tool call and its result.
	entryTool

	// entryAssistant is assistant text (intermediate or final).
	entryAssistant

	// entryImage is an inline image attachment of a user prompt (D-148).
	entryImage
)

// Element roles used by the renderer to derive styles without string prefix
// parsing (ADR-0035 §3.1.6).
const (
	rolePlain             = ""
	roleLabelUser         = "label-user"
	roleLabelAssistant    = "label-assistant"
	roleLabelIntermediate = "label-intermediate"
	roleHeader            = "header"
	roleError             = "error"
	roleWarning           = "warning"
	roleSuccess           = "success"
	roleThinking          = "thinking"
	roleToolHeader        = "tool-header"
	roleToolBody          = "tool-body"
	roleToolErrorBody     = "tool-error-body"
	roleSteering          = "steering"
	roleMuted             = "muted"
)

// transcriptElement is one ordered, typed transcript block.
type transcriptElement struct {
	// Kind categorizes the element.
	Kind transcriptKind

	// Group selects the message styling group: user, intermediate, assistant or empty.
	Group string

	// Lines holds pre-rendered lines for user/assistant/service elements.
	Lines []string

	// LogLines holds SGR-styled core log lines for terminal rendering only.
	LogLines []string

	// Markdown stores the rich message source so transcript rows can be
	// re-rendered with the current width (math layout width fallback, D-148).
	Markdown string

	// DisplayMarkdown is the cached pre-render transform, never model history.
	DisplayMarkdown string

	// Roles optionally holds one style role per Line.
	Roles []string

	// Level stores the service level (info/warning/error/status) when relevant.
	Level string

	// Thinking stores raw reasoning text.
	Thinking string

	// Tool stores the tool call snapshot.
	Tool *toolEntry

	// Image stores the inline image attachment of an entryImage element.
	Image *transcriptImage

	// Expanded records per-block expansion state.
	Expanded bool

	// Intermediate marks assistant text that is not the final answer.
	Intermediate bool

	// Hint marks a help/hint block whose slash commands and keys may be
	// highlighted when rendered (REQ-TUI-025).
	Hint bool

	// Printed records that a regular-mode scrollback block was already emitted.
	Printed bool
}

// streamSegment is one ordered streaming segment (thinking/text) kept until
// turn_end commits it at its chronological position.
type streamSegment struct {
	// Kind is entryThinking or entryAssistant.
	Kind transcriptKind

	// Text is the accumulated delta text.
	Text string
}

// flatMirrorView holds the view settings that shape unwrapped flat rows so
// the incremental flat mirror can tell when its rows went stale (BUG 0082).
type flatMirrorView struct {
	// outputLevel is the effective output level.
	outputLevel string

	// thinkingMode is the effective thinking mode.
	thinkingMode string

	// toolsMode is the effective tools mode.
	toolsMode string

	// thinkingHead is the collapsed thinking preview length.
	thinkingHead int

	// previewHead is the collapsed tool preview length.
	previewHead int

	// outputTimings is the effective timings mode.
	outputTimings string

	// thinkingExpanded records the thinking expansion toggle.
	thinkingExpanded bool

	// toolExpanded records the tool expansion toggle.
	toolExpanded bool

	// expandAll records the output.expand-all setting.
	expandAll bool
}

// mirrorView returns the view settings that affect flat element rows.
func (s *session) mirrorView() flatMirrorView {
	return flatMirrorView{
		outputLevel:      s.outputLevel(),
		thinkingMode:     s.effectiveThinkingMode(),
		toolsMode:        s.effectiveToolsMode(),
		thinkingHead:     s.thinkingHeadLines(),
		previewHead:      s.previewHeadLines(),
		outputTimings:    s.outputTimings(),
		thinkingExpanded: s.thinkingExpanded,
		toolExpanded:     s.toolExpanded,
		expandAll:        s.cfg.Output.ExpandAll,
	}
}

// mirrorMatches reports whether the flat transcript is still the one the
// mirror was built from. flatMirror aliases the transcript slice after every
// internal sync, so an external assignment or append shows up as a length or
// backing-array difference in O(1); legacy callers replace the whole slice
// instead of editing it in place.
func (s *session) mirrorMatches() bool {
	if len(s.transcript) != len(s.flatMirror) {
		return false
	}
	if len(s.transcript) == 0 {
		return true
	}
	return &s.transcript[0] == &s.flatMirror[0]
}

// mirrorBase reports whether the incremental mirror prefix is reusable: the
// transcript was not edited externally, the prefix covers a leading run of
// elements and the view settings that shape flat rows did not change.
func (s *session) mirrorBase() bool {
	if s.flatElemCount < 0 || s.flatElemCount > len(s.elements) {
		return false
	}
	if len(s.flatElemRowCount) != s.flatElemCount {
		return false
	}
	if s.flatElemRows < 0 || s.flatElemRows > len(s.transcript) {
		return false
	}
	return s.mirrorMatches() && s.flatView == s.mirrorView()
}

// resetFlatMirror drops the incremental mirror bookkeeping; the negative
// element count marks the mirror as needing a full rebuild.
func (s *session) resetFlatMirror() {
	s.flatElemCount = -1
	s.flatElemRows = 0
	s.flatElemRowCount = nil
	s.flatView = flatMirrorView{}
}

// ensureElements keeps the typed elements in sync with legacy flat transcript
// assignments (tests/imports). Runtime mutations go through appendElement.
func (s *session) ensureElements() {
	if len(s.elements) == 0 && len(s.transcript) == 0 {
		s.flatMirror = nil
		s.resetFlatMirror()
		return
	}
	if len(s.elements) == 0 || !s.mirrorMatches() {
		s.elements = elementsFromLegacyLines(s.transcript)
		s.flatMirror = s.transcript
		s.resetFlatMirror()
		s.invalidateTranscriptRender()
	}
}

// elementsFromLegacyLines bootstraps typed elements from flat transcript
// lines used by tests or imported snapshots.
func elementsFromLegacyLines(lines []string) []transcriptElement {
	out := make([]transcriptElement, 0, len(lines))
	group := ""
	for _, raw := range lines {
		line := raw
		trimmed := strings.TrimSpace(line)
		switch trimmed {
		case "You:":
			group = "user"
		case "Intermediate:":
			group = "intermediate"
		case "Assistant:":
			group = "assistant"
		}
		el := transcriptElement{Kind: entryService, Group: group, Lines: []string{line}}
		role := classifyServiceRole(trimmed)
		switch trimmed {
		case "You:":
			el.Kind = entryUser
			role = roleLabelUser
		case "Intermediate:":
			role = roleLabelIntermediate
		case "Assistant:":
			role = roleLabelAssistant
		default:
			if group == "user" || group == "assistant" || group == "intermediate" {
				el.Kind = entryAssistant
				if group == "intermediate" {
					el.Intermediate = true
				}
			}
		}
		el.Roles = []string{role}
		if el.Kind == entryService && isStartupBriefLine(trimmed) {
			el.Hint = true
		}
		out = append(out, el)
	}
	return out
}

func classifyServiceRole(line string) string {
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "we "), isWelcomeVersionLine(trimmed):
		return roleHeader
	case strings.HasPrefix(trimmed, "error:"), strings.HasPrefix(trimmed, "denied:"):
		return roleError
	case strings.HasPrefix(trimmed, "warning:"):
		return roleWarning
	case strings.HasPrefix(trimmed, "approved:"):
		return roleSuccess
	case strings.HasPrefix(trimmed, "Steering:"), strings.HasPrefix(trimmed, "Follow-up:"):
		return roleSteering
	case strings.HasPrefix(trimmed, "Alt+Up"), strings.HasPrefix(trimmed, "[subagent]"):
		return roleMuted
	case strings.HasPrefix(trimmed, "thinking:"):
		return roleThinking
	case trimmed == "You:":
		return roleLabelUser
	case trimmed == "Assistant:":
		return roleLabelAssistant
	case trimmed == "Intermediate:":
		return roleLabelIntermediate
	case strings.HasPrefix(trimmed, "> "):
		return roleMuted
	case strings.HasPrefix(trimmed, "[tool]"):
		return roleToolHeader
	default:
		return rolePlain
	}
}

func levelsFromLines(lines []string) string {
	level := ""
	for _, line := range lines {
		switch classifyServiceRole(line) {
		case roleError:
			return "error"
		case roleWarning, roleSteering:
			level = "warning"
		case roleSuccess:
			if level == "" {
				level = "status"
			}
		case roleMuted, roleHeader:
			if level == "" {
				level = "info"
			}
		}
	}
	return level
}

// clearTranscriptView drops UI output without touching the conversation or store.
func (s *session) clearTranscriptView() {
	s.transcript = nil
	s.elements = nil
	s.flatMirror = nil
	s.resetFlatMirror()
	s.streamSegments = nil
	s.transcriptCache = nil
	s.liveTranscriptCache = nil
	s.invalidateTranscriptRender()
	s.regularElementIdx = 0
	s.regularClearPending = s.rawMode && s.regularMode
	s.welcomeSeparator = false
	s.resetScrollFollow()
	s.clearSelection()
	s.searchOpen = false
	s.searchQuery = ""
	s.searchMatches = nil
	s.searchIdx = 0
	s.visibleLinks = nil
}

// appendElement appends one typed element and refreshes the flat mirror.
func (s *session) appendElement(el transcriptElement) {
	s.ensureElements()
	s.elements = append(s.elements, el)
	s.invalidateTranscriptRender()
	s.syncMirror()
}

// syncMirror brings the flat transcript view up to date with the typed
// elements and the live stream segments. Rows of appended elements are added
// incrementally (O(element length) per append, BUG 0082); the mirror is
// rebuilt only when the transcript was edited externally, an element changed
// in place or the view settings that shape flat rows changed.
func (s *session) syncMirror() {
	if !s.mirrorBase() {
		s.rebuildMirror()
		return
	}
	// Drop the previous live tail; it is re-appended after the elements.
	s.transcript = s.transcript[:s.flatElemRows]
	for i := s.flatElemCount; i < len(s.elements); i++ {
		rows := s.elementFlatRows(s.elements[i])
		s.flatElemRowCount = append(s.flatElemRowCount, len(rows))
		s.transcript = append(s.transcript, rows...)
		s.flatElemRows += len(rows)
	}
	s.flatElemCount = len(s.elements)
	s.transcript = append(s.transcript, s.liveFlatRows()...)
	s.flatMirror = s.transcript
}

// rebuildMirror renders the whole flat transcript and resets the incremental
// mirror bookkeeping.
func (s *session) rebuildMirror() {
	lines, counts := s.flatElementRows()
	elemRows := len(lines)
	lines = append(lines, s.liveFlatRows()...)
	s.transcript = lines
	s.flatMirror = lines
	s.flatElemRows = elemRows
	s.flatElemCount = len(s.elements)
	s.flatElemRowCount = counts
	s.flatView = s.mirrorView()
}

// refreshElementMirror re-renders the flat rows of one element mutated in
// place (a tool call that finished) without rebuilding the whole mirror. The
// mirror is synced first so the row offsets of the element are known.
func (s *session) refreshElementMirror(idx int) {
	s.syncMirror()
	if !s.mirrorBase() || idx < 0 || idx >= s.flatElemCount || idx >= len(s.elements) {
		return
	}
	end := s.flatElemRows
	for j := s.flatElemCount - 1; j > idx; j-- {
		end -= s.flatElemRowCount[j]
	}
	start := end - s.flatElemRowCount[idx]
	rows := s.elementFlatRows(s.elements[idx])
	s.transcript = slices.Replace(s.transcript, start, end, rows...)
	s.flatElemRowCount[idx] = len(rows)
	s.flatElemRows += len(rows) - (end - start)
	s.flatMirror = s.transcript
}

// elementFlatRows returns the unwrapped flat transcript rows of one element.
func (s *session) elementFlatRows(el transcriptElement) []string {
	rows := s.elementViewRows(el, false)
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.text)
	}
	return out
}

// flatElementRows renders the unwrapped flat rows of all committed elements
// together with the row count of each element.
func (s *session) flatElementRows() ([]string, []int) {
	var out []string
	counts := make([]int, 0, len(s.elements))
	for _, el := range s.elements {
		rows := s.elementFlatRows(el)
		counts = append(counts, len(rows))
		out = append(out, rows...)
	}
	return out, counts
}

// liveFlatRows renders the unwrapped flat rows of the live stream segments.
func (s *session) liveFlatRows() []string {
	var out []string
	for _, seg := range s.liveSegments() {
		for _, row := range s.segmentViewRows(seg, false, s.markdownWidth()) {
			out = append(out, row.text)
		}
	}
	return out
}

// renderElementsFlat renders all elements without wrapping for legacy
// transcript consumers (search, copy, session snapshot) and as the reference
// full render that pins the incremental flat mirror in tests (BUG 0082).
func (s *session) renderElementsFlat() []string {
	out, _ := s.flatElementRows()
	return append(out, s.liveFlatRows()...)
}

// say appends service/text lines to the typed transcript.
func (s *session) say(text string) {
	s.appendServiceLines(text, false)
}

func (s *session) appendNotification(n uiNotification) {
	if !n.log {
		s.say(n.text)
		return
	}
	s.separateWelcome()
	lines := strings.Split(textwidth.StripANSIExceptSGR(n.text), "\n")
	plain := make([]string, len(lines))
	for i, line := range lines {
		line = sanitizeControls(line, true)
		plain[i] = textwidth.StripANSI(line)
		lines[i] = line
		if line != plain[i] {
			lines[i] += "\x1b[0m"
		}
	}
	s.appendElement(transcriptElement{Kind: entryService, Lines: plain, LogLines: lines})
}

// sayHint appends service lines that present commands or keys (setup hints,
// brief help); only hint rows may be command-highlighted (REQ-TUI-025).
func (s *session) sayHint(text string) {
	s.appendServiceLines(text, true)
}

func (s *session) appendServiceLines(text string, hint bool) {
	s.separateWelcome()
	lines := strings.Split(text, "\n")
	roles := make([]string, len(lines))
	clean := make([]string, len(lines))
	for i, line := range lines {
		clean[i] = sanitize(line)
		roles[i] = classifyServiceRole(clean[i])
	}
	s.appendElement(transcriptElement{
		Kind:  entryService,
		Lines: clean,
		Roles: roles,
		Level: levelsFromLines(clean),
		Hint:  hint,
	})
}

// sayService writes a standalone service/status message block separated from
// the preceding transcript content by one blank line.
func (s *session) sayService(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	s.ensureBlankLine()
	s.say(text)
}

// sayMarkdown renders assistant markdown and appends it as an assistant
// element in the current chat group (assistant by default, intermediate when
// the intermediate group is active).
func (s *session) sayMarkdown(text string) {
	group := s.chatGroup
	if group != "assistant" && group != "intermediate" {
		group = "assistant"
	}
	if group == "assistant" {
		s.presentedSource = text
		s.frameFailed = false
		if r, ok := s.ui.LookupRenderer("message", "assistant"); ok && r.Render != nil {
			ctx, cancel := contextWithTimeout2s()
			out, err := r.Render(ctx, map[string]any{"role": "assistant", "text": text})
			cancel()
			if err == nil && strings.TrimSpace(out) != "" {
				lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
				s.lastDisplay = out
				s.appendElement(transcriptElement{Kind: entryAssistant, Group: group, Lines: lines})
				return
			}
		}
	}
	el := transcriptElement{Kind: entryAssistant, Group: group, Markdown: text}
	if group == "assistant" {
		s.lastDisplay = text
		if r, ok := s.ui.LookupRenderer("message", "assistant_markdown"); ok && r.Render != nil {
			ctx, cancel := contextWithTimeout2s()
			out, err := r.Render(ctx, map[string]any{"role": "assistant", "text": text})
			if err == nil && ctx.Err() == nil && out != text && validDisplayMarkdown(out) {
				el.DisplayMarkdown = out
				s.lastDisplay = out
			}
			cancel()
		}
	}
	if el.DisplayMarkdown != "" {
		s.separateWelcome()
		el.Lines = s.renderMarkdownLinesWidth(el.DisplayMarkdown, group, s.markdownWidth())
	} else {
		el.Lines = s.renderMarkdownLines(text, group)
	}
	if group == "intermediate" {
		el.Intermediate = true
	}
	s.appendElement(el)
}

func validDisplayMarkdown(text string) bool {
	return len(text) <= 1<<20 && strings.TrimSpace(text) != "" && utf8.ValidString(text) && strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) < 0
}

func (s *session) renderMarkdownLines(text, group string) []string {
	s.separateWelcome()
	return markdown.Render(text, s.markdownImageStyle(group, s.markdownWidth()))
}

// markdownWidth returns the conservative display width available to markdown
// math layouts (two cells reserved for the row prefix and scrollbar).
func (s *session) markdownWidth() int {
	if s.viewCols <= 0 {
		return 0
	}
	width := s.viewCols - 2
	if width < 1 {
		width = 1
	}
	return width
}

func (s *session) renderMarkdownLinesWidth(text, group string, width int) []string {
	return markdown.Render(text, s.markdownStyle(group, width))
}

// markdownStyle builds the transcript markdown style for one chat group at
// the given available width. The "user" group leaves the base text and
// background to the transcript row styling.
func (s *session) markdownStyle(group string, width int) markdown.Style {
	style := markdown.DefaultStyle(s.colors && s.rawMode)
	style.Width = width
	style.Mermaid = s.cfg.Markdown.Mermaid
	switch group {
	case "intermediate":
		textCode, bg := s.intermediateMessageCodes()
		style.Text, style.Background = textCode, bg
	case "user":
	default:
		style.Text, style.Background = s.assistantMessageCodes()
	}
	style.Heading = firstNonEmpty(s.theme.MDHeading, s.theme.Header)
	style.Bold = firstNonEmpty(s.theme.MDBold, style.Bold)
	style.Italic = firstNonEmpty(s.theme.MDItalic, style.Italic)
	style.Strike = firstNonEmpty(s.theme.MDStrike, style.Strike)
	style.Code = firstNonEmpty(s.theme.MDCode, s.theme.Warning)
	style.CodeBlock = firstNonEmpty(s.theme.MDCodeBlock, s.theme.Text)
	style.Link = firstNonEmpty(s.theme.MDLink, s.theme.Prompt)
	style.Muted = firstNonEmpty(s.theme.MDQuote, s.theme.Muted)
	style.Plus = firstNonEmpty(s.theme.ToolDiffAdded, s.theme.Success)
	style.Minus = firstNonEmpty(s.theme.ToolDiffRemoved, s.theme.Error)
	style.Hunk = firstNonEmpty(s.theme.ToolDiffContext, s.theme.Prompt)
	style.SyntaxKeyword = firstNonEmpty(s.theme.SyntaxKeyword, style.SyntaxKeyword)
	style.SyntaxString = firstNonEmpty(s.theme.SyntaxString, style.SyntaxString)
	style.SyntaxComment = firstNonEmpty(s.theme.SyntaxComment, style.SyntaxComment)
	style.SyntaxNumber = firstNonEmpty(s.theme.SyntaxNumber, style.SyntaxNumber)
	style.Hyperlinks = s.terminalHyperlinks()
	style.LinkMetadata = s.rawMode && !s.regularMode
	return style
}

func (s *session) beginUserGroup(line string) {
	s.ensureBlankLine()
	s.appendElement(transcriptElement{
		Kind:     entryUser,
		Group:    "user",
		Lines:    s.userPromptLines(line, s.markdownWidth()),
		Markdown: line,
		Roles:    []string{roleLabelUser, rolePlain},
	})
	s.chatGroup = "user"
	s.intermediateOpen = false
}

// appendUserImages appends one inline image element per image attachment of a
// user prompt (D-148). Each element renders as Kitty/iTerm2 graphics when the
// terminal supports inline images and stays an [image <mime>] label otherwise.
func (s *session) appendUserImages(attachments []llm.ContentBlock) {
	for _, a := range attachments {
		if a.Type != "image" || a.MediaType == "" || a.Data == "" {
			continue
		}
		img := annotateTranscriptImage(&transcriptImage{Data: a.Data, MediaType: a.MediaType})
		s.appendElement(transcriptElement{Kind: entryImage, Group: "user", Image: img})
	}
}

func (s *session) ensureIntermediateGroup() {
	if s.intermediateOpen {
		return
	}
	s.ensureBlankLine()
	s.appendElement(transcriptElement{
		Kind:  entryService,
		Group: "intermediate",
		Lines: []string{"Intermediate:"},
		Roles: []string{roleLabelIntermediate},
	})
	s.chatGroup = "intermediate"
	s.intermediateOpen = true
}

func (s *session) beginAssistantGroup() {
	s.ensureBlankLine()
	s.appendElement(transcriptElement{
		Kind:  entryService,
		Group: "assistant",
		Lines: []string{"Assistant:"},
		Roles: []string{roleLabelAssistant},
	})
	s.chatGroup = "assistant"
}

func (s *session) ensureBlankLine() {
	s.ensureElements()
	if s.lastFlatLineNonEmpty() {
		s.appendElement(transcriptElement{Kind: entryService, Lines: []string{""}})
	}
}

func (s *session) lastFlatLineNonEmpty() bool {
	s.ensureElements()
	if !s.mirrorMatches() {
		s.elements = elementsFromLegacyLines(s.transcript)
		s.flatMirror = s.transcript
		s.resetFlatMirror()
	}
	if len(s.transcript) == 0 {
		return false
	}
	return strings.TrimSpace(s.transcript[len(s.transcript)-1]) != ""
}

func contextWithTimeout2s() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 2*time.Second)
}

// viewRow is one logical rendered transcript row before terminal wrapping.
type viewRow struct {
	text           string
	group          string
	role           string
	kind           transcriptKind
	intermediate   bool
	hint           bool
	image          *transcriptImage
	remoteImageURL string
}

// policy helpers

func (s *session) outputLevel() string {
	lvl := strings.ToLower(strings.TrimSpace(s.cfg.Output.Level))
	switch lvl {
	case "quiet", "normal", "verbose", "debug":
		return lvl
	default:
		return "normal"
	}
}

func (s *session) effectiveThinkingMode() string {
	mode := strings.ToLower(strings.TrimSpace(s.cfg.Output.Thinking))
	hidden := false
	switch mode {
	case "hidden", "head", "full":
		hidden = mode == "hidden"
	default:
		if s.hideThinking || s.cfg.HideThinkingBlock {
			mode = "hidden"
			hidden = true
			break
		}
		switch s.outputLevel() {
		case "quiet":
			mode = "hidden"
			hidden = true
		case "debug":
			mode = "full"
		default:
			mode = "head"
		}
	}
	if hidden && s.thinkingRevealed {
		if s.thinkingExpanded {
			return "full"
		}
		return "head"
	}
	return mode
}

func (s *session) effectiveToolsMode() string {
	mode := strings.ToLower(strings.TrimSpace(s.cfg.Output.Tools))
	hidden := false
	switch mode {
	case "hidden", "head", "full":
		hidden = mode == "hidden"
	default:
		switch s.outputLevel() {
		case "quiet":
			mode = "hidden"
			hidden = true
		case "debug":
			mode = "full"
		default:
			mode = "head"
		}
	}
	if hidden && s.toolsRevealed && s.toolExpanded {
		return "full"
	}
	if hidden && s.toolsRevealed && !s.toolExpanded {
		return "head"
	}
	return mode
}

func (s *session) thinkingHeadLines() int {
	if s.outputLevel() == "verbose" && firstNonEmpty(strings.ToLower(s.cfg.Output.Thinking), "inherit") == "inherit" {
		return 12
	}
	n := s.cfg.Output.ThinkingLines
	if n < config.MinOutputLines || n > config.MaxOutputLines {
		n = config.DefaultOutputThinkingLines
	}
	return n
}

func (s *session) previewHeadLines() int {
	if s.outputLevel() == "verbose" && firstNonEmpty(strings.ToLower(s.cfg.Output.Tools), "inherit") == "inherit" {
		return 20
	}
	n := s.cfg.Output.PreviewLines
	if n < config.MinOutputLines || n > config.MaxOutputLines {
		n = config.DefaultOutputPreviewLines
	}
	return n
}

func (s *session) outputTimings() string {
	v := strings.ToLower(strings.TrimSpace(s.cfg.Output.Timings))
	switch v {
	case "off", "steps", "steps+tools", "full":
		return v
	default:
		return config.DefaultOutputTimings
	}
}

func (s *session) timingsShowTools() bool {
	switch s.outputTimings() {
	case "steps+tools", "full":
		return true
	}
	return false
}

func (s *session) timingsShowSummary() bool {
	return s.outputTimings() != "off"
}

func (s *session) timingsShowSteps() bool {
	return s.outputTimings() == "full" || s.outputLevel() == "debug"
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	ms := d.Milliseconds()
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	total := int(d.Seconds())
	return fmt.Sprintf("%dm %02ds", total/60, total%60)
}

func (s *session) elementExpanded(el transcriptElement) bool {
	if el.Expanded || s.cfg.Output.ExpandAll {
		return true
	}
	if el.Kind == entryThinking {
		return s.thinkingExpanded
	}
	if el.Kind == entryTool {
		return s.toolExpanded
	}
	return false
}

// elementViewRows produces the logical rows of one element; marker rows of
// pre-rendered markdown images are resolved into inline image rows.
func (s *session) elementViewRows(el transcriptElement, regular bool) []viewRow {
	return s.applyMarkdownImageRows(s.elementViewRowsPlain(el, regular))
}

// elementViewRowsPlain produces the logical rows of one element.
func (s *session) elementViewRowsPlain(el transcriptElement, regular bool) []viewRow {
	switch el.Kind {
	case entryUser:
		rows := make([]viewRow, 0, len(el.Lines))
		for i, line := range el.Lines {
			role := rolePlain
			if i < len(el.Roles) {
				role = el.Roles[i]
			}
			rows = append(rows, viewRow{text: line, group: "user", role: role, kind: el.Kind})
		}
		return rows
	case entryAssistant:
		rows := make([]viewRow, 0, len(el.Lines))
		for _, line := range el.Lines {
			rows = append(rows, viewRow{text: line, group: el.Group, role: rolePlain, kind: el.Kind, intermediate: el.Intermediate})
		}
		return rows
	case entryThinking:
		return s.thinkingViewRows(el.Thinking, s.elementExpanded(el), s.effectiveThinkingMode(), regular)
	case entryImage:
		if el.Image == nil {
			return nil
		}
		// The row text is the [image <mime>] label kept when the terminal
		// cannot display inline graphics; appendTranscriptRow swaps it for the
		// graphics escape rows when inline images are available.
		return []viewRow{{text: el.Image.fallbackLabel(), group: "user", role: roleMuted, kind: entryImage, image: el.Image}}
	case entryTool:
		if el.Tool == nil {
			return nil
		}
		return s.toolViewRows(*el.Tool, s.elementExpanded(el), regular)
	default:
		rows := make([]viewRow, 0, len(el.Lines))
		for i, line := range el.Lines {
			role := rolePlain
			if i < len(el.Roles) {
				role = el.Roles[i]
			}
			rows = append(rows, viewRow{text: line, group: el.Group, role: role, kind: entryService, hint: el.Hint})
		}
		return rows
	}
}

// elementViewRowsAt renders one element for the given transcript width,
// re-rendering persisted assistant markdown so display math can fall back to
// raw source when the layout does not fit (D-148).
func (s *session) elementViewRowsAt(el transcriptElement, regular bool, width int) []viewRow {
	if s.colors && el.LogLines != nil {
		el.Lines = el.LogLines
	}
	if el.Kind == entryUser && width > 0 && (hasTableCandidate(el.Markdown) || hasMermaidFence(el.Markdown) || hasMarkdownImageLine(el.Markdown) || hasLinkCandidate(el.Markdown)) {
		el.Lines = s.userPromptLines(el.Markdown, width)
	}
	if el.Kind == entryAssistant && strings.TrimSpace(el.Markdown) != "" && width > 0 {
		style := s.markdownImageStyle(el.Group, width)
		style.LinkMetadata = s.rawMode && !regular
		source := el.Markdown
		if el.DisplayMarkdown != "" {
			source = el.DisplayMarkdown
			style.Image = nil
		}
		lines := markdown.Render(source, style)
		return s.markdownImageRows(lines, viewRow{group: el.Group, role: rolePlain, kind: el.Kind, intermediate: el.Intermediate})
	}
	return s.elementViewRows(el, regular)
}

func (s *session) thinkingViewRows(text string, expanded bool, mode string, regular bool) []viewRow {
	trimmed := strings.TrimRight(text, "\n")
	if strings.TrimSpace(trimmed) == "" {
		return nil
	}
	lines := strings.Split(trimmed, "\n")
	if mode == "hidden" || (regular && s.outputLevel() == "quiet") {
		return []viewRow{{text: "thinking: hidden (Ctrl+T to show)", group: "intermediate", role: roleThinking, kind: entryThinking}}
	}
	head := len(lines)
	if mode == "head" && !expanded {
		head = s.thinkingHeadLines()
	}
	if regular {
		head = len(lines)
	}
	if expanded {
		head = len(lines)
	}
	if head < 0 {
		head = 0
	}
	if head > len(lines) {
		head = len(lines)
	}
	rows := make([]viewRow, 0, head+1)
	for i := 0; i < head; i++ {
		// Thinking text is model output: sanitize it like tool output and
		// markdown rows so literal tabs never reach terminal rows (BUG 0050).
		line := sanitize(lines[i])
		if i == 0 {
			line = "thinking: " + line
		} else {
			line = "  " + line
		}
		rows = append(rows, viewRow{text: line, group: "intermediate", role: roleThinking, kind: entryThinking})
	}
	if head < len(lines) {
		rows = append(rows, viewRow{
			text:  fmt.Sprintf("... %d more lines (Ctrl+T to expand)", len(lines)-head),
			group: "intermediate", role: roleThinking, kind: entryThinking,
		})
	}
	return rows
}

func (s *session) segmentViewRows(seg streamSegment, regular bool, width int) []viewRow {
	if strings.TrimSpace(seg.Text) == "" {
		return nil
	}
	if seg.Kind == entryThinking {
		return s.thinkingViewRows(seg.Text, s.thinkingExpanded, s.effectiveThinkingMode(), regular)
	}
	if regular {
		return nil
	}
	if seg.Kind == entryAssistant && (hasMermaidFence(seg.Text) || hasTableCandidate(seg.Text)) {
		style := s.markdownStyle("assistant", width)
		style.MermaidStreaming = true
		lines := markdown.Render(seg.Text, style)
		rows := make([]viewRow, 0, len(lines))
		for _, line := range lines {
			rows = append(rows, viewRow{text: line, group: "intermediate", role: rolePlain, kind: entryAssistant, intermediate: true})
		}
		return rows
	}
	rows := make([]viewRow, 0)
	for _, line := range strings.Split(strings.TrimRight(seg.Text, "\n"), "\n") {
		rows = append(rows, viewRow{text: sanitize(line), group: "intermediate", role: rolePlain, kind: entryAssistant, intermediate: true})
	}
	return rows
}

// liveSegments returns the streaming segments, falling back to direct
// streamThinking/streamText test fields when no deltas were appended.
func (s *session) liveSegments() []streamSegment {
	if len(s.streamSegments) > 0 {
		return s.streamSegments
	}
	var out []streamSegment
	if strings.TrimSpace(s.streamThinking) != "" {
		out = append(out, streamSegment{Kind: entryThinking, Text: s.streamThinking})
	}
	if strings.TrimSpace(s.streamText) != "" {
		out = append(out, streamSegment{Kind: entryAssistant, Text: s.streamText})
	}
	return out
}

func (s *session) appendStreamDelta(kind transcriptKind, delta string) {
	if len(s.streamSegments) > 0 && s.streamSegments[len(s.streamSegments)-1].Kind == kind {
		s.streamSegments[len(s.streamSegments)-1].Text += delta
		return
	}
	s.streamSegments = append(s.streamSegments, streamSegment{Kind: kind, Text: delta})
}

// appendThinkingElement stores a reasoning block at its chronological place.
func (s *session) appendThinkingElement(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	s.ensureIntermediateGroup()
	s.appendElement(transcriptElement{
		Kind:     entryThinking,
		Group:    "intermediate",
		Thinking: strings.TrimRight(text, "\n"),
		Level:    "info",
		Expanded: s.cfg.Output.ExpandAll || s.thinkingExpanded,
	})
}

// appendToolElement stores a tool call block at its chronological place.
func (s *session) appendToolElement(e toolEntry) {
	s.ensureIntermediateGroup()
	copyEntry := e
	s.elements = append(s.elements, transcriptElement{
		Kind:     entryTool,
		Group:    "intermediate",
		Tool:     &copyEntry,
		Level:    "status",
		Expanded: s.cfg.Output.ExpandAll || s.toolExpanded,
	})
	s.invalidateTranscriptRender()
}

func (s *session) updateToolElement(e toolEntry) {
	for i := len(s.elements) - 1; i >= 0; i-- {
		el := &s.elements[i]
		if el.Kind == entryTool && el.Tool != nil && el.Tool.Name == e.Name && el.Tool.Running {
			cp := e
			el.Tool = &cp
			s.invalidateTranscriptRender()
			s.refreshElementMirror(i)
			return
		}
	}
}

// toolViewRows renders one tool call with its per-tool summary and preview.
func (s *session) toolViewRows(e toolEntry, expanded bool, regular bool) []viewRow {
	mode := s.effectiveToolsMode()
	status := "running"
	if !e.Running {
		if e.IsError {
			status = "error"
		} else {
			status = "ok"
		}
	}
	summary := s.toolSummary(e)
	head := "[tool] " + e.Name + " (" + status + ")"
	if !e.Running && s.timingsShowTools() && e.Duration > 0 {
		head += " " + formatDuration(e.Duration)
	}
	if summary != "" {
		head += " " + summary
	}
	rows := []viewRow{{text: head, group: "intermediate", role: roleToolHeader, kind: entryTool}}
	if status == "running" {
		return rows
	}
	if e.IsError {
		body := strings.Split(strings.TrimRight(e.Output, "\n"), "\n")
		for i := range body {
			body[i] = sanitize(body[i])
		}
		if len(body) == 1 && body[0] == "" {
			body = []string{"error: tool failed"}
		}
		if !regular && len(body) > 15 && !expanded {
			more := len(body) - 15
			body = append(body[:15], fmt.Sprintf("... %d more lines (Ctrl+O to expand)", more))
		}
		for _, line := range body {
			rows = append(rows, viewRow{text: "  " + line, group: "intermediate", role: roleToolErrorBody, kind: entryTool})
		}
		return rows
	}
	if mode == "hidden" {
		if regular {
			return rows
		}
		return rows
	}
	body := s.toolBodyLines(e)
	if len(body) == 0 {
		return rows
	}
	if mode == "hidden" {
		return rows
	}
	limit := len(body)
	if mode == "head" && !expanded && !regular {
		limit = s.previewHeadLines()
	}
	if regular && mode != "full" && mode != "head" {
		limit = len(body)
	}
	if expanded || s.cfg.Output.ExpandAll {
		limit = len(body)
	}
	if limit > len(body) {
		limit = len(body)
	}
	if limit < 0 {
		limit = 0
	}
	for i := 0; i < limit; i++ {
		rows = append(rows, viewRow{text: "  " + body[i], group: "intermediate", role: roleToolBody, kind: entryTool})
	}
	if limit < len(body) && (!regular || mode != "head") {
		rows = append(rows, viewRow{
			text:  fmt.Sprintf("  ... %d more lines (Ctrl+O to expand)", len(body)-limit),
			group: "intermediate", role: roleToolBody, kind: entryTool,
		})
	}
	return rows
}

func (s *session) toolSummary(e toolEntry) string {
	name := strings.ToLower(e.Name)
	raw := strings.TrimSpace(e.Input)
	var m map[string]any
	if raw != "" && json.Unmarshal([]byte(raw), &m) == nil {
		str := func(keys ...string) string {
			for _, k := range keys {
				if v, ok := m[k]; ok {
					if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
						return s
					}
				}
			}
			return ""
		}
		switch {
		case name == "read":
			out := sanitize(str("path"))
			if off := m["offset"]; off != nil && fmt.Sprint(off) != "0" {
				out += fmt.Sprintf(" offset=%v", off)
			}
			if lim := m["limit"]; lim != nil && fmt.Sprint(lim) != "0" {
				out += fmt.Sprintf(" limit=%v", lim)
			}
			return out
		case name == "write":
			return sanitize(str("path"))
		case name == "edit":
			out := sanitize(str("path"))
			if v, ok := m["replace_all"].(bool); ok && v {
				out += " (replace all)"
			}
			return out
		case name == "bash":
			cmd := str("command")
			if cmd == "" {
				cmd = raw
			}
			return truncateLine(sanitize(toolFirstLine(cmd)), maxDebugInputRunes)
		case name == "grep" || name == "find":
			pat := str("pattern")
			p := str("path")
			if p != "" {
				return truncateLine(sanitize(pat+" in "+p), maxDebugInputRunes)
			}
			return truncateLine(sanitize(pat), maxDebugInputRunes)
		case name == "ls":
			p := str("path")
			if p == "" {
				p = "."
			}
			return sanitize(p)
		case strings.HasPrefix(name, "mcp") || name == "agent":
			role := str("role", "name", "server")
			prompt := str("prompt", "task", "query", "url", "command")
			if role != "" && prompt != "" {
				return truncateLine(sanitize(role+": "+prompt), maxDebugInputRunes)
			}
			if role != "" {
				return sanitize(role)
			}
			if prompt != "" {
				return truncateLine(sanitize(prompt), maxDebugInputRunes)
			}
		}
		return truncateLine(sanitize(compactJSON(m)), maxDebugInputRunes)
	}
	if raw == "" {
		return ""
	}
	return truncateLine(sanitize(toolFirstLine(raw)), maxDebugInputRunes)
}

func toolFirstLine(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func compactJSON(m map[string]any) string {
	data, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(data)
}

func (s *session) toolBodyLines(e toolEntry) []string {
	name := strings.ToLower(e.Name)
	raw := strings.TrimSpace(e.Input)
	var m map[string]any
	_ = json.Unmarshal([]byte(raw), &m)
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := m[k]; ok {
				if s, ok := v.(string); ok {
					return s
				}
			}
		}
		return ""
	}
	switch name {
	case "write":
		if content := str("content"); content != "" {
			lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
			for i := range lines {
				lines[i] = sanitize(lines[i])
			}
			out := []string{fmt.Sprintf("%s (%d bytes)", sanitize(str("path")), len(content))}
			preview := lines
			if !s.toolExpanded && !s.cfg.Output.ExpandAll && s.effectiveToolsMode() == "head" && len(preview) > s.previewHeadLines() {
				preview = preview[:s.previewHeadLines()]
			}
			out = append(out, preview...)
			if strings.TrimSpace(e.Output) != "" {
				for _, line := range strings.Split(strings.TrimRight(e.Output, "\n"), "\n") {
					out = append(out, sanitize(line))
				}
			}
			return out
		}
	case "edit":
		path := sanitize(str("path"))
		old := str("old")
		newText := str("new")
		if old != "" || newText != "" {
			var b strings.Builder
			fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", path, path)
			fmt.Fprintf(&b, "@@ -1 +1 @@\n")
			for _, line := range strings.Split(strings.TrimRight(old, "\n"), "\n") {
				fmt.Fprintf(&b, "-%s\n", line)
			}
			for _, line := range strings.Split(strings.TrimRight(newText, "\n"), "\n") {
				fmt.Fprintf(&b, "+%s\n", line)
			}
			style := diff.Style{Colors: s.colors && s.rawMode, Plus: firstNonEmpty(s.theme.ToolDiffAdded, s.theme.Success), Minus: firstNonEmpty(s.theme.ToolDiffRemoved, s.theme.Error), Hunk: firstNonEmpty(s.theme.ToolDiffContext, s.theme.Prompt)}
			return diff.Render(b.String(), style)
		}
	}
	if strings.TrimSpace(e.Output) == "" {
		return nil
	}
	lines := strings.Split(strings.TrimRight(e.Output, "\n"), "\n")
	for i := range lines {
		lines[i] = sanitize(lines[i])
	}
	return lines
}

func (s *session) toolRowsForFlat(e toolEntry) []string {
	rows := s.toolViewRows(e, s.toolExpanded || s.cfg.Output.ExpandAll, false)
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.text)
	}
	return out
}

// renderToolEntry renders one tool call with the active collapse policy.
func (s *session) renderToolEntry(e toolEntry) []string {
	if s.ui != nil {
		if r, ok := s.ui.LookupRenderer("tool", e.Name); ok && r.Render != nil {
			ctx, cancel := contextWithTimeout2s()
			out, err := r.Render(ctx, map[string]any{
				"tool": e.Name, "input": e.Input, "output": e.Output,
				"is_error": e.IsError, "running": e.Running,
			})
			cancel()
			if err == nil && strings.TrimSpace(out) != "" {
				return strings.Split(strings.TrimRight(out, "\n"), "\n")
			}
		}
	}
	return s.toolRowsForFlat(e)
}

// flushToolEntries finalizes pending tool entries; tool elements already sit at
// their chronological positions, so this only refreshes the flat mirror.
func (s *session) flushToolEntries() {
	s.ensureElements()
	if len(s.toolEntries) == 0 {
		return
	}
	s.toolEntries = nil
	s.syncMirror()
}

// transcriptRenderData is the wrapped transcript output for one width.
type transcriptRenderData struct {
	lines        []string
	groups       []string
	views        []viewRow
	promptStarts []int
}

// liveTranscriptCache holds the combined committed-plus-live transcript for
// one width, reused across redraws until the live stream text changes.
type liveTranscriptCache struct {

	// segments is the live tail the combined rows were built from.
	segments []streamSegment

	// baseRows is the committed row count kept at the start of data.
	baseRows int

	// baseStarts is the committed prompt-start count kept in data.
	baseStarts int

	// data is the combined render: committed base followed by live rows.
	data transcriptRenderData
}

// transcriptRenderSignature identifies cached committed-transcript output.
// Spinner ticks and live-stream frames reuse it until messages or view
// settings change, avoiding a full markdown re-wrap on every redraw.
type transcriptRenderSignature struct {
	version          uint64
	elementCount     int
	regular          bool
	colors           bool
	hyperlinks       bool
	theme            Theme
	lang             i18n.Lang
	outputLevel      string
	thinkingMode     string
	toolsMode        string
	thinkingHead     int
	previewHead      int
	outputTimings    string
	hideThinking     bool
	thinkingExpanded bool
	toolExpanded     bool
	thinkingRevealed bool
	toolsRevealed    bool
	expandAll        bool
}

func (s *session) invalidateTranscriptRender() {
	s.transcriptRenderVer++
}

func (s *session) transcriptSignature(regular bool) transcriptRenderSignature {
	return transcriptRenderSignature{
		version:          s.transcriptRenderVer,
		elementCount:     len(s.elements),
		regular:          regular,
		colors:           s.colors,
		hyperlinks:       s.terminalHyperlinks(),
		theme:            s.theme,
		lang:             s.lang,
		outputLevel:      s.outputLevel(),
		thinkingMode:     s.effectiveThinkingMode(),
		toolsMode:        s.effectiveToolsMode(),
		thinkingHead:     s.thinkingHeadLines(),
		previewHead:      s.previewHeadLines(),
		outputTimings:    s.outputTimings(),
		hideThinking:     s.hideThinking,
		thinkingExpanded: s.thinkingExpanded,
		toolExpanded:     s.toolExpanded,
		thinkingRevealed: s.thinkingRevealed,
		toolsRevealed:    s.toolsRevealed,
		expandAll:        s.cfg.Output.ExpandAll,
	}
}

func (s *session) appendTranscriptRow(out *transcriptRenderData, width int, vr viewRow) {
	if vr.image != nil {
		// Inline image rows are emitted verbatim: no wrap, no row prefix and no
		// styling. Without graphics support the [image <mime>] label row below
		// stays as the text fallback.
		if rows, ok := s.imageGraphicsRows(vr.image, width); ok {
			for _, row := range rows {
				out.lines = append(out.lines, row)
				out.groups = append(out.groups, "")
				out.views = append(out.views, viewRow{kind: entryImage})
			}
			return
		}
	}
	startIdx := len(out.lines)
	for _, part := range strings.Split(vr.text, "\n") {
		if part == "" {
			out.lines = append(out.lines, "")
			out.groups = append(out.groups, "")
			out.views = append(out.views, viewRow{text: "", group: "", role: rolePlain})
			continue
		}
		if vr.hint {
			part = s.highlightHintLine(part)
		}
		for _, wl := range markdown.Wrap(part, width) {
			if wl == "" {
				out.lines = append(out.lines, "")
				out.groups = append(out.groups, "")
				out.views = append(out.views, viewRow{text: "", group: "", role: rolePlain})
				continue
			}
			line := " " + wl
			first := len(out.lines) == startIdx
			if first && s.colors {
				switch vr.role {
				case roleLabelUser:
					line = markdown.OSC133A + markdown.OSC133B + line
				case roleLabelAssistant, roleLabelIntermediate:
					line = markdown.OSC133C + line
				}
			}
			out.lines = append(out.lines, line)
			out.groups = append(out.groups, vr.group)
			out.views = append(out.views, vr)
		}
	}
	if vr.role == roleLabelUser && len(out.lines) > startIdx {
		out.promptStarts = append(out.promptStarts, startIdx)
	}
}

// buildTranscriptData wraps typed elements for a viewport width. Committed
// elements are cached per width and re-wrapped only when the transcript or
// view settings change; live stream segments are wrapped separately and
// appended incrementally to a reused combined buffer.
func (s *session) buildTranscriptData(width int, regular bool) ([]string, []string, []viewRow, []int) {
	if width < 1 {
		width = 1
	}
	s.ensureElements()
	sig := s.transcriptSignature(regular)
	if s.transcriptCache == nil || s.transcriptCacheSig != sig {
		s.transcriptCacheSig = sig
		s.transcriptCache = make(map[int]transcriptRenderData)
		s.liveTranscriptCache = nil
	}
	base, ok := s.transcriptCache[width]
	if !ok {
		for _, el := range s.elements {
			for _, vr := range s.elementViewRowsAt(el, regular, width) {
				s.appendTranscriptRow(&base, width, vr)
			}
		}
		s.transcriptCache[width] = base
		if s.liveTranscriptCache != nil {
			delete(s.liveTranscriptCache, width)
		}
	}
	segments := s.liveSegments()
	if len(segments) == 0 {
		if s.liveTranscriptCache != nil {
			delete(s.liveTranscriptCache, width)
		}
		return base.lines, base.groups, base.views, base.promptStarts
	}
	if s.liveTranscriptCache == nil {
		s.liveTranscriptCache = make(map[int]*liveTranscriptCache)
	}
	lc := s.liveTranscriptCache[width]
	if lc != nil && sameStreamSegments(lc.segments, segments) {
		return lc.data.lines, lc.data.groups, lc.data.views, lc.data.promptStarts
	}
	if lc == nil {
		lc = &liveTranscriptCache{
			baseRows:   len(base.lines),
			baseStarts: len(base.promptStarts),
			data: transcriptRenderData{
				lines:        append([]string(nil), base.lines...),
				groups:       append([]string(nil), base.groups...),
				views:        append([]viewRow(nil), base.views...),
				promptStarts: append([]int(nil), base.promptStarts...),
			},
		}
		s.liveTranscriptCache[width] = lc
	} else {
		// Drop the previous live tail in place and reuse the buffer capacity,
		// so a streaming delta does not copy the committed transcript again.
		clear(lc.data.lines[lc.baseRows:])
		clear(lc.data.groups[lc.baseRows:])
		clear(lc.data.views[lc.baseRows:])
		clear(lc.data.promptStarts[lc.baseStarts:])
		lc.data.lines = lc.data.lines[:lc.baseRows]
		lc.data.groups = lc.data.groups[:lc.baseRows]
		lc.data.views = lc.data.views[:lc.baseRows]
		lc.data.promptStarts = lc.data.promptStarts[:lc.baseStarts]
	}
	for _, seg := range segments {
		for _, vr := range s.segmentViewRows(seg, regular, width) {
			s.appendTranscriptRow(&lc.data, width, vr)
		}
	}
	lc.segments = append(lc.segments[:0], segments...)
	return lc.data.lines, lc.data.groups, lc.data.views, lc.data.promptStarts
}

// sameStreamSegments reports whether two live tails have the same kinds and
// text, so cached live rows can be reused without re-wrapping.
func sameStreamSegments(a, b []streamSegment) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Kind != b[i].Kind || a[i].Text != b[i].Text {
			return false
		}
	}
	return true
}

// EOF: "transcript.go"
