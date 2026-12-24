// File: "main_test.go"

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleProfile = `mode: count
github.com/azorg/we/pkg/pass/a.go:1.1,2.2 4 1
github.com/azorg/we/pkg/pass/a.go:3.1,4.2 6 0
github.com/azorg/we/pkg/pass/b.go:1.1,2.2 10 0
github.com/azorg/we/pkg/other/x.go:1.1,2.2 5 2
github.com/azorg/we/pkg/other/y.go:3.1,4.2 5 0
`

func TestParseProfileWeighted(t *testing.T) {
	stats, err := parseProfile(strings.NewReader(sampleProfile))
	if err != nil {
		t.Fatalf("parseProfile: %v", err)
	}
	if len(stats) != 2 {
		t.Fatalf("packages = %d, want 2", len(stats))
	}
	pass := stats["github.com/azorg/we/pkg/pass"]
	if pass.Covered != 4 || pass.Total != 20 {
		t.Fatalf("pass = %+v, want covered 4 total 20", pass)
	}
	if got := percent(pass); got != 20 {
		t.Fatalf("percent(pass) = %v, want 20", got)
	}
	other := stats["github.com/azorg/we/pkg/other"]
	if other.Covered != 5 || other.Total != 10 {
		t.Fatalf("other = %+v, want covered 5 total 10", other)
	}
	if got := percent(other); got != 50 {
		t.Fatalf("percent(other) = %v, want 50", got)
	}
	if got := percent(nil); got != 0 {
		t.Fatalf("percent(nil) = %v, want 0", got)
	}
}

func TestParseProfileErrors(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"badFields", "github.com/x/y/a.go:1.1,2.2 3\n", "want 3 fields"},
		{"noColon", "github.com/x/y/a.go 3 1\n", "missing block range"},
		{"noPackage", "a.go:1.1,2.2 3 1\n", "cannot derive package"},
		{"badStatements", "github.com/x/y/a.go:1.1,2.2 x 1\n", "bad statement count"},
		{"negativeStatements", "github.com/x/y/a.go:1.1,2.2 -3 1\n", "bad statement count"},
		{"badCount", "github.com/x/y/a.go:1.1,2.2 3 x\n", "bad execution count"},
		{"negativeCount", "github.com/x/y/a.go:1.1,2.2 3 -1\n", "bad execution count"},
		{"empty", "mode: count\n", "no package blocks"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseProfile(strings.NewReader(tc.in))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestParseBaseline(t *testing.T) {
	in := "# comment\n\n" +
		"github.com/azorg/we/pkg/a\t75.50\tTD-030\n" +
		"github.com/azorg/we/pkg/b\t0\tTD-031\n"
	base, err := parseBaseline(strings.NewReader(in))
	if err != nil {
		t.Fatalf("parseBaseline: %v", err)
	}
	if len(base) != 2 {
		t.Fatalf("entries = %d, want 2", len(base))
	}
	if got := base["github.com/azorg/we/pkg/a"]; got.Min != 75.5 || got.Debt != "TD-030" {
		t.Fatalf("entry a = %+v, want 75.5/TD-030", got)
	}
	if got := base["github.com/azorg/we/pkg/b"]; got.Min != 0 || got.Debt != "TD-031" {
		t.Fatalf("entry b = %+v, want 0/TD-031", got)
	}
}

func TestParseBaselineErrors(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"columns", "pkg\t50\n", "want 3 tab-separated columns"},
		{"emptyPackage", "\t50\tTD-030\n", "empty package"},
		{"duplicate", "pkg\t50\tTD-030\npkg\t60\tTD-030\n", "duplicate package"},
		{"badPercent", "pkg\tabc\tTD-030\n", "bad minimum percent"},
		{"negativePercent", "pkg\t-1\tTD-030\n", "bad minimum percent"},
		{"highPercent", "pkg\t101\tTD-030\n", "bad minimum percent"},
		{"nanPercent", "pkg\tNaN\tTD-030\n", "bad minimum percent"},
		{"badDebt", "pkg\t50\tBUG-1\n", "bad debt ID"},
		{"shortDebt", "pkg\t50\tTD-30\n", "bad debt ID"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseBaseline(strings.NewReader(tc.in))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestEvaluateThresholdAndBaseline(t *testing.T) {
	stats := map[string]*pkgStat{
		"pkg/pass":       {Covered: 80, Total: 100},
		"pkg/below":      {Covered: 7999, Total: 10000},
		"pkg/base-ok":    {Covered: 70, Total: 100},
		"pkg/base-drop":  {Covered: 60, Total: 100},
		"pkg/base-stale": {Covered: 85, Total: 100},
		"pkg/base-bad":   {Covered: 50, Total: 100},
		"pkg/zero":       {Covered: 0, Total: 0},
	}
	base := map[string]baselineEntry{
		"pkg/base-ok":    {Min: 65, Debt: "TD-030"},
		"pkg/base-drop":  {Min: 65, Debt: "TD-030"},
		"pkg/base-stale": {Min: 70, Debt: "TD-030"},
		"pkg/base-bad":   {Min: 80, Debt: "TD-030"},
		"pkg/unknown":    {Min: 50, Debt: "TD-030"},
	}
	res := evaluate(stats, base, 80)
	if len(res.Rows) != 6 {
		t.Fatalf("rows = %d, want 6 (zero total skipped)", len(res.Rows))
	}
	status := map[string]string{}
	for _, row := range res.Rows {
		status[row.Package] = row.Status
	}
	if status["pkg/pass"] != "PASS" || status["pkg/base-ok"] != "PASS-BASELINE" {
		t.Fatalf("statuses = %v", status)
	}
	for _, name := range []string{"pkg/below", "pkg/base-drop", "pkg/base-stale", "pkg/base-bad"} {
		if status[name] != "FAIL" {
			t.Fatalf("%s status = %q, want FAIL", name, status[name])
		}
	}
	if len(res.Findings) != 5 {
		t.Fatalf("findings = %d, want 5: %v", len(res.Findings), res.Findings)
	}
	joined := strings.Join(res.Findings, "\n")
	for _, want := range []string{
		"pkg/below: coverage 79.99% is below required 80.00%",
		"pkg/base-drop: coverage 60.00% is below baseline 65.00% (TD-030)",
		"pkg/base-stale: stale baseline entry",
		"pkg/base-bad: baseline minimum 80.00% must be below threshold 80.00%",
		"baseline package pkg/unknown is absent",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("findings missing %q:\n%s", want, joined)
		}
	}
}

func TestEvaluateEmptyBaselinePasses(t *testing.T) {
	stats := map[string]*pkgStat{"pkg/a": {Covered: 8, Total: 10}}
	res := evaluate(stats, map[string]baselineEntry{}, 80)
	if len(res.Findings) != 0 {
		t.Fatalf("findings = %v, want none", res.Findings)
	}
	if len(res.Rows) != 1 || res.Rows[0].Status != "PASS" {
		t.Fatalf("rows = %+v", res.Rows)
	}
}

func TestRunSuccessWritesReport(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "coverage.out")
	baseline := filepath.Join(dir, "baseline.tsv")
	report := filepath.Join(dir, "sub", "report.tsv")
	if err := os.WriteFile(profile, []byte(sampleProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(baseline, []byte("# header\ngithub.com/azorg/we/pkg/pass\t10.00\tTD-030\ngithub.com/azorg/we/pkg/other\t50.00\tTD-030\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := run([]string{"-profile", profile, "-baseline", baseline, "-threshold", "80", "-report", report}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "coveragegate: ok (2 package(s), 2 baselined, threshold 80.0%)") {
		t.Fatalf("stdout = %q", out.String())
	}
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"package\tactual_percent\tbaseline_percent\tstatus\tdebt\n",
		"github.com/azorg/we/pkg/pass\t20.00\t10.00\tPASS-BASELINE\tTD-030\n",
		"github.com/azorg/we/pkg/other\t50.00\t50.00\tPASS-BASELINE\tTD-030\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q:\n%s", want, text)
		}
	}
}

