// File: "lua_logger.go"

package ext

import (
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
)

var logFieldKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)

// loggerTable exposes structured logging methods (flood..error) to Lua.
func (r *LuaRuntime) loggerTable() *lua.LTable {
	L := r.L
	t := L.NewTable()
	for _, level := range []string{"flood", "trace", "debug", "info", "warn", "error"} {
		lvl := level
		t.RawSetString(lvl, L.NewFunction(func(L *lua.LState) int {
			if r.man.Permissions["log"] != true {
				L.RaiseError("permission denied: logger")
				return 0
			}
			if r.opts.Capabilities.Log == nil {
				L.RaiseError("logger unavailable")
				return 0
			}
			msgValue, ok := L.Get(1).(lua.LString)
			if !ok {
				L.RaiseError("logger: message must be a string")
				return 0
			}
			msg := string(msgValue)
			if !utf8.ValidString(msg) || strings.TrimSpace(msg) == "" || len(msg) > DefaultMaxLogMessageBytes {
				L.RaiseError("logger: invalid message")
				return 0
			}
			if L.GetTop() > 2 {
				L.RaiseError("logger: too many arguments")
				return 0
			}
			fields := map[string]any{}
			if v := L.Get(2); v != nil && v != lua.LNil {
				tbl, ok := v.(*lua.LTable)
				if !ok {
					L.RaiseError("logger: fields must be a table")
					return 0
				}
				var bad string
				tbl.ForEach(func(k, val lua.LValue) {
					if bad != "" {
						return
					}
					key, ok := k.(lua.LString)
					if !ok || !logFieldKeyRe.MatchString(string(key)) {
						bad = "invalid field name"
						return
					}
					name := string(key)
					if _, exists := fields[name]; exists {
						bad = "duplicate field"
						return
					}
					switch x := val.(type) {
					case lua.LString:
						s := string(x)
						if !utf8.ValidString(s) || len(s) > DefaultMaxLogFieldValueBytes {
							bad = "field value too large or invalid"
							return
						}
						fields[name] = s
					case lua.LNumber:
						f := float64(x)
						if math.IsNaN(f) || math.IsInf(f, 0) {
							bad = "invalid number"
							return
						}
						fields[name] = f
					case lua.LBool:
						fields[name] = bool(x)
					default:
						bad = "field values must be scalars"
						return
					}
					if len(fields) > DefaultMaxLogFields {
						bad = "too many fields"
					}
				})
				if bad != "" {
					L.RaiseError("logger: %s", bad)
					return 0
				}
			}
			delete(fields, "_we_request_id")
			delete(fields, "_we_route")
			if r.requestID != "" {
				fields["_we_request_id"] = r.requestID
			}
			if r.route != "" {
				fields["_we_route"] = r.route
			}
			if err := r.opts.Capabilities.Log(lvl, msg, fields); err != nil {
				L.RaiseError("logger: %v", err)
				return 0
			}
			return 0
		}))
	}
	return t
}

// EOF: "lua_logger.go"
