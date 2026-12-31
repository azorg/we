// File: "discoverability_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/pkg/trust"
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

// TestRedactionFilePathGrammarTUI is the S2 TUI contract (D-130 5.2): the
// /redaction command owns redaction.yaml through projects.<workspace>.policy,
// bare /redaction opens the workspace policy tree (W-REQ-02) and the removed
// markers spelling keeps pointing at the config.yaml leaves.
func TestRedactionFilePathGrammarTUI(t *testing.T) {
	s := setupTestSession(t)
	path := "projects." + s.opts.WorkDir + ".policy"
	if out := s.handleCommand("/redaction " + path + " mask"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "applied: redaction:"+path+"=mask") {
		t.Fatalf("/redaction %s mask = %q", path, out)
	}
	if out := s.handleCommand("/redaction " + path); strings.Contains(out, "error:") ||
		!strings.Contains(out, "redaction:"+path+"=mask") {
		t.Fatalf("/redaction %s = %q", path, out)
	}
	// Space-separated segment spelling normalizes to the same canonical path.
	segment := s.handleCommand("/redaction projects " + s.opts.WorkDir + " policy")
	if strings.Contains(segment, "error:") || !strings.Contains(segment, "redaction:"+path+"=mask") {
		t.Fatalf("segment read = %q", segment)
	}
	if out := s.handleCommand("/redaction projects " + s.opts.WorkDir + " policy send"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "applied: redaction:"+path+"=send") {
		t.Fatalf("segment set = %q", out)
	}

	// Completion offers the concrete workspace leaf, unset and its values.
	root := completionValues(s, "/redaction ")
	for _, want := range []string{"status", "policy", "reset", "preview", "unset", path} {
		if !root[want] {
			t.Errorf("/redaction completion missing %q: %v", want, root)
		}
	}
	if !completionValues(s, "/redaction unset ")[path] {
		t.Errorf("/redaction unset completion missing %q", path)
	}
	for _, want := range []string{"ask", "mask", "send"} {
		if !completionValues(s, "/redaction "+path+" ")[want] {
			t.Errorf("/redaction <path> value completion missing %q", want)
		}
	}

	// Bare /redaction opens the redaction.yaml tree with the workspace leaf.
	out := s.handleCommand("/redaction")
	if s.cfgMenu == nil || !strings.Contains(out, "Redaction (redaction)") ||
		!strings.Contains(out, "redaction:projects") {
		t.Fatalf("bare /redaction = %q menu=%v", out, s.cfgMenu != nil)
	}
	if got := s.handleConfigMenuLine("projects"); !strings.Contains(got, "redaction:projects."+s.opts.WorkDir) {
		t.Errorf("redaction tree projects = %q", got)
	}
	s.closeConfigMenu()

	// Removed marker spellings fail closed with the config.yaml hint.
	for _, tc := range []struct{ token, want string }{
		{"markers", "use: /config redaction.markers.*"},
		{"style", "use: /config redaction.style"},
	} {
		out := s.handleCommand("/redaction " + tc.token)
		if !strings.Contains(out, "error:") || !strings.Contains(out, tc.want) {
			t.Errorf("/redaction %s = %q, want %q", tc.token, out, tc.want)
		}
	}

	// A workspace outside the tree stays addressable, like in the CLI.
	other := "projects./tmp/we-other-workspace.policy"
	if out := s.handleCommand("/redaction " + other + " mask"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "applied: redaction:"+other) {
		t.Fatalf("/redaction %s mask = %q", other, out)
	}
	if out := s.handleCommand("/redaction unset " + other); strings.Contains(out, "error:") ||
		!strings.Contains(out, "unset: redaction:"+other) {
		t.Fatalf("/redaction unset %s = %q", other, out)
	}

	// unset removes the entry and deletes the store when it becomes empty.
	if out := s.handleCommand("/redaction unset " + path); strings.Contains(out, "error:") ||
		!strings.Contains(out, "unset: redaction:"+path) {
		t.Fatalf("/redaction unset %s = %q", path, out)
	}
	if data := readTUIStateFile(t, config.RedactionPolicyFileName); data != "" {
		t.Errorf("redaction.yaml still present after unset: %q", data)
	}
}

