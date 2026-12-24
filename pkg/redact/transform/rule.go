// File: "rule.go"

package transform

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/pkg/redact/dict"
)

// Rule is the declarative replacement rule used by redaction templates.
type Rule struct {
	// Kind selects the generator: auto, chars, digits, letters, path, url,
	// email, domain, uuid, ip, ipv4, ipv6, mac, secret, password, pem, geo,
	// address, phone, person, login, dictionary, keep, inn, snils, card,
	// bik, iban, account, bank, ogrn or ogrnip.
	Kind string `json:"kind,omitempty" yaml:"kind,omitempty"`

	// Classes maps source character-class specs to target character-class
	// specs (for example "0-9": "0-9" or "A-Z": "A-Z"). Only the "chars" rule
	// reads it; characters matching no class are preserved.
	Classes map[string]string `json:"classes,omitempty" yaml:"classes,omitempty"`

	// Preserve lists characters that are always kept verbatim.
	Preserve string `json:"preserve,omitempty" yaml:"preserve,omitempty"`

	// Checksum names a checksum to keep valid after digit substitution
	// (inn, inn10, inn12, snils, luhn, iban, ogrn, ogrnip, account).
	Checksum string `json:"checksum,omitempty" yaml:"checksum,omitempty"`

	// Dictionary names the dictionary used by the "dictionary" rule.
	Dictionary string `json:"dictionary,omitempty" yaml:"dictionary,omitempty"`

	// BIK optionally supplies the Russian BIK for the "account" checksum
	// when the surrounding text does not contain one.
	BIK string `json:"bik,omitempty" yaml:"bik,omitempty"`
}

// Context carries deterministic generation inputs and optional lookup data.
type Context struct {
	// Kind is the entity kind (INN, PATH, EMAIL, ...).
	Kind string

	// Seq is the per-engine sequence number; different sequence values make
	// different substitutions for different source values.
	Seq int

	// Nonce is a per-engine random seed.
	Nonce []byte

	// Dict is the optional user-supplied dictionary set.
	Dict *dict.Set

	// Text and Start describe the source text around the value; they are
	// used only for contextual checksum repair (for example a nearby BIK).
	Text  string
	Start int
}

// Compiled is an immutable compiled replacement rule.
type Compiled struct {
	rule            Rule
	kind            string
	classes         []classMap
	preserve        map[rune]bool
	fallbackLetters bool
	checksum        string
	dictionary      string
}

// Rule returns a copy of the source rule.
func (c *Compiled) Rule() Rule {
	if c == nil {
		return Rule{}
	}
	out := c.rule
	if c.rule.Classes != nil {
		out.Classes = make(map[string]string, len(c.rule.Classes))
		for k, v := range c.rule.Classes {
			out.Classes[k] = v
		}
	}
	return out
}

// Kind returns the resolved generator kind.
func (c *Compiled) Kind() string {
	if c == nil {
		return ""
	}
	return c.kind
}

// Checksum returns the configured checksum name.
func (c *Compiled) Checksum() string {
	if c == nil {
		return ""
	}
	return c.checksum
}

