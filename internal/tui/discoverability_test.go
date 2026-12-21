// File: "discoverability_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/redact"
)

func completionValues(s *session, text string) map[string]bool {
	s.editBuffer = []rune(text)
	s.cursor = len(s.editBuffer)
	s.stopCompletionCycle()
	items := s.computeCompletions()
	out := make(map[string]bool, len(items))
	for _, it := range items {
		out[it.Value] = true
	}
	return out
}

// TestConfigRedactionPolicyScopePickerInteractive covers the canonical TUI
// grammar (BUG 0067): bare `/redaction policy` prints the policy and
// `/redaction policy <ask|mask|send>` opens the interactive scope picker.
func TestConfigRedactionPolicyScopePickerInteractive(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	if out := s.handleCommand("/redaction policy"); !strings.Contains(out, "policy: ask") || s.cfgMenu != nil {
		t.Fatalf("bare /redaction policy = %q menu=%v", out, s.cfgMenu != nil)
	}
	out := s.handleCommand("/redaction policy mask")
	if strings.Contains(out, "error:") {
		t.Fatalf("policy scope picker errored: %q", out)
	}
	if !strings.Contains(out, "[config] Configuration / Redaction / Scope") ||
		!strings.Contains(out, "value>") || !strings.Contains(out, "(1/3)") {
		t.Fatalf("scope picker output = %q", out)
	}
	view := s.configMenuView()
	if view.Path != "config:redaction.scope" || !view.Editing || len(view.Items) != 3 {
		t.Fatalf("scope picker view = %+v", view)
	}
	// TAB/arrows cycle session|project|global without writing yet.
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView().Input; got != "session" {
		t.Fatalf("TAB scope = %q, want session", got)
	}
	if s.redaction.SessionPolicy() != "" || s.cfg.Redaction.EffectivePolicy() != "ask" {
		t.Fatalf("policy applied before Enter: session=%q cfg=%q", s.redaction.SessionPolicy(), s.cfg.Redaction.EffectivePolicy())
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("menu did not close after scope apply")
	}
	if s.redaction.SessionPolicy() != redact.PolicyMask {
		t.Fatalf("session policy = %q, want mask", s.redaction.SessionPolicy())
	}
}

func TestConfigRedactionPolicyScopePickerCancelNoWrite(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	s.handleCommand("/redaction policy send")
	if got := s.configMenuView().Path; got != "config:redaction.scope" {
		t.Fatalf("scope path = %q", got)
	}
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("Esc did not close redaction scope picker")
	}
	if s.redaction.SessionPolicy() != "" || s.cfg.Redaction.EffectivePolicy() != "ask" {
		t.Fatalf("cancel wrote policy: session=%q cfg=%q", s.redaction.SessionPolicy(), s.cfg.Redaction.EffectivePolicy())
	}
}

func TestConfigRedactionPolicySetCompletion(t *testing.T) {
	s := setupTestSession(t)
	for _, want := range []string{"ask", "mask", "send"} {
		if !completionValues(s, "/redaction policy ")[want] {
			t.Errorf("missing policy completion %q: %v", want, completionValues(s, "/redaction policy "))
		}
	}
	for _, want := range []string{"session", "project", "global"} {
		if !completionValues(s, "/redaction policy mask ")[want] {
			t.Errorf("missing scope completion %q: %v", want, completionValues(s, "/redaction policy mask "))
		}
	}
	has := completionValues(s, "/redaction policy ")
	if has["show"] || has["set"] {
		t.Errorf("policy completions must not offer show/set verbs: %v", has)
	}
}

func TestConfigRedactionPolicyScopePickerInteractiveLineMode(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	out := s.handleCommand("/redaction policy mask")
	if !strings.Contains(out, "value>") {
		t.Fatalf("line-mode scope picker = %q", out)
	}
	s.submit(ctx, "tab")
	if got := s.configMenuView().Input; got != "session" {
		t.Fatalf("line-mode TAB scope = %q, want session", got)
	}
	s.submit(ctx, "enter")
	if s.cfgMenu != nil || s.redaction.SessionPolicy() != redact.PolicyMask {
		t.Fatalf("line-mode apply: menu=%v session=%q", s.cfgMenu != nil, s.redaction.SessionPolicy())
	}
}

