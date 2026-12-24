// File: "parity_test.go"

package redactcli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	wecmd "github.com/azorg/we/internal/cmd"
)

var placeholderKindRE = regexp.MustCompile(`__WE_[0-9a-fA-F]+_([A-Z0-9_]+)_[0-9]+__`)

func placeholderKinds(s string) []string {
	matches := placeholderKindRE.FindAllStringSubmatch(s, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

func TestParityWeAndRedactMasking(t *testing.T) {
	dir := isolateEnv(t)
	agent := filepath.Join(dir, "agent")
	if err := os.MkdirAll(agent, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := "redaction:\n  style: placeholder\n  allowlist:\n    - keep@example.com\n"
	if err := os.WriteFile(filepath.Join(agent, "config.yaml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	input := "mail alice@example.com keep@example.com phone +7 (926) 123-45-67 VIN: 1M8GDM9AXKP042788 SSN 123-45-6789 Subject: CN=Alice"
	dict := filepath.Join(dir, "map.yaml")
	cli := runCLI(t, input, "mask", "-d", dict)
	if cli.code != 0 {
		t.Fatalf("redact mask: code=%d err=%q", cli.code, cli.stderr)
	}
	var out, errOut bytes.Buffer
	code := wecmd.Main([]string{"we", "redaction", "preview"}, wecmd.IO{
		Stdin:  strings.NewReader(input),
		Stdout: &out,
		Stderr: &errOut,
	})
	if code != 0 {
		t.Fatalf("we redaction preview: code=%d err=%q", code, errOut.String())
	}
	weOut := out.String()
	redactOut := cli.stdout
	for _, raw := range []string{"alice@example.com", "+7 (926) 123-45-67", "1M8GDM9AXKP042788", "123-45-6789", "Alice"} {
		if strings.Contains(weOut, raw) || strings.Contains(redactOut, raw) {
			t.Errorf("raw value %q leaked: we=%q redact=%q", raw, weOut, redactOut)
		}
	}
	if !strings.Contains(weOut, "keep@example.com") || !strings.Contains(redactOut, "keep@example.com") {
		t.Errorf("allowlist value should stay in both: we=%q redact=%q", weOut, redactOut)
	}
	weKinds := placeholderKinds(weOut)
	redactKinds := placeholderKinds(redactOut)
	if strings.Join(weKinds, ",") != strings.Join(redactKinds, ",") {
		t.Fatalf("detected kinds differ: we=%v redact=%v\nwe=%q\nredact=%q", weKinds, redactKinds, weOut, redactOut)
	}
	if len(weKinds) == 0 {
		t.Fatalf("parity test detected nothing: %q", weOut)
	}
	t.Logf("parity kinds: %v (count=%d)", weKinds, len(weKinds))
}

// EOF: "parity_test.go"
