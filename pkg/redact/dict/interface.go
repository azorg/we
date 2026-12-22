// File: "interface.go"

package dict

// Contract of the dictionary package:
//
//   - Set stores named word lists loaded by the caller (typically from an
//     external template library); New returns an empty set;
//   - Add registers or replaces a named dictionary after validation;
//   - AddWordsFile loads a plain-text word list (one word per line, '#'
//     comments allowed) into a named dictionary;
//   - Words returns a copy of the words of a dictionary;
//   - Names lists dictionary names in sorted order;
//   - Pick chooses a deterministic replacement word for a seed while avoiding
//     the original word whenever an alternative exists.
//
// The package has no package-level mutable state and no built-in word data.

// EOF: "interface.go"