// TestConfigModelsAliasRetiredHint is the D-130 5.1 TUI contract: the pi
// alias models is no longer a config.yaml leaf, /config models keeps the
// retired branch hint and /config enabledModels is the canonical path.
func TestConfigModelsAliasRetiredHint(t *testing.T) {
	s := setupTestSession(t)
	out := s.handleCommand("/config models")
	if !strings.Contains(out, "error: /config models: the config branch was removed (ADR-0034)") ||
		!strings.Contains(out, "use /models") {
		t.Fatalf("/config models = %q, want retired branch hint", out)
	}
	if out := s.handleCommand("/config enabled-models local/*"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "applied: config:enabled-models=local/*") {
		t.Fatalf("/config enabledModels = %q", out)
	}
	if out := s.handleCommand("/config enabled-models"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "config:enabled-models=local/*") {
		t.Fatalf("/config enabledModels read = %q", out)
	}
	if got := completionValues(s, "/config "); got["models"] {
		t.Errorf("/config completion still offers the removed models leaf: %v", got)
	}
	if got := completionValues(s, "/config unset "); got["models"] {
		t.Errorf("/config unset completion still offers the removed models leaf: %v", got)
	}
}

// TestConfigUnsetPickerInteractive is the DISC-14 regression: bare
// /config unset opens the interactive picker of unsettable leaves, Enter
// unsets the selected leaf, and Esc cancels without writing.
func TestConfigUnsetPickerInteractive(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	if out := s.handleCommand("/config tps-window-seconds 7"); strings.Contains(out, "error:") {
		t.Fatalf("/config tps-window-seconds 7 = %q", out)
	}
	out := s.handleCommand("/config unset")
	if strings.Contains(out, "error:") {
		t.Fatalf("bare /config unset dead-ended: %q", out)
	}
	if s.cfgMenu == nil || !strings.Contains(out, "[config] Configuration (config)") ||
		!strings.Contains(out, "Enter unset") || !strings.Contains(out, "config:tps-window-seconds") {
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
	for _, r := range "tps-window" {
		s.handleKeyName(ctx, string(r), 0, nil)
	}
	if got := s.configMenuView(); len(got.Items) != 1 || got.Items[0].Value != "tps-window-seconds" {
		t.Fatalf("filtered unset view = %+v", got.Items)
	}
	if out := s.configUnsetMenuEnter(ctx); !strings.Contains(out, "unset: config:tps-window-seconds") {
		t.Fatalf("Enter on unset leaf = %q", out)
	}
	if s.cfgMenu != nil {
		t.Fatalf("unset picker did not close after Enter")
	}
	if cfg := readTUIStateFile(t, "config.yaml"); strings.Contains(cfg, "tps-window-seconds: 7") {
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

func completionList(s *session, text string) []completionItem {
	s.editBuffer = []rune(text)
	s.cursor = len(s.editBuffer)
	s.stopCompletionCycle()
	return s.computeCompletions()
}

func assertNoLiteralTemplateTokens(t *testing.T, label string, items []completionItem) {
	t.Helper()
	forbidden := map[string]bool{
		"<name>": true, "<id>": true, "<provider>": true, "<workspace>": true, "rules[]": true,
	}
	for _, item := range items {
		if forbidden[item.Value] {
			t.Errorf("%s offers literal template token %q", label, item.Value)
		}
		if strings.ContainsAny(item.Value, "<>") || strings.Contains(item.Value, "[]") {
			t.Errorf("%s offers placeholder-like completion %q", label, item.Value)
		}
	}
}

// TestConfigNestedLeafCompletionDottedPath covers S1/INV-CFG-002: every
// nested config.yaml leaf is offered by /config completion as its full dotted
// relative path and accepted by the handler, including space-separated
// segment normalization. Representative roots cover all schema groups.
func TestConfigNestedLeafCompletionDottedPath(t *testing.T) {
	groups := map[string]string{
		"redaction":            "redaction.markers.prefix",
		"limits":               "limits.bash-timeout-ms",
		"retry":                "retry.enabled",
		"provider-auto-resume": "provider-auto-resume.delay",
		"compaction":           "compaction.reserve-tokens",
		"extensions":           "extensions.dir",
		"output":               "output.level",
		"terminal":             "terminal.show-images",
		"timeout":              "timeout.request-ms",
		"branch-summary":       "branch-summary.enabled",
		"paths":                "paths.extension-dir",
		"tools":                "tools.default-tools",
		"images":               "images.auto-resize",
		"markdown":             "markdown.mermaid",
		"ui":                   "ui.lang",
	}
	root := completionValues(setupTestSession(t), "/config ")
	for group, path := range groups {
		if !root[path] {
			t.Errorf("config completion missing dotted path %q for group %q", path, group)
		}
		s := setupTestSession(t)
		dotted := s.handleCommand("/config " + path)
		if strings.Contains(dotted, "error:") || !strings.Contains(dotted, "config:"+path+"=") {
			t.Errorf("/config %s = %q, want readable dotted leaf", path, dotted)
		}
		// Space-separated segment spelling is normalized to the same path.
		segment := s.handleCommand("/config " + strings.ReplaceAll(path, ".", " "))
		if strings.Contains(segment, "error:") || !strings.Contains(segment, "config:"+path+"=") {
			t.Errorf("/config %s = %q, want normalized segment acceptance", strings.ReplaceAll(path, ".", " "), segment)
		}
	}
	tree := config.BuildMenuTree()
	nested := 0
	for _, path := range tree.Paths() {
		if !strings.HasPrefix(path, config.BranchConfig+":") {
			continue
		}
		node, err := tree.Find(path)
		if err != nil || node == nil || node.Kind != menu.KindOption {
			continue
		}
		rel := strings.TrimPrefix(path, config.BranchConfig+":")
		if !strings.Contains(rel, ".") {
			continue
		}
		nested++
		if !root[rel] {
			t.Errorf("/config completion missing nested leaf dotted path %q", rel)
		}
	}
	if nested != 83 {
		t.Errorf("nested config leaves = %d, want 83", nested)
	}
	assertNoLiteralTemplateTokens(t, "/config completion", completionList(setupTestSession(t), "/config "))
}

func TestConfigNestedLeafSegmentSetAndUnset(t *testing.T) {
	s := setupTestSession(t)
	if out := s.handleCommand("/config limits bash-timeout-ms 45000"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "applied: config:limits.bash-timeout-ms=45000") {
		t.Errorf("segment set limits.bash-timeout-ms = %q", out)
	}
	if out := s.handleCommand("/config redaction markers enabled false"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "applied: config:redaction.markers.enabled=false") {
		t.Errorf("segment set redaction.markers.enabled = %q", out)
	}
	if out := s.handleCommand("/config unset limits bash-timeout-ms"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "unset: config:limits.bash-timeout-ms") {
		t.Errorf("segment unset limits.bash-timeout-ms = %q", out)
	}
	if out := s.handleCommand("/config unset redaction markers enabled"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "unset: config:redaction.markers.enabled") {
		t.Errorf("segment unset redaction.markers.enabled = %q", out)
	}
}

func TestConfigUnsetNestedLeafCompletion(t *testing.T) {
	s := setupTestSession(t)
	values := completionValues(s, "/config unset ")
	keys := config.ConfigOptionKeys()
	if len(values) != len(keys) {
		t.Fatalf("/config unset completions = %d, want %d", len(values), len(keys))
	}
	nested := 0
	for _, key := range keys {
		if !values[key] {
			t.Errorf("/config unset completion missing leaf %q", key)
		}
		if strings.Contains(key, ".") {
			nested++
		}
	}
	if nested != 83 {
		t.Errorf("/config unset nested leaves = %d, want 83", nested)
	}
	items := completionList(s, "/config unset ")
	assertNoLiteralTemplateTokens(t, "/config unset completion", items)
	for _, item := range items {
		if item.Value == "show" || item.Value == "validate" || item.Value == "reload" || item.Value == "unset" {
			t.Errorf("/config unset offers non-leaf/operation %q", item.Value)
		}
	}
}

func seededTemplateSession(t *testing.T) (*session, string) {
	t.Helper()
	s := setupTestSession(t)
	providers := map[string]config.Provider{
		"p1": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m1": {Name: "M1"},
		}},
	}
	s.cfg.Providers = providers
	svc := config.NewService(config.DefaultDir())
	if _, err := svc.Update(func(c *config.Config) error {
		c.Providers = map[string]config.Provider{
			"p1": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
				"m1": {Name: "M1"},
			}},
		}
		return nil
	}); err != nil {
		t.Fatalf("seed models config: %v", err)
	}
	if out := s.handleCommand("/mcp add --name srv1 --url https://example.com/mcp"); strings.Contains(out, "error:") {
		t.Fatalf("seed mcp server = %q", out)
	}
	if out := s.handleCommand("/auth entries.p1.key sk-test-secret"); strings.Contains(out, "error:") {
		t.Fatalf("seed auth entry = %q", out)
	}
	// Clear the secret from any transcript output; only the completion path is tested.
	s.transcript = nil
	ws := s.opts.WorkDir
	canon, err := trust.Canonical(ws)
	if err != nil || canon == "" {
		canon = ws
	}
	if out := s.handleCommand("/trust allow " + ws); strings.Contains(out, "error:") {
		t.Fatalf("seed trust decision = %q", out)
	}
	if out := s.handleCommand("/permissions allow read README.md --scope user"); strings.Contains(out, "error:") {
		t.Fatalf("seed user permission rule = %q", out)
	}
	if out := s.handleCommand("/permissions allow read README.md --scope project"); strings.Contains(out, "error:") {
		t.Fatalf("seed project permission rule = %q", out)
	}
	return s, canon
}

