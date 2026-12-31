// File: "main.go"

// Package cli implements the we-minillm command: a compact CPU-only local LLM
// (Qwen3-0.6B by default; Qwen3-1.7B and Qwen3-4B opt-in) behind an
// OpenAI-compatible loopback HTTP API, plus model download and version
// commands.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/azorg/we-minillm/backend"
	"github.com/azorg/we-minillm/internal/modelinfo"
	"github.com/azorg/we-minillm/server"
)

// IO carries standard streams for testable CLI execution.
type IO struct {
	// Stdin is the input stream.
	Stdin io.Reader

	// Stdout is the output stream.
	Stdout io.Writer

	// Stderr is the diagnostic stream.
	Stderr io.Writer
}

// Main runs the we-minillm command dispatcher and returns a process exit code.
func Main(args []string, streams IO, buildVersion string) int {
	if streams.Stdin == nil {
		streams.Stdin = os.Stdin
	}
	if streams.Stdout == nil {
		streams.Stdout = os.Stdout
	}
	if streams.Stderr == nil {
		streams.Stderr = os.Stderr
	}
	setVersion(buildVersion)
	argv := args
	if len(argv) > 0 {
		argv = argv[1:]
	}
	if len(argv) == 0 {
		printUsage(streams.Stderr)
		return 2
	}
	switch argv[0] {
	case "-h", "--h", "help":
		printUsage(streams.Stdout)
		return 0
	case "-v", "--version", "version":
		fmt.Fprintf(streams.Stdout, "we-minillm %s\n", versionString)
		return 0
	case "download":
		return runDownload(argv[1:], streams)
	case "serve":
		return runServe(argv[1:], streams)
	case "models":
		return runModels(argv[1:], streams)
	default:
		fmt.Fprintf(streams.Stderr, "we-minillm: unknown command %q\n", argv[0])
		printUsage(streams.Stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `we-minillm — compact local LLM on the CPU with an OpenAI-compatible API

Usage:
  we-minillm serve [options]
  we-minillm download [options]
  we-minillm models
  we-minillm version
  we-minillm help

Commands:
  serve       load the GGUF model and listen on a loopback HTTP address
  download    download and verify a model (default: qwen3-0.6b)
  models      list the downloadable models (id, bytes, context, file, default)
  version     print the build version

Models:
%s
serve options:
  -model PATH        GGUF model file (default: newest catalog model in models-dir)
  -models-dir DIR    models directory (default: ~/.we/models)
  -model-id ID       served model identifier (default: derived from -model file)
  -context N         context length in tokens (default: %d)
  -addr HOST:PORT    loopback listen address (default: 127.0.0.1:11435)

download options:
  -model ID          model to download (default: %s)
  -models-dir DIR    models directory (default: ~/.we/models)
  -force             download again even when a valid model exists
`, modelListLines(), modelinfo.DefaultContextWindow, modelinfo.Default().ID)
}

// modelListLines renders the catalog as indented help lines.
func modelListLines() string {
	var b strings.Builder
	for _, m := range modelinfo.Models() {
		mark := ""
		if m.ID == modelinfo.DefaultID {
			mark = " (default)"
		}
		fmt.Fprintf(&b, "  %-12s %s  %s%s\n", m.ID, humanSize(m.Size), m.Filename, mark)
	}
	return b.String()
}

// humanSize formats a byte count as MiB or GiB for help output.
func humanSize(n int64) string {
	const mib = 1 << 20
	const gib = 1 << 30
	if n >= gib {
		return fmt.Sprintf("%.1f GiB", float64(n)/gib)
	}
	return fmt.Sprintf("%.0f MiB", float64(n)/mib)
}

// runModels lists the downloadable model catalog as tab-separated fields:
// id, size in bytes, context window, file name and "default" or "-".
func runModels(args []string, streams IO) int {
	if len(args) > 0 {
		fmt.Fprintf(streams.Stderr, "we-minillm models: unexpected argument %q\n", args[0])
		return 2
	}
	for _, m := range modelinfo.Models() {
		mark := "-"
		if m.ID == modelinfo.DefaultID {
			mark = "default"
		}
		fmt.Fprintf(streams.Stdout, "%s\t%d\t%d\t%s\t%s\n", m.ID, m.Size, m.ContextWindow, m.Filename, mark)
	}
	return 0
}

// modelsDir resolves the models directory from the flag, environment and home.
func modelsDir(flagValue string) (string, error) {
	dir := strings.TrimSpace(flagValue)
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv("WE_MINILLM_MODELS_DIR"))
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		dir = filepath.Join(home, ".we", "models")
	}
	return dir, nil
}

