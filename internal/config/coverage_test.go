// File: "coverage_test.go"

package config

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/pkg/trust"
	"github.com/azorg/we/tools/configcoverage/covspec"
)

// coverageLeaf is one option leaf of the configuration schema together with
// its concrete instance path on the gate fixture.
type coverageLeaf struct {
	// Path is the canonical menu path (with template placeholders).
	Path string

	// Concrete is the canonical path with template instances expanded.
	Concrete string

	// File is the state file name of the leaf.
	File string

	// Kind is the value kind of the leaf.
	Kind menu.ValueKind

	// Node is the schema node.
	Node *menu.Node
}

// coverageTreeLeaves enumerates every option leaf of BuildMenuTree().
func coverageTreeLeaves(t *testing.T) []coverageLeaf {
	t.Helper()
	tree := BuildMenuTree()
	var out []coverageLeaf
	var walk func(n *menu.Node)
	walk = func(n *menu.Node) {
		for _, ch := range n.Children {
			switch ch.Kind {
			case menu.KindOperation:
				continue
			case menu.KindOption:
				branch, _, _ := strings.Cut(ch.Path, ":")
				out = append(out, coverageLeaf{
					Path: ch.Path,
					File: BranchFiles[branch],
					Kind: ch.ValueKind,
					Node: ch,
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

// coverageRedactionLeaves enumerates the redaction.yaml leaves of the
// dynamic tree: projects.<workspace>.policy for every stored workspace plus
// the current one.
func coverageRedactionLeaves(t *testing.T, dir, workspace string) []coverageLeaf {
	t.Helper()
	tree := BuildRedactionMenuTree(dir, workspace)
	var out []coverageLeaf
	var walk func(n *menu.Node)
	walk = func(n *menu.Node) {
		for _, ch := range n.Children {
			switch ch.Kind {
			case menu.KindOperation:
				continue
			case menu.KindOption:
				out = append(out, coverageLeaf{
					Path: ch.Path,
					File: BranchFiles[BranchRedaction],
					Kind: ch.ValueKind,
					Node: ch,
				})
			default:
				walk(ch)
			}
		}
	}
	walk(tree.Root())
	return out
}

// newCoverageSource seeds one isolated agent directory plus workspace with
// every dynamic instance the schema templates address.
func newCoverageSource(t *testing.T) (*MenuSource, string, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	ws := t.TempDir()
	svc := NewService(dir)
	src := NewMenuSource(svc)
	src.Workspace = ws
	if _, err := svc.Update(func(c *Config) error {
		c.Providers = map[string]Provider{
			"p1": {
				API:     "openai-completions",
				BaseURL: "http://127.0.0.1:1",
				Models:  map[string]Model{"m1": {Name: "M1"}},
			},
		}
		return nil
	}); err != nil {
		t.Fatalf("seed models: %v", err)
	}
	for _, args := range [][]string{
		{"add", "--name", "srv1", "--command", "/bin/echo"},
		{"add", "--name", "srv2", "--url", "https://example.com/mcp"},
	} {
		if _, err := src.RunActionArgs("mcp:add", args); err != nil {
			t.Fatalf("seed mcp %v: %v", args, err)
		}
	}
	if err := src.Set("auth:entries.p1.key", "sk-coverage-seed"); err != nil {
		t.Fatalf("seed auth: %v", err)
	}
	if _, err := src.RunActionArgs("trust:allow", []string{ws}); err != nil {
		t.Fatalf("seed trust: %v", err)
	}
	for _, scope := range []string{"user", "project"} {
		if _, err := src.RunActionArgs("permissions:allow", []string{"read", "README.md", "--scope", scope}); err != nil {
			t.Fatalf("seed permissions (%s): %v", scope, err)
		}
	}
	if err := SetProjectRedactionPolicy(dir, ws, "mask"); err != nil {
		t.Fatalf("seed redaction policy: %v", err)
	}
	return src, dir, ws
}

// coverageProbeValue returns a value accepted by Set for the leaf through the
// shared gate specification.
func coverageProbeValue(t *testing.T, src *MenuSource, leaf coverageLeaf) string {
	t.Helper()
	return covspec.Probe(src, leaf.Concrete, leaf.Path, leaf.Kind)
}

// TestConfigCoverageWhitelist asserts the exception set is exactly the
// documented W-REQ-14 list: every entry is a real leaf of the schema and no
// other leaf is exempt.
func TestConfigCoverageWhitelist(t *testing.T) {
	_, dir, ws := newCoverageSource(t)
	leaves := coverageTreeLeaves(t)
	leaves = append(leaves, coverageRedactionLeaves(t, dir, ws)...)
	known := map[string]bool{}
	for _, leaf := range leaves {
		known[leaf.Path] = true
	}
	for path := range covspec.Whitelist() {
		if !known[path] {
			t.Errorf("whitelist entry %q is not a schema leaf (unknown exception, W-REQ-14)", path)
		}
	}
	// Every leaf is either fully reachable or listed in the whitelist with a
	// W-REQ-14 rule; the behaviour is asserted by
	// TestConfigCoverageMenuSourceReachability.
	countLeaves := 0
	restricted := 0
	for _, leaf := range leaves {
		countLeaves++
		if _, ok := covspec.RuleFor(leaf.Path); ok {
			restricted++
		}
	}
	if countLeaves != covspec.LeafCount {
		t.Errorf("schema leaves = %d, want %d (tree leaves + redaction.yaml)", countLeaves, covspec.LeafCount)
	}
	if restricted != len(covspec.Whitelist()) {
		t.Errorf("restricted leaves = %d, want %d (whitelist entries must all be leaves)", restricted, len(covspec.Whitelist()))
	}
	t.Logf("leaves=%d restricted=%d", countLeaves, restricted)
}

// TestConfigCoverageMenuSourceReachability asserts INV-CFG-002 at the menu
// source level: every leaf of every state file is reachable for read and
// either for write+reset, or matches exactly its W-REQ-14 exception.
func TestConfigCoverageMenuSourceReachability(t *testing.T) {
	src, dir, ws := newCoverageSource(t)
	leaves := coverageTreeLeaves(t)
	leaves = append(leaves, coverageRedactionLeaves(t, dir, ws)...)
	checked := 0
	for _, leaf := range leaves {
		leaf.Concrete = covspec.ConcretePath(leaf.Path, ws)
		checked++
		if _, err := src.Get(leaf.Concrete); err != nil {
			t.Errorf("get %s (%s): %v", leaf.Path, leaf.Concrete, err)
			continue
		}
		rule, restricted := covspec.RuleFor(leaf.Path)
		probe := coverageProbeValue(t, src, leaf)
		setErr := src.Set(leaf.Concrete, probe)
		switch {
		case restricted && rule.OpOnly:
			if setErr == nil {
				t.Errorf("set %s unexpectedly succeeded (whitelisted OP_ONLY, W-REQ-14)", leaf.Path)
			}
			if err := src.Unset(leaf.Concrete); err == nil {
				t.Errorf("unset %s unexpectedly succeeded (whitelisted OP_ONLY, W-REQ-14)", leaf.Path)
			}
		case restricted && rule.SetBlocked:
			if setErr == nil {
				t.Errorf("set %s unexpectedly succeeded (whitelisted SET_RESTRICTED, W-REQ-14)", leaf.Path)
			}
			if err := src.Unset(leaf.Concrete); err != nil {
				t.Errorf("unset %s (%s): %v (SET_RESTRICTED leaves stay reset-reachable, W-REQ-14)", leaf.Path, leaf.Concrete, err)
			}
		case restricted && rule.UnsetBlocked:
			if setErr != nil {
				t.Errorf("set %s (%s) = %q: %v (UNSET_RESTRICTED leaves stay write-reachable, W-REQ-14)", leaf.Path, leaf.Concrete, probe, setErr)
			}
			if err := src.Unset(leaf.Concrete); err == nil {
				t.Errorf("unset %s unexpectedly succeeded (whitelisted UNSET_RESTRICTED, W-REQ-14)", leaf.Path)
			}
		case restricted && rule.Telemetry:
			if err := src.Set(leaf.Concrete, "false"); err != nil {
				t.Errorf("set %s=false: %v (W-REQ-14 allows false/reset)", leaf.Path, err)
			}
			if err := src.Set(leaf.Concrete, "true"); err == nil {
				t.Errorf("set %s=true unexpectedly succeeded (W-REQ-14: telemetry is always disabled)", leaf.Path)
			}
			if err := src.Unset(leaf.Concrete); err != nil {
				t.Errorf("unset %s: %v (W-REQ-14 allows false/reset)", leaf.Path, err)
			}
		case restricted && rule.Transport:
			if setErr != nil {
				t.Errorf("set %s (%s) = %q: %v (transport fields stay write-reachable, W-REQ-14)", leaf.Path, leaf.Concrete, probe, setErr)
			}
			if err := src.Unset(leaf.Concrete); err == nil {
				t.Errorf("unset %s unexpectedly succeeded (required transport field, W-REQ-14)", leaf.Path)
			}
		default:
			if setErr != nil {
				t.Errorf("set %s (%s) = %q: %v", leaf.Path, leaf.Concrete, probe, setErr)
				continue
			}
			if _, err := src.Get(leaf.Concrete); err != nil {
				t.Errorf("get %s after set: %v", leaf.Path, err)
			}
			if err := src.Unset(leaf.Concrete); err != nil {
				t.Errorf("unset %s (%s): %v", leaf.Path, leaf.Concrete, err)
			}
		}
	}
	if checked != covspec.LeafCount {
		t.Errorf("reachability checked %d leaves, want %d", checked, covspec.LeafCount)
	}
}

// TestConfigCoverageOperations asserts every operation node of the menu
// trees is routed (menu source or the shared applet layer): no "unknown
// operation" dead end and no stale exclusion.
func TestConfigCoverageOperations(t *testing.T) {
	src, dir, ws := newCoverageSource(t)
	trees := []*menu.Tree{BuildMenuTree(), BuildRedactionMenuTree(dir, ws)}
	seen := map[string]bool{}
	checked := 0
	for _, tree := range trees {
		for _, path := range tree.Paths() {
			node, err := tree.Find(path)
			if err != nil || node == nil || node.Kind != menu.KindOperation {
				continue
			}
			seen[path] = true
			if appletRouted := covspec.AppletRoutedOps(); appletRouted[path] {
				continue
			}
			checked++
			if _, err := src.RunActionArgs(path, nil); err != nil &&
				strings.Contains(err.Error(), "unknown "+node.Parent.ID+" operation") {
				t.Errorf("operation %s is not routed by the menu source: %v", path, err)
			}
		}
	}
	for path := range covspec.AppletRoutedOps() {
		if !seen[path] {
			t.Errorf("applet-routed operation %q is not a menu tree operation node (stale exclusion)", path)
		}
	}
	if checked < 34 {
		t.Errorf("operations checked = %d, want >= 34", checked)
	}
}

// TestConfigCoverageRedactionLeafGuard asserts the redaction.yaml leaf is a
// real addressable path (read/write/reset) for an arbitrary workspace, not
// only the fixture one.
func TestConfigCoverageRedactionLeafGuard(t *testing.T) {
	src, _, _ := newCoverageSource(t)
	other := t.TempDir()
	canon, err := trust.Canonical(other)
	if err != nil || canon == "" {
		canon = other
	}
	path := BranchRedaction + ":projects." + canon + ".policy"
	if _, err := src.Get(path); err != nil {
		t.Fatalf("get %s: %v", path, err)
	}
	if err := src.Set(path, "ask"); err != nil {
		t.Fatalf("set %s: %v", path, err)
	}
	if got, _ := src.Get(path); got != "ask" {
		t.Fatalf("get %s after set = %q, want ask", path, got)
	}
	if err := src.Unset(path); err != nil {
		t.Fatalf("unset %s: %v", path, err)
	}
}

// TestConfigCoverageProjectFiles asserts the project analogues of the
// editable state files (W-REQ-15): every leaf of config.yaml, models.yaml and
// mcp.yaml is reachable through the project file of the workspace, with
// REQ-CFG-022's user-only leaves readable but not writable or resettable.
func TestConfigCoverageProjectFiles(t *testing.T) {
	for _, branch := range []string{BranchConfig, BranchModels, BranchMCP} {
		branch := branch
		t.Run(branch, func(t *testing.T) {
			src, _, ws := newCoverageSource(t)
			file := BranchFiles[branch]
			project := filepath.Join(ws, ".we", file)
			if err := os.MkdirAll(filepath.Dir(project), 0o755); err != nil {
				t.Fatal(err)
			}
			svc := NewService(src.Service().Dir)
			svc.Path = project
			psrc := NewMenuSource(svc)
			psrc.Workspace = ws
			// Seed the project file through the real write path of this branch.
			switch branch {
			case BranchConfig:
				if err := psrc.Set("config:theme", "gost"); err != nil {
					t.Fatalf("seed %s: %v", project, err)
				}
			case BranchModels:
				if _, err := psrc.RunActionArgs("models:add", []string{"--provider", "p1", "--model", "m1", "--api", "openai-completions", "--base-url", "http://127.0.0.1:1"}); err != nil {
					t.Fatalf("seed %s: %v", project, err)
				}
			case BranchMCP:
				for _, args := range [][]string{
					{"add", "--name", "srv1", "--command", "/bin/echo"},
					{"add", "--name", "srv2", "--url", "https://example.com/mcp"},
				} {
					if _, err := psrc.RunActionArgs("mcp:"+args[0], args); err != nil {
						t.Fatalf("seed %s: %v", project, err)
					}
				}
			}
			checked := 0
			for _, leaf := range coverageTreeLeaves(t) {
				if leaf.File != file {
					continue
				}
				checked++
				concrete := covspec.ConcretePath(leaf.Path, ws)
				if _, err := psrc.Get(concrete); err != nil {
					t.Errorf("project get %s (%s): %v", leaf.Path, concrete, err)
					continue
				}
				rule, _ := covspec.RuleFor(leaf.Path)
				probe := coverageProbeValue(t, psrc, coverageLeaf{Path: leaf.Path, Concrete: concrete, Kind: leaf.Kind, Node: leaf.Node})
				if strings.HasPrefix(leaf.Path, "config:provider-auto-resume.") {
					for _, err := range []error{psrc.Set(concrete, probe), psrc.Unset(concrete)} {
						if err == nil || !strings.Contains(err.Error(), "user-only") {
							t.Errorf("project mutation %s: want user-only error, got %v", leaf.Path, err)
						}
					}
					continue
				}
				setErr := psrc.Set(concrete, probe)
				if setErr == nil && rule.OpOnly {
					t.Errorf("project set %s unexpectedly succeeded (OP_ONLY, W-REQ-14)", leaf.Path)
				}
				if setErr != nil && !rule.OpOnly && !rule.SetBlocked && !rule.Transport && !rule.Telemetry {
					t.Errorf("project set %s (%s) = %q: %v", leaf.Path, concrete, probe, setErr)
				}
				unsetErr := psrc.Unset(concrete)
				if unsetErr == nil && (rule.OpOnly || rule.Transport || rule.UnsetBlocked) {
					t.Errorf("project unset %s unexpectedly succeeded (restricted, W-REQ-14)", leaf.Path)
				}
				if unsetErr != nil && !rule.OpOnly && !rule.Transport && !rule.UnsetBlocked {
					t.Errorf("project unset %s (%s): %v", leaf.Path, concrete, unsetErr)
				}
			}
			if checked == 0 {
				t.Errorf("project analogue %s has no leaves", project)
			}
			if _, err := os.Stat(project); err != nil {
				t.Errorf("project file %s was not written: %v", project, err)
			}
		})
	}
}

// TestConfigCoverageWhitelistCitesSpec asserts each whitelist rule is one of
// the documented W-REQ-14 categories and sorted output is stable for
// diagnostics.
func TestConfigCoverageWhitelistCitesSpec(t *testing.T) {
	paths := make([]string, 0, len(covspec.Whitelist()))
	for path, rule := range covspec.Whitelist() {
		paths = append(paths, path)
		kinds := 0
		for _, set := range []bool{rule.OpOnly, rule.SetBlocked, rule.UnsetBlocked, rule.Telemetry, rule.Transport} {
			if set {
				kinds++
			}
		}
		if kinds != 1 {
			t.Errorf("whitelist %s must have exactly one W-REQ-14 category (got %d)", path, kinds)
		}
	}
	sort.Strings(paths)
	if len(paths) != 26 {
		t.Errorf("whitelist entries = %d, want 26 (W-REQ-14)", len(paths))
	}
	t.Logf("W-REQ-14 exception set: %s", strings.Join(paths, ", "))
}

// EOF: "coverage_test.go"
