// File: "session.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/session"
)

type lsApp struct{}

func (lsApp) Name() string { return "ls" }

func (lsApp) Description() string { return "list saved sessions (shortcut for we session list)" }

func (lsApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "ls", args); handled {
		return code
	}
	return sessionApp{}.Run(ctx, streams, append([]string{"list"}, args...))
}

type sessionApp struct{}

func (sessionApp) Name() string { return "session" }
func (sessionApp) Description() string {
	return "manage saved sessions (list/show/export/import/delete/fork/rename)"
}

// resolveSessionDir applies the precedence: explicit --session-dir >
// WE_SESSION_DIR > config session-dir/sessions.dir/paths.sessionDir >
// <effective agent dir>/sessions (paths.agentDir aware).
func resolveSessionDir(flagDir string, cfg config.Config) string {
	if dir := strings.TrimSpace(flagDir); dir != "" {
		return dir
	}
	if env := strings.TrimSpace(os.Getenv("WE_SESSION_DIR")); env != "" {
		return env
	}
	if dir := strings.TrimSpace(cfg.EffectiveSessionDir()); dir != "" {
		return dir
	}
	if strings.TrimSpace(os.Getenv("WE_AGENT_DIR")) == "" && strings.TrimSpace(cfg.Paths.AgentDir) != "" {
		return filepath.Join(cfg.EffectiveAgentDir(), session.DefaultSessionsDirName)
	}
	return session.DefaultDir()
}

func sessionStore(flagDir string) (*session.FileStore, error) {
	cfg, _ := config.Load("")
	return session.NewFileStore(resolveSessionDir(flagDir, cfg)), nil
}

