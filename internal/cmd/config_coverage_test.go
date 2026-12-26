// File: "config_coverage_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/tools/configcoverage/covspec"
)

// cliCoverageLeaf is one schema option leaf as seen by the CLI gate.
type cliCoverageLeaf struct {
	Path   string
	Branch string
	File   string
	Kind   menu.ValueKind
}

// cliCoverageLeaves enumerates every option leaf of config.BuildMenuTree().
func cliCoverageLeaves(t *testing.T) []cliCoverageLeaf {
	t.Helper()
	tree := config.BuildMenuTree()
	var out []cliCoverageLeaf
	var walk func(n *menu.Node)
	walk = func(n *menu.Node) {
		for _, ch := range n.Children {
			switch ch.Kind {
			case menu.KindOperation:
				continue
			case menu.KindOption:
				branch, _, _ := strings.Cut(ch.Path, ":")
				out = append(out, cliCoverageLeaf{
					Path: ch.Path, Branch: branch, File: config.BranchFiles[branch], Kind: ch.ValueKind,
				})
			default:
				walk(ch)
			}
		}
	}
	for _, branch := range tree.Root().Children {
		walk(branch)
	}
	return out
}

// mustCoverageRun runs the CLI and fails the gate when the command exits
// non-zero.
func mustCoverageRun(t *testing.T, args ...string) string {
	t.Helper()
	code, out, errOut := runMainWithIO(t, "", args...)
	if code != 0 {
		t.Fatalf("we %s: code=%d out=%q err=%q", strings.Join(args, " "), code, out, errOut)
	}
	return out
}

// newCLICoverageFixture seeds an isolated agent directory and workspace
// through the real CLI with every dynamic instance the schema templates
// address (models provider/model, two MCP servers, auth entry, trust
// decision, user and project permission rules, redaction policy).
func newCLICoverageFixture(t *testing.T) (string, string) {
	t.Helper()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("WE_LOG_LEVEL", "")
	t.Setenv("WE_SESSION_DIR", "")
	ws := t.TempDir()
	t.Chdir(ws)
	mustCoverageRun(t, "models", "provider", "add", covspec.ProviderName,
		"--api", "openai-completions", "--base-url", "http://127.0.0.1:1")
	mustCoverageRun(t, "models", "model", "add", covspec.ProviderName, covspec.ModelID, "--name", "M1")
	mustCoverageRun(t, "mcp", "add", "--name", covspec.MCPServerStdio, "--command", "/bin/echo")
	mustCoverageRun(t, "mcp", "add", "--name", covspec.MCPServerHTTP, "--url", "https://example.com/mcp")
	mustCoverageRun(t, "auth", "entries."+covspec.AuthProvider+".key", "sk-coverage-seed")
	mustCoverageRun(t, "trust", "allow", ws)
	mustCoverageRun(t, "permissions", "allow", "read", "README.md", "--scope", "user")
	mustCoverageRun(t, "permissions", "allow", "read", "README.md", "--scope", "project")
	mustCoverageRun(t, "redaction", "projects."+ws+".policy", "mask")
	return agentDir, ws
}

