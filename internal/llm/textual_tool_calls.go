// File: "textual_tool_calls.go"

package llm

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"
)

// Bounds for textual tool-call envelopes keep parsing linear and fail-loud.
const (
	maxTextualToolCallBytes      = 1 << 20
	maxTextualToolCalls          = 64
	maxTextualToolCallParameters = 128
	maxTextualTagBytes           = 4096
	maxTextualNameBytes          = 256
)

// rawTextualToolCall is one parsed invoke of a textual envelope.
type rawTextualToolCall struct {
	Name   string
	Params map[string]string
}

// parsedTextualTag is one structurally parsed XML or DSML tag.
type parsedTextualTag struct {
	closing     bool
	selfClosing bool
	dsml        bool
	name        string
	attrs       string
	end         int
}

// TextualToolCallEnvelope is one canonical textual envelope occurrence.
type TextualToolCallEnvelope struct {
	// Prefix is the visible assistant text before the envelope.
	Prefix string

	// Calls contains the parsed invoke entries in order.
	Calls []TextualToolCall

	// Start and End are byte offsets of the envelope in the source text.
	Start int
	End   int
}

// TextualToolCall is one parsed textual tool invocation.
type TextualToolCall struct {
	// Name is the requested tool name.
	Name string

	// Params holds raw string parameter values (XML-decoded for XML).
	Params map[string]string
}

// HasTextualToolCallMarker reports whether text contains a textual tool-call
// envelope or malformed envelope candidate that must fail loud if unnormalized.
func HasTextualToolCallMarker(text string) bool {
	_, detected, _ := classifyTextualToolCalls(text)
	return detected
}

// TextualToolCallMarkupError returns an explicit error when text still carries
// a textual tool-call envelope or malformed envelope candidate.
func TextualToolCallMarkupError(text string) error {
	_, calls, detected, err := classifyTextualToolCallsFull(text)
	if !detected {
		return nil
	}
	if err != nil {
		return fmt.Errorf("llm: textual tool-call envelope: %w", err)
	}
	return fmt.Errorf("llm: textual tool-call envelope with %d call(s) was not normalized at the LLM boundary", len(calls))
}

// ParseTextualToolCallEnvelope parses the textual tool-call envelope at the
// end of text. detected=false means ordinary assistant text; detected=true
// with err!=nil means a malformed or unsupported envelope.
func ParseTextualToolCallEnvelope(text string) (prefix string, calls []TextualToolCall, detected bool, err error) {
	fullPrefix, rawCalls, detected, err := classifyTextualToolCallsFull(text)
	if !detected || err != nil {
		return fullPrefix, nil, detected, err
	}
	calls = make([]TextualToolCall, len(rawCalls))
	for i, raw := range rawCalls {
		params := make(map[string]string, len(raw.Params))
		for k, v := range raw.Params {
			params[k] = v
		}
		calls[i] = TextualToolCall{Name: raw.Name, Params: params}
	}
	return fullPrefix, calls, true, nil
}