// TestRedactionPolicyGrammarRejectsVerbs is the BUG 0067 regression: the
// get/set/show verbs MUST NOT be part of the command grammar (SPEC-W
// W-REQ-07, ADR-0034) and are rejected with a canonical hint.
func TestRedactionPolicyGrammarRejectsVerbs(t *testing.T) {
	for _, line := range []string{
		"/redaction policy set",
		"/redaction policy set mask",
		"/redaction policy set mask session",
		"/redaction policy show",
		"/redaction policy get",
	} {
		s := setupTestSession(t)
		out := s.handleCommand(line)
		if !strings.Contains(out, "error:") || !strings.Contains(out, "use: /redaction policy") {
			t.Errorf("%q = %q, want verb rejection with canonical hint", line, out)
		}
		if s.cfgMenu != nil {
			t.Errorf("%q opened a menu instead of failing closed", line)
		}
		if s.redaction.SessionPolicy() != "" || s.cfg.Redaction.EffectivePolicy() != "ask" {
			t.Errorf("%q changed the policy: session=%q cfg=%q", line, s.redaction.SessionPolicy(), s.cfg.Redaction.EffectivePolicy())
		}
	}
}

func TestTUICompletionPathsNoDeadEnds(t *testing.T) {
	// Every token offered by the redaction completion path must either apply
	// immediately or open the next interactive picker (REQ-TUI-037).
	for _, token := range []string{"status", "policy", "reset", "preview"} {
		s := setupTestSession(t)
		out := s.handleCommand("/redaction " + token)
		if strings.Contains(out, "error:") {
			t.Errorf("offered /redaction %s dead-ended: %q", token, out)
		}
		if token == "policy" && s.cfgMenu != nil {
			t.Errorf("bare /redaction policy opened a menu instead of printing: %q", out)
		}
		if token == "preview" && s.cfgMenu == nil {
			t.Errorf("preview did not open text input: %q", out)
		}
	}
	for _, value := range []string{"ask", "mask", "send"} {
		s := setupTestSession(t)
		out := s.handleCommand("/redaction policy " + value)
		if strings.Contains(out, "error:") {
			t.Errorf("offered policy value %s dead-ended: %q", value, out)
			continue
		}
		// An explicit value without a scope opens the scope picker.
		if s.cfgMenu == nil || s.configMenuView().Path != "config:redaction.scope" {
			t.Errorf("policy value %s opened unexpected menu: %+v", value, s.configMenuView())
		}
	}
	for _, scope := range []string{"session", "project", "global"} {
		s := setupTestSession(t)
		out := s.handleCommand("/redaction policy mask " + scope)
		if strings.Contains(out, "error:") || !strings.Contains(out, "redaction policy mask set ("+scope+")") {
			t.Errorf("offered scope %s dead-ended: %q", scope, out)
		}
	}
	for _, scope := range []string{"session", "project", "global", "all"} {
		s := setupTestSession(t)
		out := s.handleCommand("/redaction reset " + scope)
		if strings.Contains(out, "error:") {
			t.Errorf("offered reset scope %s dead-ended: %q", scope, out)
		}
	}
}

// TestFileCommandsRejectGetSetVerbs is the BUG 0067 regression for the TUI
// file commands: get/set verbs are rejected without executing (W-REQ-07).
func TestFileCommandsRejectGetSetVerbs(t *testing.T) {
	for _, cmd := range []string{"/config", "/models", "/keys", "/mcp", "/permissions", "/trust", "/auth"} {
		s := setupTestSession(t)
		for _, line := range []string{cmd + " get theme"} {
			out := s.handleCommand(line)
			if !strings.Contains(out, "verb is not supported") {
				t.Errorf("%q = %q, want verb rejection", line, out)
			}
		}
		if cmd == "/auth" {
			// /auth set is a canonical operation (SPEC-D 2.4c).
			continue
		}
		out := s.handleCommand(cmd + " set theme dark")
		if !strings.Contains(out, "verb is not supported") {
			t.Errorf("%q set = %q, want verb rejection", cmd, out)
		}
	}
	s := setupTestSession(t)
	for _, line := range []string{"/redaction get theme", "/redaction set theme dark"} {
		out := s.handleCommand(line)
		if !strings.Contains(out, "error:") || !strings.Contains(out, "operations: status, policy, reset, preview") {
			t.Errorf("%q = %q, want fail-closed error", line, out)
		}
	}
}

