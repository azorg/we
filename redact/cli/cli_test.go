// File: "cli_test.go"

package redactcli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/redact"
)

type runResult struct {
	code   int
	stdout string
	stderr string
}

func runCLI(t *testing.T, stdin string, args ...string) runResult {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Main(append([]string{"redact"}, args...), IO{
		Stdin:  strings.NewReader(stdin),
		Stdout: &out,
		Stderr: &errOut,
	})
	return runResult{code: code, stdout: out.String(), stderr: errOut.String()}
}

func isolateEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", filepath.Join(dir, "agent"))
	for _, name := range []string{
		"WE_REDACT_CONFIG", "WE_REDACT_DICTIONARY", "LOG_LEVEL", "LOG_PIPE",
		"LOG_FILE", "LOG_FORMAT", "LOG_COLOR", "WE_REDACT_LOG_LEVEL",
		"COLUMNS", "NO_COLOR",
	} {
		old, ok := os.LookupEnv(name)
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
		name := name
		t.Cleanup(func() {
			if ok {
				_ = os.Setenv(name, old)
			} else {
				_ = os.Unsetenv(name)
			}
		})
	}
	return dir
}

func TestHelpAndVersion(t *testing.T) {
	isolateEnv(t)
	short := runCLI(t, "", "-h")
	if short.code != 0 || !strings.Contains(short.stdout, "Usage:") || !strings.Contains(short.stdout, "--render") {
		t.Fatalf("short help: code=%d out=%q err=%q", short.code, short.stdout, short.stderr)
	}
	full := runCLI(t, "", "--help")
	if full.code != 0 || !strings.Contains(full.stdout, "Commands:") ||
		!strings.Contains(full.stdout, "Environment:") ||
		!strings.Contains(full.stdout, "--help") {
		t.Fatalf("full help: code=%d out=%q", full.code, full.stdout)
	}
	if got := runCLI(t, "", "help", "mask"); got.code != 0 || !strings.Contains(got.stdout, "redact mask") {
		t.Fatalf("help mask: code=%d out=%q", got.code, got.stdout)
	}
	if got := runCLI(t, "", "help", "unknown"); got.code != 2 || !strings.Contains(got.stderr, "ERROR") {
		t.Fatalf("help unknown: code=%d err=%q", got.code, got.stderr)
	}
	ver := runCLI(t, "", "--version")
	if ver.code != 0 || !strings.Contains(ver.stdout, "redact ") {
		t.Fatalf("version: code=%d out=%q", ver.code, ver.stdout)
	}
	bad := runCLI(t, "", "--unknown")
	if bad.code != 2 || !strings.Contains(bad.stderr, "unknown option") {
		t.Fatalf("bad option: code=%d err=%q", bad.code, bad.stderr)
	}
}

func TestMaskRestoreYAMLAndJSON(t *testing.T) {
	dir := isolateEnv(t)
	input := "mail alice@example.com, phone +7 (926) 123-45-67\n"
	for _, tc := range []struct {
		name string
		dict string
		fmt  string
	}{
		{"yaml", filepath.Join(dir, "map.yaml"), ""},
		{"json", filepath.Join(dir, "map.json"), ""},
		{"json-flag", filepath.Join(dir, "map.dat"), "json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"mask", "-d", tc.dict}
			if tc.fmt != "" {
				args = append(args, "--dict-format", tc.fmt)
			}
			mask := runCLI(t, input, args...)
			if mask.code != 0 {
				t.Fatalf("mask code=%d err=%q", mask.code, mask.stderr)
			}
			if strings.Contains(mask.stdout, "alice@example.com") || strings.Contains(mask.stdout, "+7 (926) 123-45-67") {
				t.Fatalf("raw value leaked: %q", mask.stdout)
			}
			info, err := os.Stat(tc.dict)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Fatalf("dictionary mode = %v, want 0600", info.Mode().Perm())
			}
			data, _ := os.ReadFile(tc.dict)
			if strings.HasSuffix(tc.dict, ".json") || tc.fmt == "json" {
				var doc map[string]any
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Fatalf("invalid JSON dictionary: %v", err)
				}
				if doc["version"] != float64(1) {
					t.Fatalf("dictionary version = %v", doc["version"])
				}
			} else if !strings.Contains(string(data), "version: 1") || !strings.Contains(string(data), "entries:") {
				t.Fatalf("unexpected YAML dictionary: %q", data)
			}
			rargs := []string{"restore", "-d", tc.dict}
			if tc.fmt != "" {
				rargs = append(rargs, "--dict-format", tc.fmt)
			}
			restore := runCLI(t, mask.stdout, rargs...)
			if restore.code != 0 || restore.stdout != input {
				t.Fatalf("restore code=%d out=%q want=%q err=%q", restore.code, restore.stdout, input, restore.stderr)
			}
		})
	}
}

