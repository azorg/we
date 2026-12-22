// File: "audit.go"

package cmd

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/audit"
)

// auditApp implements `we audit list|export|path`.
type auditApp struct{}

// Name implements App.
func (auditApp) Name() string { return "audit" }

// Description implements App.
func (auditApp) Description() string {
	return "view or export the local audit journal of tool decisions and actions"
}

// Run implements App.
func (auditApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "audit", args); handled {
		return code
	}
	sub := "list"
	rest := args
	if len(args) > 0 {
		switch args[0] {
		case "list", "ls", "export", "path":
			sub = args[0]
			rest = args[1:]
		}
	}
	switch sub {
	case "path":
		fmt.Fprintln(streams.Stdout, audit.FilePath(""))
		return 0
	case "list", "ls":
		return runAuditList(streams, rest)
	case "export":
		return runAuditExport(streams, rest)
	default:
		fmt.Fprintf(streams.Stderr, "we audit: unknown subcommand %q\n", sub)
		return 2
	}
}

func runAuditList(streams IO, args []string) int {
	fs := flag.NewFlagSet("audit list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON bool
	var limit int
	var kind, tool, decision string
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.IntVar(&limit, "limit", 0, "show only the most recent N entries")
	fs.StringVar(&kind, "kind", "", "filter by kind (tool_call, subagent, config, redaction, trust, permission)")
	fs.StringVar(&tool, "tool", "", "filter by tool")
	fs.StringVar(&decision, "decision", "", "filter by decision (ok, error, deny, info)")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we audit list: %v\n", err)
		return 2
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(streams.Stderr, "we audit list: unexpected argument %q\n", fs.Args()[0])
		return 2
	}
	entries, err := audit.Read("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we audit list: %v\n", err)
		return 1
	}
	entries = audit.Filter(entries, kind, tool, decision, limit)
	if asJSON {
		if entries == nil {
			entries = []audit.Entry{}
		}
		return writeJSON(streams, entries)
	}
	if len(entries) == 0 {
		fmt.Fprintln(streams.Stdout, "no audit entries")
		return 0
	}
	for _, e := range entries {
		fmt.Fprintln(streams.Stdout, audit.FormatEntry(e))
	}
	return 0
}

func runAuditExport(streams IO, args []string) int {
	fs := flag.NewFlagSet("audit export", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var format, output string
	fs.StringVar(&format, "format", "jsonl", "export format: jsonl|json")
	fs.StringVar(&output, "output", "", "output file (default stdout)")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we audit export: %v\n", err)
		return 2
	}
	if len(fs.Args()) > 1 {
		fmt.Fprintf(streams.Stderr, "we audit export: unexpected argument %q\n", fs.Args()[1])
		return 2
	}
	if len(fs.Args()) == 1 && output == "" {
		output = fs.Args()[0]
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format != "jsonl" && format != "json" {
		fmt.Fprintf(streams.Stderr, "we audit export: unsupported format %q (jsonl|json)\n", format)
		return 2
	}
	entries, err := audit.Read("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we audit export: %v\n", err)
		return 1
	}
	if entries == nil {
		entries = []audit.Entry{}
	}
	var data []byte
	if format == "json" {
		data, err = json.MarshalIndent(entries, "", "  ")
		data = append(data, '\n')
	} else {
		var sb strings.Builder
		for _, e := range entries {
			line, merr := json.Marshal(e)
			if merr != nil {
				err = merr
				break
			}
			sb.Write(line)
			sb.WriteByte('\n')
		}
		data = []byte(sb.String())
	}
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we audit export: %v\n", err)
		return 1
	}
	if output == "" {
		if _, err := streams.Stdout.Write(data); err != nil {
			fmt.Fprintf(streams.Stderr, "we audit export: %v\n", err)
			return 1
		}
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(output), DefaultDirPerm); err != nil {
		fmt.Fprintf(streams.Stderr, "we audit export: %v\n", err)
		return 1
	}
	tmp := output + ".tmp"
	if err := os.WriteFile(tmp, data, DefaultFilePerm); err != nil {
		fmt.Fprintf(streams.Stderr, "we audit export: %v\n", err)
		return 1
	}
	if err := os.Rename(tmp, output); err != nil {
		_ = os.Remove(tmp)
		fmt.Fprintf(streams.Stderr, "we audit export: %v\n", err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "exported %s entries to %s\n", strconv.Itoa(len(entries)), output)
	return 0
}

// recordAuditEvent appends a non-tool audit event; failures are intentionally
// non-fatal for the calling command (the journal is diagnostic evidence).
func recordAuditEvent(kind, tool, code, decision string) {
	_ = audit.RecordFile("", audit.Entry{
		Kind: kind, Tool: tool, Decision: decision, Code: code,
	})
}

// EOF: "audit.go"
