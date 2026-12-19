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
	data, err := io.ReadAll(io.LimitReader(streams.Stdin, 4<<20))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// expandAtFiles replaces @path tokens that point to existing regular files
// with the file contents (bounded) while preserving other prompt text.
func expandAtFiles(prompt, workDir string) (string, error) {
	if !strings.Contains(prompt, "@") {
		return prompt, nil
	}
	var out strings.Builder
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
				data, err := os.ReadFile(path)
				if err != nil {
					return "", fmt.Errorf("read %s: %w", rel, err)
				}
				content := string(data)
				if len(content) > 256*1024 {
					content = content[:256*1024] + "\n...[truncated]"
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
	return strings.TrimSpace(out.String()), nil
}

// EOF: "run_input.go"
