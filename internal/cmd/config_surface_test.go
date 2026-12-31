// File: "config_surface_test.go"

package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
)

type scriptConfigKeys struct {
	keys     []string
	pos      int
	secrets  []string
	secretAt int
	prompts  []string
}

func (s *scriptConfigKeys) Next() (string, error) {
	if s.pos >= len(s.keys) {
		return "", io.EOF
	}
	key := s.keys[s.pos]
	s.pos++
	return key, nil
}

func (s *scriptConfigKeys) ReadSecret(prompt string) (string, error) {
	s.prompts = append(s.prompts, prompt)
	if s.secretAt >= len(s.secrets) {
		return "", io.EOF
	}
	secret := s.secrets[s.secretAt]
	s.secretAt++
	return secret, nil
}

func (s *scriptConfigKeys) Close()            {}
func (s *scriptConfigKeys) Interactive() bool { return false }

func TestConfigTreeInteractiveSessionFilteringAndHiddenSecret(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	svc := config.NewService(dir)

	// TAB / Shift+Tab cycle the root branches and render (i/N) with the selection.
	var out, errOut bytes.Buffer
	kr := &scriptConfigKeys{keys: []string{"tab", "tab", "shift+tab", "ctrl+c"}}
	code := runConfigTreeWithKeys(IO{Stdout: &out, Stderr: &errOut}, svc, "", kr)
	if code != 0 || !strings.Contains(out.String(), "> (1/7) Configuration") ||
		!strings.Contains(out.String(), "> (2/7) Models") || !strings.Contains(out.String(), "config cancelled") {
		t.Fatalf("root cycle: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	// Typing filters children; Enter descends, Esc backs up.
	out.Reset()
	errOut.Reset()
	kr = &scriptConfigKeys{keys: []string{"k", "e", "y", "s", "enter", "escape", "ctrl+c"}}
	code = runConfigTreeWithKeys(IO{Stdout: &out, Stderr: &errOut}, svc, "", kr)
	if code != 0 || !strings.Contains(out.String(), "Keybindings") || !strings.Contains(out.String(), "[keys]") {
		t.Fatalf("filter/navigation: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	// Navigating to a secret leaf prompts hidden input, stores the credential
	// and never renders or echoes the secret value.
	secret := "tree-hidden-secret-123456"
	out.Reset()
	errOut.Reset()
	kr = &scriptConfigKeys{
		keys:    []string{"e", "n", "t", "r", "i", "e", "s", "enter", "enter", "k", "e", "y", "tab", "tab", "enter", "ctrl+c"},
		secrets: []string{secret},
	}
	code = runConfigTreeWithKeys(IO{Stdout: &out, Stderr: &errOut}, svc, config.BranchAuth, kr)
	if code != 0 {
		t.Fatalf("secret tree flow: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if strings.Contains(out.String(), secret) || strings.Contains(errOut.String(), secret) {
		t.Fatalf("secret leaked in tree output: out=%q err=%q", out.String(), errOut.String())
	}
	if len(kr.prompts) != 1 || !strings.Contains(kr.prompts[0], "input hidden") {
		t.Fatalf("secret prompt = %v", kr.prompts)
	}
	got, err := config.LoadAPIKey(dir, "<provider>")
	if err != nil || got != secret {
		t.Fatalf("stored tree secret = %q err=%v", got, err)
	}
	if info, err := os.Stat(config.AuthPath(dir)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("auth file mode = %v err=%v", info, err)
	}
}

func TestConfigImplicitBranchTreeAndEscCancelNoWrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	svc := config.NewService(dir)

	// Bare `we config` enters the implicit config.yaml branch (67 children);
	// Esc at that branch root closes the menu instead of exposing the service
	// root with seven file branches, and writes nothing.
	var out, errOut bytes.Buffer
	kr := &scriptConfigKeys{keys: []string{"escape"}}
	code := runConfigTreeWithKeys(IO{Stdout: &out, Stderr: &errOut}, svc, config.BranchConfig, kr)
	if code != 0 {
		t.Fatalf("implicit branch escape: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	text := out.String()
	if !strings.Contains(text, "Configuration  [config]") || !strings.Contains(text, "(1/67) Show configuration") ||
		!strings.Contains(text, "Provider auto-resume") || !strings.Contains(text, "Index - workspace index providers") ||
		!strings.Contains(text, "(67/67) Limits") {
		t.Fatalf("implicit config branch tree missing expected children: %q", text)
	}
	if !strings.Contains(text, "config cancelled") {
		t.Fatalf("Esc at implicit branch root did not cancel: %q", text)
	}
	for _, old := range []string{"(7/7) Auth", "root  [config]", "> (1/7) Configuration"} {
		if strings.Contains(text, old) {
			t.Fatalf("Esc exposed service root %q: %q", old, text)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("Esc at branch root wrote config.yaml: %v", err)
	}
}

func TestConfigValueTabCompletesWithoutCycling(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	src := config.NewMenuSource(config.NewService(dir))
	tree := config.BuildMenuTree()
	for _, tc := range []struct{ input, keys, want string }{
		{"", "tab tab", ""}, {"o", "tab tab", "one-"}, {"da", "tab tab", "dark"},
		{"dark", "tab tab", "dark"}, {"unknown", "tab tab", "unknown"},
		{"da", "down", "da"}, {"o", "up shift+tab", "o"}, {"o", "down escape", "o"},
		{"da", "pagedown", "da"}, {"da", "pageup", "da"}, {"d", "down a tab", "dark"},
	} {
		session, err := menu.NewSession(tree, src)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := session.Goto("config:theme"); err != nil {
			t.Fatal(err)
		}
		if _, err := session.Enter(); err != nil {
			t.Fatal(err)
		}
		kr := &scriptConfigKeys{keys: append(strings.Fields(tc.keys), "enter")}
		got, cancelled, err := runConfigValueSessionWithKeys(IO{}, session, session.Input(tc.input), kr)
		if err != nil || cancelled || got != tc.want {
			t.Errorf("%s on %q = %q cancelled=%v err=%v, want %q", tc.keys, tc.input, got, cancelled, err, tc.want)
		}
	}
}

func TestConfigValueInteractiveArrowCycleAndCancel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	src := config.NewMenuSource(config.NewService(dir))
	tree := config.BuildMenuTree()
	session, err := menu.NewSession(tree, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Goto("config:theme"); err != nil {
		t.Fatal(err)
	}
	view, err := session.Enter()
	if err != nil || !view.Editing {
		t.Fatalf("enter theme = %+v err=%v", view, err)
	}
	choices, err := src.Choices("config:theme")
	if err != nil || len(choices) < 2 {
		t.Fatalf("theme choices = %v err=%v", choices, err)
	}
	current, _ := src.Get("config:theme")
	idx := -1
	for i, c := range choices {
		if c.Value == current {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("current theme %q not in choices", current)
	}
	want := choices[(idx+1)%len(choices)].Value
	var out, errOut bytes.Buffer
	kr := &scriptConfigKeys{keys: []string{"down", "tab", "tab", "enter"}}
	value, cancelled, err := runConfigValueSessionWithKeys(IO{Stdout: &out, Stderr: &errOut}, session, view, kr)
	if err != nil || cancelled || value != want {
		t.Fatalf("value session = %q cancelled=%v err=%v want=%q out=%q", value, cancelled, err, want, out.String())
	}
	if got, _ := src.Get("config:theme"); got != current {
		t.Fatalf("interactive value capture wrote theme = %q", got)
	}
	if !strings.Contains(out.String(), want) && !strings.Contains(out.String(), current) {
		t.Errorf("value session output missing choices: %q", out.String())
	}

	// Esc cancels without changing the value.
	session, _ = menu.NewSession(tree, src)
	if _, err := session.Goto("config:theme"); err != nil {
		t.Fatal(err)
	}
	view, err = session.Enter()
	if err != nil {
		t.Fatal(err)
	}
	kr = &scriptConfigKeys{keys: []string{"escape"}}
	value, cancelled, err = runConfigValueSessionWithKeys(IO{Stdout: &out, Stderr: &errOut}, session, view, kr)
	if err != nil || !cancelled || value != "" {
		t.Fatalf("cancel = %q cancelled=%v err=%v", value, cancelled, err)
	}
	if got, _ := src.Get("config:theme"); got != current {
		t.Fatalf("cancel changed theme = %q", got)
	}
}

func TestConfigBranchParityAndSecretNonLeak(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_SESSION_DIR", "")

	// config branch canonical leaf and show/validate.
	if code, _, errOut := runMainWithIO(t, "", "config", "theme", "gost"); code != 0 {
		t.Fatalf("set config:theme: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "config", "theme"); code != 0 || strings.TrimSpace(out) != "gost" {
		t.Fatalf("get config:theme: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "config", "show", "config"); code != 0 || !strings.Contains(out, "theme: gost") {
		t.Fatalf("show config branch: code=%d out=%q err=%q", code, out, errOut)
	}

	// models branch operations and dynamic canonical fields.
	if code, _, errOut := runMainWithIO(t, "", "models", "provider", "add", "local", "--api", "ollama", "--base-url", "http://127.0.0.1:11434"); code != 0 {
		t.Fatalf("provider add: %s", errOut)
	}
	if code, _, errOut := runMainWithIO(t, "", "models", "model", "add", "local", "m1", "--tools"); code != 0 {
		t.Fatalf("model add: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "models", "providers.local.base-url"); code != 0 || strings.TrimSpace(out) != "http://127.0.0.1:11434" {
		t.Fatalf("get provider base-url: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, _, errOut := runMainWithIO(t, "", "models", "providers.local.models.m1.context-window", "130K"); code != 0 {
		t.Fatalf("set dynamic model field: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "models", "providers.local.models.m1.context-window"); code != 0 || strings.TrimSpace(out) != "130000" {
		t.Fatalf("get dynamic model field: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, _, errOut := runMainWithIO(t, "", "models", "default-model", "local/m1"); code != 0 {
		t.Fatalf("set default-model: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "models", "list", "--json"); code != 0 || !strings.Contains(out, "local/m1") {
		t.Fatalf("models list: code=%d out=%q err=%q", code, out, errOut)
	}

	// keys branch.
	if code, _, errOut := runMainWithIO(t, "", "keys", "app.model.select", "Ctrl+L, Alt+X"); code != 0 {
		t.Fatalf("keys set: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "keys", "app.model.select"); code != 0 || !strings.Contains(out, "ctrl+l") || !strings.Contains(out, "alt+x") {
		t.Fatalf("keys get: code=%d out=%q err=%q", code, out, errOut)
	}

	// mcp branch and canonical fields.
	if code, _, errOut := runMainWithIO(t, "", "mcp", "add", "srv1", "--url", "https://mcp.example/v1", "--header", "Authorization=Bearer mcp-secret"); code != 0 {
		t.Fatalf("mcp add: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "mcp", "servers.srv1.url"); code != 0 || strings.TrimSpace(out) != "https://mcp.example/v1" {
		t.Fatalf("mcp get url: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "mcp", "servers.srv1.headers"); code != 0 || strings.Contains(out, "mcp-secret") {
		t.Fatalf("mcp headers get leaked or failed: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, _, errOut := runMainWithIO(t, "", "mcp", "servers.srv1.exposure", "deferred"); code != 0 {
		t.Fatalf("mcp set exposure: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "mcp", "list"); code != 0 || !strings.Contains(out, "srv1") || strings.Contains(out, "mcp-secret") {
		t.Fatalf("mcp list: code=%d out=%q err=%q", code, out, errOut)
	}

	// permissions branch and canonical rule path.
	if code, _, errOut := runMainWithIO(t, "", "permissions", "allow", "read", "README.md", "--scope", "user", "--project", ws); code != 0 {
		t.Fatalf("permissions allow: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "permissions", "user.rules[0].effect"); code != 0 || strings.TrimSpace(out) != "allow" {
		t.Fatalf("permissions get rule effect: code=%d out=%q err=%q", code, out, errOut)
	}

	// trust branch and canonical decision path.
	if code, _, errOut := runMainWithIO(t, "", "trust", "allow", ws); code != 0 {
		t.Fatalf("trust allow: %s", errOut)
	}
	trustPath := "decisions." + ws + ".decision"
	if code, out, errOut := runMainWithIO(t, "", "trust", trustPath); code != 0 || strings.TrimSpace(out) != "trusted" {
		t.Fatalf("trust get: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, _, errOut := runMainWithIO(t, "", "trust", trustPath, "denied"); code != 0 {
		t.Fatalf("trust set: %s", errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "trust", trustPath); code != 0 || strings.TrimSpace(out) != "denied" {
		t.Fatalf("trust get after set: code=%d out=%q err=%q", code, out, errOut)
	}

	// auth branch and secret leaf never printed by set/get/show/status.
	secret := "config-secret-value-987654"
	code, out, errOut := runMainWithIO(t, "", "auth", "entries.testprov.key", secret)
	if code != 0 {
		t.Fatalf("auth secret set: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, secret) || strings.Contains(errOut, secret) {
		t.Fatalf("auth set leaked secret: out=%q err=%q", out, errOut)
	}
	if !strings.Contains(out, config.WizardMaskedSecret) {
		t.Errorf("auth set output did not mask value: %q", out)
	}
	for _, args := range [][]string{
		{"auth", "entries.testprov.key"},
		{"config", "show", "auth:entries.testprov.key"},
		{"config", "show", "auth"},
		{"auth", "status", "--provider", "testprov"},
	} {
		code, out, errOut := runMainWithIO(t, "", args...)
		if code != 0 || strings.Contains(out, secret) || strings.Contains(errOut, secret) {
			t.Errorf("%v: code=%d out=%q err=%q leaked or failed", args, code, out, errOut)
		}
	}
	code, out, errOut = runMainWithIO(t, "", "auth", "print-api-key", "--provider", "testprov")
	if code != 0 || strings.TrimSpace(out) != secret {
		t.Fatalf("explicit print-api-key: code=%d out=%q err=%q", code, out, errOut)
	}
	if info, err := os.Stat(config.AuthPath(dir)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("auth.yaml mode = %v err=%v", info, err)
	}
}

func TestConfigOldSurfaceAndAliasesRejected(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	if code, _, errOut := runMainWithIO(t, "", "config", "redaction.policy", "ask"); code != 0 {
		t.Fatalf("setup config: %s", errOut)
	}
	// The removed `we config <branch>` spelling returns a canonical hint and
	// does not execute (ADR-0034).
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"config", "models"}, "we models"},
		{[]string{"config", "models", "list"}, "we models"},
		{[]string{"config", "keys", "list"}, "we keys"},
		{[]string{"config", "permissions", "list"}, "we permissions"},
		{[]string{"config", "trust", "status"}, "we trust"},
		{[]string{"config", "auth", "status"}, "we auth"},
		{[]string{"config", "mcp", "list"}, "we mcp"},
		{[]string{"config", "redaction", "status"}, "we redaction"},
		{[]string{"config", "config"}, "we config"},
		{[]string{"perm", "allow", "read", "x"}, "we permissions"},
	} {
		code, out, errOut := runMainWithIO(t, "", tc.args...)
		if code != 2 || !strings.Contains(errOut, tc.want) || out != "" {
			t.Errorf("%v: code=%d out=%q err=%q want %q", tc.args, code, out, errOut, tc.want)
		}
	}
	// Old config subcommands return hints without executing.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"config", "provider", "list"}, "we models provider"},
		{[]string{"config", "model", "list"}, "we models model"},
		{[]string{"config", "wizard"}, "we models"},
		{[]string{"config", "setup"}, "we config"},
	} {
		code, out, errOut := runMainWithIO(t, "", tc.args...)
		if code != 2 || !strings.Contains(errOut, tc.want) || out != "" {
			t.Errorf("%v: code=%d out=%q err=%q want %q", tc.args, code, out, errOut, tc.want)
		}
	}
	// The get/set verbs are not part of the grammar (ADR-0034).
	for _, args := range [][]string{
		{"config", "get", "theme"},
		{"config", "set", "theme", "dark"},
		{"models", "get", "default-model"},
		{"models", "set", "default-model", "p/m"},
	} {
		code, out, errOut := runMainWithIO(t, "", args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "verb is not supported") {
			t.Errorf("%v: code=%d out=%q err=%q want verb hint", args, code, out, errOut)
		}
	}
	// Old flat key aliases and the <branch>:<path> form are rejected with a
	// hint and never apply.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"config", "lang"}, "config:ui.lang"},
		{[]string{"config", "scrollbar"}, "config:fullscreen-scrollbar"},
		{[]string{"config", "permission_mode"}, "config:permission-mode"},
		{[]string{"config", "tpswindowseconds"}, "config:tps-window-seconds"},
		{[]string{"config", "config:theme"}, "we config theme"},
	} {
		code, out, errOut := runMainWithIO(t, "", tc.args...)
		if code != 2 || out != "" || !strings.Contains(errOut, tc.want) ||
			(!strings.Contains(errOut, "alias") && !strings.Contains(errOut, "removed")) {
			t.Errorf("%v: code=%d out=%q err=%q want %q", tc.args, code, out, errOut, tc.want)
		}
	}
	// redaction off via old surface did not modify config.yaml.
	if cfg, err := config.LoadFile(filepath.Join(dir, "config.yaml")); err == nil && cfg.Redaction.EffectivePolicy() == config.RedactionPolicySend {
		t.Errorf("removed redaction command modified config")
	}
}

// EOF: "config_surface_test.go"
