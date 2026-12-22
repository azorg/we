// File: "web_tools_dynamic_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/tools"
)

// TestWithDynamicWebToolsFollowsSwitch covers the TUI executor registry
// (TD-014, D-158): the optional web tools appear and disappear with the
// switch on every registry call, a disabled tool fails closed with a clear
// error, and CLI-level exclusions still win.
func TestWithDynamicWebToolsFollowsSwitch(t *testing.T) {
	all := tools.NewBuiltins()
	base, err := filterToolRegistry(all, builtinToolNames(), nil, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	webTools := withOptionalWebTools(base, all, nil, nil, false, false)
	sw := tools.NewWebToolsSwitch(false)
	reg := withDynamicWebTools(webTools, sw)
	hasWeb := func(names []string) bool {
		joined := strings.Join(names, ",")
		return strings.Contains(joined, tools.WebSearchToolName) && strings.Contains(joined, tools.WebFetchToolName)
	}
	if hasWeb(reg.SortedNames()) {
		t.Fatalf("web tools offered while the switch is off: %v", reg.SortedNames())
	}
	if _, ok := reg.Get("read"); !ok {
		t.Fatal("dynamic registry lost the static read tool")
	}
	res, err := reg.ExecuteWithPolicy(context.Background(), t.TempDir(), tools.WebSearchToolName,
		json.RawMessage(`{"query":"x"}`), tools.StrictPolicy())
	if err != nil {
		t.Fatalf("execute disabled web_search: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Output, "tool disabled: web_search") {
		t.Fatalf("disabled web_search = %+v, want fail-closed tool disabled", res)
	}
	sw.Set(true)
	if !hasWeb(reg.SortedNames()) {
		t.Fatalf("web tools missing after switch on: %v", reg.SortedNames())
	}
	if _, ok := reg.Get(tools.WebFetchToolName); !ok {
		t.Fatal("Get(web_fetch) false after switch on")
	}
	sw.Set(false)
	if hasWeb(reg.SortedNames()) {
		t.Fatalf("web tools still offered after switch off: %v", reg.SortedNames())
	}
	// The source registry keeps its own tool set: the switch lives in the clone.
	if !hasWeb(webTools.SortedNames()) {
		t.Fatalf("clone mutated the source web registry: %v", webTools.SortedNames())
	}
	// CLI exclusions win over the switch.
	excluded := withOptionalWebTools(base, all, nil, []string{"web_*"}, false, false)
	excludedReg := withDynamicWebTools(excluded, tools.NewWebToolsSwitch(true))
	if hasWeb(excludedReg.SortedNames()) {
		t.Fatalf("excluded web tools offered: %v", excludedReg.SortedNames())
	}
	// A nil switch keeps the static tool set.
	static := withDynamicWebTools(webTools, nil)
	if !hasWeb(static.SortedNames()) {
		t.Fatalf("nil switch dropped the web tools: %v", static.SortedNames())
	}
}

// EOF: "web_tools_dynamic_test.go"
