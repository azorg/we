// File: "trust_test.go"

package trust

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTrustStoreYAMLDefaultAndDecisions(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	if d, err := Get(dir, ws); err != nil || d != Ask {
		t.Fatalf("default decision = %q err=%v", d, err)
	}
	if err := Set(dir, ws, Trusted); err != nil {
		t.Fatal(err)
	}
	if d, err := Get(dir, ws); err != nil || d != Trusted {
		t.Errorf("after set = %q err=%v", d, err)
	}
	if filepath.Base(Path(dir)) != "trust.yaml" {
		t.Errorf("path = %s", Path(dir))
	}
	data, _ := os.ReadFile(Path(dir))
	if !strings.Contains(string(data), "decisions:") {
		t.Errorf("trust.yaml = %q", data)
	}
	info, _ := os.Stat(Path(dir))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}
	if err := Set(dir, ws, Denied); err != nil {
		t.Fatal(err)
	}
	if d, _ := Get(dir, ws); d != Denied {
		t.Errorf("denied = %q", d)
	}
	entries, err := List(dir)
	if err != nil || len(entries) != 1 || entries[0].Decision != Denied {
		t.Errorf("list = %+v err=%v", entries, err)
	}
	if err := Reset(dir, ws); err != nil {
		t.Fatal(err)
	}
	if d, _ := Get(dir, ws); d != Ask {
		t.Errorf("after reset = %q", d)
	}
	if err := Set(dir, ws, "maybe"); err == nil {
		t.Errorf("invalid decision accepted")
	}
}

func TestDefaultPathPrefersExistingStores(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", "  "+dir+"  ")
	yamlPath := filepath.Join(dir, "trust.yaml")
	ymlPath := filepath.Join(dir, "trust.yml")
	jsonPath := filepath.Join(dir, "trust.json")
	if got := DefaultDir(); got != dir {
		t.Fatalf("DefaultDir = %q, want %q", got, dir)
	}
	if got := Path(""); got != yamlPath {
		t.Fatalf("missing store path = %q, want %q", got, yamlPath)
	}
	for _, path := range []string{jsonPath, ymlPath, yamlPath} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := Path("  "); got != path {
			t.Errorf("preferred store path = %q, want %q", got, path)
		}
	}
	t.Setenv("WE_AGENT_DIR", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := DefaultDir(), filepath.Join(home, ".we"); got != want {
		t.Errorf("DefaultDir without override = %q, want %q", got, want)
	}
}

func TestLegacyJSONStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trust.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	workspace, err := Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, z := filepath.Join(workspace, "a"), filepath.Join(workspace, "z")
	if err := Set(dir, z, Denied); err != nil {
		t.Fatal(err)
	}
	if err := Set(dir, a, Trusted); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Version   int              `json:"version"`
		Decisions map[string]Entry `json:"decisions"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("legacy store is no longer JSON: %v", err)
	}
	if saved.Version != 1 || len(saved.Decisions) != 2 {
		t.Fatalf("persisted JSON = %+v", saved)
	}
	for path, want := range map[string]Decision{a: Trusted, z: Denied} {
		entry := saved.Decisions[path]
		if entry.Path != path || entry.Decision != want {
			t.Errorf("persisted entry for %q = %+v, want %q", path, entry, want)
		}
		if _, err := time.Parse(time.RFC3339, entry.Updated); err != nil {
			t.Errorf("invalid update timestamp %q: %v", entry.Updated, err)
		}
	}
	if entries, err := List(dir); err != nil || !slices.Equal(entries, []Entry{saved.Decisions[a], saved.Decisions[z]}) {
		t.Errorf("List = %+v, %v; want both persisted entries sorted by path", entries, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "trust.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unexpected YAML store: stat error = %v", err)
	}
}

func TestMalformedStoreIsNotOverwritten(t *testing.T) {
	for _, name := range []string{"trust.json", "trust.yaml"} {
		t.Run(name, func(t *testing.T) {
			dir, workspace := t.TempDir(), t.TempDir()
			path := filepath.Join(dir, name)
			const broken = "decisions: [\n"
			if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
				t.Fatal(err)
			}
			checkDecode := func(op string, err error) {
				t.Helper()
				if err == nil || !strings.HasPrefix(err.Error(), "trust: decode "+path+": ") {
					t.Errorf("%s error = %v, want decode error for %q", op, err, path)
				}
			}
			decision, err := Get(dir, workspace)
			checkDecode("Get", err)
			if decision != Ask {
				t.Errorf("Get returned %q for malformed store, want Ask", decision)
			}
			entries, err := List(dir)
			checkDecode("List", err)
			if entries != nil {
				t.Errorf("List returned entries for malformed store: %+v", entries)
			}
			checkDecode("Set", Set(dir, workspace, Trusted))
			checkDecode("Reset", Reset(dir, workspace))
			if got, err := os.ReadFile(path); err != nil || string(got) != broken {
				t.Errorf("malformed store changed: %q, %v", got, err)
			}
		})
	}
}

func TestCanonicalMissingChildUnderSymlink(t *testing.T) {
	target, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	for _, name := range []string{"", "missing"} {
		input, want := filepath.Join(link, name), filepath.Join(target, name)
		if got, err := Canonical(input); err != nil || got != want {
			t.Errorf("Canonical(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
}

// EOF: "trust_test.go"
