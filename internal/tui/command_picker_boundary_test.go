// File: "command_picker_boundary_test.go"

package tui

import (
	"slices"
	"testing"

	"github.com/azorg/we/pkg/menu"
)

func TestCommandPickerValueValidation(t *testing.T) {
	choices := []menu.Choice{{Value: "read"}, {Value: "read-all"}, {Value: "write"}}
	for _, tc := range []struct {
		input, wantError string
		free             bool
	}{
		{input: " \t ", wantError: "a value is required (TAB cycles, Esc cancels)"},
		{input: " READ "},
		{input: "ReAd-a"},
		{input: "rea", wantError: `"rea" is ambiguous (read, read-all)`},
		{input: "grep", wantError: `unknown value "grep" (allowed: read, read-all, write)`},
		{input: "grep", free: true},
		{input: "two words", free: true, wantError: `invalid value "two words" (no spaces)`},
	} {
		p := &pickerSource{choices: slices.Clone(choices), free: tc.free}
		if got := boundaryErrorText(p.Set("pick:value", tc.input)); got != tc.wantError {
			t.Errorf("Set(%q), free = %t: error %q, want %q", tc.input, tc.free, got, tc.wantError)
		}
		if got, err := p.Get("pick:value"); got != "" || err != nil {
			t.Errorf("validation stored a value for %q: %q, %v", tc.input, got, err)
		}
		if got, err := p.Choices("pick:value"); !slices.Equal(got, choices) || err != nil {
			t.Errorf("choices after %q = %+v, %v", tc.input, got, err)
		}
	}
	p := &pickerSource{choices: slices.Clone(choices)}
	if got := boundaryErrorText(p.Unset("pick:value")); got != "interactive pickers cannot unset a value" {
		t.Errorf("Unset error = %q", got)
	}
	if got, err := p.Choices("pick:value"); !slices.Equal(got, choices) || err != nil {
		t.Errorf("choices after Unset = %+v, %v", got, err)
	}
}

// EOF: "command_picker_boundary_test.go"
