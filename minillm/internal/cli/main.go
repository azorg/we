// File: "main.go"

// Package cli implements the we-minillm command: a compact CPU-only local LLM
// (Qwen3-0.6B) behind an OpenAI-compatible loopback HTTP API, plus model
// download and version commands.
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
	default:
		fmt.Fprintf(streams.Stderr, "we-minillm: unknown command %q\n", argv[0])
		printUsage(streams.Stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `we-minillm — compact local LLM on the CPU with an OpenAI-compatible API

Usage:
  we-minillm serve [options]
  we-minillm download [options]
  we-minillm version
  we-minillm help

Commands:
  serve       load the GGUF model and listen on a loopback HTTP address
  download    download and verify the default Qwen3-0.6B Q4_K_M model
  version     print the build version

serve options:
  -model PATH        GGUF model file (default: <models-dir>/Qwen3-0.6B-Q4_K_M.gguf)
  -models-dir DIR    models directory (default: ~/.we/models)
  -model-id ID       served model identifier (default: qwen3-0.6b)
  -context N         context length in tokens (default: 8192)
  -addr HOST:PORT    loopback listen address (default: 127.0.0.1:11435)
`)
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
	var dir string
	var force bool
	fs.StringVar(&dir, "models-dir", "", "models directory (default: ~/.we/models)")
	fs.BoolVar(&force, "force", false, "download again even when a valid model exists")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm download: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(streams.Stderr, "we-minillm download: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	models, err := modelsDir(dir)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm download: %v\n", err)
		return 2
	}
	m := modelinfo.Default()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	path, err := downloadModel(ctx, m, models, force, streams.Stderr)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we-minillm download: %v\n", err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "model ready: %s\n", path)
	return 0
}

func runServe(args []string, streams IO) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var modelPath, dir, modelID, addr string
	var contextSize int
	fs.StringVar(&modelPath, "model", "", "GGUF model file (or WE_MINILLM_MODEL)")
	fs.StringVar(&dir, "models-dir", "", "models directory (default: ~/.we/models)")
	fs.StringVar(&modelID, "model-id", modelinfo.Default().ID, "served model identifier")
	fs.IntVar(&contextSize, "context", modelinfo.Default().ContextWindow, "context length in tokens")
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
	if modelPath == "" {
		modelPath = filepath.Join(models, modelinfo.Default().Filename)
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