func (sessionApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "session", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we session <list|show|export|import|delete|fork|rename> [options]  (shortcut: we ls)")
		return 2
	}
	sub := args[0]
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("session list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var dir string
		var asJSON bool
		fs.StringVar(&dir, "session-dir", "", "session storage directory")
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we session list: %v\n", err)
			return 2
		}
		store, _ := sessionStore(dir)
		infos, err := store.List(ctx)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we session list: %v\n", err)
			return 1
		}
		if asJSON {
			return writeJSON(streams, infos)
		}
		if len(infos) == 0 {
			fmt.Fprintln(streams.Stdout, "no sessions")
			return 0
		}
		for _, in := range infos {
			name := ""
			if in.Name != "" {
				name = "  name=" + in.Name
			}
			fmt.Fprintf(streams.Stdout, "%s  %s  model=%s  messages=%d  cwd=%s%s\n",
				in.ID, in.Updated.UTC().Format("2006-01-02T15:04:05Z"), in.Model, in.Messages, in.Cwd, name)
		}
		return 0
	case "show":
		fs := flag.NewFlagSet("session show", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var dir string
		var asJSON bool
		fs.StringVar(&dir, "session-dir", "", "session storage directory")
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we session show: %v\n", err)
			return 2
		}
		if len(fs.Args()) == 0 {
			fmt.Fprintln(streams.Stderr, "we session show: session id is required")
			return 2
		}
		store, _ := sessionStore(dir)
		sess, err := store.Load(ctx, fs.Args()[0])
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we session show: %v\n", err)
			return 1
		}
		if asJSON {
			return writeJSON(streams, struct {
				Header   session.Header `json:"header"`
				Messages any            `json:"messages"`
			}{Header: sess.Header, Messages: sess.Messages})
		}
		fmt.Fprintf(streams.Stdout, "id: %s\n", sess.Header.ID)
		if sess.Header.Name != "" {
			fmt.Fprintf(streams.Stdout, "name: %s\n", sess.Header.Name)
		}
		fmt.Fprintf(streams.Stdout, "cwd: %s\nmodel: %s\nmessages: %d\ncreated: %s\nupdated: %s\n",
			sess.Header.Cwd, sess.Header.Model, len(sess.Messages), sess.Header.Created, sess.Header.Updated)
		return 0
	case "export":
		fs := flag.NewFlagSet("session export", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var dir, format string
		fs.StringVar(&dir, "session-dir", "", "session storage directory")
		fs.StringVar(&format, "format", "", "export format: jsonl (default) or html (auto by .html extension)")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we session export: %v\n", err)
			return 2
		}
		rest := fs.Args()
		if len(rest) == 0 {
			fmt.Fprintln(streams.Stderr, "we session export: session id is required")
			return 2
		}
		format = strings.ToLower(strings.TrimSpace(format))
		if format == "" && len(rest) > 1 {
			lower := strings.ToLower(rest[1])
			if strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm") {
				format = "html"
			}
		}
		if format == "" {
			format = "jsonl"
		}
		if format != "jsonl" && format != "html" {
			fmt.Fprintf(streams.Stderr, "we session export: unknown --format %q (jsonl|html)\n", format)
			return 2
		}
		store, _ := sessionStore(dir)
		var w io.Writer = streams.Stdout
		var file *os.File
		if len(rest) > 1 {
			f, err := os.OpenFile(rest[1], os.O_CREATE|os.O_WRONLY|os.O_TRUNC|O_NOFOLLOW, DefaultFilePerm)
			if err != nil {
				fmt.Fprintf(streams.Stderr, "we session export: %v\n", err)
				return 1
			}
			file = f
			w = f
		}
		var err error
		if format == "html" {
			var sess *session.Session
			sess, err = store.Load(ctx, rest[0])
			if err == nil {
				err = session.ExportHTML(sess, w)
			}
		} else {
			err = store.Export(ctx, rest[0], w)
		}
		if file != nil {
			_ = file.Close()
		}
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we session export: %v\n", err)
			return 1
		}
		if file != nil {
			fmt.Fprintf(streams.Stdout, "session exported: %s\n", rest[1])
		}
		return 0
	case "import":
		fs := flag.NewFlagSet("session import", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var dir string
		var overwrite bool
		fs.StringVar(&dir, "session-dir", "", "session storage directory")
		fs.BoolVar(&overwrite, "overwrite", false, "overwrite an existing session with the same ID")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we session import: %v\n", err)
			return 2
		}
		if len(fs.Args()) == 0 {
			fmt.Fprintln(streams.Stderr, "we session import: file path is required")
			return 2
		}
		store, _ := sessionStore(dir)
		sess, err := store.Import(ctx, fs.Args()[0], overwrite)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we session import: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "session imported: %s\n", sess.Header.ID)
		return 0
	case "delete", "rm":
		fs := flag.NewFlagSet("session delete", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var dir string
		fs.StringVar(&dir, "session-dir", "", "session storage directory")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we session delete: %v\n", err)
			return 2
		}
		if len(fs.Args()) == 0 {
			fmt.Fprintln(streams.Stderr, "we session delete: session id is required")
			return 2
		}
		store, _ := sessionStore(dir)
		if err := store.Delete(ctx, fs.Args()[0]); err != nil {
			fmt.Fprintf(streams.Stderr, "we session delete: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "session deleted: %s\n", fs.Args()[0])
		return 0
	case "fork":
		fs := flag.NewFlagSet("session fork", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var dir, name string
		fs.StringVar(&dir, "session-dir", "", "session storage directory")
		fs.StringVar(&name, "name", "", "name for the forked session")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we session fork: %v\n", err)
			return 2
		}
		if len(fs.Args()) == 0 {
			fmt.Fprintln(streams.Stderr, "we session fork: session id is required")
			return 2
		}
		store, _ := sessionStore(dir)
		fork, err := store.Fork(ctx, fs.Args()[0], name)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we session fork: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "session forked: %s\n", fork.Header.ID)
		return 0
	case "rename":
		fs := flag.NewFlagSet("session rename", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var dir string
		fs.StringVar(&dir, "session-dir", "", "session storage directory")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we session rename: %v\n", err)
			return 2
		}
		rest := fs.Args()
		if len(rest) < 2 {
			fmt.Fprintln(streams.Stderr, "we session rename: usage: we session rename <id> <name>")
			return 2
		}
		store, _ := sessionStore(dir)
		sess, err := store.Rename(ctx, rest[0], strings.Join(rest[1:], " "))
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we session rename: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "session renamed: %s (%s)\n", sess.Header.ID, sess.Header.Name)
		return 0
	default:
		fmt.Fprintf(streams.Stderr, "we session: unknown subcommand %q\n", sub)
		return 2
	}
}

// EOF: "session.go"
