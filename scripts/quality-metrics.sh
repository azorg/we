#!/usr/bin/env bash
# quality-metrics.sh [--dry-run] — metrics from artifacts (REGULATION §10).
# Counts numbers only from files in the tree (reports, registries, repo) and
# appends a line to doc/ai/quality/METRICS-HISTORY.tsv. History is never
# rewritten: the trend matters more than a single value.
set -uo pipefail
SELF=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$SELF
while [ "$ROOT" != "/" ] && [ ! -d "$ROOT/.git" ] && [ ! -f "$ROOT/VERSION.txt" ]; do
    ROOT=$(dirname "$ROOT")
done
cd "$ROOT" || exit 2
HIST=${METRICS_HISTORY:-doc/ai/quality/METRICS-HISTORY.tsv}
mkdir -p "$(dirname "$HIST")"
[ -f "$HIST" ] || printf '# date\tbugs\topen\tdebt\tdocs\ttests\n' > "$HIST"

count_files() { find "$1" -maxdepth 1 -type f \
    \( -name '*.md' -o -name '*.txt' \) ! -name 'README.*' 2>/dev/null \
    | wc -l | tr -d ' '; }
bugs=$(count_files doc/ai/bugs)
# open bugs: status in the report header; closed (ИСПРАВЛЕН/ЗАКРЫТ/РЕШЕН)
# markers are Russian because doc/ai documents are Russian (D-11).
open=0
while IFS= read -r f; do
    grep -qE 'Статус[:|][^|]*(ИСПРАВЛЕН|ЗАКРЫТ|РЕШЕН)' "$f" || open=$((open + 1))
done < <(grep -rIlE 'Статус[:|][^|]*(ОТКРЫТ|В РАБОТЕ|АКТИВ|NEW)' doc/ai/bugs 2>/dev/null)
debt=$(find doc/ai/debt doc/ai/dept -maxdepth 1 -type f \
    \( -name '*.md' -o -name '*.txt' \) ! -name 'README.*' \
    ! -name 'TECH-DEBT.md' 2>/dev/null | wc -l | tr -d ' ')
docs=$(find doc -type f \( -name '*.md' -o -name '*.txt' \) \
    -not -path 'doc/history/*' 2>/dev/null | wc -l | tr -d ' ')
tests=$(grep -rIl -E '^func Test|^test_' --include='*_test.go' --include='test_*.py' . \
    2>/dev/null | wc -l | tr -d ' ')

row=$(printf '%s\t%s\t%s\t%s\t%s\t%s' "$(date -u +%F)" "$bugs" "$open" "$debt" "$docs" "$tests")
echo "metrics: $row"
if [ "${1:-}" = "--dry-run" ]; then exit 0; fi
printf '%s\n' "$row" >> "$HIST"
echo "metrics: appended to $HIST (history is append-only)"
