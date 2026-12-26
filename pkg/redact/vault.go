// File: "vault.go"

package redact

import (
	"errors"
	"sort"
	"strings"
)

// VaultEntry is one reversible substitution held in an Engine vault.
type VaultEntry struct {
	// Source is the original sensitive value.
	Source string

	// Token is the substitution that represents Source.
	Token string

	// Kind is the entity kind associated with the substitution.
	Kind string
}

// Vault returns a deterministic snapshot of the engine vault. It contains
// original sensitive values and must be handled as a secret by the caller.
func (e *Engine) Vault() []VaultEntry {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]VaultEntry, 0, len(e.tokenTo))
	for token, source := range e.tokenTo {
		kind := e.kindFor[token]
		if kind == "" {
			kind = "MARKED"
		}
		out = append(out, VaultEntry{Source: source, Token: token, Kind: kind})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Token != out[j].Token {
			return out[i].Token < out[j].Token
		}
		return out[i].Source < out[j].Source
	})
	return out
}

// ImportVault merges saved substitutions into the engine vault. It is
// atomic: a conflict or invalid entry leaves the vault unchanged. Existing
// mappings win when they are identical; conflicting source or token mappings
// return an error.
func (e *Engine) ImportVault(entries []VaultEntry) error {
	if e == nil {
		return errors.New("redact: nil engine")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	bySource := make(map[string]string, len(entries))
	byToken := make(map[string]string, len(entries))
	kindFor := make(map[string]string, len(entries))
	for _, entry := range entries {
		source := entry.Source
		token := entry.Token
		kind := strings.ToUpper(strings.TrimSpace(entry.Kind))
		if kind == "" {
			kind = "MARKED"
		}
		if source == "" || token == "" {
			return errors.New("redact: vault entry has an empty source or token")
		}
		if source == token {
			return errors.New("redact: vault entry maps a value to itself")
		}
		if prev, ok := bySource[source]; ok && prev != token {
			return errors.New("redact: conflicting vault source mapping")
		}
		if prev, ok := byToken[token]; ok && prev != source {
			return errors.New("redact: conflicting vault token mapping")
		}
		if prev, ok := e.valueTo[source]; ok && prev != token {
			return errors.New("redact: vault source conflicts with existing mapping")
		}
		if prev, ok := e.tokenTo[token]; ok && prev != source {
			return errors.New("redact: vault token conflicts with existing mapping")
		}
		bySource[source] = token
		byToken[token] = source
		kindFor[token] = kind
	}
	for _, entry := range entries {
		source := entry.Source
		token := entry.Token
		kind := kindFor[token]
		if prev, ok := e.valueTo[source]; ok && prev == token {
			if _, exists := e.tokenTo[token]; exists {
				continue
			}
		}
		if e.valueTo == nil {
			e.valueTo = map[string]string{}
		}
		if e.tokenTo == nil {
			e.tokenTo = map[string]string{}
		}
		if e.kindFor == nil {
			e.kindFor = map[string]string{}
		}
		if e.counter == nil {
			e.counter = map[string]int{}
		}
		e.valueTo[source] = token
		e.tokenTo[token] = source
		e.kindFor[token] = kind
		e.counter[kind]++
		e.tokenTrie = nil
	}
	return nil
}

// EOF: "vault.go"
