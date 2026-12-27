package detect // import "github.com/azorg/we/pkg/redact/detect"

Package detect implements the redaction template library: declarative detection
templates with an optional sensitive-span capture, validators, context checks
and a replacement rule, plus a loader for external YAML/JSON/TXT libraries.

The embedded library (embedded.yaml) provides a zero-config baseline for Russian
and international identifiers without built-in name or language dictionaries:
Russian INN, SNILS, internal and foreign passports, birth and marriage
certificates, BIK, bank accounts, KPP, OGRN, OGRNIP, IBAN, payment cards,
email, URLs with credentials or secret query values, file paths for
Linux/macOS/Windows/UNC, Russian and international street addresses, Russian
and international postal codes, GPS coordinates in decimal and DMS form, UUID,
IP addresses, MAC addresses, phones, FIO, logins, usernames, API tokens/JWT,
passwords and PEM private keys.

A template describes a complex expression and the sensitive part inside it
(for example a Russian passport match keeps the word "паспорт" but replaces
only the series and number), the validators and context checks that must hold,
and the transform.Rule used for substitution.

The package only detects spans; substitution is performed by the
pkg/redact/transform package through the root engine.

CONSTANTS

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

	// MaxDomainLabelLen bounds one domain label.
	MaxDomainLabelLen = 63

	// DomainContextPrefix is how many bytes before a match are inspected.
	DomainContextPrefix = 24

	// MaxDecimalDigits fits a uint64 decimal representation.
	MaxDecimalDigits = 20
)
    Limits, structural constants and entity kind names.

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
    Entity kind names used by the embedded library and templates.

const (
	// DefaultCaptureName is the capture group name preferred when a template
	// does not set capture or captures.
	DefaultCaptureName = "secret"

	// DefaultPriority is the default template priority.
	DefaultPriority = 0

	// EmbeddedVersion is the version of the embedded library format.
	EmbeddedVersion = 1
)
    Default values used when a template omits optional fields.


FUNCTIONS

func EmbeddedYAML() string
    EmbeddedYAML returns the embedded library source (YAML with comments) so
    users can dump it, edit it (add templates, disable or delete troublesome
    ones) and load it back as an external library.

func MigrateLegacyYAMLFile(path string) (bool, error)
    MigrateLegacyYAMLFile rewrites legacy snake_case keys of a YAML redaction
    library (before_any/after_any/reject_before/reject_after/ignore_case/
    validate_full) to their canonical kebab-case names while preserving comments
    and formatting. It returns whether the file changed.

func ValidatorNames() []string
    ValidatorNames returns the sorted names of registered validators.

func WriteEmbeddedYAML(path string) error
    WriteEmbeddedYAML writes the embedded library YAML (with comments) to
    path atomically with 0600 permissions, creating parent directories 0700.
    It refuses a symlink or non-regular target; an existing file is overwritten
    by the caller's explicit decision.


TYPES

type Capture struct {
	// Has unexported fields.
}
    Capture is a template capture reference: a numeric group index or a named
    group. It unmarshals from a JSON number or string.

func (c Capture) Group() int
    Group returns the explicit numeric group (0 for a named or unset capture).

func (c Capture) IsSet() bool
    IsSet reports whether the capture was specified.

func (c Capture) MarshalJSON() ([]byte, error)
    MarshalJSON encodes a capture reference.

func (c Capture) Name() string
    Name returns the named capture group or an empty string.

func (c *Capture) UnmarshalJSON(data []byte) error
    UnmarshalJSON decodes a capture reference from a number or a string.

type Compiled struct {
	// Has unexported fields.
}
    Compiled is a compiled template library ready for scanning.

func Compile(lib Library, dicts *dict.Set) (*Compiled, error)
    Compile validates a library and returns a compiled matcher.

func (c *Compiled) Scan(text string, opts ScanOptions) []Match
    Scan finds all template matches in text. Matches are returned in document
    order with longer spans first at the same start offset. Large inputs scan
    templates in parallel; the result is identical to sequential scanning.

func (c *Compiled) Templates() []string
    Templates returns the IDs of compiled templates in library order.

