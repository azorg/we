// File: "split.go"

package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	yamlv3 "go.yaml.in/yaml/v3"
)

var modelKeys = []string{"provider", "model", "base-url", "default-model", "last-model", "providers"}

// stripModelKeys removes model/provider keys from a config file after they
// have been moved to models.yaml/models.json, preserving YAML comments and
// unknown keys.
func stripModelKeys(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil
	}
	info, _ := os.Stat(path)
	perm := os.FileMode(0o640)
	if info != nil {
		perm = info.Mode().Perm()
	}
	var out []byte
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		root := map[string]any{}
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
		for _, k := range modelKeys {
			delete(root, k)
		}
		out, err = json.MarshalIndent(root, "", "  ")
		if err != nil {
			return err
		}
		out = append(out, '\n')
	} else {
		var doc yamlv3.Node
		if err := yamlv3.Unmarshal(data, &doc); err != nil {
			return err
		}
		if len(doc.Content) > 0 && doc.Content[0].Kind == yamlv3.MappingNode {
			m := doc.Content[0]
			var kept []*yamlv3.Node
			pending := ""
			for i := 0; i+1 < len(m.Content); i += 2 {
				keyNode := m.Content[i]
				key := keyNode.Value
				remove := false
				for _, k := range modelKeys {
					if key == k {
						remove = true
						break
					}
				}
				if remove {
					if c := keepUserComment(keyNode.HeadComment); c != "" {
						if pending != "" {
							pending += "\n"
						}
						pending += c
					}
					continue
				}
				if pending != "" {
					if keyNode.HeadComment != "" {
						keyNode.HeadComment = pending + "\n" + keyNode.HeadComment
					} else {
						keyNode.HeadComment = pending
					}
					pending = ""
				}
				kept = append(kept, keyNode, m.Content[i+1])
			}
			m.Content = kept
		}
		var buf strings.Builder
		enc := yamlv3.NewEncoder(&buf)
		enc.SetIndent(2)
		if err := enc.Encode(&doc); err != nil {
			return err
		}
		_ = enc.Close()
		out = []byte(buf.String())
	}
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := os.WriteFile(tmp, out, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("strip model keys: %w", err)
	}
	return nil
}

func keepUserComment(comment string) string {
	if strings.TrimSpace(comment) == "" {
		return ""
	}
	generated := []string{
		"Provider is the LLM provider identifier",
		"Model is the legacy single-model identifier",
		"BaseURL overrides the legacy provider API base URL",
		"DefaultModel selects the default model",
		"LastModel records the last user-selected model",
		"Providers maps provider names",
		"ModelsFile is the persistent models.yaml",
	}
	var kept []string
	for _, line := range strings.Split(comment, "\n") {
		trimmed := strings.TrimLeft(line, "# \t")
		drop := false
		for _, g := range generated {
			if strings.HasPrefix(trimmed, g) {
				drop = true
				break
			}
		}
		if !drop {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// EOF: "split.go"
