#!/usr/bin/env bash
# checksums.sh sign|check|verify — контрольные суммы и подпись артефактов
# (REGULATION §5.9). Суммы — SHA-256 в CHECKSUMS.txt (формат sha256sum);
# подпись — detached, если найден инструмент (`minisign`, иначе `gpg`).
# Проверка обязательна перед публикацией: подпись без проверки — ритуал.
#   checksums.sh sign dist/           # CHECKSUMS.txt + подпись (если есть)
#   checksums.sh check dist/          # сверить файлы с CHECKSUMS.txt
#   checksums.sh verify <sum> <file>  # одна строка
set -uo pipefail
SELF=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$SELF
while [ "$ROOT" != "/" ] && [ ! -d "$ROOT/.git" ] && [ ! -f "$ROOT/VERSION.txt" ]; do
    ROOT=$(dirname "$ROOT")
done
cd "$ROOT" || exit 2
OUT=${CHECKSUMS:-CHECKSUMS.txt}

cmd=${1:-}; shift || true
case "$cmd" in
    sign)
        [ $# -gt 0 ] || { echo "usage: checksums.sh sign <dir|files...>" >&2; exit 2; }
        : > "$OUT"
        for p in "$@"; do
            if [ -d "$p" ]; then
                find "$p" -type f ! -name "$(basename "$OUT")" -print0 \
                    | sort -z | xargs -0 sha256sum >> "$OUT"
            else
                sha256sum "$p" >> "$OUT"
            fi
        done
        echo "checksums: $(wc -l < "$OUT") файл(ов) -> $OUT"
        if command -v minisign >/dev/null 2>&1; then
            minisign -Sm "$OUT" >/dev/null 2>&1 && echo "checksums: подписано minisign ($OUT.minisig)"
        elif command -v gpg >/dev/null 2>&1; then
            gpg --detach-sign --armor --yes "$OUT" 2>/dev/null \
                && echo "checksums: подписано gpg ($OUT.asc)"
        else
            echo "checksums: инструмента подписи нет — только суммы (записать в отчёт)"
        fi
        ;;
    check)
        [ -f "$OUT" ] || { echo "checksums: нет $OUT" >&2; exit 2; }
        sha256sum -c "$OUT"; rc=$?
        if [ -f "$OUT.minisig" ] && command -v minisign >/dev/null 2>&1; then
            minisign -Vm "$OUT" -x "$OUT.minisig" >/dev/null && echo "checksums: подпись верна" || rc=1
        elif [ -f "$OUT.asc" ] && command -v gpg >/dev/null 2>&1; then
            gpg --verify "$OUT.asc" "$OUT" 2>/dev/null && echo "checksums: подпись верна" || rc=1
        fi
        exit "$rc"
        ;;
    verify)
        [ $# -eq 2 ] || { echo "usage: checksums.sh verify <sum> <file>" >&2; exit 2; }
        sum=$(sha256sum "$2" | awk '{print $1}')
        [ "$sum" = "$1" ] && echo "checksums: ok $2" || { echo "checksums: FAIL $2" >&2; exit 1; }
        ;;
    *) sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
