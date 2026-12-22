// File: "tree_test.go"

package config

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/menu"
)

func TestBuildMenuTreeBranchesPathsAndSchema(t *testing.T) {
	tree := BuildMenuTree()
	if err := tree.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if aliases := tree.Aliases(); len(aliases) != 0 {
		t.Fatalf("active aliases must be empty, got %v", aliases)
	}
	root := tree.Root()
	wantBranches := []string{"config", "models", "keys", "mcp", "permissions", "trust", "auth"}
	if len(root.Children) != len(wantBranches) {
		t.Fatalf("root branches = %d, want %d", len(root.Children), len(wantBranches))
	}
	for i, branch := range wantBranches {
		if root.Children[i].ID != branch || root.Children[i].Path != branch {
			t.Fatalf("branch %d = %q/%q, want %q", i, root.Children[i].ID, root.Children[i].Path, branch)
		}
	}
	wantFiles := map[string]string{
		"config": "config.yaml", "models": "models.yaml", "keys": "keybindings.yaml",
		"mcp": "mcp.yaml", "permissions": "permissions.yaml",
		"trust": "trust.yaml", "auth": "auth.yaml",
	}
	for branch, want := range wantFiles {
		got, ok := BranchFile(branch)
		if !ok || got != want {
			t.Errorf("BranchFile(%q) = %q, %v; want %q", branch, got, ok, want)
		}
	}

	required := []string{
		"config:theme", "config:ui.lang", "config:permission-mode",
		"config:redaction.policy", "config:redaction.style",
		"config:redaction.markers.enabled", "config:redaction.markers.prefix",
		"config:redaction.markers.close", "config:redaction.markers.escape",
		"config:limits.bash-timeout-ms", "config:limits.parallel-subagents",
		"config:compaction.reserve-tokens", "config:show", "config:validate",
		"models:default-model", "models:default-ref", "models:last-model",
		"models:list", "models:add", "models:edit", "models:remove", "models:energy", "models:calibrate",
		"models:providers.<name>.api", "models:providers.<name>.base-url",
		"models:providers.<name>.auth-ref", "models:providers.<name>.api-key-env",
		"models:providers.<name>.headers",
		"models:providers.<name>.models.<id>.name",
		"models:providers.<name>.models.<id>.context-window",
		"models:providers.<name>.models.<id>.max-tokens",
		"models:providers.<name>.models.<id>.input",
		"models:providers.<name>.models.<id>.output",
		"models:providers.<name>.models.<id>.compat",
		"models:providers.<name>.models.<id>.currency",
		"models:providers.<name>.models.<id>.power-watts",
		"models:providers.<name>.models.<id>.energy-price-kwh",
		"models:providers.<name>.models.<id>.energy-j-per-token",
		"keys:list", "keys:reset", "keys:app.model.select", "keys:tui.editor.cursorUp",
		"mcp:list", "mcp:add", "mcp:edit", "mcp:remove", "mcp:enable", "mcp:disable",
		"mcp:expose", "mcp:probe", "mcp:call", "mcp:login", "mcp:logout",
		"mcp:servers.<name>.command", "mcp:servers.<name>.args",
		"mcp:servers.<name>.env", "mcp:servers.<name>.cwd",
		"mcp:servers.<name>.url", "mcp:servers.<name>.headers",
		"mcp:servers.<name>.enabled", "mcp:servers.<name>.exposure",
		"mcp:servers.<name>.oauth.client-id", "mcp:servers.<name>.oauth.client-secret",
		"mcp:servers.<name>.oauth.callback-port",
		"mcp:servers.<name>.oauth.auth-server-metadata-url",
		"mcp:servers.<name>.oauth.scope",
		"permissions:list", "permissions:allow", "permissions:deny",
		"permissions:revoke", "permissions:reset", "permissions:mode",
		"permissions:read-all", "permissions:all",
		"permissions:version", "permissions:user.rules",
		"permissions:user.rules[].id", "permissions:user.rules[].tool",
		"permissions:user.rules[].resource", "permissions:user.rules[].effect",
		"permissions:user.rules[].scope", "permissions:user.rules[].created",
		"permissions:user.rules[].source", "permissions:user.rules[].workspace",
		"permissions:projects.<workspace>.rules",
		"permissions:projects.<workspace>.rules[].effect",
		"permissions:projects.<workspace>.rules[].tool",
		"trust:list", "trust:status", "trust:allow", "trust:deny", "trust:reset",
		"trust:version", "trust:decisions", "trust:decisions.<workspace>.decision",
		"trust:decisions.<workspace>.updated",
		"auth:status", "auth:set", "auth:login", "auth:logout", "auth:check",
		"auth:print-api-key", "auth:print-bearer-token",
		"auth:entries", "auth:entries.<provider>.type",
		"auth:entries.<provider>.key", "auth:entries.<provider>.token",
	}
	for _, path := range required {
		node, err := tree.Find(path)
		if err != nil || node == nil {
			t.Errorf("missing schema path %q: %v", path, err)
			continue
		}
	}
	for _, action := range KeyActions() {
		if _, err := tree.Find("keys:" + action); err != nil {
			t.Errorf("missing key action path keys:%s: %v", action, err)
		}
	}
	seen := map[string]bool{}
	for _, path := range tree.Paths() {
		if seen[path] {
			t.Errorf("duplicate path %q", path)
		}
		seen[path] = true
	}

	theme, _ := tree.Find("config:theme")
	if theme.Live != true || theme.RestartRequired || theme.ValueKind != menu.ValueEnum || theme.Description == "" {
		t.Errorf("config:theme metadata = %+v", theme)
	}
	timeout, _ := tree.Find("config:limits.bash-timeout-ms")
	if timeout.Live || !timeout.RestartRequired || timeout.ValueKind != menu.ValueInt {
		t.Errorf("config:limits.bash-timeout-ms metadata = %+v", timeout)
	}
	providerHeaders, _ := tree.Find("models:providers.<name>.headers")
	if !providerHeaders.Sensitive || providerHeaders.ValueKind != menu.ValueMap {
		t.Errorf("provider headers metadata = %+v", providerHeaders)
	}
	authType, _ := tree.Find("auth:entries.<provider>.type")
	if authType.Sensitive {
		t.Errorf("auth type leaf must not hide credential type: %+v", authType)
	}
	for _, path := range []string{
		"models:providers.<name>.models.<id>.headers",
		"mcp:servers.<name>.env", "mcp:servers.<name>.headers",
		"mcp:servers.<name>.oauth.client-secret",
		"auth:entries.<provider>.key", "auth:entries.<provider>.token",
	} {
		node, _ := tree.Find(path)
		if node == nil || !node.Sensitive || node.ValueKind != menu.ValueSecret && node.ValueKind != menu.ValueMap {
			t.Errorf("%s must be sensitive: %+v", path, node)
		}
	}
}

