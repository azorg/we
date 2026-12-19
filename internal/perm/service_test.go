// File: "service_test.go"

package perm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_ServiceGrantListRevokeResetAndPrecedence(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	svc, err := NewService(dir, ws)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	// Default mode has no rules.
	if eff, _, matched := svc.Decide("bash", "git status"); matched {
		t.Errorf("unexpected default rule: %s", eff)
	}
	sess, err := svc.Grant(Session, "read", "README.md", Allow)
	if err != nil {
		t.Fatalf("session grant: %v", err)
	}
	proj, err := svc.Grant(Project, "bash", "git status *", Allow)
	if err != nil {
		t.Fatalf("project grant: %v", err)
	}
	user, err := svc.Grant(User, "write", "*", Allow)
	if err != nil {
		t.Fatalf("user grant: %v", err)
	}
	_ = sess
	_ = user
	entries, err := svc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3 (%+v)", len(entries), entries)
	}
	// New service instance sees persisted project and user rules.
	svc2, err := NewService(dir, ws)
	if err != nil {
		t.Fatal(err)
	}
	if eff, _, matched := svc2.Decide("bash", "git status --short"); !matched || eff != Allow {
		t.Errorf("project rule decide = %q matched=%v", eff, matched)
	}
	if eff, _, matched := svc2.Decide("write", "a.txt"); !matched || eff != Allow {
		t.Errorf("user rule decide = %q matched=%v", eff, matched)
	}
	if _, _, matched := svc2.Decide("read", "README.md"); matched {
		t.Errorf("session rule should not persist across services")
	}
	// Deny wins over allow.
	if _, err := svc2.Grant(Project, "bash", "git status *", Deny); err != nil {
		t.Fatal(err)
	}
	if eff, _, _ := svc2.Decide("bash", "git status --short"); eff != Deny {
		t.Errorf("deny should win, got %q", eff)
	}
	// Revoke by id and by tool/resource across scopes.
	removed, err := svc2.Revoke(Project, proj.ID, "", "")
	if err != nil || removed != 1 {
		t.Errorf("revoke by id removed=%d err=%v", removed, err)
	}
	// Remove the deny rule by tool/resource, then allow remains removed too.
	removed, err = svc2.Revoke(Project, "", "bash", "git status *")
	if err != nil || removed != 1 {
		t.Errorf("revoke by tool/resource removed=%d err=%v", removed, err)
	}
	if eff, _, matched := svc2.Decide("bash", "git status --short"); matched {
		t.Errorf("expected no rule after revoke, got %s", eff)
	}
	// Reset project only removes workspace rules, keeps user.
	removed, err = svc2.Reset(Project)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("reset project removed=%d", removed)
	entries, _ = svc2.List()
	if len(entries) != 1 || entries[0].Scope != User {
		t.Errorf("after project reset entries = %+v", entries)
	}
	// Reset all clears user too.
	if _, err := svc2.Reset(Scope("all")); err != nil {
		t.Fatal(err)
	}
	entries, _ = svc2.List()
	if len(entries) != 0 {
		t.Errorf("after reset all entries = %+v", entries)
	}
}

