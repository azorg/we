// File: "const.go"

package redact

// Immutable redaction limits, detector thresholds and validation constants.
const (
	// nonceBytes is the random nonce size for placeholder tokens.
	nonceBytes = 3
	// nonceFallback is used when random nonce generation fails.
	nonceFallback = "000000"
	// maxDecimalDigits fits a uint64 decimal representation.
	maxDecimalDigits = 20
	// maxStreamTokenLen caps the trailing token prefix buffered by StreamDecoder.
	maxStreamTokenLen = 256

	// phoneMinDigits, phoneMaxDigits and ruPhoneDigits bound phone validation.
	phoneMinDigits = 10
	phoneMaxDigits = 15
	ruPhoneDigits  = 11
	// ruPhoneLocalPrefix and ruPhoneIntlPrefix are accepted RU prefixes.
	ruPhoneLocalPrefix = "8"
	ruPhoneIntlPrefix  = "+7"

	// domainTLDMinLen, domainTLDMaxLen and domainLabelMaxLen bound domain checks.
	domainTLDMinLen   = 2
	domainTLDMaxLen   = 24
	domainLabelMaxLen = 63
	// domainContextPrefix is how many bytes before a match are inspected.
	domainContextPrefix = 24

	// luhnMinDigits and luhnMaxDigits bound card numbers.
	luhnMinDigits = 13
	luhnMaxDigits = 19
	// ibanMinLen and ibanMaxLen bound IBAN lengths.
	ibanMinLen = 15
	ibanMaxLen = 34
	// passportDigits is the number of digits in a passport number.
	passportDigits = 10
	// snilsDigits is the number of digits in a SNILS number.
	snilsDigits = 11
	// snilsModulus and snilsSpecial bound the SNILS checksum.
	snilsModulus = 101
	snilsSpecial = 100
	// innDigits10 and innDigits12 are supported INN lengths.
	innDigits10 = 10
	innDigits12 = 12
	// geoLatMin/Max and geoLonMin/Max bound coordinate detection.
	geoLatMin = -90
	geoLatMax = 90
	geoLonMin = -180
	geoLonMax = 180
	// geoMaxFractionDigits bounds the fractional digits of a coordinate pair
	// (float64 artifacts have 15-17 digits and are not coordinates).
	geoMaxFractionDigits = 8
	// checksumDivisor is the decimal radix used by checksum validators.
	checksumDivisor = 10
	// luhnDoubleThreshold is the subtract-nine threshold in Luhn.
	luhnDoubleThreshold = 9
	// ibanModulus and ibanCountryShift define the IBAN remainder check.
	ibanModulus      = 97
	ibanCountryShift = 100
)

// EOF: "const.go"
