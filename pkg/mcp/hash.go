// File: "hash.go"

package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// ToolsHash returns a stable SHA-256 hex digest of tool definitions
// (name, description, input schema), used for MCP rug-pull detection.
func ToolsHash(tools []Tool) string {
	sorted := append([]Tool(nil), tools...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	canonical := make([]struct {
		Name        string         `json:"name"`
		Description string         `json:"description,omitempty"`
		InputSchema map[string]any `json:"inputSchema,omitempty"`
	}, 0, len(sorted))
	for _, t := range sorted {
		canonical = append(canonical, struct {
			Name        string         `json:"name"`
			Description string         `json:"description,omitempty"`
			InputSchema map[string]any `json:"inputSchema,omitempty"`
		}{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
	}
	data, _ := json.Marshal(canonical)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// EOF: "hash.go"
