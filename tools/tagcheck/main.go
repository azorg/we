// File: "main.go"

// Command tagcheck enforces the kebab-case convention for JSON/YAML struct
// tags of project-owned file schemas. External wire protocols and LLM tool
// argument schemas keep the field names dictated by their external contract.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// kebabTag matches canonical kebab-case tag names ([a-z0-9-]).
var kebabTag = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// externalPrefixes lists package/file prefixes whose JSON/YAML tags follow an
// external protocol or LLM tool-call schema rather than a project-owned file
// format.
var externalPrefixes = []string{
	"internal/llm/",              // provider wire formats (OpenAI/Anthropic/Google/Ollama)
	"pkg/mcp/",                   // MCP JSON-RPC protocol
	"pkg/mcpbrowser/",            // MCP browser protocol
	"mcp/we-mcp-chromium/",       // Chrome DevTools Protocol
	"internal/firefox/mcp.go",    // MCP tool arguments
	"internal/idx/mcp.go",        // stdio MCP protocol
	"internal/tools/builtins.go", // LLM tool-call argument schemas
	"internal/tools/web.go",      // LLM tool-call argument schemas
	"internal/cmd/local_llm.go",  // Ollama /api/tags wire format
	"minillm/server/",            // OpenAI-compatible HTTP wire format
}

// legacyTagFields lists individual legacy compatibility fields that must keep
// a non-kebab JSON key to decode old data.
var legacyTagFields = map[string]bool{
	"internal/session/html.go:ToolCallsOld": true,
}

// finding is one non-kebab tag violation.
type finding struct {
	path  string
	line  int
	field string
	tag   string
}

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	os.Exit(run(*root, os.Stdout, os.Stderr))
}

// writeLine writes one formatted line and reports whether it succeeded.
func writeLine(w io.Writer, format string, args ...any) bool {
	_, err := fmt.Fprintf(w, format, args...)
	return err == nil
}

// run executes the gate for root and returns the process exit code.
func run(root string, stdout, stderr io.Writer) int {
	findings, err := scan(root)
	if err != nil {
		if !writeLine(stderr, "tagcheck: %v\n", err) {
			return 2
		}
		return 2
	}
	if len(findings) == 0 {
		if !writeLine(stdout, "tags-check: ok\n") {
			return 2
		}
		return 0
	}
	sort.Slice(findings, func(i, j int) bool {
		return findings[i].path < findings[j].path || (findings[i].path == findings[j].path && findings[i].line < findings[j].line)
	})
	for _, f := range findings {
		if !writeLine(stderr, "%s:%d: %s: non-kebab struct tag %q (use kebab-case or add an explicit external/legacy exception)\n", f.path, f.line, f.field, f.tag) {
			return 2
		}
	}
	if !writeLine(stderr, "tags-check: %d violation(s)\n", len(findings)) {
		return 2
	}
	return 1
}

func scan(root string) ([]finding, error) {
	var out []finding
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "vendor" || name == "bin" || name == "build" || name == "dist" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if isExternal(rel) {
			return nil
		}
		fileFindings, err := scanFile(rel, path)
		if err != nil {
			return err
		}
		out = append(out, fileFindings...)
		return nil
	})
	return out, err
}

func isExternal(rel string) bool {
	for _, prefix := range externalPrefixes {
		if rel == prefix || strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}

func scanFile(rel, path string) ([]finding, error) {
	src, err := os.ReadFile(path) // #nosec G304 -- repository source file under explicit --root
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	var out []finding
	ast.Inspect(file, func(n ast.Node) bool {
		st, ok := n.(*ast.StructType)
		if !ok {
			return true
		}
		for _, field := range st.Fields.List {
			if field.Tag == nil {
				continue
			}
			raw := strings.Trim(field.Tag.Value, "`")
			tag := parseStructTag(raw)
			if tag == "" || tag == "-" {
				continue
			}
			name := strings.Split(tag, ",")[0]
			if name == "" || kebabTag.MatchString(name) {
				continue
			}
			ident := ""
			if len(field.Names) > 0 {
				ident = field.Names[0].Name
			}
			if legacyTagFields[rel+":"+ident] {
				continue
			}
			out = append(out, finding{path: rel, line: fset.Position(field.Pos()).Line, field: ident, tag: tag})
		}
		return true
	})
	return out, nil
}

// parseStructTag returns the json or yaml tag value of a raw Go struct tag.
func parseStructTag(raw string) string {
	for _, key := range []string{"json", "yaml"} {
		prefix := key + `:"`
		if idx := strings.Index(raw, prefix); idx >= 0 {
			rest := raw[idx+len(prefix):]
			if end := strings.Index(rest, `"`); end >= 0 {
				return rest[:end]
			}
		}
	}
	return ""
}

// EOF: "main.go"
