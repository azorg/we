// File: "secrets.go"

package tools

import (
	"regexp"
)

var secretContentPatterns = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bASIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`),
	regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}\b`),
	regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`),
	regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}\b`),
}

// ContainsSecretContent reports whether data contains a high-confidence secret
// value (private key block, cloud/API token) that must not be read by default
// even when the file name looks harmless (REQ-SEC-035).
func ContainsSecretContent(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	for _, re := range secretContentPatterns {
		if re.Match(data) {
			return true
		}
	}
	return false
}

// EOF: "secrets.go"
