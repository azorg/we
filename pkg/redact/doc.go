// File: "doc.go"

// Package redact performs reversible format-preserving masking of sensitive
// data at a trust boundary (for example before sending text to an LLM).
//
// The package is a public, standard-library-only library with no imports
// from the we internal tree. It combines:
//
//   - pkg/redact/detect: a zero-config embedded template library plus
//     loaders for external YAML, JSON and TXT template libraries. Templates
//     match a complex expression and mark the sensitive span inside it (for
//     example a Russian passport keeps the word "паспорт" and masks only the
//     series and number);
//   - pkg/redact/transform: declarative replacement rules. A rule maps
//     character classes to allowed replacement classes (digits to digits,
//     letters to the same script and case, separators preserved), repairs
//     checksums (INN, SNILS, OGRN, OGRNIP, Luhn, IBAN, Russian bank account)
//     or runs a structured generator (path, URL, email, domain, UUID, IP,
//     MAC, access token, password, PEM key, coordinates, address, phone);
//   - pkg/redact/dict: optional user-supplied dictionaries. No name,
//     surname, city or brand lists are built in; dictionaries are loaded
//     from external libraries and can be attached through options.
//
// By default the engine uses the format-preserving "surrogate" style:
// substitutions keep the shape and category of the original value and
// remain reversible through an in-memory vault. The "placeholder" style
// (opaque __WE_<nonce>_<KIND>_<seq>__ tokens) and Enabled=false are
// emergency fallbacks. Unmask, StreamDecoder and Unresolved support both
// styles.
//
// The package preserves the existing redaction contract: explicit inline
// markers, tags, allowlists, entity filters, per-value decisions, policy
// (ask/mask/send), workspace path exemptions and unique stable substitutions
// for the same source value within one engine. The inline masking marker
// masks a value unconditionally, while the inverse #as-is[...] marker passes
// its enclosed literal text to the provider without redaction.
package redact

// EOF: "doc.go"
