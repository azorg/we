// File: "cli_boundary_test.go"

package redactcli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/redact"
)

func TestParseArgsKeepsLiteralOperandsAndNormalizesOverrides(t *testing.T) {
	args := []string{
		"restore", "--strict", "--output=result.txt", "--dictionary", "map.dat", "--dict-format= JSON ",
		"--config=config.yaml", "--agent-dir", "settings", "--workdir=project",
		"--render", "--no-color", "--width=0", "--mermaid=off",
		"--style=placeholder", "--entities= EMAIL, ,PHONE ", "--allow=keep me",
		"--tag=alpha= old ", "--tag=alpha= label ", "--tag=beta= location ",
		"--markers", "--marker-prefix=<<", "--marker-close=>>", "--marker-escape=!",
		"--", "--strict", "-", "mask",
	}
	markers, prefix, closeSeq, escape := true, "<<", ">>", "!"
	want := options{
		mode: "restore", explicitMode: true, strict: true,
		files: []string{"--strict", "-", "mask"}, output: "result.txt", dictionary: "map.dat", dictFormat: "json",
		configPath: "config.yaml", agentDir: "settings", workDir: "project",
		render: true, color: "never", colorSet: true, noColor: true, widthSet: true,
		mermaid: "off", mermaidSet: true, style: "placeholder", styleSet: true,
		entities: []string{"EMAIL", "PHONE"}, entitiesSet: true, allow: []string{"keep me"},
		tags:    map[string]string{"alpha": "LABEL", "beta": "LOCATION"},
		markers: &markers, markerPrefix: &prefix, markerClose: &closeSeq, markerEscape: &escape,
	}
	got, err := parseArgs(args)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("parseArgs = %+v, %v; want %+v", got, err, want)
	}

	got, err = parseArgs([]string{"-Cproject", "-d=map.yaml", "-oresult.txt", "-w=24", "--render", "input.md"})
	want = options{
		mode: "render", workDir: "project", dictionary: "map.yaml", output: "result.txt", width: 24, widthSet: true,
		render: true, color: "auto", mermaid: "final", tags: map[string]string{}, files: []string{"input.md"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("short attached options = %+v, %v; want %+v", got, err, want)
	}
}

func TestMainRejectsInvalidArgumentsWithoutWriting(t *testing.T) {
	dir := isolateEnv(t)
	dict, output := filepath.Join(dir, "map.yaml"), filepath.Join(dir, "out.txt")
	t.Setenv("WE_REDACT_DICTIONARY", dict)
	for _, tc := range []struct {
		arg  []string
		want string
	}{
		{[]string{"--tag"}, "option --tag requires a value"},
		{[]string{"--tag=alpha"}, "invalid --tag (use VALUE=KIND)"},
		{[]string{"--tag=alpha= "}, "invalid --tag (use VALUE=KIND)"},
		{[]string{"--allow="}, "--allow requires a non-empty value"},
		{[]string{"--marker-prefix="}, "--marker-prefix requires a non-empty value"},
		{[]string{"--marker-close="}, "--marker-close requires a non-empty value"},
		{[]string{"--marker-escape="}, "--marker-escape requires a non-empty value"},
		{[]string{"--style=unknown"}, "invalid style (use surrogate|placeholder)"},
		{[]string{"--dict-format=xml"}, "invalid --dict-format (use yaml|json)"},
		{[]string{"--color=blue"}, "invalid --color (use auto|always|never)"},
		{[]string{"--width=-1"}, "invalid --width (use a non-negative integer)"},
		{[]string{"-wbad"}, "invalid --width (use a non-negative integer)"},
		{[]string{"--mermaid=unknown"}, "invalid --mermaid (use off|final|streaming)"},
		{[]string{"-d"}, "option -d requires a value"},
		{[]string{"-Z"}, "unknown option -Z"},
		{[]string{"--strict"}, "--strict is only valid with restore"},
		{[]string{"help", "mask", "restore"}, "help accepts at most one command"},
		{[]string{"version", "file.txt"}, "version accepts no operands"},
	} {
		t.Run(strings.Join(tc.arg, " "), func(t *testing.T) {
			args := append([]string{"-o", output}, tc.arg...)
			got := runCLI(t, "input must not be emitted", args...)
			if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, tc.want) {
				t.Fatalf("invalid arguments: %+v; want exit 2, empty output and diagnostic %q", got, tc.want)
			}
			for _, path := range []string{dict, output} {
				if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("invalid arguments created %s: %v", path, err)
				}
			}
		})
	}
}

