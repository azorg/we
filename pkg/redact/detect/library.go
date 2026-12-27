// File: "library.go"

package detect

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/azorg/we/pkg/redact/dict"
	"github.com/azorg/we/pkg/redact/transform"
)

//go:embed embedded.yaml
var embeddedFS embed.FS

// Capture is a template capture reference: a numeric group index or a named
// group. It unmarshals from a JSON number or string.
type Capture struct {
	set   bool
	group int
	name  string
}

// Group returns the explicit numeric group (0 for a named or unset capture).
func (c Capture) Group() int {
	if c.name != "" {
		return 0
	}
	return c.group
}

// Name returns the named capture group or an empty string.
func (c Capture) Name() string {
	return c.name
}

// IsSet reports whether the capture was specified.
func (c Capture) IsSet() bool {
	return c.set
}

// UnmarshalJSON decodes a capture reference from a number or a string.
func (c *Capture) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*c = Capture{}
		return nil
	}
	if data[0] == '"' {
		var name string
		if err := json.Unmarshal(data, &name); err != nil {
			return err
		}
		name = strings.TrimSpace(name)
		if name == "" || len(name) > MaxTemplateIDLen {
			return errors.New("detect: invalid capture name")
		}
		*c = Capture{set: true, name: name}
		return nil
	}
	var idx int
	if err := json.Unmarshal(data, &idx); err != nil {
		return errors.New("detect: capture must be a group number or name")
	}
	if idx < 0 || idx > 64 {
		return errors.New("detect: capture group index is out of range")
	}
	*c = Capture{set: true, group: idx}
	return nil
}

// MarshalJSON encodes a capture reference.
func (c Capture) MarshalJSON() ([]byte, error) {
	if c.name != "" {
		return json.Marshal(c.name)
	}
	return json.Marshal(c.group)
}

// ContextSpec describes declarative context checks around a match.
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

// Template is one declarative detection template.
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

// normalizeLegacyFields maps legacy snake_case keys of a library object to
// their canonical kebab-case names before strict decoding.
func normalizeLegacyFields(raw []byte, legacy map[string]string) ([]byte, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	changed := false
	for from, to := range legacy {
		if v, ok := m[from]; ok {
			if _, exists := m[to]; !exists {
				m[to] = v
			}
			delete(m, from)
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	return json.Marshal(m)
}

// UnmarshalJSON decodes a context specification with both canonical
// kebab-case keys and legacy snake_case aliases.
func (c *ContextSpec) UnmarshalJSON(data []byte) error {
	normalized, err := normalizeLegacyFields(data, map[string]string{
		"before_any":    "before-any",
		"after_any":     "after-any",
		"reject_before": "reject-before",
		"reject_after":  "reject-after",
	})
	if err != nil {
		return err
	}
	type alias ContextSpec
	var out alias
	dec := json.NewDecoder(bytes.NewReader(normalized))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing content after context spec")
	}
	*c = ContextSpec(out)
	return nil
}

// UnmarshalJSON decodes a template with both canonical kebab-case keys and
// legacy snake_case aliases.
func (t *Template) UnmarshalJSON(data []byte) error {
	normalized, err := normalizeLegacyFields(data, map[string]string{
		"ignore_case":   "ignore-case",
		"validate_full": "validate-full",
	})
	if err != nil {
		return err
	}
	type alias Template
	var out alias
	dec := json.NewDecoder(bytes.NewReader(normalized))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing content after template")
	}
	*t = Template(out)
	return nil
}

// Library is a serializable collection of templates and dictionaries.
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

// Embedded returns the built-in zero-config template library.
func Embedded() Library {
	embeddedOnce.Do(func() {
		data, err := embeddedFS.ReadFile("embedded.yaml")
		if err != nil {
			embeddedLib = Library{}
			return
		}
		lib, err := Load(data, "yaml")
		if err != nil {
			embeddedLib = Library{}
			return
		}
		embeddedLib = lib
	})
	return cloneLibrary(embeddedLib)
}

var (
	embeddedOnce sync.Once
	embeddedLib  Library
)

// EmbeddedYAML returns the embedded library source (YAML with comments) so
// users can dump it, edit it (add templates, disable or delete troublesome
// ones) and load it back as an external library.
func EmbeddedYAML() string {
	data, err := embeddedFS.ReadFile("embedded.yaml")
	if err != nil {
		return ""
	}
	return string(data)
}

