// File: "ext_index_regressions_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// TestExtIndexProviderPartialAndFalsePositives checks exact complete outlines
// and fail-closed structural queries against all reference providers.
func TestExtIndexProviderPartialAndFalsePositives(t *testing.T) {
	for _, tc := range []struct {
		provider, suffix string
	}{
		{"bash", ".sh"}, {"c-family", ".c"}, {"csharp", ".cs"},
		{"docs", ".md"}, {"go", ".go"}, {"js-ts", ".js"},
		{"kotlin", ".kt"}, {"lua", ".lua"}, {"python", ".py"}, {"rust", ".rs"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			home, ws := t.TempDir(), t.TempDir()
			t.Setenv("WE_AGENT_DIR", home)
			t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
			t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
			name := "index-" + tc.provider
			corpus := filepath.Join("testdata", name)
			read := func(file string) string {
				t.Helper()
				raw, err := os.ReadFile(filepath.Join(corpus, file))
				if err != nil {
					t.Fatal(err)
				}
				return string(raw)
			}
			complete := []string{"Ordinary" + tc.suffix, "Comments" + tc.suffix}
			if tc.provider == "kotlin" {
				complete = kotlinCorpusComplete
			}
			for _, file := range complete {
				indexLangWriteFile(t, ws, "src/"+file, read(file))
			}
			dir := indexLangInstall(t, filepath.Join(home, "ext"), name)
			res := indexLangLoad(t, ws, dir, tc.provider)
			build := indexLangRun(t, res, idxsvc.Request{Action: "build"})
			if build.Partial || build.Providers[0].Status != idxsvc.StatusComplete ||
				indexLangSummary(t, build).Files != len(complete) {
				t.Fatalf("build of complete corpus: %+v", build.Providers)
			}

			var want []string
			for _, line := range strings.Split(read("expected.tsv"), "\n") {
				line = strings.TrimSuffix(line, "\r")
				if line != "" && !strings.HasPrefix(line, "#") {
					want = append(want, line)
				}
			}
			out := indexLangRun(t, res, idxsvc.Request{Action: "export"})
			var snapshot struct {
				Providers []struct {
					Items []idxsvc.Record `json:"items"`
				} `json:"providers"`
			}
			if err := json.Unmarshal(out.JSON, &snapshot); err != nil || len(snapshot.Providers) != 1 || out.Truncated {
				t.Fatalf("unexpected snapshot: %s (err=%v)", out.JSON, err)
			}
			var got []string
			for _, rec := range snapshot.Providers[0].Items {
				if rec.Status != idxsvc.StatusComplete || rec.Provider != tc.provider {
					t.Fatalf("unexpected record metadata: %+v", rec)
				}
				got = append(got, fmt.Sprintf("%s\t%s\t%s\t%d\t%d", rec.Path, rec.Kind, rec.Name, rec.Start, rec.End))
			}
			slices.Sort(want)
			slices.Sort(got)
			if len(want) == 0 || !slices.Equal(got, want) {
				t.Fatalf("outline mismatch\nwant:\n%s\ngot:\n%s", strings.Join(want, "\n"), strings.Join(got, "\n"))
			}

			open := "Open" + tc.suffix
			path := "src/" + open
			source := open
			if tc.provider == "go" {
				// Keep invalid Go source out of repository-wide Go syntax checks.
				source += ".txt"
			}
			indexLangWriteFile(t, ws, path, read(source))
			partial, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
			if !errors.Is(err, idxsvc.ErrPartial) || !partial.Partial ||
				len(partial.Providers) != 1 || partial.Providers[0].Status != idxsvc.StatusPartial {
				t.Fatalf("build of %s: providers=%+v, partial=%t, err=%v; want ErrPartial", open, partial.Providers, partial.Partial, err)
			}
			for _, req := range []idxsvc.Request{{Action: "file", Path: path}, {Action: "export"}} {
				out, err := res.indexRegistry.Run(context.Background(), req)
				if !errors.Is(err, idxsvc.ErrPartial) || !out.Partial || len(out.JSON) != 0 || out.Text != "" {
					t.Fatalf("%s did not fail closed: %+v, err=%v", req.Action, out, err)
				}
			}
			refs := indexLangRun(t, res, idxsvc.Request{Action: "refs", Query: "kept"})
			if !refs.Partial || !indexLangHasRecord(refs.Records, path, "kept", "ref") {
				t.Fatalf("refs of %s = %+v, partial=%t; want usable reference from partial file", open, refs.Records, refs.Partial)
			}
		})
	}
}

// EOF: "ext_index_regressions_test.go"
