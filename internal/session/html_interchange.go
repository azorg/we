// File: "html_interchange.go"

package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"

	"github.com/azorg/we/internal/llm"
)

// HTML interchange payload constants.
const (
	// htmlPayloadFormat identifies the embedded machine-readable payload.
	htmlPayloadFormat = "we-session"

	// htmlPayloadVersion is the current HTML payload schema version.
	htmlPayloadVersion = 1

	// htmlPayloadID is the DOM id of the hidden payload element.
	htmlPayloadID = "we-session-data"

	// htmlImportMaxBytes bounds an imported HTML session file.
	htmlImportMaxBytes = 64 << 20
)

var (
	// htmlPayloadOpenRE matches the hidden payload opening tag.
	htmlPayloadOpenRE = regexp.MustCompile(`(?is)<pre\b[^>]*\bid\s*=\s*["']` + htmlPayloadID + `["'][^>]*>`)

	// htmlPayloadCloseRE matches the closing pre tag.
	htmlPayloadCloseRE = regexp.MustCompile(`(?is)</pre\s*>`)
)

// htmlPayloadEncode is the canonical HTML payload written by ExportHTML.
type htmlPayloadEncode struct {
	// Format is always htmlPayloadFormat.
	Format string `json:"format"`

	// Version is the payload schema version.
	Version int `json:"version"`

	// Header is the session header.
	Header Header `json:"header"`

	// Messages is the conversation transcript.
	Messages []llm.Message `json:"messages"`

	// Custom holds session custom entries.
	Custom []CustomEntry `json:"custom,omitempty"`

	// ImagesOmitted reports that image payloads were not embedded.
	ImagesOmitted bool `json:"images-omitted,omitempty"`
}

// htmlPayloadDecode is the strict decoding shape of the HTML payload.
type htmlPayloadDecode struct {
	// Format is always htmlPayloadFormat.
	Format string `json:"format"`

	// Version is the payload schema version.
	Version int `json:"version"`

	// Header is the session header.
	Header Header `json:"header"`

	// Messages holds raw message records for strict per-message decoding.
	Messages []json.RawMessage `json:"messages"`

	// Custom holds session custom entries.
	Custom []CustomEntry `json:"custom,omitempty"`

	// ImagesOmitted reports that image payloads were not embedded.
	ImagesOmitted bool `json:"images-omitted,omitempty"`
}

// htmlPayloadMessage is the strict decoding shape of one message.
type htmlPayloadMessage struct {
	// Role is the message role.
	Role string `json:"role"`

	// Content is a string, block array, or other JSON value.
	Content json.RawMessage `json:"content"`
}

// marshalHTMLPayload builds the hidden canonical JSON payload for sess.
// Image base64 payloads are omitted per REQ-LLM-013 and reported through
// images-omitted so import can fail closed instead of losing data silently.
func marshalHTMLPayload(sess *Session) ([]byte, error) {
	header := sess.Header
	if header.Type == "" {
		header.Type = "header"
	}
	if header.Version == 0 {
		header.Version = sessionVersion
	}
	messages := make([]llm.Message, len(sess.Messages))
	imagesOmitted := false
	for i, msg := range sess.Messages {
		copied := msg
		if blocks, ok := msg.Content.([]llm.ContentBlock); ok {
			cloned := make([]llm.ContentBlock, len(blocks))
			copy(cloned, blocks)
			for j := range cloned {
				if cloned[j].Type == "image" && cloned[j].Data != "" {
					cloned[j].Data = ""
					imagesOmitted = true
				}
			}
			copied.Content = cloned
		}
		messages[i] = copied
	}
	custom := make([]CustomEntry, len(sess.Custom))
	for i, entry := range sess.Custom {
		entry.Type = "custom"
		custom[i] = entry
	}
	payload := htmlPayloadEncode{
		Format:        htmlPayloadFormat,
		Version:       htmlPayloadVersion,
		Header:        header,
		Messages:      messages,
		Custom:        custom,
		ImagesOmitted: imagesOmitted,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("session: encode HTML payload: %w", err)
	}
	return data, nil
}

// ParseHTML extracts and strictly validates the embedded session payload from
// a self-contained HTML session export. It never interprets or executes the
// visible HTML markup.
func ParseHTML(data []byte) (*Session, error) {
	return parseHTMLWithLimit(data, htmlImportMaxBytes)
}

// parseHTMLWithLimit implements ParseHTML with an explicit byte limit.
func parseHTMLWithLimit(data []byte, maxBytes int) (*Session, error) {
	if len(data) == 0 {
		return nil, errors.New("session: empty HTML file")
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("session: HTML file exceeds %d bytes", maxBytes)
	}
	doc := string(data)
	opens := htmlPayloadOpenRE.FindAllStringIndex(doc, 2)
	if len(opens) == 0 {
		return nil, errors.New("session: HTML session payload not found")
	}
	if len(opens) > 1 {
		return nil, errors.New("session: multiple HTML session payloads")
	}
	body := doc[opens[0][1]:]
	closeLoc := htmlPayloadCloseRE.FindStringIndex(body)
	if closeLoc == nil {
		return nil, errors.New("session: HTML session payload is not closed")
	}
	raw := strings.TrimSpace(html.UnescapeString(body[:closeLoc[0]]))
	if raw == "" {
		return nil, errors.New("session: empty HTML session payload")
	}
	return parseHTMLPayload([]byte(raw))
}

