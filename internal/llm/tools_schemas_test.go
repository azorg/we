// File: "tools_schemas_test.go"

package llm

import (
	"encoding/json"
	"testing"
)

// TestConvertSchemasNormalizesToolParameters checks that a tool schema built
// without parameters is sent as an object: llama.cpp rejects
// "properties": [] with "JSON schema error at #: properties must be an object"
// (BUG 0062), while vLLM and the Anthropic gateway accept it.
func TestConvertSchemasNormalizesToolParameters(t *testing.T) {
	tools := []Tool{
		{
			Name: "beep_test",
			// The beep extension registers a tool without properties.
			InputSchema: map[string]any{"type": "object", "properties": []any{}},
		},
		{
			Name: "read",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"path": map[string]any{"type": "string"}},
				"required":   []any{"path"},
			},
		},
		{
			Name: "no-schema",
		},
	}

	got := convertSchemas(tools)
	if len(got) != len(tools) {
		t.Fatalf("convertSchemas returned %d schemas, want %d", len(got), len(tools))
	}

	if props, ok := got[0]["properties"].(map[string]any); !ok || len(props) != 0 {
		t.Errorf("empty properties = %#v, want an empty object", got[0]["properties"])
	}
	if got[0]["type"] != "object" {
		t.Errorf("schema[0].type = %#v, want object", got[0]["type"])
	}

	props, ok := got[1]["properties"].(map[string]any)
	if !ok {
		t.Fatalf("schema[1].properties = %#v, want an object", got[1]["properties"])
	}
	if _, hasPath := props["path"]; !hasPath {
		t.Errorf("schema[1] lost properties: %#v", got[1])
	}
	if !sameSchema(got[1], tools[1].InputSchema) {
		t.Errorf("schema[1] = %#v, want unchanged %#v", got[1], tools[1].InputSchema)
	}

	if got[2]["type"] != "object" {
		t.Errorf("schema without properties = %#v, want a plain object schema", got[2])
	}
	if !sameSchema(tools[1].InputSchema, map[string]any{
		"type":       "object",
		"properties": map[string]any{"path": map[string]any{"type": "string"}},
		"required":   []any{"path"},
	}) {
		t.Errorf("input tool schema was modified: %#v", tools[1].InputSchema)
	}
}

// toolFunctionProperties returns the parameters.properties of the first tool of
// a wire request body.
func toolFunctionProperties(t *testing.T, body map[string]any) any {
	t.Helper()
	tools, _ := body["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %#v, want one tool", body["tools"])
	}
	tool, _ := tools[0].(map[string]any)
	fn, _ := tool["function"].(map[string]any)
	params, _ := fn["parameters"].(map[string]any)
	return params["properties"]
}

// sameSchema reports whether two schemas are deeply equal.
func sameSchema(a, b map[string]any) bool {
	left, err := json.Marshal(a)
	if err != nil {
		return false
	}
	right, err := json.Marshal(b)
	if err != nil {
		return false
	}
	return string(left) == string(right)
}

// EOF: "tools_schemas_test.go"
