#!/usr/bin/env bash
# checksums.sh sign|check|verify — artifact checksums and signatures
# (REGULATION §5.9). Checksums are SHA-256 in CHECKSUMS.txt (sha256sum
# format); signature is detached if a tool is found (`minisign`, else `gpg`).
# Verification is mandatory before publishing: an unchecked signature is a
# ritual.
#   checksums.sh sign dist/           # CHECKSUMS.txt + signature (if any)
#   checksums.sh check dist/          # verify files against CHECKSUMS.txt
#   checksums.sh verify <sum> <file>  # one line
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
        echo "checksums: $(wc -l < "$OUT") file(s) -> $OUT"
        if command -v minisign >/dev/null 2>&1; then
            minisign -Sm "$OUT" >/dev/null 2>&1 && echo "checksums: signed with minisign ($OUT.minisig)"
        elif command -v gpg >/dev/null 2>&1; then
            gpg --detach-sign --armor --yes "$OUT" 2>/dev/null \
                && echo "checksums: signed with gpg ($OUT.asc)"
        else
            echo "checksums: no signing tool — checksums only (record in report)"
        fi
        ;;
    check)
        [ -f "$OUT" ] || { echo "checksums: missing $OUT" >&2; exit 2; }
        sha256sum -c "$OUT"; rc=$?
        if [ -f "$OUT.minisig" ] && command -v minisign >/dev/null 2>&1; then
            minisign -Vm "$OUT" -x "$OUT.minisig" >/dev/null && echo "checksums: signature valid" || rc=1
        elif [ -f "$OUT.asc" ] && command -v gpg >/dev/null 2>&1; then
            gpg --verify "$OUT.asc" "$OUT" 2>/dev/null && echo "checksums: signature valid" || rc=1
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
