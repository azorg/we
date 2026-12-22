// File: "tools_schemas.go"

package llm

// convertSchemas normalizes tool input schemas for provider requests.
//
// A tool registered without parameters carries an empty schema map, and an
// extension or MCP server may report "properties": [] (an empty array) where
// JSON Schema requires an object. Strict parsers reject such a request with
// "properties must be an object" (llama.cpp answers HTTP 500 and the whole run
// fails), while other providers accept it. The normalized schema keeps the tool
// parameterless and portable. The caller's map is never modified.
func convertSchemas(tools []Tool) []map[string]any {
	if len(tools) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		out = append(out, normalizeSchema(tool.InputSchema))
	}
	return out
}

// normalizeToolSchema returns the normalized input schema of one tool; an empty
// schema becomes a plain object schema.
func normalizeToolSchema(tool Tool) map[string]any {
	return convertSchemas([]Tool{tool})[0]
}

// normalizeSchema returns a JSON Schema object for a tool input schema: an
// invalid (array-valued) properties or required field is replaced by an empty
// object or array, and an empty schema becomes a plain object schema.
func normalizeSchema(schema map[string]any) map[string]any {
	if len(schema) == 0 {
		return map[string]any{"type": "object"}
	}
	_, propsOK := schema["properties"].(map[string]any)
	_, requiredOK := schema["required"].([]any)
	if propsOK && requiredOK {
		return schema
	}
	out := make(map[string]any, len(schema)+1)
	for key, value := range schema {
		out[key] = value
	}
	if !propsOK {
		out["properties"] = map[string]any{}
	}
	if !requiredOK {
		out["required"] = []any{}
	}
	out["type"] = "object"
	return out
}

// EOF: "tools_schemas.go"