// NormalizeTextualToolCalls converts textual tool-call envelopes in response
// text blocks into structured tool_use blocks marked Textual. The response is
// modified only when all text blocks parse cleanly.
func NormalizeTextualToolCalls(resp *Response) error {
	if resp == nil || len(resp.Content) == 0 {
		return nil
	}
	existingIDs := map[string]bool{}
	for _, block := range resp.Content {
		if block.ID != "" {
			existingIDs[block.ID] = true
		}
	}
	type replacement struct {
		blocks []ContentBlock
	}
	replacements := map[int]replacement{}
	seq := 0
	next := 1
	var totalCalls int
	var toolNames []string
	for i, block := range resp.Content {
		if block.Type != "text" || block.Text == "" {
			continue
		}
		prefix, rawCalls, detected, err := classifyTextualToolCallsFull(block.Text)
		if !detected {
			continue
		}
		if err != nil {
			wrapped := fmt.Errorf("llm: textual tool-call envelope: %w", err)
			slog.Debug("llm.textual_tool_call_error", "error", err.Error())
			return wrapped
		}
		blocks := make([]ContentBlock, 0, len(rawCalls)+1)
		if strings.TrimSpace(prefix) != "" {
			blocks = append(blocks, ContentBlock{Type: "text", Text: prefix})
		}
		for _, raw := range rawCalls {
			id := ""
			for {
				candidate := fmt.Sprintf("call_text_%d_%d", seq, next)
				next++
				if !existingIDs[candidate] {
					existingIDs[candidate] = true
					id = candidate
					break
				}
			}
			params := raw.Params
			if params == nil {
				params = map[string]string{}
			}
			input, merr := json.Marshal(params)
			if merr != nil {
				wrapped := fmt.Errorf("llm: textual tool-call envelope: encode %s arguments: %w", raw.Name, merr)
				slog.Debug("llm.textual_tool_call_error", "error", merr.Error())
				return wrapped
			}
			blocks = append(blocks, ContentBlock{
				Type:    "tool_use",
				ID:      id,
				Name:    raw.Name,
				Input:   input,
				Textual: true,
			})
			totalCalls++
			toolNames = append(toolNames, raw.Name)
		}
		replacements[i] = replacement{blocks: blocks}
	}
	if len(replacements) == 0 {
		return nil
	}
	out := make([]ContentBlock, 0, len(resp.Content)+totalCalls)
	for i, block := range resp.Content {
		if repl, ok := replacements[i]; ok {
			out = append(out, repl.blocks...)
			continue
		}
		out = append(out, block)
	}
	resp.Content = out
	slog.Debug("llm.textual_tool_call", "calls", totalCalls, "tools", strings.Join(toolNames, ","))
	return nil
}

// textualToolCallErrorResponse keeps usage metadata of a failed response but
// drops raw textual content so malformed markup cannot reach callers.
func textualToolCallErrorResponse(resp *Response, err error) (*Response, error) {
	if resp == nil {
		return nil, err
	}
	clean := *resp
	clean.Content = nil
	return &clean, err
}

// textualToolCallStreamGate suppresses streaming textual envelopes until the
// complete document can be classified.
type textualToolCallStreamGate struct {
	onDelta   DeltaHandler
	raw       strings.Builder
	input     []byte
	pendingWS []byte
	held      []byte
	holding   bool
	confirmed bool
	emitted   bool
	batch     []byte
	batching  bool
}

// newTextualToolCallStreamGate creates a streaming gate around onDelta.
func newTextualToolCallStreamGate(onDelta DeltaHandler) *textualToolCallStreamGate {
	return &textualToolCallStreamGate{onDelta: onDelta}
}

// Write accepts one incremental text chunk and emits only text guaranteed not
// to be part of a textual tool-call envelope.
func (g *textualToolCallStreamGate) Write(chunk string) error {
	if chunk == "" {
		return nil
	}
	g.raw.WriteString(chunk)
	g.input = append(g.input, chunk...)
	g.batching = true
	defer func() {
		g.batching = false
		g.flushBatch()
	}()
	for len(g.input) > 0 {
		if !utf8.FullRune(g.input) {
			break
		}
		r, size := utf8.DecodeRune(g.input)
		_ = r
		if size <= 0 {
			size = 1
		}
		rb := g.input[:size]
		next := make([]byte, size)
		copy(next, rb)
		remaining := append([]byte(nil), g.input[size:]...)
		g.input = remaining
		if err := g.processRune(next); err != nil {
			return err
		}
	}
	return nil
}

// Flush finalizes the stream: valid envelopes are dropped, malformed
// envelopes fail loud, and ordinary text is emitted.
func (g *textualToolCallStreamGate) Flush() error {
	defer func() {
		g.batching = false
		g.flushBatch()
	}()
	if len(g.input) > 0 {
		leftover := string(g.input)
		g.input = nil
		if g.holding {
			g.held = append(g.held, leftover...)
		} else {
			g.flushPendingWS()
			g.emitText(leftover)
			if strings.TrimSpace(leftover) != "" {
				g.emitted = true
			}
		}
	}
	if g.holding {
		_, _, detected, err := classifyTextualToolCallsFull(g.raw.String())
		if detected {
			if err != nil {
				return fmt.Errorf("llm: textual tool-call envelope: %w", err)
			}
			g.pendingWS = nil
			g.held = nil
			g.holding = false
			return nil
		}
		g.flushPendingWS()
		held := string(g.held)
		g.held = nil
		g.holding = false
		g.emitText(held)
		if strings.TrimSpace(held) != "" {
			g.emitted = true
		}
		return nil
	}
	g.flushPendingWS()
	return nil
}

