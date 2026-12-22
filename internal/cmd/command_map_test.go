// File: "command_map_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
)

// TestCommandMapTreesAndBindings is the SPEC-W drift gate (W-INV-02,
// W-INV-03, W-INV-05, BUG 0067): the normative command trees and parameter
// bindings of doc/SPEC/SPEC-W-command-map.md are compared with the CLI
// applets, the TUI command registry and the Go structs of the state files.
func TestCommandMapTreesAndBindings(t *testing.T) {
	root := commandMapRoot(t)
	docBytes, err := os.ReadFile(filepath.Join(root, "doc", "SPEC", "SPEC-W-command-map.md"))
	if err != nil {
		t.Fatalf("read SPEC-W: %v", err)
	}
	doc := string(docBytes)
	cliBlock := commandMapBlock(t, doc, "## 3.", "## 4.")
	tuiBlock := commandMapBlock(t, doc, "## 4.", "## 5.")

	// W-TREE-TUI ↔ internal/tui/command_registry.go
	registry := tuiRegistryCommands(t, filepath.Join(root, "internal", "tui", "command_registry.go"))
	treeTUI := commandMapTUICommands(tuiBlock)
	if len(treeTUI) < 20 {
		t.Fatalf("W-TREE-TUI parsed only %d commands; tree block layout changed", len(treeTUI))
	}
	for _, name := range sortedKeys(registry) {
		if !treeTUI[name] {
			t.Errorf("W-TREE-TUI missing TUI command %s (W-INV-03)", name)
		}
	}
	for _, name := range sortedKeys(treeTUI) {
		if registry[name] {
			continue
		}
		if name == "/skill" {
			// /skill:<name> is a dynamic command enabled by
			// enable-skill-commands, not a registry entry.
			continue
		}
		t.Errorf("registry missing TUI command %s listed in W-TREE-TUI (W-INV-02)", name)
	}

	// W-TREE-CLI ↔ builtinApplets()/fileCommandSpecs
	applets := builtinApplets()
	treeCLI := commandMapCLICommands(cliBlock)
	if len(treeCLI) < 10 {
		t.Fatalf("W-TREE-CLI parsed only %d commands; tree block layout changed", len(treeCLI))
	}
	for name := range applets {
		if !treeCLI[name] {
			t.Errorf("W-TREE-CLI missing CLI command %q (W-INV-03)", name)
		}
	}
	for name := range treeCLI {
		if _, ok := applets[name]; ok {
			continue
		}
		if name == "help" {
			// `we help [<command>]` is handled before applet dispatch.
			continue
		}
		t.Errorf("CLI applets missing command %q listed in W-TREE-CLI (W-INV-02)", name)
	}

	// File-command operations from fileCommandSpecs must be present in the
	// normative CLI tree section of their command.
	for _, spec := range append([]fileCommandSpec{{name: "config", ops: []string{"show", "validate", "reload"}}}, fileCommandSpecs...) {
		section := commandMapCLISection(cliBlock, spec.name)
		if section == "" {
			t.Errorf("W-TREE-CLI missing section for %q", spec.name)
			continue
		}
		for _, op := range spec.ops {
			re := regexp.MustCompile(`(^|[\s|(),])` + regexp.QuoteMeta(op) + `($|[\s|(),])`)
			if !re.MatchString(section) {
				t.Errorf("W-TREE-CLI section %q missing operation %q", spec.name, op)
			}
		}
	}

	// W-BIND ↔ Go structs of the state files.
	bindings := commandMapBindings(doc)
	if len(bindings) < 150 {
		t.Fatalf("W-BIND parsed only %d bindings; table format changed", len(bindings))
	}
	structs := commandMapStructs(t, root)
	for _, b := range bindings {
		pkg, ok := commandMapBindPackages[b.file]
		if !ok {
			t.Errorf("W-BIND unknown state file %q (%s)", b.file, b.raw)
			continue
		}
		pkgStructs := structs[pkg]
		if pkgStructs == nil {
			t.Errorf("W-BIND cannot inspect package %q", pkg)
			continue
		}
		st, ok := pkgStructs[b.structName]
		if !ok {
			t.Errorf("W-BIND %s: struct %s not found in %s", b.raw, b.structName, pkg)
			continue
		}
		wantType := normalizeBindingType(b.typ)
		if b.nested == "" {
			got, ok := st[b.attr]
			if !ok {
				t.Errorf("W-BIND %s: field %s.%s not found in %s", b.raw, b.structName, b.attr, pkg)
				continue
			}
			if got == wantType {
				continue
			}
			// A dynamic key suffix ([<action>], [<workspace>], ...) binds the
			// map value type of the field.
			if b.attrIndex != "" && got == "map[string]"+wantType {
				continue
			}
			t.Errorf("W-BIND %s: field %s.%s has type %q, want %q", b.raw, b.structName, b.attr, got, wantType)
			continue
		}
		// Nested map/slice bindings name the outer field and the leaf field;
		// the outer field must exist and the leaf field must carry the type.
		if _, ok := st[b.attr]; !ok {
			t.Errorf("W-BIND %s: field %s.%s not found in %s", b.raw, b.structName, b.attr, pkg)
			continue
		}
		if !commandMapFieldTypeExists(pkgStructs, b.nested, wantType) {
			t.Errorf("W-BIND %s: no field %q with type %q in %s", b.raw, b.nested, wantType, pkg)
		}
	}

	// W-INV-01/W-REQ-07: forbidden get/set/show verbs must not appear in
	// the help, registry, manual, man pages or SPEC documents.
	forbidden := []string{
		"redaction policy set",
		"redaction policy show",
		"redaction policy get",
	}
	guarded := []string{
		"internal/cmd/help.go",
		"internal/tui/command_registry.go",
		"doc/manual/manual.ru.md",
		"doc/manual/manual.en.md",
		"doc/man/we.1",
		"doc/man/we.ru.1",
		"doc/SPEC/SPEC-V-tui-commands.md",
		"doc/SPEC/SPEC-D-interfaces.md",
		"doc/SPEC/SPEC-W-command-map.md",
		"internal/tui/testdata/golden/help-80x24.txt",
	}
	for _, rel := range guarded {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Errorf("read %s: %v", rel, err)
			continue
		}
		text := strings.ToLower(string(data))
		for _, bad := range forbidden {
			if strings.Contains(text, bad) {
				t.Errorf("%s documents forbidden grammar %q (W-INV-01)", rel, bad)
			}
		}
	}
}

