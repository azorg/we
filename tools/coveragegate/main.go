// File: "main.go"

// Command coveragegate verifies Go statement coverage against the hard
// minimum (80% by default) and the ratchet baseline. Every package must
// reach the threshold unless it is registered in the baseline together
// with a technical debt ID; baseline entries may only improve and must be
// removed once the package reaches the threshold.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const defaultThreshold = 80.0

// pkgStat is the accumulated statement coverage of one Go package.
type pkgStat struct {

	// Covered is the number of covered statements.
	Covered int64

	// Total is the number of instrumented statements.
	Total int64
}

// baselineEntry is one registered package below the coverage threshold.
type baselineEntry struct {

	// Min is the minimum allowed coverage percentage.
	Min float64

	// Debt is the technical debt ID that tracks the gap.
	Debt string
}

// reportRow is one evaluated package row for the TSV report.
type reportRow struct {

	// Package is the Go import path.
	Package string

	// Actual is the measured statement coverage percentage.
	Actual float64

	// Baseline is the minimum from the baseline, or -1 when absent.
	Baseline float64

	// Status is PASS, PASS-BASELINE or FAIL.
	Status string

	// Debt is the technical debt ID from the baseline, if any.
	Debt string
}

// result is the outcome of evaluating a coverage profile.
type result struct {

	// Rows are the per-package results sorted by package path.
	Rows []reportRow

	// Findings are failure messages; empty means PASS.
	Findings []string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the gate and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("coveragegate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	profile := fs.String("profile", "", "coverage profile written by go test -coverprofile")
	baseline := fs.String("baseline", "", "baseline TSV: package, min_percent, debt_id")
	threshold := fs.Float64("threshold", defaultThreshold, "required statement coverage percentage")
	report := fs.String("report", "", "optional per-package TSV report path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*profile) == "" {
		writeln(stderr, "coveragegate: -profile is required")
		return 2
	}
	if *threshold <= 0 || *threshold > 100 {
		writeln(stderr, "coveragegate: -threshold must be in (0, 100]")
		return 2
	}
	stats, err := readProfileFile(*profile)
	if err != nil {
		writef(stderr, "coveragegate: %v\n", err)
		return 2
	}
	base := map[string]baselineEntry{}
	if strings.TrimSpace(*baseline) != "" {
		base, err = readBaselineFile(*baseline)
		if err != nil {
			writef(stderr, "coveragegate: %v\n", err)
			return 2
		}
	}
	res := evaluate(stats, base, *threshold)
	if strings.TrimSpace(*report) != "" {
		if err := writeReport(*report, res); err != nil {
			writef(stderr, "coveragegate: write report: %v\n", err)
			return 2
		}
	}
	baselined := 0
	for _, row := range res.Rows {
		if row.Status == "PASS-BASELINE" {
			baselined++
		}
	}
	if len(res.Findings) > 0 {
		for _, f := range res.Findings {
			writeln(stderr, "coveragegate: FAIL: "+f)
		}
		writef(stderr, "coveragegate: FAIL (%d finding(s), %d package(s), threshold %.1f%%)\n",
			len(res.Findings), len(res.Rows), *threshold)
		return 1
	}
	writef(stdout, "coveragegate: ok (%d package(s), %d baselined, threshold %.1f%%)\n",
		len(res.Rows), baselined, *threshold)
	return 0
}

// readProfileFile parses a coverage profile from disk.
func readProfileFile(name string) (map[string]*pkgStat, error) {
	// #nosec G304 -- reads coverage profile/baseline from an explicit CLI path
	f, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}
	defer func() { _ = f.Close() }()
	return parseProfile(f)
}

// parseProfile accumulates statement coverage per package. Blocks are
// weighted by their statement count, matching go tool cover output.
func parseProfile(r io.Reader) (map[string]*pkgStat, error) {
	stats := map[string]*pkgStat{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "mode: ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("profile line %d: want 3 fields, got %d", lineNo, len(fields))
		}
		block := fields[0]
		colon := strings.LastIndex(block, ":")
		if colon < 0 {
			return nil, fmt.Errorf("profile line %d: missing block range in %q", lineNo, block)
		}
		pkg := path.Dir(block[:colon])
		if pkg == "." || pkg == "" {
			return nil, fmt.Errorf("profile line %d: cannot derive package from %q", lineNo, block)
		}
		stmts, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || stmts < 0 {
			return nil, fmt.Errorf("profile line %d: bad statement count %q", lineNo, fields[1])
		}
		count, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || count < 0 {
			return nil, fmt.Errorf("profile line %d: bad execution count %q", lineNo, fields[2])
		}
		stat := stats[pkg]
		if stat == nil {
			stat = &pkgStat{}
			stats[pkg] = stat
		}
		stat.Total += stmts
		if count > 0 {
			stat.Covered += stmts
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan profile: %w", err)
	}
	if len(stats) == 0 {
		return nil, fmt.Errorf("profile has no package blocks")
	}
	return stats, nil
}

// readBaselineFile parses the ratchet baseline TSV.
func readBaselineFile(name string) (map[string]baselineEntry, error) {
	// #nosec G304 -- reads coverage profile/baseline from an explicit CLI path
	f, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("read baseline: %w", err)
	}
	defer func() { _ = f.Close() }()
	return parseBaseline(f)
}

