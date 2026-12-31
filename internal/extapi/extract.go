// File: "extract.go"

// Package extapi extracts extension API symbols and lifecycle event names from
// runtime sources so documentation and skills can be checked for drift.
package extapi

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	reSetGlobal = regexp.MustCompile(`L\.SetGlobal\("([A-Za-z0-9_]+)"`)
	reSetFields = regexp.MustCompile(`(?s)setLuaFields\(([^,\n]+),\s*map\[string]lua\.LValue\{(.*?)\n\t\}\)`)
	reFieldKey  = regexp.MustCompile(`"([A-Za-z0-9_]+)":`)
	reRawFunc   = regexp.MustCompile(`(\w+)\.RawSetString\("([A-Za-z0-9_]+)",\s*L\.NewFunction`)
	reWeRaw     = regexp.MustCompile(`\bwe\.RawSetString\("([A-Za-z0-9_]+)"`)
	reRawString = regexp.MustCompile(`RawGetString\("([a-z0-9_]+)"\)`)
	reFuncDecl  = regexp.MustCompile(`^func\s+(?:\([^)]*\)\s*)?(\w+)\s*\(`)
	reLevels    = regexp.MustCompile(`range \[\]string\{([^}]*)\}`)
	reQuoted    = regexp.MustCompile(`"([a-z0-9_]+)"`)
	reCoreEvent = regexp.MustCompile(`Event\w+\s+EventType\s*=\s*"([a-z0-9_]+)"`)
	reCoreEmit  = regexp.MustCompile(`emitExtension\("([a-z0-9_]+)"`)
	reCompact   = regexp.MustCompile(`collect\([^\n]*"([a-z0-9_]+_compact)"`)
	reFilter    = regexp.MustCompile(`(?:ToolFilterHook|LuaRecoveryHook|ResponsePresentedHook)\s*=\s*"([a-z0-9_]+)"`)
)

// LuaSymbols returns the sorted public Lua API symbol names declared in
// pkg/ext/*.go under root.
func LuaSymbols(root string) ([]string, error) {
	text, err := fileTexts(root, "pkg/ext/*.go")
	if err != nil {
		return nil, err
	}
	return ExtractLuaSymbols(text), nil
}

// ExtractLuaSymbols extracts global functions, we.* module fields and table
// methods from Go source text. It recognizes L.SetGlobal, setLuaFields and
// RawSetString registrations, including modules attached with we.RawSetString
// and methods registered inside helper table constructors.
func ExtractLuaSymbols(text string) []string {
	var out []string
	out = append(out, matchesFirst(reSetGlobal, text)...)
	for _, m := range reSetFields.FindAllStringSubmatchIndex(text, -1) {
		receiver := text[m[2]:m[3]]
		block := text[m[4]:m[5]]
		path := receiverPath(receiver, text, m[0])
		if path == "" {
			continue
		}
		if path == "we.session.state" || path == "we.session.timer" {
			out = append(out, path)
		}
		if path == "we.json" {
			out = append(out, "json")
		}
		for _, key := range matchesFirst(reFieldKey, block) {
			out = append(out, path+"."+key)
			if path == "we.json" {
				out = append(out, "json."+key)
			}
		}
	}
	for _, m := range reWeRaw.FindAllStringSubmatch(text, -1) {
		out = append(out, "we."+m[1])
	}
	for _, m := range reRawFunc.FindAllStringSubmatchIndex(text, -1) {
		receiver := text[m[2]:m[3]]
		key := text[m[4]:m[5]]
		path := rawReceiverPath(receiver, text, m[0])
		if path != "" {
			out = append(out, path+"."+key)
			if path == "we.session.state" {
				out = append(out, path)
			}
		}
	}
	for _, block := range findFuncBodies(text, "loggerTable") {
		for _, m := range reLevels.FindAllStringSubmatch(block, -1) {
			for _, level := range matchesFirst(reQuoted, m[1]) {
				out = append(out, "we.logger."+level)
			}
		}
	}
	return uniqueSorted(out)
}

