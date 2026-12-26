// File: "config_coverage_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/pkg/trust"
	"github.com/azorg/we/tools/configcoverage/covspec"
)

// tuiCoverageLeaf is one schema option leaf as seen by the TUI gate.
type tuiCoverageLeaf struct {
	Path   string
	Branch string
	Rel    string
	Kind   menu.ValueKind
}

// tuiCoverageLeaves enumerates every option leaf of config.BuildMenuTree().
func tuiCoverageLeaves(t *testing.T) []tuiCoverageLeaf {
	t.Helper()
	tree := config.BuildMenuTree()
	var out []tuiCoverageLeaf
	var walk func(n *menu.Node)
	walk = func(n *menu.Node) {
		for _, ch := range n.Children {
			switch ch.Kind {
			case menu.KindOperation:
				continue
			case menu.KindOption:
				branch, rel, _ := strings.Cut(ch.Path, ":")
				out = append(out, tuiCoverageLeaf{Path: ch.Path, Branch: branch, Rel: rel, Kind: ch.ValueKind})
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

// newTUICoverageSession seeds a test session with every dynamic instance the
// schema templates address (models p1/m1, stdio srv1 and HTTP srv2 MCP
// servers, auth entry, trust decision, user and project permission rules and
// the workspace redaction policy). It returns the canonical workspace path.
func newTUICoverageSession(t *testing.T) (*session, string) {
	t.Helper()
	s := setupTestSession(t)
	ws := s.opts.WorkDir
	if canon, err := trust.Canonical(ws); err == nil && canon != "" {
		ws = canon
	}
	providers := map[string]config.Provider{
		covspec.ProviderName: {
			API:     "openai-completions",
			BaseURL: "http://127.0.0.1:1",
			Models:  map[string]config.Model{covspec.ModelID: {Name: "M1"}},
		},
	}
	s.cfg.Providers = providers
	svc := config.NewService(config.DefaultDir())
	if _, err := svc.Update(func(c *config.Config) error {
		c.Providers = providers
		return nil
	}); err != nil {
		t.Fatalf("seed models config: %v", err)
	}
	for _, cmd := range []string{
		"/mcp add --name " + covspec.MCPServerStdio + " --command /bin/echo",
		"/mcp add --name " + covspec.MCPServerHTTP + " --url https://example.com/mcp",
		"/auth entries." + covspec.AuthProvider + ".key sk-coverage-seed",
		"/trust allow " + ws,
		"/permissions allow read README.md --scope user",
		"/permissions allow read README.md --scope project",
		"/redaction projects." + ws + ".policy mask",
	} {
		if out := s.handleCommand(cmd); strings.Contains(out, "error:") {
			t.Fatalf("seed %q = %q", cmd, out)
		}
	}
	s.transcript = nil
	return s, ws
}

// tuiCoverageValueSet returns the completion values offered after text.
func tuiCoverageValueSet(s *session, text string) map[string]bool {
	return completionValues(s, text)
}

// TestConfigCoverageTUICompletionChain asserts the TAB-completion chain of
// every schema leaf (W-REQ-13, REQ-TUI-037): the branch root offers the
// concrete dotted leaf path, the hierarchical segment chain advances to an
// executable command without literal template tokens, `unset <TAB>` offers
// exactly the resettable leaves and every offered value applies cleanly.
func TestConfigCoverageTUICompletionChain(t *testing.T) {
	s, ws := newTUICoverageSession(t)
	branches := []string{
		config.BranchConfig, config.BranchModels, config.BranchKeys,
		config.BranchMCP, config.BranchPermissions, config.BranchTrust, config.BranchAuth,
	}
	for _, branch := range branches {
		root := tuiCoverageValueSet(s, "/"+branch+" ")
		assertNoLiteralTemplateTokens(t, "/"+branch+" completion", completionList(s, "/"+branch+" "))
		if !root["unset"] {
			t.Errorf("/%s root completion missing unset", branch)
		}
		// Every offered unset item must execute cleanly, except the W-REQ-14
		// leaves whose unset is rejected by design (operation-only leaves,
		// required fields and managed rule fields).
		allowed := map[string]bool{}
		for _, leaf := range tuiCoverageLeaves(t) {
			if leaf.Branch != branch {
				continue
			}
			rule, _ := covspec.RuleFor(leaf.Path)
			allowed[covspec.ConcretePath(leaf.Rel, ws)] = rule.UnsetAllowed()
		}
		for _, item := range completionList(s, "/"+branch+" unset ") {
			assertNoLiteralTemplateTokens(t, "/"+branch+" unset completion", []completionItem{item})
			out := s.handleCommand("/" + branch + " unset " + item.Value)
			if strings.Contains(out, "error:") && allowed[item.Value] {
				t.Errorf("/%s unset %s offered by completion dead-ended: %q", branch, item.Value, out)
			}
		}
	}
	checked := 0
	for _, leaf := range tuiCoverageLeaves(t) {
		leaf := leaf
		t.Run(leaf.Path, func(t *testing.T) {
			concrete := covspec.ConcretePath(leaf.Rel, ws)
			rule, _ := covspec.RuleFor(leaf.Path)
			checked++
			// The branch root offers the concrete dotted leaf path.
			if !tuiCoverageValueSet(s, "/"+leaf.Branch+" ")[concrete] {
				t.Errorf("/%s root completion missing concrete leaf %q (schema %s)", leaf.Branch, concrete, leaf.Path)
			}
			// The hierarchical TAB chain advances to an executable command.
			if leaf.Branch == config.BranchKeys {
				// Keybinding action ids contain dots: the action is a single token.
				if out := s.handleCommand("/" + leaf.Branch + " " + concrete); strings.Contains(out, "error:") {
					t.Errorf("/%s %s = %q", leaf.Branch, concrete, out)
				}
			} else {
				text, ok := tuiCoverageChain(t, s, leaf.Branch, concrete)
				if !ok {
					return
				}
				if out := s.handleCommand(text); strings.Contains(out, "error:") {
					t.Errorf("TAB chain %q for %s dead-ended: %q", text, leaf.Path, out)
				}
			}
			// Value completion after the leaf: every offered value applies
			// (W-REQ-14 restricted leaves carry a documented validation
			// exception for the rejected direction).
			values := tuiCoverageValueSet(s, "/"+leaf.Branch+" "+concrete+" ")
			if rule.SetAllowed() && !rule.Telemetry {
				for value := range values {
					out := s.handleCommand("/" + leaf.Branch + " " + concrete + " " + value)
					if strings.Contains(out, "error:") {
						t.Errorf("/%s %s offered value %q dead-ended: %q", leaf.Branch, concrete, value, out)
					}
				}
			}
			// unset completion lists every concrete leaf (S1 contract); the
			// W-REQ-14 exceptions keep their documented rejection.
			if !tuiCoverageValueSet(s, "/"+leaf.Branch+" unset ")[concrete] {
				t.Errorf("/%s unset completion missing concrete leaf %q (schema %s)", leaf.Branch, concrete, leaf.Path)
			}
		})
	}
	if checked != covspec.LeafCount-1 {
		t.Errorf("TUI tree leaves checked = %d, want %d", checked, covspec.LeafCount-1)
	}
	if got := len(tuiCoverageLeaves(t)); got != covspec.LeafCount-1 {
		t.Errorf("schema tree leaves = %d, want %d", got, covspec.LeafCount-1)
	}
}

// tuiCoverageChain walks the hierarchical TAB completion of the concrete leaf
// path and returns the space-separated command that reaches the leaf. It
// fails the test on a completion dead end.
func tuiCoverageChain(t *testing.T, s *session, branch, concrete string) (string, bool) {
	t.Helper()
	tokens := strings.Split(concrete, ".")
	text := "/" + branch
	for i := 0; i < len(tokens); {
		items := completionList(s, text+" ")
		vals := make(map[string]bool, len(items))
		var offered []string
		for _, it := range items {
			vals[it.Value] = true
			offered = append(offered, it.Value)
		}
		remaining := strings.Join(tokens[i:], ".")
		if vals[remaining] {
			// A dotted continuation covers the rest of the path.
			return text + " " + remaining, true
		}
		if vals[tokens[i]] {
			text += " " + tokens[i]
			i++
			continue
		}
		t.Errorf("TAB chain dead end at %q for %q: missing %q (remaining %q), offered %v", text, concrete, tokens[i], remaining, offered)
		return "", false
	}
	return text, true
}

// TestConfigCoverageTUILeafReachability asserts INV-CFG-002 on the TUI
// surface: every leaf of all eight state files is readable with
// /<branch> <path> and either writable/resettable, or matches exactly its
// W-REQ-14 exception.
func TestConfigCoverageTUILeafReachability(t *testing.T) {
	s, ws := newTUICoverageSession(t)
	for _, leaf := range tuiCoverageLeaves(t) {
		concrete := covspec.ConcretePath(leaf.Rel, ws)
		if out := s.handleCommand("/" + leaf.Branch + " " + concrete); strings.Contains(out, "error:") {
			t.Errorf("/%s %s (read %s) = %q", leaf.Branch, concrete, leaf.Path, out)
			continue
		}
		base := newTUIConfigBase(s)
		rule, _ := covspec.RuleFor(leaf.Path)
		probe := covspec.Probe(base, leaf.Branch+":"+concrete, leaf.Path, leaf.Kind)
		if rule.Telemetry {
			if out := s.handleCommand("/" + leaf.Branch + " " + concrete + " false"); strings.Contains(out, "error:") {
				t.Errorf("/%s %s false = %q (W-REQ-14 allows false/reset)", leaf.Branch, concrete, out)
			}
			if out := s.handleCommand("/" + leaf.Branch + " " + concrete + " true"); !strings.Contains(out, "error:") {
				t.Errorf("/%s %s true unexpectedly succeeded (W-REQ-14: telemetry is always disabled)", leaf.Branch, concrete)
			}
			if out := s.handleCommand("/" + leaf.Branch + " unset " + concrete); strings.Contains(out, "error:") {
				t.Errorf("/%s unset %s = %q (W-REQ-14 allows false/reset)", leaf.Branch, concrete, out)
			}
			continue
		}
		setOut := s.handleCommand("/" + leaf.Branch + " " + concrete + " " + probe)
		if rule.SetAllowed() && strings.Contains(setOut, "error:") {
			t.Errorf("/%s %s %q (write %s) = %q", leaf.Branch, concrete, probe, leaf.Path, setOut)
		}
		if !rule.SetAllowed() && !strings.Contains(setOut, "error:") {
			t.Errorf("/%s %s <value> unexpectedly succeeded (whitelisted, W-REQ-14)", leaf.Branch, concrete)
		}
		unsetOut := s.handleCommand("/" + leaf.Branch + " unset " + concrete)
		if rule.UnsetAllowed() && strings.Contains(unsetOut, "error:") {
			t.Errorf("/%s unset %s (%s) = %q", leaf.Branch, concrete, leaf.Path, unsetOut)
		}
		if !rule.UnsetAllowed() && !strings.Contains(unsetOut, "error:") {
			t.Errorf("/%s unset %s unexpectedly succeeded (whitelisted, W-REQ-14)", leaf.Branch, concrete)
		}
	}

	// redaction.yaml leaf: projects.<workspace>.policy read/write/reset.
	redactionPath := "projects." + ws + ".policy"
	if out := s.handleCommand("/redaction " + redactionPath); !strings.Contains(out, "mask") {
		t.Errorf("/redaction %s = %q, want the stored policy", redactionPath, out)
	}
	if out := s.handleCommand("/redaction " + redactionPath + " send"); strings.Contains(out, "error:") {
		t.Errorf("/redaction %s send = %q", redactionPath, out)
	}
	if out := s.handleCommand("/redaction " + redactionPath); !strings.Contains(out, "send") {
		t.Errorf("/redaction %s after set = %q", redactionPath, out)
	}
	if out := s.handleCommand("/redaction unset " + redactionPath); strings.Contains(out, "error:") {
		t.Errorf("/redaction unset %s = %q", redactionPath, out)
	}
	// The redaction root offers the concrete leaf path and unset completion.
	if vals := completionValues(s, "/redaction "); !vals[redactionPath] || !vals["unset"] {
		t.Errorf("/redaction completion missing %q or unset: %v", redactionPath, vals)
	}
	if vals := completionValues(s, "/redaction unset "); !vals[redactionPath] {
		t.Errorf("/redaction unset completion missing %q: %v", redactionPath, vals)
	}
}

// TestConfigCoverageTUIOperations asserts every operation node of the menu
// trees is routed by the TUI without an "unknown operation" dead end: the
// menu-source operations run directly, the redaction operations run through
// the live redaction flow and the shared CLI applet operations
// (mcp:enable|disable|expose|probe|call|login|logout, permissions:mode) reach
// the applet hook with the addressed file.
func TestConfigCoverageTUIOperations(t *testing.T) {
	s, ws := newTUICoverageSession(t)
	type call struct{ command, op string }
	var calls []call
	s.opts.AppletOperation = func(command, op string, args []string) (string, error) {
		calls = append(calls, call{command: command, op: op})
		return "ok", nil
	}
	trees := []*menu.Tree{config.BuildMenuTree(), config.BuildRedactionMenuTree(config.DefaultDir(), ws)}
	applet := covspec.AppletRoutedOps()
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
			if branch == config.BranchRedaction {
				out := s.handleCommand("/" + branch + " " + op)
				if strings.Contains(out, "unknown redaction operation") || strings.Contains(out, "unknown operation") {
					t.Errorf("/%s %s rejected: %q", branch, op, out)
				}
				continue
			}
			if applet[path] {
				before := len(calls)
				out := s.handleCommand("/" + branch + " " + op + " probe-arg")
				if strings.Contains(out, "error:") || strings.Contains(out, "unknown operation") {
					t.Errorf("/%s %s rejected: %q", branch, op, out)
				}
				if len(calls) != before+1 {
					t.Errorf("/%s %s did not reach the applet hook (calls=%v)", branch, op, calls)
					continue
				}
				if got := calls[len(calls)-1]; got.command != branch || got.op != op {
					t.Errorf("/%s %s reached the applet hook as %+v", branch, op, got)
				}
				continue
			}
			out := s.handleCommand("/" + branch + " " + op)
			if strings.Contains(out, "unknown operation") || strings.Contains(out, "unknown "+branch+" operation") {
				t.Errorf("/%s %s rejected by the TUI dispatcher: %q", branch, op, out)
			}
		}
	}
	if checked < 45 {
		t.Errorf("TUI operations checked = %d, want >= 45", checked)
	}
	// The /models provider|model sub-operation groups documented by
	// W-TREE-TUI have no menu tree node and are routed through the shared
	// applet hook with the addressed file (W-REQ-13, D-130 5.5).
	for _, op := range []string{"provider", "model"} {
		before := len(calls)
		out := s.handleCommand("/models " + op + " list")
		if strings.Contains(out, "error:") || strings.Contains(out, "unknown operation") {
			t.Errorf("/models %s list rejected: %q", op, out)
		}
		if len(calls) != before+1 || calls[len(calls)-1].command != "models" || calls[len(calls)-1].op != op {
			t.Errorf("/models %s list did not reach the models applet hook: calls=%v", op, calls)
		}
	}
	// Completion offers the sub-operation groups and their sub-commands.
	ps, pws := newTUICoverageSession(t)
	var gotArgs []string
	ps.opts.AppletOperation = func(command, op string, args []string) (string, error) {
		gotArgs = append([]string(nil), args...)
		return "ok", nil
	}
	if vals := completionValues(ps, "/models "); !vals["provider"] || !vals["model"] {
		t.Errorf("/models completion missing provider/model: %v", vals)
	}
	for _, tc := range []struct{ text, want string }{
		{"/models provider ", "list"},
		{"/models provider ", "remove"},
		{"/models model ", "list"},
		{"/models model ", "default"},
	} {
		if vals := completionValues(ps, tc.text); !vals[tc.want] {
			t.Errorf("%q completion missing %q: %v", tc.text, tc.want, vals)
		}
	}
	// The file addressed by --path FILE is forwarded to the models applet
	// (W-REQ-15).
	projectModels := projectConfigPath(pws, "models.yaml")
	if out := ps.handleCommand("/models --path " + projectModels + " provider list"); strings.Contains(out, "error:") {
		t.Errorf("/models --path provider list = %q", out)
	}
	if len(gotArgs) == 0 || !strings.HasPrefix(gotArgs[len(gotArgs)-1], "--path=") {
		t.Errorf("/models --path provider list did not forward --path: %v", gotArgs)
	}
}

// TestConfigCoverageTUIProjectFiles asserts the project analogues (W-REQ-15):
// every leaf of .we/config.yaml, .we/models.yaml and .we/mcp.yaml is
// reachable through the TUI addressing options, and TAB completion on the
// addressed file expands the template instances from that file (no literal
// <name> dead ends).
func TestConfigCoverageTUIProjectFiles(t *testing.T) {
	s, ws := newTUICoverageSession(t)
	leaves := tuiCoverageLeaves(t)
	for _, branch := range []string{config.BranchConfig, config.BranchModels, config.BranchMCP} {
		branch := branch
		t.Run(branch, func(t *testing.T) {
			file := config.BranchFiles[branch]
			project := projectConfigPath(ws, file)
			prefix := "/" + branch + " --path " + project
			if branch == config.BranchMCP {
				prefix = "/mcp --scope project --project " + ws
			}
			seed := []string{
				prefix + " add --name " + covspec.MCPServerStdio + " --command /bin/echo",
				prefix + " add --name " + covspec.MCPServerHTTP + " --url https://example.com/mcp",
			}
			switch branch {
			case config.BranchConfig:
				seed = []string{prefix + " theme gost"}
			case config.BranchModels:
				seed = []string{
					prefix + " add --provider " + covspec.ProviderName + " --model " + covspec.ModelID + " --api openai-completions --base-url http://127.0.0.1:1",
				}
			}
			for _, cmd := range seed {
				if out := s.handleCommand(cmd); strings.Contains(out, "error:") {
					t.Fatalf("seed %q = %q", cmd, out)
				}
			}
			// TAB on the addressed file completes the leaf paths and the
			// concrete template instances of that file, never literal <name>.
			head := prefix + " "
			rootItems := completionList(s, head)
			assertNoLiteralTemplateTokens(t, head, rootItems)
			root := completionValues(s, head)
			for _, item := range []string{"--path", "--scope", "--project"} {
				if branch != config.BranchMCP && item != "--path" {
					continue
				}
				if !root[item] {
					t.Errorf("%s completion missing addressing option %q: %v", head, item, root)
				}
			}
			unsetVals := completionValues(s, prefix+" unset ")
			base := newTUIConfigBase(s)
			base.Service().Path = project
			checked := 0
			for _, leaf := range leaves {
				if leaf.Branch != branch {
					continue
				}
				checked++
				concrete := covspec.ConcretePath(leaf.Rel, ws)
				if !root[concrete] {
					t.Errorf("%s completion missing concrete leaf %q (schema %s)", head, concrete, leaf.Path)
				}
				if out := s.handleCommand(prefix + " " + concrete); strings.Contains(out, "error:") {
					t.Errorf("%s read %s = %q", head, leaf.Path, out)
					continue
				}
				rule, _ := covspec.RuleFor(leaf.Path)
				probe := covspec.Probe(base, leaf.Branch+":"+concrete, leaf.Path, leaf.Kind)
				if rule.Telemetry {
					probe = "false"
				}
				if !unsetVals[concrete] {
					t.Errorf("%s unset completion missing concrete leaf %q (schema %s)", head, concrete, leaf.Path)
				}
				if strings.HasPrefix(leaf.Path, "config:provider-auto-resume.") {
					for _, command := range []string{prefix + " " + concrete + " " + probe, prefix + " unset " + concrete} {
						if out := s.handleCommand(command); !strings.Contains(out, "user-only") {
							t.Errorf("%s: want user-only error, got %q", command, out)
						}
					}
					continue
				}
				setOut := s.handleCommand(prefix + " " + concrete + " " + probe)
				if rule.SetAllowed() && strings.Contains(setOut, "error:") {
					t.Errorf("%s write %s = %q: %q", head, leaf.Path, probe, setOut)
				}
				if !rule.SetAllowed() && !rule.Telemetry && !strings.Contains(setOut, "error:") {
					t.Errorf("%s write %s unexpectedly succeeded (whitelisted, W-REQ-14)", head, leaf.Path)
				}
				unsetOut := s.handleCommand(prefix + " unset " + concrete)
				if rule.UnsetAllowed() && strings.Contains(unsetOut, "error:") {
					t.Errorf("%s unset %s = %q", head, leaf.Path, unsetOut)
				}
				if !rule.UnsetAllowed() && !strings.Contains(unsetOut, "error:") {
					t.Errorf("%s unset %s unexpectedly succeeded (whitelisted, W-REQ-14)", head, leaf.Path)
				}
			}
			if checked == 0 {
				t.Errorf("project analogue %s has no leaves", project)
			}
		})
	}
	// Template instances of the project .we/mcp.yaml are expanded by TAB even
	// for a server that exists only in the project file (W-REQ-15).
	if out := s.handleCommand("/mcp --scope project add projonly --command /bin/echo"); strings.Contains(out, "error:") {
		t.Fatalf("seed project mcp: %q", out)
	}
	for _, text := range []string{
		"/mcp --scope project ",
		"/mcp --scope project servers ",
		"/mcp --scope project servers projonly ",
		"/mcp --scope project unset ",
		"/mcp --path " + projectConfigPath(ws, "mcp.yaml") + " servers ",
	} {
		items := completionList(s, text)
		assertNoLiteralTemplateTokens(t, text, items)
	}
	if vals := completionValues(s, "/mcp --scope project "); !vals["servers.projonly.command"] {
		t.Errorf("/mcp --scope project completion missing project server leaf: %v", vals)
	}
	if vals := completionValues(s, "/mcp --scope project servers "); !vals["projonly.command"] {
		t.Errorf("/mcp --scope project servers completion missing projonly.command: %v", vals)
	}
	if vals := completionValues(s, "/mcp --scope project unset "); !vals["servers.projonly.args"] || !vals["servers.projonly.command"] {
		t.Errorf("/mcp --scope project unset completion missing project server leaves: %v", vals)
	}
	if out := s.handleCommand("/mcp --scope project servers.projonly.command"); !strings.Contains(out, "/bin/echo") {
		t.Errorf("project server read = %q", out)
	}
}

// TestConfigCoverageTUIFileCommands asserts the TUI command surface parity
// (W-REQ-13, W-INV-03): every per-file state branch has a registered slash
// command whose description documents every operation node of the branch
// tree, and the shared applet operations are documented by their command.
func TestConfigCoverageTUIFileCommands(t *testing.T) {
	s := setupTestSession(t)
	tree := config.BuildMenuTree()
	branches := make([]string, 0, len(tree.Root().Children))
	for _, branch := range tree.Root().Children {
		branches = append(branches, branch.ID)
		cmd, ok := s.lookupCommand("/" + branch.ID)
		if !ok {
			t.Errorf("TUI registry is missing the per-file command /%s", branch.ID)
			continue
		}
		for _, ch := range branch.Children {
			if ch.Kind != menu.KindOperation {
				continue
			}
			if !strings.Contains(cmd.Description, ch.ID) {
				t.Errorf("/%s description does not document operation %q (W-INV-03)", branch.ID, ch.ID)
			}
		}
	}
	if len(branches) != 7 {
		t.Errorf("config.BuildMenuTree() branches = %d, want 7 (plus redaction.yaml)", len(branches))
	}
	redaction, ok := s.lookupCommand("/redaction")
	if !ok {
		t.Fatal("TUI registry is missing /redaction")
	}
	for _, op := range []string{"status", "policy", "reset", "preview"} {
		if !strings.Contains(redaction.Description, op) {
			t.Errorf("/redaction description does not document operation %q", op)
		}
	}
	for _, branch := range configBranchNames() {
		if _, ok := s.lookupCommand("/" + branch); !ok {
			t.Errorf("TUI registry is missing file command /%s", branch)
		}
	}
}

// EOF: "config_coverage_test.go"
