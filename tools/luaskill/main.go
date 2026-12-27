// File: "main.go"

// Command luaskill verifies that the Lua extension authoring skill matches the
// current public Lua API symbols and lifecycle events extracted from source.
// The gate fails when an API symbol or event is added, removed or renamed
// without updating .agents/skills/we-ext-lua/SKILL.md.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/azorg/we/internal/extapi"
)

const (
	// skillRelativePath is the normative Lua extension authoring skill.
	skillRelativePath = ".agents/skills/we-ext-lua/SKILL.md"

	// apiBegin/apiEnd delimit the checked Lua API inventory in the skill.
	apiBegin = "<!-- lua-api:begin -->"
	apiEnd   = "<!-- lua-api:end -->"

	// eventsBegin/eventsEnd delimit the checked lifecycle event inventory.
	eventsBegin = "<!-- lua-events:begin -->"
	eventsEnd   = "<!-- lua-events:end -->"
)

// requiredAnchors are normative references that must stay in the skill.
var requiredAnchors = []string{
	"REQ-EXT-071",
	"SPEC-D",
	"§5.2",
	"§5.6",
	"§5.9",
	"agent_settled",
	"agent_end",
	"properties",
	"storage: true",
	"utf8_cut",
}

// tokenRe matches backticked identifiers inside an inventory block.
var tokenRe = regexp.MustCompile("`([A-Za-z0-9_.]+)`")

// main runs the Lua skill drift gate.
func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses flags and executes the drift check, returning the process code.
func run(args []string, stdout, stderr io.Writer) int {
	if code, err := runCheck(args, stdout, stderr); err == nil {
		return code
	} else if _, reportErr := fmt.Fprintf(stderr, "lua-skill-check: %v\n", err); reportErr != nil {
		return 2
	}
	return 2
}

func runCheck(args []string, stdout, stderr io.Writer) (int, error) {
	fs := flag.NewFlagSet("luaskill", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root")
	if err := fs.Parse(args); err != nil {
		return 2, nil
	}
	problems, err := check(*root)
	if err != nil {
		return 2, err
	}
	if len(problems) > 0 {
		for _, problem := range problems {
			if _, err := fmt.Fprintf(stderr, "lua-skill-check: %s\n", problem); err != nil {
				return 2, err
			}
		}
		if _, err := fmt.Fprintf(stderr, "lua-skill-check: FAIL (findings=%d; update %s)\n",
			len(problems), skillRelativePath); err != nil {
			return 2, err
		}
		return 1, nil
	}
	symbols, _ := extapi.LuaSymbols(*root)
	events, _ := extapi.Events(*root)
	if _, err := fmt.Fprintf(stdout, "lua-skill-check: ok (%d Lua symbols, %d events)\n",
		len(symbols), len(events)); err != nil {
		return 2, err
	}
	return 0, nil
}

// check compares the skill inventories and anchors with the extracted API.
func check(root string) ([]string, error) {
	path := filepath.Join(root, skillRelativePath)
	// #nosec G304 -- reads the normative skill under the explicit repository root
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := string(data)
	symbols, err := extapi.LuaSymbols(root)
	if err != nil {
		return nil, err
	}
	events, err := extapi.Events(root)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, anchor := range requiredAnchors {
		if !strings.Contains(text, anchor) {
			problems = append(problems, fmt.Sprintf("missing required anchor %q", anchor))
		}
	}
	apiTokens, err := blockTokens(text, apiBegin, apiEnd)
	if err != nil {
		problems = append(problems, err.Error())
	} else {
		problems = append(problems, diff("Lua API", symbols, apiTokens)...)
	}
	eventTokens, err := blockTokens(text, eventsBegin, eventsEnd)
	if err != nil {
		problems = append(problems, err.Error())
	} else {
		problems = append(problems, diff("event", events, eventTokens)...)
	}
	return problems, nil
}

// blockTokens extracts backticked tokens between begin and end markers.
func blockTokens(text, begin, end string) ([]string, error) {
	start := strings.Index(text, begin)
	if start < 0 {
		return nil, fmt.Errorf("missing marker %s", begin)
	}
	rest := text[start+len(begin):]
	stop := strings.Index(rest, end)
	if stop < 0 {
		return nil, fmt.Errorf("missing marker %s", end)
	}
	block := rest[:stop]
	seen := map[string]bool{}
	var out []string
	for _, m := range tokenRe.FindAllStringSubmatch(block, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil, fmt.Errorf("empty inventory block %s", begin)
	}
	return out, nil
}

// diff compares expected source tokens with tokens in the skill inventory.
func diff(kind string, expected, actual []string) []string {
	want := map[string]bool{}
	for _, token := range expected {
		want[token] = true
	}
	got := map[string]bool{}
	for _, token := range actual {
		got[token] = true
	}
	var missing, extra []string
	for token := range want {
		if !got[token] {
			missing = append(missing, token)
		}
	}
	for token := range got {
		if !want[token] {
			extra = append(extra, token)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	var out []string
	if len(missing) > 0 {
		out = append(out, fmt.Sprintf("%s symbols missing in skill: %s",
			kind, strings.Join(missing, ", ")))
	}
	if len(extra) > 0 {
		out = append(out, fmt.Sprintf("%s symbols unknown in source: %s",
			kind, strings.Join(extra, ", ")))
	}
	return out
}

// EOF: "main.go"
