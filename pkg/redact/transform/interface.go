// File: "interface.go"

package transform

// Contract of the transform package:
//
//   - Rule is the declarative replacement rule shared by embedded and
//     external template libraries;
//   - DefaultRule returns the category-specific default rule for an entity
//     kind (auto character-class substitution when no structured generator
//     applies);
//   - Compile validates a rule and precomputes its character classes,
//     checksum target and dictionary name;
//   - Compiled.Apply produces a deterministic format-preserving substitution
//     for a value and Context (kind, sequence, nonce, source text, dictionary
//     set);
//   - checksum helpers validate and repair INN, SNILS, OGRN, OGRNIP, payment
//     card (Luhn), IBAN and Russian bank account control keys. Validation is
//     exported so the detection library uses the same algorithms.

// EOF: "interface.go"