// TestBuildMenuTreeSchemaSurface pins the S2 surface (D-130 §5.1, §5.5): the
// pi alias "models" has no config.yaml leaf and the CLI operations of mcp and
// permissions exist as tree operations so CLI and TUI share one surface.
func TestBuildMenuTreeSchemaSurface(t *testing.T) {
	tree := BuildMenuTree()
	if node, err := tree.Find("config:models"); err == nil && node != nil {
		t.Errorf("config:models must not be a tree leaf (alias of enabledModels): %+v", node)
	}
	if configScalarKeys["models"] {
		t.Error("configScalarKeys still lists the removed models alias")
	}
	if node, err := tree.Find("config:enabledModels"); err != nil || node == nil || node.Kind != menu.KindOption {
		t.Errorf("config:enabledModels missing: node=%v err=%v", node, err)
	}
	for _, op := range []string{"mcp:enable", "mcp:disable", "mcp:expose", "mcp:probe", "mcp:call", "mcp:login", "mcp:logout", "permissions:mode"} {
		node, err := tree.Find(op)
		if err != nil || node == nil || node.Kind != menu.KindOperation {
			t.Errorf("missing operation node %q: node=%v err=%v", op, node, err)
		}
	}
	if file, ok := BranchFile(BranchRedaction); !ok || file != RedactionPolicyFileName {
		t.Errorf("BranchFile(redaction) = %q, %v; want %q", file, ok, RedactionPolicyFileName)
	}
}

func TestBuildMenuTreeAllConfigScalarKeysCovered(t *testing.T) {
	tree := BuildMenuTree()
	for key := range configScalarKeys {
		path := "config:" + key
		if _, err := tree.Find(path); err != nil {
			t.Errorf("config scalar key %q missing tree path %q", key, path)
		}
	}
	// Validate no node path uses unexpected branch prefix or double colon.
	for _, path := range tree.Paths() {
		if !strings.Contains(path, ":") && strings.Count(path, ":") != 1 {
			// branch paths have no colon, child paths have exactly one
		}
		if strings.Count(path, ":") > 1 {
			t.Errorf("unexpected path format %q", path)
		}
	}
}

// EOF: "tree_test.go"
