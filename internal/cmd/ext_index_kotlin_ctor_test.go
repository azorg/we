// File: "ext_index_kotlin_ctor_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// TestExtIndexKotlinConstructors checks the exact Service.kt outline through
// the provider, using the separate constructor section of expected.tsv.
func TestExtIndexKotlinConstructors(t *testing.T) {
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	raw, err := os.ReadFile(filepath.Join(kotlinCorpusDir(), "Service.kt"))
	if err != nil {
		t.Fatal(err)
	}
	indexLangWriteFile(t, ws, "src/Service.kt", string(raw))
	labels, err := os.ReadFile(filepath.Join(kotlinCorpusDir(), "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, line := range strings.Split(string(labels), "\n") {
		if label, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "# ctor: "); ok {
			want = append(want, label)
		}
	}
	if len(want) != 4 {
		t.Fatalf("Service.kt expectations = %d, want 4", len(want))
	}

	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-kotlin")
	res := indexLangLoad(t, ws, dir, "kotlin")
	indexLangRun(t, res, idxsvc.Request{Action: "build"})
	out := indexLangRun(t, res, idxsvc.Request{Action: "export", Limit: 20})
	var got []string
	for _, rec := range out.Records {
		if rec.Language != "kotlin" || rec.Provider != "kotlin" || rec.Status != idxsvc.StatusComplete {
			t.Fatalf("record metadata = %+v", rec)
		}
		got = append(got, kotlinCorpusExpectation{
			path: rec.Path, kind: rec.Kind, name: rec.Name, start: rec.Start, end: rec.End,
		}.label())
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("Service.kt outline mismatch\nwant:\n%s\ngot:\n%s",
			strings.Join(want, "\n"), strings.Join(got, "\n"))
	}
}

// TestExtIndexKotlinMultilineConstructor checks delegation on a new line.
func TestExtIndexKotlinMultilineConstructor(t *testing.T) {
	checkIndexDeclarations(t, "kotlin", "Token.kt", `class Token(val x:Int) {
    constructor(s: String) :
    this(s.length) {
        println(s)
    }
    init { println(x) }
}
fun ok() {}
class Platform(x: Int) {
    constructor() :
        this(0)
}
`, []indexDecl{
		{"class", "Token", 1, 7}, {"func", "constructor", 2, 5},
		{"func", "init", 6, 6}, {"func", "ok", 8, 8},
		{"class", "Platform", 9, 12}, {"func", "constructor", 10, 11},
	})
}

// EOF: "ext_index_kotlin_ctor_test.go"