// normalizeHTMLPayloadKeys accepts the legacy images_omitted key and maps it
// to the canonical images-omitted name before strict payload decoding.
func normalizeHTMLPayloadKeys(data []byte) ([]byte, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return data, nil
	}
	if v, ok := raw["images_omitted"]; ok {
		if _, exists := raw["images-omitted"]; !exists {
			raw["images-omitted"] = v
		}
		delete(raw, "images_omitted")
		return json.Marshal(raw)
	}
	return data, nil
}

// parseHTMLPayload decodes and validates one canonical payload document.
func parseHTMLPayload(data []byte) (*Session, error) {
	normalized, err := normalizeHTMLPayloadKeys(data)
	if err != nil {
		return nil, fmt.Errorf("session: decode HTML payload: %w", err)
	}
	var payload htmlPayloadDecode
	dec := json.NewDecoder(bytes.NewReader(normalized))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&payload); err != nil {
		return nil, fmt.Errorf("session: decode HTML payload: %w", err)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return nil, fmt.Errorf("session: decode HTML payload: %w", err)
	}
	if payload.Format != htmlPayloadFormat {
		return nil, fmt.Errorf("session: HTML payload format %q is not %q", payload.Format, htmlPayloadFormat)
	}
	if payload.Version != htmlPayloadVersion {
		return nil, fmt.Errorf("session: unsupported HTML payload version %d", payload.Version)
	}
	if payload.ImagesOmitted {
		return nil, errors.New("session: HTML export omits image data; use JSONL export/import for full fidelity")
	}
	header := payload.Header
	if header.Type == "" {
		header.Type = "header"
	}
	if header.Version == 0 {
		header.Version = sessionVersion
	}
	if header.Type != "header" {
		return nil, errors.New("session: invalid HTML payload header")
	}
	if header.Version != sessionVersion {
		return nil, fmt.Errorf("session: unsupported HTML header version %d", header.Version)
	}
	sess := &Session{Header: header}
	for i, rawMessage := range payload.Messages {
		msg, err := decodeHTMLPayloadMessage(rawMessage)
		if err != nil {
			return nil, fmt.Errorf("session: decode HTML message %d: %w", i+1, err)
		}
		sess.Messages = append(sess.Messages, msg)
	}
	for _, entry := range payload.Custom {
		if strings.TrimSpace(entry.CustomType) == "" {
			return nil, errors.New("session: HTML custom entry missing custom-type")
		}
		entry.Type = "custom"
		sess.Custom = append(sess.Custom, entry)
	}
	return sess, nil
}

// decodeHTMLPayloadMessage validates one message and restores typed content.
func decodeHTMLPayloadMessage(raw json.RawMessage) (llm.Message, error) {
	var inbound htmlPayloadMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&inbound); err != nil {
		return llm.Message{}, err
	}
	if err := ensureJSONEOF(dec); err != nil {
		return llm.Message{}, err
	}
	if strings.TrimSpace(inbound.Role) == "" {
		return llm.Message{}, errors.New("missing role")
	}
	msg := llm.Message{Role: inbound.Role}
	content := bytes.TrimSpace(inbound.Content)
	if len(content) == 0 {
		return msg, nil
	}
	switch content[0] {
	case '"':
		var text string
		if err := json.Unmarshal(content, &text); err != nil {
			return llm.Message{}, fmt.Errorf("content: %w", err)
		}
		msg.Content = text
	case '[':
		var rawBlocks []json.RawMessage
		if err := json.Unmarshal(content, &rawBlocks); err != nil {
			return llm.Message{}, fmt.Errorf("content: %w", err)
		}
		blocks := make([]llm.ContentBlock, 0, len(rawBlocks))
		for i, rawBlock := range rawBlocks {
			block, err := decodeHTMLPayloadBlock(rawBlock)
			if err != nil {
				return llm.Message{}, fmt.Errorf("block %d: %w", i+1, err)
			}
			blocks = append(blocks, block)
		}
		msg.Content = blocks
	case 'n':
		if string(content) != "null" {
			return llm.Message{}, errors.New("content: invalid value")
		}
		msg.Content = nil
	default:
		var fallback any
		if err := json.Unmarshal(content, &fallback); err != nil {
			return llm.Message{}, fmt.Errorf("content: %w", err)
		}
		msg.Content = fallback
	}
	return msg, nil
}

// decodeHTMLPayloadBlock decodes one content block with strict field checks.
func decodeHTMLPayloadBlock(raw json.RawMessage) (llm.ContentBlock, error) {
	var block llm.ContentBlock
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&block); err != nil {
		return llm.ContentBlock{}, err
	}
	if err := ensureJSONEOF(dec); err != nil {
		return llm.ContentBlock{}, err
	}
	if strings.TrimSpace(block.Type) == "" {
		return llm.ContentBlock{}, errors.New("missing type")
	}
	if block.Type == "image" && strings.TrimSpace(block.Data) == "" {
		return llm.ContentBlock{}, errors.New("image block has no data; HTML export does not carry image data (use JSONL)")
	}
	return block, nil
}

// ensureJSONEOF rejects trailing tokens after a decoded JSON value.
func ensureJSONEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("trailing JSON data")
		}
		return err
	}
	return nil
}

// EOF: "html_interchange.go"
