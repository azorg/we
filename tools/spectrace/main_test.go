// File: "main_test.go"

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMapAndCoverage(t *testing.T) {
	dir := t.TempDir()
	mapPath := filepath.Join(dir, "TRACE-MAP.tsv")
	data := "ID\tStatus\tEvidence\tNotes\nREQ-A-001\tPASS\tgo test ./a\t-\nAC-A-001\tPLANNED\tplan 1\tpending\n"
	if err := os.WriteFile(mapPath, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := parseMap(mapPath)
	if err != nil || len(rows) != 2 || rows[0].ID != "AC-A-001" {
		t.Fatalf("parseMap = %+v err=%v", rows, err)
	}
	problems := validateCoverage(map[string]bool{"REQ-A-001": true, "AC-A-001": true}, rows)
	if len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	problems = validateCoverage(map[string]bool{"REQ-A-001": true}, rows)
	if len(problems) != 1 || !strings.Contains(problems[0], "unknown ID") {
		t.Fatalf("unknown id problems = %v", problems)
	}
	problems = validateCoverage(map[string]bool{"REQ-A-001": true, "AC-A-001": true, "REQ-B-002": true}, rows)
	if len(problems) != 1 || !strings.Contains(problems[0], "REQ-B-002") {
		t.Fatalf("missing id problems = %v", problems)
	}
}

func TestParseMapRejectsInvalidRows(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"badstatus": "ID\tStatus\tEvidence\nREQ-A-001\tDONE\tx\n",
		"duplicate": "ID\tStatus\tEvidence\nREQ-A-001\tPASS\tx\nREQ-A-001\tPASS\ty\n",
		"empty":     "ID\tStatus\tEvidence\nREQ-A-001\tPASS\t-\n",
	} {
		p := filepath.Join(dir, name+".tsv")
		_ = os.WriteFile(p, []byte(data), 0o644)
		if _, err := parseMap(p); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestParseMapValidatesFirstLine(t *testing.T) {
	for _, tc := range []struct {
		name, first, wantErr string
	}{
		{"malformed header", "ID\tState\tEvidence\tNotes", `trace-map:1: invalid status "State"`},
		{"invalid data row", "REQ-A-001\tDONE\tx", `trace-map:1: invalid status "DONE"`},
		{"three-column header", "ID\tStatus\tEvidence", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "TRACE-MAP.tsv")
			if err := os.WriteFile(p, []byte(tc.first+"\nREQ-A-001\tPASS\tx\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			rows, err := parseMap(p)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("parseMap error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || len(rows) != 1 || rows[0].ID != "REQ-A-001" {
				t.Fatalf("parseMap = %+v, err = %v; want one REQ-A-001 row", rows, err)
			}
		})
	}
}

func TestCollectSpecIDsAndRender(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "SPEC.md"), []byte("`REQ-X-001` `AC-X-001` `INV-X-001` `UI-001`"), 0o644)
	ids, err := collectSpecIDs(dir)
	if err != nil || len(ids) != 3 || !ids["REQ-X-001"] || ids["UI-001"] {
		t.Fatalf("collect = %v err=%v", ids, err)
	}
	rows := []traceRow{{ID: "REQ-X-001", Status: "PASS", Evidence: "test"}}
	out := renderTrace(rows)
	if !strings.Contains(out, "REQ-X-001\tPASS\ttest\t-") || !strings.Contains(out, "DO NOT EDIT") {
		t.Fatalf("render = %q", out)
	}
}

func TestCollectSpecIDsTwoDigitACAndNoFalsePositives(t *testing.T) {
	dir := t.TempDir()
	content := "`AC-TUI-01` `AC-CFG-10` `REQ-X-001` `UI-001` `AC-X-0001` `AC-X-1` `XAC-X-01`"
	_ = os.WriteFile(filepath.Join(dir, "SPEC.md"), []byte(content), 0o644)
	ids, err := collectSpecIDs(dir)
	if err != nil {
		t.Fatalf("collect err=%v", err)
	}
	want := map[string]bool{"AC-TUI-01": true, "AC-CFG-10": true, "REQ-X-001": true}
	if len(ids) != len(want) {
		t.Fatalf("collect = %v, want %v", ids, want)
	}
	for id := range want {
		if !ids[id] {
			t.Fatalf("missing %s in %v", id, ids)
		}
	}
	for _, id := range []string{"UI-001", "AC-X-0001", "AC-X-1"} {
		if ids[id] {
			t.Fatalf("unexpected id %s in %v", id, ids)
		}
	}
}

// EOF: "main_test.go"
