// File: "dict.go"

package dict

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Set is a thread-safe collection of named dictionaries. The zero value is
// an empty set ready for use.
type Set struct {
	mu    sync.RWMutex
	words map[string][]string
}

// New returns an empty dictionary set.
func New() *Set {
	return &Set{words: map[string][]string{}}
}

// ValidName reports whether name is an acceptable dictionary name.
func ValidName(name string) bool {
	if name == "" || len(name) > MaxNameLen {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.' {
			continue
		}
		return false
	}
	return true
}

// Add registers or replaces a named dictionary. Names are validated, words
// are trimmed, empty values are dropped and duplicates are removed while
// preserving the first occurrence order.
func (s *Set) Add(name string, words []string) error {
	if s == nil {
		return errors.New("dict: nil set")
	}
	if !ValidName(name) {
		return errors.New("dict: invalid dictionary name")
	}
	if len(words) > MaxWords {
		return errors.New("dict: too many words")
	}
	clean := make([]string, 0, len(words))
	seen := make(map[string]bool, len(words))
	for _, w := range words {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		if len(w) > MaxWordLen || !utf8.ValidString(w) {
			return errors.New("dict: invalid word")
		}
		if seen[w] {
			continue
		}
		seen[w] = true
		clean = append(clean, w)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.words == nil {
		s.words = map[string][]string{}
	}
	s.words[name] = clean
	return nil
}

// AddWordsFile loads a plain-text word list (one word per line, '#' comments
// and blank lines ignored) into a named dictionary. The file must be a
// regular, non-symlink file within MaxFileBytes.
func (s *Set) AddWordsFile(name, path string) error {
	data, err := readWordFile(path)
	if err != nil {
		return err
	}
	return s.Add(name, ParseWords(data))
}

// ParseWords parses a plain-text word list into words.
func ParseWords(data []byte) []string {
	lines := strings.Split(string(data), "\n")
	if len(lines) > MaxFileLines {
		lines = lines[:MaxFileLines]
	}
	words := make([]string, 0, len(lines))
	for _, line := range lines {
		if i := strings.Index(line, DefaultComment); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		if len(line) > MaxWordLen || !utf8.ValidString(line) {
			continue
		}
		words = append(words, line)
	}
	return words
}

func readWordFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, errors.New("dict: cannot stat dictionary file")
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("dict: dictionary file must be a regular file")
	}
	if info.Size() > MaxFileBytes {
		return nil, errors.New("dict: dictionary file is too large")
	}
	// #nosec G304 -- dictionary path from explicit CLI/config location
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("dict: cannot open dictionary file")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, errors.New("dict: cannot read dictionary file")
	}
	if len(data) > MaxFileBytes {
		return nil, errors.New("dict: dictionary file is too large")
	}
	return data, nil
}

// Words returns a copy of the words of a named dictionary.
func (s *Set) Words(name string) []string {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	words := s.words[name]
	if len(words) == 0 {
		return nil
	}
	out := make([]string, len(words))
	copy(out, words)
	return out
}

// Names returns dictionary names in sorted order.
func (s *Set) Names() []string {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	names := make([]string, 0, len(s.words))
	for name := range s.words {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Pick returns a deterministic replacement word from the named dictionary
// for seed, avoiding the source word when an alternative exists. The second
// result is false when the dictionary is missing or contains only the source
// word.
func (s *Set) Pick(name, seed, avoid string) (string, bool) {
	if s == nil {
		return "", false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	words := s.words[name]
	if len(words) == 0 {
		return "", false
	}
	sum := sha256.Sum256([]byte(name + "\x00" + seed))
	start := int(sum[0])<<8 | int(sum[1])
	start %= len(words)
	for i := 0; i < len(words); i++ {
		w := words[(start+i)%len(words)]
		if w == "" {
			continue
		}
		if w == avoid && len(words) > 1 {
			continue
		}
		if w == avoid && len(words) == 1 {
			return "", false
		}
		return w, true
	}
	return "", false
}

// EOF: "dict.go"
