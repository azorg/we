// File: "validators_extra.go"

package detect

import (
	"strings"
)

func validUSSSN(s string) bool {
	if len(s) != 11 || s[3] != '-' || s[6] != '-' {
		return false
	}
	if !allDigits(s[:3]) || !allDigits(s[4:6]) || !allDigits(s[7:]) {
		return false
	}
	area := s[:3]
	group := s[4:6]
	serial := s[7:]
	if area == "000" || area == "666" || area[0] == '9' {
		return false
	}
	if group == "00" || serial == "0000" {
		return false
	}
	return true
}

func validUSEIN(s string) bool {
	if len(s) != 10 || s[2] != '-' {
		return false
	}
	if !allDigits(s[:2]) || !allDigits(s[3:]) {
		return false
	}
	if s[:2] == "00" {
		return false
	}
	switch s[:2] {
	case "07", "09", "17", "18", "19", "28", "29", "49", "50", "69", "70", "79", "89", "96", "97":
		return false
	}
	return true
}

func validUSITIN(s string) bool {
	if len(s) != 11 || s[3] != '-' || s[6] != '-' {
		return false
	}
	if !allDigits(s[:3]) || !allDigits(s[4:6]) || !allDigits(s[7:]) {
		return false
	}
	if s[0] != '9' {
		return false
	}
	middle := s[4:6]
	switch {
	case middle >= "50" && middle <= "65":
		return true
	case middle >= "70" && middle <= "88":
		return true
	case middle >= "90" && middle <= "92":
		return true
	case middle >= "94" && middle <= "99":
		return true
	}
	return false
}

func validPhoneNANP(s string) bool {
	d := make([]byte, 0, 11)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			d = append(d, c)
		}
	}
	if len(d) == 11 && d[0] == '1' {
		d = d[1:]
	}
	if len(d) != 10 {
		return false
	}
	if d[0] < '2' || d[0] > '9' || d[3] < '2' || d[3] > '9' {
		return false
	}
	return true
}

func validCNPhone(s string) bool {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "+86") {
		s = strings.TrimLeft(s[3:], " -")
	} else if strings.HasPrefix(s, "86") && len(s) > 11 {
		s = strings.TrimLeft(s[2:], " -")
	}
	if len(s) != 11 || s[0] != '1' || s[1] < '3' || s[1] > '9' {
		return false
	}
	return allDigits(s)
}

func validJPPhone(s string) bool {
	d := make([]byte, 0, 12)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			d = append(d, c)
		}
	}
	if len(d) < 10 || len(d) > 11 || d[0] != '0' {
		return false
	}
	return true
}

func validSerialValue(s string) bool {
	if len(s) < 6 || len(s) > 32 {
		return false
	}
	hasDigit := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			hasDigit = true
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
		case c == '-' || c == '_' || c == '.' || c == '/':
		default:
			return false
		}
	}
	return hasDigit
}

func validRUDriver(s string) bool {
	d := make([]byte, 0, 10)
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			d = append(d, s[i])
		} else if s[i] != ' ' && s[i] != '-' {
			return false
		}
	}
	return len(d) == 10
}

func validOMS(s string) bool {
	if len(s) != 16 {
		return false
	}
	return allDigits(s)
}

func validDigitsN(n int) func(string) bool {
	return func(s string) bool {
		if len(s) != n {
			return false
		}
		return allDigits(s)
	}
}

func validPKIContext(text string, start, end int) bool {
	lo := start - 320
	if lo < 0 {
		lo = 0
	}
	prefix := strings.ToLower(text[lo:start])
	for _, keyword := range []string{
		"subject:", "issuer:", "subject alternative name", "subjectaltname",
		"certificate:", "certificate request", "x509", "openssl", "distinguished name",
		"serial number", "fingerprint", "sha256", "sha1", "signing ca", "key id",
		"certutil", "tls",
	} {
		if strings.Contains(prefix, keyword) {
			return true
		}
	}
	return false
}

func validSANContext(text string, start, end int) bool {
	lo := start - 320
	if lo < 0 {
		lo = 0
	}
	prefix := strings.ToLower(text[lo:start])
	for _, keyword := range []string{
		"subject alternative name", "subjectaltname", "x509v3", "san:",
	} {
		if strings.Contains(prefix, keyword) {
			return true
		}
	}
	return false
}

// EOF: "validators_extra.go"
