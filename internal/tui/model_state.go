// File: "model_state.go"

package tui

import (
	"errors"
	"fmt"
	"strings"
)

// ModelCurrent returns the active model reference.
func (s *session) ModelCurrent() string {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.modelRef
}

// ModelSelect switches the active model after validating it against config.
func (s *session) ModelSelect(ref string) error {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return errors.New("model.select: ref is required")
	}
	resolved, err := s.cfg.Resolve(ref)
	if err != nil {
		return fmt.Errorf("model.select: %w", err)
	}
	s.stateMu.Lock()
	s.modelRef = resolved.Ref
	if s.sess != nil {
		s.sess.Header.Model = resolved.Ref
	}
	s.stateMu.Unlock()
	s.syncThinkingFromModelRef(resolved.Ref)
	s.emitExtension("model_select", map[string]any{
		"model": resolved.Ref, "provider": resolved.Provider, "source": "extension",
	})
	return nil
}

// EOF: "model_state.go"
