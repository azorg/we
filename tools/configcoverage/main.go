// File: "main.go"

// Command configcoverage verifies the live configuration accessibility matrix
// doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv (INV-CFG-002, SPEC-W W-REQ-13/14/15,
// plan 0090 S4).
//
// The expected rows are derived from the code: every option leaf of
// config.BuildMenuTree(), the redaction.yaml leaf
// projects.<workspace>.policy, the documented aggregate/alias rows and the
// W-REQ-14 exception whitelist (tools/configcoverage/covspec). The gate fails
// on a missing or unknown row, on a wrong type column, on a status other than
// PASS/PASS-OP/PASS-RO, on a restricted row without the W-REQ-14 citation, on
// an exception that is not in the W-REQ-14 whitelist and on any stale
// FAIL/DEAD_ marker.
//
// The behavioural assertions (CLI/TUI read/write/reset for every leaf, TAB
// completion chains, project files and operations) run in the
// TestConfigCoverage tests of internal/config, internal/cmd and internal/tui;
// make config-coverage-check runs both the tests and this verifier.
package main

import (
	"bytes"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/tools/configcoverage/covspec"
)

// matrixPath is the live matrix verified by the gate.
const matrixPath = "doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv"

// header is the fixed column layout of the live matrix.
var header = []string{
	"Файл", "Путь", "Тип", "CLI_путь", "TUI_путь", "TUI_автодополнение", "Статус", "Примечание",
}

// row is one parsed matrix row.
type row struct {
	File       string
	Path       string
	Type       string
	CLI        string
	TUI        string
	Completion string
	Status     string
	Note       string
}

// key identifies a matrix row.
type key struct {
	file string
	path string
}

// expectation is a canonical matrix row derived from the code.
type expectation struct {
	row        row
	restricted bool

	// noteRequired requires a non-empty note (aggregate rows and the
	// W-REQ-14 exceptions).
	noteRequired bool
}

func main() {
	root := flag.String("root", ".", "repository root")
	write := flag.Bool("write", false, "regenerate the live matrix from the schema, preserving notes")
	flag.Parse()
	if *write {
		if err := writeMatrix(*root); err != nil {
			fmt.Fprintf(os.Stderr, "config-coverage-check: %v\n", err)
			os.Exit(2)
		}
		fmt.Printf("config-coverage-check: wrote %s from the schema\n", matrixPath)
		return
	}
	findings, total, err := check(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config-coverage-check: %v\n", err)
		os.Exit(2)
	}
	for _, f := range findings {
		fmt.Println(f)
	}
	if len(findings) > 0 {
		fmt.Fprintf(os.Stderr, "config-coverage-check: %d finding(s) in %s\n", len(findings), matrixPath)
		os.Exit(1)
	}
	fmt.Printf("config-coverage-check: ok (live matrix %s matches the schema, %d rows)\n", matrixPath, total)
}

