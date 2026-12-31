// File: "ext.go"

package ext

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/azorg/we/internal/luadoc"
	yaml "github.com/goccy/go-yaml"
)

var (
	nameRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	semverRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?$`)
)

// Runtimes lists supported extension runtimes.
func Runtimes() []string {
	return []string{"prompt", "skill", "lua", "go", "python", "mcp"}
}

// ManifestPath returns the manifest path in dir (YAML default, JSON second).
func ManifestPath(dir string) string {
	for _, name := range []string{ManifestFileName, manifestAltYAMLFile, manifestJSONFile} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return filepath.Join(dir, ManifestFileName)
}

// LoadManifest reads a manifest.yaml|json file.
func LoadManifest(path string) (Manifest, error) {
	var m Manifest
	// #nosec G304 -- extension manifest path under a validated extension root
	data, err := os.ReadFile(path)
	if err != nil {
		return m, fmt.Errorf("ext: read manifest: %w", err)
	}
	return decodeManifest(path, data)
}

func decodeManifest(path string, data []byte) (Manifest, error) {
	var m Manifest
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := checkJSONKeys(data); err != nil {
			return m, fmt.Errorf("ext: decode manifest: %w", err)
		}
		normalized, err := normalizeManifestJSON(data)
		if err != nil {
			return m, fmt.Errorf("ext: decode manifest: %w", err)
		}
		if err := json.Unmarshal(normalized, &m); err != nil {
			return m, fmt.Errorf("ext: decode manifest: %w", err)
		}
	} else {
		normalized, err := normalizeManifestYAML(data)
		if err != nil {
			return m, fmt.Errorf("ext: decode manifest: %w", err)
		}
		if err := yaml.Unmarshal(normalized, &m); err != nil {
			return m, fmt.Errorf("ext: decode manifest: %w", err)
		}
	}
	return m, nil
}

// normalizeManifestJSON renames the legacy snake_case api_version key to the
// canonical api-version before strict manifest decoding.
func normalizeManifestJSON(data []byte) ([]byte, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return data, nil
	}
	if old, ok := root["api_version"]; ok {
		if _, exists := root["api-version"]; !exists {
			root["api-version"] = old
		}
		delete(root, "api_version")
		return json.Marshal(root)
	}
	return data, nil
}

// normalizeManifestYAML renames the legacy snake_case api_version key to the
// canonical api-version before manifest decoding.
func normalizeManifestYAML(data []byte) ([]byte, error) {
	var root map[string]any
	if err := yaml.Unmarshal(data, &root); err != nil {
		return data, nil
	}
	if old, ok := root["api_version"]; ok {
		if _, exists := root["api-version"]; !exists {
			root["api-version"] = old
		}
		delete(root, "api_version")
		out, err := yaml.Marshal(root)
		if err != nil {
			return data, nil
		}
		return out, nil
	}
	return data, nil
}

// MigrateManifestFile rewrites the legacy api_version manifest key to the
// canonical api-version while preserving YAML comments and unrelated lines.
// It returns whether the file changed.
func MigrateManifestFile(path string) (bool, error) {
	// #nosec G304 -- manifest path under a validated extension root
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	lower := strings.ToLower(path)
	var out []byte
	if strings.HasSuffix(lower, ".json") {
		normalized, nerr := normalizeManifestJSON(data)
		if nerr != nil {
			return false, nerr
		}
		if bytes.Equal(normalized, data) {
			return false, nil
		}
		out = normalized
	} else {
		lines := strings.Split(string(data), "\n")
		changed := false
		for i, line := range lines {
			trimmed := strings.TrimLeft(line, " \t")
			indent := line[:len(line)-len(trimmed)]
			key, rest, ok := strings.Cut(trimmed, ":")
			if ok && key == "api_version" {
				lines[i] = indent + "api-version:" + rest
				changed = true
			}
		}
		if !changed {
			return false, nil
		}
		out = []byte(strings.Join(lines, "\n"))
	}
	info, _ := os.Stat(path)
	mode := os.FileMode(0o644)
	if info != nil {
		mode = info.Mode().Perm()
	}
	// #nosec G304 G703 -- explicit extension manifest path under a validated root
	return true, os.WriteFile(path, out, mode)
}

// DescriptionText returns a readable description (string or {ru,en}).
func DescriptionText(d any) string {
	switch v := d.(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]any:
		for _, k := range []string{"en", "ru"} {
			if s, ok := v[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	case map[string]string:
		for _, k := range []string{"en", "ru"} {
			if s := strings.TrimSpace(v[k]); s != "" {
				return s
			}
		}
	}
	return ""
}

// Validate checks manifest fields and permission safety (deny-by-default).
func Validate(m Manifest) []Diagnostic {
	var ds []Diagnostic
	if !nameRe.MatchString(m.Name) {
		ds = append(ds, Diagnostic{Field: "name", Message: "name must match [a-z0-9][a-z0-9._-]*"})
	}
	if !semverRe.MatchString(m.Version) {
		ds = append(ds, Diagnostic{Field: "version", Message: "version must be SemVer (X.Y.Z)"})
	}
	if strings.TrimSpace(m.APIVersion) != "1" {
		ds = append(ds, Diagnostic{Field: "api-version", Message: `api-version must be "1"`})
	}
	rt := strings.ToLower(strings.TrimSpace(m.Runtime))
	known := false
	for _, r := range Runtimes() {
		if r == rt {
			known = true
		}
	}
	if !known {
		ds = append(ds, Diagnostic{Field: "runtime", Message: "runtime must be prompt|skill|lua|go|python|mcp"})
	}
	if DescriptionText(m.Description) == "" {
		ds = append(ds, Diagnostic{Field: "description", Message: "description is required (string or {ru,en})"})
	}
	for k, v := range m.Permissions {
		if isWildcard(v) {
			if k == "net" || k == "exec" || k == "secrets" || k == "fs" {
				ds = append(ds, Diagnostic{Field: "permissions." + k, Message: "wildcard '*' permissions are forbidden; list explicit values"})
			}
		}
	}
	if len(m.Logger) > 0 {
		for k, v := range m.Logger {
			s, ok := v.(string)
			switch k {
			case "level":
				s = strings.ToLower(strings.TrimSpace(s))
				if !ok || (s != "info" && s != "warn" && s != "error") {
					ds = append(ds, Diagnostic{Field: "logger.level", Message: "manifest hints allow only info, warn or error; use logger-policy.yaml for debug/trace/flood"})
				}
			case "format":
				s = strings.ToLower(strings.TrimSpace(s))
				if !ok || (s != "logfmt" && s != "json") {
					ds = append(ds, Diagnostic{Field: "logger.format", Message: "logger.format must be logfmt or json"})
				}
			default:
				ds = append(ds, Diagnostic{Field: "logger." + k, Message: "unknown logger hint (allowed: level, format)"})
			}
		}
	}
	if v, ok := m.Permissions["log"]; ok {
		if _, ok := v.(bool); !ok {
			ds = append(ds, Diagnostic{Field: "permissions.log", Message: "expected boolean"})
		}
	}
	if v, ok := m.Permissions["session-state"]; ok {
		if _, ok := v.(bool); !ok {
			ds = append(ds, Diagnostic{Field: "permissions.session-state", Message: "expected boolean"})
		}
	}
	for _, key := range []string{"editor-read", "editor-write", "editor-submit", "session-tasks"} {
		if value, exists := m.Permissions[key]; exists {
			if _, ok := value.(bool); !ok {
				ds = append(ds, Diagnostic{Field: "permissions." + key, Message: "expected boolean"})
			}
		}
	}
	if v, ok := m.Permissions[luaTimerPermission]; ok {
		if _, ok := v.(bool); !ok {
			ds = append(ds, Diagnostic{Field: "permissions." + luaTimerPermission, Message: "expected boolean"})
		}
	}
	if v, ok := m.Permissions[LuaRecoveryPermission]; ok {
		if _, ok := v.(bool); !ok {
			ds = append(ds, Diagnostic{Field: "permissions." + LuaRecoveryPermission, Message: "expected boolean"})
		}
	}
	if v, ok := m.Permissions["net-ask"]; ok {
		if _, ok := v.(bool); !ok {
			ds = append(ds, Diagnostic{Field: "permissions.net-ask", Message: "expected boolean"})
		}
	}
	if v, ok := m.Permissions["providers"]; ok {
		if _, ok := v.(bool); !ok {
			ds = append(ds, Diagnostic{Field: "permissions.providers", Message: "expected boolean"})
		}
	}
	if v, ok := m.Permissions["auth"]; ok {
		if _, isBool := v.(bool); !isBool {
			names := make([]string, 0)
			switch x := v.(type) {
			case string:
				names = append(names, x)
			case []any:
				for _, item := range x {
					s, ok := item.(string)
					if !ok {
						ds = append(ds, Diagnostic{Field: "permissions.auth", Message: "expected boolean or list of provider names"})
						names = nil
						break
					}
					names = append(names, s)
				}
			case []string:
				names = append(names, x...)
			default:
				ds = append(ds, Diagnostic{Field: "permissions.auth", Message: "expected boolean or list of provider names"})
			}
			for _, name := range names {
				name = strings.TrimSpace(name)
				if name == "" || len(name) > 64 || strings.ContainsAny(name, "/ \t\r\n") {
					ds = append(ds, Diagnostic{Field: "permissions.auth", Message: fmt.Sprintf("invalid provider name %q", name)})
				}
			}
		}
	}
	if v, ok := m.Permissions["listen"]; ok {
		if _, isBool := v.(bool); !isBool {
			specs, ok := listenPermissionSpecs(v)
			if !ok {
				ds = append(ds, Diagnostic{Field: "permissions.listen", Message: "expected boolean or list of host:port"})
			} else {
				for _, spec := range specs {
					if !validListenSpec(spec) {
						ds = append(ds, Diagnostic{Field: "permissions.listen", Message: fmt.Sprintf("invalid listen address %q (want host:port)", spec)})
					}
				}
			}
		}
	}
	if v, ok := m.Permissions["db"]; ok {
		if _, ok := v.(bool); !ok {
			ds = append(ds, Diagnostic{Field: "permissions.db", Message: "expected boolean"})
		}
	}
	if v, ok := m.Permissions["index"]; ok {
		if _, ok := v.(bool); !ok {
			ds = append(ds, Diagnostic{Field: "permissions.index", Message: "expected boolean"})
		}
	}
	if _, ok := m.Provides["index"]; ok {
		if granted, _ := m.Permissions["index"].(bool); !granted {
			ds = append(ds, Diagnostic{Field: "permissions.index", Message: `index provider requires "permissions.index: true"`})
		}
		if _, _, err := ManifestIndexDecl(m); err != nil {
			ds = append(ds, Diagnostic{Field: "provides.index", Message: err.Error()})
		}
	}
	if rt == "lua" {
		if err := m.Config.validate(); err != nil {
			ds = append(ds, Diagnostic{Field: "config", Message: err.Error()})
		}
		if v, ok := m.Permissions["settings-write"]; ok {
			if _, ok := v.(bool); !ok {
				ds = append(ds, Diagnostic{Field: "permissions.settings-write", Message: "expected boolean"})
			}
		}
		if stages, ok := m.Permissions["request-append"]; ok && !validAppendStages(stages) {
			ds = append(ds, Diagnostic{Field: "permissions.request-append", Message: "expected a nonempty list of input, context or session_before_compact"})
		}
		if _, ok := luaManifestTimeout(m); !ok {
			ds = append(ds, Diagnostic{Field: "permissions.limits.timeout-seconds", Message: "expected a positive whole number of seconds within the duration range"})
		}
		if _, ok := ManifestDBMaxMB(m); !ok {
			ds = append(ds, Diagnostic{Field: "permissions.limits.db-max-mb", Message: "expected a whole number 1..256"})
		}
	}
	ds = append(ds, validateProvides(m.Provides)...)
	ds = append(ds, validateFlags(m.Flags)...)
	return ds
}

var flagNameRe = regexp.MustCompile(`^--[a-z0-9][a-z0-9-]*$`)

func validateProvides(provides map[string]any) []Diagnostic {
	if len(provides) == 0 {
		return nil
	}
	allowed := map[string]bool{"tools": true, "commands": true, "hooks": true, "providers": true, "renderers": true, "index": true, LuaRecoveryManifestKey: true}
	var ds []Diagnostic
	keys := make([]string, 0, len(provides))
	for k := range provides {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !allowed[key] {
			ds = append(ds, Diagnostic{Field: "provides." + key, Message: "unknown provides key (want tools/commands/hooks/providers/renderers/index)"})
			continue
		}
		v := provides[key]
		if v == nil {
			continue
		}
		switch x := v.(type) {
		case string:
			if strings.TrimSpace(x) == "" {
				ds = append(ds, Diagnostic{Field: "provides." + key, Message: "entry must not be empty"})
			}
		case []any:
			for i, item := range x {
				if strings.TrimSpace(DescriptionText(item)) == "" && strings.TrimSpace(fmt.Sprint(item)) == "" {
					ds = append(ds, Diagnostic{Field: fmt.Sprintf("provides.%s[%d]", key, i), Message: "entry must not be empty"})
				}
			}
		case []string:
			for i, item := range x {
				if strings.TrimSpace(item) == "" {
					ds = append(ds, Diagnostic{Field: fmt.Sprintf("provides.%s[%d]", key, i), Message: "entry must not be empty"})
				}
			}
		case map[string]any:
			// Empty maps are valid (scaffold uses `provides: {}`).
		default:
			ds = append(ds, Diagnostic{Field: "provides." + key, Message: "must be a list, string, or map"})
		}
	}
	return ds
}

func validateFlags(flags []string) []Diagnostic {
	var ds []Diagnostic
	seen := map[string]bool{}
	for i, raw := range flags {
		name := strings.TrimSpace(raw)
		field := fmt.Sprintf("flags[%d]", i)
		if !flagNameRe.MatchString(name) {
			ds = append(ds, Diagnostic{Field: field, Message: "long flag must match --[a-z0-9][a-z0-9-]*"})
			continue
		}
		if seen[name] {
			ds = append(ds, Diagnostic{Field: field, Message: "duplicate flag " + name})
			continue
		}
		seen[name] = true
	}
	return ds
}

func isWildcard(v any) bool {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) == "*"
	case []any:
		for _, item := range x {
			if isWildcard(item) {
				return true
			}
		}
	case []string:
		for _, item := range x {
			if strings.TrimSpace(item) == "*" {
				return true
			}
		}
	}
	return false
}

// Lint validates the manifest and entry file in dir.
func Lint(dir string) (Manifest, []Diagnostic, error) {
	path := ManifestPath(dir)
	if _, err := os.Stat(path); err != nil {
		return Manifest{}, nil, fmt.Errorf("ext: manifest not found in %s", dir)
	}
	m, err := LoadManifest(path)
	if err != nil {
		return Manifest{}, nil, err
	}
	ds := Validate(m)
	if strings.TrimSpace(m.Entry) != "" {
		entry := filepath.Join(dir, filepath.FromSlash(m.Entry))
		if info, err := os.Stat(entry); err != nil || info.IsDir() {
			ds = append(ds, Diagnostic{Field: "entry", Message: "entry file not found: " + m.Entry})
		}
	} else if rt := strings.ToLower(m.Runtime); rt != "" {
		ds = append(ds, Diagnostic{Field: "entry", Message: "entry is required for runtime " + rt})
	}
	return m, ds, nil
}

// New scaffolds a new extension directory with manifest, entry and README.
func New(baseDir, name, runtime string) (string, error) {
	runtime = strings.ToLower(strings.TrimSpace(runtime))
	if runtime == "" {
		runtime = "prompt"
	}
	if !nameRe.MatchString(name) {
		return "", errors.New("ext: invalid extension name (use lowercase letters, digits, . _ -)")
	}
	dir := filepath.Join(baseDir, name)
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("ext: directory already exists: %s", dir)
	}
	// #nosec G301 -- extension scaffold directories are user-authored workspace files (0755)
	if err := os.MkdirAll(dir, extensionDirPerm); err != nil {
		return "", err
	}
	var entry string
	switch runtime {
	case "prompt":
		entry = "prompt.md"
		// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
		_ = os.WriteFile(filepath.Join(dir, entry), []byte("# "+name+" prompt\n\nDescribe the prompt template or instructions for we.\n"), extensionFilePerm)
		// #nosec G301 -- extension scaffold directories are user-authored workspace files (0755)
		_ = os.MkdirAll(filepath.Join(dir, "prompts"), extensionDirPerm)
		// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
		_ = os.WriteFile(filepath.Join(dir, "prompts", "example.md"), []byte("Example prompt template for /example.\n"), extensionFilePerm)
	case "skill":
		entry = "SKILL.md"
		// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
		_ = os.WriteFile(filepath.Join(dir, entry), []byte("---\nname: "+name+"\ndescription: "+name+" skill\n---\n\nInstructions for the skill.\n"), extensionFilePerm)
	case "lua":
		entry = "main.lua"
		lua := `-- File: "main.lua"

---EchoArgs holds the input text.
---@class EchoArgs
---@field text? string Text to echo, empty by default.

---EchoResult identifies the tool and returned text.
---@class EchoResult
---@field tool string Registered tool name.
---@field text string Echoed text.

---Registration lists the extension bindings.
---@class Registration
---@field tools table[] Tool descriptors.
---@field commands string[] No commands.
---@field hooks string[] No hooks.

---Register the echo tool.
---@return Registration Available tools and hooks.
function register()
  return {
    tools = {{
      name = "` + name + `_echo",
      description = "Echo text from a Lua extension",
      schema = {type = "object", properties = {text = {type = "string"}}},
    }},
    commands = {},
    hooks = {},
  }
end

---Echo the supplied text and log the tool name.
---@param name string Registered tool name.
---@param args EchoArgs Input arguments.
---@return EchoResult Tool name and text.
function invoke(name, args)
  log("invoke " .. tostring(name))
  return {tool = name, text = args.text or ""}
end

---Log an event without exposing its payload.
---@param name string Event name.
---@param payload unknown Unused event data.
function event(name, payload)
  log("event: " .. tostring(name))
end

---Log extension shutdown.
function shutdown()
  log("shutdown")
end

-- EOF: "main.lua"
`
		overview := `-- File: "doc.lua"

---# ` + name + `
---
---The echo tool returns the input text. It needs no permissions or persistent state.
---Call the registered tool with a text field, for example {text = "hello"}.

-- EOF: "doc.lua"
`
		tests := `-- File: "main_test.lua"

---Test_Invoke_Echo verifies the registered tool and its default text.
function Test_Invoke_Echo()
  log = function() end
  local name = register().tools[1].name
  assert(invoke(name, {text = "hello"}).text == "hello", "expected echoed text")
  assert(invoke(name, {}).text == "", "expected empty default text")
end

-- EOF: "main_test.lua"
`
		for file, body := range map[string]string{entry: lua, "doc.lua": overview, "main_test.lua": tests} {
			// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
			if err := os.WriteFile(filepath.Join(dir, file), []byte(body), extensionFilePerm); err != nil {
				return "", err
			}
		}
		if err := luadoc.Generate(dir, false); err != nil {
			return "", err
		}
	case "go":
		entry = "main.go"
		goSrc := `// Command main is a minimal we Go extension (JSON-RPC 2.0 over stdio).
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		id := req["id"]
		if len(id) == 0 || string(id) == "null" {
			continue
		}
		var method string
		_ = json.Unmarshal(req["method"], &method)
		var result any = map[string]any{}
		switch method {
		case "initialize":
			result = map[string]any{"name": "` + name + `", "protocol": "we-ext/1"}
		case "register":
			result = map[string]any{
				"tools": []map[string]any{{
					"name":        "` + name + `_echo",
					"description": "Echo text from a Go extension",
					"schema":      map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
				}},
				"commands": []any{}, "hooks": []any{},
			}
		case "invoke":
			var pm map[string]json.RawMessage
			_ = json.Unmarshal(req["params"], &pm)
			var toolName string
			_ = json.Unmarshal(pm["name"], &toolName)
			args := map[string]any{}
			_ = json.Unmarshal(pm["arguments"], &args)
			result = map[string]any{"tool": toolName, "text": args["text"]}
		case "shutdown":
			result = map[string]any{"bye": true}
		}
		_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
		if method == "shutdown" {
			return
		}
	}
	fmt.Fprintln(os.Stderr, "we Go extension: stdin closed")
}
`
		// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
		_ = os.WriteFile(filepath.Join(dir, entry), []byte(goSrc), extensionFilePerm)
		// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
		_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/"+name+"\n\ngo 1.27\n"), extensionFilePerm)
	case "python":
		entry = "main.py"
		py := `#!/usr/bin/env python3