// Compile validates a rule and resolves "auto" for the given entity kind.
func Compile(rule Rule, kind string) (*Compiled, error) {
	kind = strings.ToUpper(strings.TrimSpace(kind))
	rule.Kind = strings.ToLower(strings.TrimSpace(rule.Kind))
	if rule.Kind == "" || rule.Kind == KindAuto {
		rule = DefaultRule(kind)
	}
	rule.Kind = strings.ToLower(strings.TrimSpace(rule.Kind))
	c := &Compiled{rule: rule, kind: rule.Kind, preserve: map[rune]bool{}}
	for _, r := range rule.Preserve {
		c.preserve[r] = true
	}
	switch rule.Kind {
	case KindChars:
		if err := c.compileClasses(rule.Classes, true); err != nil {
			return nil, err
		}
	case KindDigits, KindInn, KindSnils, KindCard, KindAccount, KindOgrn, KindOgrnip:
		if rule.Kind == KindDigits && rule.Checksum == "" {
			rule.Checksum = ""
		}
		if rule.Kind != KindDigits {
			rule.Checksum = kindChecksum(rule.Kind)
		}
		c.rule = rule
		if err := c.compileDefaultClasses(); err != nil {
			return nil, err
		}
	case KindLetters:
		if err := c.compileClasses(map[string]string{
			"a-z": "a-z", "A-Z": "A-Z", "а-яё": "а-яё", "А-ЯЁ": "А-ЯЁ",
			"α-ω": "α-ω", "Α-Ω": "Α-Ω",
		}, true); err != nil {
			return nil, err
		}
	case KindPassword, KindPerson, KindLogin:
		if err := c.compileDefaultClasses(); err != nil {
			return nil, err
		}
	case KindPath, KindURL, KindEmail, KindDomain, KindUUID, KindIP, KindIPv4,
		KindIPv6, KindMAC, KindSecret, KindPEM, KindGeo,
		KindAddress, KindPhone, KindBik, KindIban,
		KindBank, KindKeep:
		// Structured generators do not use character classes.
	case KindDictionary:
		if !dict.ValidName(rule.Dictionary) {
			return nil, errors.New("transform: dictionary rule requires a valid dictionary name")
		}
		c.dictionary = rule.Dictionary
		if err := c.compileDefaultClasses(); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("transform: unknown rule kind")
	}
	if rule.Kind != KindDigits && rule.Checksum != "" {
		if !validChecksumName(rule.Checksum) {
			return nil, errors.New("transform: unknown checksum name")
		}
		c.checksum = strings.ToLower(strings.TrimSpace(rule.Checksum))
	} else if rule.Kind == KindDigits && rule.Checksum != "" {
		if !validChecksumName(rule.Checksum) {
			return nil, errors.New("transform: unknown checksum name")
		}
		c.checksum = strings.ToLower(strings.TrimSpace(rule.Checksum))
	}
	return c, nil
}

func (c *Compiled) compileDefaultClasses() error {
	return c.compileClassesFromPairs(defaultCharClasses, true)
}

func (c *Compiled) compileClasses(classes map[string]string, fallback bool) error {
	if len(classes) == 0 {
		return c.compileDefaultClasses()
	}
	keys := make([]string, 0, len(classes))
	for k := range classes {
		keys = append(keys, k)
	}
	sortStrings(keys)
	pairs := make([][2]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, [2]string{k, classes[k]})
	}
	return c.compileClassesFromPairs(pairs, fallback)
}

func (c *Compiled) compileClassesFromPairs(pairs [][2]string, fallback bool) error {
	c.classes = c.classes[:0]
	for _, pair := range pairs {
		src, err := parseCharSet(pair[0])
		if err != nil {
			return errors.New("transform: invalid source character class")
		}
		dst, err := parseCharSet(pair[1])
		if err != nil {
			return errors.New("transform: invalid target character class")
		}
		runes := dst.runes()
		if len(runes) == 0 {
			return errors.New("transform: empty target character class")
		}
		c.classes = append(c.classes, classMap{source: src, target: dst, targetRunes: runes})
	}
	c.fallbackLetters = fallback
	return nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func validChecksumName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case ChecksumINN, ChecksumINN10, ChecksumINN12, ChecksumSNILS, ChecksumLuhn,
		ChecksumIBAN, ChecksumOGRN, ChecksumOGRNIP, ChecksumAccount,
		ChecksumVIN, ChecksumCNID, ChecksumUSCC, ChecksumUSABA,
		ChecksumJPMyNumber, ChecksumJPCorporate:
		return true
	default:
		return false
	}
}

func kindChecksum(kind string) string {
	switch kind {
	case KindInn:
		return ChecksumINN
	case KindSnils:
		return ChecksumSNILS
	case KindCard:
		return ChecksumLuhn
	case KindAccount:
		return ChecksumAccount
	case KindOgrn:
		return ChecksumOGRN
	case KindOgrnip:
		return ChecksumOGRNIP
	default:
		return ""
	}
}

