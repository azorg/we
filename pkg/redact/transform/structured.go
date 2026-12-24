// File: "structured.go"

package transform

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

var (
	autoOnce     sync.Once
	autoCompiled *Compiled

	bikContextRE = regexp.MustCompile(`(?i)(?:бик|bik)[^0-9]{0,24}(04[0-9]{7})`)
	dmsLatRE     = regexp.MustCompile(`(\d{1,3})(\s*°\s*)(\d{1,2})(\s*['′]\s*)(\d{1,2}(?:[.,]\d+)?)(\s*["″]?\s*)([NS])`)
	dmsLonRE     = regexp.MustCompile(`(\d{1,3})(\s*°\s*)(\d{1,2})(\s*['′]\s*)(\d{1,2}(?:[.,]\d+)?)(\s*["″]?\s*)([EW])`)
)

func autoSurrogate(value string, r *rng) string {
	autoOnce.Do(func() {
		if c, err := Compile(Rule{Kind: KindChars}, "CUSTOM"); err == nil {
			autoCompiled = c
		}
	})
	if autoCompiled == nil {
		return value
	}
	return autoCompiled.applyChars(value, r)
}

func randDigits(r *rng, n int) string {
	if n <= 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(n)
	for i := 0; i < n; i++ {
		// #nosec G115 -- r.intn(10) is 0..9
		b.WriteByte(byte('0' + r.intn(10)))
	}
	return b.String()
}

func randHex(r *rng, n int, upper bool) string {
	const lowerDigits = "0123456789abcdef"
	const upperDigits = "0123456789ABCDEF"
	alphabet := lowerDigits
	if upper {
		alphabet = upperDigits
	}
	var b strings.Builder
	b.Grow(n)
	for i := 0; i < n; i++ {
		b.WriteByte(alphabet[r.intn(len(alphabet))])
	}
	return b.String()
}

