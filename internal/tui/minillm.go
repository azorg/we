// File: "minillm.go"

package tui

import (
	"strings"

	"github.com/azorg/we/internal/config"
)

// handleMinillm implements /minillm [on|status|off] for the runtime
// we/minillm pseudo-model. The host owns probing/starting we-minillm and
// registering the runtime provider; the TUI only selects the canonical
// we/minillm reference and never persists it as last-model.
func (s *session) handleMinillm(args []string) string {
	if s.opts.Minillm == nil {
		return "error: minillm is not available in this session"
	}
	if len(args) == 0 || args[0] == "on" {
		if len(args) > 1 {
			return "error: usage: /minillm [on|status|off]"
		}
		msg, err := s.opts.Minillm.Ensure()
		if err != nil {
			return "error: minillm unavailable: " + err.Error()
		}
		s.opts.Minillm.Register(&s.cfg)
		s.modelRef = "we/minillm"
		s.syncThinkingFromModelRef(s.modelRef)
		s.emitExtension("model_select", map[string]any{"model": s.modelRef, "provider": "we"})
		return "model: we/minillm (" + msg + ")"
	}
	if len(args) > 1 {
		return "error: usage: /minillm [on|status|off]"
	}
	switch args[0] {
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
	return "error: usage: /minillm [on|status|off]"
}

// EOF: "minillm.go"
