// File: "dictionary.go"

package redactcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/we/pkg/redact"
	"go.yaml.in/yaml/v3"
)

// MaxDictionaryBytes bounds one dictionary file read.
const MaxDictionaryBytes = 64 << 20

// dictEntry is one YAML/JSON dictionary record.
type dictEntry struct {
	Source string `json:"source" yaml:"source"`
	Token  string `json:"token" yaml:"token"`
	Kind   string `json:"kind" yaml:"kind"`
}

// dictFile is the versioned dictionary document.
type dictFile struct {
	Version int         `json:"version" yaml:"version"`
	Style   string      `json:"style,omitempty" yaml:"style,omitempty"`
	Entries []dictEntry `json:"entries" yaml:"entries"`
}

// dictionaryFormat resolves the dictionary format from an explicit flag or a
// path extension.
func dictionaryFormat(path, explicit string) (string, error) {
	if explicit != "" {
		switch strings.ToLower(strings.TrimSpace(explicit)) {
		case "yaml", "yml":
			return "yaml", nil
		case "json":
			return "json", nil
		default:
			return "", errors.New("dictionary: invalid format")
		}
	}
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return "json", nil
	}
	return "yaml", nil
}

// loadDictionary reads and validates a dictionary. When mustExist is false a
// missing file returns an empty dictionary.
func loadDictionary(path, explicitFormat string, mustExist bool) ([]redact.VaultEntry, error) {
	format, err := dictionaryFormat(path, explicitFormat)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !mustExist {
			return nil, nil
		}
		return nil, errors.New("dictionary: cannot access file")
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("dictionary: must be a regular file (symlinks are refused)")
	}
	if info.Size() > MaxDictionaryBytes {
		return nil, errors.New("dictionary: file is too large")
	}
	// #nosec G304 -- dictionary path from an explicit CLI/config argument
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("dictionary: cannot read file")
	}
	if len(data) > MaxDictionaryBytes {
		return nil, errors.New("dictionary: file is too large")
	}
	return parseDictionary(data, format)
}

// parseDictionary decodes one dictionary document in YAML or JSON format.
func parseDictionary(data []byte, format string) ([]redact.VaultEntry, error) {
	var doc dictFile
	if format == "json" {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&doc); err != nil {
			return nil, errors.New("dictionary: invalid JSON")
		}
		if dec.More() {
			return nil, errors.New("dictionary: trailing JSON data")
		}
	} else {
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&doc); err != nil {
			return nil, errors.New("dictionary: invalid YAML")
		}
		var extra any
		if err := dec.Decode(&extra); err == nil {
			return nil, errors.New("dictionary: multiple YAML documents")
		}
	}
	if doc.Version != 1 {
		return nil, errors.New("dictionary: unsupported version (want 1)")
	}
	return validateEntries(doc.Entries)
}

// validateEntries validates dictionary records and converts them to vault
// entries without exposing source values in errors.
func validateEntries(entries []dictEntry) ([]redact.VaultEntry, error) {
	out := make([]redact.VaultEntry, 0, len(entries))
	bySource := make(map[string]string, len(entries))
	byToken := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry.Source == "" || entry.Token == "" {
			return nil, errors.New("dictionary: entry has an empty source or token")
		}
		if entry.Source == entry.Token {
			return nil, errors.New("dictionary: entry maps a value to itself")
		}
		if prev, ok := bySource[entry.Source]; ok && prev != entry.Token {
			return nil, errors.New("dictionary: conflicting source mappings")
		}
		if prev, ok := byToken[entry.Token]; ok && prev != entry.Source {
			return nil, errors.New("dictionary: conflicting token mappings")
		}
		kind := strings.ToUpper(strings.TrimSpace(entry.Kind))
		if kind == "" {
			kind = "MARKED"
		}
		bySource[entry.Source] = entry.Token
		byToken[entry.Token] = entry.Source
		out = append(out, redact.VaultEntry{Source: entry.Source, Token: entry.Token, Kind: kind})
	}
	return out, nil
}

// writeDictionary writes a deterministic human-readable dictionary atomically
// with mode 0600.
func writeDictionary(path, explicitFormat, style string, vault []redact.VaultEntry) error {
	format, err := dictionaryFormat(path, explicitFormat)
	if err != nil {
		return err
	}
	entries := make([]dictEntry, 0, len(vault))
	for _, e := range vault {
		kind := strings.ToUpper(strings.TrimSpace(e.Kind))
		if kind == "" {
			kind = "MARKED"
		}
		entries = append(entries, dictEntry{Source: e.Source, Token: e.Token, Kind: kind})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Token != entries[j].Token {
			return entries[i].Token < entries[j].Token
		}
		return entries[i].Source < entries[j].Source
	})
	doc := dictFile{Version: 1, Style: style, Entries: entries}
	var data []byte
	if format == "json" {
		data, err = json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return fmt.Errorf("dictionary: encode failed")
		}
		data = append(data, '\n')
	} else {
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)
		if err := enc.Encode(doc); err != nil {
			_ = enc.Close()
			return fmt.Errorf("dictionary: encode failed")
		}
		_ = enc.Close()
		data = buf.Bytes()
	}
	if err := atomicWriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("dictionary: %w", err)
	}
	return nil
}

// EOF: "dictionary.go"
