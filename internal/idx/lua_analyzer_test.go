// File: "lua_analyzer_test.go"

package idx

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/ext-idx"
)

func TestLuaAnalyzerHoldout(t *testing.T) {
	sound, err := os.ReadFile("../../e2e/testdata/sound-notify/main.lua")
	if err != nil {
		t.Fatal(err)
	}
	conformance, err := os.ReadFile("../../extensions/conformance/main_test.lua")
	if err != nil {
		t.Fatal(err)
	}
	script, err := idxlua.NewLua()
	if err != nil {
		t.Fatal(err)
	}
	// The first three sets of expected positions come from RS-0060. The
	// remaining expectations are annotated directly against their snippets.
	for _, tc := range []struct {
		name, source string
		partial      bool
		want         []analysisRow
	}{
		{"sound fixture", string(sound), false, []analysisRow{
			{"func", "sound_path", "", 9, 15}, {"func", "server_addr", "", 19, 27},
			{"func", "play", "", 32, 39}, {"func", "register", "", 43, 53},
			{"func", "invoke", "", 59, 67}, {"func", "event", "", 74, 80},
			{"func", "shutdown", "", 84, 85},
		}},
		{"conformance fixture", string(conformance), false, []analysisRow{
			{"func", "Test_Register_Tool", "", 4, 8}, {"func", "Test_Register_Hooks", "", 11, 15},
			{"func", "Test_Event_And_Unknown_Invoke", "", 18, 23},
		}},
		{"score fixture", `local function sum_positive(values)
    local total = 0
    for _, value in ipairs(values) do
        if value > 0 then
            total = total + value
        end
    end
    return total
end
`, false, []analysisRow{{"func", "sum_positive", "", 1, 9}}},
		{"nested scopes", `local
function outer(x,
               ...)
  do
    local function inner() return x end
  end
  repeat
    for i = 1, x do if i == 2 then break elseif i == 3 then x = 0 else x = x - 1 end end
  until x == 0
  return function() while x do return x end end
end
function pkg . Reader : next() end
function pkg.Reader.next() end
function pkg.Reader.next() end`, false, []analysisRow{
			{"func", "outer", "", 1, 11}, {"func", "inner", "outer", 5, 5},
			{"method", "next", "pkg.Reader", 12, 12}, {"func", "next", "pkg.Reader", 13, 13}, {"func", "next", "pkg.Reader", 14, 14},
		}},
		{"literal masks and static imports", strings.ReplaceAll(`#!/usr/bin/lua
--[==[ function Hidden() end ]=]
function StillHidden() end ]==] local function visible()
  local s = "escaped \" end -- function Fake()"
  local t = [==[ ]=] function Fake() end ]==]
  return 'end' .. t .. s
end
local io_mod = require( -- comment
  'app.io')
require [=[app.util]=]; pkg.require('not.a.require'); pkg:require('nope')
require('dynamic' .. suffix); require('also.dynamic', arg)
function require() end`, "\n", "\r\n"), false, []analysisRow{
			{"func", "visible", "", 3, 7}, {"import", "app.io", "", 8, 9},
			{"import", "app.util", "", 10, 10}, {"func", "require", "", 12, 12},
		}},
		{"source is never run", "\uFEFF#!/usr/bin/lua\nerror('must not execute')\nfunction found() end", false,
			[]analysisRow{{"func", "found", "", 3, 3}}},
		{"complete empty", "-- only a comment", false, nil},
		{"partial empty", "local function cut(value,", true, nil},
		{"truncated local initializer", "local function kept() end\nlocal value =", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"repaired local initializer", "local function kept() end\nlocal value = 1", false, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"unclosed block", "function kept() end\nfunction unfinished()\n  if ok then end", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"unclosed comment", "function kept() end\n--[==[\nfunction hidden() end\n]=]", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"unclosed short string", "function kept() end\nlocal text = \"broken\nfunction hidden() end", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"unclosed expression", "function kept() end\nfunction broken() return { end", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"unclosed repeat condition", "function kept() end\nrepeat break until", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"truncated repeat operand", "function kept() end\nrepeat break until x +", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"truncated repeat comparison", "function kept() end\nrepeat break until x >", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"nested repeat missing operand before end", "function kept() end\nfunction broken()\n  repeat break until x +\nend", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"nested repeat with complete comparison", "function kept() end\nfunction valid()\n  repeat break until x > 0\nend", false, []analysisRow{{"func", "kept", "", 1, 1}, {"func", "valid", "", 2, 4}}},
		{"repaired repeat operand", "function kept() end\nrepeat break until x +\n  1.\nfunction after() end", false, []analysisRow{{"func", "kept", "", 1, 1}, {"func", "after", "", 4, 4}}},
		{"confirmed inner range", "local function outer()\nlocal function inner() end", true, []analysisRow{{"func", "inner", "outer", 2, 2}}},
		{"repaired", "function kept() end\nfunction repaired()\n  if ok then end\nend", false, []analysisRow{{"func", "kept", "", 1, 1}, {"func", "repaired", "", 2, 4}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := script.Analyze(t.Context(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeAnalysis(raw, "lua", countLines([]byte(tc.source)), idxlua.MaxReplyBytes, idxlua.MaxRows)
			if err != nil || got.partial != tc.partial || !slices.Equal(got.rows, tc.want) {
				t.Fatalf("got %+v, %v; want partial=%v, rows=%+v", got, err, tc.partial, tc.want)
			}
		})
	}
}

func TestLuaAnalyzerLimits(t *testing.T) {
	script, err := idxlua.NewLua()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if raw, err := script.Analyze(ctx, "function f() end"); !errors.Is(err, context.Canceled) || len(raw) != 0 {
		t.Fatalf("cancelled analysis returned %q, %v", raw, err)
	}
	for _, source := range []string{
		strings.Repeat("function f() end\n", idxlua.MaxRows+1),
		strings.Repeat("do ", 300) + strings.Repeat("end ", 300),
	} {
		if raw, err := script.Analyze(t.Context(), source); err == nil || len(raw) != 0 {
			t.Fatalf("limit failure returned %d bytes, error %v", len(raw), err)
		}
	}
}

// EOF: "lua_analyzer_test.go"