func (g *textualToolCallStreamGate) emitText(text string) {
	if text == "" || g.onDelta == nil {
		return
	}
	if g.batching {
		g.batch = append(g.batch, text...)
		return
	}
	g.onDelta(Delta{Type: "text", Text: text})
}

func (g *textualToolCallStreamGate) flushBatch() {
	if len(g.batch) == 0 {
		return
	}
	text := string(g.batch)
	g.batch = g.batch[:0]
	if g.onDelta != nil {
		g.onDelta(Delta{Type: "text", Text: text})
	}
}

func (g *textualToolCallStreamGate) flushPendingWS() {
	if len(g.pendingWS) == 0 {
		return
	}
	text := string(g.pendingWS)
	g.pendingWS = g.pendingWS[:0]
	g.emitText(text)
}

func (g *textualToolCallStreamGate) processRune(rb []byte) error {
	if g.holding {
		if g.confirmed {
			g.held = append(g.held, rb...)
			return nil
		}
		candidate := append(append([]byte(nil), g.held...), rb...)
		status := rootMarkerPrefixStatus(candidate)
		if status == 0 {
			held := string(g.held)
			g.held = nil
			g.holding = false
			g.confirmed = false
			g.flushPendingWS()
			g.emitText(held)
			if strings.TrimSpace(held) != "" {
				g.emitted = true
			}
			return g.processRune(rb)
		}
		g.held = candidate
		if status == 2 {
			g.confirmed = true
		}
		return nil
	}
	if string(rb) == "<" {
		g.holding = true
		g.confirmed = false
		g.held = append(g.held[:0], rb...)
		if rootMarkerPrefixStatus(g.held) == 2 {
			g.confirmed = true
		}
		return nil
	}
	r, _ := utf8.DecodeRune(rb)
	if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
		if !g.emitted {
			g.pendingWS = append(g.pendingWS, rb...)
			return nil
		}
		g.emitText(string(rb))
		return nil
	}
	if len(g.pendingWS) > 0 {
		g.flushPendingWS()
	}
	g.emitText(string(rb))
	g.emitted = true
	return nil
}

// rootMarkerPrefixStatus classifies a held byte fragment: 0 impossible,
// 1 possible marker prefix, 2 confirmed marker prefix (hold until flush).
func rootMarkerPrefixStatus(b []byte) int {
	s := string(b)
	if s == "" || s[0] != '<' {
		return 0
	}
	for _, marker := range []string{"<tool_calls", "<tool_call", "<function_call", "<function_calls"} {
		if s == marker {
			return 1
		}
		if strings.HasPrefix(s, marker) {
			next := s[len(marker)]
			if next == '>' || next == ' ' || next == '\t' || next == '\r' || next == '\n' || next == '/' {
				return 2
			}
			continue
		}
		if strings.HasPrefix(marker, s) {
			return 1
		}
	}
	rest := s[1:]
	i := 0
	for i < len(rest) && (rest[i] == ' ' || rest[i] == '\t') {
		i++
	}
	bars := 0
	for i < len(rest) {
		if rest[i] == '|' {
			bars++
			i++
			continue
		}
		if strings.HasPrefix(rest[i:], "\uff5c") {
			bars++
			i += len("\uff5c")
			continue
		}
		if rest[i] == ' ' || rest[i] == '\t' {
			i++
			continue
		}
		break
	}
	_ = bars
	tail := rest[i:]
	if tail == "" {
		return 1
	}
	if len(tail) < len("DSML") {
		if strings.HasPrefix("DSML", tail) {
			return 1
		}
		return 0
	}
	if !strings.HasPrefix(tail, "DSML") {
		return 0
	}
	j := len("DSML")
	for j < len(tail) {
		if tail[j] == '|' {
			j++
			continue
		}
		if strings.HasPrefix(tail[j:], "\uff5c") {
			j += len("\uff5c")
			continue
		}
		if tail[j] == ' ' || tail[j] == '\t' {
			j++
			continue
		}
		break
	}
	if j >= len(tail) {
		return 1
	}
	if tail[j] == '>' || tail[j] == '/' || tail[j] == '\r' || tail[j] == '\n' {
		return 2
	}
	if (tail[j] >= 'a' && tail[j] <= 'z') || (tail[j] >= 'A' && tail[j] <= 'Z') || tail[j] == '_' {
		// A DSML tag requires whitespace between the marker and its name;
		// spaces were consumed above, so reaching a letter here is valid only
		// if at least one space followed DSML/bars.
		prefix := rest[:i]
		_ = prefix
		if hasWhitespaceAfterDSML(tail) {
			return 2
		}
		return 0
	}
	return 0
}

