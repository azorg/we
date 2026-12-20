// File: "banner_test.go"

package version

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// Test_Banner_PlainMatchesIcon checks that the plain banner matches the
// published icon/we-ascii.txt asset.
func Test_Banner_PlainMatchesIcon(t *testing.T) {
	got := strings.Join(Banner(false), "\n") + "\n"
	want, err := os.ReadFile(filepath.Join("..", "icon", "we-ascii.txt"))
	if err != nil {
		t.Fatalf("read icon asset: %v", err)
	}
	if got != string(want) {
		t.Errorf("plain banner differs from icon/we-ascii.txt\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	if !strings.Contains(got, "We Extend the commons") || !strings.Contains(got, "██╗") {
		t.Errorf("plain banner missing WE or motto:\n%s", got)
	}
	if strings.Contains(got, "\x1b[") {
		t.Errorf("plain banner contains ANSI escapes")
	}
}

// Test_Banner_ColoredMatchesIcon checks that the colored banner matches the
// published icon/we-ascii.ans asset and strips back to the plain banner.
func Test_Banner_ColoredMatchesIcon(t *testing.T) {
	lines := Banner(true)
	got := strings.Join(lines, "\n") + "\n"
	want, err := os.ReadFile(filepath.Join("..", "icon", "we-ascii.ans"))
	if err != nil {
		t.Fatalf("read icon asset: %v", err)
	}
	if got != string(want) {
		t.Errorf("colored banner differs from icon/we-ascii.ans\n--- got ---\n%q\n--- want ---\n%q", got, want)
	}
	for _, sgr := range []string{"38;5;71m", "38;5;160m", "38;5;230m"} {
		if !strings.Contains(got, sgr) {
			t.Errorf("colored banner missing SGR %q", sgr)
		}
	}
	if stripped := ansiRE.ReplaceAllString(got, ""); stripped != strings.Join(Banner(false), "\n")+"\n" {
		t.Errorf("stripped colored banner differs from plain banner:\n%s", stripped)
	}
}

// Test_Interface_Banner checks the component contract exposes the banner.
func Test_Interface_Banner(t *testing.T) {
	var v Interface = component{}
	if got, want := strings.Join(v.Banner(false), "\n"), strings.Join(Banner(false), "\n"); got != want {
		t.Errorf("component.Banner() differs from Banner()")
	}
}

// EOF: "banner_test.go"