func concreteTemplatePath(path, branch, workspace string) string {
	rel := strings.TrimPrefix(path, branch+":")
	switch branch {
	case config.BranchModels:
		rel = strings.ReplaceAll(rel, "<name>", "p1")
		rel = strings.ReplaceAll(rel, "<id>", "m1")
	case config.BranchMCP:
		rel = strings.ReplaceAll(rel, "<name>", "srv1")
	case config.BranchAuth:
		rel = strings.ReplaceAll(rel, "<provider>", "p1")
	case config.BranchTrust, config.BranchPermissions:
		rel = strings.ReplaceAll(rel, "<workspace>", workspace)
	}
	rel = strings.ReplaceAll(rel, "rules[]", "rules[0]")
	return rel
}

// TestTemplateCompletionConcreteInstancesNoLiterals covers the 62 template
// leaves: completion expands them to concrete instances, never emits literal
// <name>/<id>/<provider>/<workspace>/rules[] tokens, and the concrete results
// are accepted by the handler.
func TestTemplateCompletionConcreteInstancesNoLiterals(t *testing.T) {
	s, workspace := seededTemplateSession(t)
	tree := config.BuildMenuTree()
	count := 0
	for _, path := range tree.Paths() {
		node, err := tree.Find(path)
		if err != nil || node == nil || node.Kind != menu.KindOption {
			continue
		}
		if !strings.Contains(path, "<") && !strings.Contains(path, "rules[]") {
			continue
		}
		count++
		branch, _, _ := strings.Cut(path, ":")
		concrete := concreteTemplatePath(path, branch, workspace)
		rootItems := completionList(s, "/"+branch+" ")
		assertNoLiteralTemplateTokens(t, "/"+branch+" completion", rootItems)
		if !completionValues(s, "/"+branch+" ")[concrete] {
			t.Errorf("/%s completion missing concrete instance %q (from %q)", branch, concrete, path)
		}
		out := s.handleCommand("/" + branch + " " + concrete)
		if strings.Contains(out, "error:") {
			t.Errorf("/%s %s = %q, want readable concrete template leaf", branch, concrete, out)
		}
		unsetValues := completionValues(s, "/"+branch+" unset ")
		if !unsetValues[concrete] {
			t.Errorf("/%s unset completion missing concrete instance %q (from %q)", branch, concrete, path)
		}
	}
	if count != 64 {
		t.Errorf("template leaves = %d, want 64", count)
	}
	// Literal template tokens are never offered at any section level.
	for _, text := range []string{
		"/models providers ", "/models providers p1 ", "/models providers p1 models ",
		"/mcp servers ", "/mcp servers srv1 ", "/mcp servers srv1 oauth ",
		"/auth entries ", "/auth entries p1 ",
		"/trust decisions ", "/trust decisions " + workspace + " ",
		"/permissions user ", "/permissions projects ", "/permissions projects " + workspace + " ",
	} {
		assertNoLiteralTemplateTokens(t, text, completionList(s, text))
	}
}