// Events returns sorted extension event and hook names extracted from core and
// extension sources under root.
func Events(root string) ([]string, error) {
	coreText, err := fileTexts(root, "internal/core/*.go")
	if err != nil {
		return nil, err
	}
	var out []string
	out = append(out, matchesFirst(reCoreEvent, coreText)...)
	out = append(out, matchesFirst(reCoreEmit, coreText)...)
	out = append(out, matchesFirst(reCompact, coreText)...)
	for _, path := range []string{"pkg/ext/const.go", "pkg/ext/lua_recovery.go"} {
		if text, err := readFile(root, path); err == nil {
			out = append(out, matchesFirst(reFilter, text)...)
		}
	}
	return uniqueSorted(out), nil
}

// receiverPath maps a setLuaFields receiver expression to its Lua path.
func receiverPath(receiver, text string, pos int) string {
	r := strings.TrimSpace(receiver)
	if m := reRawString.FindStringSubmatch(r); m != nil {
		return "we." + m[1]
	}
	switch r {
	case "weTable":
		return "we"
	case "jsonTable":
		return "we.json"
	case "sessionState":
		return "we.session.state"
	case "sessionTimers":
		return "we.session.timer"
	case "clock":
		return "we.time"
	case "exec":
		return "we.exec"
	}
	if strings.HasSuffix(r, "Table") {
		return "we." + strings.ToLower(strings.TrimSuffix(r, "Table"))
	}
	switch enclosingFunc(text, pos) {
	case "settingsTable":
		if r == "t" {
			return "we.settings"
		}
	case "dbTable":
		if r == "table" {
			return "we.db"
		}
	case "loggerTable":
		if r == "t" {
			return "we.logger"
		}
	}
	return ""
}

// rawReceiverPath maps a RawSetString receiver to its Lua path.
func rawReceiverPath(receiver, text string, pos int) string {
	switch receiver {
	case "we":
		return "we"
	case "sessionState":
		return "we.session.state"
	case "storageTable":
		return "we.storage"
	}
	if strings.HasSuffix(receiver, "Table") {
		return "we." + strings.ToLower(strings.TrimSuffix(receiver, "Table"))
	}
	switch enclosingFunc(text, pos) {
	case "dbTable":
		if receiver == "table" {
			return "we.db"
		}
	case "indexWorkspaceTable":
		if receiver == "table" {
			return "we.index.workspace"
		}
	case "indexDBLuaTable":
		if receiver == "table" {
			return "we.index.db"
		}
	}
	return ""
}

// enclosingFunc finds the nearest preceding top-level Go function name.
func enclosingFunc(text string, pos int) string {
	if pos > len(text) {
		pos = len(text)
	}
	prefix := text[:pos]
	for {
		lineStart := strings.LastIndexByte(prefix, '\n')
		line := prefix[lineStart+1:]
		if m := reFuncDecl.FindStringSubmatch(line); m != nil {
			return m[1]
		}
		if lineStart < 0 {
			return ""
		}
		prefix = prefix[:lineStart]
	}
}

// findFuncBodies returns bodies of named Go functions in text.
func findFuncBodies(text, name string) []string {
	re := regexp.MustCompile(`(?s)func\s+(?:\([^)]*\)\s*)?` + regexp.QuoteMeta(name) + `\s*\([^)]*\)[^{]*\{(.*?)\n\}`)
	var out []string
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}

// matchesFirst returns the first capture group of every regexp match.
func matchesFirst(re *regexp.Regexp, text string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		if v := strings.TrimSpace(m[1]); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// uniqueSorted deduplicates and sorts strings.
func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// fileTexts returns concatenated contents of files matching pattern.
func fileTexts(root, pattern string) (string, error) {
	files, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, f := range files {
		if strings.HasSuffix(filepath.Base(f), "_test.go") {
			continue
		}
		// #nosec G304 -- reads repository source files under the explicit root
		data, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		b.Write(data)
		b.WriteString("\n")
	}
	return b.String(), nil
}

// readFile reads one repository file under root.
func readFile(root, rel string) (string, error) {
	// #nosec G304 -- reads a repository source file under the explicit root
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// EOF: "extract.go"
