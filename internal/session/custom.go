// File: "custom.go"

package session

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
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

// CustomRunOutcome is the session custom entry type for the last typed agent
// run outcome (ADR-0033; payload: core.Outcome without secrets).
const CustomRunOutcome = "run-outcome"

// SetRunOutcome records the latest typed run outcome in the session.
func (s *Session) SetRunOutcome(outcome any) error {
	return s.SetCustom(CustomRunOutcome, outcome)
}

// RunOutcome returns the raw JSON payload of the latest run outcome.
func (s *Session) RunOutcome() (json.RawMessage, bool) {
	return s.CustomData(CustomRunOutcome)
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

// SetLabel sets or clears a tree label for a 1-based message index.
func (s *Session) SetLabel(index int, label string) error {
	if index <= 0 {
		return errors.New("session: label index must be positive")
	}
	return s.SetCustom(CustomLabel, Label{Index: index, Label: strings.TrimSpace(label), Time: time.Now().UTC().Format(time.RFC3339)})
}

// Labels returns the effective tree labels by 1-based message index.
func (s *Session) Labels() map[int]Label {
	out := map[int]Label{}
	if s == nil {
		return out
	}
	for _, e := range s.Custom {
		if e.CustomType != CustomLabel || len(e.Data) == 0 {
			continue
		}
		var l Label
		if err := json.Unmarshal(e.Data, &l); err != nil || l.Index <= 0 {
			continue
		}
		if strings.TrimSpace(l.Label) == "" {
			delete(out, l.Index)
			continue
		}
		out[l.Index] = l
	}
	return out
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