// TestConfigCoverageCLIFileLeaves asserts INV-CFG-002 on the CLI surface:
// every leaf of all eight state files is readable with `we <branch> <path>`
// and either writable/resettable with the canonical path grammar, or matches
// exactly its W-REQ-14 exception.
func TestConfigCoverageCLIFileLeaves(t *testing.T) {
	agentDir, ws := newCLICoverageFixture(t)
	src := config.NewMenuSource(config.NewService(agentDir))
	src.Workspace = ws
	checked := 0
	for _, leaf := range cliCoverageLeaves(t) {
		rel := strings.TrimPrefix(leaf.Path, leaf.Branch+":")
		concrete := covspec.ConcretePath(rel, ws)
		menuPath := leaf.Branch + ":" + concrete
		checked++
		if code, out, errOut := runMainWithIO(t, "", leaf.Branch, concrete); code != 0 {
			t.Errorf("we %s %s (read %s): code=%d out=%q err=%q", leaf.Branch, concrete, leaf.Path, code, out, errOut)
			continue
		}
		rule, _ := covspec.RuleFor(leaf.Path)
		probe := covspec.Probe(src, menuPath, leaf.Path, leaf.Kind)
		if rule.Telemetry {
			mustCoverageRun(t, leaf.Branch, concrete, "false")
			if code, _, _ := runMainWithIO(t, "", leaf.Branch, concrete, "true"); code == 0 {
				t.Errorf("we %s %s true unexpectedly succeeded (W-REQ-14: telemetry is always disabled)", leaf.Branch, concrete)
			}
			mustCoverageRun(t, leaf.Branch, "unset", concrete)
			continue
		}
		setCode, _, setErr := runMainWithIO(t, "", leaf.Branch, concrete, probe)
		if rule.SetAllowed() && setCode != 0 {
			t.Errorf("we %s %s %q (write %s): code=%d err=%q", leaf.Branch, concrete, probe, leaf.Path, setCode, setErr)
			continue
		}
		if !rule.SetAllowed() && setCode == 0 {
			t.Errorf("we %s %s <value> unexpectedly succeeded (whitelisted, W-REQ-14)", leaf.Branch, concrete)
		}
		unsetCode, _, unsetErr := runMainWithIO(t, "", leaf.Branch, "unset", concrete)
		if rule.UnsetAllowed() && unsetCode != 0 {
			t.Errorf("we %s unset %s (%s): code=%d err=%q", leaf.Branch, concrete, leaf.Path, unsetCode, unsetErr)
		}
		if !rule.UnsetAllowed() && unsetCode == 0 {
			t.Errorf("we %s unset %s unexpectedly succeeded (whitelisted, W-REQ-14)", leaf.Branch, concrete)
		}
		if rule.SetAllowed() && rule.UnsetAllowed() {
			if code, _, errOut := runMainWithIO(t, "", leaf.Branch, concrete); code != 0 {
				t.Errorf("we %s %s (read after reset %s): code=%d err=%q", leaf.Branch, concrete, leaf.Path, code, errOut)
			}
		}
	}
	if checked != covspec.LeafCount-1 {
		t.Errorf("CLI tree leaves checked = %d, want %d", checked, covspec.LeafCount-1)
	}

	// redaction.yaml leaf: projects.<workspace>.policy read/write/reset.
	redactionPath := "projects." + ws + ".policy"
	if code, out, errOut := runMainWithIO(t, "", "redaction", redactionPath); code != 0 || strings.TrimSpace(out) != "mask" {
		t.Errorf("we redaction %s: code=%d out=%q err=%q", redactionPath, code, out, errOut)
	}
	mustCoverageRun(t, "redaction", redactionPath, "send")
	if code, out, _ := runMainWithIO(t, "", "redaction", redactionPath); code != 0 || strings.TrimSpace(out) != "send" {
		t.Errorf("we redaction %s after set: code=%d out=%q", redactionPath, code, out)
	}
	mustCoverageRun(t, "redaction", "unset", redactionPath)
	if code, out, _ := runMainWithIO(t, "", "redaction", redactionPath); code != 0 || strings.TrimSpace(out) != "" {
		t.Errorf("we redaction %s after reset: code=%d out=%q", redactionPath, code, out)
	}
}

