// File: "minillm.go"

package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

// minillmOffer is the pending confirmation to download we-minillm model
// weights before activating the runtime we/minillm pseudo-model.
type minillmOffer struct {
	// models is the download catalog shown to the operator.
	models []MinillmModel

	// contextWindow and full are the activation settings passed with /minillm.
	contextWindow int

	// full selects the full prompt profile instead of the compact one.
	full bool

	// activate selects we/minillm after a successful download.
	activate bool
}

// minillmDownloadRun is one asynchronous model download started from the TUI.
type minillmDownloadRun struct {
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan minillmDownloadOutcome
	progress chan string
}

// minillmDownloadOutcome is the result of an asynchronous model download.
type minillmDownloadOutcome struct {
	path string
	err  error
	req  *minillmOffer
}

// minillmUsage is the usage line of /minillm.
const minillmUsage = "/minillm [on|status|off] [-c N|--context N] [--full]"

// parseMinillmArgs parses /minillm flags and the optional action.
func parseMinillmArgs(args []string) (action string, contextWindow int, full bool, errText string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if name, value, hasValue, ok := splitOption(arg); ok {
			switch name {
			case "full":
				if hasValue {
					return "", 0, false, "error: usage: " + minillmUsage
				}
				full = true
			case "c", "context":
				if !hasValue {
					if i+1 >= len(args) {
						return "", 0, false, "error: usage: " + minillmUsage
					}
					i++
					value = args[i]
				}
				n, convErr := strconv.Atoi(strings.TrimSpace(value))
				if convErr != nil || n < 512 || n > 32768 {
					return "", 0, false, "error: context must be an integer in 512..32768"
				}
				contextWindow = n
			default:
				return "", 0, false, "error: usage: " + minillmUsage
			}
			continue
		}
		if action != "" {
			return "", 0, false, "error: usage: " + minillmUsage
		}
		action = arg
	}
	if action == "" {
		action = "on"
	}
	return action, contextWindow, full, ""
}

// handleMinillm implements /minillm [on|status|off] [-c N|--context N]
// [--full] for the runtime we/minillm pseudo-model. The host owns
// probing/starting we-minillm and registering the runtime provider; the TUI
// only selects the canonical we/minillm reference and never persists it as
// last-model. Without --full the compact prompt profile is used; when the
// weights are missing the operator is asked to download them (y/n).
func (s *session) handleMinillm(args []string) string {
	if s.opts.Minillm == nil {
		return "error: minillm is not available in this session"
	}
	action, contextWindow, full, parseErr := parseMinillmArgs(args)
	if parseErr != "" {
		return parseErr
	}
	switch action {
	case "on":
		s.opts.Minillm.SetOptions(contextWindow, full)
		msg, err := s.opts.Minillm.Ensure()
		if err != nil {
			if s.opts.Minillm.NeedsDownload() {
				return s.offerMinillmDownload(contextWindow, full)
			}
			return "error: minillm unavailable: " + err.Error()
		}
		return s.activateMinillm(msg)
	case "status":
		return s.opts.Minillm.Status()
	case "off":
		ref := strings.TrimSpace(s.opts.Minillm.Off())
		if ref == "" {
			return "error: no configured default model to switch to (use /model <ref>)"
		}
		provider := ""
		if p, _, _, err := config.ParseModelRef(ref); err == nil {
			provider = p
		}
		s.modelRef = ref
		s.syncThinkingFromModelRef(ref)
		s.emitExtension("model_select", map[string]any{"model": ref, "provider": provider})
		return "model: " + ref
	}
	return "error: usage: " + minillmUsage
}

// activateMinillm registers the runtime provider in the session config and
// switches the active session model to we/minillm.
func (s *session) activateMinillm(msg string) string {
	s.opts.Minillm.Register(&s.cfg)
	s.modelRef = "we/minillm"
	s.setupIncomplete = false
	s.syncThinkingFromModelRef(s.modelRef)
	s.emitExtension("model_select", map[string]any{"model": s.modelRef, "provider": "we"})
	return "model: we/minillm (" + msg + ")"
}

// completeMinillmActivation applies the pending activation settings after a
// model download and selects we/minillm.
func (s *session) completeMinillmActivation(req *minillmOffer) string {
	s.opts.Minillm.SetOptions(req.contextWindow, req.full)
	msg, err := s.opts.Minillm.Ensure()
	if err != nil {
		return "error: minillm unavailable: " + err.Error()
	}
	return s.activateMinillm(msg)
}

