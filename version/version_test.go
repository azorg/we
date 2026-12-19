// File: "version_test.go"

package version

import (
	"strings"
	"testing"
)

// Test_BuildInfo_Default checks the default build info without linker values.
func Test_BuildInfo_Default(t *testing.T) {
	oldV, oldH, oldT := Version, GitHash, BuildTime
	t.Cleanup(func() { Version, GitHash, BuildTime = oldV, oldH, oldT })

	Version, GitHash, BuildTime = DEFAULT_VERSION, "", ""
	if got := BuildInfo(); got != DEFAULT_VERSION {
		t.Errorf("BuildInfo() = %q, want %q", got, DEFAULT_VERSION)
	}
}

// Test_BuildInfo_Full checks version, hash, and build time formatting.
func Test_BuildInfo_Full(t *testing.T) {
	oldV, oldH, oldT := Version, GitHash, BuildTime
	t.Cleanup(func() { Version, GitHash, BuildTime = oldV, oldH, oldT })

	Version, GitHash, BuildTime = "1.5.0", "abc1234", "2026-12-19T00:00:00Z"
	got := BuildInfo()

	for _, want := range []string{"1.5.0", "+abc1234", "(build 2026-12-19T00:00:00Z)"} {
		if !strings.Contains(got, want) {
			t.Errorf("BuildInfo() = %q, missing %q", got, want)
		}
	}
}

// Test_BuildInfo_NoBuildTime checks that empty build time adds no suffix.
func Test_BuildInfo_NoBuildTime(t *testing.T) {
	oldV, oldH, oldT := Version, GitHash, BuildTime
	t.Cleanup(func() { Version, GitHash, BuildTime = oldV, oldH, oldT })

	Version, GitHash, BuildTime = "1.5.0", "abc1234", ""
	if got := BuildInfo(); got != "1.5.0+abc1234" {
		t.Errorf("BuildInfo() = %q, want 1.5.0+abc1234", got)
	}
}

// Test_Interface_BuildInfo checks the component contract implementation.
func Test_Interface_BuildInfo(t *testing.T) {
	oldV, oldH, oldT := Version, GitHash, BuildTime
	t.Cleanup(func() { Version, GitHash, BuildTime = oldV, oldH, oldT })

	Version, GitHash, BuildTime = "2.0.0", "deadbee", ""
	var v Interface = component{}
	if got, want := v.BuildInfo(), BuildInfo(); got != want {
		t.Errorf("component.BuildInfo() = %q, want %q", got, want)
	}
}

// EOF: "version_test.go"
