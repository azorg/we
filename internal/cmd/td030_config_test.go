// File: "td030_config_test.go"

package cmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
)

func TestConfigTerminalKeyDecoding(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "keys")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, tc := range []struct{ input, want string }{
		{"\r", "enter"}, {"\n", "enter"}, {"\t", "tab"}, {"\x7f", "backspace"}, {"\b", "backspace"},
		{"\x03", "ctrl+c"}, {"\x04", "ctrl+d"}, {"\x01", ""}, {"x", "x"},
		{"\x1b", "escape"}, {"\x1bx", "escape"}, {"\x1b[", "escape"}, {"\x1b[A", "up"},
		{"\x1b[B", "down"}, {"\x1b[C", "right"}, {"\x1b[D", "left"}, {"\x1bOH", "home"},
		{"\x1b[F", "end"}, {"\x1b[Z", "shift+tab"}, {"\x1b[3~", "delete"},
		{"\x1b[1~", "home"}, {"\x1b[7~", "end"}, {"\x1b[3!", "escape"}, {"\x1b[Q", "escape"},
		{"é", "é"}, {"猫", "猫"}, {"🌱", "🌱"}, {"\xf0\x9f", ""}, {"\xff", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			r := &ttyConfigKeyReader{f: f, r: bufio.NewReader(strings.NewReader(tc.input))}
			key, err := r.Next()
			if key != tc.want || err != nil {
				t.Fatalf("Next() = (%q, %v), want (%q, nil)", key, err, tc.want)
			}
			key, err = r.Next()
			if key != "" || !errors.Is(err, io.EOF) {
				t.Fatalf("after %q: Next() = (%q, %v), want EOF", tc.input, key, err)
			}
		})
	}
}

func TestConfigTopLevelFlagLifecycle(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join(t.TempDir(), "agent")
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	run := func(wantCode int, wantOut, wantErr string, args ...string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, "", args...)
		assertCLIResult(t, code, out, stderr, wantCode, wantOut, wantErr)
	}
	run(2, "", "we: --agent-dir requires a directory\n", "--agent-dir")
	run(2, "", "we: missing config action (try --help)\n", "--no-comments")
	run(2, "", "we: unexpected argument \"extra\" with config flags\n", "--backup", "extra")
	run(2, "", "we: unexpected argument \"extra\" with --genconf\n", "--genconf", "extra")
	yamlFile := filepath.Join(dir, "templates", "settings.yaml")
	jsonFile := filepath.Join(dir, "templates", "settings.json")
	run(0, "config template written: "+yamlFile+"\n", "", "--genconf-yaml="+yamlFile, "--no-comments")
	run(0, "config template written: "+jsonFile+"\n", "", "--genconf-json="+jsonFile, "--no-comments")
	for _, path := range []string{yamlFile, jsonFile} {
		cfg, err := config.LoadFile(path)
		if err != nil || cfg.PermissionMode != "chat" {
			t.Fatalf("generated %s: permission mode %q, error %v", path, cfg.PermissionMode, err)
		}
	}
	for _, flag := range []string{"--genconf-yaml", "--genconf-json"} {
		var stderr bytes.Buffer
		handled, code := handleConfigFlags(IO{Stdout: cliFault{errors.New("output unavailable")}, Stderr: &stderr}, []string{flag})
		if !handled {
			t.Fatalf("%s not handled", flag)
		}
		assertCLIResult(t, code, "", stderr.String(), 1, "", "we: output unavailable\n")
	}
	path := filepath.Join(dir, config.ConfigFileName)
	run(0, "config written: "+path+"\n", "", "--agent-dir", dir, "--mkconf", "--no-comments")
	if got := os.Getenv("WE_AGENT_DIR"); got != dir {
		t.Fatalf("agent dir = %q, want %q", got, dir)
	}
	const original = "permission-mode: ask\n"
	writeCLIFixture(t, path, original)
	run(0, "config updated: "+path+"\n", "", "--updateconf", "--backup", "--no-comments")
	backup, err := os.ReadFile(path + ".bak")
	if err != nil || string(backup) != original {
		t.Fatalf("migration backup = %q, %v", backup, err)
	}
	cfg, err := config.LoadFile(path)
	if err != nil || cfg.PermissionMode != "ask" {
		t.Fatalf("migration mode = %q, %v", cfg.PermissionMode, err)
	}
	run(0, "removed: "+path+"\n", "", "--reset")
	run(0, "config reset: no config files\n", "", "--reset")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reset did not remove config: %v", err)
	}
	path = filepath.Join(dir, config.ConfigJSONName)
	writeCLIFixture(t, path, `{"permission-mode":"ask"}`)
	code, out, stderr := runMainWithIO(t, "", "--showconf")
	var shown struct {
		Mode string `json:"permission-mode"`
	}
	if err := json.Unmarshal([]byte(out), &shown); code != 0 || stderr != "" || err != nil || shown.Mode != "ask" {
		t.Fatalf("--showconf = %d %q %q (decode error %v)", code, out, stderr, err)
	}
}

