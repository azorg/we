// File: "openflag_other.go"

//go:build !unix

package audit

// O_NOFOLLOW is 0 on platforms without the open(2) O_NOFOLLOW flag; callers
// cannot reject a symlinked journal path at open time there (SPEC-F C-01).
const O_NOFOLLOW = 0

// EOF: "openflag_other.go"
