// File: "session_flags.go"

package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

// sessionSelection groups the shared session CLI options for run and tui.
type sessionSelection struct {
	continueLatest bool
	resume         bool
	session        string
	sessionID      string
	fork           string
	name           string
	noSession      bool
}

// bind registers the session flags on fs.
func (s *sessionSelection) bind(fs *flag.FlagSet) {
	fs.BoolVar(&s.continueLatest, "continue", false, "continue the latest session for this directory")
	fs.BoolVar(&s.continueLatest, "c", false, "alias for --continue")
	fs.BoolVar(&s.resume, "resume", false, "resume a session for this directory (interactive picker in TUI)")
	fs.BoolVar(&s.resume, "r", false, "alias for --resume")
	fs.StringVar(&s.session, "session", "", "session path or ID to open or create")
	fs.StringVar(&s.sessionID, "session-id", "", "use this session ID (create it when missing)")
	fs.StringVar(&s.fork, "fork", "", "fork a session by path or ID into the current directory")
	fs.StringVar(&s.name, "name", "", "set the session display name")
	fs.StringVar(&s.name, "n", "", "alias for --name")
	fs.BoolVar(&s.noSession, "no-session", false, "do not load or save a session")
}

// validate enforces the SPEC-D section 2.2 flag combination rules and prints
// a diagnostic on stderr when a combination is rejected.
func (s sessionSelection) validate(prog string, streams IO) bool {
	conflicts := func(flagName string, others ...string) bool {
		var set []string
		for _, o := range others {
			if o != "" {
				set = append(set, o)
			}
		}
		if len(set) == 0 {
			return false
		}
		fmt.Fprintf(streams.Stderr, "%s: %s cannot be combined with %s\n", prog, flagName, strings.Join(set, ", "))
		return true
	}
	if s.fork != "" {
		var others []string
		if s.session != "" {
			others = append(others, "--session")
		}
		if s.sessionID != "" {
			others = append(others, "--session-id")
		}
		if s.continueLatest {
			others = append(others, "--continue")
		}
		if s.resume {
			others = append(others, "--resume")
		}
		if s.noSession {
			others = append(others, "--no-session")
		}
		if conflicts("--fork", others...) {
			return false
		}
	}
	if s.sessionID != "" {
		var others []string
		if s.session != "" {
			others = append(others, "--session")
		}
		if s.continueLatest {
			others = append(others, "--continue")
		}
		if s.resume {
			others = append(others, "--resume")
		}
		if conflicts("--session-id", others...) {
			return false
		}
	}
	if s.session != "" {
		var others []string
		if s.continueLatest {
			others = append(others, "--continue")
		}
		if s.resume {
			others = append(others, "--resume")
		}
		if conflicts("--session", others...) {
			return false
		}
	}
	if s.continueLatest && s.resume {
		fmt.Fprintf(streams.Stderr, "%s: --continue cannot be combined with --resume\n", prog)
		return false
	}
	return true
}

// forkSession loads ref (path or ID) and saves a copy with a new ID in the
// current workspace. The fork keeps the source messages and gets a fresh name.
func forkSession(ctx context.Context, store *session.FileStore, ref, workDir, modelRef, name string) (*session.Session, error) {
	src, err := store.Load(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("load session to fork: %w", err)
	}
	forkName := strings.TrimSpace(name)
	if forkName == "" && strings.TrimSpace(src.Header.Name) != "" {
		forkName = strings.TrimSpace(src.Header.Name) + " fork"
	}
	if strings.TrimSpace(modelRef) == "" {
		modelRef = src.Header.Model
	}
	fork := &session.Session{
		Header: session.Header{
			ID:    session.NewID(),
			Cwd:   workDir,
			Model: modelRef,
			Name:  forkName,
		},
		Messages: append([]llm.Message(nil), src.Messages...),
		Custom:   session.CopyCustom(src.Custom),
	}
	if err := store.Save(ctx, fork); err != nil {
		return nil, fmt.Errorf("save forked session: %w", err)
	}
	return fork, nil
}

// resolveSessionSelection loads or prepares the initial session according to
// the CLI flags. It returns (nil, nil) when a fresh default session should be
// started by the caller.
func resolveSessionSelection(ctx context.Context, store *session.FileStore, workDir, modelRef string, s sessionSelection) (*session.Session, error) {
	if s.noSession || store == nil {
		return nil, nil
	}
	if s.fork != "" {
		return forkSession(ctx, store, s.fork, workDir, modelRef, s.name)
	}
	switch {
	case s.resume:
		loaded, err := store.Latest(ctx, workDir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("no session to resume for %s", workDir)
			}
			return nil, fmt.Errorf("load session: %w", err)
		}
		return loaded, nil
	case s.continueLatest:
		loaded, err := store.Latest(ctx, workDir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, nil
			}
			return nil, fmt.Errorf("load session: %w", err)
		}
		return loaded, nil
	case s.session != "" || s.sessionID != "":
		id := s.session
		if id == "" {
			id = s.sessionID
		}
		loaded, err := store.Load(ctx, id)
		if err == nil {
			return loaded, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load session: %w", err)
		}
		if s.sessionID != "" || !strings.ContainsRune(id, os.PathSeparator) {
			return &session.Session{Header: session.Header{ID: id, Cwd: workDir, Model: modelRef}}, nil
		}
		return nil, fmt.Errorf("load session: %w", err)
	}
	return nil, nil
}

// EOF: "session_flags.go"
