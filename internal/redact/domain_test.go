// File: "domain_test.go"

package redact

import "testing"

// Test_DomainDetectorSkipsCodeIdentifiers verifies that lowercase dotted code
// identifiers and method calls are not mistaken for domain names. Masking
// them corrupts model-visible tool history and makes the agent loop.
func Test_DomainDetectorSkipsCodeIdentifiers(t *testing.T) {
	e := NewDefault()
	cases := []string{
		"current.append(ch)",
		"result.append(x)",
		"self.foo.bar()",
		"os.path.join(a, b)",
		"s.theme = theme",
		"s.menu = false",
		"s.trustHelpKeyCode()",
		"s.store = nil",
		"s.searchOpen = false",
		"r.runProtected(ctx)",
		"h.mu.Lock()",
		"c.mu.Lock()",
		"p.group*2",
		"app.model.select",
		"app.scroll.top",
		"redaction.style",
		"limits.read-max-bytes",
		"fs.read: %v",
		"tui.select.up",
		"tui.input.tab",
		"manual.en",
		"t.Run(tc.name, func(t *testing.T) {})",
		`t.Errorf("%s.%s empty", name, pair.name)`,
		"return res.data, res.err",
		`Type: "tool_use", ID: bs.id, Name: bs.name, Input: json.RawMessage(args),`,
		"signer.pub",
		"proc.pid",
		"ui.select: %v",
	}
	for _, input := range cases {
		if got := e.Mask(input); got != input {
			t.Errorf("code identifier was masked: %q -> %q", input, got)
		}
	}
}

// Test_DomainDetectorStillMasksRealDomains keeps real domains protected after
// narrowing the detector for code identifiers.
func Test_DomainDetectorStillMasksRealDomains(t *testing.T) {
	e := NewDefault()
	cases := []struct {
		input string
		raw   string
	}{
		{"domain: sub.example.com", "sub.example.com"},
		{"visit example.com today", "example.com"},
		{"site https://example.org/path", "https://example.org/path"},
		{"mail alice@example.com", "alice@example.com"},
		{"host example.ru", "example.ru"},
		{"host example.net", "example.net"},
		{"api example.dev", "example.dev"},
		{"api example.app", "example.app"},
		{"cdn example.xyz", "example.xyz"},
		{"site example.io", "example.io"},
		{`module "github.com/azorg/we"`, "github.com"},
	}
	for _, tc := range cases {
		masked := e.Mask(tc.input)
		if masked == tc.input || containsRaw(masked, tc.raw) {
			t.Errorf("real domain was not masked: %q -> %q", tc.input, masked)
		}
		if got := e.Unmask(masked); got != tc.input {
			t.Errorf("round-trip failed for %q: %q", tc.input, got)
		}
	}
}

func containsRaw(s, raw string) bool {
	for i := 0; i+len(raw) <= len(s); i++ {
		if s[i:i+len(raw)] == raw {
			return true
		}
	}
	return false
}

// EOF: "domain_test.go"
