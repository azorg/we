// File: "const.go"

package transform

// Fixed limits, algorithm tables and format constants.
const (
	// MaxCharSetRunes bounds the number of runes a parsed character class
	// may enumerate (protects against huge Unicode ranges).
	MaxCharSetRunes = 4096
	// MaxAttempts bounds retries when a generated value equals the source or
	// a forbidden value.
	MaxAttempts = 16
	// MaxTextWindow bounds how many bytes before the value are inspected for
	// contextual checksum inputs (for example a nearby BIK).
	MaxTextWindow = 512
	// MaxExternalContext bounds how many bytes after the value are inspected.
	MaxExternalContext = 128
	// MaxPathSegments bounds generated path segments.
	MaxPathSegments = 256
	// MaxURLSegments bounds generated URL path segments.
	MaxURLSegments = 256
	// MaxPEMBytes bounds a generated PEM body pass.
	MaxPEMBytes = 64 << 10
	// MaxInputValue bounds an input value handled by a rule.
	MaxInputValue = 4096

	// maxDecimalDigits fits a uint64 decimal representation.
	maxDecimalDigits = 20
	// maxTextRunes bounds a value passed to character-class substitution.
	maxTextRunes = 4096

	// innDigits10 and innDigits12 are the supported INN lengths.
	innDigits10 = 10
	innDigits12 = 12
	// snilsDigits is the number of digits in a SNILS number.
	snilsDigits = 11
	// ogrnDigits and ogrnipDigits are the OGRN lengths.
	ogrnDigits   = 13
	ogrnipDigits = 15
	// snilsModulus and snilsSpecial bound the SNILS checksum.
	snilsModulus = 101
	snilsSpecial = 100
	// checksumDivisor is the decimal radix used by checksum validators.
	checksumDivisor = 10
	// luhnDoubleThreshold is the subtract-nine threshold in Luhn.
	luhnDoubleThreshold = 9
	// luhnMinDigits and luhnMaxDigits bound card numbers.
	luhnMinDigits = 13
	luhnMaxDigits = 19
	// ibanMinLen and ibanMaxLen bound IBAN lengths.
	ibanMinLen = 15
	ibanMaxLen = 34
	// ibanModulus and ibanCountryShift define the IBAN remainder check.
	ibanModulus      = 97
	ibanCountryShift = 100
	// ibanCheckAdjust is the constant used to derive IBAN check digits.
	ibanCheckAdjust = 98
	// ogrnModulus and ogrnipModulus are OGRN/OGRNIP check moduli.
	ogrnModulus   = 11
	ogrnipModulus = 13
	// accountDigits is the Russian bank account length.
	accountDigits = 20
	// accountBIKDigits is the length of a Russian BIK.
	accountBIKDigits = 9
	// accountKeyIndex is the zero-based position of the account control key.
	accountKeyIndex = 8
	// bikCountryPrefix is the Russian BIK country prefix.
	bikCountryPrefix = "04"
	// geoLatMin/Max and geoLonMin/Max bound geographic coordinates.
	geoLatMin = -90.0
	geoLatMax = 90.0
	geoLonMin = -180.0
	geoLonMax = 180.0
	// geoMaxFractionDigits bounds decimal coordinate precision.
	geoMaxFractionDigits = 8
	// geoMinFractionDigits bounds decimal coordinate precision.
	geoMinFractionDigits = 4
	// uuidHexLen is the number of hex digits in a UUID.
	uuidHexLen = 32
)

// weights of the Russian INN checksum.
var (
	innWeights11   = [10]int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	innWeights12   = [11]int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	accountWeights = [23]int{7, 1, 3, 7, 1, 3, 7, 1, 3, 7, 1, 3, 7, 1, 3, 7, 1, 3, 7, 1, 3, 7, 1}
)

// ibanLengths maps ISO country codes to their IBAN length from the SWIFT
// IBAN Registry. Unknown countries are still checked by mod-97 and range
// length.
var ibanLengths = map[string]int{
	"AD": 24, "AE": 23, "AL": 28, "AT": 20, "AZ": 28, "BA": 20, "BE": 16,
	"BG": 22, "BH": 22, "BI": 27, "BR": 29, "BY": 28, "CH": 21, "CR": 22,
	"CY": 28, "CZ": 24, "DE": 22, "DJ": 27, "DK": 18, "DO": 28, "EE": 20,
	"EG": 29, "ES": 24, "FI": 18, "FO": 18, "FR": 27, "GB": 22, "GE": 22,
	"GI": 23, "GL": 18, "GR": 27, "GT": 28, "HR": 21, "HU": 28, "IE": 22,
	"IL": 23, "IQ": 23, "IS": 26, "IT": 27, "JO": 30, "KW": 30, "KZ": 20,
	"LB": 28, "LC": 32, "LI": 21, "LT": 20, "LU": 20, "LV": 21, "LY": 25,
	"MC": 27, "MD": 24, "ME": 22, "MK": 19, "MR": 27, "MT": 31, "MU": 30,
	"NL": 18, "NO": 15, "OM": 23, "PK": 24, "PL": 28, "PS": 29, "PT": 25,
	"QA": 29, "RO": 24, "RS": 22, "RU": 33, "SA": 24, "SC": 31, "SD": 18,
	"SE": 24, "SI": 19, "SK": 24, "SM": 27, "SO": 23, "ST": 25, "SV": 28,
	"TL": 23, "TN": 24, "TR": 26, "UA": 29, "VA": 22, "VG": 24, "XK": 20,
	"YE": 30,
}