func hasWhitespaceAfterDSML(tail string) bool {
	// tail starts with DSML and optional bars/spaces; require whitespace after
	// the marker or its trailing bar run before a tag name starts.
	if !strings.HasPrefix(tail, "DSML") {
		return false
	}
	i := len("DSML")
	sawSpace := false
	for i < len(tail) {
		if tail[i] == '|' {
			i++
			continue
		}
		if strings.HasPrefix(tail[i:], "\uff5c") {
			i += len("\uff5c")
			continue
		}
		if tail[i] == ' ' || tail[i] == '\t' {
			sawSpace = true
			i++
			continue
		}
		break
	}
	return sawSpace && i < len(tail)
}

func classifyTextualToolCalls(text string) (prefix string, detected bool, err error) {
	prefix, _, detected, err = classifyTextualToolCallsFull(text)
	return prefix, detected, err
}

func classifyTextualToolCallsFull(text string) (prefix string, calls []rawTextualToolCall, detected bool, err error) {
	doc := strings.TrimPrefix(text, "\ufeff")
	fenced := false
	bestStart := -1
	lineStart := 0
	for pos := 0; pos <= len(doc); {
		lineEnd := len(doc)
		if idx := strings.IndexByte(doc[pos:], '\n'); idx >= 0 {
			lineEnd = pos + idx
		}
		line := doc[pos:lineEnd]
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
			if lineEnd == len(doc) {
				break
			}
			pos = lineEnd + 1
			lineStart = pos
			continue
		}
		if !fenced {
			for i := 0; i < len(line); {
				if line[i] != '<' {
					i++
					continue
				}
				idx := pos + i
				tag, perr := parseTextualTag(doc, idx)
				if perr == nil {
					if !tag.closing && isRootCandidateTag(tag) {
						bestStart = idx
					}
				} else if rootMarkerHeadAt(doc, idx) {
					bestStart = idx
				}
				i++
			}
		}
		if lineEnd == len(doc) {
			break
		}
		pos = lineEnd + 1
		lineStart = pos
	}
	_ = lineStart
	if bestStart < 0 {
		return "", nil, false, nil
	}
	anchored := bestStart == 0 || linePrefixWhitespaceOnly(doc, bestStart)
	rawCalls, end, perr := parseTextualEnvelopeAt(doc, bestStart)
	if perr != nil {
		if anchored {
			return "", nil, true, perr
		}
		return "", nil, false, nil
	}
	if end-bestStart > maxTextualToolCallBytes {
		verr := fmt.Errorf("envelope exceeds %d bytes at byte %d", maxTextualToolCallBytes, bestStart)
		if anchored {
			return "", nil, true, verr
		}
		return "", nil, false, nil
	}
	if strings.TrimSpace(doc[end:]) != "" {
		terr := fmt.Errorf("trailing text after envelope at byte %d", end)
		if anchored {
			return "", nil, true, terr
		}
		return "", nil, false, nil
	}
	return doc[:bestStart], rawCalls, true, nil
}

func linePrefixWhitespaceOnly(s string, at int) bool {
	start := strings.LastIndexByte(s[:at], '\n') + 1
	for i := start; i < at; i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' {
			return false
		}
	}
	return true
}

func isRootCandidateTag(tag parsedTextualTag) bool {
	if tag.closing {
		return false
	}
	if tag.dsml {
		return tag.name != "invoke" && tag.name != "parameter"
	}
	switch tag.name {
	case "tool_calls", "tool_call", "function_call", "function_calls":
		return true
	}
	return false
}

