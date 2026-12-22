// File: "tool_schema.go"

package cmd

import (
	"fmt"
	"sort"
	"strings"
)

var jsonSchemaTypes = map[string]bool{
	"object":  true,
	"array":   true,
	"string":  true,
	"number":  true,
	"integer": true,
	"boolean": true,
	"null":    true,
}

// normalizeToolSchema returns the tool input schema with empty JSON arrays in
// schema-object positions replaced by empty objects. Lua has no distinct empty
// table for arrays and objects: the bridge encodes an empty table as an empty
// JSON array, so an extension declaring a parameterless tool as
// `schema = {type="object", properties={}}` arrives with "properties": [] and
// `validateToolSchema` would skip the tool as invalid. Only schema nodes are
// corrected; the caller's map is never modified and other values are kept.
func normalizeToolSchema(schema map[string]any) map[string]any {
	if len(schema) == 0 {
		return schema
	}
	out := make(map[string]any, len(schema))
	for key, value := range schema {
		out[key] = value
	}
	for _, key := range []string{"properties", "$defs", "definitions"} {
		raw, ok := out[key]
		if !ok {
			continue
		}
		out[key] = normalizeSchemaChildren(raw)
	}
	for _, key := range []string{"additionalProperties", "not", "items"} {
		raw, ok := out[key]
		if !ok {
			continue
		}
		if sub, ok := normalizeSchemaNode(raw); ok {
			out[key] = sub
		}
	}
	for _, key := range []string{"anyOf", "allOf", "oneOf"} {
		raw, ok := out[key]
		if !ok {
			continue
		}
		items, ok := raw.([]any)
		if !ok {
			continue
		}
		cp := make([]any, len(items))
		for i, item := range items {
			if sub, ok := normalizeSchemaNode(item); ok {
				cp[i] = sub
				continue
			}
			cp[i] = item
		}
		out[key] = cp
	}
	return out
}

// normalizeSchemaChildren normalizes a map of named schemas (properties,
// $defs, definitions); an empty array stands for the empty Lua table.
func normalizeSchemaChildren(raw any) any {
	switch v := raw.(type) {
	case []any:
		if len(v) == 0 {
			return map[string]any{}
		}
		return raw
	case map[string]any:
		out := make(map[string]any, len(v))
		for name, item := range v {
			if sub, ok := normalizeSchemaNode(item); ok {
				out[name] = sub
				continue
			}
			out[name] = item
		}
		return out
	default:
		return raw
	}
}

// normalizeSchemaNode normalizes one schema node; the second result is false
// when the value is not a schema object shape and is left unchanged (for
// example a boolean additionalProperties).
func normalizeSchemaNode(raw any) (map[string]any, bool) {
	switch v := raw.(type) {
	case []any:
		if len(v) == 0 {
			return map[string]any{}, true
		}
		return nil, false
	case map[string]any:
		return normalizeToolSchema(v), true
	default:
		return nil, false
	}
}

// validateToolSchema checks that an extension or MCP tool input schema is a
// valid JSON Schema object. It rejects malformed nested types such as a
// property whose value is a string instead of a schema object. Unknown
// keywords are ignored to stay compatible with provider extensions.
func validateToolSchema(schema map[string]any) error {
	if len(schema) == 0 {
		return nil
	}
	return validateSchemaNode(schema, true, "schema")
}

