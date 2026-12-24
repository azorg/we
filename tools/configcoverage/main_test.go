// File: "main_test.go"

package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/tools/configcoverage/covspec"
)

func TestParseMatrix(t *testing.T) {
	head := "Файл\tПуть\tТип\tCLI_путь\tTUI_путь\tTUI_автодополнение\tСтатус\tПримечание\n"
	valid := "config.yaml\tflag\tbool\tOK\tFULL\tOK\tPASS\t\"tab\there and \"\"quotes\"\"\nsecond line\"\n"
	want := []row{{"config.yaml", "flag", "bool", "OK", "FULL", "OK", "PASS", "tab\there and \"quotes\"\nsecond line"}}
	got, err := parseMatrix(head + "  \n" + valid)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("parseMatrix(valid) = (%#v, %v), want (%#v, nil)", got, err, want)
	}
	for _, tc := range []struct{ name, data, want string }{
		{"bad quotes", head + "\"unclosed", "parse matrix:"},
		{"header only", head, "matrix is empty"},
		{"short header", "File\tPath\n" + valid, "header has 2 columns, want 8"},
		{"wrong header", strings.Replace(head, "Путь", "Path", 1) + valid, `header column 2 is "Path", want "Путь"`},
		{"short row", head + "config.yaml\tflag\n", "line 2 has 2 columns, want 8"},
		{"empty file", head + " \tflag\tbool\tOK\tFULL\tOK\tPASS\t\n", "line 2 has an empty file or path"},
		{"empty path", head + "config.yaml\t\tbool\tOK\tFULL\tOK\tPASS\t\n", "line 2 has an empty file or path"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := parseMatrix(tc.data); got != nil || err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Errorf("parseMatrix() = (%v, %v), want (nil, %q)", got, err, tc.want)
			}
		})
	}
}

func TestExpectedRows(t *testing.T) {
	rows, err := expectedRows()
	if err != nil {
		t.Fatal(err)
	}
	const aggregateCount = 6
	const aliasCount = 1
	if len(rows) != covspec.LeafCount+aggregateCount+aliasCount {
		t.Fatalf("got %d rows, want %d leaves plus %d aggregates and %d alias", len(rows), covspec.LeafCount, aggregateCount, aliasCount)
	}
	byKey := make(map[key]expectation)
	headLen := len(rows) - aggregateCount - 1
	for i, exp := range rows {
		k := key{exp.row.File, exp.row.Path}
		if _, duplicate := byKey[k]; duplicate {
			t.Errorf("duplicate canonical row: %v", k)
		}
		byKey[k] = exp
		if i > 0 && i < headLen {
			prev := rows[i-1].row
			if prev.File > k.file || (prev.File == k.file && prev.Path >= k.path) {
				t.Errorf("canonical order: %s | %s before %s | %s", prev.File, prev.Path, k.file, k.path)
			}
		}
	}
	for _, want := range []expectation{
		{row: row{"auth.yaml", "entries.<provider>.key", "secret", "OK", "FULL", "OK", "PASS", ""}},
		{row{"auth.yaml", "entries.<provider>.type", "enum", "OK", "SET_RESTRICTED", "OK", "PASS-OP", ""}, true, true},
		{row{"models.yaml", "last-model", "string", "OK", "OP_ONLY", "OK", "PASS-OP", ""}, true, true},
		{row{"models.yaml", "providers.<name>.api", "enum", "OK", "UNSET_RESTRICTED", "OK", "PASS-OP", ""}, true, true},
		{row{"mcp.yaml", "servers.<name>.url", "string", "OK", "VALIDATION", "OK", "PASS-OP", ""}, true, true},
		{row: row{"config.yaml", "models", "alias", "ALIAS", "ALIAS", "OK", "PASS", ""}, noteRequired: true},
		{row: row{"redaction.yaml", "projects.<workspace>.policy", "enum", "OK", "FULL", "OK", "PASS", ""}},
		{row{"permissions.yaml (project .we/permissions.yaml)", "projects.<ws>.rules[] (8)", "-", "READ-ONLY", "READ-ONLY", "-", "PASS-RO", ""}, true, true},
		{row: row{"redaction.yaml (операции)", "policy (операции status/policy/reset/preview/templates)", "-", "FULL", "FULL", "OK", "PASS", ""}, noteRequired: true},
	} {
		if got := byKey[key{want.row.File, want.row.Path}]; got != want {
			t.Errorf("row %s | %s = %+v, want %+v", want.row.File, want.row.Path, got, want)
		}
	}
	if r := rows[headLen].row; r.File != "redaction.yaml" || r.Path != "projects.<workspace>.policy" {
		t.Errorf("first tail row = %+v, want redaction policy leaf", r)
	}
	if got := restrictedToken(covspec.Rule{}); got != "RESTRICTED" {
		t.Errorf("restrictedToken(zero rule) = %q, want RESTRICTED", got)
	}
}

