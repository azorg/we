// File: "priv_guard.go"

package tui

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/azorg/we/internal/tools"
)

func (s *session) handlePrivGuard(command string, args []string) string {
	if len(args) != 0 {
		return s.tr("priv_guard.usage", command)
	}
	if command == "/priv-guard" {
		if s.privGuard.Off() {
			return s.tr("priv_guard.off")
		}
		return s.tr("priv_guard.on")
	}
	if s.privGuard == nil {
		s.privGuard = &tools.PrivGuard{}
	}
	off := command == "/priv-guard-off"
	s.privGuard.SetOff(off)
	if off {
		return s.tr("priv_guard.warning")
	}
	return s.tr("priv_guard.on")
}

func (s *session) executeUserBash(ctx context.Context, limits tools.Limits, command string, raw json.RawMessage) (tools.Result, error) {
	if managed := s.opts.ManagedPolicy; managed != nil {
		if ok, code := managed.Check("bash", command); !ok {
			return tools.Result{}, fmt.Errorf("permission denied: managed policy (%s) for bash", code)
		}
		if err := managed.RunHook(ctx, "bash", command, raw, s.opts.WorkDir, string(s.mode)); err != nil {
			return tools.Result{}, fmt.Errorf("permission denied: %w", err)
		}
	}
	ctx = tools.WithPrivGuard(tools.WithLimits(ctx, limits), s.privGuard)
	return tools.NewBuiltins().ExecuteWithPolicy(ctx, s.opts.WorkDir, "bash", raw, tools.StrictPolicy())
}

// EOF: "priv_guard.go"