// DefaultRule returns the default replacement rule for an entity kind.
func DefaultRule(kind string) Rule {
	switch strings.ToUpper(strings.TrimSpace(kind)) {
	case "PATH":
		return Rule{Kind: KindPath}
	case "URL":
		return Rule{Kind: KindURL}
	case "EMAIL":
		return Rule{Kind: KindEmail}
	case "DOMAIN":
		return Rule{Kind: KindDomain}
	case "UUID":
		return Rule{Kind: KindUUID}
	case "IP":
		return Rule{Kind: KindIP}
	case "IPV4":
		return Rule{Kind: KindIPv4}
	case "IPV6":
		return Rule{Kind: KindIPv6}
	case "MAC":
		return Rule{Kind: KindMAC}
	case "SECRET", "TOKEN":
		return Rule{Kind: KindSecret}
	case "PASSWORD":
		return Rule{Kind: KindPassword}
	case "PRIVATE_KEY":
		return Rule{Kind: KindPEM}
	case "PHONE":
		return Rule{Kind: KindPhone}
	case "GEO", "COORD":
		return Rule{Kind: KindGeo}
	case "ADDRESS":
		return Rule{Kind: KindAddress}
	case "FIO", "PERSON", "NAME":
		return Rule{Kind: KindPerson}
	case "LOGIN", "USER", "USERNAME":
		return Rule{Kind: KindLogin}
	case "INN":
		return Rule{Kind: KindDigits, Checksum: ChecksumINN}
	case "SNILS":
		return Rule{Kind: KindDigits, Checksum: ChecksumSNILS}
	case "CARD":
		return Rule{Kind: KindCard}
	case "BIK":
		return Rule{Kind: KindBik}
	case "IBAN":
		return Rule{Kind: KindIban}
	case "ACCOUNT":
		return Rule{Kind: KindAccount}
	case "OGRN":
		return Rule{Kind: KindDigits, Checksum: ChecksumOGRN}
	case "OGRNIP":
		return Rule{Kind: KindDigits, Checksum: ChecksumOGRNIP}
	case "BANK":
		return Rule{Kind: KindBank}
	default:
		return Rule{Kind: KindChars}
	}
}

// Apply compiles the rule for ctx.Kind and substitutes value.
func Apply(rule Rule, value string, ctx Context) (string, error) {
	c, err := Compile(rule, ctx.Kind)
	if err != nil {
		return "", err
	}
	return c.Apply(value, ctx), nil
}

// Apply produces a deterministic format-preserving substitution.
func (c *Compiled) Apply(value string, ctx Context) string {
	if c == nil || value == "" {
		return value
	}
	if c.kind == KindKeep {
		return value
	}
	if len(value) > MaxPEMBytes && c.kind != KindPEM {
		return value
	}
	last := ""
	for attempt := 0; attempt < MaxAttempts; attempt++ {
		r := newRNG(c.seed(ctx, value, attempt))
		out := c.generate(value, ctx, r)
		if out == "" {
			last = value
			continue
		}
		last = out
		if out != value && (len(value) < 2 || !strings.Contains(out, value)) {
			return out
		}
	}
	return last
}

