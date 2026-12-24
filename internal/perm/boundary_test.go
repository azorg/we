// File: "boundary_test.go"

package perm

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseEffectBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		want        Effect
		wantError   string
	}{
		{name: "allow", input: " ALLOW\t", want: Allow},
		{name: "ask", input: "Ask", want: Ask},
		{name: "deny", input: "deny", want: Deny},
		{name: "blank", input: " ", wantError: `perm: invalid effect " " (allow|ask|deny)`},
		{name: "unknown", input: "permit", wantError: `perm: invalid effect "permit" (allow|ask|deny)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseEffect(tc.input)
			if got != tc.want || (tc.wantError == "" && err != nil) || (tc.wantError != "" && (err == nil || err.Error() != tc.wantError)) {
				t.Errorf("ParseEffect(%q) = (%q, %v), want (%q, %q)", tc.input, got, err, tc.want, tc.wantError)
			}
		})
	}
}

func TestDefaultStorePathAndServiceWorkspace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("WE_AGENT_DIR", " \t")
	if got, want := DefaultDir(), filepath.Join(home, ".we"); got != want {
		t.Errorf("DefaultDir with blank override = %q, want %q", got, want)
	}
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", " "+dir+" ")
	if got := DefaultDir(); got != dir {
		t.Errorf("DefaultDir with override = %q, want %q", got, dir)
	}
	if got, want := StorePath(" \t"), filepath.Join(dir, "permissions.yaml"); got != want {
		t.Errorf("StorePath with blank directory = %q, want %q", got, want)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	wantWorkspace, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(" \t", " \t")
	if err != nil || svc == nil || svc.Dir != dir || svc.Workspace != wantWorkspace {
		t.Fatalf("NewService with blank arguments = (%+v, %v), want directory %q and workspace %q", svc, err, dir, wantWorkspace)
	}
	entries, err := svc.List()
	if entries != nil || err != nil {
		t.Errorf("List for missing store = (%+v, %v), want (nil, nil)", entries, err)
	}
}

func TestCorruptStoreFailsClosedWithoutChangingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	const invalid = `{"user":]}`
	if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(dir, t.TempDir())
	if err != nil || svc == nil {
		t.Fatalf("NewService = (%+v, %v), want service and no error", svc, err)
	}
	checkDecodeError := func(err error) {
		t.Helper()
		var syntax *json.SyntaxError
		if !errors.As(err, &syntax) || !strings.HasPrefix(err.Error(), "perm: decode "+path+": ") {
			t.Errorf("error = %v, want wrapped JSON syntax error for %q", err, path)
		}
	}
	entries, err := svc.List()
	if entries != nil {
		t.Errorf("List returned %+v, want nil", entries)
	}
	checkDecodeError(err)
	if effect, rule, matched := svc.Decide("read", "notes.txt"); effect != Deny || rule != (Rule{Tool: "read", Resource: "notes.txt", Effect: Deny, Source: "error"}) || !matched {
		t.Errorf("Decide = (%q, %+v, %v), want matching denial from error source", effect, rule, matched)
	}
	rule, err := svc.Grant(User, "read", "notes.txt", Allow)
	if rule != (Rule{}) {
		t.Errorf("Grant returned %+v, want zero rule", rule)
	}
	checkDecodeError(err)
	if data, err := os.ReadFile(path); err != nil || string(data) != invalid {
		t.Errorf("store after failed Grant = (%q, %v), want (%q, nil)", data, err, invalid)
	}
}

// EOF: "boundary_test.go"
