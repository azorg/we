#!/usr/bin/env bash
# File: "check-man.sh"
#
# Man page check for We Extend: RU and EN pages must exist as pairs, be
# non-empty and carry standard man sections plus the product name/command.
# All pages in doc/man must have both language versions. Pass --self-test to
# run negative checks against a temporary copy of the fixture.
# Usage: scripts/check-man.sh [ROOT] [--self-test]
# Exit codes: 0 — PASS, 1 — findings.

set -u

SELF=0
ROOT=""
for arg in "$@"; do
  case "$arg" in
    --self-test) SELF=1 ;;
    -h|--help)
      sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      if [ -z "$ROOT" ]; then
        ROOT=$arg
      else
        echo "man-check: unexpected argument: $arg" >&2
        exit 2
      fi
      ;;
  esac
done
ROOT=${ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}

PAGES="we we-config we-run we-tui we-session we-ext we-doctor we-pack"
fail=0
err() { echo "man-check: FAIL: $*" >&2; fail=1; }

check_page_pair() {
  local root=$1 name=$2
  local en="$root/doc/man/$name.1"
  local ru="$root/doc/man/$name.ru.1"
  local title sec entry en_sec ru_sec en_has ru_has

  title=$(printf '%s' "$name" | tr '[:lower:]' '[:upper:]')
  [ -s "$en" ] || err "missing or empty: doc/man/$name.1 (EN)"
  [ -s "$ru" ] || err "missing or empty: doc/man/$name.ru.1 (RU)"

  if [ -s "$en" ]; then
    grep -q "^\.TH $title 1" "$en" || err "EN man page missing .TH $title 1: doc/man/$name.1"
    for sec in NAME SYNOPSIS DESCRIPTION EXAMPLES "SEE ALSO"; do
      grep -q "^\.SH $sec$" "$en" || err "EN man page missing .SH $sec: doc/man/$name.1"
    done
    grep -qE '^\.SH (COMMANDS|OPTIONS)$' "$en" \
      || err "EN man page missing .SH COMMANDS or .SH OPTIONS: doc/man/$name.1"
    grep -q -- '--help' "$en" || err "EN man page missing help options (--help): doc/man/$name.1"
  fi

  if [ -s "$ru" ]; then
    grep -q "^\.TH $title 1" "$ru" || err "RU man page missing .TH $title 1: doc/man/$name.ru.1"
    for sec in НАЗВАНИЕ СИНТАКСИС ОПИСАНИЕ ПРИМЕРЫ "СМ. ТАКЖЕ"; do
      grep -q "^\.SH $sec$" "$ru" || err "RU man page missing .SH $sec: doc/man/$name.ru.1"
    done
    grep -qE '^\.SH (КОМАНДЫ|ОПЦИИ)$' "$ru" \
      || err "RU man page missing .SH КОМАНДЫ or .SH ОПЦИИ: doc/man/$name.ru.1"
    grep -q -- '--help' "$ru" || err "RU man page missing help options (--help): doc/man/$name.ru.1"
  fi

  if [ -s "$en" ] && [ -s "$ru" ]; then
    local pairs=(
      "NAME:НАЗВАНИЕ"
      "SYNOPSIS:СИНТАКСИС"
      "DESCRIPTION:ОПИСАНИЕ"
      "COMMANDS:КОМАНДЫ"
      "OPTIONS:ОПЦИИ"
      "ENVIRONMENT:ПЕРЕМЕННЫЕ ОКРУЖЕНИЯ"
      "FILES:ФАЙЛЫ"
      "EXIT STATUS:КОДЫ ВОЗВРАТА"
      "TUI COMMANDS:КОМАНДЫ TUI"
      "EXAMPLES:ПРИМЕРЫ"
      "SEE ALSO:СМ. ТАКЖЕ"
    )
    for entry in "${pairs[@]}"; do
      en_sec=${entry%%:*}
      ru_sec=${entry#*:}
      en_has=0
      ru_has=0
      grep -q "^\.SH $en_sec$" "$en" && en_has=1
      grep -q "^\.SH $ru_sec$" "$ru" && ru_has=1
      if [ "$en_has" -eq 1 ] && [ "$ru_has" -ne 1 ]; then
        err "RU man page missing .SH $ru_sec (paired with EN .SH $en_sec): doc/man/$name.ru.1"
      fi
      if [ "$ru_has" -eq 1 ] && [ "$en_has" -ne 1 ]; then
        err "EN man page missing .SH $en_sec (paired with RU .SH $ru_sec): doc/man/$name.1"
      fi
    done
    local sh_en sh_ru ss_en ss_ru
    sh_en=$(grep -c '^\.SH ' "$en")
    sh_ru=$(grep -c '^\.SH ' "$ru")
    [ "$sh_en" -eq "$sh_ru" ] \
      || err "section count mismatch: doc/man/$name.1 ($sh_en) != doc/man/$name.ru.1 ($sh_ru)"
    ss_en=$(grep -c '^\.SS ' "$en")
    ss_ru=$(grep -c '^\.SS ' "$ru")
    [ "$ss_en" -eq "$ss_ru" ] \
      || err "subsection count mismatch: doc/man/$name.1 ($ss_en) != doc/man/$name.ru.1 ($ss_ru)"
  fi
}

check_root() {
  local root=$1 name f base
  local man_dir="$root/doc/man"
  for name in $PAGES; do
    check_page_pair "$root" "$name"
  done
  if [ -d "$man_dir" ]; then
    for f in "$man_dir"/*.1; do
      [ -e "$f" ] || continue
      case "$f" in
        *.ru.1) continue ;;
      esac
      base=${f%.1}
      [ -s "$base.ru.1" ] || err "missing or empty RU pair: doc/man/${base##*/}.ru.1"
    done
    for f in "$man_dir"/*.ru.1; do
      [ -e "$f" ] || continue
      base=${f%.ru.1}
      [ -s "$base.1" ] || err "missing or empty EN pair: doc/man/${base##*/}.1"
    done
  fi
}

