// File: "domain_test.go"

package redact

import (
	"strings"
	"testing"
)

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

// Test_DomainDetectorKeepsPublicDomainsAsOperationalContext verifies that
// public domains/URLs without secrets are not automatic redaction candidates;
// explicit #hide[...] still masks them and restores on Unmask.
func Test_DomainDetectorKeepsPublicDomainsAsOperationalContext(t *testing.T) {
	e := NewDefault()
	cases := []string{
		"domain: sub.example.com",
		"visit example.com today",
		"site https://example.org/path",
		"host example.ru",
		"host example.net",
		"api example.dev",
		"api example.app",
		"cdn example.xyz",
		"site example.io",
		`module "github.com/azorg/we"`,
	}
	for _, input := range cases {
		if got := e.Mask(input); got != input {
			t.Errorf("public domain/URL (%q) must stay operational context: got %q", input, got)
		}
	}
	for _, raw := range []string{"sub.example.com", "https://example.org/path", "github.com/azorg/we"} {
		masked := e.Mask("#hide[" + raw + "]")
		if masked == "#hide["+raw+"]" || strings.Contains(masked, raw) {
			t.Errorf("explicit #hide[%s] was not masked: %q", raw, masked)
		}
		if got := e.Unmask(masked); got != raw {
			t.Errorf("round-trip explicit domain %q = %q", raw, got)
		}
	}
}

// EOF: "domain_test.go"