func TestCoverageNote(t *testing.T) {
	for _, tc := range []struct{ token, note, want string }{
		{"OP_ONLY", "", "W-REQ-14: operation-only лист (управление операциями; чтение и подсказки доступны)"},
		{"SET_RESTRICTED", " details ", "W-REQ-14: запись ограничена валидацией/операциями (чтение и сброс доступны); details"},
		{"UNSET_RESTRICTED", "", "W-REQ-14: обязательное поле (запись доступна, сброс отклоняется валидацией)"},
		{"VALIDATION", "", "W-REQ-14: обязательное поле транспорта (command|url взаимоисключающие; валидационное ограничение)"},
		{"READ-ONLY", "", "W-REQ-14: документированное read-only исключение"},
		{"RESTRICTED", "", "W-REQ-14: документированное исключение доступности"},
		{"OP_ONLY", " W-REQ-14: existing note ", "W-REQ-14: existing note"},
		{"FULL", " kept; полная пересъёмка гейтом — S4; also kept ", "kept; also kept"},
	} {
		exp := expectation{row: row{TUI: tc.token}, restricted: tc.token != "FULL"}
		if got := coverageNote(tc.note, exp); got != tc.want {
			t.Errorf("coverageNote(%q, %s) = %q, want %q", tc.note, tc.token, got, tc.want)
		}
	}
}

func TestCompareRow(t *testing.T) {
	canonical := row{"config.yaml", "flag", "bool", "OK", "OP_ONLY", "OK", "PASS-OP", "W-REQ-14: fixture"}
	exp := expectation{canonical, true, true}
	if got := compareRow(exp, canonical); got != nil {
		t.Errorf("compareRow(matching row) = %v, want nil", got)
	}
	want := []string{
		`config.yaml | flag: type "int", want "bool"`,
		`config.yaml | flag: status "PASS", want "PASS-OP"`,
		`config.yaml | flag: CLI column "-", want "OK"`,
		`config.yaml | flag: TUI column "FULL", want "OP_ONLY"`,
		`config.yaml | flag: completion column "-", want "OK"`,
		"config.yaml | flag: W-REQ-14 exception without the W-REQ-14 citation in the note",
		"config.yaml | flag: note is required",
	}
	if got := compareRow(exp, row{Type: "int", CLI: "-", TUI: "FULL", Completion: "-", Status: "PASS", Note: " "}); !reflect.DeepEqual(got, want) {
		t.Errorf("compareRow(mismatched row) = %q, want %q", got, want)
	}
	exp = expectation{row: row{File: "config.yaml", Path: "flag", Type: "bool", Status: "PASS"}}
	got := compareRow(exp, row{Type: "bool", Status: "PASS", CLI: "other", TUI: "other", Completion: "other", Note: "whitelist"})
	if want := []string{"config.yaml | flag: full leaf carries a whitelist note"}; !reflect.DeepEqual(got, want) {
		t.Errorf("compareRow(full row) = %q, want %q", got, want)
	}
}

