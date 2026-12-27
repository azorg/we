// File: "const.go"

package dict

// Limits and invariants of dictionary loading and lookup.
const (
	// MaxNameLen bounds a dictionary name.
	MaxNameLen = 64

	// MaxWords bounds the number of words in one dictionary.
	MaxWords = 100000

	// MaxWordLen bounds one word in bytes.
	MaxWordLen = 256

	// MaxFileBytes bounds a plain-text word list file.
	MaxFileBytes = 1 << 20

	// MaxFileLines bounds the number of lines read from a word list file.
	MaxFileLines = 200000
)

// EOF: "const.go"
