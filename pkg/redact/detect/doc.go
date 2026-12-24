// File: "doc.go"

// Package detect implements the redaction template library: declarative
// detection templates with an optional sensitive-span capture, validators,
// context checks and a replacement rule, plus a loader for external
// YAML/JSON/TXT libraries.
//
// The embedded library (embedded.yaml) provides a zero-config baseline for
// Russian and international identifiers without built-in name or language
// dictionaries: Russian INN, SNILS, internal and foreign passports, birth
// and marriage certificates, BIK, bank accounts, KPP, OGRN, OGRNIP, IBAN,
// payment cards, email, URLs with credentials or secret query values, file
// paths for Linux/macOS/Windows/UNC, Russian and international street
// addresses, Russian and international postal codes, GPS coordinates in
// decimal and DMS form, UUID, IP addresses, MAC addresses, phones, FIO,
// logins, usernames, API tokens/JWT, passwords and PEM private keys.
//
// A template describes a complex expression and the sensitive part inside
// it (for example a Russian passport match keeps the word "паспорт" but
// replaces only the series and number), the validators and context checks
// that must hold, and the transform.Rule used for substitution.
//
// The package only detects spans; substitution is performed by the
// pkg/redact/transform package through the root engine.
package detect

// EOF: "doc.go"