// readTUIStateFile reads one file of the session agent directory (config.yaml,
// mcp.yaml, auth.yaml, ...) so tests can assert that a cancelled picker wrote
// nothing.
func readTUIStateFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(os.Getenv("WE_AGENT_DIR"), name))
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

// TestFileCommandCompletionNeverOffersGetSetVerbs is the DISC-12/DISC-13
// regression (SPEC-W W-REQ-07/W-INV-01, ADR-0034): no per-file command ever
// completes the get/set verbs, and both verbs fail closed with the canonical
// hint without executing.
func TestFileCommandCompletionNeverOffersGetSetVerbs(t *testing.T) {
	for _, cmd := range []string{"/config", "/models", "/keys", "/mcp", "/permissions", "/trust", "/auth", "/redaction"} {
		s := setupTestSession(t)
		for _, text := range []string{cmd + " ", cmd + " g", cmd + " s", cmd + " get ", cmd + " set ", cmd + " theme get ", cmd + " unset g"} {
			if values := completionValues(s, text); values["get"] {
				t.Errorf("%q offers the forbidden get verb: %v", text, values)
			}
		}
		if cmd == "/auth" {
			// /auth set is the canonical credential operation (SPEC-D 2.4c).
			continue
		}
		s = setupTestSession(t)
		for _, text := range []string{cmd + " ", cmd + " s", cmd + " set ", cmd + " theme set "} {
			if values := completionValues(s, text); values["set"] {
				t.Errorf("%q offers the forbidden set verb: %v", text, values)
			}
		}
	}
	for _, cmd := range []string{"/config", "/models", "/keys", "/mcp", "/permissions", "/trust", "/auth"} {
		for _, line := range []string{cmd + " get", cmd + " set", cmd + " get theme", cmd + " set theme dark"} {
			if cmd == "/auth" && strings.HasPrefix(line, "/auth set") {
				// /auth set is canonical; the bare form is covered by DISC-15.
				continue
			}
			s := setupTestSession(t)
			out := s.handleCommand(line)
			if !strings.Contains(out, "error:") || !strings.Contains(out, "verb is not supported") {
				t.Errorf("%q = %q, want fail-closed verb rejection", line, out)
			}
			if !strings.Contains(out, "use "+cmd+" <path> [<value>]") {
				t.Errorf("%q = %q, want canonical form hint", line, out)
			}
			if s.cfgMenu != nil {
				t.Errorf("%q opened a menu instead of failing closed", line)
			}
			if readTUIStateFile(t, "config.yaml") != "" || readTUIStateFile(t, "keybindings.yaml") != "" {
				t.Errorf("%q wrote state files", line)
			}
		}
	}
	for _, line := range []string{"/redaction get", "/redaction set", "/redaction get theme", "/redaction set theme dark"} {
		s := setupTestSession(t)
		out := s.handleCommand(line)
		if !strings.Contains(out, "error:") || !strings.Contains(out, "operations: status, policy, reset, preview") {
			t.Errorf("%q = %q, want fail-closed rejection with the operations hint", line, out)
		}
		if s.cfgMenu != nil {
			t.Errorf("%q opened a menu instead of failing closed", line)
		}
	}
}

