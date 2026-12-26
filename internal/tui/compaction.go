// File: "compaction.go"

package tui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/compaction"
)

type compactRun struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan compactOutcome
}

type compactOutcome struct {
	result compaction.Result
	status string
}

type compactRequest struct {
	history   []llm.Message
	options   compaction.Options
	preview   compaction.Result
	model     string
	summarize func(context.Context, string, string) (string, error)
}

func (s *session) handleCompact(args []string) string {
	return s.runCompact(context.Background(), args)
}

func (s *session) runCompact(ctx context.Context, args []string) string {
	if s.busy || s.compacting != nil {
		return "compact: wait for the current request to finish"
	}
	instructions := strings.Join(args, " ")
	s.emitExtension("session_before_compact", map[string]any{
		"messages": len(s.history), "instructions": instructions,
	})
	keepTokens := s.cfg.Compaction.KeepRecentTokens
	if keepTokens <= 0 && len(s.history) <= compaction.DefaultKeepRecent {
		return s.compactStatus(fmt.Sprintf("compact: nothing to compact (messages: %d, keep: %d)", len(s.history), compaction.DefaultKeepRecent))
	}
	req := compactRequest{
		history: s.history, model: s.effectiveModelRef(), summarize: s.opts.Summarizer,
		options: compaction.Options{KeepRecentTokens: keepTokens, Instructions: instructions},
	}
	// Request appenders may call into live extension session/model state.
	// Keep them on the TUI loop; only independent preparation and the
	// provider request may run in the worker.
	if len(s.opts.RequestAppenders) != 0 {
		preview, extra, err := s.opts.RequestAppenders.Compact(ctx, req.history, req.options, "manual", s.contextWindowLimit())
		if err != nil {
			return s.compactStatus("compact: " + err.Error())
		}
		if preview.Removed == 0 {
			return s.compactStatus("compact: nothing to compact")
		}
		req.preview = preview
		req.options.Instructions = extra
	}
	if s.execDone == nil {
		return s.applyCompaction(ctx, req.prepare(ctx))
	}
	ctx, cancel := context.WithCancel(ctx)
	run := &compactRun{ctx: ctx, cancel: cancel, done: make(chan compactOutcome, 1)}
	s.compacting = run
	go func() {
		defer core.GuardPanic()
		// Preparation reads the history but never mutates it. Only the TUI
		// loop can archive and publish a result, after checking cancellation.
		run.done <- req.prepare(ctx)
	}()
	return ""
}

func (req compactRequest) prepare(ctx context.Context) compactOutcome {
	if ctx.Err() != nil {
		return compactOutcome{}
	}
	res := req.preview
	if res.Removed == 0 {
		res = compaction.Compact(req.history, req.options)
	}
	if res.Removed == 0 {
		return compactOutcome{status: "compact: nothing to compact"}
	}
	if req.summarize != nil && ctx.Err() == nil {
		prompt := compaction.SummaryPrompt(res.RemovedMessages, req.options.Instructions)
		summary, err := req.summarize(ctx, req.model, prompt)
		if err != nil {
			return compactOutcome{status: "compact: summarize: " + err.Error()}
		}
		req.options.Summary = strings.TrimSpace(summary)
		if req.options.Summary == "" {
			return compactOutcome{status: "compact: summarize: empty summary"}
		}
		if ctx.Err() == nil {
			res = compaction.Compact(req.history, req.options)
		}
	}
	return compactOutcome{result: res}
}

func (s *session) compactDone() <-chan compactOutcome {
	if s.compacting != nil {
		return s.compacting.done
	}
	return nil
}

func (s *session) finishCompaction(out compactOutcome) {
	run := s.compacting
	s.compacting = nil
	defer run.cancel()
	s.sayService(s.applyCompaction(run.ctx, out))
}

func (s *session) applyCompaction(ctx context.Context, out compactOutcome) string {
	if ctx.Err() != nil {
		return s.compactionCancelled()
	}
	if out.status != "" {
		return s.compactStatus(out.status)
	}
	res := out.result
	archive := "(no session archive configured)"
	if s.store != nil {
		path, err := s.archiveCompaction(ctx, res.Messages)
		if err != nil {
			return s.compactStatus("compact: " + err.Error())
		}
		archive = "archived=" + path
	}
	s.lastContext = 0
	s.history = res.Messages
	s.resetScrollFollow()
	if s.store != nil {
		s.emitExtension("session_info_changed", map[string]any{
			"session_id": s.sess.Header.ID, "name": s.sess.Header.Name,
			"cwd": s.sess.Header.Cwd, "model": s.sess.Header.Model,
		})
	}
	return s.compactStatus(fmt.Sprintf("compacted: removed=%d kept=%d %s", res.Removed, res.Kept, archive))
}

func (s *session) archiveCompaction(ctx context.Context, messages []llm.Message) (string, error) {
	cur := s.ensureSession()
	cur.Header.Cwd = s.opts.WorkDir
	cur.Header.Model = s.modelRef
	cur.Messages = s.history
	s.applyPendingSessionID()
	if err := s.store.Save(ctx, cur); err != nil {
		return "", fmt.Errorf("save session: %w", err)
	}
	f, err := os.CreateTemp(s.store.Dir, cur.Header.ID+".archive-*.jsonl")
	if err != nil {
		return "", fmt.Errorf("archive: %w", err)
	}
	err = s.store.Export(ctx, cur.Header.ID, f)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(f.Name())
		if err == nil {
			err = closeErr
		}
		return "", fmt.Errorf("archive: %w", err)
	}
	updated := *cur
	updated.Messages = messages
	if err := s.store.Save(ctx, &updated); err != nil {
		return "", fmt.Errorf("save compacted session: %w", err)
	}
	*cur = updated
	return f.Name(), nil
}

func (s *session) compactionCancelled() string {
	s.emitExtension("session_compact_failed", map[string]any{"error": "compact: cancelled"})
	return s.tr("compact.cancelled")
}

func (s *session) compactStatus(status string) string {
	if strings.HasPrefix(status, "compacted:") {
		s.emitExtension("session_compact", map[string]any{"output": status, "messages": len(s.history)})
	} else {
		s.emitExtension("session_compact_failed", map[string]any{"error": status})
	}
	return status
}

// EOF: "compaction.go"
