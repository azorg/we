// File: "main_test.go"

package main

import (
	"go/token"
	"strings"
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
	for _, f := range findings {
		if !strings.Contains(f, "CODING-STANDARD §17") {
			t.Fatalf("finding %q does not reference CODING-STANDARD §17", f)
		}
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
	glued := []byte(`// File: "sample.go"

package sample
// Glued does work.
func Glued() {}
`)
	findings, err = checkFile(token.NewFileSet(), "sample.go", glued)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || !strings.Contains(findings[0], "sample.go:4") {
		t.Fatalf("glued package-clause findings = %v, want one at sample.go:4", findings)
	}
}

// EOF: "main_test.go"
