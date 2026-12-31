// File: "redact.go"

package idxsvc

import (
	"path"
	"regexp"
	"strings"
)

// redaction patterns hide secret-like values in provider text before it
// reaches CLI, JSON, MCP or an LLM.
var (
	secretPEMRe    = regexp.MustCompile(`-----BEGIN [^-]+-----`)
	secretTokenRe  = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`)
	secretBearerRe = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._\-]{8,}`)
	secretAssignRe = regexp.MustCompile(
		`(?i)\b(password|passwd|secret|token|api[_-]?key|authorization)\b(\s*[:=]\s*)(\S+)`)
)

// RedactText hides secret-like values in untrusted provider text.
func RedactText(s string) string {
	if s == "" {
		return s
	}
	s = secretPEMRe.ReplaceAllString(s, "[redacted private key]")
	s = secretTokenRe.ReplaceAllString(s, "[redacted]")
	s = secretBearerRe.ReplaceAllString(s, "Bearer [redacted]")
	s = secretAssignRe.ReplaceAllString(s, "${1}${2}[redacted]")
	return s
}

// secretFileName reports whether a file name looks like a secret store.
func secretFileName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	switch lower {
	case ".netrc", ".npmrc", ".pypirc":
		return true
	}
	for _, prefix := range []string{".env", "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa", "credentials"} {
		if lower == prefix || strings.HasPrefix(lower, prefix+".") || strings.HasPrefix(lower, prefix+"-") {
			return true
		}
	}
	switch path.Ext(lower) {
	case ".pem", ".key", ".p12", ".pfx", ".kdbx":
		return true
	}
	return false
}

// EOF: "redact.go"
