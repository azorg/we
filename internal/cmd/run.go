// File: "run.go"

package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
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
	var sessionDir, sessionID string
	var auto, continueSession, noSession bool
	var maxTokens, maxSteps int
	fs.StringVar(&provider, "provider", "", "provider name (default: config or opencode-go)")
	fs.StringVar(&model, "model", "", "model identifier (default: config or deepseek-v4.1-flash)")
	fs.StringVar(&model, "m", "", "alias for --model")
	fs.StringVar(&baseURL, "base-url", "", "provider API base URL override")
	fs.StringVar(&apiKey, "api-key", "", "API key override (prefer OPENCODE_API_KEY)")
	fs.StringVar(&mode, "mode", "text", "output mode: text")
	fs.StringVar(&permission, "permission-mode", "", "permission mode: ask, accept-edits, full-access")
	fs.BoolVar(&auto, "auto", false, "allow all tools (same as --permission-mode full-access)")
	fs.BoolVar(&continueSession, "continue", false, "continue the latest session for this directory")
	fs.BoolVar(&continueSession, "c", false, "alias for --continue")
	fs.StringVar(&sessionID, "session", "", "session ID to open or create")
	fs.StringVar(&sessionID, "session-id", "", "alias for --session")
	fs.StringVar(&sessionDir, "session-dir", "", "session storage directory (default ~/.we/sessions)")
	fs.BoolVar(&noSession, "no-session", false, "do not load or save a session")
	fs.IntVar(&maxTokens, "max-tokens", 0, "maximum response tokens per model call (0: config/default)")
	fs.IntVar(&maxSteps, "max-steps", 0, "maximum tool/model steps (0: config/default)")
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
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we run: %v\n", err)
		return 1
	}
	if provider == "" {
		provider = cfg.Provider
	}
	if model == "" {
		model = cfg.Model
	}
	if baseURL == "" {
		baseURL = cfg.BaseURL
	}
	if permission == "" {
		permission = cfg.PermissionMode
	}
	if maxTokens <= 0 {
		maxTokens = cfg.MaxTokens
	}
	if maxSteps <= 0 {
		maxSteps = cfg.MaxSteps
	}
	if sessionDir == "" {
		sessionDir = cfg.SessionDir
	}
	if provider != llm.DefaultOpenCodeGoProvider {
		fmt.Fprintf(streams.Stderr, "we run: unsupported provider %q (supported: %s)\n", provider, llm.DefaultOpenCodeGoProvider)
		return 2
	}
	perm := core.PermissionAcceptEdits
	switch core.PermissionMode(permission) {
	case core.PermissionAsk, core.PermissionAcceptEdits, core.PermissionFullAccess:
		perm = core.PermissionMode(permission)
	default:
		fmt.Fprintf(streams.Stderr, "we run: invalid --permission-mode %q (ask|accept-edits|full-access)\n", permission)
		return 2
	}
	if auto {
		perm = core.PermissionFullAccess
	}
	key := apiKey
	if key == "" {
		key = os.Getenv("OPENCODE_API_KEY")
	}
	if key == "" {
		stored, err := config.LoadAPIKey(config.DefaultDir(), provider)
		if err == nil {
			key = stored
		}
	}
	if key == "" {
		fmt.Fprintln(streams.Stderr, "we run: missing API key (set OPENCODE_API_KEY, pass --api-key, or run we auth set)")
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

	store := session.NewFileStore(sessionDir)
	var sess *session.Session
	var history []llm.Message
	if !noSession {
		if continueSession {
			loaded, err := store.Latest(ctx, workDir)
			if err == nil {
				sess = loaded
			} else if !errors.Is(err, os.ErrNotExist) {
				fmt.Fprintf(streams.Stderr, "we run: load session: %v\n", err)
				return 1
			}
		} else if sessionID != "" {
			loaded, err := store.Load(ctx, sessionID)
			if err == nil {
				sess = loaded
			} else if !errors.Is(err, os.ErrNotExist) {
				fmt.Fprintf(streams.Stderr, "we run: load session: %v\n", err)
				return 1
			}
		}
		if sess != nil {
			history = sess.Messages
		} else {
			sess = &session.Session{Header: session.Header{ID: sessionID, Cwd: workDir, Model: model}}
			if sess.Header.ID == "" {
				sess.Header.ID = session.NewID()
			}
		}
	}

	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	res, err := core.Run(sigCtx, core.Options{
		WorkDir:   workDir,
		Model:     model,
		MaxTokens: maxTokens,
		MaxSteps:  maxSteps,
		Mode:      perm,
		Registry:  tools.NewBuiltins(),
		Client:    client,
		History:   history,
		OnEvent: func(ev core.Event) {
			if ev.Type == core.EventToolStart {
				fmt.Fprintf(streams.Stderr, "[tool] %s\n", ev.Tool)
			}
		},
	}, prompt)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we run: %v\n", err)
		return 1
	}
	if !noSession && sess != nil {
		sess.Header.Cwd = workDir
		sess.Header.Model = model
		sess.Messages = res.Messages
		if err := store.Save(ctx, sess); err != nil {
			fmt.Fprintf(streams.Stderr, "we run: save session: %v\n", err)
			return 1
		}
	}
	fmt.Fprintln(streams.Stdout, res.Text)
	return 0
}

// EOF: "run.go"
