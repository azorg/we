// File: "pack.go"

package ext

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PackMeta describes the review hash and signature of a .we-pack.
type PackMeta struct {
	ReviewHash        string `json:"review-hash"`
	Signed            bool   `json:"signed"`
	SignatureStatus   string `json:"signature-status"` // none|verified|untrusted
	SignerFingerprint string `json:"signer-fingerprint,omitempty"`
}

type packSignature struct {
	Alg string `json:"alg"`
	Key string `json:"key"` // base64 PKIX public key
	Sig string `json:"sig"` // hex Ed25519 signature over MANIFEST.sha256
}

// GenerateSigningKey creates an Ed25519 private/public key pair in PEM form
// and returns the SHA-256 fingerprint of the public key.
func GenerateSigningKey() (privPEM, pubPEM []byte, fingerprint string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, "", err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, "", err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, nil, "", err
	}
	privPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	pubPEM = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	return privPEM, pubPEM, PublicKeyFingerprint(pub), nil
}

// PublicKeyFingerprint returns the SHA-256 hex fingerprint of an Ed25519 key.
func PublicKeyFingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])
}

func parsePrivateKeyPEM(data []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("ext: invalid private key PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("ext: parse private key: %w", err)
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("ext: private key is not Ed25519")
	}
	return priv, nil
}

func parsePublicKeyPEM(data []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("ext: invalid public key PEM")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("ext: parse public key: %w", err)
	}
	pub, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("ext: public key is not Ed25519")
	}
	return pub, nil
}

func loadTrustedKeys(dir string) ([]ed25519.PublicKey, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var keys []ed25519.PublicKey
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if !strings.HasSuffix(name, ".pub") && !strings.HasSuffix(name, ".pem") {
			continue
		}
		// #nosec G304 -- pack reads extension files under the validated extension root
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		pub, err := parsePublicKeyPEM(data)
		if err != nil {
			continue
		}
		keys = append(keys, pub)
	}
	return keys, nil
}

