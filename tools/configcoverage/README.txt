Command configcoverage verifies the live configuration accessibility matrix
doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv (INV-CFG-002, SPEC-W W-REQ-13/14/15,
plan 0090 S4).

The expected rows are derived from the code: every option leaf of
config.BuildMenuTree(), the redaction.yaml leaf projects.<workspace>.policy,
the documented aggregate/alias rows and the W-REQ-14 exception whitelist
(tools/configcoverage/covspec). The gate fails on a missing or unknown row, on a
wrong type column, on a status other than PASS/PASS-OP/PASS-RO, on a restricted
row without the W-REQ-14 citation, on an exception that is not in the W-REQ-14
whitelist and on any stale FAIL/DEAD_ marker.

The behavioural assertions (CLI/TUI read/write/reset for every leaf,
TAB completion chains, project files and operations) run in the
TestConfigCoverage tests of internal/config, internal/cmd and internal/tui;
make config-coverage-check runs both the tests and this verifier.
