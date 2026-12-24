// File: "validators.go"

package detect

import (
	"math"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/pkg/redact/transform"
)

// validatorFunc checks a candidate span. text[start:end] is the value under
// test (or the full match when Template.ValidateFull is set).
type validatorFunc func(text string, start, end int) bool

// validatorRegistry maps validator names to functions. External libraries
// reference these names in Template.Validators.
var validatorRegistry = map[string]validatorFunc{
	"numeric_context":        validNumericContext,
	"domain_context":         validDomainContext,
	"user_context":           validUserContext,
	"backslash_path_context": validBackslashPathContext,
	"code_expression":        validCodeExpressionContext,
	"credential_assignment":  validCredentialAssignment,
	"geo_context":            validGeoContext,
	"domain":                 valueValidator(validDomain),
	"email":                  valueValidator(validEmail),
	"phone":                  valueValidator(validPhone),
	"phone_ru":               valueValidator(validRUIDPhone),
	"inn":                    valueValidator(transform.ValidINN),
	"snils":                  valueValidator(transform.ValidSNILS),
	"luhn":                   valueValidator(transform.ValidLuhn),
	"iban":                   valueValidator(transform.ValidIBAN),
	"ogrn":                   valueValidator(transform.ValidOGRN),
	"ogrnip":                 valueValidator(transform.ValidOGRNIP),
	"bik":                    valueValidator(transform.ValidBIK),
	"account20":              valueValidator(validAccount20),
	"kpp":                    valueValidator(validKPP),
	"swift":                  valueValidator(validSWIFT),
	"passport_rf":            valueValidator(validPassportRF),
	"passport_intl":          valueValidator(validPassportIntl),
	"certificate":            valueValidator(validCertificate),
	"geo":                    valueValidator(validGeo),
	"geo_dms":                valueValidator(validGeoDMS),
	"uuid":                   valueValidator(validUUID),
	"ipv4":                   valueValidator(validIPv4),
	"ipv6":                   valueValidator(validIPv6),
	"mac":                    valueValidator(validMAC),
	"url_sensitive":          valueValidator(validURLSensitive),
	"uk_postcode":            valueValidator(validUKPostcode),
	"ca_postcode":            valueValidator(validCAPostcode),
	"us_zip":                 valueValidator(validUSZip),
	"vin_format":             valueValidator(transform.ValidVINFormat),
	"vin":                    valueValidator(transform.ValidVINChecksum),
	"cnid":                   valueValidator(transform.ValidCNID),
	"uscc":                   valueValidator(transform.ValidUSCC),
	"us_aba":                 valueValidator(transform.ValidUSABA),
	"jp_my_number":           valueValidator(transform.ValidJPMyNumber),
	"jp_corp_number":         valueValidator(transform.ValidJPCorporateNumber),
	"us_ssn":                 valueValidator(validUSSSN),
	"us_ein":                 valueValidator(validUSEIN),
	"us_itin":                valueValidator(validUSITIN),
	"phone_nanp":             valueValidator(validPhoneNANP),
	"cn_phone":               valueValidator(validCNPhone),
	"jp_phone":               valueValidator(validJPPhone),
	"serial_value":           valueValidator(validSerialValue),
	"ru_driver":              valueValidator(validRUDriver),
	"oms":                    valueValidator(validOMS),
	"digits16":               valueValidator(validDigitsN(16)),
	"digits9":                valueValidator(validDigitsN(9)),
	"pki_context":            validPKIContext,
	"san_context":            validSANContext,
}

// ValueValidator adapts a value-only validation function to validatorFunc.
func valueValidator(fn func(string) bool) validatorFunc {
	return func(text string, start, end int) bool {
		if start < 0 || end > len(text) || start > end {
			return false
		}
		return fn(text[start:end])
	}
}

