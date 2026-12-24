// File: "checksum.go"

package transform

import (
	"strconv"
	"strings"
)

// digitsOnly extracts ASCII digits from s.
func digitsOnly(s string) []int {
	out := make([]int, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			out = append(out, int(s[i]-'0'))
		}
	}
	return out
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ValidINN reports whether s is a 10- or 12-digit Russian INN with a valid
// checksum.
func ValidINN(s string) bool {
	if !allDigits(s) {
		return false
	}
	if len(s) != innDigits10 && len(s) != innDigits12 {
		return false
	}
	d := digitsOnly(s)
	if len(d) == innDigits10 {
		return innCheckDigit(d[:9], innWeights11[:9]) == d[9]
	}
	if innCheckDigit(d[:10], innWeights11[:10]) != d[10] {
		return false
	}
	return innCheckDigit(d[:11], innWeights12[:11]) == d[11]
}

func innCheckDigit(d []int, w []int) int {
	sum := 0
	for i := 0; i < len(d) && i < len(w); i++ {
		sum += d[i] * w[i]
	}
	return sum % 11 % 10
}

// ValidSNILS reports whether s is an 11-digit SNILS number (formatted with
// optional separators) with a valid checksum.
func ValidSNILS(s string) bool {
	d := digitsOnly(s)
	if len(d) != snilsDigits {
		return false
	}
	if len(s) != snilsDigits && !snilsFormatOK(s) {
		return false
	}
	sum := 0
	for i := 0; i < 9; i++ {
		sum += d[i] * (9 - i)
	}
	if sum > snilsModulus {
		sum %= snilsModulus
	}
	if sum == snilsSpecial || sum == snilsModulus {
		sum = 0
	}
	return d[9]*10+d[10] == sum
}

func snilsFormatOK(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= '0' && c <= '9') || c == '-' || c == ' ' {
			continue
		}
		return false
	}
	return true
}

// ValidLuhn reports whether s is a 13-19 digit payment card number with a
// valid Luhn checksum. Spaces and hyphens are ignored.
func ValidLuhn(s string) bool {
	d := digitsOnly(s)
	if len(d) < luhnMinDigits || len(d) > luhnMaxDigits {
		return false
	}
	sum := 0
	double := false
	for i := len(d) - 1; i >= 0; i-- {
		v := d[i]
		if double {
			v *= 2
			if v > luhnDoubleThreshold {
				v -= luhnDoubleThreshold
			}
		}
		sum += v
		double = !double
	}
	return sum%checksumDivisor == 0
}

// ValidIBAN reports whether s is an IBAN with a valid mod-97 checksum and a
// plausible country-specific length.
func ValidIBAN(s string) bool {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) < ibanMinLen || len(s) > ibanMaxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	if s[0] < 'A' || s[0] > 'Z' || s[1] < 'A' || s[1] > 'Z' {
		return false
	}
	if want, ok := ibanLengths[s[:2]]; ok && len(s) != want {
		return false
	}
	return ibanMod97(s[4:]+s[:4]) == 1
}

func ibanMod97(s string) int {
	rem := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			rem = (rem*checksumDivisor + int(c-'0')) % ibanModulus
			continue
		}
		v := int(c-'A') + 10
		rem = (rem*ibanCountryShift + v) % ibanModulus
	}
	return rem
}

func ibanCheckDigits(country, bban string) string {
	rem := ibanMod97(bban + country + "00")
	check := ibanCheckAdjust - rem
	if check < 10 {
		return "0" + strconv.Itoa(check)
	}
	return strconv.Itoa(check)
}

// ValidOGRN reports whether s is a 13-digit OGRN with a valid checksum.
func ValidOGRN(s string) bool {
	if !allDigits(s) || len(s) != ogrnDigits {
		return false
	}
	prefix, err := strconv.ParseUint(s[:12], 10, 64)
	if err != nil {
		return false
	}
	return int(prefix%ogrnModulus%10) == int(s[12]-'0')
}

// ValidOGRNIP reports whether s is a 15-digit OGRNIP with a valid checksum.
func ValidOGRNIP(s string) bool {
	if !allDigits(s) || len(s) != ogrnipDigits {
		return false
	}
	prefix, err := strconv.ParseUint(s[:14], 10, 64)
	if err != nil {
		return false
	}
	return int(prefix%ogrnipModulus%10) == int(s[14]-'0')
}

// ValidBIK reports whether s is a 9-digit Russian BIK ("04" country prefix).
func ValidBIK(s string) bool {
	if !allDigits(s) || len(s) != accountBIKDigits {
		return false
	}
	return strings.HasPrefix(s, bikCountryPrefix)
}

// ValidAccount reports whether s is a 20-digit Russian bank account whose
// control key matches BIK (9 digits). Without a BIK the checksum cannot be
// verified and the function returns false.
func ValidAccount(s, bik string) bool {
	if !allDigits(s) || len(s) != accountDigits || !allDigits(bik) || len(bik) != accountBIKDigits {
		return false
	}
	return accountSum(s, bik)%checksumDivisor == 0
}

// accountChecksumSum returns the weighted sum of the 23-digit string
// "last 3 BIK digits + 20 account digits" with the Bank of Russia
// coefficients 7,1,3.
func accountSum(account, bik string) int {
	var s [accountDigits + 3]byte
	copy(s[:3], bik[len(bik)-3:])
	copy(s[3:], account)
	sum := 0
	for i := 0; i < len(s); i++ {
		sum += int(s[i]-'0') * accountWeights[i]
	}
	return sum
}

// repairAccount recalculates the account control key (position 9) for BIK.
func repairAccount(digits []int, bik string) []int {
	if len(digits) != accountDigits || len(bik) != accountBIKDigits {
		return digits
	}
	sum := 0
	for i := 0; i < accountDigits; i++ {
		if i == accountKeyIndex {
			continue
		}
		sum += digits[i] * accountWeights[i+3]
	}
	for i := 0; i < 3; i++ {
		sum += int(bik[len(bik)-3+i]-'0') * accountWeights[i]
	}
	need := (checksumDivisor - sum%checksumDivisor) % checksumDivisor
	// Position 8 of the account carries weight 3 (mod 10); 3^-1 mod 10 = 7.
	digits[accountKeyIndex] = (need * 7) % checksumDivisor
	return digits
}

// writeDigits writes ASCII digits into the digit positions of s.
func writeDigits(s string, digits []int) string {
	out := []byte(s)
	j := 0
	for i := 0; i < len(out); i++ {
		if out[i] < '0' || out[i] > '9' {
			continue
		}
		if j >= len(digits) {
			break
		}
		// #nosec G115 -- digits[j] is 0..9
		out[i] = byte('0' + digits[j])
		j++
	}
	return string(out)
}

// EOF: "checksum.go"