func packInternal(dir, outPath, signKeyPath string) (string, Manifest, error) {
	m, ds, err := Lint(dir)
	if err != nil {
		return "", Manifest{}, err
	}
	if len(ds) > 0 {
		return "", Manifest{}, fmt.Errorf("ext: invalid manifest: %s", ds[0].Message)
	}
	if strings.TrimSpace(outPath) == "" {
		outPath = m.Name + "-" + m.Version + ".we-pack"
	}
	var priv ed25519.PrivateKey
	if strings.TrimSpace(signKeyPath) != "" {
		// #nosec G304 -- explicit signing key path from the CLI option
		data, err := os.ReadFile(signKeyPath)
		if err != nil {
			return "", Manifest{}, fmt.Errorf("ext: read signing key: %w", err)
		}
		priv, err = parsePrivateKeyPEM(data)
		if err != nil {
			return "", Manifest{}, err
		}
	}
	var files []string
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == ".we-pack" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasSuffix(rel, ".we-pack") || strings.HasSuffix(rel, ".tmp") || rel == "MANIFEST.sig" {
			return nil
		}
		if err := rejectSecretName(rel); err != nil {
			return err
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return "", Manifest{}, err
	}
	sort.Strings(files)
	// #nosec G301 -- extension pack/install creates destination directories (0755)
	if err := os.MkdirAll(filepath.Dir(outPath), extensionDirPerm); err != nil {
		return "", Manifest{}, err
	}
	// #nosec G304 -- pack creates a temporary output file in the target directory
	f, err := os.CreateTemp(filepath.Dir(outPath), ".we-pack-*.tmp")
	if err != nil {
		return "", Manifest{}, err
	}
	tmp := f.Name()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	cleanupErr := func(err error) (string, Manifest, error) {
		_ = tw.Close()
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", Manifest{}, err
	}
	var manifestLines strings.Builder
	writeFile := func(name string, data []byte, mode int64) error {
		hdr := &tar.Header{Name: name, Mode: mode, Size: int64(len(data)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	for _, rel := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		// #nosec G304 -- pack reads extension files under the validated extension root
		data, err := os.ReadFile(path)
		if err != nil {
			return cleanupErr(err)
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(&manifestLines, "%s  %s\n", hex.EncodeToString(sum[:]), rel)
		info, _ := os.Stat(path)
		mode := int64(extensionFilePerm)
		if info != nil {
			mode = int64(info.Mode().Perm())
		}
		if err := writeFile(rel, data, mode); err != nil {
			return cleanupErr(err)
		}
	}
	manifestBytes := []byte(manifestLines.String())
	if err := writeFile("MANIFEST.sha256", manifestBytes, extensionFilePerm); err != nil {
		return cleanupErr(err)
	}
	if priv != nil {
		pub := priv.Public().(ed25519.PublicKey)
		pubDER, err := x509.MarshalPKIXPublicKey(pub)
		if err != nil {
			return cleanupErr(err)
		}
		sig := ed25519.Sign(priv, manifestBytes)
		meta := packSignature{Alg: "ed25519", Key: base64.StdEncoding.EncodeToString(pubDER), Sig: hex.EncodeToString(sig)}
		data, err := json.Marshal(meta)
		if err != nil {
			return cleanupErr(err)
		}
		data = append(data, '\n')
		if err := writeFile("MANIFEST.sig", data, extensionFilePerm); err != nil {
			return cleanupErr(err)
		}
	}
	if err := tw.Close(); err != nil {
		return cleanupErr(err)
	}
	if err := gz.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", Manifest{}, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", Manifest{}, err
	}
	if err := os.Rename(tmp, outPath); err != nil {
		_ = os.Remove(tmp)
		return "", Manifest{}, err
	}
	return outPath, m, nil
}

// Pack writes a .we-pack (tar.gz) with manifest, files and MANIFEST.sha256.
func Pack(dir, outPath string) (string, Manifest, error) {
	return packInternal(dir, outPath, "")
}

// PackSigned writes a .we-pack and adds MANIFEST.sig signed by the Ed25519
// private key in keyPath.
func PackSigned(dir, outPath, keyPath string) (string, Manifest, error) {
	return packInternal(dir, outPath, keyPath)
}

func readPackEntries(packPath string) (map[string][]byte, map[string]int64, error) {
	// #nosec G304 -- pack path from an explicit CLI argument
	f, err := os.Open(packPath)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, fmt.Errorf("ext: invalid pack: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	entries := map[string][]byte{}
	modes := map[string]int64{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("ext: read pack: %w", err)
		}
		name := filepath.ToSlash(hdr.Name)
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return nil, nil, fmt.Errorf("ext: unsafe path in pack: %q", hdr.Name)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != 0 {
			return nil, nil, fmt.Errorf("ext: unsupported entry type in pack: %s", hdr.Name)
		}
		limit := int64(DefaultMaxPackEntryBytes)
		if name == "MANIFEST.sha256" || name == "MANIFEST.sig" {
			limit = maxPackMetaBytes
		}
		data, err := io.ReadAll(io.LimitReader(tr, limit+1))
		if err != nil {
			return nil, nil, err
		}
		if int64(len(data)) > limit {
			return nil, nil, fmt.Errorf("ext: pack entry too large: %s", name)
		}
		entries[name] = data
		mode := hdr.Mode & 0o777
		if mode == 0 {
			mode = extensionFilePerm
		}
		modes[name] = mode
	}
	return entries, modes, nil
}

func verifyPackEntries(entries map[string][]byte, trustedKeysDir string) (Manifest, PackMeta, error) {
	manifestData, ok := entries["MANIFEST.sha256"]
	if !ok {
		return Manifest{}, PackMeta{}, errors.New("ext: pack missing MANIFEST.sha256")
	}
	checks := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(manifestData)), "\n") {
		parts := strings.Fields(line)
		if len(parts) != 2 {
			continue
		}
		checks[parts[1]] = parts[0]
	}
	for name, data := range entries {
		if name == "MANIFEST.sha256" || name == "MANIFEST.sig" {
			continue
		}
		want, ok := checks[name]
		if !ok {
			return Manifest{}, PackMeta{}, fmt.Errorf("ext: file not listed in MANIFEST.sha256: %s", name)
		}
		sum := sha256.Sum256(data)
		if want != hex.EncodeToString(sum[:]) {
			return Manifest{}, PackMeta{}, fmt.Errorf("ext: checksum mismatch for %s", name)
		}
		delete(checks, name)
	}
	if len(checks) > 0 {
		for name := range checks {
			return Manifest{}, PackMeta{}, fmt.Errorf("ext: MANIFEST.sha256 lists missing file: %s", name)
		}
	}
	sum := sha256.Sum256(manifestData)
	meta := PackMeta{ReviewHash: hex.EncodeToString(sum[:]), SignatureStatus: "none"}
	if sigData, ok := entries["MANIFEST.sig"]; ok {
		meta.Signed = true
		var ps packSignature
		if err := json.Unmarshal(sigData, &ps); err != nil || ps.Alg != "ed25519" {
			return Manifest{}, PackMeta{}, errors.New("ext: invalid MANIFEST.sig format")
		}
		pubDER, err := base64.StdEncoding.DecodeString(ps.Key)
		if err != nil {
			return Manifest{}, PackMeta{}, errors.New("ext: invalid signing key encoding")
		}
		pubAny, err := x509.ParsePKIXPublicKey(pubDER)
		if err != nil {
			return Manifest{}, PackMeta{}, fmt.Errorf("ext: invalid signing key: %w", err)
		}
		pub, ok := pubAny.(ed25519.PublicKey)
		if !ok {
			return Manifest{}, PackMeta{}, errors.New("ext: signing key is not Ed25519")
		}
		sig, err := hex.DecodeString(ps.Sig)
		if err != nil || len(sig) != ed25519.SignatureSize {
			return Manifest{}, PackMeta{}, errors.New("ext: invalid signature encoding")
		}
		if !ed25519.Verify(pub, manifestData, sig) {
			return Manifest{}, PackMeta{}, errors.New("ext: invalid package signature")
		}
		fp := PublicKeyFingerprint(pub)
		meta.SignerFingerprint = fp
		meta.SignatureStatus = "untrusted"
		trusted, err := loadTrustedKeys(trustedKeysDir)
		if err != nil {
			return Manifest{}, PackMeta{}, err
		}
		for _, tk := range trusted {
			if PublicKeyFingerprint(tk) == fp {
				meta.SignatureStatus = "verified"
				break
			}
		}
	}
	name := findExistingName(entries)
	rawManifest, ok := entries[name]
	if !ok {
		return Manifest{}, PackMeta{}, errors.New("ext: pack missing manifest.yaml/json")
	}
	m, err := decodeManifest(name, rawManifest)
	if err != nil {
		return Manifest{}, PackMeta{}, err
	}
	if ds := Validate(m); len(ds) > 0 {
		return Manifest{}, PackMeta{}, fmt.Errorf("ext: invalid packed manifest: %s", ds[0].Message)
	}
	return m, meta, nil
}

