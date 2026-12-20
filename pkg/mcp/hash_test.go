// File: "hash_test.go"

package mcp

import "testing"

func TestToolsHashStableAndSensitive(t *testing.T) {
	a := []Tool{{Name: "b", Description: "two"}, {Name: "a", Description: "one", InputSchema: map[string]any{"type": "object"}}}
	b := []Tool{{Name: "a", Description: "one", InputSchema: map[string]any{"type": "object"}}, {Name: "b", Description: "two"}}
	if ToolsHash(a) != ToolsHash(b) {
		t.Errorf("hash depends on order")
	}
	c := []Tool{{Name: "a", Description: "changed", InputSchema: map[string]any{"type": "object"}}, {Name: "b", Description: "two"}}
	if ToolsHash(a) == ToolsHash(c) {
		t.Errorf("hash ignored description change")
	}
}

// EOF: "hash_test.go"
