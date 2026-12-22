// File: "doc.go"

// Package dict holds user-supplied word dictionaries for redaction
// substitution.
//
// The package is deliberately empty at build time: redaction never ships
// built-in name, surname, city or brand lists. Dictionaries are loaded from
// external template libraries (YAML/JSON dictionaries or TXT word lists) and
// used by transform rules such as "dictionary" to choose a replacement word
// of the same category.
//
// A dictionary is a named ordered set of UTF-8 words. Lookup is deterministic
// for a given seed and never returns the source word when another word is
// available. All input is bounded by the limits in const.go; external files
// are read as regular files only and never through symlinks.
package dict

// EOF: "doc.go"
