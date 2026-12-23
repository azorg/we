// File: "checksum_extra.go"

package transform

import (
	"strings"
)

// Checksum names for structured identifiers beyond the original set.
const (
	// ChecksumVIN preserves the ISO 3779/3780 VIN check digit.
	ChecksumVIN = "vin"
	// ChecksumCNID preserves the GB 11643-1999 resident ID checksum.
	ChecksumCNID = "cnid"
	// ChecksumUSCC preserves the GB 32100-2015 unified social credit checksum.
	ChecksumUSCC = "uscc"
	// ChecksumUSABA preserves the US ABA routing number checksum.
	ChecksumUSABA = "us_aba"
	// ChecksumJPMyNumber preserves the Japanese My Number check digit.
	ChecksumJPMyNumber = "jp_my_number"
	// ChecksumJPCorporate preserves the Japanese Corporate Number check digit.
	ChecksumJPCorporate = "jp_corp_number"
)

// vinAlphabet is the set of allowed VIN characters (no I, O, Q).
const vinAlphabet = "0123456789ABCDEFGHJKLMNPRSTUVWXYZ"

var vinValues = map[byte]int{
	'0': 0, '1': 1, '2': 2, '3': 3, '4': 4, '5': 5, '6': 6, '7': 7, '8': 8, '9': 9,
	'A': 1, 'B': 2, 'C': 3, 'D': 4, 'E': 5, 'F': 6, 'G': 7, 'H': 8,
	'J': 1, 'K': 2, 'L': 3, 'M': 4, 'N': 5, 'P': 7, 'R': 9,
	'S': 2, 'T': 3, 'U': 4, 'V': 5, 'W': 6, 'X': 7, 'Y': 8, 'Z': 9,
}

var vinWeights = [17]int{8, 7, 6, 5, 4, 3, 2, 10, 0, 9, 8, 7, 6, 5, 4, 3, 2}

// ValidVINFormat reports whether s is a 17-character VIN using the allowed
// alphabet (letters I, O and Q are excluded).
func ValidVINFormat(s string) bool {
	if len(s) != 17 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z')) {
			// Allow lowercase input; normalization is done by the caller.
			c = byte(strings.ToUpper(string(c))[0])
		}
		if !strings.ContainsRune(vinAlphabet, rune(c)) {
			return false
		}
	}
	return true
}

func normalizeVIN(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

func vinCheckChar(s string) (byte, bool) {
	s = normalizeVIN(s)
	if len(s) != 17 {
		return 0, false
	}
	sum := 0
	for i := 0; i < 17; i++ {
		val, ok := vinValues[s[i]]
		if !ok {
			return 0, false
		}
		sum += val * vinWeights[i]
	}
	rem := sum % 11
	if rem == 10 {
		return 'X', true
	}
	return byte('0' + rem), true
}

// ValidVINChecksum reports whether s is a well-formed VIN with a valid ISO
// check digit at position 9.
func ValidVINChecksum(s string) bool {
	s = normalizeVIN(s)
	if !ValidVINFormat(s) {
		return false
	}
	check, ok := vinCheckChar(s)
	return ok && s[8] == check
}

// ValidCNID reports whether s is an 18-character Chinese resident identity
// number with a valid GB 11643-1999 checksum (last character may be X).
func ValidCNID(s string) bool {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != 18 {
		return false
	}
	sum := 0
	weights := [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	for i := 0; i < 17; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		sum += int(s[i]-'0') * weights[i]
	}
	want := "10X98765432"[sum%11]
	return s[17] == want
}

func repairCNID(s string) string {
	if len(s) != 18 {
		return s
	}
	b := []byte(strings.ToUpper(s))
	sum := 0
	weights := [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	for i := 0; i < 17; i++ {
		if b[i] < '0' || b[i] > '9' {
			return s
		}
		sum += int(b[i]-'0') * weights[i]
	}
	b[17] = "10X98765432"[sum%11]
	return string(b)
}

const usccAlphabet = "0123456789ABCDEFGHJKLMNPQRTUWXY"

var usccWeights = [17]int{1, 3, 9, 27, 19, 26, 16, 17, 20, 29, 25, 13, 8, 24, 10, 30, 28}

func usccCheckChar(s string) (byte, bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != 18 {
		return 0, false
	}
	sum := 0
	for i := 0; i < 17; i++ {
		idx := strings.IndexByte(usccAlphabet, s[i])
		if idx < 0 {
			return 0, false
		}
		sum += idx * usccWeights[i]
	}
	return usccAlphabet[(31-sum%31)%31], true
}

// ValidUSCC reports whether s is an 18-character Chinese unified social credit
// code with a valid GB 32100-2015 checksum.
func ValidUSCC(s string) bool {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != 18 {
		return false
	}
	want, ok := usccCheckChar(s)
	return ok && s[17] == want
}

func repairUSCC(s string) string {
	if len(s) != 18 {
		return s
	}
	b := []byte(strings.ToUpper(s))
	want, ok := usccCheckChar(string(b))
	if !ok {
		return s
	}
	b[17] = want
	return string(b)
}

// ValidUSABA reports whether s is a 9-digit US ABA routing number with a
// valid checksum.
func ValidUSABA(s string) bool {
	if !allDigits(s) || len(s) != 9 {
		return false
	}
	d := digitsOnly(s)
	sum := 3*(d[0]+d[3]+d[6]) + 7*(d[1]+d[4]+d[7]) + (d[2] + d[5] + d[8])
	return sum%10 == 0
}

func repairUSABA(s string) string {
	d := digitsOnly(s)
	if len(d) != 9 {
		return s
	}
	base := 3*(d[0]+d[3]+d[6]) + 7*(d[1]+d[4]+d[7]) + (d[2] + d[5])
	d[8] = (10 - base%10) % 10
	return writeDigits(s, d)
}

// ValidJPMyNumber reports whether s is a 12-digit Japanese My Number with a
// valid check digit (final digit).
func ValidJPMyNumber(s string) bool {
	if !allDigits(s) || len(s) != 12 {
		return false
	}
	d := digitsOnly(s)
	weights := [11]int{6, 5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i := 0; i < 11; i++ {
		sum += d[i] * weights[i]
	}
	rem := sum % 11
	check := 0
	if rem > 1 {
		check = 11 - rem
	}
	return d[11] == check
}

func repairJPMyNumber(s string) string {
	d := digitsOnly(s)
	if len(d) != 12 {
		return s
	}
	weights := [11]int{6, 5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i := 0; i < 11; i++ {
		sum += d[i] * weights[i]
	}
	rem := sum % 11
	if rem <= 1 {
		d[11] = 0
	} else {
		d[11] = 11 - rem
	}
	return writeDigits(s, d)
}

// ValidJPCorporateNumber reports whether s is a 13-digit Japanese Corporate
// Number with a valid leading check digit.
func ValidJPCorporateNumber(s string) bool {
	if !allDigits(s) || len(s) != 13 {
		return false
	}
	d := digitsOnly(s)
	sum := 0
	for i := 1; i < 13; i++ {
		weight := 1
		if (13-i)%2 == 0 {
			weight = 2
		}
		sum += d[i] * weight
	}
	check := 9 - sum%9
	return d[0] == check
}

func repairJPCorporateNumber(s string) string {
	d := digitsOnly(s)
	if len(d) != 13 {
		return s
	}
	sum := 0
	for i := 1; i < 13; i++ {
		weight := 1
		if (13-i)%2 == 0 {
			weight = 2
		}
		sum += d[i] * weight
	}
	d[0] = 9 - sum%9
	return writeDigits(s, d)
}

// EOF: "checksum_extra.go"
