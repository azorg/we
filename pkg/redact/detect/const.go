// File: "const.go"

package detect

// Limits, structural constants and entity kind names.
const (
	// MaxLibraryBytes bounds one external library file or byte slice.
	MaxLibraryBytes = 4 << 20
	// MaxTemplates bounds the number of templates in one library.
	MaxTemplates = 2048
	// MaxDictionaries bounds the number of dictionaries in one library.
	MaxDictionaries = 256
	// MaxDictionaryWords bounds words per dictionary in one library.
	MaxDictionaryWords = 100000
	// MaxPatternLen bounds a template regular expression.
	MaxPatternLen = 8192
	// MaxTemplateIDLen bounds a template identifier.
	MaxTemplateIDLen = 128
	// MaxContextWindow bounds a context keyword window in runes.
	MaxContextWindow = 512
	// DefaultContextWindow is the default context keyword window in runes.
	DefaultContextWindow = 48
	// MaxYAMLDepth bounds YAML nesting depth.
	MaxYAMLDepth = 32
	// MaxYAMLLines bounds YAML lines parsed from one library.
	MaxYAMLLines = 200000
	// MaxYAMLValueLen bounds a YAML scalar in bytes.
	MaxYAMLValueLen = 1 << 20

	// TLD lengths used by domain validation.
	domainTLDMinLen = 2
	domainTDMaxLen  = 24
	// MaxDomainLabelLen bounds one domain label.
	MaxDomainLabelLen = 63
	// DomainContextPrefix is how many bytes before a match are inspected.
	DomainContextPrefix = 24
	// MaxDecimalDigits fits a uint64 decimal representation.
	MaxDecimalDigits = 20

	// phoneMinDigits, phoneMaxDigits and ruPhoneDigits bound phone validation.
	phoneMinDigits = 10
	phoneMaxDigits = 15
	ruPhoneDigits  = 11
	// ruPhoneLocalPrefix and ruPhoneIntlPrefix are accepted RU prefixes.
	ruPhoneLocalPrefix = "8"
	ruPhoneIntlPrefix  = "+7"

	// passportRFDigits is the number of digits in a Russian internal passport.
	passportRFDigits = 10
	// passportIntlDigits is the number of digits in a Russian foreign passport.
	passportIntlDigits = 9
	// snilsDigits is the number of digits in a SNILS number.
	snilsDigits = 11
	// snilsModulus and snilsSpecial bound the SNILS checksum.
	snilsModulus = 101
	snilsSpecial = 100
	// innDigits10 and innDigits12 are supported INN lengths.
	innDigits10 = 10
	innDigits12 = 12
	// bikDigits is the number of digits in a Russian BIK.
	bikDigits = 9
	// accountDigits is the number of digits in a Russian bank account.
	accountDigits = 20
	// kppLen is the length of a Russian KPP.
	kppLen = 9
	// swiftMinLen and swiftMaxLen bound a SWIFT/BIC code.
	swiftMinLen = 8
	swiftMaxLen = 11
	// geoLatMin/Max and geoLonMin/Max bound coordinates.
	geoLatMin = -90.0
	geoLatMax = 90.0
	geoLonMin = -180.0
	geoLonMax = 180.0
	// geoMaxFractionDigits bounds decimal fractional digits.
	geoMaxFractionDigits = 8
	// uuidHexLen is the number of hex digits in a UUID.
	uuidHexLen = 32
	// checksumDivisor is the decimal radix used by context checks.
	checksumDivisor = 10
)

// Entity kind names used by the embedded library and templates.
const (
	// KindPhone is a phone number.
	KindPhone = "PHONE"
	// KindEmail is an email address.
	KindEmail = "EMAIL"
	// KindURL is a URL with credentials or secret query/fragment values.
	KindURL = "URL"
	// KindDomain is a domain name.
	KindDomain = "DOMAIN"
	// KindPath is a file path.
	KindPath = "PATH"
	// KindFIO is a full person name.
	KindFIO = "FIO"
	// KindAddress is a postal address.
	KindAddress = "ADDRESS"
	// KindGeo is a geographic coordinate pair.
	KindGeo = "GEO"
	// KindPassport is a Russian passport (internal or foreign).
	KindPassport = "PASSPORT"
	// KindBirthCert is a Russian birth certificate.
	KindBirthCert = "BIRTH_CERT"
	// KindMarriageCert is a Russian marriage certificate.
	KindMarriageCert = "MARRIAGE_CERT"
	// KindSNILS is a Russian SNILS number.
	KindSNILS = "SNILS"
	// KindINN is a Russian INN.
	KindINN = "INN"
	// KindCard is a payment card number.
	KindCard = "CARD"
	// KindBANK is a bank detail (IBAN, BIK, account, KPP, OGRN, SWIFT).
	KindBANK = "BANK"
	// KindSecret is an API key, token, JWT or credential assignment.
	KindSecret = "SECRET"
	// KindPassword is a password value.
	KindPassword = "PASSWORD"
	// KindLogin is a login or username value.
	KindLogin = "LOGIN"
	// KindUser is an @-mention username.
	KindUser = "USER"
	// KindPrivateKey is a PEM private key.
	KindPrivateKey = "PRIVATE_KEY"
	// KindUUID is a UUID.
	KindUUID = "UUID"
	// KindIP is an IPv4 or IPv6 address.
	KindIP = "IP"
	// KindMAC is a MAC address.
	KindMAC = "MAC"
	// KindPostal is a postal code (ZIP, postal index, postcode).
	KindPostal = "POSTAL"
	// KindMarked is an explicitly marked value without a detected kind.
	KindMarked = "MARKED"
	// KindCustom is a user-tagged value.
	KindCustom = "CUSTOM"
)

// EOF: "const.go"
