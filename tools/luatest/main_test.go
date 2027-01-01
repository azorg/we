// File: "main_test.go"

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/pkg/ext"
)

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["manifest.yaml"] = "runtime: lua\nentry: app.lua\n"
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestScaffold(t *testing.T) {
	dir, err := ext.New(t.TempDir(), "sample", "lua")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(dir, &out, time.Second); err != nil {
		t.Fatalf("%v: %s", err, &out)
	}
}

func TestDiscoveryAndIsolation(t *testing.T) {
	dir := fixture(t, map[string]string{
		"app.lua": `assert(next(we) == nil)
local count = 0
function invoke() count = count + 1; return we.stub(count) end
function Test_Not_Entry() error('entry') end`,
		"doc.lua": `error('doc')`,
		"a_test.lua": `-- function Test_Not_Comment() end
local text = 'function Test_Not_String() end'
local function Test_Not_Local() end
if true then function Test_Not_Nested() end end
function we.Test_Not_Field() end
function we:Test_Not_Method() end
assert(not (os or io or debug or package or load or loadfile or dofile or loadstring))
assert(type(require) == 'function', 'sandboxed require missing')
assert(count == nil and invoke)
we.stub = function(n) return n end
function Test_Invoke_First() assert(invoke() == 1) end
function Test_Invoke_Second() assert(invoke() == 1) end`,
		"b_test.lua": `function Test_Stub_Empty() assert(not we.stub) end`,
	})
	var out bytes.Buffer
	if err := run(dir, &out, time.Second); err != nil {
		t.Fatalf("%v: %s", err, &out)
	}
	for _, name := range []string{"Test_Invoke_First", "Test_Invoke_Second", "Test_Stub_Empty"} {
		if !strings.Contains(out.String(), name) {
			t.Fatalf("missing %s: %s", name, &out)
		}
	}
	if strings.Contains(out.String(), "Test_Not_") {
		t.Fatalf("unexpected test: %s", &out)
	}
}

// TestRequireModules verifies that Lua extension tests can require sibling
// modules from the extension directory (SPEC REQ-EXT-075).
func TestRequireModules(t *testing.T) {
	dir := fixture(t, map[string]string{
		"app.lua":      "local store = require(\"store\")\nvalue = store + 1\n",
		"store.lua":    `return 41`,
		"app_test.lua": `function Test_App_Value() assert(value == 42, tostring(value)) end`,
	})
	var out bytes.Buffer
	if err := run(dir, &out, time.Second); err != nil {
		t.Fatalf("%v: %s", err, &out)
	}
	// The entry script itself loads the module, so the module file must be
	// readable. Require of a missing module fails the test run.
	missing := fixture(t, map[string]string{
		"app.lua":      `local x = require("absent")`,
		"app_test.lua": `function Test_App_Value() end`,
	})
	out.Reset()
	if err := run(missing, &out, time.Second); err == nil {
		t.Fatal("require of a missing module must fail")
	}
}

func TestFailures(t *testing.T) {
	const valid = `function Test_App_Run() end`
	for _, tc := range []struct{ name, entry, tests, other, want string }{
		{"none", "", "", "", "no tests"},
		{"duplicate", "", valid, valid, "duplicate"},
		{"syntax", "", "function (", "", "app_test.lua"},
		{"entry", `error('entry failed')`, valid, "", "entry failed"},
		{"assert", "", `function Test_App_Run() assert(false, 'wrong result') end`, "", "wrong result"},
		{"timeout", "", `function Test_App_Run() while true do end end`, "", "timeout"},
		{"init timeout", `while true do end`, valid, "", "timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixture(t, map[string]string{"app.lua": tc.entry, "app_test.lua": tc.tests, "other_test.lua": tc.other})
			var out bytes.Buffer
			err := run(dir, &out, 100*time.Millisecond)
			if err == nil {
				t.Fatal("expected failure")
			}
			msg := out.String() + err.Error()
			if !strings.Contains(msg, tc.want) || (strings.Contains(tc.tests, "Test_App_Run") && (!strings.Contains(msg, "Test_App_Run") || !strings.Contains(msg, "app_test.lua"))) {
				t.Fatalf("unexpected diagnostic: %s", msg)
			}
		})
	}
}

// EOF: "main_test.go"
