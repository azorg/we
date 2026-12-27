package dict // import "github.com/azorg/we/pkg/redact/dict"

Package dict holds user-supplied word dictionaries for redaction substitution.

The package is deliberately empty at build time: redaction never ships built-in
name, surname, city or brand lists. Dictionaries are loaded from external
template libraries (YAML/JSON dictionaries or TXT word lists) and used by
transform rules such as "dictionary" to choose a replacement word of the same
category.

A dictionary is a named ordered set of UTF-8 words. Lookup is deterministic for
a given seed and never returns the source word when another word is available.
All input is bounded by the limits in const.go; external files are read as
regular files only and never through symlinks.

CONSTANTS

const (
	// MaxNameLen bounds a dictionary name.
	MaxNameLen = 64

	// MaxWords bounds the number of words in one dictionary.
	MaxWords = 100000

	// MaxWordLen bounds one word in bytes.
	MaxWordLen = 256

	// MaxFileBytes bounds a plain-text word list file.
	MaxFileBytes = 1 << 20

	// MaxFileLines bounds the number of lines read from a word list file.
	MaxFileLines = 200000
)
    Limits and invariants of dictionary loading and lookup.

const DefaultComment = "#"
    DefaultComment marks a comment line in plain-text word lists.


FUNCTIONS

func ParseWords(data []byte) []string
    ParseWords parses a plain-text word list into words.

func ValidName(name string) bool
    ValidName reports whether name is an acceptable dictionary name.


TYPES

type Set struct {
	// Has unexported fields.
}
    Set is a thread-safe collection of named dictionaries. The zero value is an
    empty set ready for use.

func New() *Set
    New returns an empty dictionary set.

func (s *Set) Add(name string, words []string) error
    Add registers or replaces a named dictionary. Names are validated,
    words are trimmed, empty values are dropped and duplicates are removed while
    preserving the first occurrence order.

func (s *Set) AddWordsFile(name, path string) error
    AddWordsFile loads a plain-text word list (one word per line, '#' comments
    and blank lines ignored) into a named dictionary. The file must be a
    regular, non-symlink file within MaxFileBytes.

func (s *Set) Names() []string
    Names returns dictionary names in sorted order.

func (s *Set) Pick(name, seed, avoid string) (string, bool)
    Pick returns a deterministic replacement word from the named dictionary for
    seed, avoiding the source word when an alternative exists. The second result
    is false when the dictionary is missing or contains only the source word.

func (s *Set) Words(name string) []string
    Words returns a copy of the words of a named dictionary.

