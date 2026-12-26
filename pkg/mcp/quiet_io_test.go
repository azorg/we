// File: "quiet_io_test.go"

package mcp

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// failingReader returns an error instead of any payload.
type failingReader struct{}

// Read implements io.Reader and always fails.
func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

// failingResponseWriter returns an error from every write.
type failingResponseWriter struct{}

// Header implements http.ResponseWriter.
func (failingResponseWriter) Header() http.Header { return http.Header{} }

// Write implements http.ResponseWriter and always fails.
func (failingResponseWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// WriteHeader implements http.ResponseWriter.
func (failingResponseWriter) WriteHeader(int) {}

// TestDrainBodyIgnoresReadError is the TD-023 regression for D-022: draining
// an unused response body is best-effort and must not panic or leak the error.
func TestDrainBodyIgnoresReadError(t *testing.T) {
	drainBody(failingReader{})
	drainBody(strings.NewReader("payload"))
}

// TestWriteCallbackQuietIgnoresWriteError is the TD-023 regression for D-022:
// a browser that disconnects while the OAuth callback is written must not
// break the login flow.
func TestWriteCallbackQuietIgnoresWriteError(t *testing.T) {
	writeCallbackQuiet(failingResponseWriter{}, "we: OAuth complete.\n")
}

// EOF: "quiet_io_test.go"
