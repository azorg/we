// File: "modelinfo_test.go"

package modelinfo

import (
	"encoding/hex"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestDefaultDescriptor checks that the default compact model descriptor is
// internally consistent and usable for a verified HTTPS download.
func TestDefaultDescriptor(t *testing.T) {
	m := Default()
	if strings.TrimSpace(m.ID) == "" {
		t.Error("ID is empty")
	}
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`).MatchString(m.ID) {
		t.Errorf("ID %q is not a normalized lowercase identifier", m.ID)
	}
	if strings.TrimSpace(m.Filename) == "" {
		t.Error("Filename is empty")
	}
	if filepath.Base(m.Filename) != m.Filename {
		t.Errorf("Filename %q must not contain a directory separator", m.Filename)
	}
	if !strings.HasSuffix(m.Filename, ".gguf") {
		t.Errorf("Filename %q does not end with .gguf", m.Filename)
	}
	if !strings.HasPrefix(m.URL, "https://") {
		t.Errorf("URL %q is not an https URL", m.URL)
	}
	if strings.TrimSpace(strings.TrimPrefix(m.URL, "https://")) == "" {
		t.Errorf("URL %q has no host or path", m.URL)
	}
	if !strings.HasSuffix(m.URL, m.Filename) {
		t.Errorf("URL %q does not end with Filename %q", m.URL, m.Filename)
	}
	if len(m.SHA256) != 64 {
		t.Errorf("SHA256 length = %d, want 64", len(m.SHA256))
	}
	if strings.ToLower(m.SHA256) != m.SHA256 {
		t.Errorf("SHA256 %q must be lowercase hex", m.SHA256)
	}
	if _, err := hex.DecodeString(m.SHA256); err != nil {
		t.Errorf("SHA256 %q is not valid hex: %v", m.SHA256, err)
	}
	if m.Size <= 0 {
		t.Errorf("Size = %d, want > 0", m.Size)
	}
	if m.ContextWindow <= 0 {
		t.Errorf("ContextWindow = %d, want > 0", m.ContextWindow)
	}
	if strings.TrimSpace(m.License) == "" {
		t.Error("License is empty")
	}
	if strings.ContainsAny(m.License, " \t\r\n") {
		t.Errorf("License %q is not a single SPDX identifier", m.License)
	}
}

// TestDefaultReturnsCopy checks that Default returns an independent value on
// every call.
func TestDefaultReturnsCopy(t *testing.T) {
	first := Default()
	second := Default()
	if first != second {
		t.Fatalf("Default() differs between calls: %+v vs %+v", first, second)
	}
	first.ID = "changed"
	if Default().ID == "changed" {
		t.Error("mutating the returned value affected subsequent Default calls")
	}
}

// EOF: "modelinfo_test.go"
