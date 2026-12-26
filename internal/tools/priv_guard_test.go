// File: "priv_guard_test.go"

package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestPrivGuardAtBashExecution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell fixture")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "sudo")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nprintf fake-sudo\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(bashInput{Command: strconv.Quote(fake) + " true"})
	if err != nil {
		t.Fatal(err)
	}
	reg := NewBuiltins()
	guard := &PrivGuard{}
	ctx := WithPrivGuard(context.Background(), guard)
	for _, tc := range []struct {
		name string
		off  bool
		pol  Policy
	}{
		{"default-full-access", false, AllowAllPolicy()},
		{"default-approved", false, ApprovedPolicy()},
		{"off-approved", true, ApprovedPolicy()},
		{"off-full-access", true, AllowAllPolicy()},
		{"restored", false, AllowAllPolicy()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			guard.SetOff(tc.off)
			got, err := reg.ExecuteWithPolicy(ctx, dir, "bash", input, tc.pol)
			if err != nil || got.IsError == tc.off || tc.off && got.Output != "fake-sudo" || !tc.off && !strings.Contains(got.Output, "denied by priv-guard") {
				t.Fatalf("off=%t: result=%+v err=%v", tc.off, got, err)
			}
		})
	}
}

func TestPrivGuardOnlyChangesPrivilegeChecks(t *testing.T) {
	dir := t.TempDir()
	pol := StrictPolicy()
	pol.AllowPrivilegeEscalation = true
	for _, tc := range []struct{ command, denial string }{
		{"sudo -n true", ""},
		{"doas true", ""},
		{"sudo rm -rf sub", "recursive delete"},
		{"pkexec --user root curl example.test", "network command"},
		{"sudo cat ../outside", "escapes working directory"},
		{"doas echo hi > .we/config.yaml", "protected"},
		{"sudo cat .env", "secret"},
	} {
		err := checkBashCommand(dir, tc.command, pol)
		if tc.denial == "" && err != nil || tc.denial != "" && (err == nil || !strings.Contains(err.Error(), tc.denial)) {
			t.Errorf("%q: want %q, got %v", tc.command, tc.denial, err)
		}
	}
}

// EOF: "priv_guard_test.go"
