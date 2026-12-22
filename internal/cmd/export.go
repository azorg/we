// File: "export.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/session"
)

// deriveExportOutput returns the default output path when [out] is omitted:
// the input path with .jsonl replaced by .html (or .html appended).
func deriveExportOutput(input string) string {
	out := input
	if strings.HasSuffix(strings.ToLower(out), ".jsonl") {
		out = out[:len(out)-6]
	}
	return out + ".html"
}

// exportFormatFromPath selects HTML or JSONL from the output path.
func exportFormatFromPath(path string) string {
	if strings.HasSuffix(strings.ToLower(path), ".jsonl") {
		return "jsonl"
	}
	return "html"
}

// loadExportSession resolves input as an existing session file path (relative
// to cwd or absolute) or as a stored session ID, then loads it.
func loadExportSession(ctx context.Context, store *session.FileStore, input string) (*session.Session, error) {
	if info, err := os.Stat(input); err == nil && !info.IsDir() {
		abs, err := filepath.Abs(input)
		if err != nil {
			return nil, err
		}
		return store.Load(ctx, abs)
	}
	return store.Load(ctx, input)
}

// writeSessionJSONL writes one session in the JSONL session file format.
func writeSessionJSONL(sess *session.Session, w io.Writer) error {
	enc := json.NewEncoder(w)
	if err := enc.Encode(sess.Header); err != nil {
		return err
	}
	for _, msg := range sess.Messages {
		if err := enc.Encode(msg); err != nil {
			return err
		}
	}
	for _, entry := range sess.Custom {
		entry.Type = "custom"
		if err := enc.Encode(entry); err != nil {
			return err
		}
	}
	return nil
}

// runExportCommand implements the top-level `we --export <file> [out]`
// option: export a session file (or stored session ID) to HTML or JSONL and
// exit. HTML is the default; a .jsonl output selects JSONL.
func runExportCommand(ctx context.Context, streams IO, args []string) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(streams.Stderr, "we --export: usage: we --export <file|id> [output]")
		return 2
	}
	input := strings.TrimSpace(args[0])
	if input == "" {
		fmt.Fprintln(streams.Stderr, "we --export: input file is required")
		return 2
	}
	output := ""
	if len(args) == 2 {
		output = strings.TrimSpace(args[1])
		if output == "" {
			fmt.Fprintln(streams.Stderr, "we --export: output path is empty")
			return 2
		}
	} else {
		output = deriveExportOutput(input)
	}
	store, _ := sessionStore("")
	sess, err := loadExportSession(ctx, store, input)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we --export: %v\n", err)
		return 1
	}
	format := exportFormatFromPath(output)
	var w io.Writer = streams.Stdout
	var file *os.File
	if output != "-" {
		f, err := os.OpenFile(output, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|O_NOFOLLOW, DefaultFilePerm)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we --export: %v\n", err)
			return 1
		}
		file = f
		w = f
	}
	if format == "jsonl" {
		err = writeSessionJSONL(sess, w)
	} else {
		err = session.ExportHTML(sess, w)
	}
	if file != nil {
		_ = file.Close()
	}
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we --export: %v\n", err)
		return 1
	}
	if output != "-" {
		fmt.Fprintf(streams.Stdout, "exported: %s\n", output)
	}
	return 0
}

// EOF: "export.go"