func TestApplyOptionsMergesTagsAndAllowlistWithoutChangingConfig(t *testing.T) {
	isolateEnv(t)
	wd := t.TempDir()
	t.Chdir(wd)
	cfg := config.Config{Redaction: config.RedactionConfig{
		Policy: "send", Style: "surrogate", Entities: []string{"PHONE"},
		Allowlist: []string{"from config"}, Tags: map[string]string{"shared": "OLD", "untouched": "LABEL"},
	}}
	opts, err := parseArgs([]string{"mask", "--tag=shared=label", "--tag=new=label", "--allow=from flag",
		"--entities=EMAIL", "--style=placeholder", "--no-markers", "--marker-escape=!"})
	if err != nil {
		t.Fatal(err)
	}
	want := redact.Options{
		Enabled: true, Workspace: wd, Policy: redact.PolicyMask, Style: "placeholder", Entities: []string{"EMAIL"},
		Allowlist: []string{"from config", "from flag"}, Tags: map[string]string{"shared": "LABEL", "untouched": "LABEL", "new": "LABEL"},
		Markers: &redact.Markers{Prefix: config.DefaultRedactionMarkerPrefix, AsIsPrefix: config.DefaultRedactionMarkerAsIsPrefix, Close: config.DefaultRedactionMarkerClose, Escape: "!"},
	}
	got := applyOptions(cfg, opts)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("merged options = %#v (markers %+v), want %#v (markers %+v)", got, got.Markers, want, want.Markers)
	}
	got.Tags["untouched"] = "CHANGED"
	got.Allowlist[0] = "changed"
	got.Entities[0] = "URL"
	if !reflect.DeepEqual(cfg.Redaction.Tags, map[string]string{"shared": "OLD", "untouched": "LABEL"}) ||
		!reflect.DeepEqual(cfg.Redaction.Allowlist, []string{"from config"}) ||
		!reflect.DeepEqual(cfg.Redaction.Entities, []string{"PHONE"}) || cfg.Redaction.Policy != "send" ||
		cfg.Redaction.Style != "surrogate" || cfg.Redaction.Markers != nil || opts.entities[0] != "EMAIL" {
		t.Fatalf("merged options changed their inputs: config=%+v flags=%+v", cfg.Redaction, opts)
	}
}

func TestMainIOFailuresPreserveExistingDictionary(t *testing.T) {
	dir := isolateEnv(t)
	dict := filepath.Join(dir, "map.yaml")
	const original = "version: 1\nstyle: placeholder\nentries: []\n"
	if err := os.WriteFile(dict, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_REDACT_DICTIONARY", " "+dict+" ")
	blocker := filepath.Join(dir, "regular-file")
	if err := os.WriteFile(blocker, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"mask directory input", []string{"mask", dir}, "is a directory"},
		{"restore missing input", []string{"restore", filepath.Join(dir, "missing")}, "cannot open input"},
		{"render missing input", []string{"--render", filepath.Join(dir, "missing")}, "cannot open input"},
		{"mask output", []string{"mask", "-o", filepath.Join(blocker, "out")}, "cannot create output directory"},
		{"restore output", []string{"restore", "-o", dir}, "target must be a regular file"},
		{"render output", []string{"--render", "-o", dir}, "target must be a regular file"},
		{"dictionary as input", []string{"mask", dict}, "dictionary must not overwrite an input file"},
		{"missing working directory", []string{"-C", filepath.Join(dir, "missing")}, "cannot change working directory"},
		{"configuration directory", []string{"--config", dir}, "configuration path is a directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runCLI(t, "plain input\n", tc.args...)
			if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, tc.want) {
				t.Fatalf("failed invocation = %+v; want exit 2, empty output and diagnostic %q", got, tc.want)
			}
			for path, want := range map[string]string{dict: original, blocker: "keep"} {
				if data, err := os.ReadFile(path); err != nil || string(data) != want {
					t.Fatalf("existing file %s changed: %q, %v; want %q", path, data, err, want)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 2 || entries[0].Name() != "map.yaml" || entries[1].Name() != "regular-file" {
				t.Fatalf("unexpected output or temporary files: %v, %v", entries, err)
			}
		})
	}
}

