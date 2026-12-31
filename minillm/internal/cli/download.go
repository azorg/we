// File: "download.go"

package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/azorg/we-minillm/internal/modelinfo"
)

// maxRedirects bounds HTTPS redirects during the model download.
const maxRedirects = 5

// downloadTransport overrides the transport of the download HTTP client.
// Tests set it to trust a local HTTPS test server; nil selects the default
// transport.
var downloadTransport http.RoundTripper

// downloadModel downloads m into dir as m.Filename, verifying size and
// SHA-256. An existing valid file is reused unless force is set. Progress goes
// to progress when non-nil.
func downloadModel(ctx context.Context, m modelinfo.Model, dir string, force bool, progress io.Writer) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create model directory: %w", err)
	}
	target := filepath.Join(dir, m.Filename)
	if progress != nil {
		fmt.Fprintf(progress, "%s", downloadBanner(m, target))
	}
	if !force {
		if ok, err := verifyFile(target, m); err == nil && ok {
			if progress != nil {
				fmt.Fprintf(progress, "we-minillm: model already present: %s\n", target)
			}
			return target, nil
		}
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("remove stale model: %w", err)
	}
	tmp, err := os.CreateTemp(dir, m.Filename+".*.part")
	if err != nil {
		return "", fmt.Errorf("create temporary model file: %w", err)
	}
	tmpName := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	client := &http.Client{
		Transport: downloadTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" {
				return errors.New("download redirect is not https")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL, nil)
	if err != nil {
		return "", err
	}
	if req.URL.Scheme != "https" {
		return "", fmt.Errorf("download model: URL scheme %q is not https", req.URL.Scheme)
	}
	req.Header.Set("User-Agent", "we-minillm/"+versionString)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download model: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download model: HTTP %d", resp.StatusCode)
	}
	hash := sha256.New()
	w := io.MultiWriter(tmp, hash)
	buf := make([]byte, 1<<20)
	var written int64
	lastReport := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return "", fmt.Errorf("write model: %w", werr)
			}
			written += int64(n)
			if progress != nil && time.Since(lastReport) > 2*time.Second {
				fmt.Fprintf(progress, "we-minillm: downloaded %.1f / %.1f MB\n", float64(written)/(1<<20), float64(m.Size)/(1<<20))
				lastReport = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", fmt.Errorf("download model: %w", rerr)
		}
	}
	if err := tmp.Sync(); err != nil {
		return "", fmt.Errorf("sync model: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close model: %w", err)
	}
	if written != m.Size {
		return "", fmt.Errorf("model size mismatch: got %d bytes, want %d", written, m.Size)
	}
	got := hex.EncodeToString(hash.Sum(nil))
	if got != m.SHA256 {
		return "", fmt.Errorf("model SHA-256 mismatch: got %s, want %s", got, m.SHA256)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return "", fmt.Errorf("publish model: %w", err)
	}
	success = true
	return target, nil
}

// downloadBanner describes the source, size, digest and destination of a
// model download so the operator can fetch the file manually (for example
// with curl or wget, possibly via a proxy) when the built-in download fails.
func downloadBanner(m modelinfo.Model, target string) string {
	return fmt.Sprintf("we-minillm: model %s, %d bytes, sha256 %s\nwe-minillm: source %s\nwe-minillm: target %s\n",
		m.ID, m.Size, m.SHA256, m.URL, target)
}

// manualDownloadHint returns the manual-download instructions printed when a
// download fails: the URL to fetch, the target path and the expected digest.
func manualDownloadHint(m modelinfo.Model, target string) string {
	return fmt.Sprintf("we-minillm: manual download: fetch %s (for example `curl -L -o %q %q` or `wget -O %q %q`, via a proxy if needed), place the complete file at %s, check `sha256sum %q` equals %s, then run `we-minillm download` again",
		m.URL, target+".part", m.URL, target+".part", m.URL, target, target, m.SHA256)
}

// verifyFile reports whether path exists as a regular file with the expected
// size and digest. Symbolic links and other non-regular files are rejected.
func verifyFile(path string, m modelinfo.Model) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	// #nosec G304 -- model file path is derived from the explicit models directory and fixed filename
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil {
		return false, err
	}
	if !opened.Mode().IsRegular() || opened.Size() != m.Size {
		return false, nil
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return false, err
	}
	return hex.EncodeToString(hash.Sum(nil)) == m.SHA256, nil
}

// EOF: "download.go"
