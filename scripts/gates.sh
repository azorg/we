#!/usr/bin/env bash
# gates.sh [fast|full|night] — gate levels (REGULATION §6.3).
# Time budget is part of the gate: exceeding it = FAIL. Each run appends a
# line to doc/ai/quality/GATES-TIME.tsv (append-only, history is never
# rewritten). A missing target is SKIP with a record, not an error:
# level composition is shared, targets are project-specific.
set -uo pipefail
LEVEL=${1:-full}
SELF=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$SELF
while [ "$ROOT" != "/" ] && [ ! -d "$ROOT/.git" ] && [ ! -f "$ROOT/VERSION.txt" ]; do
    ROOT=$(dirname "$ROOT")
done
cd "$ROOT" || exit 2
HIST=${GATES_HISTORY:-doc/ai/quality/GATES-TIME.tsv}
mkdir -p "$(dirname "$HIST")"
[ -f "$HIST" ] || printf '# ts\tlevel\tsec\tbudget\tstatus\n' > "$HIST"

case "$LEVEL" in
    fast)  BUDGET=${GATES_FAST_BUDGET:-120}
           TARGETS="fmt-check vet lint test" ;;
    full)  BUDGET=${GATES_FULL_BUDGET:-900}
           TARGETS="check test-race arch-check itest sast-gate contracts-check" ;;
    night) BUDGET=${GATES_NIGHT_BUDGET:-10800}
           TARGETS="check gates-full fuzz mutation bench" ;;
    *) echo "usage: gates.sh [fast|full|night]" >&2; exit 2 ;;
esac

has_target() { grep -qE "^$1[[:space:]]*:" Makefile 2>/dev/null; }
start=$(date +%s)
fail=0; skip=""
for t in $TARGETS; do
    if ! has_target "$t"; then skip="$skip $t"; continue; fi
    printf '>>> %s: make %s\n' "$LEVEL" "$t"
    make "$t" || fail=1
done
sec=$(( $(date +%s) - start ))
status=OK
[ "$fail" -eq 1 ] && status=FAIL
[ "$sec" -gt "$BUDGET" ] && { status=FAIL; echo "budget: ${sec}s > ${BUDGET}s" >&2; }
printf '%s\t%s\t%s\t%s\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    "$LEVEL" "$sec" "$BUDGET" "$status" >> "$HIST"
[ -n "$skip" ] && echo "skip (missing target):$skip"
echo "gates[$LEVEL]: $status (${sec}s, budget ${BUDGET}s)"
[ "$status" = OK ]
