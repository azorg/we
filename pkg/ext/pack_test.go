// File: "pack_test.go"

package ext

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackInstallRoundTrip(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "packdemo", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	packPath, m, err := Pack(dir, filepath.Join(t.TempDir(), "packdemo.we-pack"))
	if err != nil || m.Name != "packdemo" {
		t.Fatalf("Pack: %v m=%+v", err, m)
	}
	dest := t.TempDir()
	info, _, err := Install(packPath, dest, false)
	if err != nil || !info.Valid {
		t.Fatalf("Install: %v info=%+v", err, info)
	}
	if _, err := os.Stat(filepath.Join(dest, "packdemo", "manifest.yaml")); err != nil {
		t.Errorf("installed manifest missing: %v", err)
	}
	if _, _, err := Install(packPath, dest, false); err == nil {
		t.Errorf("duplicate install without overwrite succeeded")
	}
	if _, _, err := Install(packPath, dest, true); err != nil {
		t.Errorf("overwrite install failed: %v", err)
	}
}

func TestPackRejectsSecrets(t *testing.T) {
	base := t.TempDir()
	dir, _ := New(base, "secretdemo", "prompt")
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("A=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Pack(dir, filepath.Join(t.TempDir(), "x.we-pack")); err == nil || !strings.Contains(err.Error(), "secret-like") {
		t.Errorf("secret file pack error = %v", err)
	}
}

// EOF: "pack_test.go"

func TestPackSignedReviewHashAndTrustedKeys(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "signeddemo", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	priv, pub, fp, err := GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}
	keys := t.TempDir()
	keyDir := t.TempDir()
	privPath := filepath.Join(keyDir, "signer.key")
	pubDir := filepath.Join(keys, "trusted-keys")
	if err := os.MkdirAll(pubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(privPath, priv, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "signer.pub"), pub, 0o644); err != nil {
		t.Fatal(err)
	}
	packPath, m, err := PackSigned(dir, filepath.Join(t.TempDir(), "signed.we-pack"), privPath)
	if err != nil || m.Name != "signeddemo" {
		t.Fatalf("PackSigned: %v m=%+v", err, m)
	}
	m2, meta, err := InspectPack(packPath, pubDir)
	if err != nil || m2.Name != "signeddemo" || !meta.Signed || meta.SignatureStatus != "verified" || meta.SignerFingerprint != fp || len(meta.ReviewHash) != 64 {
		t.Fatalf("InspectPack trusted: m=%+v meta=%+v err=%v", m2, meta, err)
	}
	_, untrusted, err := InspectPack(packPath, t.TempDir())
	if err != nil || untrusted.SignatureStatus != "untrusted" || untrusted.SignerFingerprint != fp {
		t.Fatalf("InspectPack untrusted: meta=%+v err=%v", untrusted, err)
	}
	dest := t.TempDir()
	info, _, instMeta, err := InstallWithOptions(packPath, dest, InstallOptions{TrustedKeysDir: pubDir})
	if err != nil || !info.Valid || instMeta.SignatureStatus != "verified" {
		t.Fatalf("InstallWithOptions: info=%+v meta=%+v err=%v", info, instMeta, err)
	}
}

func rewritePack(t *testing.T, src, dst string, mutate func(string, []byte) []byte) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	gzr, err := gzip.NewReader(in)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gzr.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	gzw := gzip.NewWriter(out)
	tw := tar.NewWriter(gzw)
	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		data = mutate(hdr.Name, data)
		if err := tw.WriteHeader(&tar.Header{Name: hdr.Name, Mode: hdr.Mode, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPackTamperAndInvalidSignatureRejected(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "tamperdemo", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	priv, _, _, _ := GenerateSigningKey()
	keyPath := filepath.Join(t.TempDir(), "k.key")
	if err := os.WriteFile(keyPath, priv, 0o600); err != nil {
		t.Fatal(err)
	}
	orig, _, err := PackSigned(dir, filepath.Join(t.TempDir(), "orig.we-pack"), keyPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := filepath.Join(t.TempDir(), "tampered.we-pack")
	rewritePack(t, orig, tampered, func(name string, data []byte) []byte {
		if name == "prompt.md" {
			return append(data, []byte("tampered\n")...)
		}
		return data
	})
	if _, _, err := InspectPack(tampered, t.TempDir()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("tampered file error = %v", err)
	}
	badSig := filepath.Join(t.TempDir(), "badsig.we-pack")
	rewritePack(t, orig, badSig, func(name string, data []byte) []byte {
		if name == "MANIFEST.sig" {
			return []byte(`{"alg":"ed25519","key":"invalid","sig":"00"}`)
		}
		return data
	})
	if _, _, err := InspectPack(badSig, t.TempDir()); err == nil {
		t.Fatalf("invalid signature accepted")
	}
}
