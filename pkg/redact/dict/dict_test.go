// File: "dict_test.go"

package dict

import (
	"os"
	"path/filepath"
	"testing"
)

func Test_SetAddWordsPickAndBounds(t *testing.T) {
	s := New()
	if got := s.Words("missing"); got != nil {
		t.Fatalf("missing words = %v", got)
	}
	if _, ok := s.Pick("missing", "seed", "x"); ok {
		t.Fatalf("Pick on missing dictionary must fail")
	}
	if err := s.Add("names", []string{" Иван ", "Пётр", "Иван", ""}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	words := s.Words("names")
	if len(words) != 2 || words[0] != "Иван" || words[1] != "Пётр" {
		t.Fatalf("Words = %v", words)
	}
	if names := s.Names(); len(names) != 1 || names[0] != "names" {
		t.Fatalf("Names = %v", names)
	}
	got, ok := s.Pick("names", "seed", "Иван")
	if !ok || got == "Иван" || got != "Пётр" {
		t.Fatalf("Pick avoid = %q, %v", got, ok)
	}
	got2, ok2 := s.Pick("names", "seed", "Иван")
	if got2 != got || ok2 != ok {
		t.Fatalf("Pick must be deterministic")
	}
	if err := s.Add("bad name", []string{"x"}); err == nil {
		t.Fatalf("invalid name must fail")
	}
	if err := s.Add("long", []string{string(make([]byte, MaxWordLen+1))}); err == nil {
		t.Fatalf("overlong word must fail")
	}
	if err := s.Add("names", []string{"only"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Pick("names", "seed", "only"); ok {
		t.Fatalf("single-word dictionary with avoid must fail")
	}
}

func Test_AddWordsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "words.txt")
	if err := os.WriteFile(path, []byte("# comment\nalpha\nbeta\nalpha\n\ngamma # tail\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New()
	if err := s.AddWordsFile("w", path); err != nil {
		t.Fatalf("AddWordsFile: %v", err)
	}
	words := s.Words("w")
	if len(words) != 3 || words[0] != "alpha" || words[1] != "beta" || words[2] != "gamma" {
		t.Fatalf("words = %v", words)
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(path, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := s.AddWordsFile("l", link); err == nil {
		t.Fatalf("symlink word file must be rejected")
	}
}

// EOF: "dict_test.go"
