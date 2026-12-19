#!/usr/bin/env bash
# arch-check.sh — гейт архитектурных границ (REGULATION §6.2).
# Источник правил: doc/ai/quality/ARCH-RULES.tsv, строки
#   <пакет-источник>\t<запрещённый импорт(regex)>\t<причина>
# Источник может содержать несколько пакетов через пробел, `./...` — все.
# Правило нарушено, если импорт источника совпал с запрещённым шаблоном.
# Нет файла правил или go.mod — SKIP (границы не объявлены/не Go-проект).
set -uo pipefail
SELF=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$SELF
while [ "$ROOT" != "/" ] && [ ! -d "$ROOT/.git" ] && [ ! -f "$ROOT/VERSION.txt" ]; do
    ROOT=$(dirname "$ROOT")
done
cd "$ROOT" || exit 2
RULES=${ARCH_RULES:-doc/ai/quality/ARCH-RULES.tsv}
[ -f "$RULES" ] || { echo "arch: skip (нет $RULES)"; exit 0; }
[ -f go.mod ] || { echo "arch: skip (нет go.mod)"; exit 0; }
command -v go >/dev/null 2>&1 || { echo "arch: skip (нет go)" >&2; exit 0; }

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
                "${why:-граница}" "$(echo "$hit" | tr '\n' ' ')"
        fi
    done
done < "$RULES"
[ "$checked" -eq 0 ] && { echo "arch: skip (правил нет)"; exit 0; }
[ "$bad" -eq 0 ] && echo "arch: ok ($checked правил)"
exit "$bad"