// parseBaseline parses comment-prefixed TSV rows: package, min_percent,
// technical debt ID.
func parseBaseline(r io.Reader) (map[string]baselineEntry, error) {
	out := map[string]baselineEntry{}
	sc := bufio.NewScanner(r)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			return nil, fmt.Errorf("baseline line %d: want 3 tab-separated columns, got %d", lineNo, len(parts))
		}
		pkg := strings.TrimSpace(parts[0])
		if pkg == "" {
			return nil, fmt.Errorf("baseline line %d: empty package", lineNo)
		}
		if _, dup := out[pkg]; dup {
			return nil, fmt.Errorf("baseline line %d: duplicate package %s", lineNo, pkg)
		}
		min, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || min < 0 || min > 100 || math.IsNaN(min) {
			return nil, fmt.Errorf("baseline line %d: bad minimum percent %q", lineNo, parts[1])
		}
		debt := strings.TrimSpace(parts[2])
		if !validDebtID(debt) {
			return nil, fmt.Errorf("baseline line %d: bad debt ID %q (want TD-NNN)", lineNo, debt)
		}
		out[pkg] = baselineEntry{Min: min, Debt: debt}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan baseline: %w", err)
	}
	return out, nil
}

// validDebtID reports whether s looks like a technical debt ID (TD-NNN).
func validDebtID(s string) bool {
	if len(s) != 6 || !strings.HasPrefix(s, "TD-") {
		return false
	}
	for i := 3; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// percent returns the exact statement coverage percentage of a package.
func percent(stat *pkgStat) float64 {
	if stat == nil || stat.Total == 0 {
		return 0
	}
	return 100 * float64(stat.Covered) / float64(stat.Total)
}

// evaluate checks every package against the threshold and the baseline.
func evaluate(stats map[string]*pkgStat, base map[string]baselineEntry, threshold float64) result {
	const eps = 1e-9
	names := make([]string, 0, len(stats))
	for name, stat := range stats {
		if stat.Total == 0 {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	res := result{}
	seen := map[string]bool{}
	for _, name := range names {
		seen[name] = true
		actual := percent(stats[name])
		row := reportRow{Package: name, Actual: actual, Baseline: -1, Status: "PASS"}
		if entry, ok := base[name]; ok {
			row.Baseline = entry.Min
			row.Debt = entry.Debt
			switch {
			case entry.Min+eps >= threshold:
				row.Status = "FAIL"
				res.Findings = append(res.Findings, fmt.Sprintf(
					"%s: baseline minimum %.2f%% must be below threshold %.2f%%", name, entry.Min, threshold))
			case actual+eps >= threshold:
				row.Status = "FAIL"
				res.Findings = append(res.Findings, fmt.Sprintf(
					"%s: stale baseline entry (%.2f%% >= threshold %.2f%%); remove it and update %s",
					name, actual, threshold, entry.Debt))
			case actual+eps < entry.Min:
				row.Status = "FAIL"
				res.Findings = append(res.Findings, fmt.Sprintf(
					"%s: coverage %.2f%% is below baseline %.2f%% (%s)", name, actual, entry.Min, entry.Debt))
			default:
				row.Status = "PASS-BASELINE"
			}
		} else if actual+eps < threshold {
			row.Status = "FAIL"
			res.Findings = append(res.Findings, fmt.Sprintf(
				"%s: coverage %.2f%% is below required %.2f%% and not registered in the baseline",
				name, actual, threshold))
		}
		res.Rows = append(res.Rows, row)
	}
	baseNames := make([]string, 0, len(base))
	for name := range base {
		baseNames = append(baseNames, name)
	}
	sort.Strings(baseNames)
	for _, name := range baseNames {
		if !seen[name] {
			res.Findings = append(res.Findings, fmt.Sprintf(
				"baseline package %s is absent from the coverage profile", name))
		}
	}
	return res
}

// writeReport writes the per-package TSV report.
func writeReport(name string, res result) error {
	if dir := filepath.Dir(name); dir != "." && dir != "" {
		// #nosec G301 -- creates the report directory (0755) for a build artifact
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	var b strings.Builder
	b.WriteString("package\tactual_percent\tbaseline_percent\tstatus\tdebt\n")
	for _, row := range res.Rows {
		baseline := "-"
		if row.Baseline >= 0 {
			baseline = fmt.Sprintf("%.2f", row.Baseline)
		}
		debt := row.Debt
		if debt == "" {
			debt = "-"
		}
		fmt.Fprintf(&b, "%s\t%.2f\t%s\t%s\t%s\n", row.Package, row.Actual, baseline, row.Status, debt)
	}
	// #nosec G306 -- writes a report build artifact (0644)
	return os.WriteFile(name, []byte(b.String()), 0o644)
}

// EOF: "main.go"

// writef writes formatted output ignoring a closed-pipe error defensively.
func writef(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return
	}
}

// writeln writes a line ignoring a closed-pipe error defensively.
func writeln(w io.Writer, args ...any) {
	if _, err := fmt.Fprintln(w, args...); err != nil {
		return
	}
}
