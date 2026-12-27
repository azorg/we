// File: "html.go"

package session

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/azorg/we/internal/llm"
)

// ExportHTML writes a self-contained HTML transcript of sess. All visible
// content is HTML-escaped (no scripts or remote assets) so it can be opened
// offline; a hidden canonical JSON payload enables stable HTML import back
// into a session while image base64 data stays omitted (REQ-LLM-013).
func ExportHTML(sess *Session, w io.Writer) error {
	if sess == nil {
		return fmt.Errorf("session: nil session")
	}
	payload, err := marshalHTMLPayload(sess)
	if err != nil {
		return err
	}
	title := sess.Header.Name
	if strings.TrimSpace(title) == "" {
		title = sess.Header.ID
	}
	if strings.TrimSpace(title) == "" {
		title = "we session"
	}
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>we session: " + html.EscapeString(title) + "</title>\n")
	b.WriteString("<style>body{background:#111;color:#ddd;font-family:ui-monospace,monospace;max-width:1000px;margin:2rem auto;padding:0 1rem;line-height:1.45}")
	b.WriteString(".meta{color:#888;border-bottom:1px solid #333;padding-bottom:1rem;margin-bottom:1rem}")
	b.WriteString(".msg{margin:1rem 0;padding:0.75rem 1rem;border-radius:6px;white-space:pre-wrap;word-break:break-word}")
	b.WriteString(".user{background:#1d2b3a;border-left:3px solid #4aa3ff}.assistant{background:#1e2a22;border-left:3px solid #5ac47a}")
	b.WriteString(".tool{background:#2b2418;border-left:3px solid #d6a445;color:#ccc}.role{font-size:0.75rem;color:#888;margin-bottom:0.35rem;text-transform:uppercase}")
	b.WriteString("pre{margin:0;white-space:pre-wrap;word-break:break-word}</style>\n</head>\n<body>\n")
	b.WriteString("<h1>we session</h1>\n<div class=\"meta\">")
	writeMeta := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			b.WriteString("<div>" + html.EscapeString(k) + ": " + html.EscapeString(v) + "</div>\n")
		}
	}
	writeMeta("id", sess.Header.ID)
	writeMeta("name", sess.Header.Name)
	writeMeta("cwd", sess.Header.Cwd)
	writeMeta("model", sess.Header.Model)
	writeMeta("created", sess.Header.Created)
	writeMeta("updated", sess.Header.Updated)
	if raw, ok := sess.RunOutcome(); ok {
		var oc struct {
			Reason       string `json:"reason"`
			Error        string `json:"error"`
			Steps        int    `json:"steps"`
			ToolCalls    int    `json:"tool-calls"`
			ToolCallsOld int    `json:"tool_calls"`
			Retries      int    `json:"retries"`
		}
		if err := json.Unmarshal(raw, &oc); err == nil && strings.TrimSpace(oc.Reason) != "" {
			line := fmt.Sprintf("%s (steps=%d, tool_calls=%d, retries=%d)", oc.Reason, oc.Steps, max(oc.ToolCalls, oc.ToolCallsOld), oc.Retries)
			if strings.TrimSpace(oc.Error) != "" {
				line += ": " + oc.Error
			}
			writeMeta("outcome", line)
		}
	}
	b.WriteString("</div>\n")
	for _, msg := range sess.Messages {
		var class string
		switch msg.Role {
		case "user":
			class = "user"
		case "assistant":
			class = "assistant"
		default:
			class = "tool"
		}
		b.WriteString("<div class=\"msg " + class + "\"><div class=\"role\">" + html.EscapeString(msg.Role) + "</div><pre>")
		b.WriteString(html.EscapeString(messageText(msg)))
		b.WriteString("</pre></div>\n")
	}
	b.WriteString("<pre id=\"" + htmlPayloadID + "\" hidden>")
	b.Write(payload)
	b.WriteString("</pre>\n")
	b.WriteString("</body>\n</html>\n")
	_, err = io.WriteString(w, b.String())
	return err
}

func messageText(msg llm.Message) string {
	switch content := msg.Content.(type) {
	case string:
		return content
	case []llm.ContentBlock:
		var parts []string
		for _, block := range content {
			switch block.Type {
			case "text":
				if block.Text != "" {
					parts = append(parts, block.Text)
				}
			case "thinking":
				if block.Thinking != "" {
					parts = append(parts, "[thinking]\n"+block.Thinking)
				}
			case "tool_use":
				parts = append(parts, fmt.Sprintf("[tool_use %s] %s", block.Name, string(block.Input)))
			case "tool_result":
				parts = append(parts, fmt.Sprintf("[tool_result%s]\n%s", map[bool]string{true: " error", false: ""}[block.IsError], block.Content))
			case "image":
				parts = append(parts, fmt.Sprintf("[image %s]", block.MediaType))
			default:
				if data, err := json.Marshal(block); err == nil {
					parts = append(parts, string(data))
				}
			}
		}
		return strings.Join(parts, "\n\n")
	case nil:
		return ""
	default:
		data, err := json.Marshal(content)
		if err != nil {
			return fmt.Sprint(content)
		}
		return string(data)
	}
}

// EOF: "html.go"
