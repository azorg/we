// File: "ext_index_kotlin_corpus_test.go"

package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// kotlinCorpusDir returns the hand-labeled Kotlin outline corpus.
func kotlinCorpusDir() string {
	return filepath.Join("testdata", "index-kotlin")
}

// kotlinCorpusComplete lists the complete corpus files (the incomplete input
// Open.kt is checked separately, because a partial provider fails closed).
var kotlinCorpusComplete = []string{"Comments.kt", "Nested.kt", "Ordinary.kt"}

// kotlinCorpusPartial is the incomplete corpus file expected to mark the
// provider reply partial.
const kotlinCorpusPartial = "Open.kt"

// kotlinCorpusExpectation is one hand-labeled outline record of the corpus.
type kotlinCorpusExpectation struct {
	path, kind, name string
	start, end       int
}

// kotlinCorpusLabel formats one expectation as a comparable key.
func (e kotlinCorpusExpectation) label() string {
	return fmt.Sprintf("%s\t%s\t%s\t%d\t%d", e.path, e.kind, e.name, e.start, e.end)
}

// readKotlinCorpusExpectations loads the hand-labeled expected.tsv file.
func readKotlinCorpusExpectations(t *testing.T) []kotlinCorpusExpectation {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(kotlinCorpusDir(), "expected.tsv"))
	if err != nil {
		t.Fatalf("read corpus expectations: %v", err)
	}
	var out []kotlinCorpusExpectation
	seen := make(map[string]bool)
	for no, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 5 {
			t.Fatalf("expected.tsv:%d: %d fields, want 5", no+1, len(fields))
		}
		var start, end int
		if _, err := fmt.Sscanf(fields[3], "%d", &start); err != nil {
			t.Fatalf("expected.tsv:%d: bad start %q", no+1, fields[3])
		}
		if _, err := fmt.Sscanf(fields[4], "%d", &end); err != nil {
			t.Fatalf("expected.tsv:%d: bad end %q", no+1, fields[4])
		}
		item := kotlinCorpusExpectation{fields[0], fields[1], fields[2], start, end}
		key := item.label()
		if seen[key] {
			t.Fatalf("expected.tsv:%d: duplicate expectation %q", no+1, key)
		}
		seen[key] = true
		out = append(out, item)
	}
	if len(out) == 0 {
		t.Fatal("expected.tsv is empty")
	}
	return out
}

// TestExtIndexKotlinCorpus compares the Kotlin provider outline with the
// hand-labeled corpus: every declaration and line range of the complete files
// must match exactly, without duplicates or false positives, and the
// incomplete file must mark the provider reply partial.
func TestExtIndexKotlinCorpus(t *testing.T) {
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	for _, name := range kotlinCorpusComplete {
		raw, err := os.ReadFile(filepath.Join(kotlinCorpusDir(), name))
		if err != nil {
			t.Fatalf("read corpus file %s: %v", name, err)
		}
		indexLangWriteFile(t, ws, "src/"+name, string(raw))
	}
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-kotlin")
	res := indexLangLoad(t, ws, dir, "kotlin")

	buildOut := indexLangRun(t, res, idxsvc.Request{Action: "build"})
	if buildOut.Partial {
		t.Fatalf("build of the complete corpus is partial: %+v", buildOut.Providers)
	}
	summary := indexLangSummary(t, buildOut)
	if summary.Files != len(kotlinCorpusComplete) {
		t.Fatalf("build files = %d, want %d", summary.Files, len(kotlinCorpusComplete))
	}

	exportOut := indexLangRun(t, res, idxsvc.Request{Action: "export", Limit: 500})
	expected := readKotlinCorpusExpectations(t)
	want := make([]string, 0, len(expected))
	for _, item := range expected {
		want = append(want, item.label())
	}
	got := make([]string, 0, len(expected))
	for _, rec := range exportOut.Records {
		if rec.Language != "kotlin" || rec.Provider != "kotlin" ||
			rec.Status != idxsvc.StatusComplete {
			t.Fatalf("record metadata = %+v", rec)
		}
		got = append(got, kotlinCorpusExpectation{
			path: rec.Path, kind: rec.Kind, name: rec.Name,
			start: rec.Start, end: rec.End,
		}.label())
	}
	sort.Strings(want)
	sort.Strings(got)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("corpus outline mismatch\nwant:\n%s\ngot:\n%s",
			strings.Join(want, "\n"), strings.Join(got, "\n"))
	}

	raw, err := os.ReadFile(filepath.Join(kotlinCorpusDir(), kotlinCorpusPartial))
	if err != nil {
		t.Fatalf("read corpus file %s: %v", kotlinCorpusPartial, err)
	}
	indexLangWriteFile(t, ws, "src/"+kotlinCorpusPartial, string(raw))
	partialOut, err := res.indexRegistry.Run(context.Background(),
		idxsvc.Request{Action: "build"})
	if !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("build with %s err = %v, want ErrPartial", kotlinCorpusPartial, err)
	}
	if !partialOut.Partial {
		t.Fatalf("build with %s is not partial: %+v", kotlinCorpusPartial, partialOut.Providers)
	}
	if _, err := res.indexRegistry.Run(context.Background(),
		idxsvc.Request{Action: "sym", Query: "inside"}); !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("sym with partial corpus err = %v, want ErrPartial", err)
	}
}

// EOF: "ext_index_kotlin_corpus_test.go"
