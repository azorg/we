// File: "cli_test.go"

package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we-minillm/internal/modelinfo"
)

// runCLI invokes Main with captured streams and the given arguments
// (without the program name).
func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	argv := append([]string{"we-minillm"}, args...)
	code := Main(argv, IO{
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
	}, "")
	return code, stdout.String(), stderr.String()
}

// TestMainDispatch covers the top-level command dispatcher.
func TestMainDispatch(t *testing.T) {
	t.Run("no args prints usage to stderr", func(t *testing.T) {
		code, stdout, stderr := runCLI(t)
		if code != 2 {
			t.Errorf("code = %d, want 2", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Usage:") {
			t.Errorf("stderr = %q, want usage text", stderr)
		}
	})

	t.Run("empty args slice", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Main(nil, IO{Stdout: &stdout, Stderr: &stderr}, "")
		if code != 2 || !strings.Contains(stderr.String(), "Usage:") {
			t.Errorf("code = %d stderr = %q, want 2 and usage", code, stderr.String())
		}
	})

	for _, arg := range []string{"-h", "--h", "help"} {
		t.Run("help "+arg, func(t *testing.T) {
			code, stdout, stderr := runCLI(t, arg)
			if code != 0 {
				t.Errorf("code = %d, want 0", code)
			}
			if !strings.Contains(stdout, "Usage:") {
				t.Errorf("stdout = %q, want usage text", stdout)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
		})
	}

	t.Run("unknown command", func(t *testing.T) {
		code, stdout, stderr := runCLI(t, "bogus")
		if code != 2 {
			t.Errorf("code = %d, want 2", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, `unknown command "bogus"`) {
			t.Errorf("stderr = %q, want unknown command message", stderr)
		}
		if !strings.Contains(stderr, "Usage:") {
			t.Errorf("stderr = %q, want usage text", stderr)
		}
	})
}

// TestMainVersion checks the version command output and build version wiring.
func TestMainVersion(t *testing.T) {
	old := versionString
	t.Cleanup(func() { versionString = old })
	for _, arg := range []string{"-v", "--version", "version"} {
		var stdout, stderr bytes.Buffer
		code := Main([]string{"we-minillm", arg}, IO{
			Stdin:  strings.NewReader(""),
			Stdout: &stdout,
			Stderr: &stderr,
		}, "9.9.9-test")
		if code != 0 {
			t.Fatalf("version %s code = %d, want 0 (stderr %q)", arg, code, stderr.String())
		}
		if got := stdout.String(); got != "we-minillm 9.9.9-test\n" {
			t.Errorf("version %s stdout = %q, want we-minillm 9.9.9-test", arg, got)
		}
		if stderr.Len() != 0 {
			t.Errorf("version %s stderr = %q, want empty", arg, stderr.String())
		}
	}
	if got := versionString; got != "9.9.9-test" {
		t.Errorf("versionString = %q, want 9.9.9-test", got)
	}
	// An empty build version must not clear the recorded value.
	setVersion("")
	if got := versionString; got != "9.9.9-test" {
		t.Errorf("versionString after empty setVersion = %q, want 9.9.9-test", got)
	}
}

// TestRunServeErrors covers the serve argument and preflight failures.
func TestRunServeErrors(t *testing.T) {
	home := t.TempDir()
	models := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WE_MINILLM_MODEL", "")
	t.Setenv("WE_MINILLM_MODELS_DIR", "")
	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStderr string
	}{
		{
			name:       "bad flag",
			args:       []string{"serve", "-nope"},
			wantCode:   2,
			wantStderr: "we-minillm serve:",
		},
		{
			name:       "extra arg",
			args:       []string{"serve", "extra"},
			wantCode:   2,
			wantStderr: `unexpected argument "extra"`,
		},
		{
			name:       "invalid addr",
			args:       []string{"serve", "-addr", "not-an-address"},
			wantCode:   2,
			wantStderr: "invalid addr",
		},
		{
			name:       "non-loopback addr",
			args:       []string{"serve", "-addr", "0.0.0.0:8080"},
			wantCode:   2,
			wantStderr: "loopback",
		},
		{
			name:       "non-loopback hostname",
			args:       []string{"serve", "-addr", "example.com:8080"},
			wantCode:   2,
			wantStderr: "loopback",
		},
		{
			name:       "missing model file",
			args:       []string{"serve", "-addr", "127.0.0.1:0", "-models-dir", models},
			wantCode:   1,
			wantStderr: "model not found",
		},
		{
			name:       "missing explicit model file",
			args:       []string{"serve", "-addr", "127.0.0.1:0", "-model", filepath.Join(t.TempDir(), "missing.gguf")},
			wantCode:   1,
			wantStderr: "model not found",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(t, tc.args...)
			if code != tc.wantCode {
				t.Fatalf("code = %d, want %d (stdout %q stderr %q)", code, tc.wantCode, stdout, stderr)
			}
			if !strings.Contains(stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want substring %q", stderr, tc.wantStderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
		})
	}
}

// TestRunServeModelDirectoryRejected checks that a directory is not accepted
// as the model file.
func TestRunServeModelDirectoryRejected(t *testing.T) {
	dir := t.TempDir()
	code, _, stderr := runCLI(t, "serve", "-addr", "127.0.0.1:0", "-model", dir)
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if !strings.Contains(stderr, "model not found") {
		t.Errorf("stderr = %q, want model not found", stderr)
	}
}

// TestRunDownloadErrors covers the download argument failures.
func TestRunDownloadErrors(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("WE_MINILLM_MODELS_DIR", "")
	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStderr string
	}{
		{
			name:       "bad flag",
			args:       []string{"download", "-nope"},
			wantCode:   2,
			wantStderr: "we-minillm download:",
		},
		{
			name:       "extra arg",
			args:       []string{"download", "extra"},
			wantCode:   2,
			wantStderr: `unexpected argument "extra"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(t, tc.args...)
			if code != tc.wantCode {
				t.Fatalf("code = %d, want %d (stderr %q)", code, tc.wantCode, stderr)
			}
			if !strings.Contains(stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want substring %q", stderr, tc.wantStderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
		})
	}
}

// TestIsLoopbackHost covers accepted and rejected listen hosts.
func TestIsLoopbackHost(t *testing.T) {
	cases := []struct {
		host string
		want bool
	}{
		{host: "localhost", want: true},
		{host: "LOCALHOST", want: true},
		{host: " localhost ", want: true},
		{host: "127.0.0.1", want: true},
		{host: "127.0.0.2", want: true},
		{host: "::1", want: true},
		{host: "[::1]", want: true},
		{host: "10.0.0.1", want: false},
		{host: "0.0.0.0", want: false},
		{host: "example.com", want: false},
		{host: "", want: false},
		{host: "not-an-ip", want: false},
	}
	for _, tc := range cases {
		if got := isLoopbackHost(tc.host); got != tc.want {
			t.Errorf("isLoopbackHost(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

// TestModelsDir checks flag, environment and home resolution order.
func TestModelsDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WE_MINILLM_MODELS_DIR", "")
	got, err := modelsDir(" /tmp/flag-models ")
	if err != nil {
		t.Fatalf("modelsDir flag: %v", err)
	}
	if got != "/tmp/flag-models" {
		t.Errorf("modelsDir(flag) = %q, want /tmp/flag-models", got)
	}

	t.Setenv("WE_MINILLM_MODELS_DIR", " /tmp/env-models ")
	got, err = modelsDir("")
	if err != nil {
		t.Fatalf("modelsDir env: %v", err)
	}
	if got != "/tmp/env-models" {
		t.Errorf("modelsDir(env) = %q, want /tmp/env-models", got)
	}

	got, err = modelsDir("flag-wins")
	if err != nil {
		t.Fatalf("modelsDir flag precedence: %v", err)
	}
	if got != "flag-wins" {
		t.Errorf("modelsDir(flag precedence) = %q, want flag-wins", got)
	}

	t.Setenv("WE_MINILLM_MODELS_DIR", "")
	got, err = modelsDir("")
	if err != nil {
		t.Fatalf("modelsDir home: %v", err)
	}
	want := filepath.Join(home, ".we", "models")
	if got != want {
		t.Errorf("modelsDir(home) = %q, want %q", got, want)
	}
}

// TestVerifyFile checks size and digest verification of local files.
func TestVerifyFile(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("gguf-test-payload")
	path := filepath.Join(dir, "test.gguf")
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	model := modelinfo.Model{
		Filename: "test.gguf",
		Size:     int64(len(payload)),
		SHA256:   hex.EncodeToString(sum[:]),
	}

	ok, err := verifyFile(path, model)
	if err != nil || !ok {
		t.Fatalf("verifyFile(valid) = %v, %v, want true, nil", ok, err)
	}

	wrongSize := model
	wrongSize.Size = int64(len(payload)) + 1
	ok, err = verifyFile(path, wrongSize)
	if err != nil || ok {
		t.Errorf("verifyFile(wrong size) = %v, %v, want false, nil", ok, err)
	}

	wrongDigest := model
	wrongDigest.SHA256 = strings.Repeat("0", 64)
	ok, err = verifyFile(path, wrongDigest)
	if err != nil || ok {
		t.Errorf("verifyFile(wrong digest) = %v, %v, want false, nil", ok, err)
	}

	ok, err = verifyFile(filepath.Join(dir, "missing.gguf"), model)
	if err == nil || ok {
		t.Errorf("verifyFile(missing) = %v, %v, want false and error", ok, err)
	}

	ok, err = verifyFile(dir, model)
	if err != nil || ok {
		t.Errorf("verifyFile(directory) = %v, %v, want false, nil", ok, err)
	}
}

// testModel builds a model descriptor matching payload.
func testModel(filename, rawURL string, payload []byte) modelinfo.Model {
	sum := sha256.Sum256(payload)
	return modelinfo.Model{
		ID:            "test-model",
		Filename:      filename,
		URL:           rawURL,
		SHA256:        hex.EncodeToString(sum[:]),
		Size:          int64(len(payload)),
		ContextWindow: 2048,
		License:       "Apache-2.0",
	}
}

// assertNoPartFiles verifies that downloadModel left no .part temporary files.
func assertNoPartFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".part") {
			t.Errorf("temporary part file left behind: %s", entry.Name())
		}
	}
}

// useTestTransport routes downloadModel through srv's TLS transport so a local
// HTTPS test server is trusted; restored on cleanup.
func useTestTransport(t *testing.T, srv *httptest.Server) {
	t.Helper()
	prev := downloadTransport
	downloadTransport = srv.Client().Transport
	t.Cleanup(func() { downloadTransport = prev })
}

// payloadServer serves the given payload on every request over HTTPS.
func payloadServer(payload []byte) *httptest.Server {
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
}

// TestDownloadModelSuccess checks a successful verified download.
func TestDownloadModelSuccess(t *testing.T) {
	payload := []byte("GGUF fake payload 0123456789")
	srv := payloadServer(payload)
	defer srv.Close()
	useTestTransport(t, srv)
	dir := t.TempDir()
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)
	var progress bytes.Buffer
	got, err := downloadModel(context.Background(), model, dir, false, &progress)
	if err != nil {
		t.Fatalf("downloadModel: %v", err)
	}
	target := filepath.Join(dir, "test.gguf")
	if got != target {
		t.Errorf("path = %q, want %q", got, target)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if !bytes.Equal(data, payload) {
		t.Errorf("downloaded content = %q, want %q", data, payload)
	}
	if ok, err := verifyFile(target, model); err != nil || !ok {
		t.Errorf("downloaded file does not verify: %v, %v", ok, err)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelSizeMismatch checks rejection of a truncated body.
func TestDownloadModelSizeMismatch(t *testing.T) {
	payload := []byte("short body")
	srv := payloadServer(payload)
	defer srv.Close()
	useTestTransport(t, srv)
	dir := t.TempDir()
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)
	model.Size = int64(len(payload)) + 10
	_, err := downloadModel(context.Background(), model, dir, false, nil)
	if err == nil || !strings.Contains(err.Error(), "model size mismatch") {
		t.Fatalf("err = %v, want model size mismatch", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "test.gguf")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("target file exists after size mismatch: %v", statErr)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelDigestMismatch checks rejection of corrupt content.
func TestDownloadModelDigestMismatch(t *testing.T) {
	payload := []byte("corrupt me")
	srv := payloadServer(payload)
	defer srv.Close()
	useTestTransport(t, srv)
	dir := t.TempDir()
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)
	model.SHA256 = strings.Repeat("a", 64)
	_, err := downloadModel(context.Background(), model, dir, false, nil)
	if err == nil || !strings.Contains(err.Error(), "model SHA-256 mismatch") {
		t.Fatalf("err = %v, want model SHA-256 mismatch", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "test.gguf")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("target file exists after digest mismatch: %v", statErr)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelHTTPError checks non-200 responses.
func TestDownloadModelHTTPError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	useTestTransport(t, srv)
	dir := t.TempDir()
	payload := []byte("never")
	model := testModel("test.gguf", srv.URL+"/missing.gguf", payload)
	_, err := downloadModel(context.Background(), model, dir, false, nil)
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("err = %v, want HTTP 404", err)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelReusesValidFile checks that a valid model is not fetched.
func TestDownloadModelReusesValidFile(t *testing.T) {
	payload := []byte("already present")
	dir := t.TempDir()
	target := filepath.Join(dir, "test.gguf")
	if err := os.WriteFile(target, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	// A loopback port that is not listening: reuse must not touch the network.
	model := testModel("test.gguf", "https://127.0.0.1:1/never.gguf", payload)
	got, err := downloadModel(context.Background(), model, dir, false, nil)
	if err != nil {
		t.Fatalf("downloadModel reuse: %v", err)
	}
	if got != target {
		t.Errorf("path = %q, want %q", got, target)
	}
	data, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, payload) {
		t.Errorf("reused file changed: %q, err %v", data, err)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelForceRedownloads checks that force ignores valid content.
func TestDownloadModelForceRedownloads(t *testing.T) {
	oldPayload := []byte("old content 123")
	newPayload := []byte("new content 456789")
	dir := t.TempDir()
	target := filepath.Join(dir, "test.gguf")
	if err := os.WriteFile(target, oldPayload, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := payloadServer(newPayload)
	defer srv.Close()
	useTestTransport(t, srv)
	model := testModel("test.gguf", srv.URL+"/test.gguf", newPayload)
	got, err := downloadModel(context.Background(), model, dir, true, nil)
	if err != nil {
		t.Fatalf("downloadModel force: %v", err)
	}
	if got != target {
		t.Errorf("path = %q, want %q", got, target)
	}
	data, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, newPayload) {
		t.Errorf("content after force = %q, err %v, want %q", data, err, newPayload)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelReplacesStaleFile checks that an invalid existing file is
// replaced when force is not set.
func TestDownloadModelReplacesStaleFile(t *testing.T) {
	payload := []byte("fresh payload")
	dir := t.TempDir()
	target := filepath.Join(dir, "test.gguf")
	if err := os.WriteFile(target, bytes.Repeat([]byte("x"), len(payload)), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := payloadServer(payload)
	defer srv.Close()
	useTestTransport(t, srv)
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)
	got, err := downloadModel(context.Background(), model, dir, false, nil)
	if err != nil {
		t.Fatalf("downloadModel stale: %v", err)
	}
	if got != target {
		t.Errorf("path = %q, want %q", got, target)
	}
	data, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, payload) {
		t.Errorf("content after replacement = %q, err %v, want %q", data, err, payload)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelRejectsHTTPRedirect checks the HTTPS-only redirect policy.
func TestDownloadModelRejectsHTTPRedirect(t *testing.T) {
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/other.gguf", http.StatusFound)
	}))
	defer redirect.Close()
	useTestTransport(t, redirect)
	dir := t.TempDir()
	payload := []byte("payload")
	model := testModel("test.gguf", redirect.URL+"/test.gguf", payload)
	_, err := downloadModel(context.Background(), model, dir, false, nil)
	if err == nil || !strings.Contains(err.Error(), "redirect is not https") {
		t.Fatalf("err = %v, want redirect is not https", err)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelCreateDirError checks failure to create the model dir.
func TestDownloadModelCreateDirError(t *testing.T) {
	parent := t.TempDir()
	blocked := filepath.Join(parent, "not-a-dir")
	if err := os.WriteFile(blocked, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := []byte("payload")
	model := testModel("test.gguf", "https://127.0.0.1:1/test.gguf", payload)
	_, err := downloadModel(context.Background(), model, blocked, false, nil)
	if err == nil || !strings.Contains(err.Error(), "create model directory") {
		t.Fatalf("err = %v, want create model directory", err)
	}
}

// TestDownloadModelBadURL checks invalid URL rejection.
func TestDownloadModelBadURL(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("payload")
	model := testModel("test.gguf", "://bad-url", payload)
	_, err := downloadModel(context.Background(), model, dir, false, nil)
	if err == nil {
		t.Fatal("downloadModel with bad URL returned nil error")
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelCanceledContext checks that a canceled context aborts the
// download.
func TestDownloadModelCanceledContext(t *testing.T) {
	payload := []byte("payload")
	srv := payloadServer(payload)
	defer srv.Close()
	useTestTransport(t, srv)
	dir := t.TempDir()
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := downloadModel(ctx, model, dir, false, nil)
	if err == nil {
		t.Fatal("downloadModel with canceled context returned nil error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled in chain", err)
	}
	assertNoPartFiles(t, dir)
}

// TestModelsCommand checks the `models` catalog listing.
func TestModelsCommand(t *testing.T) {
	code, stdout, stderr := runCLI(t, "models")
	if code != 0 || stderr != "" {
		t.Fatalf("models: code=%d stderr=%q", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != len(modelinfo.Models()) {
		t.Fatalf("models output has %d lines, want %d: %q", len(lines), len(modelinfo.Models()), stdout)
	}
	first := strings.Split(lines[0], "\t")
	if len(first) != 5 || first[0] != modelinfo.DefaultID || first[4] != "default" {
		t.Errorf("first models line = %q, want default model with 5 fields", lines[0])
	}
	code, _, stderr = runCLI(t, "models", "extra")
	if code != 2 || !strings.Contains(stderr, "unexpected argument") {
		t.Errorf("models extra: code=%d stderr=%q", code, stderr)
	}
}

// TestDownloadUnknownModel checks the download model selection error.
func TestDownloadUnknownModel(t *testing.T) {
	code, _, stderr := runCLI(t, "download", "-model", "nope", "-models-dir", t.TempDir())
	if code != 2 || !strings.Contains(stderr, "unknown model") || !strings.Contains(stderr, modelinfo.DefaultID) {
		t.Errorf("download unknown: code=%d stderr=%q", code, stderr)
	}
}

// TestResolveServeModel checks the served model file selection.
func TestResolveServeModel(t *testing.T) {
	t.Run("explicit path wins and derives id", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "custom.gguf")
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		gotPath, gotID := resolveServeModel(dir, path)
		if gotPath != path || gotID != modelinfo.DefaultID {
			t.Errorf("resolveServeModel = %q/%q, want %q/%q", gotPath, gotID, path, modelinfo.DefaultID)
		}
	})
	t.Run("default catalog file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, modelinfo.Default().Filename)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		gotPath, gotID := resolveServeModel(dir, "")
		if gotPath != path || gotID != modelinfo.DefaultID {
			t.Errorf("resolveServeModel = %q/%q, want %q/%q", gotPath, gotID, path, modelinfo.DefaultID)
		}
	})
	t.Run("larger catalog file when default missing", func(t *testing.T) {
		dir := t.TempDir()
		larger := modelinfo.Models()[1]
		path := filepath.Join(dir, larger.Filename)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		gotPath, gotID := resolveServeModel(dir, "")
		if gotPath != path || gotID != larger.ID {
			t.Errorf("resolveServeModel = %q/%q, want %q/%q", gotPath, gotID, path, larger.ID)
		}
	})
	t.Run("missing", func(t *testing.T) {
		dir := t.TempDir()
		gotPath, gotID := resolveServeModel(dir, "")
		want := filepath.Join(dir, modelinfo.Default().Filename)
		if gotPath != want || gotID != modelinfo.DefaultID {
			t.Errorf("resolveServeModel = %q/%q, want %q/%q", gotPath, gotID, want, modelinfo.DefaultID)
		}
	})
}

// TestRunDownloadModelPrintsSourceTargetAndHint checks that download prints
// the source URL, size, digest and destination on stderr and, on failure,
// the manual download instructions with the same URL and target.
func TestRunDownloadModelPrintsSourceTargetAndHint(t *testing.T) {
	payload := []byte("GGUF fake payload 0123456789")
	srv := payloadServer(payload)
	defer srv.Close()
	useTestTransport(t, srv)
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)

	t.Run("success and reuse", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		code := runDownloadModel(context.Background(), model, dir, false, IO{Stdout: &stdout, Stderr: &stderr})
		if code != 0 {
			t.Fatalf("code = %d, stderr = %q", code, stderr.String())
		}
		target := filepath.Join(dir, model.Filename)
		if !strings.Contains(stdout.String(), "model ready: "+target) {
			t.Errorf("stdout = %q, want model ready path", stdout.String())
		}
		for _, want := range []string{
			"we-minillm: model " + model.ID,
			"we-minillm: source " + model.URL,
			"we-minillm: target " + target,
			model.SHA256,
		} {
			if !strings.Contains(stderr.String(), want) {
				t.Errorf("stderr missing %q:\n%s", want, stderr.String())
			}
		}
		// A second run reuses the valid file and still prints source/target.
		var stdout2, stderr2 bytes.Buffer
		code = runDownloadModel(context.Background(), model, dir, false, IO{Stdout: &stdout2, Stderr: &stderr2})
		if code != 0 || !strings.Contains(stderr2.String(), "model already present: "+target) {
			t.Errorf("reuse: code=%d stderr=%q", code, stderr2.String())
		}
		if !strings.Contains(stderr2.String(), "we-minillm: source "+model.URL) {
			t.Errorf("reuse stderr missing source URL: %q", stderr2.String())
		}
	})

	t.Run("failure prints manual download hint", func(t *testing.T) {
		dir := t.TempDir()
		broken := testModel("broken.gguf", "https://127.0.0.1:1/broken.gguf", payload)
		broken.SHA256 = strings.Repeat("a", 64)
		var stdout, stderr bytes.Buffer
		code := runDownloadModel(context.Background(), broken, dir, false, IO{Stdout: &stdout, Stderr: &stderr})
		if code != 1 {
			t.Fatalf("code = %d, want 1", code)
		}
		if stdout.Len() != 0 {
			t.Errorf("stdout = %q, want empty on failure", stdout.String())
		}
		target := filepath.Join(dir, broken.Filename)
		out := stderr.String()
		for _, want := range []string{
			"we-minillm download: ",
			"we-minillm: manual download:",
			broken.URL,
			target,
			broken.SHA256,
			"curl -L",
			"wget -O",
			"sha256sum",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("failure stderr missing %q:\n%s", want, out)
			}
		}
	})
}

// TestDownloadModelRejectsHTTPURL checks REQ-MINILLM-011 / REQ-MINILLM-050:
// the initial download URL must be https.
func TestDownloadModelRejectsHTTPURL(t *testing.T) {
	payload := []byte("plain http payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	dir := t.TempDir()
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)
	_, err := downloadModel(context.Background(), model, dir, false, nil)
	if err == nil || !strings.Contains(err.Error(), "not https") {
		t.Fatalf("err = %v, want https scheme rejection", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "test.gguf")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("target file exists after http URL rejection: %v", statErr)
	}
	assertNoPartFiles(t, dir)
}

// TestDownloadModelDirPermissions checks REQ-MINILLM-013 / REQ-MINILLM-052:
// the model directory is created 0700, the published file is regular and no
// temporary part file remains.
func TestDownloadModelDirPermissions(t *testing.T) {
	payload := []byte("GGUF permissions payload")
	srv := payloadServer(payload)
	defer srv.Close()
	useTestTransport(t, srv)
	dir := filepath.Join(t.TempDir(), "models")
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)
	got, err := downloadModel(context.Background(), model, dir, false, nil)
	if err != nil {
		t.Fatalf("downloadModel: %v", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatalf("lstat models dir: %v", err)
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Errorf("models dir mode = %v, want directory 0700", info.Mode())
	}
	target := filepath.Join(dir, model.Filename)
	if got != target {
		t.Errorf("path = %q, want %q", got, target)
	}
	fileInfo, err := os.Lstat(target)
	if err != nil {
		t.Fatalf("lstat downloaded file: %v", err)
	}
	if !fileInfo.Mode().IsRegular() {
		t.Errorf("downloaded file mode = %v, want regular file", fileInfo.Mode())
	}
	assertNoPartFiles(t, dir)
}

// TestVerifyFileRejectsSymlink checks REQ-MINILLM-052: symbolic links are not
// accepted as weights even when they point to a regular file with matching
// size and digest.
func TestVerifyFileRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("gguf-symlink-payload")
	realPath := filepath.Join(dir, "real.gguf")
	if err := os.WriteFile(realPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	model := testModel("test.gguf", "https://127.0.0.1:1/test.gguf", payload)

	link := filepath.Join(dir, "link.gguf")
	if err := os.Symlink(realPath, link); err != nil {
		t.Fatal(err)
	}
	if ok, err := verifyFile(link, model); err != nil || ok {
		t.Errorf("verifyFile(symlink to regular) = %v, %v, want false, nil", ok, err)
	}

	dangling := filepath.Join(dir, "dangling.gguf")
	if err := os.Symlink(filepath.Join(dir, "missing.gguf"), dangling); err != nil {
		t.Fatal(err)
	}
	if ok, err := verifyFile(dangling, model); err != nil || ok {
		t.Errorf("verifyFile(dangling symlink) = %v, %v, want false, nil", ok, err)
	}
}

// TestDownloadModelReplacesSymlink checks REQ-MINILLM-052: a symlink at the
// target weight path is replaced by a freshly downloaded regular file instead
// of being reused.
func TestDownloadModelReplacesSymlink(t *testing.T) {
	payload := []byte("gguf replacement payload")
	srv := payloadServer(payload)
	defer srv.Close()
	useTestTransport(t, srv)
	outside := t.TempDir()
	realPath := filepath.Join(outside, "real.gguf")
	if err := os.WriteFile(realPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "test.gguf")
	if err := os.Symlink(realPath, target); err != nil {
		t.Fatal(err)
	}
	model := testModel("test.gguf", srv.URL+"/test.gguf", payload)
	got, err := downloadModel(context.Background(), model, dir, false, nil)
	if err != nil {
		t.Fatalf("downloadModel over symlink: %v", err)
	}
	if got != target {
		t.Errorf("path = %q, want %q", got, target)
	}
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatalf("lstat target: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Errorf("target mode = %v, want regular file (symlink must be replaced)", info.Mode())
	}
	data, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, payload) {
		t.Errorf("target content = %q, err %v, want %q", data, err, payload)
	}
	if outsideData, err := os.ReadFile(realPath); err != nil || !bytes.Equal(outsideData, payload) {
		t.Errorf("outside symlink target changed: %q, err %v", outsideData, err)
	}
	assertNoPartFiles(t, dir)
}

// EOF: "cli_test.go"
