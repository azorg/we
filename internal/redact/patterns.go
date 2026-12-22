// File: "patterns.go"

package redact

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

type pattern struct {
	kind     string
	re       *regexp.Regexp
	group    int
	check    func(string) bool
	ctxCheck func(text string, start, end int) bool
}

var defaultPatterns = []pattern{
	{kind: "PRIVATE_KEY", re: regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`), group: 0},
	{kind: "SECRET", re: regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|sk-ant-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{20,}|gho_[A-Za-z0-9]{20,}|ghs_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{35}|xox[baprs]-[A-Za-z0-9-]{10,}|ya29\.[A-Za-z0-9_-]{10,})\b`), group: 0},
	{kind: "SECRET", re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`), group: 0},
	{kind: "SECRET", re: regexp.MustCompile(`(?i)\bBearer\s+([A-Za-z0-9._~+/=-]{8,})`), group: 1},
	{kind: "SECRET", re: regexp.MustCompile(`(?i)\bBasic\s+([A-Za-z0-9+/=]{8,})`), group: 1},
	{kind: "PASSWORD", re: regexp.MustCompile(`(?i)(?:^|[^\p{L}\d_])(?:password|passwd|pwd|pass|пароль)\s*(?::=|[:=])\s*["']?([^\s"',;]{3,})`), group: 1, ctxCheck: validCodeExpressionContext},
	{kind: "SECRET", re: regexp.MustCompile(`(?i)\b(?:secret|token|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret|auth[_-]?token)\s*(?::=|[:=])\s*["']?([^\s"',;]{4,})`), group: 1, ctxCheck: validCodeExpressionContext},
	{kind: "LOGIN", re: regexp.MustCompile(`(?i)(?:^|[^\p{L}\d_])(?:login|username|логин|имя пользователя)\s*(?::=|[:=])\s*["']?([^\s"',;]{2,})`), group: 1, ctxCheck: validCodeExpressionContext},
	{kind: "EMAIL", re: regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`), group: 0},
	{kind: "URL", re: regexp.MustCompile(`(?i)\b(?:https?|ftp|file)://[^\s"'<>)\]]+`), group: 0},
	{kind: "PHONE", re: regexp.MustCompile(`(?:^|[^\d])((?:\+7|8)[\s\-]*\(?\d{3}\)?[\s\-]*\d{3}[\s\-]*\d{2}[\s\-]*\d{2})(?:[^\d]|$)`), group: 1, check: validRUIDPhone},
	{kind: "PHONE", re: regexp.MustCompile(`(?:^|[^\d])(\+\d[\d\s().-]{7,}\d)(?:[^\d]|$)`), group: 1, check: validPhone},
	{kind: "CARD", re: regexp.MustCompile(`(?:^|[^\d])(\d(?:[ -]?\d){12,18})(?:[^\d]|$)`), group: 1, check: validLuhn, ctxCheck: validNumericContext},
	{kind: "BANK", re: regexp.MustCompile(`\b([A-Z]{2}\d{2}[A-Z0-9]{10,30})\b`), group: 1, check: validIBAN},
	{kind: "BANK", re: regexp.MustCompile(`(?i)(?:бик|bik)[\s:№#-]*(\d{9})(?:[^\d]|$)`), group: 1},
	{kind: "BANK", re: regexp.MustCompile(`(?:^|[^\d])(\d{20})(?:[^\d]|$)`), group: 1, ctxCheck: validNumericContext},
	{kind: "GEO", re: regexp.MustCompile(`(?:^|[^\d])([+-]?\d{1,3}\.\d{4,}\s*[,;]\s*[+-]?\d{1,3}\.\d{4,})(?:[^\d]|$)`), group: 1, check: validGeo, ctxCheck: validGeoContext},
	{kind: "PASSPORT", re: regexp.MustCompile(`(?i)паспорт[^\d\n]{0,30}(\d{2}\s?\d{2}\s*(?:№|#|N)?\s*\d{6})(?:[^\d]|$)`), group: 1, check: validPassport},
	{kind: "PASSPORT", re: regexp.MustCompile(`(?:^|[^\d])(\d{2}\s+\d{2}\s*(?:№|#|N)?\s*\d{6}|\d{4}\s+(?:№|#|N)?\s*\d{6})(?:[^\d]|$)`), group: 1, check: validPassport},
	{kind: "SNILS", re: regexp.MustCompile(`(?:^|[^\d])(\d{3}-\d{3}-\d{3}[ -]?\d{2})(?:[^\d]|$)`), group: 1, check: validSNILS},
	{kind: "INN", re: regexp.MustCompile(`(?:^|[^\d])(\d{10}|\d{12})(?:[^\d]|$)`), group: 1, check: validINN, ctxCheck: validNumericContext},
	{kind: "FIO", re: regexp.MustCompile(`(?:^|[^А-Яа-яЁё])([А-ЯЁ][а-яё-]+\s+[А-ЯЁ][а-яё-]+\s+[А-ЯЁ][а-яё-]+)`), group: 1},
	{kind: "ADDRESS", re: regexp.MustCompile(`(?i)(?:^|[^\p{L}\d])(г\.?\s*[А-ЯЁ][а-яё-]+,\s*(?:ул|улица|пр-т|проспект|пер|переулок|ш|шоссе|бульвар|б-р|наб|набережная)\.?\s+[^,\n]{1,60},\s*(?:д\.?|дом)\s*\d+[А-Яа-яA-Za-z/-]*(?:,\s*(?:кв\.?|квартира|оф\.?|офис)\s*\d+[А-Яа-яA-Za-z/-]*)?)`), group: 1},
	{kind: "ADDRESS", re: regexp.MustCompile(`(?i)(?:^|[^\p{L}\d])((?:ул|улица|пр-т|проспект|пер|переулок|ш|шоссе|бульвар|б-р|наб|набережная)\.?\s+[А-ЯЁA-Z][^,\n]{1,50},\s*(?:д\.?|дом)\s*\d+[А-Яа-яA-Za-z/-]*(?:,\s*(?:кв\.?|квартира|оф\.?|офис)\s*\d+[А-Яа-яA-Za-z/-]*)?)`), group: 1},
	{kind: "USER", re: regexp.MustCompile(`(?m)(?:^|\s)(@[A-Za-z0-9_]{3,}\b)`), group: 1, ctxCheck: validUserContext},
	{kind: "PATH", re: regexp.MustCompile(`(?:^|[\s"'(\[=,:;])(/(?:[A-Za-z0-9._-]+/)+[A-Za-z0-9._-]*)`), group: 1},
	{kind: "PATH", re: regexp.MustCompile(`(?:^|[\s"'(\[=,:;])(~/[A-Za-z0-9._/-]+)`), group: 1},
	{kind: "PATH", re: regexp.MustCompile(`\b[A-Za-z]:\\(?:[A-Za-z0-9._-]+\\)+[A-Za-z0-9._-]+\b`), group: 0},
	{kind: "PATH", re: regexp.MustCompile(`\\\\[A-Za-z0-9._$-]+\\[^\s"'<>|]+`), group: 0, ctxCheck: validBackslashPathContext},
	{kind: "DOMAIN", re: regexp.MustCompile(`(?:^|[^\w./@-])((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,24})`), group: 1, check: validDomain, ctxCheck: validDomainContext},
}

func validPhone(s string) bool {
	return phoneDigits(s) >= phoneMinDigits && phoneDigits(s) <= phoneMaxDigits && strings.HasPrefix(strings.TrimSpace(s), "+")
}

// validPhone is intentionally permissive about formatting but strict about
// digit count. The RU pattern calls this wrapper to accept 8-prefixed numbers.
func phoneDigits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

func validRUIDPhone(s string) bool {
	n := phoneDigits(s)
	return (n == ruPhoneDigits && (strings.HasPrefix(s, ruPhoneLocalPrefix) || strings.HasPrefix(s, ruPhoneIntlPrefix))) || (n >= phoneMinDigits && n <= phoneMaxDigits && strings.HasPrefix(s, "+"))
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
	if len(tld) < domainTLDMinLen || len(tld) > domainTLDMaxLen {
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
	fileExt := map[string]bool{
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
	if fileExt[tld] {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > domainLabelMaxLen || p[0] == '-' || p[len(p)-1] == '-' {
			return false
		}
		for i := 0; i < len(p); i++ {
			c := p[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return false
			}
		}
	}
	return true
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
	if start > domainContextPrefix {
		before = text[start-domainContextPrefix : start]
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
// number, for example the fractional part of 14/3 (4.666666666666667) whose
// digits happen to satisfy the Luhn checksum (BUG 0062).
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
// too long for a geographic coordinate, for example float64 artifacts in
// numeric list output (0.8571428571428571, -1.7142857142857142) — BUG 0075.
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
// start of a line ("@dataclass(frozen=True)", "@property" before def/class)
// instead of @username mentions — BUG 0075.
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
	return !(strings.HasPrefix(next, "@") ||
		strings.HasPrefix(next, "def ") ||
		strings.HasPrefix(next, "class ") ||
		strings.HasPrefix(next, "async def "))
}

// stripLineNumberPrefix removes a line-number gutter from the text before a
// token on the same line (read tool "  15\t...", grep -n "path:15:...") so
// decorator detection works on numbered source listings.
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
// escaped code strings ("\tb\nc\r\nd") while keeping escaped Windows or UNC
// paths ("\Users\alice\file.txt", "\server\share") — BUG 0075.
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

// validCodeExpressionContext rejects keyword-assignment candidates whose
// captured value is a code expression rather than a literal credential, for
// example "pwd = getcwd()", "password = os.environ[\"X\"]" or "pwd=$PWD"
// (BUG 0063). Quoted literals are accepted as-is.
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

// validLuhn checks the Luhn checksum and digit count of a card candidate.
func validLuhn(s string) bool {
	digits := make([]int, 0, len(s))
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits = append(digits, int(r-'0'))
		}
	}
	if len(digits) < luhnMinDigits || len(digits) > luhnMaxDigits {
		return false
	}
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := digits[i]
		if double {
			d *= 2
			if d > luhnDoubleThreshold {
				d -= luhnDoubleThreshold
			}
		}
		sum += d
		double = !double
	}
	return sum%checksumDivisor == 0
}

func validIBAN(s string) bool {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) < ibanMinLen || len(s) > ibanMaxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	rearranged := s[4:] + s[:4]
	rem := 0
	for i := 0; i < len(rearranged); i++ {
		c := rearranged[i]
		if c >= '0' && c <= '9' {
			rem = (rem*checksumDivisor + int(c-'0')) % ibanModulus
		} else {
			v := int(c-'A') + 10
			rem = (rem*ibanCountryShift + v) % ibanModulus
		}
	}
	return rem == 1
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

func validPassport(s string) bool {
	digits := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return digits == passportDigits
}

func validSNILS(s string) bool {
	var d []int
	for _, r := range s {
		if r >= '0' && r <= '9' {
			d = append(d, int(r-'0'))
		}
	}
	if len(d) != snilsDigits {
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

// detectKind classifies a literal value for explicit markers.
func detectKind(value string) string {
	sample := " " + value + " "
	for _, p := range defaultPatterns {
		for _, loc := range p.re.FindAllStringSubmatchIndex(sample, -1) {
			if p.group*2+1 >= len(loc) || loc[p.group*2] < 0 || loc[p.group*2+1] < 0 {
				continue
			}
			start, end := loc[p.group*2], loc[p.group*2+1]
			if start != 1 || end != 1+len(value) {
				continue
			}
			if p.check != nil && !p.check(value) {
				continue
			}
			return p.kind
		}
	}
	return "MARKED"
}

// validINN verifies the Russian INN checksum for 10- and 12-digit numbers.
func validINN(s string) bool {
	if len(s) != innDigits10 && len(s) != innDigits12 {
		return false
	}
	d := make([]int, len(s))
	for i := range s {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		d[i] = int(s[i] - '0')
	}
	if len(d) == innDigits10 {
		c11 := []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
		sum := 0
		for i := 0; i < 9; i++ {
			sum += d[i] * c11[i]
		}
		return sum%11%10 == d[9]
	}
	c11 := []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	c12 := []int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	s1, s2 := 0, 0
	for i := 0; i < 10; i++ {
		s1 += d[i] * c11[i]
	}
	for i := 0; i < 11; i++ {
		s2 += d[i] * c12[i]
	}
	return s1%11%10 == d[10] && s2%11%10 == d[11]
}
