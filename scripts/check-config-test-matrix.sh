#!/usr/bin/env bash
# File: "check-config-test-matrix.sh"
#
# Validate the TD-004 configuration/CLI/TUI automation coverage matrix
# doc/ai/qa/CONFIG-TEST-MATRIX.tsv (header, unique IDs, complete rows, no
# OPEN rows).
# Exit codes: 0 — PASS/SKIP, 1 — findings, 2 — usage error.

set -u
ROOT=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
MATRIX="$ROOT/doc/ai/qa/CONFIG-TEST-MATRIX.tsv"

if [ ! -s "$MATRIX" ]; then
    echo "config-matrix-check: FAIL: missing $MATRIX" >&2
    exit 1
fi
python3 - "$MATRIX" <<'PY'
import sys
path = sys.argv[1]
want = ["ID", "Область", "Способ/ключ", "CLI", "Unit/TUI", "PTY/tmux", "Fuzz/golden", "Статус", "Примечание"]
rows = []
with open(path, encoding="utf-8") as fh:
    for n, line in enumerate(fh, 1):
        line = line.rstrip("\n")
        if not line or line.startswith("#"):
            continue
        rows.append((n, line.split("\t")))
if not rows:
    print("config-matrix-check: FAIL: empty matrix", file=sys.stderr)
    sys.exit(1)
if rows[0][1] != want:
    print("config-matrix-check: FAIL: bad header: %r" % (rows[0][1],), file=sys.stderr)
    sys.exit(1)
seen = set()
fail = 0
data = 0
for n, cols in rows[1:]:
    if len(cols) != len(want):
        print("config-matrix-check: FAIL: line %d has %d columns, want %d" % (n, len(cols), len(want)), file=sys.stderr)
        fail = 1
        continue
    rid = cols[0].strip()
    if not rid or rid in seen:
        print("config-matrix-check: FAIL: line %d duplicate/empty ID %q" % (n, rid), file=sys.stderr)
        fail = 1
    seen.add(rid)
    for i, c in enumerate(cols):
        if not c.strip():
            print("config-matrix-check: FAIL: line %d empty column %s" % (n, want[i]), file=sys.stderr)
            fail = 1
    status = cols[7].strip()
    if status not in ("PASS", "SKIP"):
        print("config-matrix-check: FAIL: line %d non-closed status %q (OPEN rows are forbidden)" % (n, status), file=sys.stderr)
        fail = 1
    data += 1
if data < 20:
    print("config-matrix-check: FAIL: only %d coverage rows (want >= 20)" % data, file=sys.stderr)
    fail = 1
if fail:
    sys.exit(1)
print("config-matrix-check: ok (rows=%d, no OPEN)" % data)
PY
