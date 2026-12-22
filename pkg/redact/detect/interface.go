// File: "interface.go"

package detect

// Contract of the detect package:
//
//   - Library is the serializable template library (version, templates,
//     dictionaries) shared by the embedded baseline and external YAML/JSON/TXT
//     files;
//   - Load and LoadFile parse external libraries with size and structure
//     limits and fail closed on invalid input;
//   - Embedded returns the built-in zero-config library;
//   - Merge combines libraries, later templates overriding earlier ones by ID;
//   - Compile validates templates, resolves capture groups, compiles regular
//     expressions, validators and context checks, and returns a Compiled
//     matcher;
//   - Compiled.Scan returns candidate spans (capture group or whole match)
//     with entity kind and compiled replacement rule.
//
// Named validators are shared with the transform package (checksums) and
// include context checks for numeric literals, code expressions, domains,
// usernames, backslash paths, URLs, addresses, postal codes and coordinate
// ranges.

// EOF: "interface.go"