func rootMarkerHeadAt(doc string, at int) bool {
	sub := doc[at:]
	if len(sub) < 2 || sub[0] != '<' {
		return false
	}
	for _, marker := range []string{"<tool_calls", "<tool_call", "<function_call", "<function_calls"} {
		if strings.HasPrefix(marker, sub) || strings.HasPrefix(sub, marker) {
			return true
		}
	}
	i := 1
	for i < len(sub) && (sub[i] == ' ' || sub[i] == '\t') {
		i++
	}
	sawBar := false
	for i < len(sub) {
		if sub[i] == '|' {
			sawBar = true
			i++
			continue
		}
		if strings.HasPrefix(sub[i:], "\uff5c") {
			sawBar = true
			i += len("\uff5c")
			continue
		}
		if sub[i] == ' ' || sub[i] == '\t' {
			i++
			continue
		}
		break
	}
	rest := sub[i:]
	if strings.HasPrefix("DSML", rest) || strings.HasPrefix(rest, "DSML") {
		return true
	}
	_ = sawBar
	return false
}

func parseTextualEnvelopeAt(doc string, start int) ([]rawTextualToolCall, int, error) {
	tag, err := parseTextualTag(doc, start)
	if err != nil {
		return nil, 0, fmt.Errorf("unterminated envelope at byte %d: %w", start, err)
	}
	if tag.closing {
		return nil, 0, fmt.Errorf("unexpected closing tag at byte %d", start)
	}
	var kindDSML bool
	var rootName string
	if tag.dsml {
		kindDSML = true
		if tag.name != "calls" {
			return nil, 0, fmt.Errorf("unknown root tag %q at byte %d", tag.name, start)
		}
		rootName = "calls"
	} else {
		switch tag.name {
		case "tool_calls":
			rootName = "tool_calls"
		case "tool_call", "function_call", "function_calls":
			return nil, 0, fmt.Errorf("unknown root tag %q at byte %d", tag.name, start)
		default:
			return nil, 0, fmt.Errorf("unknown root tag %q at byte %d", tag.name, start)
		}
	}
	if tag.selfClosing {
		return nil, 0, fmt.Errorf("envelope contains no tool invoke at byte %d", start)
	}
	var calls []rawTextualToolCall
	pos := tag.end
	for {
		pos = skipTextualSpace(doc, pos)
		if pos >= len(doc) {
			return nil, 0, fmt.Errorf("unterminated envelope: missing closing tag at byte %d", start)
		}
		nextTag, terr := parseTextualTag(doc, pos)
		if terr != nil {
			return nil, 0, fmt.Errorf("unterminated envelope at byte %d: %w", start, terr)
		}
		if nextTag.closing {
			if nextTag.dsml != kindDSML || nextTag.name != rootName {
				return nil, 0, fmt.Errorf("mismatched closing tag %q at byte %d", nextTag.name, pos)
			}
			if len(calls) == 0 {
				return nil, 0, fmt.Errorf("envelope contains no tool invoke at byte %d", start)
			}
			return calls, nextTag.end, nil
		}
		invokeName := "invoke"
		if !kindDSML {
			invokeName = nextTag.name
			if invokeName != "tool_invoke" && invokeName != "invoke" {
				return nil, 0, fmt.Errorf("unknown tag %q inside envelope at byte %d", nextTag.name, pos)
			}
		} else if nextTag.name != "invoke" {
			return nil, 0, fmt.Errorf("unknown tag %q inside envelope at byte %d", nextTag.name, pos)
		}
		if len(calls) >= maxTextualToolCalls {
			return nil, 0, fmt.Errorf("too many tool calls (limit %d) at byte %d", maxTextualToolCalls, pos)
		}
		call, after, ierr := parseTextualInvoke(doc, nextTag, kindDSML, invokeName)
		if ierr != nil {
			return nil, 0, ierr
		}
		calls = append(calls, call)
		pos = after
	}
}

func parseTextualInvoke(doc string, tag parsedTextualTag, dsml bool, invokeName string) (rawTextualToolCall, int, error) {
	name, ok, err := textualAttr(tag.attrs, "name", !dsml)
	if err != nil {
		return rawTextualToolCall{}, 0, fmt.Errorf("malformed invoke attributes: %w", err)
	}
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return rawTextualToolCall{}, 0, fmt.Errorf("missing tool name in invoke at byte %d", tag.end)
	}
	if len(name) > maxTextualNameBytes {
		return rawTextualToolCall{}, 0, fmt.Errorf("tool name exceeds %d bytes at byte %d", maxTextualNameBytes, tag.end)
	}
	if tag.selfClosing {
		return rawTextualToolCall{Name: name, Params: map[string]string{}}, tag.end, nil
	}
	closeStart, closeEnd, ok := findClosingTextualTag(doc, tag.end, invokeName, dsml)
	if !ok {
		return rawTextualToolCall{}, 0, fmt.Errorf("unterminated invoke %q at byte %d", name, tag.end)
	}
	params, perr := parseTextualParameters(doc[tag.end:closeStart], dsml, tag.end)
	if perr != nil {
		return rawTextualToolCall{}, 0, fmt.Errorf("%s: %w", name, perr)
	}
	return rawTextualToolCall{Name: name, Params: params}, closeEnd, nil
}

