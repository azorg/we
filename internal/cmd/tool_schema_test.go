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