// writeMatrix regenerates the live matrix in canonical order from the schema
// expectations. Notes are preserved per row; stale dead-end explanations of
// the pre-S1 audit are dropped and W-REQ-14 exceptions always carry the
// SPEC-W W-REQ-14 citation.
func writeMatrix(root string) error {
	expected, err := expectedRows()
	if err != nil {
		return err
	}
	path := filepath.Join(root, filepath.FromSlash(matrixPath))
	notes := map[key]string{}
	// #nosec G304 -- reads repository matrix/config files under the explicit root
	if data, rerr := os.ReadFile(path); rerr == nil {
		if rows, perr := parseMatrix(string(data)); perr == nil {
			for _, r := range rows {
				notes[key{file: r.File, path: r.Path}] = r.Note
			}
		}
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Comma = '\t'
	if err := w.Write(header); err != nil {
		return err
	}
	for _, exp := range expected {
		r := exp.row
		note := coverageNote(notes[key{file: r.File, path: r.Path}], exp)
		if err := w.Write([]string{
			r.File, r.Path, r.Type, r.CLI, r.TUI, r.Completion, r.Status, note,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	// #nosec G306 -- writes a repository matrix file (0644)
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// staleNoteFragments are the pre-S1 audit dead-end explanations that no
// longer describe the code and are dropped on regeneration.
var staleNoteFragments = []string{
	"TUI TAB/дерево: литеральный шаблон <name>/<id>/<provider>/<workspace>/rules[] не исполним; точечный путь с конкретным именем работает",
	"TUI TAB: сегменты через пробел (напр. /config redaction markers prefix) → ошибка; нужен точечный путь",
	"полная пересъёмка гейтом — S4",
	"остаётся тупик литерального шаблона servers.<name>.* в TAB (конкретные экземпляры — S4)",
}

// coverageNote cleans a preserved note and ensures the W-REQ-14 citation of
// restricted rows.
func coverageNote(note string, exp expectation) string {
	note = strings.TrimSpace(note)
	for _, frag := range staleNoteFragments {
		note = strings.ReplaceAll(note, frag, "")
	}
	note = strings.TrimSpace(strings.Trim(note, ";"))
	note = strings.TrimSpace(strings.ReplaceAll(note, "; ;", ";"))
	if exp.restricted && !strings.Contains(note, "W-REQ-14") {
		citation := wreq14Citation(exp.row)
		if note == "" {
			return citation
		}
		return citation + "; " + note
	}
	return note
}

// wreq14Citation returns the standard W-REQ-14 note of a restricted row.
func wreq14Citation(r row) string {
	switch r.TUI {
	case "OP_ONLY":
		return "W-REQ-14: operation-only лист (управление операциями; чтение и подсказки доступны)"
	case "SET_RESTRICTED":
		return "W-REQ-14: запись ограничена валидацией/операциями (чтение и сброс доступны)"
	case "UNSET_RESTRICTED":
		return "W-REQ-14: обязательное поле (запись доступна, сброс отклоняется валидацией)"
	case "VALIDATION":
		return "W-REQ-14: обязательное поле транспорта (command|url взаимоисключающие; валидационное ограничение)"
	case "READ-ONLY":
		return "W-REQ-14: документированное read-only исключение"
	default:
		return "W-REQ-14: документированное исключение доступности"
	}
}

// check verifies the live matrix against the code-derived expectations.
func check(root string) (findings []string, total int, err error) {
	// #nosec G304 -- reads repository matrix/config files under the explicit root
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(matrixPath)))
	if err != nil {
		return nil, 0, fmt.Errorf("read %s: %w", matrixPath, err)
	}
	rows, err := parseMatrix(string(data))
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", matrixPath, err)
	}
	expected, err := expectedRows()
	if err != nil {
		return nil, 0, err
	}
	byKey := make(map[key]row, len(rows))
	for _, r := range rows {
		k := key{file: r.File, path: r.Path}
		if _, dup := byKey[k]; dup {
			findings = append(findings, fmt.Sprintf("duplicate row: %s | %s", r.File, r.Path))
		}
		byKey[k] = r
		for _, cell := range []string{r.File, r.Path, r.Type, r.CLI, r.TUI, r.Completion, r.Status, r.Note} {
			if strings.Contains(cell, "DEAD_") || strings.Contains(cell, "FAIL") {
				findings = append(findings, fmt.Sprintf("stale FAIL/DEAD_ marker in row %s | %s: %q", r.File, r.Path, cell))
			}
		}
	}
	expectedKeys := make(map[key]bool, len(expected))
	for _, exp := range expected {
		k := key{file: exp.row.File, path: exp.row.Path}
		expectedKeys[k] = true
		got, ok := byKey[k]
		if !ok {
			findings = append(findings, fmt.Sprintf("missing row: %s | %s (%s)", exp.row.File, exp.row.Path, exp.row.Type))
			continue
		}
		findings = append(findings, compareRow(exp, got)...)
	}
	for _, r := range rows {
		if !expectedKeys[key{file: r.File, path: r.Path}] {
			findings = append(findings, fmt.Sprintf("unknown row (not a schema leaf, aggregate or W-REQ-14 exception): %s | %s", r.File, r.Path))
		}
	}
	sort.Strings(findings)
	return findings, len(rows), nil
}

// compareRow checks one matrix row against its expectation.
func compareRow(exp expectation, got row) []string {
	var out []string
	name := exp.row.File + " | " + exp.row.Path
	if got.Type != exp.row.Type {
		out = append(out, fmt.Sprintf("%s: type %q, want %q", name, got.Type, exp.row.Type))
	}
	if got.Status != exp.row.Status {
		out = append(out, fmt.Sprintf("%s: status %q, want %q", name, got.Status, exp.row.Status))
	}
	if exp.row.CLI != "" && got.CLI != exp.row.CLI {
		out = append(out, fmt.Sprintf("%s: CLI column %q, want %q", name, got.CLI, exp.row.CLI))
	}
	if exp.row.TUI != "" && got.TUI != exp.row.TUI {
		out = append(out, fmt.Sprintf("%s: TUI column %q, want %q", name, got.TUI, exp.row.TUI))
	}
	if exp.row.Completion != "" && got.Completion != exp.row.Completion {
		out = append(out, fmt.Sprintf("%s: completion column %q, want %q", name, got.Completion, exp.row.Completion))
	}
	if exp.restricted && !strings.Contains(got.Note, "W-REQ-14") {
		out = append(out, fmt.Sprintf("%s: W-REQ-14 exception without the W-REQ-14 citation in the note", name))
	}
	if exp.noteRequired && strings.TrimSpace(got.Note) == "" {
		out = append(out, fmt.Sprintf("%s: note is required", name))
	}
	if !exp.restricted && strings.Contains(got.Note, "whitelist") {
		out = append(out, fmt.Sprintf("%s: full leaf carries a whitelist note", name))
	}
	return out
}

// parseMatrix parses the tab-separated matrix (RFC 4180 quoting, as used by
// the QA matrices) and validates its shape.
func parseMatrix(data string) ([]row, error) {
	reader := csv.NewReader(strings.NewReader(data))
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse matrix: %w", err)
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("matrix is empty")
	}
	cols := records[0]
	if len(cols) != len(header) {
		return nil, fmt.Errorf("header has %d columns, want %d", len(cols), len(header))
	}
	for i, want := range header {
		if cols[i] != want {
			return nil, fmt.Errorf("header column %d is %q, want %q", i+1, cols[i], want)
		}
	}
	var out []row
	for n, cells := range records[1:] {
		if len(cells) == 1 && strings.TrimSpace(cells[0]) == "" {
			continue
		}
		if len(cells) != len(header) {
			return nil, fmt.Errorf("line %d has %d columns, want %d", n+2, len(cells), len(header))
		}
		r := row{
			File: cells[0], Path: cells[1], Type: cells[2], CLI: cells[3],
			TUI: cells[4], Completion: cells[5], Status: cells[6], Note: cells[7],
		}
		if strings.TrimSpace(r.File) == "" || strings.TrimSpace(r.Path) == "" {
			return nil, fmt.Errorf("line %d has an empty file or path", n+2)
		}
		out = append(out, r)
	}
	return out, nil
}

// expectedRows derives every expected matrix row from the schema and the
// W-REQ-14 whitelist.
func expectedRows() ([]expectation, error) {
	tree := config.BuildMenuTree()
	var leaves []menu.Node
	var walk func(n *menu.Node)
	walk = func(n *menu.Node) {
		for _, ch := range n.Children {
			switch ch.Kind {
			case menu.KindOperation:
				continue
			case menu.KindOption:
				leaves = append(leaves, *ch)
			default:
				walk(ch)
			}
		}
	}
	for _, branch := range tree.Root().Children {
		walk(branch)
	}
	perFile := map[string]int{}
	projectConfigLeaves := 0
	perBranch := map[string]int{}
	var out []expectation
	leafKeys := map[key]bool{}
	for i := range leaves {
		node := &leaves[i]
		branch, rel, ok := strings.Cut(node.Path, ":")
		if !ok {
			return nil, fmt.Errorf("schema leaf %q has no branch prefix", node.Path)
		}
		file, ok := config.BranchFiles[branch]
		if !ok {
			return nil, fmt.Errorf("schema leaf %q has no state file", node.Path)
		}
		perFile[file]++
		if file == config.ConfigFileName && !strings.HasPrefix(rel, "provider-auto-resume.") {
			projectConfigLeaves++
		}
		perBranch[branch]++
		exp := expectation{row: row{
			File: file, Path: rel, Type: string(node.ValueKind),
			CLI: "OK", TUI: "FULL", Completion: "OK", Status: "PASS",
		}}
		if rule, restricted := covspec.RuleFor(node.Path); restricted {
			exp.restricted = true
			exp.noteRequired = true
			exp.row.TUI = restrictedToken(rule)
			exp.row.Status = "PASS-OP"
		}
		leafKeys[key{file: file, path: rel}] = true
		out = append(out, exp)
	}
	for path := range covspec.Whitelist() {
		branch, rel, _ := strings.Cut(path, ":")
		file, ok := config.BranchFiles[branch]
		if !ok || !leafKeys[key{file: file, path: rel}] {
			return nil, fmt.Errorf("W-REQ-14 whitelist entry %q is not a schema leaf (unknown exception)", path)
		}
	}
	// The retired pi alias `config:models` (D-130 5.1): the row documents the
	// removal; it is not a schema leaf.
	out = append(out, expectation{
		row: row{
			File: config.BranchFiles[config.BranchConfig], Path: "models", Type: "alias",
			CLI: "ALIAS", TUI: "ALIAS", Completion: "OK", Status: "PASS",
		},
		noteRequired: true,
	})
	// redaction.yaml (dynamic tree of stored workspaces plus the current one).
	out = append(out, expectation{
		row: row{
			File: config.BranchFiles[config.BranchRedaction], Path: "projects.<workspace>.policy",
			Type: string(menu.ValueEnum), CLI: "OK", TUI: "FULL", Completion: "OK", Status: "PASS",
		},
	})
	// Project analogues (W-REQ-15): aggregate rows of the editable project
	// state files plus the read-only .we/permissions.yaml exception.
	redactionTree := config.BuildRedactionMenuTree("", "/workspace")
	redactionOps := operationIDs(redactionTree)
	ruleFields := 0
	for _, leaf := range leaves {
		if strings.HasPrefix(leaf.Path, config.BranchPermissions+":user.rules[].") {
			ruleFields++
		}
	}
	out = append(out,
		expectation{
			row: row{
				File: "config.yaml (project .we/config.yaml)",
				Path: fmt.Sprintf("<%d листьев config.yaml, кроме provider-auto-resume.*>", projectConfigLeaves),
				Type: "-", CLI: "CLI --path OK", TUI: "FULL (--path)", Completion: "OK (--path)", Status: "PASS",
			},
			noteRequired: true,
		},
		expectation{
			row: row{
				File: "models.yaml (project .we/models.yaml)",
				Path: fmt.Sprintf("<%d лист models.yaml>", perFile[config.ModelsFileName]),
				Type: "-", CLI: "CLI --path OK", TUI: "FULL (--path)", Completion: "OK (--path)", Status: "PASS",
			},
			noteRequired: true,
		},
		expectation{
			row: row{
				File: "mcp.yaml (project .we/mcp.yaml)",
				Path: fmt.Sprintf("servers.<name>.* (%d)", perBranch[config.BranchMCP]),
				Type: "-", CLI: "FULL", TUI: "FULL (--scope project, --path)",
				Completion: "OK (--scope/--project/--path)", Status: "PASS",
			},
			noteRequired: true,
		},
		expectation{
			row: row{
				File: "permissions.yaml (project .we/permissions.yaml)",
				Path: fmt.Sprintf("projects.<ws>.rules[] (%d)", ruleFields),
				Type: "-", CLI: "READ-ONLY", TUI: "READ-ONLY", Completion: "-", Status: "PASS-RO",
			},
			restricted: true, noteRequired: true,
		},
		expectation{
			row: row{
				File: config.BranchFiles[config.BranchKeys],
				Path: fmt.Sprintf("<%d действия keyActions>", perBranch[config.BranchKeys]),
				Type: "-", CLI: "FULL", TUI: "FULL", Completion: "OK", Status: "PASS",
			},
			noteRequired: true,
		},
		expectation{
			row: row{
				File: "redaction.yaml (операции)",
				Path: "policy (операции " + strings.Join(redactionOps, "/") + ")",
				Type: "-", CLI: "FULL", TUI: "FULL", Completion: "OK", Status: "PASS",
			},
			noteRequired: true,
		},
	)
	// Canonical order: leaf and alias rows sorted by file and path, the
	// redaction.yaml leaf, then the aggregate rows.
	tail := out[len(leaves)+1:]
	head := out[:len(leaves)+1]
	sort.SliceStable(head, func(i, j int) bool {
		if head[i].row.File != head[j].row.File {
			return head[i].row.File < head[j].row.File
		}
		return head[i].row.Path < head[j].row.Path
	})
	return append(head, tail...), nil
}

// restrictedToken returns the TUI/CLI accessibility token of a W-REQ-14
// exception row.
func restrictedToken(rule covspec.Rule) string {
	switch {
	case rule.OpOnly:
		return "OP_ONLY"
	case rule.SetBlocked, rule.Telemetry:
		return "SET_RESTRICTED"
	case rule.UnsetBlocked:
		return "UNSET_RESTRICTED"
	case rule.Transport:
		return "VALIDATION"
	default:
		return "RESTRICTED"
	}
}

// operationIDs returns the operation node ids of a tree, in tree order.
func operationIDs(tree *menu.Tree) []string {
	var out []string
	var walk func(n *menu.Node)
	walk = func(n *menu.Node) {
		for _, ch := range n.Children {
			if ch.Kind == menu.KindOperation {
				out = append(out, ch.ID)
				continue
			}
			walk(ch)
		}
	}
	walk(tree.Root())
	return out
}

// EOF: "main.go"