func parseTextualParameters(inner string, dsml bool, base int) (map[string]string, error) {
	params := map[string]string{}
	pos := 0
	for {
		pos = skipTextualSpace(inner, pos)
		if pos >= len(inner) {
			return params, nil
		}
		if len(params) >= maxTextualToolCallParameters {
			return nil, fmt.Errorf("too many parameters (limit %d) at byte %d", maxTextualToolCallParameters, base+pos)
		}
		tag, err := parseTextualTag(inner, pos)
		if err != nil {
			return nil, fmt.Errorf("unterminated parameter at byte %d", base+pos)
		}
		if tag.closing || tag.dsml != dsml || tag.name != "parameter" {
			return nil, fmt.Errorf("unknown tag %q inside invoke at byte %d", tag.name, base+pos)
		}
		name, ok, aerr := textualAttr(tag.attrs, "name", !dsml)
		if aerr != nil {
			return nil, fmt.Errorf("malformed parameter attributes at byte %d: %w", base+pos, aerr)
		}
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("parameter is missing a name attribute at byte %d", base+pos)
		}
		if len(name) > maxTextualNameBytes {
			return nil, fmt.Errorf("parameter name exceeds %d bytes at byte %d", maxTextualNameBytes, base+pos)
		}
		if _, exists := params[name]; exists {
			return nil, fmt.Errorf("duplicate parameter %q at byte %d", name, base+pos)
		}
		if tag.selfClosing {
			params[name] = ""
			pos = tag.end
			continue
		}
		closeStart, closeEnd, ok := findClosingTextualTag(inner, tag.end, "parameter", dsml)
		if !ok {
			return nil, fmt.Errorf("unterminated parameter %q at byte %d", name, base+pos)
		}
		raw := inner[tag.end:closeStart]
		if !dsml {
			raw = decodeTextEntities(raw)
		}
		params[name] = raw
		pos = closeEnd
	}
}

func findClosingTextualTag(s string, from int, name string, dsml bool) (start, end int, ok bool) {
	idx := from
	for idx < len(s) {
		rel := strings.Index(s[idx:], "</")
		if rel < 0 {
			return 0, 0, false
		}
		pos := idx + rel
		tag, err := parseTextualTag(s, pos)
		if err == nil && tag.closing && tag.dsml == dsml && tag.name == name {
			return pos, tag.end, true
		}
		idx = pos + 2
	}
	return 0, 0, false
}

func skipTextualSpace(s string, pos int) int {
	for pos < len(s) {
		switch s[pos] {
		case ' ', '\t', '\r', '\n':
			pos++
		default:
			return pos
		}
	}
	return pos
}

