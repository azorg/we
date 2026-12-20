// File: "provides.go"

package ext

import (
	"encoding/json"
	"strings"
)

// providesEntries returns normalized entries declared under one key in the
// manifest provides map (tools/commands/hooks/providers/renderers).
func providesEntries(provides map[string]any, key string) []any {
	if len(provides) == 0 {
		return nil
	}
	v, ok := provides[key]
	if !ok || v == nil {
		return nil
	}
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return nil
		}
		return []any{providesEntry(key, x)}
	case []string:
		out := make([]any, 0, len(x))
		for _, item := range x {
			if strings.TrimSpace(item) != "" {
				out = append(out, providesEntry(key, item))
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(x))
		for _, item := range x {
			if item == nil {
				continue
			}
			if s, ok := item.(string); ok {
				if strings.TrimSpace(s) == "" {
					continue
				}
				out = append(out, providesEntry(key, s))
				continue
			}
			out = append(out, item)
		}
		return out
	case map[string]any:
		if len(x) == 0 {
			return nil
		}
		out := make([]any, 0, len(x))
		if name, _ := x["name"].(string); strings.TrimSpace(name) != "" {
			out = append(out, x)
			return out
		}
		// A map keyed by entry name is normalized to entries carrying name.
		for name, value := range x {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if m, ok := value.(map[string]any); ok {
				if _, has := m["name"]; !has {
					m["name"] = name
				}
				out = append(out, m)
				continue
			}
			out = append(out, map[string]any{"name": name, "value": value})
		}
		return out
	default:
		return nil
	}
}

// providesEntry normalizes a string entry; tools/commands carry a name,
// hooks are already names, providers/renderers carry names too.
func providesEntry(key, value string) any {
	value = strings.TrimSpace(value)
	switch key {
	case "hooks":
		return value
	default:
		return map[string]any{"name": strings.TrimPrefix(value, "/")}
	}
}

// mergeManifestProvides merges manifest provides declarations into a runtime
// registration. Runtime declarations win on duplicate names/keys.
func mergeManifestProvides(reg Registration, m Manifest) Registration {
	if len(m.Flags) > 0 {
		flags := make([]any, 0, len(m.Flags))
		for _, name := range m.Flags {
			if strings.TrimSpace(name) != "" {
				flags = append(flags, map[string]any{"name": strings.TrimSpace(name)})
			}
		}
		reg.Flags = appendUniqueRegistration(reg.Flags, flags, "name")
	}
	if len(m.Provides) == 0 {
		return reg
	}
	reg.Tools = appendUniqueRegistration(reg.Tools, providesEntries(m.Provides, "tools"), "name")
	reg.Commands = appendUniqueRegistration(reg.Commands, providesEntries(m.Provides, "commands"), "name")
	reg.Hooks = appendUniqueRegistration(reg.Hooks, providesEntries(m.Provides, "hooks"), "")
	reg.Providers = appendUniqueRegistration(reg.Providers, providesEntries(m.Provides, "providers"), "name")
	reg.Renderers = appendUniqueRegistration(reg.Renderers, providesEntries(m.Provides, "renderers"), "name")
	return reg
}

// appendUniqueRegistration appends entries whose identity (key field or
// string representation) is not already present.
func appendUniqueRegistration(base, extra []any, key string) []any {
	if len(extra) == 0 {
		return base
	}
	seen := map[string]bool{}
	identity := func(v any) string {
		switch x := v.(type) {
		case string:
			return "s:" + strings.TrimSpace(x)
		case map[string]any:
			if key != "" {
				if s, ok := x[key].(string); ok && strings.TrimSpace(s) != "" {
					return "m:" + strings.TrimPrefix(strings.TrimSpace(s), "/")
				}
			}
			if s := DescriptionText(x); s != "" {
				return "d:" + s
			}
			data, err := json.Marshal(x)
			if err == nil {
				return "j:" + string(data)
			}
		}
		return "x"
	}
	for _, raw := range base {
		seen[identity(raw)] = true
	}
	for _, raw := range extra {
		id := identity(raw)
		if id == "x" || seen[id] {
			continue
		}
		seen[id] = true
		base = append(base, raw)
	}
	return base
}

// ManifestProvides returns normalized entries for one provides key
// (tools/commands/hooks/providers/renderers) from a manifest.
func ManifestProvides(m Manifest, key string) []any {
	return providesEntries(m.Provides, key)
}

// EOF: "provides.go"