func TestReadLimitAtBoundaryAndOnReadFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    io.Reader
		max  int64
		want []byte
		err  error
	}{
		{"exact limit", strings.NewReader("abc"), 3, []byte("abc"), nil},
		{"one over", strings.NewReader("abcd"), 3, nil, errLimitExceeded},
		{"negative limit", strings.NewReader("a"), -1, nil, errLimitExceeded},
		{"read error after partial data", io.MultiReader(strings.NewReader("ab"), failingCLIStream{}), 3, nil, io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readLimit(tc.r, tc.max)
			if !reflect.DeepEqual(got, tc.want) || !errors.Is(err, tc.err) {
				t.Fatalf("readLimit = %q, %v; want %q, %v", got, err, tc.want, tc.err)
			}
		})
	}
	if got, err := readLimit(nil, 3); got != nil || err == nil || err.Error() != "empty input stream" {
		t.Fatalf("nil reader = %q, %v; want nil and empty input diagnostic", got, err)
	}
}

type failingCLIStream struct{}

func (failingCLIStream) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func (failingCLIStream) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestMainReportsStreamErrorsWithoutUpdatingDictionary(t *testing.T) {
	dict := filepath.Join(isolateEnv(t), "map.yaml")
	for _, tc := range []struct {
		name string
		in   io.Reader
		out  io.Writer
		args []string
		want string
	}{
		{"stdin", failingCLIStream{}, &bytes.Buffer{}, nil, "unexpected EOF"},
		{"stdin operand", failingCLIStream{}, &bytes.Buffer{}, []string{"-"}, "cannot read input -"},
		{"stdout", strings.NewReader("plain text\n"), failingCLIStream{}, nil, "cannot write output"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			args := append([]string{"redact", "mask", "-d", dict}, tc.args...)
			if code := Main(args, IO{Stdin: tc.in, Stdout: tc.out, Stderr: &stderr}); code != 2 || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stream error: exit=%d stderr=%q, want exit 2 and %q", code, &stderr, tc.want)
			}
			if out, ok := tc.out.(*bytes.Buffer); ok && out.Len() != 0 {
				t.Fatalf("failed input produced stdout: %q", out)
			}
			if _, err := os.Lstat(dict); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("stream error created dictionary: %v", err)
			}
		})
	}
}

func TestParseArgsAcceptsSingleDashLongOptions(t *testing.T) {
	single := []string{
		"restore", "-strict", "-output=result.txt", "-dictionary", "map.dat", "-dict-format= JSON ",
		"-config=config.yaml", "-agent-dir", "settings", "-workdir=project",
		"-render", "-no-color", "-width=0", "-mermaid=off",
		"-style=placeholder", "-entities= EMAIL, ,PHONE ", "-allow=keep me",
		"-tag=alpha= old ", "-tag=alpha= label ", "-tag=beta= location ",
		"-markers", "-marker-prefix=<<", "-marker-close=>>", "-marker-escape=!",
		"--", "--strict", "-", "mask",
	}
	doubled := append([]string(nil), single...)
	for i, arg := range doubled {
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && len(arg) > 2 {
			doubled[i] = "-" + arg
		}
	}
	got, err := parseArgs(single)
	if err != nil {
		t.Fatalf("single-dash parseArgs: %v", err)
	}
	want, err := parseArgs(doubled)
	if err != nil {
		t.Fatalf("double-dash parseArgs: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("single-dash options = %+v, want double-dash %+v", got, want)
	}
}

// EOF: "cli_boundary_test.go"