func (c *Compiled) seed(ctx Context, value string, attempt int) string {
	sum := sha256.Sum256([]byte(value))
	return string(ctx.Nonce) + "|" + ctx.Kind + "|" + itoa(ctx.Seq) + "|" + c.kind + "|" + itoa(attempt) + "|" + hex.EncodeToString(sum[:16])
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [maxDecimalDigits]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (c *Compiled) generate(value string, ctx Context, r *rng) string {
	switch c.kind {
	case KindChars, KindDigits, KindLetters, KindPassword, KindPerson, KindLogin:
		out := c.applyChars(value, r)
		if c.checksum != "" {
			out = c.repairChecksum(out, ctx)
		}
		return out
	case KindDictionary:
		if ctx.Dict != nil {
			if picked, ok := ctx.Dict.Pick(c.dictionary, c.seed(ctx, value, 0), value); ok {
				if adjusted := adaptCase(value, picked); adjusted != value {
					return adjusted
				}
			}
		}
		out := c.applyChars(value, r)
		if c.checksum != "" {
			out = c.repairChecksum(out, ctx)
		}
		return out
	case KindPath:
		return genPath(value, r)
	case KindURL:
		return genURL(value, r)
	case KindEmail:
		return genEmail(value, r)
	case KindDomain:
		return genDomain(value, r)
	case KindUUID:
		return genUUID(value, r)
	case KindIP:
		return genIP(value, r)
	case KindIPv4:
		return genIPv4(value, r)
	case KindIPv6:
		return genIPv6(value, r)
	case KindMAC:
		return genMAC(value, r)
	case KindSecret:
		return genSecret(value, r)
	case KindPEM:
		return genPEM(value, r)
	case KindGeo:
		return genGeo(value, r)
	case KindAddress:
		return genAddress(value, r)
	case KindPhone:
		return genPhone(value, r)
	case KindBik:
		return genBIK(value, r)
	case KindIban:
		return genIBAN(value, r)
	case KindBank:
		return genBank(value, ctx, r)
	case KindAccount:
		return genAccount(value, ctx, r)
	case KindCard:
		return genCard(value, r)
	case KindInn, KindSnils, KindOgrn, KindOgrnip:
		out := c.applyChars(value, r)
		if c.checksum != "" {
			out = c.repairChecksum(out, ctx)
		}
		return out
	default:
		return c.applyChars(value, r)
	}
}

// applyChars maps every rune through the configured character classes.
func (c *Compiled) applyChars(value string, r *rng) string {
	var b strings.Builder
	b.Grow(len(value))
	for len(value) > 0 {
		ch, size := utf8.DecodeRuneInString(value)
		value = value[size:]
		if c.preserve[ch] {
			b.WriteRune(ch)
			continue
		}
		mapped := false
		for _, cm := range c.classes {
			if cm.source.contains(ch) {
				pick := r.pickRune(cm.targetRunes, ch)
				b.WriteRune(pick)
				mapped = true
				break
			}
		}
		if mapped {
			continue
		}
		if c.fallbackLetters && unicode.IsLetter(ch) {
			pick := fallbackLetterWith(ch, r)
			b.WriteRune(pick)
			continue
		}
		b.WriteRune(ch)
	}
	return b.String()
}

func fallbackLetterWith(ch rune, r *rng) rune {
	for _, sc := range scriptRanges {
		if ch >= sc.lo && ch <= sc.hi {
			span := int(sc.hi-sc.lo) + 1
			for i := 0; i < 8; i++ {
				// #nosec G115 -- r.intn(span) is less than span and the script range fits a rune
				p := sc.lo + rune(r.intn(span))
				if p != ch {
					return p
				}
			}
		}
	}
	return ch
}

// repairChecksum recalculates a checksum inside an already substituted value.
func (c *Compiled) repairChecksum(value string, ctx Context) string {
	switch c.checksum {
	case ChecksumINN, ChecksumINN10, ChecksumINN12:
		d := digitsOnly(value)
		switch {
		case len(d) == innDigits10 && c.checksum != ChecksumINN12:
			d[9] = innCheckDigit(d[:9], innWeights11[:9])
		case len(d) == innDigits12 && c.checksum != ChecksumINN10:
			d[10] = innCheckDigit(d[:10], innWeights11[:10])
			d[11] = innCheckDigit(d[:11], innWeights12[:11])
		default:
			return value
		}
		return writeDigits(value, d)
	case ChecksumSNILS:
		d := digitsOnly(value)
		if len(d) != snilsDigits {
			return value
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
		d[9] = sum / 10
		d[10] = sum % 10
		return writeDigits(value, d)
	case ChecksumLuhn:
		d := digitsOnly(value)
		if len(d) < luhnMinDigits || len(d) > luhnMaxDigits {
			return value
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
	case ChecksumOGRN:
		d := digitsOnly(value)
		if len(d) != ogrnDigits {
			return value
		}
		rem := 0
		for i := 0; i < 12; i++ {
			rem = (rem*checksumDivisor + d[i]) % ogrnModulus
		}
		d[12] = rem % checksumDivisor
		return writeDigits(value, d)
	case ChecksumOGRNIP:
		d := digitsOnly(value)
		if len(d) != ogrnipDigits {
			return value
		}
		rem := 0
		for i := 0; i < 14; i++ {
			rem = (rem*checksumDivisor + d[i]) % ogrnipModulus
		}
		d[14] = rem % checksumDivisor
		return writeDigits(value, d)
	case ChecksumAccount:
		d := digitsOnly(value)
		if len(d) != accountDigits {
			return value
		}
		bik := c.rule.BIK
		if !ValidBIK(bik) {
			bik = findBIK(ctx.Text, ctx.Start, value)
		}
		if !ValidBIK(bik) {
			bik = bikCountryPrefix + "0000000"
		}
		repairAccount(d, bik)
		return writeDigits(value, d)
	case ChecksumIBAN:
		return repairIBAN(value)
	case ChecksumVIN:
		if len(value) != 17 {
			return value
		}
		check, ok := vinCheckChar(value)
		if !ok {
			return value
		}
		b := []byte(strings.ToUpper(value))
		b[8] = check
		return string(b)
	case ChecksumCNID:
		return repairCNID(value)
	case ChecksumUSCC:
		return repairUSCC(value)
	case ChecksumUSABA:
		return repairUSABA(value)
	case ChecksumJPMyNumber:
		return repairJPMyNumber(value)
	case ChecksumJPCorporate:
		return repairJPCorporateNumber(value)
	default:
		return value
	}
}

// EOF: "rule.go"
