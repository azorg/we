// File: "ext_sign_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_Main_ExtKeygenSignReviewInstall(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	root := filepath.Join(agent, "ext")
	if code, _, errOut := runMainWithIO(t, "", "ext", "new", "--runtime", "prompt", "--dir", root, "signme"); code != 0 {
		t.Fatalf("ext new: %d %s", code, errOut)
	}
	extDir := filepath.Join(root, "signme")
	keyPrefix := filepath.Join(t.TempDir(), "signer")
	code, out, errOut := runMainWithIO(t, "", "ext", "keygen", "--out", keyPrefix)
	if code != 0 || !strings.Contains(out, "fingerprint:") {
		t.Fatalf("keygen: code=%d out=%q err=%q", code, out, errOut)
	}
	if info, err := os.Stat(keyPrefix + ".key"); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("private key stat: %v %v", info, err)
	}
	packPath := filepath.Join(t.TempDir(), "signme.we-pack")
	code, out, errOut = runMainWithIO(t, "", "ext", "pack", extDir, "--out", packPath, "--sign-key", keyPrefix+".key")
	if code != 0 || !strings.Contains(out, "review-hash: sha256:") || !strings.Contains(out, "signature: untrusted") {
		t.Fatalf("pack signed: code=%d out=%q err=%q", code, out, errOut)
	}
	// Review output is printed even without --yes; install still requires --yes.
	dest1 := filepath.Join(t.TempDir(), "out1")
	code, out, errOut = runMainWithIO(t, "", "ext", "install", packPath, "--dir", dest1)
	if code != 2 || !strings.Contains(out, "review-hash: sha256:") || !strings.Contains(out, "permissions: none declared") || !strings.Contains(errOut, "--yes") {
		t.Fatalf("review install: code=%d out=%q err=%q", code, out, errOut)
	}
	// Review token mismatch is rejected.
	code, _, errOut = runMainWithIO(t, "", "ext", "install", packPath, "--dir", dest1, "--yes", "--review-token", "sha256:deadbeef")
	if code != 2 || !strings.Contains(errOut, "review token") {
		t.Fatalf("bad review token: code=%d err=%q", code, errOut)
	}
	// Trusted key verification.
	token := ""
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "review-hash: sha256:") {
			token = strings.TrimSpace(strings.TrimPrefix(line, "review-hash: "))
			break
		}
	}
	if token == "" {
		t.Fatalf("review hash missing in output: %q", out)
	}
	trusted := filepath.Join(agent, "trusted-keys")
	if err := os.MkdirAll(trusted, 0o755); err != nil {
		t.Fatal(err)
	}
	pub, err := os.ReadFile(keyPrefix + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(trusted, "signer.pub"), pub, 0o644); err != nil {
		t.Fatal(err)
	}
	dest2 := filepath.Join(t.TempDir(), "out2")
	code, out, errOut = runMainWithIO(t, "", "ext", "install", packPath, "--dir", dest2, "--yes", "--review-token", token, "--trusted-keys", trusted)
	if code != 0 || !strings.Contains(out, "extension installed: signme") || !strings.Contains(out, "signature:verified") {
		t.Fatalf("trusted install: code=%d out=%q err=%q", code, out, errOut)
	}
	// Explicit --yes allows an untrusted signing key with warning.
	dest3 := filepath.Join(t.TempDir(), "out3")
	code, out, errOut = runMainWithIO(t, "", "ext", "install", packPath, "--dir", dest3, "--yes", "--trusted-keys", filepath.Join(t.TempDir(), "empty"))
	if code != 0 || !strings.Contains(errOut, "not in trusted-keys") {
		t.Fatalf("untrusted install: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_ExtPackAutoGeneratesSigningKey(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	root := filepath.Join(agent, "ext")
	if code, _, errOut := runMainWithIO(t, "", "ext", "new", "--runtime", "prompt", "--dir", root, "auto-sign"); code != 0 {
		t.Fatalf("ext new: %d %s", code, errOut)
	}
	packPath := filepath.Join(t.TempDir(), "auto.we-pack")
	code, out, errOut := runMainWithIO(t, "", "ext", "pack", filepath.Join(root, "auto-sign"), "--out", packPath, "--sign")
	if code != 0 || !strings.Contains(out, "signature: untrusted") || !strings.Contains(errOut, "generated signing key") {
		t.Fatalf("auto-sign pack: code=%d out=%q err=%q", code, out, errOut)
	}
	keyPath := filepath.Join(agent, "keys", "we-signing.key")
	if info, err := os.Stat(keyPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("auto key stat: %v %v", info, err)
	}
	if _, err := os.Stat(strings.TrimSuffix(keyPath, ".key") + ".pub"); err != nil {
		t.Fatalf("auto pub missing: %v", err)
	}
}

// EOF: "ext_sign_test.go"