func genPath(value string, r *rng) string {
	prefix, sep := "", "/"
	rest := value
	switch {
	case strings.HasPrefix(rest, `\\`):
		prefix, sep, rest = `\\`, `\`, rest[2:]
	case strings.HasPrefix(rest, `\`):
		prefix, sep, rest = `\`, `\`, rest[1:]
	case len(rest) >= 3 && rest[1] == ':' && (rest[2] == '\\' || rest[2] == '/'):
		sep = string(rest[2])
		prefix = rest[:3]
		rest = rest[3:]
	case strings.HasPrefix(rest, "~/"):
		prefix, sep, rest = "~/", "/", rest[2:]
	case strings.HasPrefix(rest, "./"):
		prefix, sep, rest = "./", "/", rest[2:]
	case strings.HasPrefix(rest, "/"):
		prefix, sep, rest = "/", "/", rest[1:]
	}
	if sep == "" {
		return autoSurrogate(value, r)
	}
	trailing := strings.HasSuffix(rest, sep)
	if trailing {
		rest = strings.TrimSuffix(rest, sep)
	}
	if rest == "" {
		return value
	}
	segments := strings.Split(rest, sep)
	if len(segments) > MaxPathSegments {
		segments = segments[:MaxPathSegments]
	}
	lastNonEmpty := -1
	for i, seg := range segments {
		if seg != "" {
			lastNonEmpty = i
		}
	}
	for i, seg := range segments {
		if seg == "" {
			continue
		}
		if seg == "." || seg == ".." {
			continue
		}
		hidden := strings.HasPrefix(seg, ".")
		base := strings.TrimLeft(seg, ".")
		ext := ""
		if i == lastNonEmpty && !trailing {
			if dot := strings.LastIndexByte(base, '.'); dot > 0 && dot < len(base)-1 {
				ext = base[dot:]
				base = base[:dot]
			}
		}
		_ = base
		name := fmt.Sprintf("redacted-%d-%04x", i+1, r.intn(0x10000))
		if hidden {
			name = "." + name
		}
		segments[i] = name + ext
	}
	out := prefix + strings.Join(segments, sep)
	if trailing {
		out += sep
	}
	if out == value {
		return value
	}
	return out
}

func genURL(value string, r *rng) string {
	idx := strings.Index(value, "://")
	if idx <= 0 {
		return autoSurrogate(value, r)
	}
	scheme := value[:idx]
	rest := value[idx+3:]
	fragment := ""
	hasFragment := false
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		fragment = rest[i+1:]
		hasFragment = true
		rest = rest[:i]
	}
	query := ""
	hasQuery := false
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		query = rest[i+1:]
		hasQuery = true
		rest = rest[:i]
	}
	authority := rest
	path := ""
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		authority = rest[:i]
		path = rest[i:]
	}
	authority = genAuthority(authority, r)
	if path != "" {
		parts := strings.Split(path, "/")
		if len(parts) > MaxURLSegments {
			parts = parts[:MaxURLSegments]
		}
		for i, p := range parts {
			if p == "" {
				continue
			}
			parts[i] = autoSurrogate(p, r)
		}
		path = strings.Join(parts, "/")
	}
	if hasQuery {
		parts := strings.Split(query, "&")
		for i, p := range parts {
			if p == "" {
				continue
			}
			if eq := strings.IndexByte(p, '='); eq >= 0 {
				parts[i] = p[:eq+1] + autoSurrogate(p[eq+1:], r)
			}
			// A query parameter without '=' is its own name; preserve it.
		}
		query = strings.Join(parts, "&")
	}
	if hasFragment {
		fragment = autoSurrogate(fragment, r)
	}
	out := scheme + "://" + authority + path
	if hasQuery {
		out += "?" + query
	}
	if hasFragment {
		out += "#" + fragment
	}
	return out
}

func genAuthority(authority string, r *rng) string {
	userinfo := ""
	hasUserinfo := false
	hostport := authority
	if i := strings.LastIndexByte(authority, '@'); i >= 0 {
		userinfo = authority[:i]
		hostport = authority[i+1:]
		hasUserinfo = true
	}
	if hasUserinfo {
		if i := strings.IndexByte(userinfo, ':'); i >= 0 {
			userinfo = autoSurrogate(userinfo[:i], r) + ":" + autoSurrogate(userinfo[i+1:], r)
		} else {
			userinfo = autoSurrogate(userinfo, r)
		}
	}
	host := hostport
	port := ""
	hasPort := false
	if strings.HasPrefix(hostport, "[") {
		if i := strings.IndexByte(hostport, ']'); i >= 0 {
			host = hostport[:i+1]
			if rest := hostport[i+1:]; strings.HasPrefix(rest, ":") {
				port = rest[1:]
				hasPort = true
			}
			inner := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
			if ip := net.ParseIP(inner); ip != nil && ip.To4() == nil {
				host = "[" + genIPv6(inner, r) + "]"
			} else {
				host = "[" + autoSurrogate(inner, r) + "]"
			}
		}
	} else if i := strings.LastIndexByte(hostport, ':'); i > 0 && strings.Count(hostport, ":") == 1 {
		port = hostport[i+1:]
		hasPort = true
		host = hostport[:i]
	}
	if host != "" && !strings.HasPrefix(host, "[") {
		if ip := net.ParseIP(host); ip != nil && ip.To4() != nil {
			host = genIPv4(host, r)
		} else if strings.EqualFold(host, "localhost") {
			// localhost is a local context marker, keep it.
		} else {
			host = genDomain(host, r)
		}
	}
	out := host
	if hasPort {
		out += ":" + port
	}
	if hasUserinfo {
		out = userinfo + "@" + out
	}
	return out
}

func genEmail(value string, r *rng) string {
	at := strings.LastIndexByte(value, '@')
	if at <= 0 || at == len(value)-1 {
		return autoSurrogate(value, r)
	}
	local := autoSurrogate(value[:at], r)
	domain := genDomain(value[at+1:], r)
	return local + "@" + domain
}

func genDomain(value string, r *rng) string {
	if value == "" {
		return value
	}
	if ip := net.ParseIP(value); ip != nil {
		if ip.To4() != nil {
			return genIPv4(value, r)
		}
		return genIPv6(value, r)
	}
	labels := strings.Split(value, ".")
	if len(labels) == 1 {
		return autoSurrogate(value, r)
	}
	for i := 0; i < len(labels)-1; i++ {
		if labels[i] == "" {
			continue
		}
		labels[i] = autoSurrogate(labels[i], r)
	}
	labels[len(labels)-1] = invalidTLD
	return strings.Join(labels, ".")
}

func genUUID(value string, r *rng) string {
	var hexPositions []int
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			hexPositions = append(hexPositions, i)
		}
	}
	if len(hexPositions) != uuidHexLen {
		return autoSurrogate(value, r)
	}
	upper := false
	hasLower, hasUpper := false, false
	for _, pos := range hexPositions {
		c := value[pos]
		if c >= 'a' && c <= 'f' {
			hasLower = true
		}
		if c >= 'A' && c <= 'F' {
			hasUpper = true
		}
	}
	if hasUpper && !hasLower {
		upper = true
	}
	digits := []byte(randHex(r, uuidHexLen, upper))
	// Version nibble (index 12) stays a valid version, preferring the original.
	origVersion := value[hexPositions[12]]
	if origVersion >= '1' && origVersion <= '8' {
		digits[12] = origVersion
	} else {
		digits[12] = byte('4')
	}
	// Variant nibble (index 16) stays in 8..b (case-insensitive).
	variant := []byte("89ab")
	if upper {
		variant = []byte("89AB")
	}
	digits[16] = variant[r.intn(len(variant))]
	out := []byte(value)
	for i, pos := range hexPositions {
		out[pos] = digits[i]
	}
	return string(out)
}

func genIP(value string, r *rng) string {
	if strings.Contains(value, ":") {
		return genIPv6(value, r)
	}
	return genIPv4(value, r)
}

func genIPv4(value string, r *rng) string {
	prefixes := []string{docIPPrefixV4a, docIPPrefixV4b, docIPPrefixV4c}
	for i := 0; i < MaxAttempts; i++ {
		out := prefixes[r.intn(len(prefixes))] + strconv.Itoa(1+r.intn(253))
		if out != value {
			return out
		}
	}
	return prefixes[0] + "1"
}

func genIPv6(value string, r *rng) string {
	upper := false
	hasLower, hasUpper := false, false
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'a' && c <= 'f' {
			hasLower = true
		}
		if c >= 'A' && c <= 'F' {
			hasUpper = true
		}
	}
	if hasUpper && !hasLower {
		upper = true
	}
	var parts []string
	if strings.Contains(value, "::") {
		// Compressed form: 2001:db8:: + four hextets (valid 128-bit address).
		parts = append(parts, "2001", "db8", "")
		for i := 0; i < 4; i++ {
			parts = append(parts, randHex(r, 4, upper))
		}
		return strings.Join(parts, ":")
	}
	parts = append(parts, "2001", "db8")
	for i := 0; i < 6; i++ {
		parts = append(parts, randHex(r, 4, upper))
	}
	return strings.Join(parts, ":")
}

func genMAC(value string, r *rng) string {
	sep := ":"
	count := strings.Count(value, ":")
	if count == 0 {
		if strings.Count(value, "-") == 5 {
			sep = "-"
		} else if strings.Count(value, ".") == 2 {
			sep = "."
		}
	}
	upper := false
	hasLower, hasUpper := false, false
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'a' && c <= 'f' {
			hasLower = true
		}
		if c >= 'A' && c <= 'F' {
			hasUpper = true
		}
	}
	if hasUpper && !hasLower {
		upper = true
	}
	octets := make([]int, 6)
	octets[0] = (r.intn(64) << 2) | 0x02
	for i := 1; i < 6; i++ {
		octets[i] = r.intn(256)
	}
	hex2 := func(v int) string {
		s := fmt.Sprintf("%02x", v)
		if upper {
			s = strings.ToUpper(s)
		}
		return s
	}
	if sep == "." {
		return hex2(octets[0]) + hex2(octets[1]) + "." + hex2(octets[2]) + hex2(octets[3]) + "." + hex2(octets[4]) + hex2(octets[5])
	}
	parts := make([]string, 6)
	for i, o := range octets {
		parts[i] = hex2(o)
	}
	return strings.Join(parts, sep)
}

func genSecret(value string, r *rng) string {
	if segs := strings.Split(value, "."); len(segs) == 3 && segs[0] != "" && segs[1] != "" && segs[2] != "" {
		if isBase64URL(segs[0]) && isBase64URL(segs[1]) && isBase64URL(segs[2]) {
			// Preserve the JWT header so the token still looks like a JWT;
			// replace the payload and signature with same-shape segments.
			return segs[0] + "." + base64URLSurrogate(segs[1], r) + "." + base64URLSurrogate(segs[2], r)
		}
	}
	for _, prefix := range []string{
		"sk-ant-", "sk-proj-", "ghp_", "gho_", "ghs_", "ghr_", "github_pat_",
		"AKIA", "ASIA", "AIza", "xoxb-", "xoxa-", "xoxp-", "xoxr-", "xoxs-",
		"ya29.A0", "ya29.", "sk-",
	} {
		if strings.HasPrefix(value, prefix) && len(value) > len(prefix) {
			return prefix + autoSurrogate(value[len(prefix):], r)
		}
	}
	return autoSurrogate(value, r)
}

func base64URLSurrogate(s string, r *rng) string {
	return autoSurrogate(s, r)
}

func isBase64URL(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func genPEM(value string, r *rng) string {
	lines := strings.Split(value, "\n")
	if len(lines) < 2 {
		return autoSurrogate(value, r)
	}
	for i, line := range lines {
		trimmed := strings.TrimRight(line, "\r")
		lf := ""
		if strings.HasSuffix(line, "\r") {
			lf = "\r"
		}
		start := strings.TrimSpace(trimmed)
		if start == "" || strings.HasPrefix(start, "-----") || isPEMHeader(start) {
			continue
		}
		lines[i] = autoSurrogate(trimmed, r) + lf
	}
	return strings.Join(lines, "\n")
}

func isPEMHeader(line string) bool {
	if i := strings.IndexByte(line, ':'); i > 0 {
		for j := 0; j < i; j++ {
			c := line[j]
			if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
				continue
			}
			return false
		}
		return true
	}
	return false
}

func genGeo(value string, r *rng) string {
	if strings.Contains(value, "°") || dmsLatRE.MatchString(value) {
		return genGeoDMS(value, r)
	}
	sepIdx := strings.IndexAny(value, ",;")
	if sepIdx < 0 {
		return autoSurrogate(value, r)
	}
	sep := value[sepIdx : sepIdx+1]
	leftRaw := value[:sepIdx]
	rightRaw := value[sepIdx+1:]
	left := strings.TrimSpace(leftRaw)
	right := strings.TrimSpace(rightRaw)
	lat, ok1 := replaceCoord(left, geoLatMax, r)
	lon, ok2 := replaceCoord(right, geoLonMax, r)
	if !ok1 || !ok2 {
		return autoSurrogate(value, r)
	}
	leftLead := leftRaw[:len(leftRaw)-len(strings.TrimLeft(leftRaw, " \t"))]
	leftTrail := leftRaw[len(strings.TrimRight(leftRaw, " \t")):]
	rightLead := rightRaw[:len(rightRaw)-len(strings.TrimLeft(rightRaw, " \t"))]
	rightTrail := rightRaw[len(strings.TrimRight(rightRaw, " \t")):]
	return leftLead + lat + leftTrail + sep + rightLead + lon + rightTrail
}

func replaceCoord(s string, max float64, r *rng) (string, bool) {
	origSign := ""
	body := s
	if body == "" {
		return "", false
	}
	if body[0] == '+' || body[0] == '-' {
		origSign = body[:1]
		body = body[1:]
	}
	dot := strings.IndexByte(body, '.')
	intPart := body
	fracPart := ""
	if dot >= 0 {
		intPart = body[:dot]
		fracPart = body[dot+1:]
	}
	if !allDigits(intPart) || (dot >= 0 && (fracPart == "" || !allDigits(fracPart))) {
		return "", false
	}
	fracDigits := len(fracPart)
	if fracDigits < geoMinFractionDigits || fracDigits > geoMaxFractionDigits {
		return "", false
	}
	scale := int64(1)
	for i := 0; i < fracDigits; i++ {
		scale *= 10
	}
	maxInt := int64(max * float64(scale))
	if maxInt <= 0 {
		return "", false
	}
	// #nosec G115 -- maxInt is positive int64 and modulo bound fits int64
	val := int64(r.uint64() % uint64(maxInt+1))
	width := len(intPart)
	if width == 0 {
		width = 1
	}
	whole := val / scale
	frac := val % scale
	intStr := strconv.FormatInt(whole, 10)
	if len(intStr) < width {
		intStr = strings.Repeat("0", width-len(intStr)) + intStr
	}
	fracStr := strconv.FormatInt(frac, 10)
	if len(fracStr) < fracDigits {
		fracStr = strings.Repeat("0", fracDigits-len(fracStr)) + fracStr
	}
	return origSign + intStr + "." + fracStr, true
}

func genGeoDMS(value string, r *rng) string {
	changed := false
	out := dmsLatRE.ReplaceAllStringFunc(value, func(m string) string {
		sub := dmsLatRE.FindStringSubmatch(m)
		if sub == nil {
			return m
		}
		changed = true
		return rebuildDMS(sub, 0, 90, r)
	})
	out = dmsLonRE.ReplaceAllStringFunc(out, func(m string) string {
		sub := dmsLonRE.FindStringSubmatch(m)
		if sub == nil {
			return m
		}
		return rebuildDMS(sub, 0, 180, r)
	})
	if !changed {
		return autoSurrogate(value, r)
	}
	return out
}

func rebuildDMS(sub []string, minDeg, maxDeg int, r *rng) string {
	degWidth := len(sub[1])
	minWidth := len(sub[3])
	secPrecision := 0
	secSep := "."
	if sub[5] != "" {
		if i := strings.IndexAny(sub[5], ".,"); i >= 0 {
			secSep = sub[5][i : i+1]
			secPrecision = len(sub[5]) - i - 1
		}
	}
	deg := minDeg + r.intn(maxDeg-minDeg+1)
	minutes := r.intn(60)
	secInt := r.intn(60)
	if deg == maxDeg {
		minutes, secInt = 0, 0
	}
	degStr := strconv.Itoa(deg)
	if len(degStr) < degWidth {
		degStr = strings.Repeat("0", degWidth-len(degStr)) + degStr
	}
	minStr := strconv.Itoa(minutes)
	if len(minStr) < minWidth {
		minStr = strings.Repeat("0", minWidth-len(minStr)) + minStr
	}
	secStr := strconv.Itoa(secInt)
	if len(secStr) < 2 {
		secStr = "0" + secStr
	}
	if secPrecision > 0 {
		frac := randDigits(r, secPrecision)
		// Keep subsequent draws unchanged when this coordinate is at the limit.
		if deg == maxDeg {
			frac = strings.Repeat("0", secPrecision)
		}
		secStr += secSep + frac
	}
	return degStr + sub[2] + minStr + sub[4] + secStr + sub[6] + sub[7]
}

func genAddress(value string, r *rng) string {
	var b strings.Builder
	i := 0
	for i < len(value) {
		c := value[i]
		if isAlphaRuneStart(c) {
			j := i
			for j < len(value) {
				rn, size := utf8.DecodeRuneInString(value[j:])
				if unicode.IsLetter(rn) || rn == '-' {
					j += size
					continue
				}
				break
			}
			tok := value[i:j]
			lower := strings.ToLower(strings.Trim(tok, "-"))
			if isAddressKeyword(lower) {
				b.WriteString(tok)
			} else {
				var sub strings.Builder
				parts := strings.Split(tok, "-")
				for k, p := range parts {
					if k > 0 {
						sub.WriteByte('-')
					}
					if p != "" {
						sub.WriteString(autoSurrogate(p, r))
					}
				}
				b.WriteString(sub.String())
			}
			i = j
			continue
		}
		if c >= '0' && c <= '9' {
			j := i
			for j < len(value) && value[j] >= '0' && value[j] <= '9' {
				j++
			}
			width := j - i
			s := randDigits(r, width)
			if len(s) > 0 && s == value[i:j] {
				s = strconv.Itoa(r.intn(9)+1) + s[1:]
			}
			b.WriteString(s)
			i = j
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func isAlphaRuneStart(c byte) bool {
	return c >= 0x80 || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
}

func isAddressKeyword(lower string) bool {
	switch lower {
	case "г", "город", "ул", "улица", "пр", "пр-т", "проспект", "пер", "переулок",
		"ш", "шоссе", "бульвар", "б", "б-р", "наб", "набережная", "пл", "площадь",
		"проезд", "тупик", "д", "дом", "кв", "квартира", "оф", "офис", "пом",
		"помещение", "обл", "область", "край", "респ", "республика", "р-н", "район",
		"пос", "поселок", "с", "село", "дер", "деревня", "стр", "строение", "корп",
		"корпус", "литер", "эт", "этаж", "ком", "комната", "st", "street", "rd",
		"road", "ave", "avenue", "blvd", "boulevard", "dr", "drive", "ln", "lane",
		"ct", "court", "pl", "place", "way", "apt", "apartment", "ste", "suite",
		"unit", "bldg", "building", "fl", "floor", "city", "state", "zip",
		"zipcode", "postal", "code":
		return true
	}
	return false
}

func genPhone(value string, r *rng) string {
	var digitPositions []int
	for i := 0; i < len(value); i++ {
		if value[i] >= '0' && value[i] <= '9' {
			digitPositions = append(digitPositions, i)
		}
	}
	if len(digitPositions) == 0 {
		return value
	}
	preserve := 0
	if len(digitPositions) > 0 {
		if value[0] == '+' {
			// Preserve the country code digits up to the first separator.
			n := 0
			idx := 1
			for idx < len(value) && value[idx] >= '0' && value[idx] <= '9' && n < 3 {
				idx++
				n++
			}
			if idx < len(value) && (value[idx] < '0' || value[idx] > '9') {
				preserve = n
			} else if n > 0 {
				preserve = 1
			}
		} else if value[0] == '8' && len(value) > 1 && (value[1] < '0' || value[1] > '9') {
			preserve = 1
		}
	}
	out := []byte(value)
	seen := 0
	for _, pos := range digitPositions {
		seen++
		if seen <= preserve {
			continue
		}
		out[pos] = differentDigit(r, out[pos])
	}
	return string(out)
}

func genBIK(value string, r *rng) string {
	if !allDigits(value) || len(value) != accountBIKDigits {
		return genDigitsSameShape(value, r)
	}
	// Preserve "04" and the last three branch digits (the account control
	// key depends on them); randomize the middle region digits.
	b := []byte(value)
	for i := 2; i < 6; i++ {
		// #nosec G115 -- r.intn(10) is 0..9
		b[i] = byte('0' + r.intn(10))
	}
	return string(b)
}

func genDigitsSameShape(value string, r *rng) string {
	out := []byte(value)
	for i := 0; i < len(out); i++ {
		if out[i] >= '0' && out[i] <= '9' {
			out[i] = differentDigit(r, out[i])
		}
	}
	return string(out)
}

// differentDigit returns a random ASCII digit that differs from orig.
func differentDigit(r *rng, orig byte) byte {
	d := r.intn(9)
	if d >= int(orig-'0') {
		d++
	}
	// #nosec G115 -- digits are 0..9
	return byte('0' + d)
}

func genIBAN(value string, r *rng) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) < ibanMinLen || len(trimmed) > ibanMaxLen {
		return autoSurrogate(value, r)
	}
	country := strings.ToUpper(trimmed[:2])
	if country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
		return autoSurrogate(value, r)
	}
	bban := trimmed[4:]
	var b strings.Builder
	b.Grow(len(bban))
	for i := 0; i < len(bban); i++ {
		c := bban[i]
		switch {
		case c >= '0' && c <= '9':
			// #nosec G115 -- r.intn(10) is 0..9
			b.WriteByte(byte('0' + r.intn(10)))
		case c >= 'A' && c <= 'Z':
			// #nosec G115 -- r.intn(26) is 0..25
			b.WriteByte(byte('A' + r.intn(26)))
		case c >= 'a' && c <= 'z':
			// #nosec G115 -- r.intn(26) is 0..25
			b.WriteByte(byte('A' + r.intn(26)))
		default:
			return autoSurrogate(value, r)
		}
	}
	newBBAN := b.String()
	check := ibanCheckDigits(country, newBBAN)
	return country + check + newBBAN
}

func repairIBAN(value string) string {
	if len(value) < ibanMinLen || len(value) > ibanMaxLen {
		return value
	}
	upper := strings.ToUpper(value)
	country := upper[:2]
	if country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
		return value
	}
	bban := upper[4:]
	for i := 0; i < len(bban); i++ {
		c := bban[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return value
		}
	}
	return country + ibanCheckDigits(country, bban) + bban
}

func findBIK(text string, start int, value string) string {
	if text == "" {
		return ""
	}
	from := start - MaxTextWindow
	if from < 0 {
		from = 0
	}
	to := start + len(value) + MaxExternalContext
	if to > len(text) {
		to = len(text)
	}
	window := text[from:to]
	matches := bikContextRE.FindAllStringSubmatch(window, -1)
	if len(matches) == 0 {
		return ""
	}
	bik := matches[len(matches)-1][1]
	if !ValidBIK(bik) {
		return ""
	}
	return bik
}

func genBank(value string, ctx Context, r *rng) string {
	if ValidIBAN(value) {
		return genIBAN(value, r)
	}
	if allDigits(value) {
		switch len(value) {
		case accountDigits:
			c, err := Compile(Rule{Kind: KindDigits, Checksum: ChecksumAccount}, "ACCOUNT")
			if err == nil {
				return c.repairChecksum(genDigitsSameShape(value, r), ctx)
			}
		case ogrnDigits:
			c, err := Compile(Rule{Kind: KindDigits, Checksum: ChecksumOGRN}, "OGRN")
			if err == nil {
				return c.repairChecksum(genDigitsSameShape(value, r), ctx)
			}
		case ogrnipDigits:
			c, err := Compile(Rule{Kind: KindDigits, Checksum: ChecksumOGRNIP}, "OGRNIP")
			if err == nil {
				return c.repairChecksum(genDigitsSameShape(value, r), ctx)
			}
		case accountBIKDigits:
			return genBIK(value, r)
		}
	}
	return autoSurrogate(value, r)
}

func adaptCase(orig, picked string) string {
	if picked == "" {
		return picked
	}
	first, _ := utf8.DecodeRuneInString(orig)
	upperCount, lowerCount := 0, 0
	for _, r := range orig {
		if unicode.IsUpper(r) {
			upperCount++
		} else if unicode.IsLower(r) {
			lowerCount++
		}
	}
	switch {
	case upperCount > 0 && lowerCount == 0:
		return strings.ToUpper(picked)
	case lowerCount > 0 && upperCount == 0:
		return strings.ToLower(picked)
	case unicode.IsUpper(first):
		runes := []rune(strings.ToLower(picked))
		if len(runes) == 0 {
			return picked
		}
		runes[0] = unicode.ToUpper(runes[0])
		return string(runes)
	default:
		return picked
	}
}

// genAccount substitutes a Russian 20-digit bank account while preserving the
// balance account and currency positions (1-8) and recalculating the control
// key for the BIK found in the surrounding text or the rule.
func genAccount(value string, ctx Context, r *rng) string {
	if !allDigits(value) || len(value) != accountDigits {
		return genDigitsSameShape(value, r)
	}
	d := digitsOnly(value)
	for i := 8; i < accountDigits; i++ {
		d[i] = r.intn(10)
	}
	bik := findBIK(ctx.Text, ctx.Start, value)
	if !ValidBIK(bik) {
		bik = bikCountryPrefix + "0000000"
	}
	d = repairAccount(d, bik)
	return writeDigits(value, d)
}

// genCard substitutes a payment card number while keeping the first digit
// (card network family) and the separator layout, and recalculating the Luhn
// check digit.
func genCard(value string, r *rng) string {
	d := digitsOnly(value)
	if len(d) < luhnMinDigits || len(d) > luhnMaxDigits {
		return autoSurrogate(value, r)
	}
	if d[0] == 0 {
		d[0] = 4
	}
	for i := 1; i < len(d)-1; i++ {
		d[i] = r.intn(10)
	}
	sum := 0
	for i := 0; i < len(d)-1; i++ {
		v := d[i]
		if (len(d)-1-i)%2 == 1 {
			v *= 2
			if v > luhnDoubleThreshold {
				v -= luhnDoubleThreshold
			}
		}
		sum += v
	}
	d[len(d)-1] = (checksumDivisor - sum%checksumDivisor) % checksumDivisor
	return writeDigits(value, d)
}

// EOF: "structured.go"
