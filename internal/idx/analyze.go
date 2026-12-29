// File: "analyze.go"

package idx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	maxAnalysisRows       = 100_000
	maxAnalysisReplyBytes = 64 << 20
)

// SourceAnalyzer is the host-provided analyzer for non-Go source formats.
// It receives only the classified language and the file text and returns the
// version 1 reply envelope validated by decodeAnalysis.
type SourceAnalyzer interface {
	Analyze(ctx context.Context, language, source string) ([]byte, error)
}

// sourceExtensionCatalog provides descriptor-driven extension classification.
type sourceExtensionCatalog interface {
	ClassifyExtension(ext string) string
}

// sourceKindCatalog provides descriptor-driven declaration kinds.
type sourceKindCatalog interface {
	AnalysisKinds(language string) string
}

// sourceVersionCatalog provides snapshot metadata from the active analyzer set.
type sourceVersionCatalog interface {
	AnalyzerVersion() string
	Formats() string
}

var (
	analyzerMu       sync.RWMutex
	analyzerInstance SourceAnalyzer
)

// SetSourceAnalyzer installs the host analyzer used during index builds.
func SetSourceAnalyzer(analyzer SourceAnalyzer) {
	analyzerMu.Lock()
	analyzerInstance = analyzer
	analyzerMu.Unlock()
}

// currentSourceAnalyzer returns the installed host analyzer, if any.
func currentSourceAnalyzer() SourceAnalyzer {
	analyzerMu.RLock()
	defer analyzerMu.RUnlock()
	return analyzerInstance
}

type sourceAnalyzerSnapshotter interface {
	SnapshotAnalyzer() (func(context.Context, string, string) ([]byte, error), func(string) string, func(string) string, string, string)
}

type sourceAnalysis struct {
	analyze          func(context.Context, string, string) ([]byte, error)
	classify, kinds  func(string) string
	version, formats string
	parallel         bool
}

// captureSourceAnalysis keeps dispatch and validation on one analyzer generation.
func captureSourceAnalysis() sourceAnalysis {
	analyzer := currentSourceAnalyzer()
	if snapshotter, ok := analyzer.(sourceAnalyzerSnapshotter); ok {
		analyze, classify, kinds, version, formats := snapshotter.SnapshotAnalyzer()
		return sourceAnalysis{analyze, classify, kinds, version, formats, true}
	}
	a := sourceAnalysis{classify: classifyExtension, kinds: defaultAnalysisKinds,
		version: storeAnalyzerVersion, formats: storeFormats}
	if analyzer != nil {
		a.analyze = analyzer.Analyze
	}
	if catalog, ok := analyzer.(sourceExtensionCatalog); ok {
		a.classify = catalog.ClassifyExtension
	}
	if catalog, ok := analyzer.(sourceKindCatalog); ok {
		a.kinds = catalog.AnalysisKinds
	}
	if catalog, ok := analyzer.(sourceVersionCatalog); ok {
		if version := catalog.AnalyzerVersion(); version != "" {
			a.version = version
		}
		if formats := catalog.Formats(); formats != "" {
			a.formats = formats
		}
	}
	return a
}

func classifySource(path, prefix string) string {
	classify := classifyExtension
	if catalog, ok := currentSourceAnalyzer().(sourceExtensionCatalog); ok {
		classify = catalog.ClassifyExtension
	}
	return classifySourceWith(path, prefix, classify)
}