func TestTemplateSectionCompletionConcreteInstances(t *testing.T) {
	s, workspace := seededTemplateSession(t)
	cases := []struct {
		text string
		want string
	}{
		{"/models providers ", "p1"},
		{"/models providers p1 ", "api"},
		{"/models providers p1 models ", "m1"},
		{"/mcp servers ", "srv1"},
		{"/mcp servers srv1 ", "url"},
		{"/mcp servers srv1 oauth ", "client-id"},
		{"/auth entries ", "p1"},
		{"/auth entries p1 ", "key"},
		{"/trust decisions ", workspace + ".decision"},
		{"/trust decisions " + workspace + " ", "decision"},
		{"/permissions user ", "rules[0].tool"},
		{"/permissions projects ", workspace + ".rules[0].tool"},
		{"/permissions projects " + workspace + " ", "rules[0].tool"},
		{"/config redaction ", "markers.prefix"},
		{"/config redaction markers ", "prefix"},
	}
	for _, tc := range cases {
		values := completionValues(s, tc.text)
		if !values[tc.want] {
			t.Errorf("completion after %q missing %q: %v", tc.text, tc.want, values)
		}
	}
}

func TestConfigCompletionChainReachesWorkingLeaf(t *testing.T) {
	s, _ := seededTemplateSession(t)
	// Root offers a dotted enum leaf; its value completion applies cleanly.
	if values := completionValues(s, "/config "); !values["output.level"] {
		t.Fatalf("/config completion missing output.level: %v", values)
	}
	s.editBuffer = []rune("/config output.level ")
	s.cursor = len(s.editBuffer)
	values := completionValues(s, "/config output.level ")
	if !values["verbose"] {
		t.Fatalf("/config output.level value completion missing verbose: %v", values)
	}
	if out := s.handleCommand("/config output.level verbose"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "applied: config:output.level=verbose") {
		t.Fatalf("/config output.level verbose = %q", out)
	}
	// Hierarchical path completion through concrete template instances.
	if out := s.handleCommand("/models providers p1 api"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "models:providers.p1.api=") {
		t.Fatalf("/models providers p1 api = %q", out)
	}
	if out := s.handleCommand("/mcp servers srv1 url"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "mcp:servers.srv1.url=") {
		t.Fatalf("/mcp servers srv1 url = %q", out)
	}
	if out := s.handleCommand("/auth entries p1 key"); strings.Contains(out, "error:") ||
		!strings.Contains(out, "(hidden)") {
		t.Fatalf("/auth entries p1 key = %q", out)
	}
	// Line and fullscreen completion share computeCompletions; the line-mode
	// helper completes a nested dotted continuation and runs cleanly.
	line, _, ok := s.completeLine("/config redaction markers.p", len([]rune("/config redaction markers.p")))
	if !ok || line != "/config redaction markers.prefix" {
		t.Fatalf("line-mode completion = %q ok=%v", line, ok)
	}
	if out := s.handleCommand(line); strings.Contains(out, "error:") ||
		!strings.Contains(out, "config:redaction.markers.prefix=") {
		t.Fatalf("line-mode completed command %q = %q", line, out)
	}
	line2, _, ok := s.completeLine("/models providers p", len([]rune("/models providers p")))
	if !ok || !strings.HasPrefix(line2, "/models providers p1") {
		t.Fatalf("line-mode template completion = %q ok=%v", line2, ok)
	}
	if out := s.handleCommand(line2); strings.Contains(out, "error:") ||
		!strings.Contains(out, "models:providers.p1") {
		t.Fatalf("line-mode template command %q = %q", line2, out)
	}
}

