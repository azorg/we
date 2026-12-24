// File: "run_input.go"

package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/internal/llm"
)

func readPromptStdin(streams IO) string {
	if streams.Stdin == nil {
		return ""
	}
	if f, ok := streams.Stdin.(*os.File); ok {
		if info, err := f.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			return ""
		}
	}
	data, err := io.ReadAll(io.LimitReader(streams.Stdin, DefaultStdinReadLimit))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// expandAtInput replaces @path tokens that point to existing regular text
// files with their contents (bounded), attaches existing image files as
// image content blocks (bounded by llm.MaxImageBytes), and preserves other
// prompt text.
func expandAtInput(prompt, workDir string) (string, []llm.ContentBlock, error) {
	if !strings.Contains(prompt, "@") {
		return prompt, nil, nil
	}
	var out strings.Builder
	var attachments []llm.ContentBlock
	i := 0
	for i < len(prompt) {
		r, size := utf8.DecodeRuneInString(prompt[i:])
		if unicode.IsSpace(r) {
			out.WriteString(prompt[i : i+size])
			i += size
			continue
		}
		start := i
		for i < len(prompt) {
			r, size := utf8.DecodeRuneInString(prompt[i:])
			if unicode.IsSpace(r) {
				break
			}
			i += size
		}
		token := prompt[start:i]
		if strings.HasPrefix(token, "@") && len(token) > 1 {
			rel := strings.TrimPrefix(token, "@")
			path := rel
			if !filepath.IsAbs(path) {
				path = filepath.Join(workDir, path)
			}
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				if mediaType, ok := llm.ImageMediaType(path); ok {
					if info.Size() > llm.MaxImageBytes {
						return "", nil, fmt.Errorf("@%s: image exceeds %d bytes", rel, llm.MaxImageBytes)
					}
					// #nosec G304 -- @file/stdin attachment path from an explicit user prompt
					data, err := os.ReadFile(path)
					if err != nil {
						return "", nil, fmt.Errorf("read %s: %w", rel, err)
					}
					if len(data) > llm.MaxImageBytes {
						return "", nil, fmt.Errorf("@%s: image exceeds %d bytes", rel, llm.MaxImageBytes)
					}
					attachments = append(attachments, llm.ImageBlock(mediaType, data))
					out.WriteString(token)
					continue
				}
				// #nosec G304 -- @file/stdin attachment path from an explicit user prompt
				data, err := os.ReadFile(path)
				if err != nil {
					return "", nil, fmt.Errorf("read %s: %w", rel, err)
				}
				content := string(data)
				if len(content) > DefaultInputFileLimit {
					content = content[:DefaultInputFileLimit] + "\n...[truncated]"
				}
				out.WriteString("\n\n--- file: ")
				out.WriteString(rel)
				out.WriteString(" ---\n")
				out.WriteString(content)
				out.WriteString("\n--- end file: ")
				out.WriteString(rel)
				out.WriteString(" ---\n\n")
				continue
			}
		}
		out.WriteString(token)
	}
	return strings.TrimSpace(out.String()), attachments, nil
}

// EOF: "run_input.go"
