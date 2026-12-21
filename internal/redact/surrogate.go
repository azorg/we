// File: "surrogate.go"

package redact

import (
	"fmt"
	"strings"
)

// surrogateFor returns a unique format-preserving reversible substitution for
// value when redaction.style is "surrogate". Empty means use an opaque token.
func surrogateFor(value, kind string, seq int) string {
	switch kind {
	case "PHONE", "SNILS", "INN", "CARD", "BANK", "PASSPORT", "GEO":
		if hasDigit(value) {
			return digitsSurrogate(value, seq)
		}
	case "EMAIL":
		return fmt.Sprintf("redacted-%d@redacted.invalid", seq)
	case "URL":
		scheme := "https"
		if idx := strings.Index(value, "://"); idx > 0 {
			scheme = strings.ToLower(value[:idx])
		}
		return fmt.Sprintf("%s://redacted-%d.invalid/redacted", scheme, seq)
	case "DOMAIN":
		return fmt.Sprintf("redacted-%d.invalid", seq)
	case "PATH":
		switch {
		case strings.HasPrefix(value, `\\`):
			return fmt.Sprintf(`\\redacted-%d\path`, seq)
		case len(value) >= 3 && value[1] == ':' && (value[2] == '\\' || value[2] == '/'):
			sep := `\`
			if value[2] == '/' {
				sep = "/"
			}
			return strings.ToUpper(value[:1]) + ":" + sep + fmt.Sprintf("redacted-%d", seq) + sep + "path"
		case strings.HasPrefix(value, "~/"):
			return fmt.Sprintf("~/redacted-%d/path", seq)
		default:
			return fmt.Sprintf("/redacted-%d/path", seq)
		}
	case "FIO":
		return "Фамилия" + lettersSuffix(seq) + " Тестовый Тестович"
	case "ADDRESS":
		return fmt.Sprintf("ул. Редактированная, д. %d", seq)
	case "USER":
		return fmt.Sprintf("@redacted_user_%d", seq)
	case "LOGIN":
		return fmt.Sprintf("redacted_user_%d", seq)
	case "PASSWORD":
		return fmt.Sprintf("RedactedPassword%d", seq)
	case "SECRET", "PRIVATE_KEY", "MARKED", "CUSTOM":
		return fmt.Sprintf("REDACTED_%s_%d", kind, seq)
	}
	return ""
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

// digitsSurrogate preserves punctuation/spacing/letter prefix shape while
// replacing every digit with zeros and encoding seq in the trailing digits.
func digitsSurrogate(value string, seq int) string {
	var b strings.Builder
	positions := make([]int, 0)
	var out []byte
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= '0' && c <= '9' {
			positions = append(positions, len(out))
			out = append(out, '0')
		} else {
			out = append(out, c)
		}
	}
	if len(positions) == 0 {
		return value
	}
	digits := itoa(seq)
	if len(digits) > len(positions) {
		digits = digits[len(digits)-len(positions):]
	}
	for i, d := range []byte(digits) {
		pos := positions[len(positions)-len(digits)+i]
		out[pos] = d
	}
	b.Write(out)
	return b.String()
}

func lettersSuffix(seq int) string {
	if seq <= 0 {
		return "А"
	}
	letters := "АБВГДЕЖЗИКЛМНОПРСТУФХЦЧШЩЭЮЯ"
	var b strings.Builder
	for seq > 0 {
		seq--
		b.WriteByte(letters[seq%len(letters)])
		seq /= len(letters)
	}
	runes := []rune(b.String())
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

// EOF: "surrogate.go"
