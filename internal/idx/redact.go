// File: "redact.go"

package idx

import (
	"path/filepath"
	"regexp"
	"strings"
)

// redaction patterns hide secret-like values in query output.
var (
	secretPEMRe    = regexp.MustCompile(`-----BEGIN [^-]+-----`)
	secretTokenRe  = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`)
	secretBearerRe = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._\-]{8,}`)
	secretAssignRe = regexp.MustCompile(
		`(?i)\b(password|passwd|secret|token|api[_-]?key|authorization)\b(\s*[:=]\s*)(\S+)`)
)

// RedactLine hides secret-like values in one output line.
func RedactLine(line string) string {
	line = secretPEMRe.ReplaceAllString(line, "[redacted private key]")
	line = secretTokenRe.ReplaceAllString(line, "[redacted]")
	line = secretBearerRe.ReplaceAllString(line, "Bearer [redacted]")
	line = secretAssignRe.ReplaceAllString(line, "${1}${2}[redacted]")
	return line
}

// secretFileName reports whether a file name looks like a secret store.
func secretFileName(name string) bool {
	lower := strings.ToLower(name)
	switch lower {
	case ".env", ".netrc", "credentials", "credentials.json",
		"id_rsa", "id_ed25519", "id_ecdsa", "id_dsa",
		".npmrc", ".pypirc":
		return true
	}
	if strings.HasPrefix(lower, ".env.") || strings.HasPrefix(lower, "id_rsa.") ||
		strings.HasPrefix(lower, "id_ed25519.") || strings.HasPrefix(lower, "id_ecdsa.") {
		return true
	}
	switch filepath.Ext(lower) {
	case ".pem", ".key", ".p12", ".pfx", ".kdbx":
		return true
	}
	return false
}

// EOF: "redact.go"
