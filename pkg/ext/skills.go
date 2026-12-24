// File: "skills.go"

package ext

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Skill is a loaded SKILL.md resource.
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Content     string `json:"content"`
	Path        string `json:"path"`

	// DisableModelInvocation excludes the skill from the model prompt catalog.
	DisableModelInvocation bool `json:"disable-model-invocation,omitempty"`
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

// skillDisableModelInvocation parses the disable-model-invocation frontmatter flag.
func skillDisableModelInvocation(fields map[string]string) bool {
	v := strings.TrimSpace(fields["disable-model-invocation"])
	if v == "" {
		return false
	}
	b, err := strconv.ParseBool(v)
	return err == nil && b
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
			// #nosec G304 -- skill files under validated skill/extension roots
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
			out = append(out, Skill{Name: name, Description: strings.TrimSpace(fields["description"]), Content: content, Path: path, DisableModelInvocation: skillDisableModelInvocation(fields)})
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
			// #nosec G304 -- skill files under validated skill/extension roots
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

// loadSkillFromFile parses one SKILL.md or markdown skill file.
func loadSkillFromFile(path string) (Skill, bool) {
	// #nosec G304 -- skill files under validated skill/extension roots
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, false
	}
	fields, body, _ := ParseFrontmatter(string(data))
	name := strings.TrimSpace(fields["name"])
	if name == "" {
		base := filepath.Base(path)
		if strings.EqualFold(base, "SKILL.md") {
			name = filepath.Base(filepath.Dir(path))
		} else {
			name = strings.TrimSuffix(base, ".md")
		}
	}
	content := strings.TrimSpace(body)
	if content == "" {
		return Skill{}, false
	}
	return Skill{Name: name, Description: strings.TrimSpace(fields["description"]), Content: content, Path: path, DisableModelInvocation: skillDisableModelInvocation(fields)}, true
}

// LoadSkillPaths loads explicit skill files or directories (--skill).
// A path may be a markdown skill file, a directory containing SKILL.md, or a
// directory of skill subdirectories/markdown files.
func LoadSkillPaths(paths ...string) []Skill {
	var out []Skill
	seenPath := map[string]bool{}
	add := func(s Skill) {
		if seenPath[s.Path] {
			return
		}
		seenPath[s.Path] = true
		out = append(out, s)
	}
	for _, root := range paths {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		info, err := os.Stat(root)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if s, ok := loadSkillFromFile(root); ok {
				add(s)
			}
			continue
		}
		if s, ok := loadSkillFromFile(filepath.Join(root, "SKILL.md")); ok {
			add(s)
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
			if s, ok := loadSkillFromFile(path); ok {
				add(s)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// loadPromptFromFile parses one markdown prompt template file.
func loadPromptFromFile(path string) (Prompt, bool) {
	// #nosec G304 -- skill files under validated skill/extension roots
	data, err := os.ReadFile(path)
	if err != nil {
		return Prompt{}, false
	}
	fields, body, _ := ParseFrontmatter(string(data))
	name := strings.TrimSpace(fields["name"])
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), ".md")
	}
	content := strings.TrimSpace(body)
	if content == "" {
		return Prompt{}, false
	}
	return Prompt{Name: name, Content: content, Path: path}, true
}

// LoadPromptPaths loads explicit prompt template files or directories
// (--prompt-template). Directories contribute their direct markdown files.
func LoadPromptPaths(paths ...string) []Prompt {
	var out []Prompt
	seenPath := map[string]bool{}
	add := func(p Prompt) {
		if seenPath[p.Path] {
			return
		}
		seenPath[p.Path] = true
		out = append(out, p)
	}
	for _, root := range paths {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		info, err := os.Stat(root)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if p, ok := loadPromptFromFile(root); ok {
				add(p)
			}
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
			if p, ok := loadPromptFromFile(filepath.Join(root, e.Name())); ok {
				add(p)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ResolveSkillFile returns the SKILL.md file for a skill directory or the
// given file path unchanged.
func ResolveSkillFile(path string) string {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return filepath.Join(path, "SKILL.md")
	}
	return path
}

// ValidateSkill validates one SKILL.md file or skill directory: YAML
// frontmatter with a valid name and description plus a non-empty Markdown
// body. It returns the parsed skill even when diagnostics are present.
func ValidateSkill(path string) (Skill, []Diagnostic, error) {
	file := ResolveSkillFile(path)
	// #nosec G304 -- skill files under validated skill/extension roots
	data, err := os.ReadFile(file)
	if err != nil {
		return Skill{}, nil, err
	}
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	skill := Skill{Path: file}
	if !strings.HasPrefix(raw, "---\n") {
		return skill, []Diagnostic{{Field: "frontmatter", Message: "SKILL.md must start with YAML frontmatter (--- ... ---)"}}, nil
	}
	rest := raw[4:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return skill, []Diagnostic{{Field: "frontmatter", Message: "YAML frontmatter is not closed with ---"}}, nil
	}
	fields, body, _ := ParseFrontmatter(raw)
	name := strings.TrimSpace(fields["name"])
	desc := strings.TrimSpace(fields["description"])
	content := strings.TrimSpace(body)
	skill.Name = name
	skill.Description = desc
	skill.Content = content
	skill.DisableModelInvocation = skillDisableModelInvocation(fields)
	var ds []Diagnostic
	if name == "" {
		ds = append(ds, Diagnostic{Field: "name", Message: "name is required"})
	} else if !nameRe.MatchString(name) {
		ds = append(ds, Diagnostic{Field: "name", Message: "name must match [a-z0-9][a-z0-9._-]*"})
	}
	if desc == "" {
		ds = append(ds, Diagnostic{Field: "description", Message: "description is required"})
	}
	if content == "" {
		ds = append(ds, Diagnostic{Field: "content", Message: "markdown body must not be empty"})
	}
	if strings.ContainsRune(raw, '\x00') {
		ds = append(ds, Diagnostic{Field: "content", Message: "file must not contain NUL bytes"})
	}
	return skill, ds, nil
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
	var b [maxDecimalDigits]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// EOF: "skills.go"