// ValidatorNames returns the sorted names of registered validators.
func ValidatorNames() []string {
	names := make([]string, 0, len(validatorRegistry))
	for name := range validatorRegistry {
		names = append(names, name)
	}
	sortStrings(names)
	return names
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// validEmail performs a light structural email check after the regexp match.
func validEmail(s string) bool {
	at := strings.LastIndexByte(s, '@')
	if at <= 0 || at >= len(s)-1 {
		return false
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	domain := s[at+1:]
	return validEmailDomain(domain)
}

func validEmailDomain(domain string) bool {
	if domain == "" || strings.Contains(domain, "@") || strings.Contains(domain, "/") || strings.Contains(domain, "..") {
		return false
	}
	parts := strings.Split(domain, ".")
	if len(parts) < 2 {
		return false
	}
	tld := parts[len(parts)-1]
	if len(tld) < domainTLDMinLen || len(tld) > domainTDMaxLen {
		return false
	}
	for i := 0; i < len(tld); i++ {
		if (tld[i] < 'a' || tld[i] > 'z') && (tld[i] < 'A' || tld[i] > 'Z') {
			return false
		}
	}
	for _, p := range parts {
		if p == "" || len(p) > MaxDomainLabelLen || p[0] == '-' || p[len(p)-1] == '-' {
			return false
		}
	}
	return true
}

func validDomain(s string) bool {
	s = strings.TrimSuffix(strings.ToLower(s), ".")
	if s == "" || strings.Contains(s, "@") || strings.Contains(s, "/") || strings.Contains(s, "://") {
		return false
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return false
	}
	tld := parts[len(parts)-1]
	if len(tld) < domainTLDMinLen || len(tld) > domainTDMaxLen {
		return false
	}
	for i := 0; i < len(tld); i++ {
		if tld[i] < 'a' || tld[i] > 'z' {
			return false
		}
	}
	if !validDomainTLD(tld) {
		return false
	}
	if fileExtTLDs[tld] {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > MaxDomainLabelLen || p[0] == '-' || p[len(p)-1] == '-' {
			return false
		}
		for i := 0; i < len(p); i++ {
			c := p[i]
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

// fileExtTLDs are common file extensions that look like TLDs.
var fileExtTLDs = map[string]bool{
	"md": true, "go": true, "py": true, "js": true, "ts": true, "tsx": true, "jsx": true,
	"json": true, "yaml": true, "yml": true, "toml": true, "txt": true, "xml": true,
	"html": true, "htm": true, "css": true, "scss": true, "rb": true, "rs": true,
	"java": true, "kt": true, "c": true, "cc": true, "cpp": true, "h": true, "hpp": true,
	"cs": true, "php": true, "sh": true, "bash": true, "zsh": true, "lua": true,
	"pl": true, "sql": true, "svg": true, "png": true, "jpg": true, "jpeg": true,
	"gif": true, "pdf": true, "doc": true, "docx": true, "xls": true, "xlsx": true,
	"zip": true, "tar": true, "gz": true, "log": true, "ini": true, "cfg": true,
	"conf": true, "env": true, "lock": true, "mod": true, "sum": true, "exe": true,
	"dll": true, "so": true, "dylib": true, "bin": true, "out": true, "orig": true,
	"rej": true, "patch": true, "diff": true,
}

// validDomainContext rejects code identifiers and calls that pass the
// syntactic domain check, for example "current.append(ch)" or "self.foo.bar()".
// It also requires a recognized TLD via validDomain before this check runs.
func validDomainContext(text string, start, end int) bool {
	if end < len(text) {
		if isDomainIdentByte(text[end]) || text[end] == '-' {
			return false
		}
		switch text[end] {
		case '(', '[', '{', '}', ';', '=', '*', '+', '%', '<', '>', '!', '&', '|':
			return false
		case '.':
			if end+1 < len(text) && isDomainIdentByte(text[end+1]) {
				return false
			}
		}
	}
	if start > 0 {
		switch text[start-1] {
		case '&', '*', '+', '%', '<', '>', '=', '!', '|', ';', '{', '}':
			return false
		}
	}
	lineStart := strings.LastIndexByte(text[:start], '\n') + 1
	lineEnd := len(text)
	if idx := strings.IndexByte(text[end:], '\n'); idx >= 0 {
		lineEnd = end + idx
	}
	line := text[lineStart:lineEnd]
	prefix := text[lineStart:start]
	if strings.Count(prefix, `"`)%2 == 1 || strings.Count(prefix, "'")%2 == 1 || strings.Count(prefix, "`")%2 == 1 {
		return true
	}
	value := text[start:end]
	first := value
	if i := strings.IndexByte(first, '.'); i >= 0 {
		first = first[:i]
	}
	switch first {
	case "self", "this", "cls", "super":
		return false
	}
	if len(first) == 1 {
		return end < len(text) && text[end] == '/'
	}
	if looksLikeCodeLine(line) {
		return false
	}
	before := text[:start]
	if start > DomainContextPrefix {
		before = text[start-DomainContextPrefix : start]
	}
	if word := trailingIdentWord(before); isCodeKeyword(word) {
		return false
	}
	return true
}

func isDomainIdentByte(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func trailingIdentWord(s string) string {
	i := len(s)
	for i > 0 && (s[i-1] == ' ' || s[i-1] == '\t' || s[i-1] == '\r' || s[i-1] == '\n') {
		i--
	}
	j := i
	for j > 0 && isDomainIdentByte(s[j-1]) {
		j--
	}
	return s[j:i]
}

func isCodeKeyword(word string) bool {
	switch word {
	case "return", "if", "for", "while", "switch", "case", "func", "def", "class",
		"import", "package", "var", "const", "let", "new", "await", "async",
		"yield", "throw", "raise", "with", "else", "elif", "range", "defer",
		"go", "nil", "None", "True", "False", "self", "this", "cls", "super":
		return true
	default:
		return false
	}
}

func looksLikeCodeLine(line string) bool {
	if strings.ContainsAny(line, "{};()[]") {
		return true
	}
	for _, marker := range []string{" := ", " = ", "==", "!=", "=>", "->", "&&", "||", "+=", "-=", "*=", "/=", "++", "--"} {
		if strings.Contains(line, marker) {
			return true
		}
	}
	return false
}

// validNumericContext rejects digit runs that are part of a numeric literal
// (decimal fraction, exponent digits or hexadecimal) instead of a standalone
// number.
func validNumericContext(text string, start, end int) bool {
	if start > 0 {
		switch text[start-1] {
		case '.', 'e', 'E':
			return false
		}
	}
	if end < len(text) && text[end] == '.' {
		return false
	}
	if start > 0 && isHexLetter(text[start-1]) {
		return false
	}
	if end < len(text) && isHexLetter(text[end]) {
		return false
	}
	l, r := start, end
	for l > 0 && isHexDigit(text[l-1]) {
		l--
	}
	for r < len(text) && isHexDigit(text[r]) {
		r++
	}
	if l >= 2 && (text[l-1] == 'x' || text[l-1] == 'X') && text[l-2] == '0' {
		return false
	}
	return true
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func isHexLetter(c byte) bool {
	return (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// validGeoContext rejects coordinate-like pairs whose fractional parts are
// too long for a geographic coordinate.
func validGeoContext(text string, start, end int) bool {
	value := strings.ReplaceAll(text[start:end], ";", ",")
	left, right, ok := strings.Cut(value, ",")
	if !ok {
		return true
	}
	return fractionDigits(strings.TrimSpace(left)) <= geoMaxFractionDigits &&
		fractionDigits(strings.TrimSpace(right)) <= geoMaxFractionDigits
}

func fractionDigits(number string) int {
	if i := strings.IndexByte(number, '.'); i >= 0 {
		return len(number) - i - 1
	}
	return 0
}

// validUserContext rejects @name tokens that are Python/JS decorators at the
// start of a line instead of @username mentions.
func validUserContext(text string, start, end int) bool {
	lineStart := strings.LastIndexByte(text[:start], '\n') + 1
	if strings.TrimSpace(stripLineNumberPrefix(text[lineStart:start])) != "" {
		return true
	}
	if end < len(text) && text[end] == '(' {
		return false
	}
	rest := text[end:]
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		rest = rest[:i]
	}
	if strings.TrimSpace(rest) != "" {
		return true
	}
	next := strings.TrimSpace(text[end:])
	if next == "" {
		return true
	}
	if i := strings.IndexByte(next, '\n'); i >= 0 {
		next = strings.TrimSpace(next[:i])
	}
	return !strings.HasPrefix(next, "@") &&
		!strings.HasPrefix(next, "def ") &&
		!strings.HasPrefix(next, "class ") &&
		!strings.HasPrefix(next, "async def ")
}

func stripLineNumberPrefix(prefix string) string {
	p := strings.TrimRight(prefix, " \t")
	if strings.HasSuffix(p, ":") {
		q := strings.TrimSuffix(p, ":")
		if i := strings.LastIndexByte(q, ':'); i >= 0 && isDigits(q[i+1:]) {
			return ""
		}
	}
	if i := strings.LastIndexAny(p, " \t"); i >= 0 {
		tail := strings.TrimSpace(p[i+1:])
		if isDigits(tail) || tail == "|" || tail == ">" || tail == "→" {
			return ""
		}
	}
	return prefix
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

func isDigits(s string) bool {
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

// validBackslashPathContext rejects doubled-backslash sequences produced by
// escaped code strings while keeping escaped Windows or UNC paths.
func validBackslashPathContext(text string, start, end int) bool {
	for _, seg := range strings.Split(text[start:end], `\`) {
		if seg == "" {
			continue
		}
		if len(seg) == 1 && strings.ContainsRune("abfnrtv0dDwWsSbBAzZ", rune(seg[0])) {
			return false
		}
		if len(seg) >= 3 && (seg[0] == 'x' || seg[0] == 'X' || seg[0] == 'u' || seg[0] == 'U') && hexPrefixLen(seg[1:]) >= 2 {
			return false
		}
	}
	return true
}

func hexPrefixLen(s string) int {
	n := 0
	for n < len(s) && isHexDigit(s[n]) {
		n++
	}
	return n
}

// validCredentialAssignment validates a full keyword-assignment match. It
// keeps the code-expression guard and rejects test/status counters such as
// "PASS=274" (case-sensitive PASS keyword with an all-digit value) instead of
// treating them as passwords.
func validCredentialAssignment(text string, start, end int) bool {
	if start < 0 || end > len(text) || start >= end {
		return false
	}
	s := text[start:end]
	sep := strings.IndexAny(s, ":=")
	if sep < 0 {
		return false
	}
	left := strings.TrimRight(s[:sep], " \t")
	kwStart := 0
	for kwStart < len(left) {
		r, size := utf8.DecodeRuneInString(left[kwStart:])
		if unicode.IsLetter(r) {
			break
		}
		kwStart += size
	}
	keyword := strings.TrimSpace(left[kwStart:])
	pos := sep + 1
	if s[sep] == ':' && pos < len(s) && s[pos] == '=' {
		pos++
	}
	value := strings.TrimLeft(s[pos:], " \t")
	quoted := false
	if value != "" && (value[0] == '"' || value[0] == '\'') {
		quoted = true
		value = value[1:]
	}
	if !quoted {
		for i := 0; i < len(value); i++ {
			switch value[i] {
			case '(', ')', '[', ']', '{', '}', '$', '`':
				return false
			}
		}
	}
	if keyword == "PASS" && isDigits(value) {
		return false
	}
	return true
}

// validCodeExpressionContext rejects keyword-assignment candidates whose
// captured value is a code expression rather than a literal credential.
func validCodeExpressionContext(text string, start, end int) bool {
	if start > 0 && (text[start-1] == '"' || text[start-1] == '\'') {
		return true
	}
	for i := start; i < end; i++ {
		switch text[i] {
		case '(', ')', '[', ']', '{', '}', '$', '`':
			return false
		}
	}
	return true
}

func phoneDigits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

func validPhone(s string) bool {
	return phoneDigits(s) >= phoneMinDigits && phoneDigits(s) <= phoneMaxDigits && strings.HasPrefix(strings.TrimSpace(s), "+")
}

func validRUIDPhone(s string) bool {
	n := phoneDigits(s)
	return (n == ruPhoneDigits && (strings.HasPrefix(s, ruPhoneLocalPrefix) || strings.HasPrefix(s, ruPhoneIntlPrefix))) ||
		(n >= phoneMinDigits && n <= phoneMaxDigits && strings.HasPrefix(s, "+"))
}

func validPassportRF(s string) bool {
	return phoneDigits(s) == passportRFDigits
}

func validPassportIntl(s string) bool {
	return phoneDigits(s) == passportIntlDigits
}

func validCertificate(s string) bool {
	return phoneDigits(s) == 6
}

// commonAccountCurrencies are the ISO 4217 currency codes commonly found in
// Russian bank accounts (positions 6-8 of the 20-digit number).
var commonAccountCurrencies = map[string]bool{
	"810": true, "643": true, "840": true, "978": true, "933": true,
	"985": true, "980": true, "826": true, "756": true, "392": true,
	"398": true, "156": true, "764": true, "949": true, "944": true,
	"417": true, "051": true, "052": true, "036": true, "048": true,
	"124": true, "170": true, "188": true, "191": true, "203": true,
	"208": true, "348": true, "352": true, "376": true, "414": true,
	"496": true, "498": true, "554": true, "578": true, "586": true,
	"604": true, "608": true, "634": true, "682": true, "702": true,
	"703": true, "705": true, "710": true, "748": true, "752": true,
	"788": true, "807": true, "818": true, "860": true, "901": true,
	"902": true, "904": true, "926": true, "975": true, "986": true,
	"959": true, "960": true, "961": true, "962": true, "963": true,
	"964": true, "965": true, "967": true, "968": true, "969": true,
	"973": true, "981": true, "983": true, "984": true, "990": true,
	"994": true, "997": true, "998": true, "999": true,
}

// validAccount20 checks the structural shape of a Russian 20-digit account
// without a BIK (the control key needs a BIK and is validated separately).
func validAccount20(s string) bool {
	if !allDigits(s) || len(s) != accountDigits {
		return false
	}
	if s[0] < '3' || s[0] > '6' {
		return false
	}
	return commonAccountCurrencies[s[5:8]]
}

func validKPP(s string) bool {
	if len(s) != kppLen {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	for i := 4; i < 6; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			return false
		}
	}
	for i := 6; i < 9; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func validSWIFT(s string) bool {
	if len(s) != swiftMinLen && len(s) != swiftMaxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func validGeo(s string) bool {
	sep := ","
	if strings.Contains(s, ";") {
		sep = ";"
	}
	parts := strings.Split(s, sep)
	if len(parts) != 2 {
		return false
	}
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil || math.IsNaN(lat) || math.IsNaN(lon) {
		return false
	}
	return lat >= geoLatMin && lat <= geoLatMax && lon >= geoLonMin && lon <= geoLonMax
}

var dmsCheckRE = regexp.MustCompile(`(?i)(\d{1,3})\s*°\s*(\d{1,2})\s*['′]\s*(\d{1,2}(?:[.,]\d+)?)\s*["″]?\s*([NS])\s*[,;]?\s*(\d{1,3})\s*°\s*(\d{1,2})\s*['′]\s*(\d{1,2}(?:[.,]\d+)?)\s*["″]?\s*([EW])`)

func validGeoDMS(s string) bool {
	m := dmsCheckRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return false
	}
	latDeg, _ := strconv.Atoi(m[1])
	latMin, _ := strconv.Atoi(m[2])
	latSec, _ := strconv.ParseFloat(strings.ReplaceAll(m[3], ",", "."), 64)
	lonDeg, _ := strconv.Atoi(m[5])
	lonMin, _ := strconv.Atoi(m[6])
	lonSec, _ := strconv.ParseFloat(strings.ReplaceAll(m[7], ",", "."), 64)
	if latMin > 59 || lonMin > 59 || latSec >= 60 || lonSec >= 60 {
		return false
	}
	lat := float64(latDeg) + float64(latMin)/60 + latSec/3600
	lon := float64(lonDeg) + float64(lonMin)/60 + lonSec/3600
	return lat >= 0 && lat <= 90 && lon >= 0 && lon <= 180
}

func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
				return false
			}
		}
	}
	if s[14] < '1' || s[14] > '8' {
		return false
	}
	switch s[19] {
	case '8', '9', 'a', 'b', 'A', 'B':
		return true
	default:
		return false
	}
}

func validIPv4(s string) bool {
	if strings.ContainsAny(s, " \t\r\n") || strings.Contains(s, "::") {
		return false
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return false
	}
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	return v4.String() == s
}

func validIPv6(s string) bool {
	if !strings.Contains(s, ":") || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	ip := net.ParseIP(s)
	return ip != nil
}

func validMAC(s string) bool {
	hw, err := net.ParseMAC(s)
	if err != nil {
		return false
	}
	return len(hw) == 6
}

func secretQueryKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return false
	}
	for _, word := range []string{"token", "secret", "password", "passwd", "pass", "apikey", "api_key", "api-key", "access_key", "accesskey", "private_key", "signature", "sig", "session", "credential", "auth"} {
		if strings.Contains(key, word) {
			return true
		}
	}
	return false
}

func validURLSensitive(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.User != nil {
		return true
	}
	if u.RawQuery != "" {
		for _, part := range strings.Split(u.RawQuery, "&") {
			key, _, _ := strings.Cut(part, "=")
			if secretQueryKey(key) {
				return true
			}
		}
	}
	if u.Fragment != "" {
		lower := strings.ToLower(u.Fragment)
		if strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "key=") || strings.Contains(lower, "signature=") {
			return true
		}
	}
	return false
}

func validUSZip(s string) bool {
	if len(s) == 5 {
		return isDigits(s)
	}
	if len(s) == 10 && s[5] == '-' {
		return isDigits(s[:5]) && isDigits(s[6:])
	}
	return false
}

func validCAPostcode(s string) bool {
	up := strings.ToUpper(strings.TrimSpace(s))
	if len(up) == 7 && up[3] == ' ' {
		up = up[:3] + up[4:]
	}
	if len(up) != 6 {
		return false
	}
	const allowed = "ABCEGHJKLMNPRSTVWXYZ"
	for i := 0; i < 6; i++ {
		c := up[i]
		if i == 1 || i == 3 || i == 5 {
			if c < '0' || c > '9' {
				return false
			}
			continue
		}
		if strings.IndexByte(allowed, c) < 0 {
			return false
		}
	}
	return true
}

var ukPostcodeRE = regexp.MustCompile(`(?i)^(GIR\s?0AA|[A-PR-UWYZ]([0-9]{1,2}|([A-HK-Y][0-9]([0-9ABEHMNPRV-Y])?)|[0-9][A-HJKPS-UW])\s?[0-9][ABD-HJLNP-UW-Z]{2})$`)

func validUKPostcode(s string) bool {
	return ukPostcodeRE.MatchString(strings.TrimSpace(s))
}

// isWordRune reports whether r is a word character for dictionary boundary
// checks.
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// leadingWordRune returns the rune immediately before pos, if any.
func leadingWordRune(text string, pos int) (rune, bool) {
	if pos <= 0 || pos > len(text) {
		return 0, false
	}
	r, _ := utf8.DecodeLastRuneInString(text[:pos])
	return r, true
}

// trailingWordRune returns the rune immediately at pos, if any.
func trailingWordRune(text string, pos int) (rune, bool) {
	if pos < 0 || pos >= len(text) {
		return 0, false
	}
	r, _ := utf8.DecodeRuneInString(text[pos:])
	return r, true
}

// EOF: "validators.go"
