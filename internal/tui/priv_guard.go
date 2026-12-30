// File: "priv_guard.go"

package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/tools"
)

func (s *session) handlePrivGuard(args []string) string {
	action := "status"
	if len(args) > 1 {
		action = "usage"
	} else if len(args) == 1 {
		action = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch action {
	case "", "status":
		if s.privGuard != nil && s.privGuard.Off() {
			return s.tr("priv_guard.off")
		}
		return s.tr("priv_guard.on")
	case "on":
		if s.privGuard == nil {
			s.privGuard = &tools.PrivGuard{}
		}
		s.privGuard.SetOff(false)
		return s.tr("priv_guard.on")
	case "off":
		if s.privGuard == nil {
			s.privGuard = &tools.PrivGuard{}
		}
		s.privGuard.SetOff(true)
		return s.tr("priv_guard.warning")
	default:
		return s.tr("priv_guard.usage", "/priv-guard [on|off|status]")
	}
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
