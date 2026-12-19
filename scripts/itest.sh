#!/usr/bin/env bash
# itest.sh [suite] — integration suite (REGULATION §6.5).
# A suite is an executable tests/itest/<suite>.sh; run options are set by
# the project (stand, container, ssh). Known failures live in
# doc/ai/quality/KNOWN-FAILURES.tsv:
#   <suite>\t<reason>\t<owner>\t<until YYYY-MM-DD>
# A failure from the list with an unexpired date is SKIP with a record; an
# expired date = FAIL (the list is not an amnesty). Missing suite is SKIP.
set -uo pipefail
SELF=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$SELF
while [ "$ROOT" != "/" ] && [ ! -d "$ROOT/.git" ] && [ ! -f "$ROOT/VERSION.txt" ]; do
    ROOT=$(dirname "$ROOT")
done
cd "$ROOT" || exit 2
SUITE=${1:-${SUITE:-smoke}}
KNOWN=${KNOWN_FAILURES:-doc/ai/quality/KNOWN-FAILURES.tsv}
SCRIPT="tests/itest/$SUITE.sh"

[ -x "$SCRIPT" ] || [ -f "$SCRIPT" ] || { echo "itest[$SUITE]: skip (no $SCRIPT)"; exit 0; }

known_until() { # suite -> date from the known failures list
    [ -f "$KNOWN" ] || return 0
    awk -F'\t' -v s="$SUITE" '$1 ~ /^#/ || $1=="" {next}
        $1==s {print $4; exit}' "$KNOWN"
}
start=$(date +%s)
bash "$SCRIPT"; rc=$?
sec=$(( $(date +%s) - start ))
if [ "$rc" -eq 0 ]; then echo "itest[$SUITE]: PASS (${sec}s)"; exit 0; fi
until=$(known_until)
if [ -n "$until" ] && [ "$until" \> "$(date -u +%F)" ]; then
    echo "itest[$SUITE]: KNOWN (until $until) — failure expected, defect still open"
    exit 0
fi
echo "itest[$SUITE]: FAIL (${sec}s)" >&2
exit 1