// WriteEmbeddedYAML writes the embedded library YAML (with comments) to path
// atomically with 0600 permissions, creating parent directories 0700. It
// refuses a symlink or non-regular target; an existing file is overwritten
// by the caller's explicit decision.
func WriteEmbeddedYAML(path string) error {
	src := EmbeddedYAML()
	if src == "" {
		return errors.New("detect: embedded library is unavailable")
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("detect: templates file must not be a symlink")
		}
		if !info.Mode().IsRegular() {
			return errors.New("detect: templates path must be a regular file")
		}
	} else if !os.IsNotExist(err) {
		return errors.New("detect: cannot inspect templates path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("detect: cannot create templates directory")
	}
	f, err := os.CreateTemp(dir, ".redaction-templates-*")
	if err != nil {
		return errors.New("detect: cannot create templates file")
	}
	tmp := f.Name()
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}
	if err := f.Chmod(0o600); err != nil {
		cleanup()
		return errors.New("detect: cannot set templates file permissions")
	}
	if _, err := f.WriteString(src); err != nil {
		cleanup()
		return errors.New("detect: cannot write templates file")
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return errors.New("detect: cannot sync templates file")
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return errors.New("detect: cannot close templates file")
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return errors.New("detect: cannot replace templates file")
	}
	return nil
}

// Load parses a template library from JSON, YAML or TXT data. Format is
// "yaml"/"yml" (the primary configuration format, also used by the embedded
// library), "json" (reserved/backup format), "txt" or "" (YAML unless the data
// starts with '{', which is parsed as JSON). Unknown fields and invalid
// libraries are rejected.
func Load(data []byte, format string) (Library, error) {
	if len(data) > MaxLibraryBytes {
		return Library{}, errors.New("detect: library is too large")
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		trimmed := bytes.TrimSpace(data)
		if len(trimmed) > 0 && trimmed[0] == '{' {
			format = "json"
		} else {
			format = "yaml"
		}
	}
	var lib Library
	switch format {
	case "json":
		if err := decodeJSONLibrary(data, &lib); err != nil {
			return Library{}, err
		}
	case "yaml", "yml":
		parsed, err := parseYAML(data)
		if err != nil {
			return Library{}, err
		}
		raw, err := json.Marshal(parsed)
		if err != nil {
			return Library{}, errors.New("detect: cannot convert yaml library")
		}
		if err := decodeJSONLibrary(raw, &lib); err != nil {
			return Library{}, err
		}
	case "txt", "text", "tsv":
		var err error
		lib, err = parseTXT(data)
		if err != nil {
			return Library{}, err
		}
	default:
		return Library{}, errors.New("detect: unsupported library format")
	}
	if err := validateLibrary(&lib); err != nil {
		return Library{}, err
	}
	return lib, nil
}

// MigrateLegacyYAMLFile rewrites legacy snake_case keys of a YAML redaction
// library (before_any/after_any/reject_before/reject_after/ignore_case/
// validate_full) to their canonical kebab-case names while preserving
// comments and formatting. It returns whether the file changed.
func MigrateLegacyYAMLFile(path string) (bool, error) {
	// #nosec G304 -- redaction library path from explicit CLI/config location
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	repl := map[string]string{
		"before_any":    "before-any",
		"after_any":     "after-any",
		"reject_before": "reject-before",
		"reject_after":  "reject-after",
		"ignore_case":   "ignore-case",
		"validate_full": "validate-full",
	}
	lines := strings.Split(string(data), "\n")
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		indent := line[:len(line)-len(trimmed)]
		if strings.HasPrefix(trimmed, "#") {
			updated := trimmed
			for from, to := range repl {
				updated = strings.ReplaceAll(updated, from, to)
			}
			if updated != trimmed {
				lines[i] = indent + updated
				changed = true
			}
			continue
		}
		key, rest, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		if canonical, ok := repl[key]; ok {
			lines[i] = indent + canonical + ":" + rest
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	info, _ := os.Stat(path)
	mode := os.FileMode(0o600)
	if info != nil {
		mode = info.Mode().Perm()
	}
	// #nosec G304 G703 -- explicit redaction library path from CLI/config location
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")), mode)
}

// LoadFile reads and parses a library file. Only regular non-symlink files
// within MaxLibraryBytes are accepted.
func LoadFile(path string) (Library, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Library{}, errors.New("detect: cannot stat library file")
	}
	if !info.Mode().IsRegular() {
		return Library{}, errors.New("detect: library file must be a regular non-symlink file")
	}
	if info.Size() > MaxLibraryBytes {
		return Library{}, errors.New("detect: library file is too large")
	}
	// #nosec G304 -- redaction library path from explicit CLI/config location
	f, err := os.Open(path)
	if err != nil {
		return Library{}, errors.New("detect: cannot open library file")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxLibraryBytes+1))
	if err != nil {
		return Library{}, errors.New("detect: cannot read library file")
	}
	if len(data) > MaxLibraryBytes {
		return Library{}, errors.New("detect: library file is too large")
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch ext {
	case "json", "yaml", "yml", "txt", "tsv":
		return Load(data, ext)
	default:
		return Load(data, "yaml")
	}
}

