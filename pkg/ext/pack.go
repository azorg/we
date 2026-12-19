// File: "pack.go"

package ext

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Pack writes a .we-pack (tar.gz) with manifest, files and MANIFEST.sha256.
func Pack(dir, outPath string) (string, Manifest, error) {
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
		if strings.HasSuffix(rel, ".we-pack") || strings.HasSuffix(rel, ".tmp") {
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
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", Manifest{}, err
	}
	tmp := outPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", Manifest{}, err
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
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
		data, err := os.ReadFile(path)
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return "", Manifest{}, err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(&manifestLines, "%s  %s\n", hex.EncodeToString(sum[:]), rel)
		info, _ := os.Stat(path)
		mode := int64(0o644)
		if info != nil {
			mode = int64(info.Mode().Perm())
		}
		if err := writeFile(rel, data, mode); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return "", Manifest{}, err
		}
	}
	if err := writeFile("MANIFEST.sha256", []byte(manifestLines.String()), 0o644); err != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", Manifest{}, err
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", Manifest{}, err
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

// Install verifies and extracts a .we-pack into destRoot/<name> without
// executing its contents. Existing destination requires overwrite=true.
func Install(packPath, destRoot string, overwrite bool) (Info, Manifest, error) {
	if strings.TrimSpace(destRoot) == "" {
		return Info{}, Manifest{}, errors.New("ext: destination root is required")
	}
	f, err := os.Open(packPath)
	if err != nil {
		return Info{}, Manifest{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return Info{}, Manifest{}, fmt.Errorf("ext: invalid pack: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	tmpDir, err := os.MkdirTemp(destRoot, ".we-install-*")
	if err != nil {
		if err := os.MkdirAll(destRoot, 0o755); err != nil {
			return Info{}, Manifest{}, err
		}
		tmpDir, err = os.MkdirTemp(destRoot, ".we-install-*")
		if err != nil {
			return Info{}, Manifest{}, err
		}
	}
	defer os.RemoveAll(tmpDir)
	checks := map[string]string{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Info{}, Manifest{}, fmt.Errorf("ext: read pack: %w", err)
		}
		name := filepath.ToSlash(hdr.Name)
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return Info{}, Manifest{}, fmt.Errorf("ext: unsafe path in pack: %q", hdr.Name)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			return Info{}, Manifest{}, fmt.Errorf("ext: unsupported entry type in pack: %s", hdr.Name)
		}
		if name == "MANIFEST.sha256" {
			data, _ := io.ReadAll(io.LimitReader(tr, 1<<20))
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				parts := strings.Fields(line)
				if len(parts) == 2 {
					checks[parts[1]] = parts[0]
				}
			}
			continue
		}
		if err := rejectSecretName(name); err != nil {
			return Info{}, Manifest{}, err
		}
		data, err := io.ReadAll(io.LimitReader(tr, 64<<20))
		if err != nil {
			return Info{}, Manifest{}, err
		}
		sum := sha256.Sum256(data)
		if want, ok := checks[name]; ok && want != hex.EncodeToString(sum[:]) {
			return Info{}, Manifest{}, fmt.Errorf("ext: checksum mismatch for %s", name)
		}
		dest := filepath.Join(tmpDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return Info{}, Manifest{}, err
		}
		mode := os.FileMode(hdr.Mode).Perm()
		if mode == 0 {
			mode = 0o644
		}
		if err := os.WriteFile(dest, data, mode); err != nil {
			return Info{}, Manifest{}, err
		}
	}
	m, ds, err := Lint(tmpDir)
	if err != nil {
		return Info{}, Manifest{}, err
	}
	if len(ds) > 0 {
		return Info{}, Manifest{}, fmt.Errorf("ext: invalid packed manifest: %s", ds[0].Message)
	}
	final := filepath.Join(destRoot, m.Name)
	if _, err := os.Stat(final); err == nil {
		if !overwrite {
			return Info{}, Manifest{}, fmt.Errorf("ext: destination exists: %s (use --overwrite)", final)
		}
		if err := os.RemoveAll(final); err != nil {
			return Info{}, Manifest{}, err
		}
	}
	if err := os.Rename(tmpDir, final); err != nil {
		return Info{}, Manifest{}, err
	}
	tmpDir = ""
	return Info{Name: m.Name, Version: m.Version, Runtime: m.Runtime, Path: final, Valid: true, Entry: m.Entry}, m, nil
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