type ContextSpec struct {
	// Window is the context window in runes (default 48).
	Window int `json:"window,omitempty" yaml:"window,omitempty"`

	// BeforeAny requires at least one substring in the window before the match.
	BeforeAny []string `json:"before-any,omitempty" yaml:"before-any,omitempty"`

	// AfterAny requires at least one substring in the window after the match.
	AfterAny []string `json:"after-any,omitempty" yaml:"after-any,omitempty"`

	// RejectBefore rejects a match when a substring occurs before it.
	RejectBefore []string `json:"reject-before,omitempty" yaml:"reject-before,omitempty"`

	// RejectAfter rejects a match when a substring occurs after it.
	RejectAfter []string `json:"reject-after,omitempty" yaml:"reject-after,omitempty"`
}
    ContextSpec describes declarative context checks around a match.

func (c *ContextSpec) UnmarshalJSON(data []byte) error
    UnmarshalJSON decodes a context specification with both canonical kebab-case
    keys and legacy snake_case aliases.

type Library struct {
	// Version is the library format version.
	Version int `json:"version"`

	// Name identifies the library for diagnostics.
	Name string `json:"name,omitempty"`

	// Templates lists detection templates.
	Templates []Template `json:"templates,omitempty"`

	// Dictionaries maps dictionary names to word lists.
	Dictionaries map[string][]string `json:"dictionaries,omitempty"`
}
    Library is a serializable collection of templates and dictionaries.

func Embedded() Library
    Embedded returns the built-in zero-config template library.

func Load(data []byte, format string) (Library, error)
    Load parses a template library from JSON, YAML or TXT data. Format is
    "yaml"/"yml" (the primary configuration format, also used by the embedded
    library), "json" (reserved/backup format), "txt" or "" (YAML unless the
    data starts with '{', which is parsed as JSON). Unknown fields and invalid
    libraries are rejected.

func LoadFile(path string) (Library, error)
    LoadFile reads and parses a library file. Only regular non-symlink files
    within MaxLibraryBytes are accepted.

func Merge(base, extra Library) Library
    Merge combines two libraries: templates from extra replace templates with
    the same ID in base and are appended otherwise; dictionaries are merged by
    name.

type Match struct {
	// TemplateID identifies the matched template.
	TemplateID string

	// Kind is the entity kind.
	Kind string

	// Start and End are byte offsets of the sensitive span in the scanned
	// text.
	Start int
	End   int

	// Value is the sensitive text text[Start:End].
	Value string

	// Rule is the compiled replacement rule for this template.
	Rule *transform.Compiled

	// Priority is the template priority.
	Priority int

	// FullStart and FullEnd delimit the whole template match.
	FullStart int
	FullEnd   int
}
    Match is one detected sensitive span.

type ScanOptions struct {
	// Kinds limits matches to the listed kinds when non-empty.
	Kinds map[string]bool
}
    ScanOptions filters candidate matches.

type Template struct {
	// ID is the unique template identifier.
	ID string `json:"id"`

	// Kind is the entity kind (INN, PASSPORT, PATH, ...).
	Kind string `json:"kind"`

	// Description documents the template.
	Description string `json:"description,omitempty"`

	// Pattern is an RE2 regular expression of the full expression.
	Pattern string `json:"pattern,omitempty"`

	// Capture is the sensitive capture group (number or name).
	Capture *Capture `json:"capture,omitempty"`

	// Captures lists multiple sensitive capture groups; all are masked with
	// the same replacement rule.
	Captures []Capture `json:"captures,omitempty"`

	// Validators are named value/context validators that must all pass.
	Validators []string `json:"validators,omitempty"`

	// Context declares declarative context keyword checks.
	Context *ContextSpec `json:"context,omitempty"`

	// Replace is the substitution rule (auto by default).
	Replace transform.Rule `json:"replace,omitempty"`

	// Priority orders templates with equal spans (higher wins).
	Priority int `json:"priority,omitempty"`

	// Disabled disables a template (useful to override a built-in one).
	Disabled bool `json:"disabled,omitempty"`

	// Dictionary names a dictionary whose words are matched when Pattern is
	// empty (word-list template).
	Dictionary string `json:"dictionary,omitempty"`

	// IgnoreCase enables case-insensitive dictionary word matching.
	IgnoreCase bool `json:"ignore-case,omitempty"`

	// Words is an inline word list for a word-list template.
	Words []string `json:"words,omitempty"`

	// ValidateFull runs validators against the full match instead of the
	// capture span.
	ValidateFull bool `json:"validate-full,omitempty"`
}
    Template is one declarative detection template.

func (t *Template) UnmarshalJSON(data []byte) error
    UnmarshalJSON decodes a template with both canonical kebab-case keys and
    legacy snake_case aliases.