// TestCommandMapOperationParity is the SPEC-W operation set gate (W-REQ-13,
// W-INV-03, D-130 5.5): the operation nodes of config.BuildMenuTree() and the
// CLI operation sets of fileCommandSpecs must agree, every operation must be
// documented in the normative CLI tree and routed by the CLI dispatcher.
func TestCommandMapOperationParity(t *testing.T) {
	// Operations that are flags or sub-operation groups rather than menu tree
	// operation nodes (W-TREE-CLI documents them separately).
	notInTree := map[string]map[string]bool{
		"models": {"provider": true, "model": true},
		"keys":   {"--defaults": true, "defaults": true, "--interactive": true},
	}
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
	for _, spec := range fileCommandSpecs {
		ops := map[string]bool{}
		for _, op := range spec.ops {
			ops[op] = true
		}
		if treeOps[spec.name] == nil {
			// redaction.yaml is a dynamic tree (stored workspaces plus the
			// current one): its operation set is pinned by BuildRedactionMenuTree.
			if spec.name != config.BranchRedaction {
				t.Errorf("fileCommandSpecs %q has no menu tree branch", spec.name)
			}
			continue
		}
		for op := range ops {
			if notInTree[spec.name][op] {
				continue
			}
			if !treeOps[spec.name][op] {
				t.Errorf("CLI operation %s:%s is not a menu tree operation node (W-REQ-13)", spec.name, op)
			}
		}
		for op := range treeOps[spec.name] {
			if !ops[op] {
				t.Errorf("menu tree operation %s:%s is missing from fileCommandSpecs (W-INV-03)", spec.name, op)
			}
		}
	}
	// Every config.yaml tree operation must be a host operation: CLI-only host
	// operations (init, path, migrate, edit, reset) are documented separately in
	// W-TREE-CLI and intentionally have no menu tree node.
	for op := range treeOps[config.BranchConfig] {
		if !configHostOps[op] {
			t.Errorf("menu tree operation config:%s is missing from configHostOps", op)
		}
	}

	// Every operation is documented in W-TREE-CLI and routed by the CLI
	// without an unknown-operation rejection (an isolated agent directory
	// keeps any writes local).
	block := commandMapBlock(t, readSPECW(t), "## 3.", "## 4.")
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Chdir(ws)
	commands := []string{"config", "models", "keys", "mcp", "permissions", "trust", "auth", "redaction"}
	checked := 0
	for _, name := range commands {
		section := commandMapCLISection(block, name)
		if section == "" {
			t.Errorf("W-TREE-CLI missing section for %q", name)
			continue
		}
		ops := map[string]bool{}
		for op := range treeOps[name] {
			ops[op] = true
		}
		if name == config.BranchRedaction {
			for _, op := range []string{"status", "policy", "reset", "preview"} {
				ops[op] = true
			}
		}
		for op := range ops {
			checked++
			re := regexp.MustCompile("(^|[\\s|(),])" + regexp.QuoteMeta(op) + "($|[\\s|(),])")
			if !re.MatchString(section) {
				t.Errorf("W-TREE-CLI section %q missing operation %q", name, op)
			}
			_, out, errOut := runMainWithIO(t, "", name, op)
			if strings.Contains(errOut, "unknown operation") || strings.Contains(errOut, "unknown subcommand") ||
				strings.Contains(out, "unknown operation") || strings.Contains(out, "unknown subcommand") {
				t.Errorf("we %s %s rejected by the CLI dispatcher: out=%q err=%q", name, op, out, errOut)
			}
		}
	}
	if checked < 40 {
		t.Errorf("operation parity checked only %d operations", checked)
	}
}

