// File: "web_tools_availability_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
)

// webToolSwitchRegistry returns a builtin registry whose optional web tools
// follow sw on every call (the same shape the TUI executor installs, TD-014).
func webToolSwitchRegistry(sw *tools.WebToolsSwitch) *tools.Registry {
	reg := tools.NewBuiltins()
	reg.SetAvailability(func(name string) (bool, string) {
		for _, optional := range tools.OptionalBuiltinNames() {
			if optional != name {
				continue
			}
			if sw.Enabled() {
				return true, ""
			}
			return false, "web tools are off; use /web on"
		}
		return true, ""
	})
	return reg
}

// toggleToolHandler flips the web-tools switch from inside a tool call, which
// mimics /web on|off typed while the run is Working.
func registerToggleWebTool(reg *tools.Registry, sw *tools.WebToolsSwitch) {
	reg.Register(tools.Tool{
		Name:        "toggle_web",
		Description: "Toggle the web-tools switch for the availability regression.",
		Schema:      map[string]any{"type": "object", "properties": map[string]any{"on": map[string]any{"type": "boolean"}}},
		Handler: func(_ context.Context, _ string, input json.RawMessage, _ tools.Policy) (tools.Result, error) {
			var in struct {
				On bool `json:"on"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return tools.Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
			}
			sw.Set(in.On)
			return tools.Result{Output: "switch updated"}, nil
		},
	})
}

type recordingApprover struct {
	mu   sync.Mutex
	tool []string
}

func (a *recordingApprover) Approve(_ context.Context, req ApprovalRequest) (ApprovalDecision, error) {
	a.mu.Lock()
	a.tool = append(a.tool, req.Tool)
	a.mu.Unlock()
	return ApprovalSession, nil
}

func (a *recordingApprover) saw(tool string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, name := range a.tool {
		if name == tool {
			return true
		}
	}
	return false
}

func requestToolNames(req llm.Request) map[string]bool {
	names := make(map[string]bool, len(req.Tools))
	for _, tool := range req.Tools {
		names[tool.Name] = true
	}
	return names
}

// TestRun_WebToolsToggleAppliesToNextStep is the TD-014 regression: the tool
// set of every model step is evaluated from the mutable switch, so /web on
// adds web_search/web_fetch to the next request, /web off removes them again,
// and a late call to a web tool that was disabled between steps fails closed
// with a clear error and no approval prompt.
func TestRun_WebToolsToggleAppliesToNextStep(t *testing.T) {
	sw := tools.NewWebToolsSwitch(false)
	reg := webToolSwitchRegistry(sw)
	registerToggleWebTool(reg, sw)
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "call_1", Name: "toggle_web", Input: json.RawMessage(`{"on":true}`)}}},
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "call_2", Name: "toggle_web", Input: json.RawMessage(`{"on":false}`)}}},
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "call_3", Name: tools.WebSearchToolName, Input: json.RawMessage(`{"query":"golang"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	approver := &recordingApprover{}
	res, err := Run(context.Background(), Options{
		WorkDir:  t.TempDir(),
		Model:    "m1",
		Mode:     PermissionChat,
		Registry: reg,
		Client:   fc,
		Approver: approver,
	}, "use the web")
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.Text != "done" {
		t.Fatalf("final text = %q, want done", res.Text)
	}
	if len(fc.reqs) != 4 {
		t.Fatalf("requests = %d, want 4", len(fc.reqs))
	}
	step1 := requestToolNames(fc.reqs[0])
	if step1[tools.WebSearchToolName] || step1[tools.WebFetchToolName] {
		t.Fatalf("request 1 offered web tools while off: %v", step1)
	}
	step2 := requestToolNames(fc.reqs[1])
	if !step2[tools.WebSearchToolName] || !step2[tools.WebFetchToolName] {
		t.Fatalf("request 2 missing web tools after /web on: %v", step2)
	}
	step3 := requestToolNames(fc.reqs[2])
	if step3[tools.WebSearchToolName] || step3[tools.WebFetchToolName] {
		t.Fatalf("request 3 still offered web tools after /web off: %v", step3)
	}
	// The tool_result of the late web_search call must carry the fail-closed
	// error, not an approval prompt and not "unknown tool".
	results := fc.reqs[3].Messages[len(fc.reqs[3].Messages)-1].Content.([]llm.ContentBlock)
	if len(results) != 1 || results[0].ToolUseID != "call_3" {
		t.Fatalf("last request tool results = %+v", results)
	}
	if !results[0].IsError || !strings.Contains(results[0].Content, "tool disabled: web_search") ||
		!strings.Contains(results[0].Content, "web tools are off") {
		t.Fatalf("late web_search result = %+v, want fail-closed tool disabled", results[0])
	}
	if approver.saw(tools.WebSearchToolName) {
		t.Fatalf("approver was asked for a disabled web tool: %v", approver.tool)
	}
	if !approver.saw("toggle_web") {
		t.Fatalf("approver did not see the enabled tool: %v", approver.tool)
	}
}

// TestRun_WebToolsEnabledFromStart covers the static path: a registry bound to
// an already-on switch offers web tools from the first request, and a
// mid-run /web off removes them on the following step.
func TestRun_WebToolsEnabledFromStart(t *testing.T) {
	sw := tools.NewWebToolsSwitch(true)
	reg := webToolSwitchRegistry(sw)
	registerToggleWebTool(reg, sw)
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "call_1", Name: "toggle_web", Input: json.RawMessage(`{"on":false}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	if _, err := Run(context.Background(), Options{
		WorkDir: t.TempDir(), Model: "m1", Mode: PermissionFullAccess, Registry: reg, Client: fc,
	}, "web first"); err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(fc.reqs))
	}
	step1 := requestToolNames(fc.reqs[0])
	if !step1[tools.WebSearchToolName] || !step1[tools.WebFetchToolName] {
		t.Fatalf("request 1 missing web tools while on: %v", step1)
	}
	step2 := requestToolNames(fc.reqs[1])
	if step2[tools.WebSearchToolName] || step2[tools.WebFetchToolName] {
		t.Fatalf("request 2 still offered web tools after switch off: %v", step2)
	}
}

// EOF: "web_tools_availability_test.go"