func classifySourceWith(path, prefix string, classify func(string) string) string {
	if isGoFile(path) {
		return "go"
	}
	if isDocFile(path) {
		return "doc"
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	if ext != "" {
		return classify(ext)
	}
	return classifyShebang(prefix)
}

func (a sourceAnalysis) current() bool {
	current := captureSourceAnalysis()
	return current.version == a.version && current.formats == a.formats
}

func (a sourceAnalysis) analysisKinds(language string) string {
	if kinds := a.kinds(language); kinds != "" {
		return kinds
	}
	return defaultAnalysisKinds(language)
}

func classifyExtension(ext string) string {
	switch ext {
	case "c":
		return "c"
	case "h":
		return "c-family"
	case "cc", "cpp", "cxx", "hpp":
		return "cpp"
	case "cs":
		return "csharp"
	case "rs":
		return "rust"
	case "lua":
		return "lua"
	case "py":
		return "python"
	case "js", "cjs", "mjs":
		return "js"
	case "ts":
		return "ts"
	case "bash", "sh":
		return "bash"
	default:
		return ""
	}
}

const shebangProbeBytes = 1 + (1 << 8)

func classifyShebang(prefix string) string {
	// Read only the first line, with one extra byte to detect overflow.
	line, _, _ := strings.Cut(prefix[:min(len(prefix), shebangProbeBytes)], "\n")
	if len(line) >= shebangProbeBytes || !strings.HasPrefix(line, "#!") {
		return ""
	}
	args := strings.Fields(line[2:])
	if len(args) == 0 {
		return ""
	}
	if args[0] == "/bin/bash" || args[0] == "/usr/bin/bash" {
		return "bash"
	}
	if args[0] != "/usr/bin/env" {
		return ""
	}
	args = args[1:]
	if len(args) > 1 && args[0] == "-S" && args[1] == "bash" {
		return "bash"
	}
	if len(args) == 1 && args[0] == "bash" {
		return "bash"
	}
	return ""
}

type analysisRow struct {
	kind, name, owner string
	start, end        int
}

type analysisReply struct {
	partial bool
	rows    []analysisRow
}

var errAnalysisReply = errors.New("idx: invalid analyzer reply")

func fileSizeLimitError(rel, language string, limit int64) error {
	if language == "" {
		// A selected file without an extension was recognized by its shebang.
		language = "bash"
	}
	return fmt.Errorf("idx: analyze %q (%s): %w exceeded (%d bytes)", rel, language, errReadSizeLimit, limit)
}

func decodeAnalysis(raw []byte, language string, lines, maxBytes, maxRows int) (analysisReply, error) {
	return decodeAnalysisWithKinds(raw, analysisKinds(language), lines, maxBytes, maxRows)
}

func decodeAnalysisWithKinds(raw []byte, kinds string, lines, maxBytes, maxRows int) (analysisReply, error) {
	if len(raw) > maxBytes {
		return analysisReply{}, fmt.Errorf("idx: analyzer reply size limit exceeded (%d bytes)", maxBytes)
	}
	if !utf8.Valid(raw) || kinds == "" {
		return analysisReply{}, errAnalysisReply
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return analysisReply{}, errAnalysisReply
	}
	var version int
	var status string
	var rows []analysisRow
	seen := make(map[string]bool, 3)
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return analysisReply{}, errAnalysisReply
		}
		seen[key] = true
		switch key {
		case "version":
			err = d.Decode(&version)
		case "status":
			err = d.Decode(&status)
		case "rows":
			rows, err = readAnalysisRows(d, kinds, lines, maxRows)
			if err != nil {
				return analysisReply{}, err
			}
		default:
			return analysisReply{}, errAnalysisReply
		}
		if err != nil {
			return analysisReply{}, errAnalysisReply
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') || d.Decode(new(json.RawMessage)) != io.EOF ||
		version != 1 || (status != "complete" && status != "partial") || rows == nil {
		return analysisReply{}, errAnalysisReply
	}
	return analysisReply{partial: status == "partial", rows: rows}, nil
}

func readAnalysisRows(d *json.Decoder, kinds string, lines, maxRows int) ([]analysisRow, error) {
	if token, err := d.Token(); err != nil || token != json.Delim('[') {
		return nil, errAnalysisReply
	}
	d.UseNumber()
	rows := make([]analysisRow, 0)
	for d.More() {
		if len(rows) >= maxRows {
			return nil, fmt.Errorf("idx: analyzer row count limit exceeded (%d rows)", maxRows)
		}
		entry, ok := decodeAnalysisRow(d, kinds, lines)
		if !ok {
			return nil, errAnalysisReply
		}
		rows = append(rows, entry)
	}
	if token, err := d.Token(); err != nil || token != json.Delim(']') {
		return nil, errAnalysisReply
	}
	return rows, nil
}

func decodeAnalysisRow(d *json.Decoder, kinds string, lines int) (analysisRow, bool) {
	if token, err := d.Token(); err != nil || token != json.Delim('[') {
		return analysisRow{}, false
	}
	var fields [5]json.Token
	for i := range fields {
		if !d.More() {
			return analysisRow{}, false
		}
		token, err := d.Token()
		if err != nil {
			return analysisRow{}, false
		}
		// Reject nested values before parsing their contents.
		switch token.(type) {
		case string, json.Number:
			fields[i] = token
		default:
			return analysisRow{}, false
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim(']') {
		return analysisRow{}, false
	}
	kind, kindOK := fields[0].(string)
	name, nameOK := fields[1].(string)
	owner, ownerOK := fields[2].(string)
	first, firstOK := fields[3].(json.Number)
	last, lastOK := fields[4].(json.Number)
	start, startErr := first.Int64()
	end, endErr := last.Int64()
	if !kindOK || !nameOK || !ownerOK || !firstOK || !lastOK || startErr != nil || endErr != nil ||
		kind == "" || strings.ContainsAny(kind, " \t\r\n") || !strings.Contains(kinds, " "+kind+" ") ||
		strings.TrimSpace(name) == "" || start < 1 || end < start || end > int64(lines) {
		return analysisRow{}, false
	}
	return analysisRow{kind: kind, name: name, owner: owner, start: int(start), end: int(end)}, true
}

func analysisKinds(language string) string {
	if catalog, ok := currentSourceAnalyzer().(sourceKindCatalog); ok {
		if kinds := catalog.AnalysisKinds(language); kinds != "" {
			return kinds
		}
	}
	return defaultAnalysisKinds(language)
}

func defaultAnalysisKinds(language string) string {
	switch language {
	case "bash":
		return " func var source "
	case "lua":
		return " func method import "
	case "python":
		return " func method class "
	case "rust":
		return " func method module struct enum trait "
	case "js":
		return " func method class arrow "
	case "ts":
		return " func method class arrow interface type enum "
	case "c":
		return " func prototype macro typedef enum struct "
	case "cpp", "c-family":
		return " func method class namespace prototype macro typedef enum struct "
	case "csharp":
		return " func method namespace class interface property "
	default:
		return ""
	}
}

// EOF: "analyze.go"
