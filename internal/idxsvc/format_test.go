// File: "format_test.go"

package idxsvc

import (
	"strings"
	"testing"
)

// TestFormatRecordsKinds checks the shared line format per action.
func TestFormatRecordsKinds(t *testing.T) {
	recs := []Record{
		{Path: "a.go", Start: 2, End: 5, Kind: "function", Name: "A"},
		{Path: "b.go", Start: 7, End: 7, Kind: "function", Name: "B"},
		{Path: "c.go", Line: 9, Kind: "ref", Name: "C"},
		{Path: "d.go", Kind: "doc", Name: "D"},
		{Path: "e.go", Start: 4, End: 1, Kind: "function", Name: "E"},
	}
	if got, want := FormatRecords("search", recs, 0), "a.go:2-5\nb.go:7-7\nc.go:9\nd.go\ne.go:4-4"; got != want {
		t.Fatalf("search text = %q, want %q", got, want)
	}
	if got := FormatRecords("refs", recs, 0); got != "a.go:2\nb.go:7\nc.go:9\nd.go\ne.go:4" {
		t.Fatalf("refs text = %q", got)
	}
}

// TestFormatRecordsEmpty checks the empty marker.
func TestFormatRecordsEmpty(t *testing.T) {
	if got := FormatRecords("search", nil, 10); got != "no matches" {
		t.Fatalf("empty text = %q", got)
	}
	if got := FormatRecords("refs", []Record{}, 10); got != "no matches" {
		t.Fatalf("empty refs text = %q", got)
	}
}

// TestFormatRecordsDedupSortLimit checks dedupe, ordering, the limit and the marker.
func TestFormatRecordsDedupSortLimit(t *testing.T) {
	recs := []Record{
		{Path: "b.go", Start: 1, End: 2, Kind: "function", Name: "B"},
		{Path: "a.go", Start: 3, End: 4, Kind: "function", Name: "A"},
		{Path: "a.go", Start: 3, End: 4, Kind: "function", Name: "A"},
		{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A0"},
	}
	if got, want := FormatRecords("search", recs, 10), "a.go:1-2\na.go:3-4\nb.go:1-2"; got != want {
		t.Fatalf("dedup text = %q, want %q", got, want)
	}
	got := FormatRecords("search", recs, 2)
	if got != "a.go:1-2\na.go:3-4\n...[truncated]" {
		t.Fatalf("limited text = %q", got)
	}
	if got := FormatRecords("search", recs, MaxLimit+10); strings.Contains(got, "...[truncated]") {
		t.Fatalf("max limit clamped unexpectedly: %q", got)
	}
}

// TestFormatRecordsRedaction checks redaction of every output line.
func TestFormatRecordsRedaction(t *testing.T) {
	recs := []Record{
		{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A", Warnings: []string{"token=abc"}},
		{Path: "token=secretvalue.go", Start: 1, End: 2, Kind: "function", Name: "B"},
	}
	got := FormatRecords("search", recs, 10)
	if strings.Contains(got, "secretvalue") {
		t.Fatalf("path not redacted: %q", got)
	}
	if !strings.HasPrefix(got, "a.go:1-2") {
		t.Fatalf("unexpected output: %q", got)
	}
}

// TestFormatRecordsReversedAndLineFallback checks range fallback rules.
func TestFormatRecordsReversedAndLineFallback(t *testing.T) {
	recs := []Record{
		{Path: "a.go", Start: 5, End: 2, Kind: "function"},
		{Path: "b.go", Line: 6, Kind: "ref"},
	}
	if got, want := FormatRecords("sym", recs, 5), "a.go:5-5\nb.go:6"; got != want {
		t.Fatalf("fallback text = %q, want %q", got, want)
	}
}

// EOF: "format_test.go"
