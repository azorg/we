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

var modelKeys = []string{"provider", "model", "base-url", "default-model", "default-ref", "last-model", "providers"}

// stripModelKeys removes model/provider keys from a config file after they
// have been moved to models.yaml/models.json, preserving YAML comments and
// unknown keys.
func stripModelKeys(path string) error {
	// #nosec G304 -- split config file path under the fixed agent config directory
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
	perm := os.FileMode(ConfigFilePerm)
	if info != nil {
		perm = info.Mode().Perm()
	}
	var out []byte
	changed := false
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		root := map[string]any{}
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
		for _, k := range modelKeys {
			if _, ok := root[k]; ok {
				delete(root, k)
				changed = true
			}
		}
		if !changed {
			return nil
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
					changed = true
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
		if !changed {
			return nil
		}
		var buf strings.Builder
		enc := yamlv3.NewEncoder(&buf)
		enc.SetIndent(YAMLIndent)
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

// removeKeyPaths removes dotted key paths from an existing YAML/JSON config
// file while preserving other keys/comments. Missing paths/files are ignored.
func removeKeyPaths(path string, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	resolved, err := resolveKeyRemovalPath(path)
	if err != nil {
		return err
	}
	path = resolved
	// #nosec G304 -- split config file path under the fixed agent config directory
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil
	}
	info, _ := os.Stat(path)
	perm := os.FileMode(ConfigFilePerm)
	if info != nil {
		perm = info.Mode().Perm()
	}
	changed := false
	var out []byte
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		root := map[string]any{}
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
		for _, p := range paths {
			if removeJSONPath(root, strings.Split(p, ".")) {
				changed = true
			}
		}
		if !changed {
			return nil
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
		for _, p := range paths {
			if removeYAMLPath(&doc, strings.Split(p, ".")) {
				changed = true
			}
		}
		if !changed {
			return nil
		}
		var buf strings.Builder
		enc := yamlv3.NewEncoder(&buf)
		enc.SetIndent(YAMLIndent)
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
		return fmt.Errorf("remove keys: %w", err)
	}
	return nil
}

// removeKeyPathParts removes one literal key path (parts are not split on
// dots) from an existing YAML/JSON file while preserving other keys.
func removeKeyPathParts(path string, parts ...string) error {
	if len(parts) == 0 {
		return nil
	}
	resolved, err := resolveKeyRemovalPath(path)
	if err != nil {
		return err
	}
	path = resolved
	// #nosec G304 -- split config file path under the fixed agent config directory
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil
	}
	info, _ := os.Stat(path)
	perm := os.FileMode(ConfigFilePerm)
	if info != nil {
		perm = info.Mode().Perm()
	}
	var out []byte
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		root := map[string]any{}
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
		if !removeJSONPath(root, parts) {
			return nil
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
		if !removeYAMLPath(&doc, parts) {
			return nil
		}
		var buf strings.Builder
		enc := yamlv3.NewEncoder(&buf)
		enc.SetIndent(YAMLIndent)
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
		return fmt.Errorf("remove key path: %w", err)
	}
	return nil
}

// resolveKeyRemovalPath follows a symlink so key cleanup rewrites the target
// file instead of replacing the link itself.
func resolveKeyRemovalPath(path string) (string, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return path, nil
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return path, nil
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

func removeJSONPath(root map[string]any, parts []string) bool {
	cur := root
	for i, part := range parts {
		if i == len(parts)-1 {
			if _, ok := cur[part]; ok {
				delete(cur, part)
				return true
			}
			return false
		}
		next, ok := cur[part].(map[string]any)
		if !ok {
			return false
		}
		cur = next
	}
	return false
}

func yamlMappingNode(n *yamlv3.Node) *yamlv3.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yamlv3.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	if n.Kind != yamlv3.MappingNode {
		return nil
	}
	return n
}

