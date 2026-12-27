package transform // import "github.com/azorg/we/pkg/redact/transform"

Package transform implements direct format-preserving substitution rules for
redaction.

A Rule describes what characters of a sensitive value may be replaced with which
characters (a character-class map), which characters are preserved verbatim,
whether a checksum must remain valid, or a structured generator for a known
value category (path, URL, email, UUID, IP address, MAC address, access token,
password, PEM private key, coordinates, address, phone number).

Every substitution keeps the shape and category of the original value:
digits stay digits, letters keep their script and case, separators stay in
place, paths keep their type, nesting and extension, URLs keep their scheme,
query parameter names and structure, UUIDs keep their version and variant,
IP addresses use documentation ranges, MAC addresses use a locally administered
prefix, and checksummed identifiers (INN, SNILS, OGRN, OGRNIP, payment cards,
IBAN, Russian bank account) keep a valid checksum.

Reverse restoration is not performed here: the engine maps every substitution
back to the original value through its in-memory vault.

The package has no external dependencies and no built-in word lists.
A dictionary rule receives user-supplied dictionaries through Context.

CONSTANTS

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
    Checksum names for structured identifiers beyond the original set.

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
)
    Fixed limits, algorithm tables and format constants.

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
    Supported rule kinds and checksum names.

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
    Checksum names accepted in Rule.Checksum.


FUNCTIONS

func Apply(rule Rule, value string, ctx Context) (string, error)
    Apply compiles the rule for ctx.Kind and substitutes value.

func ValidAccount(s, bik string) bool
    ValidAccount reports whether s is a 20-digit Russian bank account whose
    control key matches BIK (9 digits). Without a BIK the checksum cannot be
    verified and the function returns false.

func ValidBIK(s string) bool
    ValidBIK reports whether s is a 9-digit Russian BIK ("04" country prefix).

func ValidCNID(s string) bool
    ValidCNID reports whether s is an 18-character Chinese resident identity
    number with a valid GB 11643-1999 checksum (last character may be X).

func ValidIBAN(s string) bool
    ValidIBAN reports whether s is an IBAN with a valid mod-97 checksum and a
    plausible country-specific length.

func ValidINN(s string) bool
    ValidINN reports whether s is a 10- or 12-digit Russian INN with a valid
    checksum.

func ValidJPCorporateNumber(s string) bool
    ValidJPCorporateNumber reports whether s is a 13-digit Japanese Corporate
    Number with a valid leading check digit.

func ValidJPMyNumber(s string) bool
    ValidJPMyNumber reports whether s is a 12-digit Japanese My Number with a
    valid check digit (final digit).

func ValidLuhn(s string) bool
    ValidLuhn reports whether s is a 13-19 digit payment card number with a
    valid Luhn checksum. Spaces and hyphens are ignored.

func ValidOGRN(s string) bool
    ValidOGRN reports whether s is a 13-digit OGRN with a valid checksum.

func ValidOGRNIP(s string) bool
    ValidOGRNIP reports whether s is a 15-digit OGRNIP with a valid checksum.

func ValidSNILS(s string) bool
    ValidSNILS reports whether s is an 11-digit SNILS number (formatted with
    optional separators) with a valid checksum.

func ValidUSABA(s string) bool
    ValidUSABA reports whether s is a 9-digit US ABA routing number with a valid
    checksum.

func ValidUSCC(s string) bool
    ValidUSCC reports whether s is an 18-character Chinese unified social credit
    code with a valid GB 32100-2015 checksum.

func ValidVINChecksum(s string) bool
    ValidVINChecksum reports whether s is a well-formed VIN with a valid ISO
    check digit at position 9.

func ValidVINFormat(s string) bool
    ValidVINFormat reports whether s is a 17-character VIN using the allowed
    alphabet (letters I, O and Q are excluded).


TYPES

type Compiled struct {
	// Has unexported fields.
}
    Compiled is an immutable compiled replacement rule.

func Compile(rule Rule, kind string) (*Compiled, error)
    Compile validates a rule and resolves "auto" for the given entity kind.

func (c *Compiled) Apply(value string, ctx Context) string
    Apply produces a deterministic format-preserving substitution.

func (c *Compiled) Checksum() string
    Checksum returns the configured checksum name.

func (c *Compiled) Kind() string
    Kind returns the resolved generator kind.

func (c *Compiled) Rule() Rule
    Rule returns a copy of the source rule.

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
    Context carries deterministic generation inputs and optional lookup data.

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
    Rule is the declarative replacement rule used by redaction templates.

func DefaultRule(kind string) Rule
    DefaultRule returns the default replacement rule for an entity kind.

