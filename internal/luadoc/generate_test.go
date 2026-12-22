// File: "generate_test.go"

package luadoc_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/luadoc"
	"github.com/azorg/we/pkg/ext"
)

func TestGenerate(t *testing.T) {
	d, err := ext.New(t.TempDir(), "example", "lua")
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want bool) {
		t.Helper()
		if err := luadoc.Generate(d, true); (err == nil) != want {
			t.Fatalf("check: %v, want success %v", err, want)
		}
	}
	check(true)
	write("main_test.lua", "invalid Lua")
	check(true)
	for _, name := range []string{"README.txt", "README.md"} {
		write(name, "stale")
		check(false)
		check(false)
		if err := luadoc.Generate(d, false); err != nil {
			t.Fatal(err)
		}
	}
	const src = `-- File: "main.lua"

---Text containing fake annotations.
---@type string
local text = [=[
---@class Fake
]=]

---Echo the input.
---@param x string Input.
---@return string Output.
function echo(x) return x end
error("never execute")

-- EOF: "main.lua"
`
	write("main.lua", src)
	if err := luadoc.Generate(d, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"README.txt", "README.md"} {
		b, err := os.ReadFile(filepath.Join(d, name))
		if err != nil || strings.Contains(string(b), "Fake") || !strings.Contains(string(b), "echo(x)") {
			t.Fatalf("%s: %s %v", name, b, err)
		}
	}
	for _, bad := range []string{"---Text", "---@type string", "---@param x", "---@return string", "-- EOF:"} {
		write("main.lua", strings.Replace(src, bad, "--", 1))
		if luadoc.Generate(d, false) == nil {
			t.Errorf("accepted missing %s", bad)
		}
	}
	write("main.lua", src)
	write("doc.lua", "-- File: \"doc.lua\"\n\n---Overview\nreturn {}\n\n-- EOF: \"doc.lua\"\n")
	if luadoc.Generate(d, false) == nil {
		t.Error("accepted executable doc.lua")
	}
}

func TestGenerateMultilineDocOverview(t *testing.T) {
	d, err := ext.New(t.TempDir(), "example", "lua")
	if err != nil {
		t.Fatal(err)
	}
	doc := `-- File: "doc.lua"

--[[
Line one of the overview.

Line two.
]]

--[=[Second block.]=]

-- EOF: "doc.lua"
`
	if err := os.WriteFile(filepath.Join(d, "doc.lua"), []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	if err := luadoc.Generate(d, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"README.txt", "README.md"} {
		b, err := os.ReadFile(filepath.Join(d, name))
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, want := range []string{"Line one of the overview.", "Line two.", "Second block."} {
			if !strings.Contains(s, want) {
				t.Errorf("%s missing %q:\n%s", name, want, s)
			}
		}
		if strings.Contains(s, "--[[") || strings.Contains(s, "]=]") {
			t.Errorf("%s leaks long comment delimiters:\n%s", name, s)
		}
	}
	if err := luadoc.Generate(d, true); err != nil {
		t.Fatalf("check after generate: %v", err)
	}
	bad := `-- File: "doc.lua"

--[[
Overview
]]
local x = 1

-- EOF: "doc.lua"
`
	if err := os.WriteFile(filepath.Join(d, "doc.lua"), []byte(bad), 0600); err != nil {
		t.Fatal(err)
	}
	if err := luadoc.Generate(d, false); err == nil {
		t.Error("accepted executable doc.lua after long comment")
	}
	badTail := "-- File: \"doc.lua\"\n\n--[[Overview]] local x = 1\n\n-- EOF: \"doc.lua\"\n"
	if err := os.WriteFile(filepath.Join(d, "doc.lua"), []byte(badTail), 0600); err != nil {
		t.Fatal(err)
	}
	if err := luadoc.Generate(d, false); err == nil {
		t.Error("accepted code after closing long comment delimiter")
	}
}

// EOF: "generate_test.go"
