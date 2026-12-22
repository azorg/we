// File: "help_test.go"

package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/azorg/we/version"
)

func Test_Main_HelpModesTopLevel(t *testing.T) {
	for _, arg := range []string{"-h", "--h"} {
		code, out, errOut := runMain(t, arg)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: code=%d err=%q", arg, code, errOut)
		}
		if !strings.Contains(out, "Usage:") || !strings.Contains(out, "Flags:") {
			t.Errorf("%s: missing Usage/Flags: %q", arg, out)
		}
		if !strings.Contains(out, "version") {
			t.Errorf("%s: short list missing version flag: %q", arg, out)
		}
		if strings.Contains(out, "Description:") || strings.Contains(out, "Environment:") || strings.Contains(out, "Examples:") {
			t.Errorf("%s: short list must not include full sections: %q", arg, out)
		}
	}
	for _, arg := range []string{"-help", "--help"} {
		code, out, errOut := runMain(t, arg)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: code=%d err=%q", arg, code, errOut)
		}
		for _, want := range []string{"Usage:", "Description:", "Commands:", "Environment:", "Flags:", "Examples:", "WE_AGENT_DIR"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: full help missing %q: %q", arg, want, out)
			}
		}
	}
	code, out, errOut := runMain(t, "help")
	if code != 0 || !strings.Contains(out, "Description:") || !strings.Contains(out, "Examples:") {
		t.Errorf("help: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_FullHelpHeaderTwoLines(t *testing.T) {
	for _, arg := range []string{"-help", "--help", "help"} {
		code, out, errOut := runMain(t, arg)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: code=%d err=%q", arg, code, errOut)
		}
		lines := strings.Split(out, "\n")
		if len(lines) < 4 {
			t.Fatalf("%s: too few lines: %q", arg, out)
		}
		if lines[0] != "We Extend (we) — lightweight local AI coding agent" {
			t.Errorf("%s: product description line = %q", arg, lines[0])
		}
		if lines[1] != "version "+version.BuildInfo() {
			t.Errorf("%s: version line = %q, want %q", arg, lines[1], "version "+version.BuildInfo())
		}
		if lines[2] != "" {
			t.Errorf("%s: third line must be blank, got %q", arg, lines[2])
		}
		if lines[3] != "Usage:" {
			t.Errorf("%s: fourth line = %q, want Usage:", arg, lines[3])
		}
		if strings.Contains(lines[0], "version") {
			t.Errorf("%s: product line must not contain version: %q", arg, lines[0])
		}
		assertHelpLineWidth(t, arg, out, 80)
	}
}

func assertHelpLineWidth(t *testing.T, label, out string, max int) {
	t.Helper()
	for i, line := range strings.Split(out, "\n") {
		if len([]rune(line)) > max {
			t.Errorf("%s: line %d exceeds %d columns (%d): %q", label, i+1, max, len([]rune(line)), line)
		}
	}
}

func Test_Main_SubcommandHelpHeaderTwoLines(t *testing.T) {
	code, out, errOut := runMain(t, "models", "--help")
	if code != 0 || errOut != "" {
		t.Fatalf("config model --help: code=%d err=%q", code, errOut)
	}
	lines := strings.Split(out, "\n")
	if len(lines) < 4 {
		t.Fatalf("too few lines: %q", out)
	}
	if lines[0] != "we "+version.BuildInfo() {
		t.Errorf("version line = %q, want %q", lines[0], "we "+version.BuildInfo())
	}
	if lines[1] != "Manage providers, models, default-model and energy in models.yaml" {
		t.Errorf("summary line = %q", lines[1])
	}
	if lines[2] != "" {
		t.Errorf("third line must be blank, got %q", lines[2])
	}
	if lines[3] != "Usage:" {
		t.Errorf("fourth line = %q, want Usage:", lines[3])
	}
	assertHelpLineWidth(t, "config models --help", out, 80)
}

func TestAllHelpLinesWithin80(t *testing.T) {
	for name := range helpSpecs() {
		var buf bytes.Buffer
		if !printHelp(&buf, name, "full") {
			t.Errorf("printHelp(%q) failed", name)
			continue
		}
		assertHelpLineWidth(t, name+" --help", buf.String(), 80)
	}
}

func Test_Main_HelpCommandAndSubcommands(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"run", "-h"}, []string{"Usage:", "Flags:", "-model", "-provider"}},
		{[]string{"run", "--h"}, []string{"Usage:", "Flags:", "-session"}},
		{[]string{"run", "-help"}, []string{"Description:", "Environment:", "Examples:", "-api-key"}},
		{[]string{"run", "--help"}, []string{"Usage:", "Description:", "Flags:", "Examples:"}},
		{[]string{"help", "run"}, []string{"we run [flags] <prompt...>", "Description:", "Examples:"}},
		{[]string{"config", "--help"}, []string{"we config", "Description:", "Commands:"}},
		{[]string{"config", "-h"}, []string{"Usage:", "Flags:", "-path"}},
		{[]string{"help", "models"}, []string{"we models", "Description:", "Commands:", "add", "Examples:"}},
		{[]string{"models", "add", "--help"}, []string{"we models", "Description:", "-base-url"}},
		{[]string{"models", "-h"}, []string{"we models", "Usage:", "-provider"}},
		{[]string{"models", "--help"}, []string{"we models", "Description:", "Environment:", "Examples:"}},
		{[]string{"keys", "--help"}, []string{"we keys", "Description:", "-defaults"}},
		{[]string{"auth", "-h"}, []string{"we auth", "Usage:", "-api-key-stdin"}},
		{[]string{"auth", "set", "--help"}, []string{"we auth", "Description:", "Examples:"}},
		{[]string{"version", "-h"}, []string{"we version", "Usage:", "Flags:"}},
		{[]string{"version", "--help"}, []string{"we version", "Description:", "Examples:"}},
	}
	for _, tc := range cases {
		code, out, errOut := runMain(t, tc.args...)
		if code != 0 {
			t.Errorf("%v: code=%d err=%q", tc.args, code, errOut)
			continue
		}
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v: missing %q in output:\n%s", tc.args, w, out)
			}
		}
	}
}

func Test_Main_HelpWorksWithoutConfigAndKey(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	code, out, errOut := runMain(t, "run", "--help")
	if code != 0 || errOut != "" || !strings.Contains(out, "Examples:") {
		t.Errorf("run --help without key: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "models", "--help")
	if code != 0 || errOut != "" || !strings.Contains(out, "default-model") {
		t.Errorf("config model --help: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_HelpUnknownCommand(t *testing.T) {
	code, out, errOut := runMain(t, "help", "nope")
	if code != 2 || out != "" || !strings.Contains(errOut, "unknown command") {
		t.Errorf("help nope: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestHelpWrapWide(t *testing.T) {
	var out bytes.Buffer
	printWrappedRow(&out, "界", strings.Repeat("文", 30), DefaultHelpMinAvail+2)
	for i, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.Count(line, "文") > DefaultHelpMinAvail/2 || (i > 0 && !strings.HasPrefix(line, "  ")) {
			t.Fatalf("wide help row: %q", line)
		}
	}
}

// EOF: "help_test.go"