func parseTextualTag(s string, at int) (parsedTextualTag, error) {
	if at < 0 || at >= len(s) || s[at] != '<' {
		return parsedTextualTag{}, fmt.Errorf("expected '<' at byte %d", at)
	}
	i := at + 1
	closing := false
	if i < len(s) && s[i] == '/' {
		closing = true
		i++
	}
	dsml := false
	name := ""
	if n, after, ok, partial := scanDSMLTagHeader(s, i); ok {
		dsml = true
		name = n
		i = after
	} else if partial {
		return parsedTextualTag{}, fmt.Errorf("unterminated DSML tag at byte %d", at)
	} else {
		nameStart := i
		for i < len(s) && isTagNameByte(s[i]) {
			i++
		}
		if i == nameStart {
			return parsedTextualTag{}, fmt.Errorf("missing tag name at byte %d", at)
		}
		name = s[nameStart:i]
		if len(name) > maxTextualNameBytes {
			return parsedTextualTag{}, fmt.Errorf("tag name exceeds %d bytes at byte %d", maxTextualNameBytes, at)
		}
	}
	if len(name) > maxTextualNameBytes {
		return parsedTextualTag{}, fmt.Errorf("tag name exceeds %d bytes at byte %d", maxTextualNameBytes, at)
	}
	var quote byte
	gt := -1
	for j := i; j < len(s) && j-at <= maxTextualTagBytes; j++ {
		c := s[j]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '<' {
			return parsedTextualTag{}, fmt.Errorf("malformed tag at byte %d", at)
		}
		if c == '>' {
			gt = j
			break
		}
	}
	if gt < 0 {
		return parsedTextualTag{}, fmt.Errorf("unterminated tag at byte %d", at)
	}
	if len(s)-at > maxTextualTagBytes && gt-at > maxTextualTagBytes {
		return parsedTextualTag{}, fmt.Errorf("tag exceeds %d bytes at byte %d", maxTextualTagBytes, at)
	}
	attrs := s[i:gt]
	selfClosing := false
	trimmed := strings.TrimRight(attrs, " \t\r\n")
	if strings.HasSuffix(trimmed, "/") {
		selfClosing = true
		attrs = strings.TrimSuffix(trimmed, "/")
	}
	return parsedTextualTag{
		closing:     closing,
		selfClosing: selfClosing,
		dsml:        dsml,
		name:        name,
		attrs:       strings.TrimSpace(attrs),
		end:         gt + 1,
	}, nil
}

func scanDSMLTagHeader(s string, pos int) (name string, after int, ok bool, partial bool) {
	i := pos
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	for i < len(s) {
		if s[i] == '|' {
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "\uff5c") {
			i += len("\uff5c")
			continue
		}
		if s[i] == ' ' || s[i] == '\t' {
			i++
			continue
		}
		break
	}
	rest := s[i:]
	if rest == "" {
		return "", 0, false, true
	}
	if len(rest) < len("DSML") {
		if strings.HasPrefix("DSML", rest) {
			return "", 0, false, true
		}
		return "", 0, false, false
	}
	if !strings.HasPrefix(rest, "DSML") {
		return "", 0, false, false
	}
	i += len("DSML")
	sawSpace := false
	for i < len(s) {
		if s[i] == '|' {
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "\uff5c") {
			i += len("\uff5c")
			continue
		}
		if s[i] == ' ' || s[i] == '\t' {
			sawSpace = true
			i++
			continue
		}
		break
	}
	if i >= len(s) {
		return "", 0, false, true
	}
	if !sawSpace {
		return "", 0, false, false
	}
	nameStart := i
	for i < len(s) && isTagNameByte(s[i]) {
		i++
	}
	if i == nameStart {
		return "", 0, false, true
	}
	return s[nameStart:i], i, true, false
}

func isTagNameByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') || c == '_' || c == ':' || c == '-'
}

func textualAttr(attrs, want string, decode bool) (string, bool, error) {
	i := 0
	found := false
	value := ""
	for {
		i = skipAttrSpace(attrs, i)
		if i >= len(attrs) {
			return value, found, nil
		}
		start := i
		for i < len(attrs) && attrs[i] != '=' && attrs[i] != ' ' && attrs[i] != '\t' && attrs[i] != '\r' && attrs[i] != '\n' {
			i++
		}
		key := attrs[start:i]
		if key == "" {
			return value, found, fmt.Errorf("malformed attribute at byte %d", start)
		}
		i = skipAttrSpace(attrs, i)
		if i >= len(attrs) || attrs[i] != '=' {
			return value, found, fmt.Errorf("attribute %q is missing a value", key)
		}
		i++
		i = skipAttrSpace(attrs, i)
		if i >= len(attrs) || (attrs[i] != '"' && attrs[i] != '\'') {
			return value, found, fmt.Errorf("attribute %q value is not quoted", key)
		}
		quote := attrs[i]
		i++
		valStart := i
		for i < len(attrs) && attrs[i] != quote {
			i++
		}
		if i >= len(attrs) {
			return value, found, fmt.Errorf("unterminated attribute %q", key)
		}
		val := attrs[valStart:i]
		i++
		if key == want {
			if decode {
				val = decodeTextEntities(val)
			}
			value = val
			found = true
		}
	}
}

func skipAttrSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
		i++
	}
	return i
}

func decodeTextEntities(s string) string {
	r := strings.NewReplacer(
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", "\"",
		"&apos;", "'",
		"&amp;", "&",
	)
	return r.Replace(s)
}

// EOF: "textual_tool_calls.go"