// TestConfigCoverageCLIOperations asserts every operation node of the menu
// trees (including the shared CLI applet operations mcp:enable|disable|
// expose|probe|call|login|logout and permissions:mode) is routed by the CLI
// dispatcher with no "unknown operation" dead end.
func TestConfigCoverageCLIOperations(t *testing.T) {
	_, ws := newCLICoverageFixture(t)
	trees := []*menu.Tree{config.BuildMenuTree(), config.BuildRedactionMenuTree(config.DefaultDir(), ws)}
	checked := 0
	for _, tree := range trees {
		for _, path := range tree.Paths() {
			node, err := tree.Find(path)
			if err != nil || node == nil || node.Kind != menu.KindOperation {
				continue
			}
			branch, op, ok := strings.Cut(path, ":")
			if !ok {
				continue
			}
			checked++
			code, out, errOut := runMainWithIO(t, "", branch, op)
			text := out + errOut
			if strings.Contains(text, "unknown operation") || strings.Contains(text, "unknown subcommand") ||
				strings.Contains(text, "unknown "+branch+" operation") {
				t.Errorf("we %s %s rejected by the CLI dispatcher: code=%d out=%q err=%q", branch, op, code, out, errOut)
			}
		}
	}
	if checked < 45 {
		t.Errorf("CLI operations checked = %d, want >= 45", checked)
	}
}

// TestConfigCoverageCLIProjectFiles asserts the project analogues of the
// editable state files (W-REQ-15): every leaf of config.yaml and models.yaml
// is reachable through `--path FILE`, every mcp.yaml leaf through
// `--scope project [--project <ws>]`, and `--path FILE` works for mcp too.
func TestConfigCoverageCLIProjectFiles(t *testing.T) {
	agentDir, ws := newCLICoverageFixture(t)
	leaves := cliCoverageLeaves(t)
	for _, branch := range []string{config.BranchConfig, config.BranchModels, config.BranchMCP} {
		branch := branch
		t.Run(branch, func(t *testing.T) {
			file := config.BranchFiles[branch]
			project := filepath.Join(ws, ".we", file)
			// Seed the project file through the CLI addressing options.
			lead := func(t *testing.T, args ...string) []string {
				t.Helper()
				if branch == config.BranchMCP {
					return append([]string{"mcp", "--scope", "project", "--project", ws}, args...)
				}
				return append([]string{branch, "--path", project}, args...)
			}
			switch branch {
			case config.BranchConfig:
				mustCoverageRun(t, lead(t, "theme", "gost")...)
			case config.BranchModels:
				mustCoverageRun(t, lead(t, "provider", "add", covspec.ProviderName,
					"--api", "openai-completions", "--base-url", "http://127.0.0.1:1")...)
				mustCoverageRun(t, lead(t, "model", "add", covspec.ProviderName, covspec.ModelID, "--name", "M1")...)
			case config.BranchMCP:
				mustCoverageRun(t, lead(t, "add", "--name", covspec.MCPServerStdio, "--command", "/bin/echo")...)
				mustCoverageRun(t, lead(t, "add", "--name", covspec.MCPServerHTTP, "--url", "https://example.com/mcp")...)
			}
			if _, err := os.Stat(project); err != nil {
				t.Fatalf("project file %s was not created: %v", project, err)
			}
			src := config.NewMenuSource(config.NewService(agentDir))
			src.Workspace = ws
			src.Service().Path = project
			checked := 0
			for _, leaf := range leaves {
				if leaf.File != file {
					continue
				}
				checked++
				concrete := covspec.ConcretePath(strings.TrimPrefix(leaf.Path, branch+":"), ws)
				menuPath := branch + ":" + concrete
				if code, out, errOut := runMainWithIO(t, "", lead(t, concrete)...); code != 0 {
					t.Errorf("project read %s (%s): code=%d out=%q err=%q", leaf.Path, concrete, code, out, errOut)
					continue
				}
				rule, _ := covspec.RuleFor(leaf.Path)
				probe := covspec.Probe(src, menuPath, leaf.Path, leaf.Kind)
				if rule.Telemetry {
					mustCoverageRun(t, lead(t, concrete, "false")...)
					if code, _, _ := runMainWithIO(t, "", lead(t, concrete, "true")...); code == 0 {
						t.Errorf("project write %s true unexpectedly succeeded (W-REQ-14)", leaf.Path)
					}
					mustCoverageRun(t, lead(t, "unset", concrete)...)
					continue
				}
				setCode, _, setErr := runMainWithIO(t, "", lead(t, concrete, probe)...)
				unsetCode, _, unsetErr := runMainWithIO(t, "", lead(t, "unset", concrete)...)
				if strings.HasPrefix(leaf.Path, "config:provider-auto-resume.") {
					if setCode == 0 || unsetCode == 0 || !strings.Contains(setErr, "user-only") || !strings.Contains(unsetErr, "user-only") {
						t.Errorf("project mutation %s: want user-only errors, got set=%d %q unset=%d %q", leaf.Path, setCode, setErr, unsetCode, unsetErr)
					}
					continue
				}
				if rule.SetAllowed() && setCode != 0 {
					t.Errorf("project write %s (%s) = %q: code=%d err=%q", leaf.Path, concrete, probe, setCode, setErr)
				}
				if !rule.SetAllowed() && setCode == 0 {
					t.Errorf("project write %s unexpectedly succeeded (whitelisted, W-REQ-14)", leaf.Path)
				}
				if rule.UnsetAllowed() && unsetCode != 0 {
					t.Errorf("project reset %s (%s): code=%d err=%q", leaf.Path, concrete, unsetCode, unsetErr)
				}
				if !rule.UnsetAllowed() && unsetCode == 0 {
					t.Errorf("project reset %s unexpectedly succeeded (whitelisted, W-REQ-14)", leaf.Path)
				}
			}
			if checked == 0 {
				t.Errorf("project analogue %s has no leaves", project)
			}
			// The user file must not receive the project writes for mcp
			// project scope (the global file keeps only the fixture servers).
			if branch == config.BranchMCP {
				global := filepath.Join(agentDir, "mcp.yaml")
				data, err := os.ReadFile(global)
				if err != nil {
					t.Fatalf("read global mcp.yaml: %v", err)
				}
				if strings.Contains(string(data), "https://example.org/mcp") || strings.Contains(string(data), "/bin/true") {
					t.Errorf("mcp --scope project wrote the user file: %s", string(data))
				}
			}
		})
	}
}

