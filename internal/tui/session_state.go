// File: "session_state.go"

package tui

import (
	"context"
	"encoding/json"
	"errors"

	sessionpkg "github.com/azorg/we/internal/session"
)

func (s *session) stateSessionLocked() (*sessionpkg.Session, error) {
	if s == nil {
		return nil, errors.New("session state unavailable")
	}
	sess := s.ensureSession()
	sess.Messages = s.history
	return sess, nil
}

func (s *session) saveStateLocked() error {
	if s.store == nil || s.sess == nil {
		return nil
	}
	s.applyPendingSessionID()
	return s.store.Save(context.Background(), s.sess)
}

// StateGet returns one branch-aware extension state value.
func (s *session) StateGet(extName, key string) (any, bool, error) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	sess, err := s.stateSessionLocked()
	if err != nil {
		return nil, false, err
	}
	raw, ok := sess.CustomState(sessionpkg.ExtensionStateType(extName, key))
	if !ok {
		return nil, false, nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, false, err
	}
	return value, true, nil
}

// StateSet stores one branch-aware extension state value.
func (s *session) StateSet(extName, key string, value any) error {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	sess, err := s.stateSessionLocked()
	if err != nil {
		return err
	}
	if err := sess.SetCustomState(sessionpkg.ExtensionStateType(extName, key), value); err != nil {
		return err
	}
	return s.saveStateLocked()
}

// StateDelete removes one branch-aware extension state value.
func (s *session) StateDelete(extName, key string) (bool, error) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	sess, err := s.stateSessionLocked()
	if err != nil {
		return false, err
	}
	deleted, err := sess.DeleteCustomState(sessionpkg.ExtensionStateType(extName, key))
	if err != nil || !deleted {
		return deleted, err
	}
	return deleted, s.saveStateLocked()
}

// StateList returns sorted extension state keys.
func (s *session) StateList(extName string) ([]string, error) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	sess, err := s.stateSessionLocked()
	if err != nil {
		return nil, err
	}
	return sess.CustomStateKeys(sessionpkg.ExtensionStateExtPrefix(extName)), nil
}

// EOF: "session_state.go"
