// File: "main_test.go"

package main

import (
	"go/token"
	"testing"
)

func TestCheckFileBlankLines(t *testing.T) {
	bad := []byte(`// File: "sample.go"

package sample

type T struct {
	// A is first.
	A int
	// B is second.
	B int
}

// First does work.
func First() {}
// Second does work.
func Second() {}
`)
	findings, err := checkFile(token.NewFileSet(), "sample.go", bad)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 2 {
		t.Fatalf("findings = %d, want 2: %v", len(findings), findings)
	}
	good := []byte(`// File: "sample.go"

package sample

type T struct {
	// A is first.
	A int

	// B is second.
	B int
}

// First does work.
func First() {}

// Second does work.
func Second() {}
`)
	findings, err = checkFile(token.NewFileSet(), "sample.go", good)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Fatalf("findings = %v, want none", findings)
	}
}

// EOF: "main_test.go"
