// File: "settings.go"

package ext

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
)

// SettingSchema describes a flat set of scalar extension options.
type SettingSchema map[string]map[string]any

// Check JSON keys before decoding maps: encoding/json normally keeps the last value.
func checkJSONKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var walk func() error
	walk = func() error {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		if tok != json.Delim('{') && tok != json.Delim('[') {
			return nil
		}
		seen := map[string]bool{}
		for dec.More() {
			if tok == json.Delim('{') {
				k, err := dec.Token()
				if err != nil {
					return err
				}
				name, ok := k.(string)
				if !ok || seen[name] {
					return errors.New("invalid or duplicate JSON key")
				}
				seen[name] = true
			}
			if err := walk(); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	}
	return walk()
}

func settingNumber(v any) (float64, bool) {
	var n float64
	switch x := v.(type) {
	case int:
		n = float64(x)
	case int64:
		n = float64(x)
	case uint64:
		n = float64(x)
	case float64:
		n = x
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0) && (math.Trunc(n) != n || math.Abs(n) <= maxSettingInteger)
}

func scalar(rule map[string]any, v any) (any, bool) {
	switch rule["type"] {
	case "string":
		s, ok := v.(string)
		return s, ok && utf8.ValidString(s)
	case "boolean":
		b, ok := v.(bool)
		return b, ok
	case "number", "integer":
		n, ok := settingNumber(v)
		if !ok || rule["type"] == "integer" && math.Trunc(n) != n {
			return nil, false
		}
		for _, key := range []string{"minimum", "maximum"} {
			if raw, set := rule[key]; set {
				bound, ok := settingNumber(raw)
				if !ok || key == "minimum" && n < bound || key == "maximum" && n > bound {
					return nil, false
				}
			}
		}
		return n, true
	}
	return nil, false
}

func (schema SettingSchema) validate() error {
	for key, rule := range schema {
		bad := fmt.Errorf("invalid setting definition: %q", key)
		if !nameRe.MatchString(key) {
			return bad
		}
		for field, v := range rule {
			switch field {
			case "type", "default", "enum":
			case "description":
				if _, ok := v.(string); !ok {
					return bad
				}
			case "minimum", "maximum":
				if rule["type"] != "number" && rule["type"] != "integer" {
					return bad
				}
			default:
				return bad
			}
		}
		if raw, exists := rule["enum"]; exists {
			values, ok := raw.([]any)
			if !ok || len(values) == 0 {
				return bad
			}
			seen := map[any]bool{}
			for _, v := range values {
				n, ok := scalar(rule, v)
				if !ok || seen[n] {
					return bad
				}
				seen[n] = true
			}
		}
		if _, err := schema.value(key, rule["default"]); err != nil {
			return bad
		}
	}
	return nil
}

func (schema SettingSchema) value(key string, v any) (any, error) {
	rule, ok := schema[key]
	if !ok {
		return nil, fmt.Errorf("unknown setting %q", key)
	}
	normalized, ok := scalar(rule, v)
	if values, exists := rule["enum"].([]any); exists && ok {
		ok = slices.ContainsFunc(values, func(item any) bool { n, _ := scalar(rule, item); return n == normalized })
	}
	if !ok {
		return nil, fmt.Errorf("invalid value for setting %q", key)
	}
	return normalized, nil
}

// Parse converts a command argument without coercing strings or booleans.
func (schema SettingSchema) Parse(key, text string) (any, error) {
	var v any = text
	switch schema[key]["type"] {
	case "boolean":
		if text == "true" || text == "false" {
			v = text == "true"
		}
	case "integer", "number":
		if json.Valid([]byte(text)) && strings.TrimSpace(text) == text {
			if n, err := strconv.ParseFloat(text, 64); err == nil {
				v = n
			}
		}
	}
	return schema.value(key, v)
}

func (r *LuaRuntime) settingsTable() *lua.LTable {
	L := r.L
	schema := r.man.Config
	t := L.NewTable()
	setLuaFields(t, map[string]lua.LValue{
		"schema": L.NewFunction(func(L *lua.LState) int {
			out := L.NewTable()
			for key, rule := range schema {
				out.RawSetString(key, goToLua(L, rule, 0))
			}
			L.Push(out)
			return 1
		}),
		"get": L.NewFunction(func(L *lua.LState) int {
			key := L.CheckString(1)
			v, source, err := r.settings.Get(key)
			if err != nil {
				L.RaiseError("settings.get: %v", err)
				return 0
			}
			L.Push(goToLua(L, v, 0))
			L.Push(lua.LString(source))
			return 2
		}),
		"set": L.NewFunction(func(L *lua.LState) int {
			if r.man.Permissions["settings-write"] != true {
				L.RaiseError("permission denied: settings.set")
				return 0
			}
			key := L.CheckString(1)
			v := L.Get(2)
			switch v.Type() {
			case lua.LTString, lua.LTNumber, lua.LTBool:
			default:
				L.RaiseError("settings.set: expected scalar")
				return 0
			}
			if err := r.settings.Set(key, luaToGo(v, 0)); err != nil {
				L.RaiseError("settings.set: %v", err)
				return 0
			}
			L.Push(lua.LTrue)
			return 1
		}),
	})
	return t
}

// EOF: "settings.go"
