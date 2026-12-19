#!/usr/bin/env bash
# itest.sh [suite] — интеграционный набор (REGULATION §6.5).
# Набор — исполняемый tests/itest/<suite>.sh; варианты запуска задаёт
# проект (стенд, контейнер, ssh). Известные падения ведутся в
# doc/ai/quality/KNOWN-FAILURES.tsv:
#   <suite>\t<причина>\t<владелец>\t<до ГГГГ-ММ-ДД>
# Падение из списка с непросроченной датой — SKIP с записью; истёкшая
# дата = FAIL (список не амнистия). Нет набора — SKIP.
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

[ -x "$SCRIPT" ] || [ -f "$SCRIPT" ] || { echo "itest[$SUITE]: skip (нет $SCRIPT)"; exit 0; }

known_until() { # suite -> дата из списка известных падений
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
    echo "itest[$SUITE]: KNOWN (до $until) — падение ожидаемо, дефект не закрыт"
    exit 0
fi
echo "itest[$SUITE]: FAIL (${sec}s)" >&2
exit 1