// TestAllOfferedLeafCompletionsAreExecutable asserts the S1 no-dead-end
// contract: every concrete leaf path or instance token offered by completion
// on the seeded configuration is accepted by handleFileCommand without error.
func TestAllOfferedLeafCompletionsAreExecutable(t *testing.T) {
	s, workspace := seededTemplateSession(t)
	branches := []string{
		config.BranchConfig, config.BranchModels, config.BranchKeys,
		config.BranchMCP, config.BranchPermissions, config.BranchTrust, config.BranchAuth,
	}
	checked := 0
	for _, branch := range branches {
		for _, item := range completionList(s, "/"+branch+" ") {
			if item.Value == "unset" {
				continue
			}
			node := nodeForConfigPath(config.BuildMenuTree(), branch+":"+item.Value)
			if node == nil || node.Kind == menu.KindOperation {
				continue
			}
			checked++
			out := s.handleCommand("/" + branch + " " + item.Value)
			if strings.Contains(out, "error:") {
				t.Errorf("/%s %s offered by completion dead-ended: %q", branch, item.Value, out)
			}
		}
	}
	if checked < 260 {
		t.Errorf("executable completion paths checked = %d, want >= 260", checked)
	}
	for _, text := range []string{
		"/config redaction ", "/config limits ", "/config output ",
		"/models providers ", "/models providers p1 ", "/models providers p1 models ",
		"/mcp servers ", "/mcp servers srv1 ", "/mcp servers srv1 oauth ",
		"/auth entries ", "/auth entries p1 ",
		"/trust decisions ", "/trust decisions " + workspace + " ",
		"/permissions user ", "/permissions projects ", "/permissions projects " + workspace + " ",
	} {
		for _, item := range completionList(s, text) {
			out := s.handleCommand(text + item.Value)
			if strings.Contains(out, "error:") {
				t.Errorf("completion after %q offered %q which dead-ended: %q", text, item.Value, out)
			}
		}
	}
}

