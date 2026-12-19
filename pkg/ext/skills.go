// File: "skills.go"

package ext

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill is a loaded SKILL.md resource.
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Content     string `json:"content"`
	Path        string `json:"path"`
}

// Prompt is a loaded markdown prompt template (/name).
type Prompt struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Path    string `json:"path"`
}

// ParseFrontmatter splits optional YAML-like frontmatter (--- ... ---) from
// markdown content and returns simple key:value fields.
func ParseFrontmatter(text string) (map[string]string, string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	fields := map[string]string{}
	if !strings.HasPrefix(text, "---\n") {
		return fields, text, nil
	}
	rest := text[4:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return fields, text, nil
	}
	head := rest[:idx]
	body := rest[idx+4:]
	body = strings.TrimPrefix(body, "\n")
	for _, line := range strings.Split(head, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return fields, body, nil
}

// LoadSkills discovers SKILL.md files under roots/<name>/SKILL.md and
// root/<name>.md? (skills are directories with SKILL.md). Sorted by name.
func LoadSkills(roots ...string) []Skill {
	var out []Skill
	seen := map[string]bool{}
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			var path string
			if e.IsDir() {
				path = filepath.Join(root, e.Name(), "SKILL.md")
			} else if strings.HasSuffix(e.Name(), ".md") {
				path = filepath.Join(root, e.Name())
			} else {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil || seen[path] {
				continue
			}
			seen[path] = true
			fields, body, _ := ParseFrontmatter(string(data))
			name := strings.TrimSpace(fields["name"])
			if name == "" {
				name = strings.TrimSuffix(e.Name(), ".md")
			}
			content := strings.TrimSpace(body)
			if content == "" {
				continue
			}
			out = append(out, Skill{Name: name, Description: strings.TrimSpace(fields["description"]), Content: content, Path: path})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// LoadPrompts discovers markdown prompt templates under roots/*.md.
func LoadPrompts(roots ...string) []Prompt {
	var out []Prompt
	seen := map[string]bool{}
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			path := filepath.Join(root, e.Name())
			if seen[path] {
				continue
			}
			seen[path] = true
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			fields, body, _ := ParseFrontmatter(string(data))
			name := strings.TrimSpace(fields["name"])
			if name == "" {
				name = strings.TrimSuffix(e.Name(), ".md")
			}
			content := strings.TrimSpace(body)
			if content == "" {
				continue
			}
			out = append(out, Prompt{Name: name, Content: content, Path: path})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ExpandPrompt substitutes $ARGUMENTS and $1..$N placeholders.
func ExpandPrompt(content, args string) string {
	fields := strings.Fields(args)
	out := strings.ReplaceAll(content, "$ARGUMENTS", args)
	for i, f := range fields {
		out = strings.ReplaceAll(out, "$"+itoa(i+1), f)
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// EOF: "skills.go"