func TestInputOutputOperandsAndAtomicFiles(t *testing.T) {
	dir := isolateEnv(t)
	in1 := filepath.Join(dir, "a.txt")
	in2 := filepath.Join(dir, "b.txt")
	out := filepath.Join(dir, "out.txt")
	dict := filepath.Join(dir, "map.yaml")
	if err := os.WriteFile(in1, []byte("first alice@example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in2, []byte("second +7 926 123-45-67\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := runCLI(t, "", "mask", "-d", dict, "-o", out, in1, in2)
	if res.code != 0 {
		t.Fatalf("mask code=%d err=%q", res.code, res.stderr)
	}
	data, _ := os.ReadFile(out)
	if strings.Contains(string(data), "alice@example.com") || !strings.Contains(string(data), "first ") || !strings.Contains(string(data), "second ") {
		t.Fatalf("unexpected out: %q", data)
	}
	if info, _ := os.Stat(out); info.Mode().Perm() != 0o600 {
		t.Fatalf("output mode = %v", info.Mode().Perm())
	}
	res = runCLI(t, "", "restore", "-d", dict, "--", out)
	if res.code != 0 || res.stdout != "first alice@example.com\nsecond +7 926 123-45-67\n" {
		t.Fatalf("restore code=%d out=%q err=%q", res.code, res.stdout, res.stderr)
	}
	res = runCLI(t, "mail bob@example.com\n", "mask", "-d", dict, "-")
	if res.code != 0 || strings.Contains(res.stdout, "bob@example.com") {
		t.Fatalf("stdin operand: code=%d out=%q err=%q", res.code, res.stdout, res.stderr)
	}
	restoreFile := filepath.Join(dir, "restore")
	if err := os.WriteFile(restoreFile, []byte("value bob@example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()
	res = runCLI(t, "", "--", "restore")
	if res.code != 2 {
		t.Fatalf("expected dictionary error for mask -- restore, got code=%d err=%q", res.code, res.stderr)
	}
}

func TestStrictAndUnresolvedRestore(t *testing.T) {
	dir := isolateEnv(t)
	dict := filepath.Join(dir, "map.yaml")
	masked := runCLI(t, "mail alice@example.com\n", "mask", "--style", "placeholder", "-d", dict)
	if masked.code != 0 {
		t.Fatalf("mask: %d %q", masked.code, masked.stderr)
	}
	unknown := "__WE_" + "abcd_MARKED_1__"
	text := masked.stdout + "unknown " + unknown + "\n"
	lax := runCLI(t, text, "restore", "-d", dict)
	if lax.code != 1 || !strings.Contains(lax.stdout, unknown) ||
		!strings.Contains(lax.stdout, "alice@example.com") || !strings.Contains(lax.stderr, "ERROR") {
		t.Fatalf("lax restore: code=%d out=%q err=%q", lax.code, lax.stdout, lax.stderr)
	}
	strict := runCLI(t, text, "restore", "--strict", "-d", dict)
	if strict.code != 2 || strict.stdout != "" || !strings.Contains(strict.stderr, "ERROR") {
		t.Fatalf("strict restore: code=%d out=%q err=%q", strict.code, strict.stdout, strict.stderr)
	}
}

func TestDictionaryValidationAndSafety(t *testing.T) {
	dir := isolateEnv(t)
	dict := filepath.Join(dir, "map.yaml")
	if err := os.WriteFile(dict, []byte("version: [broken\nsecret-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := runCLI(t, "mail alice@example.com\n", "mask", "-d", dict)
	if res.code != 2 || strings.Contains(res.stderr, "secret-value") {
		t.Fatalf("invalid dictionary: code=%d err=%q", res.code, res.stderr)
	}
	if err := os.WriteFile(dict, []byte("version: 1\nentries:\n  - source: alice@example.com\n    token: one@example.invalid\n    kind: EMAIL\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(dict)
	res = runCLI(t, "mail alice@example.com\n", "mask", "-d", dict, "-o", dict)
	if res.code != 2 || !strings.Contains(res.stderr, "different") {
		t.Fatalf("same output/dict: code=%d err=%q", res.code, res.stderr)
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(filepath.Join(dir, "target.txt"), link); err != nil {
		t.Fatal(err)
	}
	res = runCLI(t, "mail alice@example.com\n", "mask", "-d", dict, "-o", link)
	if res.code != 2 || !strings.Contains(res.stderr, "ERROR") {
		t.Fatalf("symlink output: code=%d err=%q", res.code, res.stderr)
	}
	after, _ := os.ReadFile(dict)
	if !bytes.Equal(before, after) {
		t.Fatalf("dictionary changed on failed run")
	}
	missing := filepath.Join(dir, "missing.yaml")
	res = runCLI(t, "x", "restore", "-d", missing)
	if res.code != 2 || !strings.Contains(res.stderr, "ERROR") {
		t.Fatalf("missing restore dictionary: code=%d err=%q", res.code, res.stderr)
	}
	t.Setenv("WE_REDACT_DICTIONARY", dict)
	res = runCLI(t, "mail bob@example.com\n", "mask")
	if res.code != 0 {
		t.Fatalf("env dictionary: code=%d err=%q", res.code, res.stderr)
	}
}

func TestConfigOverridesAndZeroConfig(t *testing.T) {
	dir := isolateEnv(t)
	cfgPath := filepath.Join(dir, "config.yaml")
	cfgData := "redaction:\n  style: placeholder\n  allowlist:\n    - keep@example.com\n  entities: [EMAIL]\n"
	if err := os.WriteFile(cfgPath, []byte(cfgData), 0o600); err != nil {
		t.Fatal(err)
	}
	dict := filepath.Join(dir, "map.yaml")
	input := "keep@example.com alice@example.com phone +7 926 123-45-67\n"
	res := runCLI(t, input, "--config", cfgPath, "mask", "-d", dict)
	if res.code != 0 {
		t.Fatalf("config mask: code=%d err=%q", res.code, res.stderr)
	}
	if !strings.Contains(res.stdout, "keep@example.com") || strings.Contains(res.stdout, "alice@example.com") {
		t.Fatalf("allowlist/email mismatch: %q", res.stdout)
	}
	if !strings.Contains(res.stdout, "+7 926 123-45-67") {
		t.Fatalf("entities filter did not skip phone: %q", res.stdout)
	}
	res = runCLI(t, input, "--config", cfgPath, "mask", "--style", "surrogate", "--entities", "PHONE", "--allow", "alice@example.com", "-d", dict)
	if res.code != 0 {
		t.Fatalf("override mask: code=%d err=%q", res.code, res.stderr)
	}
	if !strings.Contains(res.stdout, "alice@example.com") || strings.Contains(res.stdout, "+7 926 123-45-67") {
		t.Fatalf("override mismatch: %q", res.stdout)
	}
	if got := runCLI(t, "x", "--config", filepath.Join(dir, "nope.yaml"), "mask", "-d", dict); got.code != 2 {
		t.Fatalf("missing config: code=%d", got.code)
	}
	zero := runCLI(t, "mail alice@example.com phone +7 926 123-45-67\n", "mask", "-d", filepath.Join(dir, "zero.yaml"))
	if zero.code != 0 || strings.Contains(zero.stdout, "alice@example.com") {
		t.Fatalf("zero-config: code=%d out=%q err=%q", zero.code, zero.stdout, zero.stderr)
	}
}

func TestMarkerOverrideAndExplicitMarker(t *testing.T) {
	dir := isolateEnv(t)
	dict := filepath.Join(dir, "map.yaml")
	res := runCLI(t, "use <<secret value>> and alice@example.com\n", "mask",
		"--marker-prefix", "<<", "--marker-close", ">>", "-d", dict)
	if res.code != 0 {
		t.Fatalf("marker mask: code=%d err=%q", res.code, res.stderr)
	}
	if strings.Contains(res.stdout, "secret value") || strings.Contains(res.stdout, "alice@example.com") {
		t.Fatalf("marker did not force masking: %q", res.stdout)
	}
	res = runCLI(t, "alice@example.com\n", "mask", "--no-markers", "-d", dict)
	if res.code != 0 || strings.Contains(res.stdout, "alice@example.com") {
		t.Fatalf("no-markers auto detection: code=%d out=%q", res.code, res.stdout)
	}
}

func TestRenderOptInAndOptions(t *testing.T) {
	isolateEnv(t)
	input := "# Title\n\n**bold** and [link](https://example.com)\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```mermaid\ngraph LR\nA-->B\n```\n"
	raw := runCLI(t, input, "mask", "-d", filepath.Join(t.TempDir(), "map.yaml"))
	if raw.code != 0 || strings.Contains(raw.stdout, "\x1b[") || raw.stdout != input {
		t.Fatalf("no --render changed non-sensitive markdown: code=%d out=%q", raw.code, raw.stdout)
	}
	colored := runCLI(t, input, "--render", "--color=always", "-w", "100")
	if colored.code != 0 || !strings.Contains(colored.stdout, "\x1b[") {
		t.Fatalf("render color: code=%d out=%q err=%q", colored.code, colored.stdout, colored.stderr)
	}
	plain := runCLI(t, input, "--render", "--color=never", "-w", "100")
	if plain.code != 0 || strings.Contains(plain.stdout, "\x1b[") || !strings.Contains(plain.stdout, "Title") {
		t.Fatalf("render plain: code=%d out=%q err=%q", plain.code, plain.stdout, plain.stderr)
	}
	for _, args := range [][]string{
		{"--color=always", "x"},
		{"-w", "10", "x"},
		{"--mermaid=off", "x"},
	} {
		res := runCLI(t, "x", args...)
		if res.code != 2 || !strings.Contains(res.stderr, "require --render") {
			t.Fatalf("render option without --render %v: code=%d err=%q", args, res.code, res.stderr)
		}
	}
	dir := isolateEnv(t)
	dict := filepath.Join(dir, "map.yaml")
	res := runCLI(t, "mail alice@example.com\n\n**bold**\n", "mask", "--render", "--color=always", "-d", dict)
	if res.code != 0 || !strings.Contains(res.stdout, "\x1b[") || strings.Contains(res.stdout, "alice@example.com") {
		t.Fatalf("mask --render: code=%d out=%q err=%q", res.code, res.stdout, res.stderr)
	}
}

func TestTildePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	isolateEnv(t)
	if err := os.WriteFile(filepath.Join(home, "in.txt"), []byte("mail alice@example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := runCLI(t, "", "mask", "-d", "~/map.yaml", "~/in.txt", "-o", "~/out.txt")
	if res.code != 0 {
		t.Fatalf("tilde mask: code=%d err=%q", res.code, res.stderr)
	}
	if _, err := os.Stat(filepath.Join(home, "map.yaml")); err != nil {
		t.Fatalf("tilde dictionary missing: %v", err)
	}
	out, err := os.ReadFile(filepath.Join(home, "out.txt"))
	if err != nil || strings.Contains(string(out), "alice@example.com") {
		t.Fatalf("tilde output: %v %q", err, out)
	}
	rest := runCLI(t, "", "restore", "-d", "~/map.yaml", "~/out.txt")
	if rest.code != 0 || rest.stdout != "mail alice@example.com\n" {
		t.Fatalf("tilde restore: code=%d out=%q err=%q", rest.code, rest.stdout, rest.stderr)
	}
}

func TestLoggingDefaultsAndControls(t *testing.T) {
	dir := isolateEnv(t)
	dict := filepath.Join(dir, "map.yaml")
	ok := runCLI(t, "mail alice@example.com\n", "mask", "-d", dict)
	if ok.code != 0 || ok.stderr != "" {
		t.Fatalf("success stderr not empty: code=%d err=%q", ok.code, ok.stderr)
	}
	badDir := filepath.Join(dir, "bad-dir")
	if err := os.MkdirAll(badDir, 0o700); err != nil {
		t.Fatal(err)
	}
	bad := runCLI(t, "mail alice@example.com\n", "mask", "-d", badDir)
	if bad.code != 2 || !strings.Contains(bad.stderr, "ERROR") || !strings.Contains(bad.stderr, "redact failed") ||
		strings.Contains(bad.stderr, "alice@example.com") || strings.Contains(bad.stderr, "\x1b[") {
		t.Fatalf("error log: code=%d err=%q", bad.code, bad.stderr)
	}
	t.Setenv("LOG_FORMAT", "json")
	js := runCLI(t, "mail alice@example.com\n", "mask", "-d", badDir)
	if js.code != 2 || !strings.Contains(js.stderr, `"level":"ERROR"`) {
		t.Fatalf("LOG_FORMAT json: code=%d err=%q", js.code, js.stderr)
	}
	_ = os.Unsetenv("LOG_FORMAT")
	flag := runCLI(t, "mail alice@example.com\n", "-log-level=error", "-log-format=json", "mask", "-d", badDir)
	if flag.code != 2 || !strings.Contains(flag.stderr, `"level":"ERROR"`) {
		t.Fatalf("-log-* flags: code=%d err=%q", flag.code, flag.stderr)
	}
	badLog := runCLI(t, "", "-log-level")
	if badLog.code != 2 {
		t.Fatalf("-log-level without value: code=%d err=%q", badLog.code, badLog.stderr)
	}
}

func TestHelpMatchesManOptions(t *testing.T) {
	isolateEnv(t)
	help := runCLI(t, "", "--help")
	if help.code != 0 {
		t.Fatalf("help code=%d", help.code)
	}
	for _, path := range []string{"../../doc/man/redact.1", "../../doc/man/redact.ru.1"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		man := strings.ReplaceAll(string(data), "\\-\\-", "--")
		for _, opt := range []string{
			"--output", "--dictionary", "--dict-format", "--config", "--agent-dir",
			"--workdir", "--strict", "--render", "--color", "--no-color", "--width",
			"--mermaid", "--style", "--entities", "--allow", "--tag", "--markers",
			"--no-markers", "--marker-prefix", "--marker-close", "--marker-escape",
			"-log-level", "-log-format", "-log-pipe", "-log-file",
		} {
			if !strings.Contains(help.stdout, opt) {
				t.Errorf("help missing option %s", opt)
			}
			if !strings.Contains(man, opt) {
				t.Errorf("%s missing option %s", path, opt)
			}
		}
	}
}

func TestRestoreLongestTokenAndNoRescan(t *testing.T) {
	entries := []redact.VaultEntry{
		{Source: "short", Token: "tok", Kind: "CUSTOM"},
		{Source: "long", Token: "tok-long", Kind: "CUSTOM"},
		{Source: "tok", Token: "inserted", Kind: "CUSTOM"},
	}
	got, unresolved := restoreText("tok-long tok", entries)
	if unresolved != 0 || got != "long short" {
		t.Fatalf("restoreText = %q, unresolved=%d", got, unresolved)
	}
}

func TestSingleDashLongRenderOption(t *testing.T) {
	isolateEnv(t)
	input := "# Title\n\n**bold**\n"
	res := runCLI(t, input, "-render", "-color=never", "-width=80")
	if res.code != 0 || !strings.Contains(res.stdout, "Title") || strings.Contains(res.stdout, "**bold**") {
		t.Fatalf("single-dash long render: code=%d out=%q err=%q", res.code, res.stdout, res.stderr)
	}
}

// EOF: "cli_test.go"