func decodeJSONLibrary(data []byte, lib *Library) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(lib); err != nil {
		return errors.New("detect: invalid library: " + err.Error())
	}
	if dec.More() {
		return errors.New("detect: trailing content after library")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("detect: trailing content after library")
	}
	return nil
}

func validateLibrary(lib *Library) error {
	if lib == nil {
		return errors.New("detect: nil library")
	}
	if lib.Version == 0 {
		lib.Version = EmbeddedVersion
	}
	if lib.Version < 0 || lib.Version > EmbeddedVersion {
		return errors.New("detect: unsupported library version")
	}
	if len(lib.Templates) > MaxTemplates {
		return errors.New("detect: too many templates")
	}
	if len(lib.Dictionaries) > MaxDictionaries {
		return errors.New("detect: too many dictionaries")
	}
	seen := make(map[string]bool, len(lib.Templates))
	for i := range lib.Templates {
		t := &lib.Templates[i]
		if !validID(t.ID) {
			return errors.New("detect: invalid template id")
		}
		if seen[t.ID] {
			return errors.New("detect: duplicate template id")
		}
		seen[t.ID] = true
		t.Kind = strings.ToUpper(strings.TrimSpace(t.Kind))
		if t.Kind == "" {
			return errors.New("detect: template kind is required")
		}
		if !t.Disabled && t.Pattern == "" && t.Dictionary == "" && len(t.Words) == 0 {
			return errors.New("detect: template requires pattern or dictionary")
		}
		if len(t.Pattern) > MaxPatternLen {
			return errors.New("detect: template pattern is too long")
		}
		if len(t.Words) > MaxTemplates {
			return errors.New("detect: too many template words")
		}
		if t.Dictionary != "" && !dict.ValidName(t.Dictionary) {
			return errors.New("detect: invalid template dictionary name")
		}
		for _, word := range t.Words {
			if word == "" || len(word) > dict.MaxWordLen {
				return errors.New("detect: invalid template word")
			}
		}
		if t.Capture != nil && len(t.Captures) > 0 {
			return errors.New("detect: template cannot set both capture and captures")
		}
		if len(t.Captures) > 16 {
			return errors.New("detect: too many template captures")
		}
		if t.Context != nil {
			if t.Context.Window < 0 || t.Context.Window > MaxContextWindow {
				return errors.New("detect: invalid context window")
			}
		}
	}
	for name, words := range lib.Dictionaries {
		if !dict.ValidName(name) {
			return errors.New("detect: invalid dictionary name")
		}
		if len(words) > MaxDictionaryWords {
			return errors.New("detect: too many dictionary words")
		}
		for _, w := range words {
			if w == "" || len(w) > dict.MaxWordLen {
				return errors.New("detect: invalid dictionary word")
			}
		}
	}
	return nil
}

func validID(id string) bool {
	if id == "" || len(id) > MaxTemplateIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.' {
			continue
		}
		return false
	}
	return true
}

// Merge combines two libraries: templates from extra replace templates with
// the same ID in base and are appended otherwise; dictionaries are merged by
// name.
func Merge(base, extra Library) Library {
	out := cloneLibrary(base)
	if out.Version == 0 {
		out.Version = extra.Version
	}
	if out.Name == "" {
		out.Name = extra.Name
	}
	index := make(map[string]int, len(out.Templates))
	for i, t := range out.Templates {
		index[t.ID] = i
	}
	for _, t := range extra.Templates {
		if i, ok := index[t.ID]; ok {
			out.Templates[i] = t
			continue
		}
		index[t.ID] = len(out.Templates)
		out.Templates = append(out.Templates, t)
	}
	if len(extra.Dictionaries) > 0 {
		if out.Dictionaries == nil {
			out.Dictionaries = map[string][]string{}
		}
		for name, words := range extra.Dictionaries {
			out.Dictionaries[name] = append([]string(nil), words...)
		}
	}
	return out
}