// reserved prefix and suffix fragments used by structured generators.
const (
	// docIPPrefixV4a/b/c are RFC 5737 documentation IPv4 ranges.
	docIPPrefixV4a = "192.0.2."
	docIPPrefixV4b = "198.51.100."
	docIPPrefixV4c = "203.0.113."
	// docIPPrefixV6 is the RFC 3849 documentation IPv6 prefix.
	docIPPrefixV6 = "2001:db8:"
	// invalidTLD is the RFC 2606 reserved top-level domain.
	invalidTLD = "invalid"
	// exampleTLD is the RFC 2606 reserved top-level domain.
	exampleTLD = "example"
)

// Supported rule kinds and checksum names.
const (
	// KindAuto selects the default rule for the entity kind.
	KindAuto = "auto"
	// KindChars applies a character-class mapping.
	KindChars = "chars"
	// KindDigits replaces ASCII digits with ASCII digits.
	KindDigits = "digits"
	// KindLetters replaces letters with same-script same-case letters.
	KindLetters = "letters"
	// KindPath generates a path of the same type, nesting and extension.
	KindPath = "path"
	// KindURL generates a URL of the same scheme and structure.
	KindURL = "url"
	// KindEmail generates an email address of the same shape.
	KindEmail = "email"
	// KindDomain generates a domain in a reserved zone.
	KindDomain = "domain"
	// KindUUID generates a UUID of the same version and variant.
	KindUUID = "uuid"
	// KindIP generates a documentation IP address of the same family.
	KindIP = "ip"
	// KindIPv4 generates an IPv4 address in a documentation range.
	KindIPv4 = "ipv4"
	// KindIPv6 generates an IPv6 address in the documentation range.
	KindIPv6 = "ipv6"
	// KindMAC generates a MAC address with a locally administered prefix.
	KindMAC = "mac"
	// KindSecret generates a token with the same prefix and alphabet.
	KindSecret = "secret"
	// KindPassword generates a password of the same length and classes.
	KindPassword = "password"
	// KindPEM replaces a PEM private key body.
	KindPEM = "pem"
	// KindGeo replaces coordinates with valid same-format coordinates.
	KindGeo = "geo"
	// KindAddress replaces address details preserving structure keywords.
	KindAddress = "address"
	// KindPhone replaces phone digits preserving formatting and prefix.
	KindPhone = "phone"
	// KindPerson replaces letters in a person name preserving script/case.
	KindPerson = "person"
	// KindLogin replaces a login preserving its character classes.
	KindLogin = "login"
	// KindBik generates a Russian BIK preserving the country code and branch.
	KindBik = "bik"
	// KindIban generates an IBAN with valid check digits.
	KindIban = "iban"
	// KindAccount generates a Russian bank account with a valid control key.
	KindAccount = "account"
	// KindBank selects a bank-detail generator by value shape.
	KindBank = "bank"
	// KindInn generates a value with a valid INN checksum.
	KindInn = "inn"
	// KindSnils generates a value with a valid SNILS checksum.
	KindSnils = "snils"
	// KindCard generates a card number with a valid Luhn checksum.
	KindCard = "card"
	// KindOgrn generates a value with a valid OGRN checksum.
	KindOgrn = "ogrn"
	// KindOgrnip generates a value with a valid OGRNIP checksum.
	KindOgrnip = "ogrnip"
	// KindDictionary replaces a word with another word from a dictionary.
	KindDictionary = "dictionary"
	// KindKeep keeps the value unchanged (explicit no-op rule).
	KindKeep = "keep"
)

// Checksum names accepted in Rule.Checksum.
const (
	// ChecksumINN auto-selects INN-10 or INN-12 by digit count.
	ChecksumINN = "inn"
	// ChecksumINN10 is the 10-digit INN checksum.
	ChecksumINN10 = "inn10"
	// ChecksumINN12 is the 12-digit INN checksum.
	ChecksumINN12 = "inn12"
	// ChecksumSNILS is the SNILS checksum.
	ChecksumSNILS = "snils"
	// ChecksumLuhn is the Luhn checksum (payment cards).
	ChecksumLuhn = "luhn"
	// ChecksumIBAN is the IBAN mod-97 check.
	ChecksumIBAN = "iban"
	// ChecksumOGRN is the 13-digit OGRN checksum.
	ChecksumOGRN = "ogrn"
	// ChecksumOGRNIP is the 15-digit OGRNIP checksum.
	ChecksumOGRNIP = "ogrnip"
	// ChecksumAccount is the Russian bank account control key.
	ChecksumAccount = "account"
)

// EOF: "const.go"
