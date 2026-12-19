// File: "run.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
)

// runApp implements the one-shot prompt command (we run / we -p).
type runApp struct{}

// Name implements App.
func (runApp) Name() string { return "run" }

// Description implements App.
func (runApp) Description() string { return "run one prompt (with tools) and print the assistant text" }

// Run implements App.
func (runApp) Run(ctx context.Context, streams IO, args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var provider, model, baseURL, apiKey, mode, permission string
	var auto bool
	var maxTokens, maxSteps int
	fs.StringVar(&provider, "provider", llm.DefaultOpenCodeGoProvider, "provider name (default: opencode-go)")
	fs.StringVar(&model, "model", llm.DefaultOpenCodeGoModel, "model identifier")
	fs.StringVar(&model, "m", llm.DefaultOpenCodeGoModel, "alias for --model")
	fs.StringVar(&baseURL, "base-url", "", "provider API base URL override")
	fs.StringVar(&apiKey, "api-key", "", "API key override (prefer OPENCODE_API_KEY)")
	fs.StringVar(&mode, "mode", "text", "output mode: text")
	fs.StringVar(&permission, "permission-mode", "", "permission mode: ask, accept-edits, full-access")
	fs.BoolVar(&auto, "auto", false, "allow all tools (same as --permission-mode full-access)")
	fs.IntVar(&maxTokens, "max-tokens", 2048, "maximum response tokens per model call")
	fs.IntVar(&maxSteps, "max-steps", 20, "maximum tool/model steps")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(streams.Stderr, "we run: %v (try --help)\n", err)
		return 2
	}
	prompt := strings.Join(fs.Args(), " ")
	if strings.TrimSpace(prompt) == "" {
		fmt.Fprintln(streams.Stderr, "we run: missing prompt (usage: we run [flags] <prompt...>)")
		return 2
	}
	if mode != "text" {
		fmt.Fprintf(streams.Stderr, "we run: unsupported --mode %q (supported: text)\n", mode)
		return 2
	}
	if provider != llm.DefaultOpenCodeGoProvider {
		fmt.Fprintf(streams.Stderr, "we run: unsupported provider %q (supported: %s)\n", provider, llm.DefaultOpenCodeGoProvider)
		return 2
	}
	perm := core.PermissionAcceptEdits
	if permission != "" {
		switch core.PermissionMode(permission) {
		case core.PermissionAsk, core.PermissionAcceptEdits, core.PermissionFullAccess:
			perm = core.PermissionMode(permission)
		default:
			fmt.Fprintf(streams.Stderr, "we run: invalid --permission-mode %q (ask|accept-edits|full-access)\n", permission)
			return 2
		}
	}
	if auto {
		perm = core.PermissionFullAccess
	}
	key := apiKey
	if key == "" {
		key = os.Getenv("OPENCODE_API_KEY")
	}
	if key == "" {
		fmt.Fprintln(streams.Stderr, "we run: missing API key (set OPENCODE_API_KEY or pass --api-key)")
		return 2
	}

	workDir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we run: determine working directory: %v\n", err)
		return 1
	}
	client := llm.NewOpenCodeGo(key, model)
	if baseURL != "" {
		client.BaseURL = baseURL
	}

	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	final, err := core.Run(sigCtx, core.Options{
		WorkDir:   workDir,
		Model:     model,
		MaxTokens: maxTokens,
		MaxSteps:  maxSteps,
		Mode:      perm,
		Registry:  tools.NewBuiltins(),
		Client:    client,
		Stdout:    streams.Stdout,
		Stderr:    streams.Stderr,
	}, prompt)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we run: %v\n", err)
		return 1
	}
	fmt.Fprintln(streams.Stdout, final)
	return 0
}

// EOF: "run.go"
