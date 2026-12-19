// File: "run.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/internal/llm"
)

// runApp implements the one-shot prompt command (we run / we -p).
type runApp struct{}

// Name implements App.
func (runApp) Name() string { return "run" }

// Description implements App.
func (runApp) Description() string { return "run one prompt and print the assistant text" }

// Run implements App.
func (runApp) Run(ctx context.Context, streams IO, args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var provider, model, baseURL, apiKey, mode string
	var maxTokens int
	fs.StringVar(&provider, "provider", llm.DefaultOpenCodeGoProvider, "provider name (default: opencode-go)")
	fs.StringVar(&model, "model", llm.DefaultOpenCodeGoModel, "model identifier")
	fs.StringVar(&model, "m", llm.DefaultOpenCodeGoModel, "alias for --model")
	fs.StringVar(&baseURL, "base-url", "", "provider API base URL override")
	fs.StringVar(&apiKey, "api-key", "", "API key override (prefer OPENCODE_API_KEY)")
	fs.StringVar(&mode, "mode", "text", "output mode: text")
	fs.IntVar(&maxTokens, "max-tokens", 512, "maximum response tokens")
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
	key := apiKey
	if key == "" {
		key = os.Getenv("OPENCODE_API_KEY")
	}
	if key == "" {
		fmt.Fprintln(streams.Stderr, "we run: missing API key (set OPENCODE_API_KEY or pass --api-key)")
		return 2
	}
	client := llm.NewOpenCodeGo(key, model)
	if baseURL != "" {
		client.BaseURL = baseURL
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req := llm.Request{
		Model:     model,
		MaxTokens: maxTokens,
		Messages:  []llm.Message{{Role: "user", Content: prompt}},
	}
	resp, err := client.Messages(ctx, req)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we run: %v\n", err)
		return 1
	}
	text := resp.Text()
	if text == "" {
		fmt.Fprintln(streams.Stderr, "we run: provider returned no text content")
		return 1
	}
	fmt.Fprintln(streams.Stdout, text)
	return 0
}

// EOF: "run.go"
