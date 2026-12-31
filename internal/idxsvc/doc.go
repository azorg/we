// File: "doc.go"

// Package idxsvc is the thin facade for external workspace index providers.
//
// The facade owns the registry of index providers, provider selection by
// action and filters, budgeted fan-out with cancellation, validation of
// untrusted structured replies, merging/deduplication/deterministic ordering
// and limits, the complete/partial/error matrix, redaction and the shared
// text format. It contains no language analyzers, no SQL schema and no
// knowledge of concrete index storage: all indexing is implemented by
// external providers (SPEC REQ-IDX-012..REQ-IDX-020).
//
// A provider declares its identity, contract version, languages/extension
// mapping, record kinds and supported operations, and implements the three
// contract operations:
//
//	build  - build or refresh the provider index
//	query  - answer a structured query (search, sym, refs, file, map, docs, export)
//	status - report freshness and counters without rebuilding
//
// Every provider reply is untrusted data. The facade validates paths, line
// ranges, size, record and warning counts, rejects secret-like names and
// redacts secret-like values before the reply reaches CLI, JSON, MCP or an
// LLM. Forbidden names and counters are never echoed in errors.
//
// # Wire contract
//
// Provider replies are JSON objects. Unknown fields are ignored and missing
// fields default fail-closed:
//
//	query reply:   {"status","records","truncated","warnings","message"}
//	export reply:  {"status","records","truncated","warnings","message"}
//	               (records is an array of up to the requested limit record
//	               entries; truncated is true when more records exist)
//	build reply:   {"status","files","records","db-bytes","warnings","message"}
//	status reply:  {"status","state","files","records","db-bytes","contract-version","warnings","message"}
//
// A record has the fields: path, start, end, line, kind, name, language,
// provider, status, truncated, warnings. "status" is one of complete,
// partial, error; a missing status is treated as error.
//
// The facade returns Result values whose JSON field carries the same
// envelopes: a query envelope {"status","records","truncated","warnings",
// "message"}, a build/check/stats summary (files, records, db-bytes,
// contract-version, stale, providers, warnings) and an export document
// {"schema-version":1,"root","partial","truncated","providers":[{"id","status",
// "records","files","db-bytes","state","warnings","items","truncated"}]}.
// Export items hold up to the requested limit records per provider and the
// truncated flags report that more records exist; derived views (refs line
// scan, package map) are not part of the snapshot.
package idxsvc

// EOF: "doc.go"