func findExistingName(entries map[string][]byte) string {
	for _, n := range []string{ManifestFileName, manifestAltYAMLFile, manifestJSONFile} {
		if _, ok := entries[n]; ok {
			return n
		}
	}
	return "manifest.yaml"
}

// InspectPack verifies pack checksums/signature, parses the manifest, and
// reports the review hash and signature trust status without extracting.
func InspectPack(packPath, trustedKeysDir string) (Manifest, PackMeta, error) {
	entries, _, err := readPackEntries(packPath)
	if err != nil {
		return Manifest{}, PackMeta{}, err
	}
	return verifyPackEntries(entries, trustedKeysDir)
}

// InstallOptions controls pack installation.
type InstallOptions struct {
	Overwrite      bool
	TrustedKeysDir string
}

// InstallWithOptions verifies, extracts and installs a .we-pack without
// executing its contents.
func InstallWithOptions(packPath, destRoot string, opts InstallOptions) (Info, Manifest, PackMeta, error) {
	if strings.TrimSpace(destRoot) == "" {
		return Info{}, Manifest{}, PackMeta{}, errors.New("ext: destination root is required")
	}
	entries, modes, err := readPackEntries(packPath)
	if err != nil {
		return Info{}, Manifest{}, PackMeta{}, err
	}
	m, meta, err := verifyPackEntries(entries, opts.TrustedKeysDir)
	if err != nil {
		return Info{}, Manifest{}, PackMeta{}, err
	}
	// #nosec G301 -- extension pack/install creates destination directories (0755)
	if err := os.MkdirAll(destRoot, extensionDirPerm); err != nil {
		return Info{}, Manifest{}, PackMeta{}, err
	}
	tmpDir, err := os.MkdirTemp(destRoot, ".we-install-*")
	if err != nil {
		return Info{}, Manifest{}, PackMeta{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	for name, data := range entries {
		if name == "MANIFEST.sha256" || name == "MANIFEST.sig" {
			continue
		}
		if err := rejectSecretName(name); err != nil {
			return Info{}, Manifest{}, PackMeta{}, err
		}
		dest := filepath.Join(tmpDir, filepath.FromSlash(name))
		// #nosec G301 -- extension pack/install creates destination directories (0755)
		if err := os.MkdirAll(filepath.Dir(dest), extensionDirPerm); err != nil {
			return Info{}, Manifest{}, PackMeta{}, err
		}
		// #nosec G115 -- tar header mode is masked to 0777 in the modes map
		mode := os.FileMode(modes[name])
		if mode == 0 {
			mode = extensionFilePerm
		}
		if err := os.WriteFile(dest, data, mode); err != nil {
			return Info{}, Manifest{}, PackMeta{}, err
		}
	}
	if _, ds, err := Lint(tmpDir); err != nil {
		return Info{}, Manifest{}, PackMeta{}, err
	} else if len(ds) > 0 {
		return Info{}, Manifest{}, PackMeta{}, fmt.Errorf("ext: invalid unpacked manifest: %s", ds[0].Message)
	}
	final := filepath.Join(destRoot, m.Name)
	if _, err := os.Stat(final); err == nil {
		if !opts.Overwrite {
			return Info{}, Manifest{}, PackMeta{}, fmt.Errorf("ext: destination exists: %s (use --overwrite)", final)
		}
		if err := os.RemoveAll(final); err != nil {
			return Info{}, Manifest{}, PackMeta{}, err
		}
	}
	if err := os.Rename(tmpDir, final); err != nil {
		return Info{}, Manifest{}, PackMeta{}, err
	}
	return Info{Name: m.Name, Version: m.Version, Runtime: m.Runtime, Path: final, Valid: true, Entry: m.Entry}, m, meta, nil
}

// Install verifies and extracts a .we-pack into destRoot/<name> without
// executing its contents. Existing destination requires overwrite=true.
func Install(packPath, destRoot string, overwrite bool) (Info, Manifest, error) {
	info, m, _, err := InstallWithOptions(packPath, destRoot, InstallOptions{Overwrite: overwrite})
	return info, m, err
}

func rejectSecretName(rel string) error {
	base := strings.ToLower(filepath.Base(rel))
	if base == ".env" || strings.HasPrefix(base, ".env.") && base != ".env.example" ||
		strings.HasSuffix(base, ".key") || strings.HasSuffix(base, ".pem") || base == "auth.json" || base == "auth.yaml" {
		return fmt.Errorf("ext: secret-like file is forbidden in extension: %s", rel)
	}
	return nil
}

// EOF: "pack.go"