func cloneLibrary(lib Library) Library {
	out := Library{Version: lib.Version, Name: lib.Name}
	if len(lib.Templates) > 0 {
		out.Templates = make([]Template, len(lib.Templates))
		copy(out.Templates, lib.Templates)
		for i := range out.Templates {
			if lib.Templates[i].Capture != nil {
				c := *lib.Templates[i].Capture
				out.Templates[i].Capture = &c
			}
			if len(lib.Templates[i].Captures) > 0 {
				out.Templates[i].Captures = append([]Capture(nil), lib.Templates[i].Captures...)
			}
			if len(lib.Templates[i].Validators) > 0 {
				out.Templates[i].Validators = append([]string(nil), lib.Templates[i].Validators...)
			}
			if lib.Templates[i].Context != nil {
				ctx := *lib.Templates[i].Context
				ctx.BeforeAny = append([]string(nil), ctx.BeforeAny...)
				ctx.AfterAny = append([]string(nil), ctx.AfterAny...)
				ctx.RejectBefore = append([]string(nil), ctx.RejectBefore...)
				ctx.RejectAfter = append([]string(nil), ctx.RejectAfter...)
				out.Templates[i].Context = &ctx
			}
			if len(lib.Templates[i].Words) > 0 {
				out.Templates[i].Words = append([]string(nil), lib.Templates[i].Words...)
			}
		}
	}
	if len(lib.Dictionaries) > 0 {
		out.Dictionaries = make(map[string][]string, len(lib.Dictionaries))
		for name, words := range lib.Dictionaries {
			out.Dictionaries[name] = append([]string(nil), words...)
		}
	}
	return out
}

// parseTXT parses a line-oriented TXT template library.
//
// Lines are tab-separated and '#' starts a comment. Two forms are accepted:
//
//	KIND<TAB>literal value
//	KIND<TAB>regex<TAB>[capture][<TAB>rule][<TAB>validators]
//
// The literal form masks the exact value with word boundaries. The regex
// form captures the sensitive part (0 by default) and applies the named
// replacement rule (auto by default).
func parseTXT(data []byte) (Library, error) {
	if !utf8Valid(data) {
		return Library{}, errors.New("detect: txt library is not valid UTF-8")
	}
	lib := Library{Version: EmbeddedVersion, Name: "txt"}
	lines := strings.Split(string(data), "\n")
	if len(lines) > MaxYAMLLines {
		return Library{}, errors.New("detect: txt library has too many lines")
	}
	for n, raw := range lines {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			return Library{}, errors.New("detect: invalid txt template line " + strconv.Itoa(n+1))
		}
		kind := strings.ToUpper(strings.TrimSpace(fields[0]))
		if kind == "" {
			return Library{}, errors.New("detect: empty kind in txt template line " + strconv.Itoa(n+1))
		}
		id := "txt-" + strconv.Itoa(n+1)
		if len(fields) == 2 {
			literal := strings.TrimSpace(fields[1])
			if literal == "" {
				return Library{}, errors.New("detect: empty literal in txt template line " + strconv.Itoa(n+1))
			}
			pattern := `(?:^|[^\p{L}\d_])(?P<` + DefaultCaptureName + `>` + regexp.QuoteMeta(literal) + `)(?:[^\p{L}\d_]|$)`
			capture := Capture{set: true, name: DefaultCaptureName}
			lib.Templates = append(lib.Templates, Template{
				ID:      id,
				Kind:    kind,
				Pattern: pattern,
				Capture: &capture,
			})
			continue
		}
		pattern := fields[1]
		if pattern == "" || len(pattern) > MaxPatternLen {
			return Library{}, errors.New("detect: invalid pattern in txt template line " + strconv.Itoa(n+1))
		}
		tpl := Template{ID: id, Kind: kind, Pattern: pattern}
		if len(fields) > 2 && strings.TrimSpace(fields[2]) != "" {
			cap, err := parseTXTCapture(strings.TrimSpace(fields[2]))
			if err != nil {
				return Library{}, errors.New("detect: invalid capture in txt template line " + strconv.Itoa(n+1))
			}
			tpl.Capture = &cap
		}
		if len(fields) > 3 && strings.TrimSpace(fields[3]) != "" {
			tpl.Replace = transform.Rule{Kind: strings.TrimSpace(fields[3])}
		}
		if len(fields) > 4 && strings.TrimSpace(fields[4]) != "" {
			for _, v := range strings.Split(fields[4], ",") {
				v = strings.TrimSpace(v)
				if v != "" {
					tpl.Validators = append(tpl.Validators, v)
				}
			}
		}
		lib.Templates = append(lib.Templates, tpl)
		if len(lib.Templates) > MaxTemplates {
			return Library{}, errors.New("detect: too many templates")
		}
	}
	return lib, nil
}

func parseTXTCapture(field string) (Capture, error) {
	if idx, err := strconv.Atoi(field); err == nil {
		if idx < 0 || idx > 64 {
			return Capture{}, errors.New("detect: capture out of range")
		}
		return Capture{set: true, group: idx}, nil
	}
	if field == "" || len(field) > MaxTemplateIDLen {
		return Capture{}, errors.New("detect: invalid capture")
	}
	for i := 0; i < len(field); i++ {
		c := field[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return Capture{}, errors.New("detect: invalid capture")
	}
	return Capture{set: true, name: field}, nil
}

func utf8Valid(data []byte) bool {
	return bytes.Equal(bytes.ToValidUTF8(data, nil), data)
}

// EOF: "library.go"
