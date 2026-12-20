// File: "attachments.go"

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const maxAtFileBytes = 256 * 1024

func isAtBoundary(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("([{<`", r)
}

func isImageAttachment(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	}
	return false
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
// contents (bounded), supports quoted @"path with spaces" and ~/ paths,
// multiple mentions, and returns a clear error for missing paths. Image
// files currently return an explicit error because multimodal content blocks
// are not part of the LLM contract yet.
func expandAtMentions(prompt, workDir string) (string, error) {
	if !strings.Contains(prompt, "@") {
		return prompt, nil
	}
	runes := []rune(prompt)
	var out strings.Builder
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
				return "", fmt.Errorf("unterminated quoted @path")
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
				return "", fmt.Errorf("@%s: file not found", raw)
			}
			return "", fmt.Errorf("@%s: %w", raw, err)
		}
		if info.IsDir() {
			// Directories stay literal on submit; completion appends a slash.
			out.WriteString(string(runes[start:j]))
			i = j
			continue
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("@%s: not a regular file", raw)
		}
		if isImageAttachment(path) {
			return "", fmt.Errorf("@%s: image attachments require multimodal content blocks (not supported by the current LLM client)", raw)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("@%s: %w", raw, err)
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
	return strings.TrimSpace(out.String()), nil
}

// EOF: "attachments.go"