self_test() {
  local tmp self_fail=0
  tmp=$(mktemp -d) || {
    echo "man-check: self-test FAIL: mktemp failed" >&2
    return 1
  }
  reset_fixture() {
    rm -rf "$tmp/doc"
    mkdir -p "$tmp/doc/man"
    cp -R "$ROOT/doc/man/." "$tmp/doc/man/"
  }
  run_case() {
    local want=$1 label=$2 got
    fail=0
    check_root "$tmp" >/dev/null 2>&1
    got=$fail
    if [ "$got" -ne "$want" ]; then
      echo "man-check: self-test FAIL: $label (exit=$got want=$want)" >&2
      self_fail=1
    fi
  }

  reset_fixture
  run_case 0 "valid fixture"

  reset_fixture
  rm -f "$tmp/doc/man/we-run.ru.1"
  run_case 1 "missing RU pair"

  reset_fixture
  sed -i '/^\.SH EXAMPLES$/d' "$tmp/doc/man/we-config.1"
  run_case 1 "missing EN section"

  reset_fixture
  sed -i 's/--help/help/g' "$tmp/doc/man/we-tui.1"
  run_case 1 "missing --help"

  reset_fixture
  sed -i '/^\.SH ОПЦИИ$/d' "$tmp/doc/man/we-ext.ru.1"
  run_case 1 "RU/EN structure mismatch"

  reset_fixture
  rm -f "$tmp/doc/man/we-doctor.1"
  run_case 1 "orphan RU page"

  rm -rf "$tmp"
  if [ "$self_fail" -eq 0 ]; then
    echo "man-check: self-test ok"
    return 0
  fi
  return 1
}

if [ "$SELF" -eq 1 ]; then
  self_test
  exit $?
fi

check_root "$ROOT"
if [ "$fail" -eq 0 ]; then
  echo "man-check: ok (EN+RU)"
fi
exit "$fail"
