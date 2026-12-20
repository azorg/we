// File: "snapshot.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tools"
)

// snapshotApp implements `we snapshot list|restore`.
type snapshotApp struct{}

func (snapshotApp) Name() string { return "snapshot" }
func (snapshotApp) Description() string {
	return "list or restore pre-change file snapshots"
}

func snapshotDir() string { return filepath.Join(config.DefaultDir(), "snapshots") }

func (snapshotApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "snapshot", args); handled {
		return code
	}
	sub := "list"
	rest := args
	if len(args) > 0 {
		switch args[0] {
		case "list", "ls", "restore":
			sub = args[0]
			rest = args[1:]
		}
	}
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("snapshot list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var asJSON bool
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersed(fs, rest); err != nil {
			fmt.Fprintf(streams.Stderr, "we snapshot list: %v\n", err)
			return 2
		}
		entries, err := tools.ListSnapshots(snapshotDir())
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we snapshot list: %v\n", err)
			return 1
		}
		if asJSON {
			if entries == nil {
				entries = []tools.SnapshotMeta{}
			}
			return writeJSON(streams, entries)
		}
		if len(entries) == 0 {
			fmt.Fprintln(streams.Stdout, "no snapshots")
			return 0
		}
		for _, e := range entries {
			state := "existed"
			if !e.Existed {
				state = "created"
			}
			fmt.Fprintf(streams.Stdout, "%s\t%s\t%s\t%s\n", e.ID, e.Time, state, e.Path)
		}
		return 0
	case "restore":
		if len(rest) != 1 {
			fmt.Fprintln(streams.Stderr, "we snapshot restore: usage: we snapshot restore <id>")
			return 2
		}
		meta, err := tools.RestoreSnapshot(snapshotDir(), rest[0])
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we snapshot restore: %v\n", err)
			return 1
		}
		recordAuditEvent("snapshot", "restore", "snapshot_restore", "info")
		if meta.Existed {
			fmt.Fprintf(streams.Stdout, "restored: %s\n", meta.Path)
		} else {
			fmt.Fprintf(streams.Stdout, "removed created file: %s\n", meta.Path)
		}
		return 0
	default:
		fmt.Fprintf(streams.Stderr, "we snapshot: unknown subcommand %q\n", sub)
		return 2
	}
}

// EOF: "snapshot.go"
