// File: "tool_schema_test.go"

package cmd

import "testing"

func TestValidateToolSchemaValid(t *testing.T) {
	cases := []struct {
		name   string
		schema map[string]any
	}{
		{"nil", nil},
		{"empty", map[string]any{}},
		{"minimal object", map[string]any{"type": "object"}},
		{
			"properties and required",
			map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text":  map[string]any{"type": "string"},
					"count": map[string]any{"type": []any{"integer", "null"}},
					"items": map[string]any{
						"type":  "array",
						"items": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "number"}}},
					},
					"choice": map[string]any{"anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "number"}}},
				},
				"required":             []any{"text"},
				"additionalProperties": false,
				"$defs": map[string]any{
					"item": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}}},
				},
				"enum": []string{"a", "b"},
			},
		},
		{
			"required strings slice",
			map[string]any{"type": "object", "properties": map[string]any{"a": map[string]any{"type": "string"}}, "required": []string{"a"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateToolSchema(tc.schema); err != nil {
				t.Fatalf("validateToolSchema(%s) = %v, want nil", tc.name, err)
			}
		})
	}
}

func TestValidateToolSchemaInvalid(t *testing.T) {
	cases := []struct {
		name   string
		schema map[string]any
	}{
		{"root type string", map[string]any{"type": "string"}},
		{"root type array", map[string]any{"type": []any{"array"}}},
		{"unknown type", map[string]any{"type": "object", "properties": map[string]any{"x": map[string]any{"type": "str"}}}},
		{"empty type list", map[string]any{"type": []any{}}},
		{"properties array", map[string]any{"type": "object", "properties": []any{}}},
		{"property value string", map[string]any{"type": "object", "properties": map[string]any{"name": "string"}}},
		{"property value nil", map[string]any{"type": "object", "properties": map[string]any{"name": nil}}},
		{"nested property value string", map[string]any{"type": "object", "properties": map[string]any{"obj": map[string]any{"type": "object", "properties": map[string]any{"bad": "string"}}}}},
		{"items string", map[string]any{"type": "object", "properties": map[string]any{"list": map[string]any{"type": "array", "items": "string"}}}},
		{"items array bad", map[string]any{"type": "object", "properties": map[string]any{"list": map[string]any{"type": "array", "items": []any{"string"}}}}},
		{"required string", map[string]any{"type": "object", "required": "text"}},
		{"required non-string", map[string]any{"type": "object", "required": []any{1}}},
		{"required empty string", map[string]any{"type": "object", "required": []any{""}}},
		{"additionalProperties string", map[string]any{"type": "object", "additionalProperties": "no"}},
		{"anyOf empty", map[string]any{"type": "object", "anyOf": []any{}}},
		{"anyOf non-object", map[string]any{"type": "object", "anyOf": []any{"x"}}},
		{"not non-object", map[string]any{"type": "object", "not": "x"}},
		{"defs non-object", map[string]any{"type": "object", "$defs": map[string]any{"x": "string"}}},
		{"enum string", map[string]any{"type": "object", "enum": "x"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateToolSchema(tc.schema); err == nil {
				t.Fatalf("validateToolSchema(%s) = nil, want error", tc.name)
			}
		})
	}
}

// TestNormalizeToolSchemaEmptyTableArrays checks that empty arrays standing for
// empty Lua tables in schema-object positions become empty objects, that the
// caller's map is not modified, and that non-schema values stay as they are
// (BUG 0070).
func TestNormalizeToolSchemaEmptyTableArrays(t *testing.T) {
	t.Run("root properties", func(t *testing.T) {
		original := map[string]any{"type": "object", "properties": []any{}}
		out := normalizeToolSchema(original)
		if props, ok := out["properties"].(map[string]any); !ok || len(props) != 0 {
			t.Fatalf("properties = %#v, want empty object", out["properties"])
		}
		if _, ok := original["properties"].([]any); !ok {
			t.Fatalf("caller schema modified: %#v", original["properties"])
		}
		if err := validateToolSchema(out); err != nil {
			t.Fatalf("validateToolSchema(normalized) = %v, want nil", err)
		}
		if err := validateToolSchema(original); err == nil {
			t.Fatalf("validateToolSchema(original) = nil, want error")
		}
	})
	t.Run("nested nodes", func(t *testing.T) {
		schema := map[string]any{
			"type": "object",
			"properties": map[string]any{
				"free":  []any{},
				"obj":   map[string]any{"type": "object", "properties": []any{}},
				"list":  map[string]any{"type": "array", "items": []any{}},
				"union": map[string]any{"anyOf": []any{[]any{}, map[string]any{"properties": []any{}}}},
			},
			"$defs": map[string]any{"d": []any{}},
		}
		out := normalizeToolSchema(schema)
		if err := validateToolSchema(out); err != nil {
			t.Fatalf("validateToolSchema(normalized) = %v, want nil", err)
		}
		props := out["properties"].(map[string]any)
		for _, name := range []string{"free", "obj", "list"} {
			if _, ok := props[name].(map[string]any); !ok {
				t.Fatalf("properties.%s = %#v, want object", name, props[name])
			}
		}
		if _, ok := props["obj"].(map[string]any)["properties"].(map[string]any); !ok {
			t.Fatalf("properties.obj.properties = %#v, want object", props["obj"])
		}
		union := props["union"].(map[string]any)["anyOf"].([]any)
		if _, ok := union[0].(map[string]any); !ok {
			t.Fatalf("anyOf[0] = %#v, want object", union[0])
		}
		if sub, ok := union[1].(map[string]any)["properties"].(map[string]any); !ok || len(sub) != 0 {
			t.Fatalf("anyOf[1].properties = %#v, want empty object", union[1])
		}
		if defs, ok := out["$defs"].(map[string]any); !ok || len(defs["d"].(map[string]any)) != 0 {
			t.Fatalf("$defs = %#v, want object with empty schema", out["$defs"])
		}
		if _, ok := schema["properties"].(map[string]any); !ok {
			t.Fatalf("caller schema modified: %#v", schema["properties"])
		}
	})
	t.Run("non-schema values kept", func(t *testing.T) {
		schema := map[string]any{
			"type":                 "object",
			"properties":           map[string]any{"a": map[string]any{"type": "string", "enum": []any{}}},
			"required":             []any{},
			"additionalProperties": false,
			"enum":                 []any{},
		}
		out := normalizeToolSchema(schema)
		if _, ok := out["additionalProperties"].(bool); !ok {
			t.Fatalf("additionalProperties = %#v, want bool", out["additionalProperties"])
		}
		if req, ok := out["required"].([]any); !ok || len(req) != 0 {
			t.Fatalf("required = %#v, want empty array", out["required"])
		}
		if items, ok := out["enum"].([]any); !ok || len(items) != 0 {
			t.Fatalf("enum = %#v, want empty array", out["enum"])
		}
		prop := out["properties"].(map[string]any)["a"].(map[string]any)
		if items, ok := prop["enum"].([]any); !ok || len(items) != 0 {
			t.Fatalf("properties.a.enum = %#v, want empty array", prop["enum"])
		}
	})
	t.Run("empty schema unchanged", func(t *testing.T) {
		if out := normalizeToolSchema(nil); out != nil {
			t.Fatalf("normalizeToolSchema(nil) = %#v, want nil", out)
		}
	})
}

// EOF: "tool_schema_test.go"
