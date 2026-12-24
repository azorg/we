// File: "request_append.go"

package core

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/compaction"
	"github.com/azorg/we/pkg/redact"
)

// RequestAppender contributes text only. The host owns roles and attribution.
type RequestAppender struct {
	Name   string
	Append func(context.Context, string, map[string]any) (string, error)
}

// RequestAppenders runs in extension load order, independently of event observers.
type RequestAppenders []RequestAppender

func (hooks RequestAppenders) collect(ctx context.Context, stage string, data map[string]any) (text string, err error) {
	defer func() {
		if recover() != nil {
			text = ""
			err = errors.New("request extension failed")
		}
	}()
	var b strings.Builder
	for _, hook := range hooks {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		value, err := hook.Append(ctx, stage, maps.Clone(data))
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
			return "", fmt.Errorf("extension %s: invalid %s addition", hook.Name, stage)
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		label := "\n\n[Extension: " + hook.Name + "]\n"
		if len(value)+len(label) > maxContextBytes-b.Len() {
			return "", fmt.Errorf("extension additions exceed %d bytes", maxContextBytes)
		}
		b.WriteString(label)
		b.WriteString(value)
	}
	return b.String(), nil
}

func (a *Agent) extendPrompt(ctx context.Context, prompt string, count int) (string, error) {
	if len(a.opts.RequestAppenders) == 0 {
		return prompt, nil
	}
	mask := a.re
	if !mask.Enabled() {
		mask = redact.NewDefault()
	}
	extra, err := a.opts.RequestAppenders.collect(ctx, "input", map[string]any{"prompt": mask.Mask(prompt), "attachments": count})
	if err != nil {
		return "", err
	}
	return prompt + extra, nil
}

// Compact applies extra instructions only when there is a summary to build.
func (hooks RequestAppenders) Compact(ctx context.Context, history []llm.Message, opts compaction.Options, reason string, window int) (compaction.Result, string, error) {
	res := compaction.Compact(history, opts)
	if res.Removed == 0 || len(hooks) == 0 {
		return res, opts.Instructions, nil
	}
	extra, err := hooks.collect(ctx, "session_before_compact", map[string]any{"messages": len(history), "reason": reason})
	if err != nil {
		return compaction.Result{}, "", err
	}
	if extra != "" {
		opts.Instructions += extra
		res = compaction.Compact(history, opts)
		if window > 0 && (estimateContextTokens(res.Messages) > window || (reason == "manual" && approxTokenCount(compaction.SummaryPrompt(res.RemovedMessages, opts.Instructions)) > window)) {
			return compaction.Result{}, "", errors.New("compaction addition exceeds context window")
		}
	}
	return res, opts.Instructions, nil
}

func (a *Agent) extendRequest(ctx context.Context, req *llm.Request, step int) (string, error) {
	if len(a.opts.RequestAppenders) == 0 {
		return "", nil
	}
	extra, err := a.opts.RequestAppenders.collect(ctx, "context", map[string]any{"step": step, "messages": len(req.Messages)})
	if err != nil {
		return "", err
	}
	return extra, a.applyContext(req, extra)
}

// applyContext also rebuilds the transient user message after overflow recovery.
func (a *Agent) applyContext(req *llm.Request, extra string) error {
	if extra != "" {
		req.Messages = append(req.Messages, llm.Message{Role: "user", Content: strings.TrimSpace(extra)})
	}
	reserve := max(0, a.opts.CompactionReserveTokens)
	if reserve >= a.opts.ContextWindow {
		reserve = 0
	}
	if (extra != "" || a.inputAdded) && a.opts.ContextWindow > 0 && estimateContextTokens(req.Messages) > a.opts.ContextWindow-reserve {
		return errors.New("request additions exceed context budget")
	}
	return nil
}

// EOF: "request_append.go"