func TestRunFailureReportsFindings(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "coverage.out")
	if err := os.WriteFile(profile, []byte(sampleProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := run([]string{"-profile", profile, "-threshold", "80"}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "coveragegate: FAIL (2 finding(s)") {
		t.Fatalf("stderr = %q", errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "github.com/azorg/we/pkg/other: coverage 50.00%") {
		t.Fatalf("stderr = %q", errBuf.String())
	}
}

func TestRunUsageAndIOErrors(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "coverage.out")
	badProfile := filepath.Join(dir, "bad.out")
	badBaseline := filepath.Join(dir, "bad.tsv")
	if err := os.WriteFile(profile, []byte(sampleProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badProfile, []byte("garbage\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badBaseline, []byte("pkg\t50\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"noProfile", nil, "-profile is required"},
		{"badFlag", []string{"-nope"}, "flag provided but not defined"},
		{"badThresholdLow", []string{"-profile", profile, "-threshold", "0"}, "threshold must be in"},
		{"badThresholdHigh", []string{"-profile", profile, "-threshold", "101"}, "threshold must be in"},
		{"missingProfile", []string{"-profile", filepath.Join(dir, "absent.out")}, "read profile"},
		{"badProfile", []string{"-profile", badProfile}, "want 3 fields"},
		{"missingBaseline", []string{"-profile", profile, "-baseline", filepath.Join(dir, "absent.tsv")}, "read baseline"},
		{"badBaseline", []string{"-profile", profile, "-baseline", badBaseline}, "want 3 tab-separated columns"},
		{"badReportDir", []string{"-profile", profile, "-report", filepath.Join(profile, "report.tsv")}, "write report"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := run(tc.args, &out, &errBuf)
			if code != 2 {
				t.Fatalf("exit = %d, want 2; stderr=%s", code, errBuf.String())
			}
			if !strings.Contains(errBuf.String(), tc.want) {
				t.Fatalf("stderr = %q, want substring %q", errBuf.String(), tc.want)
			}
		})
	}
}

func TestValidDebtID(t *testing.T) {
	for _, good := range []string{"TD-000", "TD-030", "TD-999"} {
		if !validDebtID(good) {
			t.Fatalf("validDebtID(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{"", "TD-30", "TD-0300", "TD-03a", "BUG-030", "td-030"} {
		if validDebtID(bad) {
			t.Fatalf("validDebtID(%q) = true, want false", bad)
		}
	}
}

func TestReadFileWrappers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.out")
	if err := os.WriteFile(path, []byte(sampleProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	stats, err := readProfileFile(path)
	if err != nil || len(stats) != 2 {
		t.Fatalf("readProfileFile = %v, %v", stats, err)
	}
	basePath := filepath.Join(dir, "base.tsv")
	if err := os.WriteFile(basePath, []byte("pkg/a\t50\tTD-001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := readBaselineFile(basePath)
	if err != nil || len(base) != 1 {
		t.Fatalf("readBaselineFile = %v, %v", base, err)
	}
}

// EOF: "main_test.go"