// TestAppletOperationRouting covers the shared implementation behind the TUI
// operations mcp enable|disable|expose|... and permissions mode (D-130 5.5):
// the TUI hook must reach the same CLI applets and fail closed otherwise.
func TestAppletOperationRouting(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	if err := os.WriteFile(filepath.Join(dir, "mcp.yaml"), []byte("servers:\n  srv1:\n    url: https://example.com/mcp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ op, arg, want string }{
		{"enable", "srv1", "mcp server srv1: enabled"},
		{"disable", "srv1", "mcp server srv1: disabled"},
		{"expose", "srv1", "mcp server srv1 exposure"},
	} {
		args := []string{"srv1"}
		if tc.op == "expose" {
			args = []string{"srv1", "codemode"}
		}
		out, err := runAppletOperation(context.Background(), "mcp", tc.op, args)
		if err != nil || !strings.Contains(out, tc.want) {
			t.Errorf("mcp %s = %q err=%v, want %q", tc.op, out, err, tc.want)
		}
	}
	if _, err := runAppletOperation(context.Background(), "mcp", "enable", []string{"missing"}); err == nil {
		t.Error("mcp enable unknown server unexpectedly succeeded")
	}
	if out, err := runAppletOperation(context.Background(), "permissions", "mode", []string{"ask"}); err != nil ||
		!strings.Contains(out, "permission-mode: ask") {
		t.Errorf("permissions mode ask = %q err=%v", out, err)
	}
	if out, err := runAppletOperation(context.Background(), "permissions", "mode", nil); err != nil ||
		!strings.Contains(out, "permission-mode: ask") {
		t.Errorf("permissions mode = %q err=%v", out, err)
	}
	if out, err := runAppletOperation(context.Background(), "models", "provider", []string{"list"}); err != nil ||
		!strings.Contains(out, "no providers configured") {
		t.Errorf("models provider list = %q err=%v", out, err)
	}
	if _, err := runAppletOperation(context.Background(), "models", "model", []string{"list", "--provider", "p1"}); err != nil {
		t.Errorf("models model list err=%v", err)
	}
	if _, err := runAppletOperation(context.Background(), "models", "provider", []string{"bogus"}); err == nil {
		t.Error("models provider unknown subcommand unexpectedly succeeded")
	}
	if _, err := runAppletOperation(context.Background(), "mcp", "list", nil); err == nil {
		t.Error("unsupported applet operation unexpectedly succeeded")
	}
	if _, err := runAppletOperation(context.Background(), "config", "show", nil); err == nil {
		t.Error("unsupported command unexpectedly succeeded")
	}
}

// readSPECW returns the normative command map document.
func readSPECW(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(commandMapRoot(t), "doc", "SPEC", "SPEC-W-command-map.md"))
	if err != nil {
		t.Fatalf("read SPEC-W: %v", err)
	}
	return string(data)
}

