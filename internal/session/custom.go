// File: "custom.go"

package session

import (
	"encoding/json"
	"errors"
	"strings"
)

// SetCustom appends a custom session state record with the given type and
// JSON-marshaled payload.
func (s *Session) SetCustom(customType string, data any) error {
	if s == nil {
		return errors.New("session: nil session")
	}
	customType = strings.TrimSpace(customType)
	if customType == "" {
		return errors.New("session: empty custom type")
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	s.Custom = append(s.Custom, CustomEntry{
		Type:       "custom",
		CustomType: customType,
		Data:       raw,
	})
	return nil
}

// CustomData returns the latest payload for customType.
func (s *Session) CustomData(customType string) (json.RawMessage, bool) {
	if s == nil {
		return nil, false
	}
	customType = strings.TrimSpace(customType)
	for i := len(s.Custom) - 1; i >= 0; i-- {
		if s.Custom[i].CustomType == customType && len(s.Custom[i].Data) > 0 {
			return append(json.RawMessage(nil), s.Custom[i].Data...), true
		}
	}
	return nil, false
}

// WebToolsEnabled reports whether the session has web tools enabled.
func (s *Session) WebToolsEnabled() bool {
	raw, ok := s.CustomData(CustomWebToolsState)
	if !ok {
		return false
	}
	var state WebToolsState
	if err := json.Unmarshal(raw, &state); err != nil {
		return false
	}
	return state.Enabled
}

// SetWebToolsEnabled records the session-scoped web tools state.
func (s *Session) SetWebToolsEnabled(enabled bool) error {
	return s.SetCustom(CustomWebToolsState, WebToolsState{Enabled: enabled})
}

// CopyCustom returns a deep copy of custom entries.
func CopyCustom(entries []CustomEntry) []CustomEntry {
	if len(entries) == 0 {
		return nil
	}
	out := make([]CustomEntry, len(entries))
	for i, e := range entries {
		out[i] = e
		if len(e.Data) > 0 {
			out[i].Data = append(json.RawMessage(nil), e.Data...)
		}
	}
	return out
}

// EOF: "custom.go"
