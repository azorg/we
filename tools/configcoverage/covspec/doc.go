// File: "doc.go"

// Package covspec carries the shared specification of the configuration
// coverage gate (INV-CFG-002, SPEC-W W-REQ-13/14/15): the W-REQ-14 exception
// whitelist, the fixture instances used to expand template leaves, the
// operation-node exclusions shared with the CLI applets and the probe values
// that make every schema leaf writable.
//
// The package is imported by the gate tool (tools/configcoverage) and by the
// package tests of internal/config, internal/cmd and internal/tui, so all
// surfaces assert the same specification.
package covspec

// EOF: "doc.go"