func runDownload(args []string, streams IO) int {
	fs := flag.NewFlagSet("download", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dir, modelID string
	var force bool
	fs.StringVar(&dir, "models-dir", "", "models directory (default: ~/.we/models)")
	fs.StringVar(&modelID, "model", "", "model id to download (default: "+modelinfo.DefaultID+")")
	fs.BoolVar(&force, "force", false, "download again even when a valid model exists")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm download: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(streams.Stderr, "we-minillm download: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	m := modelinfo.Default()
	if strings.TrimSpace(modelID) != "" {
		found, ok := modelinfo.Lookup(strings.TrimSpace(modelID))
		if !ok {
			fmt.Fprintf(streams.Stderr, "we-minillm download: unknown model %q (available: %s)\n", modelID, modelIDs())
			return 2
		}
		m = found
	}
	models, err := modelsDir(dir)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm download: %v\n", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runDownloadModel(ctx, m, models, force, streams)
}

// runDownloadModel downloads m into modelsDir and reports the result on the
// streams: the source URL, size, digest and destination are always printed so
// a failed download can be completed manually; on failure the manual
// download instructions are printed after the error.
func runDownloadModel(ctx context.Context, m modelinfo.Model, modelsDir string, force bool, streams IO) int {
	target := filepath.Join(modelsDir, m.Filename)
	path, err := downloadModel(ctx, m, modelsDir, force, streams.Stderr)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm download: %v\n", err)
		fmt.Fprintln(streams.Stderr, manualDownloadHint(m, target))
		return 1
	}
	fmt.Fprintf(streams.Stdout, "model ready: %s\n", path)
	return 0
}

// modelIDs returns the comma-separated catalog identifiers for diagnostics.
func modelIDs() string {
	ids := make([]string, 0, len(modelinfo.Models()))
	for _, m := range modelinfo.Models() {
		ids = append(ids, m.ID)
	}
	return strings.Join(ids, ", ")
}

// resolveServeModel picks the GGUF file served by `serve`: an explicit path
// wins, then the default catalog file, then the newest other catalog file
// present in the models directory.
func resolveServeModel(modelsDir, explicit string) (path, id string) {
	if strings.TrimSpace(explicit) != "" {
		path = explicit
	} else {
		path = filepath.Join(modelsDir, modelinfo.Default().Filename)
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			var best string
			var bestTime int64
			for _, m := range modelinfo.Models() {
				cand := filepath.Join(modelsDir, m.Filename)
				info, err := os.Stat(cand)
				if err != nil || !info.Mode().IsRegular() {
					continue
				}
				if best == "" || info.ModTime().UnixNano() > bestTime {
					best, bestTime = cand, info.ModTime().UnixNano()
				}
			}
			if best != "" {
				path = best
			}
		}
	}
	id = modelinfo.IDForFile(filepath.Base(path))
	if id == "" {
		id = modelinfo.DefaultID
	}
	return path, id
}

func runServe(args []string, streams IO) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var modelPath, dir, modelID, addr string
	var contextSize int
	fs.StringVar(&modelPath, "model", "", "GGUF model file (or WE_MINILLM_MODEL)")
	fs.StringVar(&dir, "models-dir", "", "models directory (default: ~/.we/models)")
	fs.StringVar(&modelID, "model-id", "", "served model identifier (default: derived from -model file)")
	fs.IntVar(&contextSize, "context", modelinfo.DefaultContextWindow, "context length in tokens")
	fs.StringVar(&addr, "addr", "127.0.0.1:11435", "loopback listen address")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm serve: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(streams.Stderr, "we-minillm serve: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm serve: invalid addr %q: %v\n", addr, err)
		return 2
	}
	if !isLoopbackHost(host) {
		fmt.Fprintf(streams.Stderr, "we-minillm serve: addr must be a loopback address (127.0.0.1, ::1 or localhost)\n")
		return 2
	}
	models, err := modelsDir(dir)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm serve: %v\n", err)
		return 2
	}
	if strings.TrimSpace(modelPath) == "" {
		modelPath = strings.TrimSpace(os.Getenv("WE_MINILLM_MODEL"))
	}
	resolved, derivedID := resolveServeModel(models, modelPath)
	modelPath = resolved
	if strings.TrimSpace(modelID) == "" {
		modelID = derivedID
	}
	// #nosec G703 -- modelPath comes from the explicit -model flag, the
	// WE_MINILLM_MODEL override or the fixed models directory (local operator)
	if info, statErr := os.Stat(modelPath); statErr != nil || !info.Mode().IsRegular() {
		fmt.Fprintf(streams.Stderr, "we-minillm serve: model not found: %s (run `we-minillm download`)\n", modelPath)
		return 1
	}
	b, err := backend.Open(modelPath, modelID, contextSize)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm serve: %v\n", err)
		return 1
	}
	defer func() { _ = b.Close() }()
	srv := server.New(b)
	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm serve: listen: %v\n", err)
		return 1
	}
	url := "http://" + listener.Addr().String()
	fmt.Fprintf(streams.Stdout, "listening on %s\n", url)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		errCh <- httpSrv.Serve(listener)
	}()
	select {
	case <-ctx.Done():
		srv.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		return 0
	case serveErr := <-errCh:
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			fmt.Fprintf(streams.Stderr, "we-minillm serve: %v\n", serveErr)
			return 1
		}
		return 0
	}
}

// isLoopbackHost reports whether host is a loopback address name or IP.
func isLoopbackHost(host string) bool {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// EOF: "main.go"