// TestConfigUnsetPickerInteractive is the DISC-14 regression: bare
// /config unset opens the interactive picker of unsettable leaves, Enter
// unsets the selected leaf, and Esc cancels without writing.
func TestConfigUnsetPickerInteractive(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	if out := s.handleCommand("/config scroll-lines 4"); strings.Contains(out, "error:") {
		t.Fatalf("/config scroll-lines 4 = %q", out)
	}
	out := s.handleCommand("/config unset")
	if strings.Contains(out, "error:") {
		t.Fatalf("bare /config unset dead-ended: %q", out)
	}
	if s.cfgMenu == nil || !strings.Contains(out, "[config] Configuration (config)") ||
		!strings.Contains(out, "Enter unset") || !strings.Contains(out, "config:scroll-lines") {
		t.Fatalf("bare /config unset view = %q", out)
	}
	// Operations are not offered by the picker.
	for _, it := range s.configMenuView().Items {
		switch it.Value {
		case "show", "validate", "reload", "unset", "get", "set":
			t.Errorf("unset picker offers non-leaf token %q", it.Value)
		}
	}
	// Filter to one leaf, then Enter unsets it.
	for _, r := range "scroll-lines" {
		s.handleKeyName(ctx, string(r), 0, nil)
	}
	if got := s.configMenuView(); len(got.Items) != 1 || got.Items[0].Value != "scroll-lines" {
		t.Fatalf("filtered unset view = %+v", got.Items)
	}
	if out := s.configUnsetMenuEnter(ctx); !strings.Contains(out, "unset: config:scroll-lines") {
		t.Fatalf("Enter on unset leaf = %q", out)
	}
	if s.cfgMenu != nil {
		t.Fatalf("unset picker did not close after Enter")
	}
	if cfg := readTUIStateFile(t, "config.yaml"); strings.Contains(cfg, "scroll-lines: 4") {
		t.Errorf("unset did not reset scroll-lines: %q", cfg)
	}
	// Esc cancels a fresh picker without writing anything.
	s2 := setupTestSession(t)
	if out := s2.handleCommand("/config theme gost"); strings.Contains(out, "error:") {
		t.Fatalf("/config theme gost = %q", out)
	}
	before := readTUIStateFile(t, "config.yaml")
	s2.handleCommand("/config unset")
	s2.handleKeyName(context.Background(), "escape", 0, nil)
	if s2.cfgMenu != nil {
		t.Fatalf("Esc did not close the unset picker")
	}
	if got := readTUIStateFile(t, "config.yaml"); got != before {
		t.Errorf("Esc wrote config.yaml: %q", got)
	}
}

