// File: "doc.go"

// Package version stores build metadata for the we binary.
//
// Version, GitHash, and BuildTime are injected by the Go linker at build
// time (see the root Makefile):
//
//	-ldflags "-s -w \
//	  -X github.com/azorg/we/version.Version=0.0.1 \
//	  -X github.com/azorg/we/version.GitHash=abc1234 \
//	  -X github.com/azorg/we/version.BuildTime=2026-12-19T00:00:00Z"
//
// Without linker flags the package keeps DEFAULT_VERSION ("0.0.0") and
// empty optional fields; builds remain valid and BuildInfo never panics.
//
// The package is intentionally free of side effects and external
// dependencies so it can be used by any command in the module.
package version

// EOF: "doc.go"
