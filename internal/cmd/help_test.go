// File: "help_test.go"

package cmd

import (
	"strings"
	"testing"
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

func Test_Main_HelpCommandAndSubcommands(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"run", "-h"}, []string{"Usage:", "Flags:", "-model", "-provider"}},
		{[]string{"run", "--h"}, []string{"Usage:", "Flags:", "-session"}},
		{[]string{"run", "-help"}, []string{"Description:", "Environment:", "Examples:", "-api-key", "OPENCODE_API_KEY"}},
		{[]string{"run", "--help"}, []string{"Usage:", "Description:", "Flags:", "Examples:"}},
		{[]string{"help", "run"}, []string{"we run [flags] <prompt...>", "Description:", "Examples:"}},
		{[]string{"config", "--help"}, []string{"we config", "Description:", "Commands:", "provider", "model", "wizard"}},
		{[]string{"config", "-h"}, []string{"Usage:", "Flags:", "-path"}},
		{[]string{"help", "config", "provider"}, []string{"we config provider", "Description:", "-api", "Examples:"}},
		{[]string{"config", "provider", "add", "--help"}, []string{"we config provider", "Description:", "-base-url"}},
		{[]string{"config", "model", "-h"}, []string{"we config model", "Flags:", "-context-window"}},
		{[]string{"config", "wizard", "--help"}, []string{"we config wizard", "Description:", "-api-key-stdin", "Examples:"}},
		{[]string{"models", "--h"}, []string{"we models", "Usage:", "-provider"}},
		{[]string{"models", "--help"}, []string{"we models", "Description:", "Environment:", "Examples:"}},
		{[]string{"auth", "-h"}, []string{"we auth", "Flags:", "-api-key-stdin"}},
		{[]string{"auth", "set", "--help"}, []string{"we auth set", "Description:", "Examples:"}},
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
	t.Setenv("OPENCODE_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	code, out, errOut := runMain(t, "run", "--help")
	if code != 0 || errOut != "" || !strings.Contains(out, "Examples:") {
		t.Errorf("run --help without key: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "config", "model", "--help")
	if code != 0 || errOut != "" || !strings.Contains(out, "default") {
		t.Errorf("config model --help: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_HelpUnknownCommand(t *testing.T) {
	code, out, errOut := runMain(t, "help", "nope")
	if code != 2 || out != "" || !strings.Contains(errOut, "unknown command") {
		t.Errorf("help nope: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "help_test.go"
