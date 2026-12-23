// File: "vault_test.go"

package redact

import (
	"strings"
	"testing"
)

func Test_VaultExportImportRoundTrip(t *testing.T) {
	src := NewDefault()
	first := src.Mask("mail alice@example.com phone +7 926 123-45-67")
	if first == "" {
		t.Fatal("empty masked text")
	}
	entries := src.Vault()
	if len(entries) < 2 {
		t.Fatalf("vault entries = %d, want at least 2", len(entries))
	}
	dst, err := NewChecked(Options{Enabled: true, Style: PlaceholderStyle})
	if err != nil {
		t.Fatalf("NewChecked: %v", err)
	}
	if err := dst.ImportVault(entries); err != nil {
		t.Fatalf("ImportVault: %v", err)
	}
	again := dst.Mask("mail alice@example.com phone +7 926 123-45-67")
	for _, entry := range entries {
		if !strings.Contains(again, entry.Token) {
			t.Errorf("imported token %q not reused: %q", entry.Token, again)
		}
	}
	if got := dst.Unmask(again); got != "mail alice@example.com phone +7 926 123-45-67" {
		t.Errorf("Unmask = %q", got)
	}
}

func Test_ImportVaultRejectsConflictsAtomically(t *testing.T) {
	e, err := NewChecked(Options{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.ImportVault([]VaultEntry{
		{Source: "alice@example.com", Token: "one@example.invalid", Kind: "EMAIL"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.ImportVault([]VaultEntry{
		{Source: "bob@example.com", Token: "two@example.invalid", Kind: "EMAIL"},
		{Source: "alice@example.com", Token: "three@example.invalid", Kind: "EMAIL"},
	}); err == nil {
		t.Fatal("expected conflict error")
	}
	if got := len(e.Vault()); got != 1 {
		t.Fatalf("vault changed after rejected import: len=%d", got)
	}
	if err := e.ImportVault([]VaultEntry{{Source: "x", Token: "x", Kind: "EMAIL"}}); err == nil {
		t.Fatal("expected self-mapping error")
	}
	if err := e.ImportVault([]VaultEntry{{Source: "", Token: "t", Kind: "EMAIL"}}); err == nil {
		t.Fatal("expected empty source error")
	}
}

// EOF: "vault_test.go"
