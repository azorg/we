#!/usr/bin/env bash
# arch-check.sh — architecture boundary gate (REGULATION §6.2).
# Rule source: doc/ai/quality/ARCH-RULES.tsv, lines:
#   <source-package>\t<forbidden-import-regex>\t<reason>
# Source may list several packages separated by spaces; `./...` means all.
# A rule is violated when a source import matches the forbidden pattern.
# No rules file or go.mod — SKIP (boundaries not declared / not a Go project).
set -uo pipefail
SELF=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$SELF
while [ "$ROOT" != "/" ] && [ ! -d "$ROOT/.git" ] && [ ! -f "$ROOT/VERSION.txt" ]; do
    ROOT=$(dirname "$ROOT")
done
cd "$ROOT" || exit 2
RULES=${ARCH_RULES:-doc/ai/quality/ARCH-RULES.tsv}
[ -f "$RULES" ] || { echo "arch: skip (no $RULES)"; exit 0; }
[ -f go.mod ] || { echo "arch: skip (no go.mod)"; exit 0; }
command -v go >/dev/null 2>&1 || { echo "arch: skip (no go)" >&2; exit 0; }

bad=0; checked=0
while IFS=$'\t' read -r from forbid why; do
    case "$from" in ''|'#'*) continue ;; esac
    [ -n "$forbid" ] || continue
    for pkg in $from; do
        deps=$(go list -f '{{join .Imports "\n"}}' "$pkg" 2>/dev/null) || continue
        checked=$((checked + 1))
        hit=$(printf '%s\n' "$deps" | grep -E "$forbid" | head -n3)
        if [ -n "$hit" ]; then
            bad=1
            printf 'FAIL %s -> %s (%s): %s\n' "$pkg" "$forbid" \
                "${why:-boundary}" "$(echo "$hit" | tr '\n' ' ')"
        fi
    done
done < "$RULES"
[ "$checked" -eq 0 ] && { echo "arch: skip (no rules)"; exit 0; }
[ "$bad" -eq 0 ] && echo "arch: ok ($checked rules)"
exit "$bad"