// configUnsetMenuEnter presses Enter in the active config menu and returns
// the text reported to the service transcript.
func (s *session) configUnsetMenuEnter(ctx context.Context) string {
	before := len(s.transcript)
	s.handleConfigMenuKey("enter")
	var b strings.Builder
	for _, line := range s.transcript[before:] {
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

// TestConfigUnsetPickerLineMode covers the line-mode path of the unset
// picker: typing a leaf path unsets it, Esc keeps the menu state clean.
func TestConfigUnsetPickerLineMode(t *testing.T) {
	s := setupTestSession(t)
	if out := s.handleCommand("/config ui.lang ru"); strings.Contains(out, "error:") {
		t.Fatalf("/config ui.lang ru = %q", out)
	}
	if out := s.handleCommand("/config unset"); !strings.Contains(out, "[config] Configuration (config)") {
		t.Fatalf("bare /config unset = %q", out)
	}
	if out := s.handleConfigMenuLine("ui.lang"); !strings.Contains(out, "unset: config:ui.lang") {
		t.Fatalf("line-mode unset = %q", out)
	}
	if s.cfgMenu != nil {
		t.Fatalf("line-mode unset did not close the picker")
	}
	s2 := setupTestSession(t)
	s2.handleCommand("/config unset")
	before := readTUIStateFile(t, "config.yaml")
	if out := s2.handleConfigMenuLine("esc"); !strings.Contains(out, "/config unset cancelled") {
		t.Fatalf("line-mode Esc = %q", out)
	}
	if s2.cfgMenu != nil || readTUIStateFile(t, "config.yaml") != before {
		t.Fatalf("line-mode Esc: menu=%v config=%q", s2.cfgMenu != nil, readTUIStateFile(t, "config.yaml"))
	}
}

// TestConfigUnsetCompletionOnlyUnsettableLeaves is the DISC-14 completion
// regression: /config unset offers exactly the unsettable config.yaml leaves
// and never operations or sections.
func TestConfigUnsetCompletionOnlyUnsettableLeaves(t *testing.T) {
	s := setupTestSession(t)
	values := completionValues(s, "/config unset ")
	keys := config.ConfigOptionKeys()
	if len(values) != len(keys) {
		t.Fatalf("/config unset completions = %d, want %d unsettable leaves", len(values), len(keys))
	}
	for _, key := range keys {
		if !values[key] {
			t.Errorf("/config unset completion missing leaf %q", key)
		}
	}
	for _, forbidden := range []string{"show", "validate", "reload", "unset", "get", "set", "output", "ui", "limits", "redaction", "redaction.policy"} {
		if forbidden == "redaction.policy" {
			continue
		}
		if values[forbidden] {
			t.Errorf("/config unset offers non-leaf or operation %q", forbidden)
		}
	}
	if !values["redaction.policy"] {
		t.Errorf("/config unset must offer redaction.policy: %v", values)
	}
	// Every offered token is executable: no dead completion tokens.
	for _, key := range []string{"theme", "ui.lang", "limits.bash-timeout-ms", "http-proxy"} {
		s := setupTestSession(t)
		if out := s.handleCommand("/config unset " + key); !strings.Contains(out, "unset: config:"+key) {
			t.Errorf("/config unset %s = %q, want unset", key, out)
		}
	}
	// /models unset offers leaves only (never operations or sections).
	if got := completionValues(setupTestSession(t), "/models unset "); got["list"] || got["add"] || got["remove"] || got["providers"] {
		t.Errorf("/models unset offers operations or sections: %v", got)
	}
}

// TestAuthProviderPickerInteractive is the DISC-15 regression: bare
// /auth set|login opens the provider picker and continues to the hidden
// secret input; Esc cancels without writing.
func TestAuthProviderPickerInteractive(t *testing.T) {
	ctx := context.Background()
	for _, op := range []string{"set", "login"} {
		s := setupTestSession(t)
		s.cfg.Providers = map[string]config.Provider{
			"p1":   {API: "openai-completions"},
			"zeta": {API: "openai-completions"},
		}
		out := s.handleCommand("/auth " + op)
		if strings.Contains(out, "error:") {
			t.Fatalf("bare /auth %s dead-ended: %q", op, out)
		}
		if s.cfgMenu == nil || !strings.Contains(out, "[auth] Auth / Provider") || !strings.Contains(out, "(1/2)") {
			t.Fatalf("bare /auth %s view = %q", op, out)
		}
		view := s.configMenuView()
		if len(view.Items) != 2 || view.Items[0].Value != "p1" || view.Items[1].Value != "zeta" {
			t.Fatalf("provider picker items = %+v", view.Items)
		}
		// TAB cycles without writing; Enter continues to the hidden input.
		s.handleKeyName(ctx, "tab", 0, nil)
		if readTUIStateFile(t, "auth.yaml") != "" {
			t.Fatalf("provider picker wrote auth.yaml before Enter")
		}
		s.handleKeyName(ctx, "enter", 0, nil)
		if s.cfgMenu == nil || !s.configMenuView().Sensitive {
			t.Fatalf("provider picker did not continue to the hidden secret input")
		}
		s.handleConfigMenuLine("sk-picker-secret")
		key, err := config.LoadAPIKey(config.DefaultDir(), "p1")
		if err != nil || key != "sk-picker-secret" {
			t.Fatalf("/auth %s stored key = %q err=%v", op, key, err)
		}
	}
	// Esc cancels without writing anything.
	s := setupTestSession(t)
	s.cfg.Providers = map[string]config.Provider{"p1": {API: "openai-completions"}}
	s.handleCommand("/auth set")
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("Esc did not close the provider picker")
	}
	if got := readTUIStateFile(t, "auth.yaml"); got != "" {
		t.Errorf("Esc wrote auth.yaml: %q", got)
	}
	// A provider that is not configured can be typed directly.
	s2 := setupTestSession(t)
	s2.handleCommand("/auth set")
	for _, r := range "typed-provider" {
		s2.handleKeyName(ctx, string(r), 0, nil)
	}
	s2.handleConfigMenuKey("enter")
	if s2.cfgMenu == nil || !s2.configMenuView().Sensitive {
		t.Fatalf("typed provider did not continue to the hidden secret input")
	}
	s2.handleConfigMenuLine("sk-typed-secret")
	if key, err := config.LoadAPIKey(config.DefaultDir(), "typed-provider"); err != nil || key != "sk-typed-secret" {
		t.Fatalf("typed provider stored key = %q err=%v", key, err)
	}
	// Completion after /auth set offers the configured providers only.
	if got := completionValues(setupTestSession(t), "/auth set "); len(got) != 0 {
		t.Errorf("/auth set completions without providers = %v, want none", got)
	}
	// The explicit form keeps working without the picker.
	s3 := setupTestSession(t)
	out := s3.handleCommand("/auth set p1")
	if strings.Contains(out, "error:") || s3.cfgMenu == nil || !s3.configMenuView().Sensitive {
		t.Fatalf("explicit /auth set p1 = %q", out)
	}
}

// TestMCPOperationPickersInteractive is the DISC-16 regression: bare
// /mcp add asks for the server name and endpoint, bare /mcp remove|edit opens
// the existing-server picker, and Esc cancels without writing.
func TestMCPOperationPickersInteractive(t *testing.T) {
	ctx := context.Background()
	s := setupTestSession(t)
	if out := s.handleCommand("/mcp remove"); strings.Contains(out, "error:") || s.cfgMenu != nil ||
		!strings.Contains(out, "/mcp add") {
		t.Fatalf("bare /mcp remove without servers = %q", out)
	}
	out := s.handleCommand("/mcp add")
	if strings.Contains(out, "error:") || s.cfgMenu == nil || !strings.Contains(out, "New server name") {
		t.Fatalf("bare /mcp add = %q", out)
	}
	for _, r := range "demo" {
		s.handleKeyName(ctx, string(r), 0, nil)
	}
	out = s.configUnsetMenuEnter(ctx)
	if !strings.Contains(out, "Server endpoint") {
		t.Fatalf("after server name = %q", out)
	}
	if readTUIStateFile(t, "mcp.yaml") != "" {
		t.Fatalf("mcp add wrote mcp.yaml before the endpoint")
	}
	for _, r := range "https://example.com/mcp" {
		s.handleKeyName(ctx, string(r), 0, nil)
	}
	if out := s.configUnsetMenuEnter(ctx); !strings.Contains(out, "mcp server added: demo") {
		t.Fatalf("mcp add endpoint = %q", out)
	}
	if s.cfgMenu != nil {
		t.Fatalf("mcp add picker did not close")
	}
	if out := s.handleCommand("/mcp list"); !strings.Contains(out, "demo") {
		t.Fatalf("/mcp list after picker add = %q", out)
	}
	// Bare /mcp edit lists the existing servers and Esc cancels.
	before := readTUIStateFile(t, "mcp.yaml")
	out = s.handleCommand("/mcp edit")
	if strings.Contains(out, "error:") || s.cfgMenu == nil || !strings.Contains(out, "demo") {
		t.Fatalf("bare /mcp edit = %q", out)
	}
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.cfgMenu != nil || readTUIStateFile(t, "mcp.yaml") != before {
		t.Fatalf("Esc /mcp edit: menu=%v mcp.yaml=%q", s.cfgMenu != nil, readTUIStateFile(t, "mcp.yaml"))
	}
	// Bare /mcp remove picks the existing server and removes it.
	out = s.handleCommand("/mcp remove")
	if strings.Contains(out, "error:") || s.cfgMenu == nil || !strings.Contains(out, "demo") {
		t.Fatalf("bare /mcp remove = %q", out)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if out := s.configUnsetMenuEnter(ctx); !strings.Contains(out, "mcp server removed: demo") {
		t.Fatalf("mcp remove picker = %q", out)
	}
	if out := s.handleCommand("/mcp list"); strings.Contains(out, "demo") {
		t.Fatalf("/mcp list after picker remove = %q", out)
	}
	// The explicit forms keep working without a picker.
	s2 := setupTestSession(t)
	if out := s2.handleCommand("/mcp add demo --url https://example.com/mcp"); !strings.Contains(out, "mcp server added: demo") {
		t.Fatalf("explicit /mcp add = %q", out)
	}
	if out := s2.handleCommand("/mcp edit demo"); strings.Contains(out, "error:") {
		t.Fatalf("explicit /mcp edit = %q", out)
	}
	if out := s2.handleCommand("/mcp remove demo"); !strings.Contains(out, "mcp server removed: demo") {
		t.Fatalf("explicit /mcp remove = %q", out)
	}
}

// TestPermissionOperationPickersInteractive is the DISC-17 regression: bare
// /permissions allow|deny opens the tool picker and bare /permissions revoke
// opens the existing-rule picker; Esc cancels without writing.
func TestPermissionOperationPickersInteractive(t *testing.T) {
	ctx := context.Background()
	s := setupTestSession(t)
	if out := s.handleCommand("/permissions revoke"); strings.Contains(out, "error:") || s.cfgMenu != nil ||
		!strings.Contains(out, "/permissions list") {
		t.Fatalf("bare /permissions revoke without rules = %q", out)
	}
	out := s.handleCommand("/permissions allow")
	if strings.Contains(out, "error:") || s.cfgMenu == nil || !strings.Contains(out, "(1/10)") {
		t.Fatalf("bare /permissions allow = %q", out)
	}
	view := s.configMenuView()
	if len(view.Items) != 10 || view.Items[0].Value != "read" || view.Items[7].Value != "idx" || view.Items[9].Value != "all" {
		t.Fatalf("permission tool picker items = %+v", view.Items)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if readTUIStateFile(t, "permissions.yaml") != "" {
		t.Fatalf("permission picker wrote permissions.yaml before Enter")
	}
	if out := s.configUnsetMenuEnter(ctx); !strings.Contains(out, "rule added:") || !strings.Contains(out, "read") {
		t.Fatalf("permission allow picker = %q", out)
	}
	if out := s.handleCommand("/permissions list"); !strings.Contains(out, "read") {
		t.Fatalf("/permissions list after picker allow = %q", out)
	}
	// Esc cancels deny without writing.
	before := readTUIStateFile(t, "permissions.yaml")
	if out := s.handleCommand("/permissions deny"); s.cfgMenu == nil {
		t.Fatalf("bare /permissions deny = %q", out)
	}
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.cfgMenu != nil || readTUIStateFile(t, "permissions.yaml") != before {
		t.Fatalf("Esc /permissions deny wrote permissions.yaml")
	}
	// Bare revoke lists the existing rules and revokes the chosen one.
	out = s.handleCommand("/permissions revoke")
	if strings.Contains(out, "error:") || s.cfgMenu == nil || !strings.Contains(out, "read") {
		t.Fatalf("bare /permissions revoke = %q", out)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if out := s.configUnsetMenuEnter(ctx); !strings.Contains(out, "rules removed: 1") {
		t.Fatalf("permissions revoke picker = %q", out)
	}
	if out := s.handleCommand("/permissions list"); strings.Contains(out, "allow read") {
		t.Fatalf("/permissions list after picker revoke = %q", out)
	}
	// The explicit forms keep working without a picker.
	s2 := setupTestSession(t)
	if out := s2.handleCommand("/permissions allow write"); !strings.Contains(out, "rule added:") {
		t.Fatalf("explicit /permissions allow = %q", out)
	}
	if out := s2.handleCommand("/permissions deny bash"); !strings.Contains(out, "rule added:") {
		t.Fatalf("explicit /permissions deny = %q", out)
	}
	if out := s2.handleCommand("/permissions revoke write"); !strings.Contains(out, "rules removed: 1") {
		t.Fatalf("explicit /permissions revoke = %q", out)
	}
}

// EOF: "discoverability_test.go"