func TestMatrixRegenerationAndCheck(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, filepath.FromSlash(matrixPath))
	if findings, total, err := check(root); findings != nil || total != 0 || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("check(missing matrix) = (%v, %d, %v), want (nil, 0, not exist)", findings, total, err)
	}
	if err := writeMatrix(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("writeMatrix(missing parent) = %v, want not exist", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if findings, total, err := check(root); findings != nil || total != 0 || err == nil || err.Error() != matrixPath+": matrix is empty" {
		t.Fatalf("check(malformed matrix) = (%v, %d, %v)", findings, total, err)
	}
	if got, want := runMatrixMain(t, "-root", root, "-write"), "config-coverage-check: wrote "+matrixPath+" from the schema\n"; got != want {
		t.Errorf("-write output = %q, want %q", got, want)
	}
	rows := loadRows(t, path)
	expected, err := expectedRows()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(expected) {
		t.Fatalf("regenerated %d rows, want %d", len(rows), len(expected))
	}
	wantRows := make([]row, len(rows))
	for i, exp := range expected {
		want := exp.row
		if exp.restricted {
			want.Note = wreq14Citation(want)
		}
		if rows[i] != want {
			t.Errorf("regenerated row %d = %+v, want %+v", i, rows[i], want)
		}
		if exp.noteRequired && !exp.restricted {
			rows[i].Note = "required fixture note"
			want.Note = rows[i].Note
		}
		if want.File == "auth.yaml" && want.Path == "entries.<provider>.type" {
			rows[i].Note = "kept\t\"quoted\"; полная пересъёмка гейтом — S4; more details"
			want.Note += "; kept\t\"quoted\"; more details"
		}
		wantRows[i] = want
	}
	storeRows(t, path, rows)
	if err := writeMatrix(root); err != nil {
		t.Fatal(err)
	}
	if got := loadRows(t, path); !reflect.DeepEqual(got, wantRows) {
		for i := range min(len(got), len(wantRows)) {
			if got[i] != wantRows[i] {
				t.Fatalf("row %d after regeneration = %+v, want %+v", i, got[i], wantRows[i])
			}
		}
		t.Fatalf("regenerated %d rows, want %d", len(got), len(wantRows))
	}
	if got, want := runMatrixMain(t, "-root", root), fmt.Sprintf("config-coverage-check: ok (live matrix %s matches the schema, %d rows)\n", matrixPath, len(wantRows)); got != want {
		t.Errorf("check output = %q, want %q", got, want)
	}

	badRows := append([]row(nil), wantRows[1:]...)
	badRows = append(badRows, wantRows[1], row{File: "config.yaml", Path: "unknown", Note: "DEAD_ marker"})
	storeRows(t, path, badRows)
	findings, total, err := check(root)
	wantFindings := []string{
		"duplicate row: auth.yaml | entries.<provider>.token",
		"missing row: auth.yaml | entries.<provider>.key (secret)",
		`stale FAIL/DEAD_ marker in row config.yaml | unknown: "DEAD_ marker"`,
		"unknown row (not a schema leaf, aggregate or W-REQ-14 exception): config.yaml | unknown",
	}
	if err != nil || total != len(badRows) || !reflect.DeepEqual(findings, wantFindings) {
		t.Fatalf("check(invalid rows) = (%q, %d, %v), want (%q, %d, nil)", findings, total, err, wantFindings, len(badRows))
	}
	assertMatrixExit(t, 1, strings.Join(wantFindings, "\n")+"\n",
		"config-coverage-check: 4 finding(s) in "+matrixPath+"\n", "-root", root)
	if got := loadRows(t, path); !reflect.DeepEqual(got, badRows) {
		t.Error("failed check modified the matrix")
	}
}

func TestSchemaWithoutStateFile(t *testing.T) {
	file := config.BranchFiles[config.BranchConfig]
	delete(config.BranchFiles, config.BranchConfig)
	t.Cleanup(func() { config.BranchFiles[config.BranchConfig] = file })
	const diagnostic = `schema leaf "config:theme" has no state file`
	if rows, err := expectedRows(); rows != nil || err == nil || err.Error() != diagnostic {
		t.Errorf("expectedRows() = (%v, %v), want (nil, %q)", rows, err, diagnostic)
	}
	root := t.TempDir()
	path := filepath.Join(root, filepath.FromSlash(matrixPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	storeRows(t, path, []row{{File: "config.yaml", Path: "theme"}})
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if findings, total, err := check(root); findings != nil || total != 0 || err == nil || err.Error() != diagnostic {
		t.Errorf("check() = (%v, %d, %v), want (nil, 0, %q)", findings, total, err, diagnostic)
	}
	if err := writeMatrix(root); err == nil || err.Error() != diagnostic {
		t.Errorf("writeMatrix() = %v, want %q", err, diagnostic)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
		t.Errorf("matrix after failed regeneration = (%q, %v), want (%q, nil)", got, err, original)
	}
}

func TestMatrixMainIOFailures(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, matrixPath)
	_, err := os.Stat(path)
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture stat error = %v, want a missing-path error", err)
	}
	missing := (&os.PathError{Op: "open", Path: path, Err: pathErr.Err}).Error()
	assertMatrixExit(t, 2, "", "config-coverage-check: read "+matrixPath+": "+missing+"\n", "-root", root)
	assertMatrixExit(t, 2, "", "config-coverage-check: "+missing+"\n", "-root", root, "-write")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing matrix after failure: stat error = %v, want not exist", err)
	}
}

func assertMatrixExit(t *testing.T, code int, wantStdout, wantStderr string, args ...string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestMatrixChild$", "--"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != code || string(stdout) != wantStdout || stderr.String() != wantStderr {
		t.Errorf("got stdout %q, stderr %q, error %v; want stdout %q, stderr %q, exit %d", stdout, &stderr, err, wantStdout, wantStderr, code)
	}
}

func TestMatrixChild(t *testing.T) {
	args := flag.Args()
	if len(args) == 0 {
		t.Skip("subprocess entry point")
	}
	os.Args, flag.CommandLine = append([]string{"configcoverage"}, args...), flag.NewFlagSet("configcoverage", flag.PanicOnError)
	main()
	t.Fatal("main returned instead of exiting")
}

func loadRows(t *testing.T, path string) []row {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := parseMatrix(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func storeRows(t *testing.T, path string, rows []row) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := csv.NewWriter(file)
	w.Comma = '\t'
	records := [][]string{header}
	for _, r := range rows {
		records = append(records, []string{r.File, r.Path, r.Type, r.CLI, r.TUI, r.Completion, r.Status, r.Note})
	}
	writeErr, closeErr := w.WriteAll(records), file.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatalf("store rows: write %v, close %v", writeErr, closeErr)
	}
}

func runMatrixMain(t *testing.T, args ...string) string {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	oldArgs, oldFlags, oldOut := os.Args, flag.CommandLine, os.Stdout
	defer func() {
		os.Args, flag.CommandLine, os.Stdout = oldArgs, oldFlags, oldOut
	}()
	os.Args, flag.CommandLine, os.Stdout = append([]string{"configcoverage"}, args...), flag.NewFlagSet("configcoverage", flag.PanicOnError), out
	main()
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// EOF: "main_test.go"