"""Minimal we Python extension (JSON-RPC 2.0 over stdio)."""
import json
import sys


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
        except Exception:
            continue
        if "id" not in req or req.get("id") is None:
            continue
        method = req.get("method", "")
        params = req.get("params") or {}
        if method == "initialize":
            result = {"name": "` + name + `", "protocol": "we-ext/1"}
        elif method == "register":
            result = {
                "tools": [{
                    "name": "` + name + `_echo",
                    "description": "Echo text from a Python extension",
                    "schema": {"type": "object", "properties": {"text": {"type": "string"}}},
                }],
                "commands": [],
                "hooks": [],
            }
        elif method == "invoke":
            result = {"tool": params.get("name"), "text": (params.get("arguments") or {}).get("text", "")}
        elif method == "shutdown":
            result = {"bye": True}
        else:
            result = {}
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": req["id"], "result": result}) + "\n")
        sys.stdout.flush()
        if method == "shutdown":
            break


if __name__ == "__main__":
    main()
`
		// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
		_ = os.WriteFile(filepath.Join(dir, entry), []byte(py), extensionFilePerm)
	case "mcp":
		entry = "mcp.yaml"
		// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
		_ = os.WriteFile(filepath.Join(dir, entry), []byte("servers: {}\n"), extensionFilePerm)
	default:
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("ext: unsupported runtime %q (supported: %s)", runtime, strings.Join(Runtimes(), ", "))
	}
	manifest := fmt.Sprintf("name: %s\nversion: 0.1.0\napi-version: \"1\"\nruntime: %s\ndescription:\n  en: %s extension\n  ru: расширение %s\nentry: %s\npermissions: {}\nprovides: {}\n", name, runtime, name, name, entry)
	// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
	if err := os.WriteFile(filepath.Join(dir, ManifestFileName), []byte(manifest), extensionFilePerm); err != nil {
		return "", err
	}
	if runtime == "lua" {
		return dir, nil
	}
	// #nosec G306 -- extension scaffold files are user-authored source/template files (0644)
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+name+"\n\nRuntime: "+runtime+". Security: permissions are deny-by-default (explicit fs/net/exec/secrets only).\n"), extensionFilePerm)
	return dir, nil
}

// canonicalExtensionDir resolves a directory path for alias deduplication.
func canonicalExtensionDir(dir string) string {
	clean := filepath.Clean(dir)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved
	}
	return clean
}

// List discovers extensions in roots (directories containing manifest.yaml/json).
func List(roots ...string) []Info {
	var out []Info
	seen := map[string]bool{}
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(root, e.Name())
			key := canonicalExtensionDir(dir)
			if seen[key] {
				continue
			}
			mp := ManifestPath(dir)
			if _, err := os.Stat(mp); err != nil {
				continue
			}
			seen[key] = true
			m, ds, err := Lint(dir)
			info := Info{Path: dir, Entry: m.Entry}
			if err != nil {
				info.Name = e.Name()
				info.ErrorText = err.Error()
			} else {
				info.Name = m.Name
				info.Version = m.Version
				info.Runtime = m.Runtime
				info.Valid = len(ds) == 0
				if len(ds) > 0 {
					info.ErrorText = ds[0].Message
				}
			}
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// EOF: "ext.go"
