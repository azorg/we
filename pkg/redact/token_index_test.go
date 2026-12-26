// File: "token_index_test.go"

package redact

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func Test_TokenIndexLongestMatchAndEscapeParity(t *testing.T) {
	e := New(Options{Enabled: true, Style: PlaceholderStyle})
	if err := e.ImportVault([]VaultEntry{
		{Source: "orig-a", Token: "tok_a", Kind: "CUSTOM"},
		{Source: "orig-ab", Token: "tok_ab", Kind: "CUSTOM"},
	}); err != nil {
		t.Fatalf("ImportVault: %v", err)
	}
	if got, ok := e.tokenAtLocked("tok_ab tok_a", 0); !ok || got != "tok_ab" {
		t.Fatalf("longest match = %q, %v; want tok_ab", got, ok)
	}
	if got, ok := e.tokenAtLocked("x tok_a", 2); !ok || got != "tok_a" {
		t.Fatalf("offset match = %q, %v; want tok_a", got, ok)
	}
	if got, ok := e.tokenAtLocked("x tok_ab", 2); !ok || got != "tok_ab" {
		t.Fatalf("offset longest match = %q, %v; want tok_ab", got, ok)
	}
	// Known tokens are emitted verbatim by the explicit scan pass.
	if got := e.MaskExplicitForScan("tok_ab tok_a"); got != "tok_ab tok_a" {
		t.Fatalf("known tokens changed = %q", got)
	}
	// An escaped marker prefix decodes to the literal prefix without opening
	// an explicit marker region (the value stays visible to the next stage).
	escaped := "x " + `\` + DefaultMarkerPrefix + "y]"
	want := "x " + DefaultMarkerPrefix + "y]"
	if got := e.MaskExplicitForScan(escaped); got != want {
		t.Fatalf("escaped marker decode = %q; want %q", got, want)
	}
}

func Test_TokenIndexInvalidatedOnVaultChange(t *testing.T) {
	e := New(Options{Enabled: true, Style: PlaceholderStyle})
	if err := e.ImportVault([]VaultEntry{{Source: "orig-a", Token: "tok_a", Kind: "CUSTOM"}}); err != nil {
		t.Fatalf("ImportVault: %v", err)
	}
	// Build the index once so later additions must invalidate it.
	if got, ok := e.tokenAtLocked("tok_a", 0); !ok || got != "tok_a" {
		t.Fatal("imported token not found in the index")
	}
	if err := e.ImportVault([]VaultEntry{{Source: "orig-b", Token: "tok_b", Kind: "CUSTOM"}}); err != nil {
		t.Fatalf("ImportVault second: %v", err)
	}
	if got, ok := e.tokenAtLocked("tok_b", 0); !ok || got != "tok_b" {
		t.Fatal("imported token missing after index build")
	}
	token := e.MaskValue("later-secret", "CUSTOM")
	if got, ok := e.tokenAtLocked(token, 0); token == "" || !ok || got != token {
		t.Fatalf("registered token %q missing after index build", token)
	}
}

func Test_MaskExplicitForScanLargeVaultStaysFast(t *testing.T) {
	const (
		tokens = 2000
		size   = 200000
	)
	e := New(Options{Enabled: true, Style: PlaceholderStyle})
	entries := make([]VaultEntry, 0, tokens)
	for i := 0; i < tokens; i++ {
		entries = append(entries, VaultEntry{
			Source: fmt.Sprintf("secret-value-%05d", i),
			Token:  fmt.Sprintf("__WE_test_TOKEN_%05d__", i),
			Kind:   "CUSTOM",
		})
	}
	if err := e.ImportVault(entries); err != nil {
		t.Fatalf("ImportVault: %v", err)
	}
	text := strings.Repeat("plain transcript line without vault tokens 0123456789\n", size/60+1)
	start := time.Now()
	out := e.MaskExplicitForScan(text)
	elapsed := time.Since(start)
	if out != text {
		t.Fatalf("MaskExplicitForScan changed plain text (len %d -> %d)", len(text), len(out))
	}
	if elapsed > 5*time.Second {
		t.Fatalf("MaskExplicitForScan over %d bytes with %d vault tokens took %v; want under 5s", len(text), tokens, elapsed)
	}
}

// EOF: "token_index_test.go"
