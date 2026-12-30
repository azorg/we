// File: "cache_test.go"

package perm

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestStoreFileCacheInvalidation(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	svc, err := NewService(dir, ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Grant(Project, "session-tasks", "/ext/voice", Allow); err != nil {
		t.Fatal(err)
	}
	if effect, _, ok := svc.DecideExplicit("session-tasks", "/ext/voice"); !ok || effect != Allow {
		t.Fatalf("initial decision = %q, ok=%v", effect, ok)
	}
	path := StorePath(dir)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(data), "tool: session-tasks", "tool: session-other", 1)
	if changed == string(data) || len(changed) != len(data) {
		t.Fatalf("store did not contain the expected rule:\n%s", data)
	}
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(path, []byte(changed), permissionFilePerm); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := svc.DecideExplicit("session-tasks", "/ext/voice"); ok {
		t.Fatal("cached decision ignored an external same-size change")
	}
	if _, err := svc.Grant(Project, "session-timers", "/ext/voice", Allow); err != nil {
		t.Fatal(err)
	}
	if effect, _, ok := svc.DecideExplicit("session-timers", "/ext/voice"); !ok || effect != Allow {
		t.Fatalf("decision after in-process grant = %q, ok=%v", effect, ok)
	}
	if _, _, ok := svc.DecideExplicit("session-tasks", "/ext/voice"); ok {
		t.Fatal("previous rule remained after save")
	}
}

// EOF: "cache_test.go"