// TestCommandMapFileVerbRejection checks that the get/set verbs are rejected
// with exit code 2 for all eight file commands (W-REQ-07, BUG 0067).
func TestCommandMapFileVerbRejection(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Chdir(ws)
	commands := []string{"config", "models", "keys", "mcp", "permissions", "trust", "auth", "redaction"}
	for _, name := range commands {
		code, _, errOut := runMainWithIO(t, "", name, "get", "theme")
		if code != 2 {
			t.Errorf("we %s get theme: code=%d err=%q, want 2", name, code, errOut)
		}
		if name == "auth" {
			// `auth set` is a canonical operation (SPEC-D 2.4c), not a verb.
			continue
		}
		code, _, errOut = runMainWithIO(t, "", name, "set", "theme", "dark")
		if code != 2 {
			t.Errorf("we %s set theme dark: code=%d err=%q, want 2", name, code, errOut)
		}
	}
	for _, args := range [][]string{
		{"redaction", "policy", "set", "mask"},
		{"redaction", "policy", "show"},
		{"redaction", "policy", "get"},
	} {
		code, _, errOut := runMainWithIO(t, "", args...)
		if code != 2 || !strings.Contains(errOut, "use: we redaction policy [ask|mask|send]") {
			t.Errorf("we %v: code=%d err=%q, want 2 with canonical hint", args, code, errOut)
		}
	}
}

func commandMapRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "doc", "SPEC", "SPEC-W-command-map.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("repository root with doc/SPEC/SPEC-W-command-map.md not found")
		}
		dir = parent
	}
}

// commandMapBlock returns the first fenced plain-text block between the start
// and end headings of SPEC-W.
func commandMapBlock(t *testing.T, doc, startHeading, endHeading string) string {
	t.Helper()
	start := strings.Index(doc, startHeading)
	if start < 0 {
		t.Fatalf("SPEC-W missing section %q", startHeading)
	}
	rest := doc[start+len(startHeading):]
	if end := strings.Index(rest, endHeading); end >= 0 {
		rest = rest[:end]
	}
	fence := strings.Index(rest, "```")
	if fence < 0 {
		t.Fatalf("SPEC-W section %q has no fenced tree block", startHeading)
	}
	rest = rest[fence+3:]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[nl+1:]
	}
	close := strings.Index(rest, "```")
	if close < 0 {
		t.Fatalf("SPEC-W section %q has no closing fence", startHeading)
	}
	block := rest[:close]
	if strings.TrimSpace(block) == "" {
		t.Fatalf("SPEC-W section %q tree block is empty", startHeading)
	}
	return block
}

var (
	commandMapTUIRe     = regexp.MustCompile(`(^|[|\s(])/([a-z][a-z0-9-]*)`)
	commandMapCLILineRe = regexp.MustCompile(`^[\x{251c}\x{2514}]\x{2500}\x{2500} (.*)$`)
	commandMapNameRe    = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	commandMapBracketRe = regexp.MustCompile(`<[^>]*>|\[[^\]]*]`)
)

func commandMapTUICommands(block string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(block, "\n") {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "/<") {
			// /<prompt-template> and similar templates are not commands.
			continue
		}
		for _, m := range commandMapTUIRe.FindAllStringSubmatch(line, -1) {
			out["/"+m[2]] = true
		}
	}
	return out
}

func commandMapCLICommands(block string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(block, "\n") {
		m := commandMapCLILineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		rest := commandMapBracketRe.ReplaceAllString(m[1], " ")
		if idx := strings.IndexByte(rest, '#'); idx >= 0 {
			rest = rest[:idx]
		}
		for _, alt := range strings.Split(rest, "|") {
			fields := strings.Fields(alt)
			if len(fields) == 0 {
				continue
			}
			name := fields[0]
			if strings.HasPrefix(name, "-") || !commandMapNameRe.MatchString(name) {
				continue
			}
			out[name] = true
		}
	}
	return out
}