// TestConfigCoverageCLIProjectPermissionsReadOnly asserts the documented
// exception of .we/permissions.yaml (W-REQ-14): it is a read-only narrowing
// policy, never written by commands, while grants go to the user file keyed
// by workspace.
func TestConfigCoverageCLIProjectPermissionsReadOnly(t *testing.T) {
	agentDir, ws := newCLICoverageFixture(t)
	project := filepath.Join(ws, ".we", "permissions.yaml")
	if err := os.MkdirAll(filepath.Dir(project), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "version: 1\nprojects:\n  " + ws + ":\n    rules:\n      - tool: bash\n        resource: \"*\"\n        effect: deny\n"
	if err := os.WriteFile(project, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	mustCoverageRun(t, "permissions", "allow", "read", "README.md", "--scope", "project", "--project", ws)
	data, err := os.ReadFile(project)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != content {
		t.Errorf("project permissions.yaml was modified by commands (W-REQ-14 read-only):\n%s", string(data))
	}
	userFile := filepath.Join(agentDir, "permissions.yaml")
	userData, err := os.ReadFile(userFile)
	if err != nil {
		t.Fatalf("read user permissions.yaml: %v", err)
	}
	if !strings.Contains(string(userData), "README.md") {
		t.Errorf("grant did not reach the user permissions.yaml: %s", string(userData))
	}
}

// cliOnlySubOperations lists the CLI sub-operation groups documented by
// W-TREE-CLI that are not menu tree operation nodes (W-REQ-13): they are
// routed by the CLI branch dispatchers and covered by command-map-check.
var cliOnlySubOperations = map[string]map[string]bool{
	"models": {"provider": true, "model": true},
	"keys":   {"--defaults": true, "defaults": true, "--interactive": true},
}

// TestConfigCoverageOperationSetParity is the operation-set parity gate of
// the coverage check (W-REQ-13, W-INV-03, W-INV-06): the operation nodes of
// the menu trees, the CLI operation sets (fileCommandSpecs) and the CLI
// applets must agree exactly, the documented CLI-only sub-operation groups
// are the only exclusions, and the shared applet operations
// (mcp:enable|disable|expose|probe|call|login|logout, permissions:mode) are
// present on both sides.
func TestConfigCoverageOperationSetParity(t *testing.T) {
	tree := config.BuildMenuTree()
	treeOps := map[string]map[string]bool{}
	for _, branch := range tree.Root().Children {
		ops := map[string]bool{}
		for _, ch := range branch.Children {
			if ch.Kind == menu.KindOperation {
				ops[ch.ID] = true
			}
		}
		treeOps[branch.ID] = ops
	}
	treeOps[config.BranchRedaction] = map[string]bool{}
	ws := t.TempDir()
	for _, path := range config.BuildRedactionMenuTree(t.TempDir(), ws).Paths() {
		node, err := config.BuildRedactionMenuTree(t.TempDir(), ws).Find(path)
		if err != nil || node == nil || node.Kind != menu.KindOperation {
			continue
		}
		treeOps[config.BranchRedaction][node.ID] = true
	}

	applets := builtinApplets()
	cliOps := map[string]map[string]bool{}
	for _, spec := range fileCommandSpecs {
		ops := map[string]bool{}
		for _, op := range spec.ops {
			ops[op] = true
		}
		cliOps[spec.name] = ops
	}
	// Every file command is a registered CLI applet.
	for name := range treeOps {
		if _, ok := applets[name]; !ok {
			t.Errorf("CLI applet %q is not registered in builtinApplets", name)
		}
	}
	// Tree operations must equal the CLI operations modulo the documented
	// CLI-only sub-operation groups; no unknown exception is allowed.
	for name, ops := range treeOps {
		if name == config.BranchConfig {
			// The config command is implemented by the config applet and its
			// host operations (configHostOps), not a fileCommandSpecs entry.
			for op := range ops {
				if !configHostOps[op] {
					t.Errorf("menu tree operation config:%s is missing from configHostOps (W-REQ-13)", op)
				}
			}
			for _, op := range []string{"show", "validate", "reload"} {
				if !ops[op] {
					t.Errorf("config menu tree is missing the host operation %q", op)
				}
			}
			continue
		}
		cli := cliOps[name]
		if cli == nil {
			t.Errorf("command %q has a menu tree but no fileCommandSpecs entry", name)
			continue
		}
		for op := range cli {
			if cliOnlySubOperations[name][op] {
				continue
			}
			if !ops[op] {
				t.Errorf("CLI operation %s:%s has no menu tree operation node and is not a documented CLI-only sub-operation (W-REQ-13)", name, op)
			}
		}
		for op := range ops {
			if !cli[op] {
				t.Errorf("menu tree operation %s:%s is missing from fileCommandSpecs (W-INV-03)", name, op)
			}
		}
	}
	for name, ops := range cliOnlySubOperations {
		for op := range ops {
			if !cliOps[name][op] {
				t.Errorf("documented CLI-only sub-operation %s:%s is not a CLI operation (stale exclusion)", name, op)
			}
			if treeOps[name][op] {
				t.Errorf("documented CLI-only sub-operation %s:%s is a menu tree operation node (stale exclusion)", name, op)
			}
		}
	}
	// The shared applet operations are present in the tree and the CLI
	// operation sets (D-130 5.5).
	for path := range covspec.AppletRoutedOps() {
		branch, op, _ := strings.Cut(path, ":")
		if branch == config.BranchRedaction {
			continue
		}
		if !treeOps[branch][op] || !cliOps[branch][op] {
			t.Errorf("shared applet operation %s is missing from the tree or CLI operation set", path)
		}
	}
}

// EOF: "config_coverage_test.go"
