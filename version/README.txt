package version // import "github.com/azorg/we/version"

Package version stores build metadata for the we binary.

Version, GitHash, and BuildTime are injected by the Go linker at build time (see
the root Makefile):

    -ldflags "-s -w \
      -X github.com/azorg/we/version.Version=0.0.1 \
      -X github.com/azorg/we/version.GitHash=abc1234 \
      -X github.com/azorg/we/version.BuildTime=2026-12-19T00:00:00Z"

Without linker flags the package keeps DEFAULT_VERSION ("0.0.0") and empty
optional fields; builds remain valid and BuildInfo never panics.

The package is intentionally free of side effects and external dependencies so
it can be used by any command in the module.

CONSTANTS

const DEFAULT_VERSION = "0.0.0"
    DEFAULT_VERSION is used when no version is injected at build time.


VARIABLES

var (
	// Version is the build version (for example "0.0.1").
	Version = DEFAULT_VERSION

	// GitHash is the short git commit hash of the build, if available.
	GitHash string

	// BuildTime is the build timestamp, if available.
	BuildTime string
)
    Build metadata injected via -ldflags -X.


FUNCTIONS

func BuildInfo() string
    BuildInfo returns build metadata as a single string:

        0.0.1+abc1234 (build 2026-12-19T00:00:00Z)

    GitHash and BuildTime are appended only when non-empty. The string is
    composed on every call, so help/version output never serves stale data.


TYPES

type Interface interface {
	// BuildInfo returns version, optional git hash, and optional build time
	// formatted as one human-readable string.
	BuildInfo() string
}
    Interface describes the version component contract implemented by this
    package: it exposes formatted linker-injected build metadata.

    The contract is intentionally small; the package-level BuildInfo function
    and the package variables Version, GitHash, BuildTime are the public API.