func Test_ServiceStoragePermissionsAndCanonicalWorkspace(t *testing.T) {
	dir := t.TempDir()
	base := t.TempDir()
	ws := filepath.Join(base, "project")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(ws, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	svc, err := NewService(dir, link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Grant(Project, "read", "README.md", Allow); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(StorePath(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("permissions store mode=%v err=%v", info.Mode().Perm(), err)
	}
	if filepath.Base(StorePath(dir)) != "permissions.yaml" {
		t.Errorf("new permissions store = %s, want permissions.yaml", StorePath(dir))
	}
	// Access through the canonical path sees the same project rules.
	canon, _ := CanonicalWorkspace(ws)
	svc2, _ := NewService(dir, canon)
	entries, err := svc2.List()
	if err != nil || len(entries) != 1 || entries[0].Resource != "README.md" {
		t.Errorf("canonical list = %+v err=%v", entries, err)
	}
}

func Test_ProjectFileCanOnlyNarrow(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".we"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := `{"rules":[{"tool":"bash","resource":"*","effect":"allow"},{"tool":"bash","resource":"rm *","effect":"deny"},{"tool":"bash","resource":"curl *","effect":"ask"}]}`
	if err := os.WriteFile(filepath.Join(ws, ".we", "permissions.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, _ := NewService(dir, ws)
	if eff, _, matched := svc.Decide("bash", "curl http://x"); !matched || eff != Ask {
		t.Errorf("project ask = %q matched=%v", eff, matched)
	}
	if eff, _, matched := svc.Decide("bash", "rm file"); !matched || eff != Deny {
		t.Errorf("project deny = %q matched=%v", eff, matched)
	}
	// The allow rule from the project file must be ignored.
	if _, _, matched := svc.Decide("bash", "echo hi"); matched {
		t.Errorf("project file allow rule was not ignored")
	}
}

func Test_ParseHelpers(t *testing.T) {
	if m, err := ParseMode("yolo"); err != nil || m != ModeFullAccess {
		t.Errorf("ParseMode yolo = %q err=%v", m, err)
	}
	if _, err := ParseMode("bogus"); err == nil {
		t.Errorf("ParseMode bogus did not fail")
	}
	if s, err := ParseScope(""); err != nil || s != Project {
		t.Errorf("ParseScope empty = %q err=%v", s, err)
	}
	if _, err := ParseScope("bogus"); err == nil {
		t.Errorf("ParseScope bogus did not fail")
	}
}

func Test_StoreYAMLDefaultAndJSONSecond(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	svc, _ := NewService(dir, ws)
	if _, err := svc.Grant(Project, "read", "README.md", Allow); err != nil {
		t.Fatal(err)
	}
	path := StorePath(dir)
	if filepath.Base(path) != "permissions.yaml" {
		t.Fatalf("default store = %s, want permissions.yaml", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "version: 1") || !strings.Contains(text, "rules:") {
		t.Errorf("permissions.yaml content:\n%s", text)
	}
	// Legacy JSON store is read and keeps its format when updated.
	dir2 := t.TempDir()
	ws2 := t.TempDir()
	canon, _ := CanonicalWorkspace(ws2)
	legacy := `{"version":1,"projects":{` + quoteJSON(canon) + `:{"rules":[{"id":"r-1","tool":"bash","resource":"git status *","effect":"allow"}]}}}`
	if err := os.WriteFile(filepath.Join(dir2, "permissions.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	svc2, _ := NewService(dir2, ws2)
	if eff, _, matched := svc2.Decide("bash", "git status --short"); !matched || eff != Allow {
		t.Fatalf("legacy JSON rule decide = %q matched=%v", eff, matched)
	}
	if _, err := svc2.Grant(Project, "read", "README.md", Allow); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(StorePath(dir2)) != "permissions.json" {
		t.Errorf("existing JSON store should be preserved, got %s", StorePath(dir2))
	}
	if _, err := os.Stat(filepath.Join(dir2, "permissions.yaml")); !os.IsNotExist(err) {
		t.Errorf("unexpected permissions.yaml next to existing JSON store")
	}
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func Test_ProjectLocalYAMLDefault(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".we"), 0o755); err != nil {
		t.Fatal(err)
	}
	yamlData := "rules:\n  - tool: bash\n    resource: \"rm *\"\n    effect: deny\n  - tool: bash\n    resource: \"*\"\n    effect: allow\n"
	if err := os.WriteFile(filepath.Join(ws, ".we", "permissions.yaml"), []byte(yamlData), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, _ := NewService(dir, ws)
	if eff, _, matched := svc.Decide("bash", "rm file"); !matched || eff != Deny {
		t.Errorf("project YAML deny = %q matched=%v", eff, matched)
	}
	if _, _, matched := svc.Decide("bash", "echo hi"); matched {
		t.Errorf("project YAML allow rule was not ignored")
	}
}

func Test_MatchPatternDirectoryGlob(t *testing.T) {
	for _, v := range []string{"src", "src/a.go", "src/nested/b.go"} {
		if !matchPattern("src/**", v) {
			t.Errorf("pattern src/** should match %q", v)
		}
	}
	for _, v := range []string{"src2/a.go", "other/src/a.go", "sr"} {
		if matchPattern("src/**", v) {
			t.Errorf("pattern src/** should not match %q", v)
		}
	}
	if !matchPattern("*", "any/path") {
		t.Errorf("wildcard * should match any path")
	}
}

// EOF: "service_test.go"