// offerMinillmDownload stores the pending download prompt and returns the
// confirmation text asking y/n or a model number.
func (s *session) offerMinillmDownload(contextWindow int, full bool) string {
	if s.opts.Minillm == nil {
		return "error: minillm is not available in this session"
	}
	models := s.opts.Minillm.Models()
	if len(models) == 0 {
		models = []MinillmModel{{Default: true}}
	}
	s.minillmOffer = &minillmOffer{
		models:        models,
		contextWindow: contextWindow,
		full:          full,
		activate:      true,
	}
	return s.minillmDownloadPrompt()
}

// minillmDownloadPrompt renders the y/n model download question.
func (s *session) minillmDownloadPrompt() string {
	req := s.minillmOffer
	if req == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("confirm: we/minillm model weights are not downloaded yet. Type y to download the default model")
	if len(req.models) > 1 {
		b.WriteString(" or a number for another model")
	}
	b.WriteString(", or n to skip:")
	for i, m := range req.models {
		label := m.ID
		if label == "" {
			label = "default"
		}
		b.WriteString(fmt.Sprintf("\n  %d) %s", i+1, label))
		if m.Size > 0 {
			b.WriteString(" (" + humanBytes(m.Size) + ")")
		}
		if m.Filename != "" {
			b.WriteString(" " + m.Filename)
		}
		if m.Default {
			b.WriteString(" [default]")
		}
	}
	return b.String()
}

// humanBytes formats a byte count as MiB or GiB.
func humanBytes(n int64) string {
	const mib = 1 << 20
	const gib = 1 << 30
	if n >= gib {
		return fmt.Sprintf("%.1f GiB", float64(n)/gib)
	}
	return fmt.Sprintf("%.0f MiB", float64(n)/mib)
}

// answerMinillmDownload resolves the pending model download question from a
// typed line: y downloads the default model, a number selects a catalog
// model, n skips.
func (s *session) answerMinillmDownload(line string) string {
	req := s.minillmOffer
	if req == nil {
		return ""
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	if ans == "n" || ans == "no" {
		s.minillmOffer = nil
		return "minillm: download skipped (run `we-minillm download` later)"
	}
	idx := -1
	switch {
	case ans == "y" || ans == "yes":
		for i, m := range req.models {
			if m.Default {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = 0
		}
	default:
		n, err := strconv.Atoi(ans)
		if err != nil || n < 1 || n > len(req.models) {
			return "Please answer y (download the default model), a model number, or n (skip).\n" + s.minillmDownloadPrompt()
		}
		idx = n - 1
	}
	model := req.models[idx]
	s.minillmOffer = nil
	if s.execDone == nil {
		// Line mode and tests: download synchronously and report the result.
		path, err := s.opts.Minillm.Download(context.Background(), model.ID, nil)
		if err != nil {
			return "error: minillm download: " + err.Error()
		}
		msg := "downloaded model: " + path
		if req.activate {
			msg += "\n" + s.completeMinillmActivation(req)
		}
		return msg
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &minillmDownloadRun{
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan minillmDownloadOutcome, 1),
		progress: make(chan string, 8),
	}
	s.minillmRun = run
	s.minillmProgress = ""
	label := model.ID
	if label == "" {
		label = "default"
	}
	modelID := model.ID
	go func() {
		defer core.GuardPanic()
		path, err := s.opts.Minillm.Download(ctx, modelID, func(line string) {
			select {
			case run.progress <- line:
			default:
			}
		})
		run.done <- minillmDownloadOutcome{path: path, err: err, req: req}
	}()
	return "downloading we/minillm model " + label + " (Ctrl+C cancels)"
}

// minillmProgressChan returns the progress channel of an active download.
func (s *session) minillmProgressChan() <-chan string {
	if s.minillmRun != nil {
		return s.minillmRun.progress
	}
	return nil
}

// minillmDone returns the completion channel of an active download.
func (s *session) minillmDone() <-chan minillmDownloadOutcome {
	if s.minillmRun != nil {
		return s.minillmRun.done
	}
	return nil
}

// finishMinillmDownload applies the result of an asynchronous download.
func (s *session) finishMinillmDownload(out minillmDownloadOutcome) {
	run := s.minillmRun
	s.minillmRun = nil
	s.minillmProgress = ""
	if run != nil {
		defer run.cancel()
	}
	if out.err != nil {
		if run != nil && run.ctx.Err() != nil {
			s.sayService("minillm: download cancelled")
			return
		}
		s.sayService("error: minillm download: " + out.err.Error())
		return
	}
	s.sayService("downloaded model: " + out.path)
	if out.req != nil && out.req.activate {
		s.sayService(s.completeMinillmActivation(out.req))
	}
}

// EOF: "minillm.go"
