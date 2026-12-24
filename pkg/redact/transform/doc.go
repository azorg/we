// File: "doc.go"

// Package transform implements direct format-preserving substitution rules
// for redaction.
//
// A Rule describes what characters of a sensitive value may be replaced with
// which characters (a character-class map), which characters are preserved
// verbatim, whether a checksum must remain valid, or a structured generator
// for a known value category (path, URL, email, UUID, IP address, MAC
// address, access token, password, PEM private key, coordinates, address,
// phone number).
//
// Every substitution keeps the shape and category of the original value:
// digits stay digits, letters keep their script and case, separators stay in
// place, paths keep their type, nesting and extension, URLs keep their
// scheme, query parameter names and structure, UUIDs keep their version and
// variant, IP addresses use documentation ranges, MAC addresses use a
// locally administered prefix, and checksummed identifiers (INN, SNILS,
// OGRN, OGRNIP, payment cards, IBAN, Russian bank account) keep a valid
// checksum.
//
// Reverse restoration is not performed here: the engine maps every
// substitution back to the original value through its in-memory vault.
//
// The package has no external dependencies and no built-in word lists. A
// dictionary rule receives user-supplied dictionaries through Context.
package transform

// EOF: "doc.go"
