// File: "roles.go"

package agent

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ResolveModel applies the subagent model priority:
// explicit call model > role model > parent model > default model.
func ResolveModel(callModel, roleModel, parentModel, defaultModel string) string {
	for _, v := range []string{callModel, roleModel, parentModel, defaultModel} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// LoadRoles discovers agents/*.md roles under roots. Frontmatter keys:
// name, description, model, max-steps, max-tokens.
func LoadRoles(roots ...string) []Role {
	var out []Role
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
			// #nosec G304 -- role markdown files are read from the configured agent roles root
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			fields, body := parseFrontmatter(string(data))
			name := strings.TrimSpace(fields["name"])
			if name == "" {
				name = strings.TrimSuffix(e.Name(), ".md")
			}
			if strings.TrimSpace(name) == "" {
				continue
			}
			role := Role{
				Name:         name,
				Description:  strings.TrimSpace(fields["description"]),
				Model:        strings.TrimSpace(fields["model"]),
				SystemPrompt: strings.TrimSpace(body),
				Path:         path,
			}
			if n, err := strconv.Atoi(fields["max-steps"]); err == nil && n > 0 {
				role.MaxSteps = n
			}
			if n, err := strconv.Atoi(fields["max-tokens"]); err == nil && n > 0 {
				role.MaxTokens = n
			}
			if raw := strings.TrimSpace(fields["max-duration"]); raw != "" {
				if d, err := time.ParseDuration(raw); err == nil && d > 0 {
					role.MaxDurationSeconds = int(d.Seconds())
					if role.MaxDurationSeconds < minMaxDurationSeconds {
						role.MaxDurationSeconds = minMaxDurationSeconds
					}
				} else if n, err := strconv.Atoi(raw); err == nil && n > 0 {
					role.MaxDurationSeconds = n
				}
			}
			out = append(out, role)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// FindRole returns the role by name.
func FindRole(roles []Role, name string) (Role, bool) {
	for _, r := range roles {
		if r.Name == name {
			return r, true
		}
	}
	return Role{}, false
}

func parseFrontmatter(text string) (map[string]string, string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	fields := map[string]string{}
	if !strings.HasPrefix(text, "---\n") {
		return fields, text
	}
	rest := text[4:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return fields, text
	}
	head := rest[:idx]
	body := strings.TrimPrefix(rest[idx+4:], "\n")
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
	return fields, body
}

// EOF: "roles.go"
