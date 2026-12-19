#!/usr/bin/env bash
# File: "check-man.sh"
#
# Man page check for We Extend: RU and EN pages must exist, be non-empty and
# carry standard man sections plus the product name/command.
# Exit codes: 0 — PASS, 1 — findings.

set -u
ROOT=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
fail=0
err() { echo "man-check: FAIL: $*" >&2; fail=1; }

[ -s "$ROOT/doc/man/we.1" ] || err "missing or empty: doc/man/we.1 (EN)"
[ -s "$ROOT/doc/man/we.ru.1" ] || err "missing or empty: doc/man/we.ru.1 (RU)"

[ -s "$ROOT/doc/man/we.1" ] && {
  grep -q '^\.TH WE 1' "$ROOT/doc/man/we.1" || err "EN man page missing .TH WE 1"
  for sec in NAME SYNOPSIS DESCRIPTION COMMANDS OPTIONS ENVIRONMENT EXAMPLES; do
    grep -q "^\.SH $sec$" "$ROOT/doc/man/we.1" || err "EN man page missing .SH $sec"
  done
  grep -q -- '--help' "$ROOT/doc/man/we.1" || err "EN man page missing help options"
}
[ -s "$ROOT/doc/man/we.ru.1" ] && {
  grep -q '^\.TH WE 1' "$ROOT/doc/man/we.ru.1" || err "RU man page missing .TH WE 1"
  for sec in НАЗВАНИЕ СИНТАКСИС ОПИСАНИЕ КОМАНДЫ ОПЦИИ ФАЙЛЫ БЕЗОПАСНОСТЬ ПРИМЕРЫ; do
    grep -q "^\.SH $sec$" "$ROOT/doc/man/we.ru.1" || err "RU man page missing .SH $sec"
  done
  grep -q "^\.SH ПЕРЕМЕННЫЕ" "$ROOT/doc/man/we.ru.1" || err "RU man page missing .SH ПЕРЕМЕННЫЕ"
  grep -q -- '--help' "$ROOT/doc/man/we.ru.1" || err "RU man page missing help options"
}

if [ "$fail" -eq 0 ]; then
  echo "man-check: ok (EN+RU)"
fi
exit "$fail"
