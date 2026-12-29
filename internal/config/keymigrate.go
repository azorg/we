// File: "keymigrate.go"

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	yamlv3 "go.yaml.in/yaml/v3"
)

// migrateConfigFileKeys rewrites legacy camelCase/snake_case configuration
// keys to their canonical kebab-case names while preserving values and YAML
// comments. JSON files are rewritten canonically without comments.
func migrateConfigFileKeys(path string) error {
	// #nosec G304 -- config path under the fixed agent config directory
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil
	}
	info, _ := os.Stat(path)
	mode := os.FileMode(ConfigFilePerm)
	if info != nil {
		mode = info.Mode().Perm()
	}
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		return migrateConfigJSONKeys(path, data, mode)
	}
	var doc yamlv3.Node
	if err := yamlv3.Unmarshal(data, &doc); err != nil {
		return err
	}
	changed := migrateYAMLDocument(&doc)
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
	return atomicWriteConfig(path, []byte(buf.String()), mode, path)
}

func migrateConfigJSONKeys(path string, data []byte, mode os.FileMode) error {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return err
	}
	changed := migrateJSONMapping(root, "")
	if !changed {
		return nil
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	return atomicWriteConfig(path, out, mode, path)
}

func yamlMapping(n *yamlv3.Node) *yamlv3.Node {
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

func migrateYAMLDocument(doc *yamlv3.Node) bool {
	root := yamlMapping(doc)
	if root == nil {
		return false
	}
	return migrateYAMLMapping(root, root, "")
}

func joinKeyPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

func splitKeyPath(path string) []string {
	if path == "" {
		return nil
	}
	return strings.Split(path, ".")
}

// findYAMLMappingKey returns the index of key in mapping m, or -1.
func findYAMLMappingKey(m *yamlv3.Node, key string) int {
	if m == nil {
		return -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// ensureYAMLPath returns the mapping node at the dotted key path, creating
// intermediate mappings as needed.
func ensureYAMLPath(root *yamlv3.Node, parts []string) *yamlv3.Node {
	cur := root
	for _, part := range parts {
		if idx := findYAMLMappingKey(cur, part); idx >= 0 {
			next := yamlMapping(cur.Content[idx+1])
			if next == nil {
				next = &yamlv3.Node{Kind: yamlv3.MappingNode, Tag: "!!map"}
				cur.Content[idx+1] = next
			}
			cur = next
			continue
		}
		next := &yamlv3.Node{Kind: yamlv3.MappingNode, Tag: "!!map"}
		cur.Content = append(cur.Content,
			&yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: part}, next)
		cur = next
	}
	return cur
}

// rootPriorityContent stable-orders root mapping pairs so alias container
// sections (sessions/paths/skills) follow direct root keys.
func rootPriorityContent(content []*yamlv3.Node) []*yamlv3.Node {
	isContainer := func(key string) bool {
		return key == "sessions" || key == "paths" || key == "skills"
	}
	out := make([]*yamlv3.Node, 0, len(content))
	var deferPairs []*yamlv3.Node
	for i := 0; i+1 < len(content); i += 2 {
		if isContainer(content[i].Value) {
			deferPairs = append(deferPairs, content[i], content[i+1])
			continue
		}
		out = append(out, content[i], content[i+1])
	}
	return append(out, deferPairs...)
}

// moveYAMLToRootPath moves keyNode/valueNode from src mapping to the target
// dotted path under root when the target does not exist yet.
func moveYAMLToRootPath(root, src *yamlv3.Node, idx int, target string) bool {
	parts := splitKeyPath(target)
	if len(parts) == 0 {
		return false
	}
	parent := root
	if len(parts) > 1 {
		parent = ensureYAMLPath(root, parts[:len(parts)-1])
	}
	leaf := parts[len(parts)-1]
	if pos := findYAMLMappingKey(parent, leaf); pos >= 0 {
		if parent == src && idx == pos {
			return false
		}
		// Target already exists: merge missing mapping entries and keep the
		// canonical target value, then drop the legacy entry.
		if srcVal := yamlMapping(src.Content[idx+1]); srcVal != nil {
			if dstVal := yamlMapping(parent.Content[pos+1]); dstVal != nil {
				for j := 0; j+1 < len(srcVal.Content); j += 2 {
					skey := CanonicalConfigKey(joinKeyPath(target, srcVal.Content[j].Value))
					if _, leaf := splitLastKey(skey); leaf != "" {
						skey = leaf
					}
					if findYAMLMappingKey(dstVal, skey) < 0 &&
						findYAMLMappingKey(dstVal, srcVal.Content[j].Value) < 0 {
						dstVal.Content = append(dstVal.Content, srcVal.Content[j], srcVal.Content[j+1])
					}
				}
			}
		}
		src.Content = append(src.Content[:idx], src.Content[idx+2:]...)
		return true
	}
	keyNode := src.Content[idx]
	valNode := src.Content[idx+1]
	keyNode.Value = leaf
	parent.Content = append(parent.Content, keyNode, valNode)
	src.Content = append(src.Content[:idx], src.Content[idx+2:]...)
	return true
}

// findYAMLPathNode returns the value node at the dotted key path, or nil.
func findYAMLPathNode(root *yamlv3.Node, path string) *yamlv3.Node {
	cur := root
	for _, part := range splitKeyPath(path) {
		if cur == nil || cur.Kind != yamlv3.MappingNode {
			return nil
		}
		idx := findYAMLMappingKey(cur, part)
		if idx < 0 {
			return nil
		}
		cur = cur.Content[idx+1]
	}
	return cur
}

func migrateYAMLMapping(m *yamlv3.Node, root *yamlv3.Node, path string) bool {
	if m == nil || m.Kind != yamlv3.MappingNode {
		return false
	}
	// At the root, process direct keys before alias container sections
	// (sessions/paths/skills) so canonical root values take precedence.
	if path == "" {
		m.Content = rootPriorityContent(m.Content)
	}
	changed := false
	for i := 0; i+1 < len(m.Content); {
		keyNode := m.Content[i]
		valNode := m.Content[i+1]
		key := keyNode.Value
		full := joinKeyPath(path, key)
		canon := CanonicalConfigKey(full)
		if canon == "" {
			i += 2
			continue
		}
		if canon == full {
			// No legacy alias applies: keep the mapping key intact and
			// recurse into mappings only. Splitting it on dots would turn
			// user map keys such as provider/model ids with dots into
			// nested mappings and corrupt the config.
			childPath := joinKeyPath(path, key)
			if child := yamlMapping(valNode); child != nil {
				if migrateYAMLMapping(child, root, childPath) {
					changed = true
				}
			}
			i += 2
			continue
		}
		canonParent, canonLeaf := splitLastKey(canon)
		if canonParent != path {
			// Whole key moved to another section (for example
			// paths.sessionDir -> session-dir, sessions.compaction -> compaction).
			if moveYAMLToRootPath(root, m, i, canon) {
				changed = true
				if moved := findYAMLPathNode(root, canon); yamlMapping(moved) != nil {
					if migrateYAMLMapping(yamlMapping(moved), root, canon) {
						changed = true
					}
				}
				continue
			}
			i += 2
			continue
		}
		if canonLeaf != key {
			if pos := findYAMLMappingKey(m, canonLeaf); pos >= 0 && pos != i {
				// Canonical key already exists: keep it and drop the legacy one.
				m.Content = append(m.Content[:i], m.Content[i+2:]...)
				changed = true
				continue
			}
			keyNode.Value = canonLeaf
			changed = true
		}
		childPath := joinKeyPath(path, canonLeaf)
		if child := yamlMapping(valNode); child != nil {
			if migrateYAMLMapping(child, root, childPath) {
				changed = true
			}
		}
		i += 2
	}
	return changed
}

func splitLastKey(path string) (string, string) {
	if idx := strings.LastIndex(path, "."); idx >= 0 {
		return path[:idx], path[idx+1:]
	}
	return "", path
}

func migrateJSONMapping(m map[string]any, path string) bool {
	return migrateJSONMappingRoot(m, m, path)
}

func getJSONPath(root map[string]any, parts []string) (map[string]any, bool) {
	cur := root
	for _, part := range parts {
		next, ok := cur[part].(map[string]any)
		if !ok {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

// ensureJSONMap returns the mapping at the dotted path, creating empty
// intermediate mappings when needed.
func ensureJSONMap(root map[string]any, path string) map[string]any {
	cur := root
	for _, part := range splitKeyPath(path) {
		next, ok := cur[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[part] = next
		}
		cur = next
	}
	return cur
}

func jsonKeyPriority(path, key string) int {
	if path == "" && (key == "sessions" || key == "paths" || key == "skills") {
		return 1
	}
	return 0
}

func migrateJSONMappingRoot(root, m map[string]any, path string) bool {
	changed := false
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Direct keys first at the root so canonical values beat alias containers.
	sort.Slice(keys, func(i, j int) bool {
		pi := jsonKeyPriority(path, keys[i])
		pj := jsonKeyPriority(path, keys[j])
		if pi != pj {
			return pi < pj
		}
		return keys[i] < keys[j]
	})
	for _, key := range keys {
		val, ok := m[key]
		if !ok {
			continue
		}
		full := joinKeyPath(path, key)
		canon := CanonicalConfigKey(full)
		if canon == "" {
			canon = full
		}
		if canon == full {
			// No legacy alias applies: keep the mapping key intact (a
			// dotted user key is not a nested path) and recurse into
			// nested objects only.
			if child, ok := val.(map[string]any); ok {
				if migrateJSONMappingRoot(root, child, joinKeyPath(path, key)) {
					changed = true
				}
			}
			continue
		}
		canonParent, canonLeaf := splitLastKey(canon)
		if canonParent != path {
			delete(m, key)
			changed = true
			if target, ok := getJSONPath(root, splitKeyPath(canonParent)); ok {
				if srcMap, ok := val.(map[string]any); ok {
					if dstMap, ok := target[canonLeaf].(map[string]any); ok {
						for k, v := range srcMap {
							if _, exists := dstMap[k]; !exists {
								dstMap[k] = v
							}
						}
						if migrateJSONMappingRoot(root, dstMap, canon) {
							changed = true
						}
						continue
					}
				}
				if _, exists := target[canonLeaf]; !exists {
					target[canonLeaf] = val
					if child, ok := val.(map[string]any); ok {
						if migrateJSONMappingRoot(root, child, canon) {
							changed = true
						}
					}
				}
				continue
			}
			target := ensureJSONMap(root, canonParent)
			if _, exists := target[canonLeaf]; !exists {
				target[canonLeaf] = val
			}
			if child, ok := val.(map[string]any); ok {
				if migrateJSONMappingRoot(root, child, canon) {
					changed = true
				}
			}
			continue
		}
		if canonLeaf != key {
			if _, exists := m[canonLeaf]; !exists {
				m[canonLeaf] = val
				if child, ok := val.(map[string]any); ok {
					migrateJSONMappingRoot(root, child, joinKeyPath(path, canonLeaf))
				}
			}
			delete(m, key)
			changed = true
			continue
		}
		if child, ok := val.(map[string]any); ok {
			if migrateJSONMappingRoot(root, child, joinKeyPath(path, key)) {
				changed = true
			}
		}
	}
	return changed
}

// MigrateLegacyKeys performs a one-shot rewrite of legacy configuration keys
// in path. It is exported for CLI migration tools and tests.
func MigrateLegacyKeys(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("config: empty migration path")
	}
	return migrateConfigFileKeys(path)
}

// EOF: "keymigrate.go"