// TestUnknownTemplateInstancesDoNotOfferDeadEnds: unknown model/mcp instance
// names are not accepted by direct field paths, so completion offers nothing
// there (the add/edit or set/login operation flows provide name input);
// auth/trust providers/workspaces accept new names and still complete fields.
func TestUnknownTemplateInstancesDoNotOfferDeadEnds(t *testing.T) {
	s, _ := seededTemplateSession(t)
	for _, text := range []string{
		"/models providers unknown ",
		"/models providers p1 models unknown ",
		"/mcp servers unknown ",
		"/mcp servers unknown oauth ",
	} {
		items := completionList(s, text)
		assertNoLiteralTemplateTokens(t, text, items)
		if len(items) != 0 {
			t.Errorf("completion after %q for unknown instance = %v, want none", text, items)
		}
	}
	for _, tc := range []struct {
		text string
		want string
	}{
		{"/auth entries newprovider ", "key"},
		{"/trust decisions /tmp/new-workspace ", "decision"},
	} {
		items := completionList(s, tc.text)
		assertNoLiteralTemplateTokens(t, tc.text, items)
		found := false
		for _, item := range items {
			if item.Value == tc.want {
				found = true
			}
		}
		if !found {
			t.Errorf("completion after %q missing %q: %v", tc.text, tc.want, items)
		}
	}
	// The operation name-input flows are always offered at the branch root.
	for _, tc := range []struct{ branch, op string }{
		{config.BranchModels, "add"},
		{config.BranchMCP, "add"},
		{config.BranchAuth, "set"},
		{config.BranchPermissions, "allow"},
	} {
		if !completionValues(s, "/"+tc.branch+" ")[tc.op] {
			t.Errorf("/%s completion missing name-input operation %q", tc.branch, tc.op)
		}
	}
}

// EOF: "discoverability_test.go"
