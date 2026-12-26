// File: "extension_command_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

func TestExtensionCommandRegistryAndRun(t *testing.T) {
	s := &session{
		cfg:  config.Default(),
		mode: core.PermissionChat,
		opts: Options{WorkDir: t.TempDir(), ExtensionCommands: []ExtensionCommand{{
			Name: "hello", Description: "say hello",
			Run: func(args []string) (string, error) { return "hello:" + strings.Join(args, ","), nil },
		}}},
	}
	if out := s.handleCommand("/hello a b"); out != "hello:a,b" {
		t.Errorf("extension command output = %q", out)
	}
	if spec, ok := s.lookupCommand("/hello"); !ok || !spec.Dynamic {
		t.Errorf("extension command missing from registry: %+v", spec)
	}
	if out := s.handleCommand("/help /hello"); !strings.Contains(out, "extension command") {
		t.Errorf("extension command help = %q", out)
	}
}

// EOF: "extension_command_test.go"