func removeYAMLPath(root *yamlv3.Node, parts []string) bool {
	cur := yamlMappingNode(root)
	if cur == nil {
		return false
	}
	for i, part := range parts {
		m := yamlMappingNode(cur)
		if m == nil {
			return false
		}
		found := -1
		for j := 0; j+1 < len(m.Content); j += 2 {
			if m.Content[j].Value == part {
				found = j
				break
			}
		}
		if found < 0 {
			return false
		}
		if i == len(parts)-1 {
			m.Content = append(m.Content[:found], m.Content[found+2:]...)
			return true
		}
		cur = m.Content[found+1]
	}
	return false
}

func keepUserComment(comment string) string {
	if strings.TrimSpace(comment) == "" {
		return ""
	}
	generated := []string{
		"DefaultModel selects the default model",
		"DefaultRef stores the explicit default model reference",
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

// removeModelBoolFlags removes explicit false thinking/tools/tls-insecure keys
// from a models file. yconf omits zero bool fields on rewrite, so an old true
// value must be deleted explicitly when a model capability or the tls-insecure
// opt-in is cleared.
func removeModelBoolFlags(path string, cfg Config) error {
	clear := false
	for provider, p := range cfg.Providers {
		if !p.TLSInsecure && provider != "" {
			clear = true
			break
		}
		for id, m := range p.Models {
			if (!m.Thinking || !m.Tools || !m.TLSInsecure) && provider != "" && id != "" {
				clear = true
				break
			}
		}
		if clear {
			break
		}
	}
	if !clear {
		return nil
	}
	// #nosec G304 -- split config file path under the fixed agent config directory
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil
	}
	info, _ := os.Stat(path)
	perm := os.FileMode(ConfigFilePerm)
	if info != nil {
		perm = info.Mode().Perm()
	}
	changed := false
	var out []byte
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		root := map[string]any{}
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
		providers, _ := root["providers"].(map[string]any)
		for provider, p := range cfg.Providers {
			pMap, _ := providers[provider].(map[string]any)
			if pMap == nil {
				continue
			}
			if !p.TLSInsecure {
				if _, ok := pMap["tls-insecure"]; ok {
					delete(pMap, "tls-insecure")
					changed = true
				}
			}
			models, _ := pMap["models"].(map[string]any)
			for id, m := range p.Models {
				mMap, _ := models[id].(map[string]any)
				if mMap == nil {
					continue
				}
				if !m.Thinking {
					if _, ok := mMap["thinking"]; ok {
						delete(mMap, "thinking")
						changed = true
					}
				}
				if !m.Tools {
					if _, ok := mMap["tools"]; ok {
						delete(mMap, "tools")
						changed = true
					}
				}
				if !m.TLSInsecure {
					if _, ok := mMap["tls-insecure"]; ok {
						delete(mMap, "tls-insecure")
						changed = true
					}
				}
			}
		}
		if !changed {
			return nil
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
		root := yamlMappingNode(&doc)
		if root == nil {
			return nil
		}
		providers := yamlMapValue(root, "providers")
		for provider, p := range cfg.Providers {
			pNode := yamlMapValue(providers, provider)
			if !p.TLSInsecure && yamlRemoveMapKey(pNode, "tls-insecure") {
				changed = true
			}
			models := yamlMapValue(pNode, "models")
			for id, m := range p.Models {
				mNode := yamlMapValue(models, id)
				if mNode == nil {
					continue
				}
				if !m.Thinking && yamlRemoveMapKey(mNode, "thinking") {
					changed = true
				}
				if !m.Tools && yamlRemoveMapKey(mNode, "tools") {
					changed = true
				}
				if !m.TLSInsecure && yamlRemoveMapKey(mNode, "tls-insecure") {
					changed = true
				}
			}
		}
		if !changed {
			return nil
		}
		var buf strings.Builder
		enc := yamlv3.NewEncoder(&buf)
		enc.SetIndent(YAMLIndent)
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
		return fmt.Errorf("remove model flags: %w", err)
	}
	return nil
}

func yamlMapValue(n *yamlv3.Node, key string) *yamlv3.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yamlv3.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	if n.Kind != yamlv3.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func yamlRemoveMapKey(n *yamlv3.Node, key string) bool {
	if n == nil || n.Kind != yamlv3.MappingNode {
		return false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			n.Content = append(n.Content[:i], n.Content[i+2:]...)
			return true
		}
	}
	return false
}

// EOF: "split.go"
