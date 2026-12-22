// File: "ext_settings_test.go"

package tui

import "testing"

func TestExtensionSettingsCompletion(t *testing.T) {
	s := registryTestSession(t)
	s.opts.ExtensionChoices = func(prior []string) []string { return []string{[]string{"demo", "flag", "true"}[len(prior)]} }
	prior := []string{}
	for _, want := range []string{"config", "demo", "flag", "true"} {
		items := s.completeCommandArgs("/ext", prior, len(prior), want[:1])
		if len(items) != 1 || items[0].Value != want {
			t.Fatalf("%v: %+v", prior, items)
		}
		prior = append(prior, want)
	}
}

// EOF: "ext_settings_test.go"
