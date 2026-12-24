// File: "attachments.go"

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/azorg/we/internal/llm"
)

func isAtBoundary(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("([{<`", r)
}

func resolveAtPath(raw, workDir string) string {
	if raw == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home
		}
	}
	if strings.HasPrefix(raw, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(raw, "~/")))
		}
	}
	p := filepath.FromSlash(raw)
	if filepath.IsAbs(p) {
		return p
	}
	if workDir == "" {
		workDir = "."
	}
	return filepath.Join(workDir, p)
}

// expandAtMentions replaces @path mentions on token boundaries with file
// contents (bounded) or image attachments, supports quoted @"path with
// spaces" and ~/ paths, multiple mentions, and returns a clear error for
// missing paths. Image files become llm image content blocks (bounded by
// llm.MaxImageBytes); text files are inlined into the prompt.
func expandAtMentions(prompt, workDir string) (string, []llm.ContentBlock, error) {
	if !strings.Contains(prompt, "@") {
		return prompt, nil, nil
	}
	runes := []rune(prompt)
	var out strings.Builder
	var attachments []llm.ContentBlock
	for i := 0; i < len(runes); {
		if runes[i] != '@' || (i > 0 && !isAtBoundary(runes[i-1])) {
			out.WriteRune(runes[i])
			i++
			continue
		}
		start := i
		j := i + 1
		var raw string
		if j < len(runes) && runes[j] == '"' {
			j++
			qs := j
			for j < len(runes) && runes[j] != '"' {
				j++
			}
			if j >= len(runes) || runes[j] != '"' {
				return "", nil, fmt.Errorf("unterminated quoted @path")
			}
			raw = string(runes[qs:j])
			j++
		} else {
			ps := j
			for j < len(runes) && !unicode.IsSpace(runes[j]) {
				j++
			}
			raw = string(runes[ps:j])
		}
		if raw == "" {
			out.WriteRune(runes[i])
			i++
			continue
		}
		path := resolveAtPath(raw, workDir)
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				return "", nil, fmt.Errorf("@%s: file not found", raw)
			}
			return "", nil, fmt.Errorf("@%s: %w", raw, err)
		}
		if info.IsDir() {
			// Directories stay literal on submit; completion appends a slash.
			out.WriteString(string(runes[start:j]))
			i = j
			continue
		}
		if !info.Mode().IsRegular() {
			return "", nil, fmt.Errorf("@%s: not a regular file", raw)
		}
		if mediaType, ok := llm.ImageMediaType(path); ok {
			if info.Size() > llm.MaxImageBytes {
				return "", nil, fmt.Errorf("@%s: image exceeds %d bytes", raw, llm.MaxImageBytes)
			}
			// #nosec G304 -- explicit @path attachment from the user prompt
			data, err := os.ReadFile(path)
			if err != nil {
				return "", nil, fmt.Errorf("@%s: %w", raw, err)
			}
			if len(data) > llm.MaxImageBytes {
				return "", nil, fmt.Errorf("@%s: image exceeds %d bytes", raw, llm.MaxImageBytes)
			}
			attachments = append(attachments, llm.ImageBlock(mediaType, data))
			// Keep the mention as a visible filename label alongside the image.
			out.WriteString(string(runes[start:j]))
			i = j
			continue
		}
		// #nosec G304 -- explicit @path attachment from the user prompt
		data, err := os.ReadFile(path)
		if err != nil {
			return "", nil, fmt.Errorf("@%s: %w", raw, err)
		}
		content := string(data)
		if len(content) > maxAtFileBytes {
			content = content[:maxAtFileBytes] + "\n...[truncated]"
		}
		out.WriteString("\n\n--- file: ")
		out.WriteString(raw)
		out.WriteString(" ---\n")
		out.WriteString(content)
		out.WriteString("\n--- end file: ")
		out.WriteString(raw)
		out.WriteString(" ---\n\n")
		i = j
	}
	return strings.TrimSpace(out.String()), attachments, nil
}

// EOF: "attachments.go"