func validateSchemaNode(schema map[string]any, root bool, path string) error {
	if raw, ok := schema["type"]; ok {
		types, err := schemaTypeList(raw, path+".type")
		if err != nil {
			return err
		}
		if len(types) == 0 {
			return fmt.Errorf("%s.type: must not be empty", path)
		}
		if root {
			found := false
			for _, t := range types {
				if t == "object" {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("%s.type: tool input schema must be an object", path)
			}
		}
	}
	if raw, ok := schema["properties"]; ok {
		props, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s.properties: must be an object", path)
		}
		names := make([]string, 0, len(props))
		for name := range props {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			sub, ok := props[name].(map[string]any)
			if !ok {
				return fmt.Errorf("%s.properties.%s: must be a schema object", path, name)
			}
			if err := validateSchemaNode(sub, false, path+".properties."+name); err != nil {
				return err
			}
		}
	}
	if raw, ok := schema["required"]; ok {
		switch v := raw.(type) {
		case []any:
			for i, item := range v {
				if s, ok := item.(string); !ok || strings.TrimSpace(s) == "" {
					return fmt.Errorf("%s.required[%d]: must be a non-empty string", path, i)
				}
			}
		case []string:
			for i, item := range v {
				if strings.TrimSpace(item) == "" {
					return fmt.Errorf("%s.required[%d]: must be a non-empty string", path, i)
				}
			}
		default:
			return fmt.Errorf("%s.required: must be an array of strings", path)
		}
	}
	if raw, ok := schema["items"]; ok {
		switch v := raw.(type) {
		case map[string]any:
			if err := validateSchemaNode(v, false, path+".items"); err != nil {
				return err
			}
		case bool:
			// Boolean schemas are valid JSON Schema.
		case []any:
			for i, item := range v {
				sub, ok := item.(map[string]any)
				if !ok {
					return fmt.Errorf("%s.items[%d]: must be a schema object", path, i)
				}
				if err := validateSchemaNode(sub, false, fmt.Sprintf("%s.items[%d]", path, i)); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("%s.items: must be a schema object, boolean or array", path)
		}
	}
	if raw, ok := schema["additionalProperties"]; ok {
		switch v := raw.(type) {
		case bool:
		case map[string]any:
			if err := validateSchemaNode(v, false, path+".additionalProperties"); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s.additionalProperties: must be a schema object or boolean", path)
		}
	}
	for _, key := range []string{"anyOf", "allOf", "oneOf"} {
		raw, ok := schema[key]
		if !ok {
			continue
		}
		items, ok := raw.([]any)
		if !ok || len(items) == 0 {
			return fmt.Errorf("%s.%s: must be a non-empty array of schemas", path, key)
		}
		for i, item := range items {
			sub, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("%s.%s[%d]: must be a schema object", path, key, i)
			}
			if err := validateSchemaNode(sub, false, fmt.Sprintf("%s.%s[%d]", path, key, i)); err != nil {
				return err
			}
		}
	}
	if raw, ok := schema["not"]; ok {
		sub, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s.not: must be a schema object", path)
		}
		if err := validateSchemaNode(sub, false, path+".not"); err != nil {
			return err
		}
	}
	for _, key := range []string{"$defs", "definitions"} {
		raw, ok := schema[key]
		if !ok {
			continue
		}
		defs, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s.%s: must be an object of schemas", path, key)
		}
		names := make([]string, 0, len(defs))
		for name := range defs {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			sub, ok := defs[name].(map[string]any)
			if !ok {
				return fmt.Errorf("%s.%s.%s: must be a schema object", path, key, name)
			}
			if err := validateSchemaNode(sub, false, path+"."+key+"."+name); err != nil {
				return err
			}
		}
	}
	if raw, ok := schema["enum"]; ok {
		switch raw.(type) {
		case []any, []string:
		default:
			return fmt.Errorf("%s.enum: must be an array", path)
		}
	}
	return nil
}

func schemaTypeList(raw any, path string) ([]string, error) {
	switch v := raw.(type) {
	case string:
		if !jsonSchemaTypes[v] {
			return nil, fmt.Errorf("%s: unknown type %q", path, v)
		}
		return []string{v}, nil
	case []any:
		out := make([]string, 0, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok || !jsonSchemaTypes[s] {
				return nil, fmt.Errorf("%s[%d]: unknown type %v", path, i, item)
			}
			out = append(out, s)
		}
		return out, nil
	case []string:
		out := make([]string, 0, len(v))
		for i, s := range v {
			if !jsonSchemaTypes[s] {
				return nil, fmt.Errorf("%s[%d]: unknown type %q", path, i, s)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%s: must be a string or array of strings", path)
	}
}

// EOF: "tool_schema.go"