// commandMapCLISection returns the tree text of one top-level CLI command.
func commandMapCLISection(block, name string) string {
	lines := strings.Split(block, "\n")
	start := -1
	prefix := "\u251c\u2500\u2500 " + name
	alt := "\u2514\u2500\u2500 " + name
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) || strings.HasPrefix(line, alt) {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(lines[start])
	for _, line := range lines[start+1:] {
		if strings.HasPrefix(line, "\u251c\u2500\u2500 ") || strings.HasPrefix(line, "\u2514\u2500\u2500 ") {
			break
		}
		b.WriteString("\n")
		b.WriteString(line)
	}
	return b.String()
}

func tuiRegistryCommands(t *testing.T, path string) map[string]bool {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	out := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || key.Name != "Name" {
			return true
		}
		lit, ok := kv.Value.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		var value string
		if err := json.Unmarshal([]byte(lit.Value), &value); err != nil {
			return true
		}
		if strings.HasPrefix(value, "/") && !strings.ContainsAny(value, " \t") {
			out[value] = true
		}
		return true
	})
	if len(out) == 0 {
		t.Fatalf("no TUI commands parsed from %s", path)
	}
	return out
}

// commandMapBinding is one parsed W-BIND row: `<file>:<Struct>.<attr> — <type>`.
type commandMapBinding struct {
	file       string
	structName string
	attr       string
	attrIndex  string
	nested     string
	typ        string
	raw        string
}

var commandMapBindingRe = regexp.MustCompile("([a-z]+\\.yaml):([A-Za-z0-9_]+)\\.([A-Za-z0-9_]+)(\\[[^]]*])?(?:\\.([A-Za-z0-9_]+))?(?:\\[[^]]*])? \\x{2014} ([^\\x60]+)")

func commandMapBindings(doc string) []commandMapBinding {
	var out []commandMapBinding
	for _, line := range strings.Split(doc, "\n") {
		m := commandMapBindingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		out = append(out, commandMapBinding{
			file:       m[1],
			structName: m[2],
			attr:       m[3],
			attrIndex:  m[4],
			nested:     m[5],
			typ:        strings.TrimSpace(m[6]),
			raw:        strings.TrimSpace(line),
		})
	}
	return out
}

var commandMapBindPackages = map[string]string{
	"config.yaml":      "internal/config",
	"models.yaml":      "internal/config",
	"keybindings.yaml": "internal/config",
	"auth.yaml":        "internal/config",
	"redaction.yaml":   "internal/config",
	"mcp.yaml":         "pkg/mcp",
	"permissions.yaml": "internal/perm",
	"trust.yaml":       "pkg/trust",
}

var commandMapQualifiers = regexp.MustCompile(`\b(?:config|perm|trust|mcp)\.`)

func normalizeBindingType(typ string) string {
	return commandMapQualifiers.ReplaceAllString(strings.TrimSpace(typ), "")
}

// commandMapStructs parses struct declarations of the state-file packages:
// package dir → struct name → field name → rendered Go type.
func commandMapStructs(t *testing.T, root string) map[string]map[string]map[string]string {
	t.Helper()
	dirs := map[string]string{
		"internal/config": filepath.Join(root, "internal", "config"),
		"pkg/mcp":         filepath.Join(root, "pkg", "mcp"),
		"internal/perm":   filepath.Join(root, "internal", "perm"),
		"pkg/trust":       filepath.Join(root, "pkg", "trust"),
	}
	out := map[string]map[string]map[string]string{}
	for pkg, dir := range dirs {
		out[pkg] = commandMapPackageStructs(t, dir)
	}
	return out
}

func commandMapPackageStructs(t *testing.T, dir string) map[string]map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	structs := map[string]map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok || st.Fields == nil {
					continue
				}
				fields := map[string]string{}
				for _, field := range st.Fields.List {
					typ := commandMapTypeString(fset, field.Type)
					for _, ident := range field.Names {
						fields[ident.Name] = typ
					}
				}
				structs[ts.Name.Name] = fields
			}
		}
	}
	return structs
}

func commandMapTypeString(fset *token.FileSet, expr ast.Expr) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, expr); err != nil {
		return ""
	}
	return buf.String()
}

func commandMapFieldTypeExists(structs map[string]map[string]string, field, typ string) bool {
	for _, fields := range structs {
		if got, ok := fields[field]; ok && got == typ {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// EOF: "command_map_test.go"
