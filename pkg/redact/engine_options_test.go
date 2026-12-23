// File: "engine_options_test.go"

package redact

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/azorg/we/pkg/redact/detect"
)

func Test_EngineOptionsPreserveVault(t *testing.T) {
	e := New(Options{Enabled: true, Style: PlaceholderStyle, Entities: []string{"email"}})
	const email = "person@example.org"
	token := e.MaskValue(email, "email")
	if token == email || token == "" {
		t.Fatalf("MaskValue did not substitute %q: %q", email, token)
	}

	const input = "contact person@example.org and sample-label"
	if got := e.Mask(input); got != "contact "+token+" and sample-label" {
		t.Fatalf("Mask before setting options = %q", got)
	}
	e.SetOptions(Options{
		Enabled:        true,
		Style:          PlaceholderStyle,
		SurrogateGuard: " REJECT ",
		Policy:         " MASK ",
		Allowlist:      []string{"", email},
		Entities:       []string{"", "email"},
		Tags:           map[string]string{"": "IGNORED", "sample-label": ""},
	})
	if got := e.SurrogateGuard(); got != SurrogateGuardReject {
		t.Errorf("SurrogateGuard = %q, want %q", got, SurrogateGuardReject)
	}
	if got := e.Policy(); got != PolicyMask {
		t.Errorf("Policy = %q, want %q", got, PolicyMask)
	}
	if got := e.Unmask(token); got != email {
		t.Errorf("Unmask after setting options = %q, want %q", got, email)
	}
	masked := e.Mask(input)
	entities := e.Entities()
	if len(entities) != 2 || entities[0].Type != "CUSTOM" || entities[1] != (Entity{Type: "EMAIL", Token: token}) {
		t.Fatalf("Entities = %+v, want the CUSTOM tag and original EMAIL token", entities)
	}
	if want := "contact " + email + " and " + entities[0].Token; masked != want {
		t.Errorf("Mask after setting options = %q, want %q", masked, want)
	}
	if got := e.Unmask(masked); got != input {
		t.Errorf("Unmask(%q) = %q, want %q", masked, got, input)
	}

	e.SetEnabled(false)
	if e.Enabled() || e.Mask(input) != input || len(e.ScanCandidates(email)) != 0 {
		t.Fatal("disabled engine still reports enabled or processes input")
	}
	e.SetEnabled(true)
	if !e.Enabled() || e.Mask(input) != masked {
		t.Fatal("re-enabled engine did not restore the same masking behavior")
	}
}

func Test_EngineSessionPolicyOverridesBase(t *testing.T) {
	e := NewDefault()
	for _, tc := range []struct {
		name, base, session                  string
		wantBase, wantSession, wantEffective Policy
	}{
		{"base only", " MASK ", "", PolicyMask, "", PolicyMask},
		{"session override", "mask", " SEND ", PolicyMask, PolicySend, PolicySend},
		{"base change under override", "unknown", "send", PolicyAsk, PolicySend, PolicySend},
		{"clear override", "mask", " ", PolicyMask, "", PolicyMask},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.SetPolicy(Policy(tc.base))
			e.SetSessionPolicy(Policy(tc.session))
			if base, session, effective := e.Policy(), e.SessionPolicy(), e.EffectivePolicy(); base != tc.wantBase || session != tc.wantSession || effective != tc.wantEffective {
				t.Errorf("base, session, effective = %q, %q, %q; want %q, %q, %q", base, session, effective, tc.wantBase, tc.wantSession, tc.wantEffective)
			}
		})
	}
}

func Test_EngineLoadLibraryFileReplacesTemplate(t *testing.T) {
	e := New(Options{Enabled: true, DisableEmbedded: true})
	dir := t.TempDir()
	path := filepath.Join(dir, "library.json")
	const input = "alpha beta"
	if got := e.ScanCandidates(input); len(got) != 0 {
		t.Fatalf("candidates before loading = %+v, want none", got)
	}
	for _, tc := range []struct {
		pattern string
		err     string
		want    Candidate
	}{
		{"alpha", "", Candidate{Kind: "SAMPLE", Value: "alpha", Start: 0, End: 5}},
		{"beta", "", Candidate{Kind: "SAMPLE", Value: "beta", Start: 6, End: 10}},
		{"[", "detect: template sample has an invalid pattern", Candidate{Kind: "SAMPLE", Value: "beta", Start: 6, End: 10}},
	} {
		data := `{"version":1,"templates":[{"id":"sample","kind":"SAMPLE","pattern":"` + tc.pattern + `"}]}`
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		err := e.LoadLibraryFile(path)
		if tc.err == "" && err != nil || tc.err != "" && (err == nil || err.Error() != tc.err) {
			t.Fatalf("LoadLibraryFile with pattern %q = %v, want error %q", tc.pattern, err, tc.err)
		}
		if got := e.ScanCandidates(input); !reflect.DeepEqual(got, []Candidate{tc.want}) {
			t.Fatalf("candidates after loading %q = %+v, want %+v", tc.pattern, got, tc.want)
		}
	}
	if err := e.LoadLibraryFile(filepath.Join(dir, "missing.json")); err == nil || err.Error() != "detect: cannot stat library file" {
		t.Errorf("LoadLibraryFile for absent file = %v", err)
	}
	if got := e.ScanCandidates("person@example.org"); len(got) != 0 {
		t.Errorf("loading extra templates unexpectedly enabled embedded detection: %+v", got)
	}
}

func Test_EngineLoadLibraryAddsDictionary(t *testing.T) {
	e := New(Options{Enabled: true, DisableEmbedded: true})
	extra := detect.Library{
		Dictionaries: map[string][]string{"labels": {"violet"}},
		Templates:    []detect.Template{{ID: "label", Kind: "SAMPLE", Dictionary: "labels"}},
	}
	if err := e.LoadLibrary(extra); err != nil {
		t.Fatal(err)
	}
	want := []Candidate{{Kind: "SAMPLE", Value: "violet", Start: 8, End: 14}}
	if got := e.ScanCandidates("violets violet"); !reflect.DeepEqual(got, want) {
		t.Errorf("dictionary candidates = %+v, want %+v", got, want)
	}
}

// EOF: "engine_options_test.go"
