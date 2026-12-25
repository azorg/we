// File: "scan_parallel_test.go"

package detect

import (
	"strings"
	"testing"
)

// Test_ScanParallelMatchesSequential verifies that distributed template
// scanning returns the same matches in the same order as sequential scanning,
// including case-folded and multiple-capture templates.
func Test_ScanParallelMatchesSequential(t *testing.T) {
	lib := Library{Templates: []Template{
		{ID: "email", Kind: KindEmail, Pattern: "[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}"},
		{ID: "inn", Kind: KindINN, Pattern: "(?:^|[^\\d])(\\d{10}|\\d{12})(?:[^\\d]|$)"},
		{ID: "secret", Kind: KindSecret, Pattern: "(?i)secret-[a-z0-9]+"},
		{ID: "ip", Kind: KindIP, Pattern: "\\b\\d{1,3}(?:\\.\\d{1,3}){3}\\b"},
		{ID: "pair", Kind: KindCustom, Pattern: "([a-z]+):(\\d+)", Captures: []Capture{{set: true, group: 1}, {set: true, group: 2}}},
	}}
	c, err := Compile(lib, nil)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	text := strings.Repeat("mail alice@example.com inn 7707083890 Secret-Token-Abc ip 203.0.113.227 tag:42 ", 900)
	if len(text) < parallelScanMinBytes {
		t.Fatalf("test text is %d bytes, want at least %d", len(text), parallelScanMinBytes)
	}
	indices := make([]int, len(c.templates))
	for i := range indices {
		indices[i] = i
	}
	var seq []Match
	for _, i := range indices {
		seq = c.templates[i].scan(text, seq)
	}
	sortMatches(seq)
	par := c.scanParallel(indices, text)
	sortMatches(par)
	if len(seq) == 0 {
		t.Fatal("expected matches in sample text")
	}
	if len(seq) != len(par) {
		t.Fatalf("parallel matches = %d, sequential = %d", len(par), len(seq))
	}
	for i := range seq {
		if seq[i].TemplateID != par[i].TemplateID || seq[i].Kind != par[i].Kind ||
			seq[i].Start != par[i].Start || seq[i].End != par[i].End ||
			seq[i].Value != par[i].Value || seq[i].Priority != par[i].Priority ||
			seq[i].FullStart != par[i].FullStart || seq[i].FullEnd != par[i].FullEnd {
			t.Fatalf("match %d differs: sequential=%+v parallel=%+v", i, seq[i], par[i])
		}
	}
	got := c.Scan(text, ScanOptions{})
	if len(got) != len(seq) {
		t.Fatalf("Scan matches = %d, want %d", len(got), len(seq))
	}
	for i := range seq {
		if got[i].TemplateID != seq[i].TemplateID || got[i].Start != seq[i].Start ||
			got[i].End != seq[i].End || got[i].Value != seq[i].Value {
			t.Fatalf("Scan match %d differs: got=%+v want=%+v", i, got[i], seq[i])
		}
	}
}

// EOF: "scan_parallel_test.go"