func TestConfigEditValidatesEditorChanges(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses sh")
	}
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("EDITOR", "sh editor.sh")
	t.Setenv("VISUAL", "")
	t.Chdir(dir)
	path := filepath.Join(dir, "custom.yaml")
	const original = "permission-mode: chat\n"
	writeCLIFixture(t, path, original)
	run := func(wantCode int, wantOut, wantErr string, args ...string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, "", append([]string{"config", "edit"}, args...)...)
		assertCLIResult(t, code, out, stderr, wantCode, wantOut, wantErr)
	}
	missing := filepath.Join(dir, "missing.yaml")
	run(1, "", "we config edit: config file not found: "+missing+" (run we config init)\n", missing)
	run(2, "", "we config edit: unexpected argument \"extra\"\n", "--path", path, "extra")
	writeCLIFixture(t, "editor.sh", "exit 7\n")
	run(1, "", "we config edit: editor failed: exit status 7\n", path)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != original {
		t.Fatalf("failed editor modified file: %q, %v", data, err)
	}
	writeCLIFixture(t, "editor.sh", "printf '%s\\n' 'permission-mode: ask' > \"$1\"\n")
	run(0, "config valid: "+path+"\n", "", "--path", path)
	writeCLIFixture(t, "editor.sh", "printf '%s\\n' 'permission-mode: invalid' > \"$1\"\n")
	code, out, stderr := runMainWithIO(t, "", "config", "edit", path)
	if code != 1 || out != "" || !strings.HasPrefix(stderr, "we config edit: validation failed: ") || !strings.Contains(stderr, "invalid") {
		t.Fatalf("invalid edit = %d, %q, %q", code, out, stderr)
	}
	data, err = os.ReadFile(path)
	if err != nil || string(data) != "permission-mode: invalid\n" {
		t.Fatalf("invalid edit overwritten: %q, %v", data, err)
	}
}

func TestConfigCLIValidationAndRenderingBoundaries(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Chdir(t.TempDir())
	path := filepath.Join(dir, "selected.json")
	const fixture = `{"permission-mode":"ask"}`
	writeCLIFixture(t, path, fixture)
	for _, tc := range []struct {
		args        []string
		code        int
		out, stderr string
	}{
		{[]string{"--path"}, 2, "", "we config: --path requires a value\n"},
		{[]string{"--path", path}, 2, "", "we config: interactive menu requires a TTY; use: we config --path FILE <path> [<value>] or we config <show|validate|reload>\n"},
		{[]string{"validate", "config:permission-mode", "--path", path}, 0, "config: ok (config:permission-mode)\n", ""},
		{[]string{"validate", "config", "--path", path}, 0, "config: ok\n", ""},
		{[]string{"validate", "keys"}, 0, "config: ok (keys)\n", ""},
		{[]string{"validate", "auth"}, 0, "config: ok (auth)\n", ""},
		{[]string{"validate", "first", "extra"}, 2, "", "we config validate: unexpected argument \"extra\"\n"},
		{[]string{"validate", "first", "--path", path}, 2, "", "we config validate: unexpected argument \"first\"\n"},
		{[]string{"show", "first", "extra"}, 2, "", "we config show: unexpected argument \"extra\"\n"},
		{[]string{"show", "first", "--path", path}, 2, "", "we config show: unexpected argument \"first\"\n"},
		{[]string{"show", "--path", path, "--format", "csv"}, 1, "", "we config show: config: unsupported format \"csv\"\n"},
		{[]string{"reload", "extra"}, 2, "", "we config reload: unexpected argument \"extra\"\n"},
		{[]string{"reset"}, 0, "config reset: no config files\n", ""},
	} {
		t.Run(strings.Join(tc.args, "/"), func(t *testing.T) {
			code, out, stderr := runMainWithIO(t, "", append([]string{"config"}, tc.args...)...)
			assertCLIResult(t, code, out, stderr, tc.code, tc.out, tc.stderr)
		})
	}
	code, out, stderr := runMainWithIO(t, "", "config", "show", path)
	var result struct {
		Mode string `json:"permission-mode"`
	}
	if err := json.Unmarshal([]byte(out), &result); code != 0 || stderr != "" || err != nil || result.Mode != "ask" {
		t.Fatalf("show explicit JSON = %d, %q, %q (%v)", code, out, stderr, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != fixture {
		t.Fatalf("config was mutated: %q, %v", data, err)
	}
	var errOut bytes.Buffer
	code = runConfigShow(IO{Stdout: cliFault{errors.New("sink failed")}, Stderr: &errOut}, []string{path})
	assertCLIResult(t, code, "", errOut.String(), 1, "", "we config show: sink failed\n")
}

func TestConfigValueCaptureEditsAndCancelsWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	src := config.NewMenuSource(config.NewService(dir))
	const path = "config:session-dir"
	original, err := src.Get(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		keys      []string
		want      string
		cancelled bool
	}{
		{"edit", []string{"", "é", "猫", "backspace", "!", "enter"}, original + "é!", false},
		{"EOF", []string{"x"}, "", true},
		{"interrupt", []string{"x", "ctrl+c"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := menu.NewSession(config.BuildMenuTree(), src)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Goto(path); err != nil {
				t.Fatal(err)
			}
			view, err := s.Enter()
			if err != nil || !view.Editing {
				t.Fatalf("enter: %+v, %v", view, err)
			}
			ret, cancelled, err := runConfigValueSessionWithKeys(IO{}, s, view, &scriptConfigKeys{keys: tc.keys})
			if ret != tc.want || cancelled != tc.cancelled || err != nil || s.View().Editing {
				t.Fatalf("capture = %q, %v, %v; editing = %v", ret, cancelled, err, s.View().Editing)
			}
		})
	}
	if got, err := src.Get(path); err != nil || got != original {
		t.Fatalf("capture wrote config: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, config.ConfigFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("capture wrote config file: %v", err)
	}
}

// EOF: "td030_config_test.go"
