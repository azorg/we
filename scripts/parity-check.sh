#!/usr/bin/env bash
# File: "parity-check.sh"
#
# Parity matrix gate (AC-COMPAT-001): validates doc/ai/quality/PARITY.tsv
# schema, classifications and reasons for planned/accepted/out-of-scope rows.
# All messages/comments English. Exit codes: 0 PASS/SKIP, 1 findings, 2 usage.

set -u
ROOT="."
SELF=0
while [ $# -gt 0 ]; do
  case "$1" in
    --root) ROOT=${2:-}; shift 2 ;;
    --self-test) SELF=1; shift ;;
    -h|--help) sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "parity-check: unknown option $1" >&2; exit 2 ;;
  esac
done

check_file() {
  local file=$1 fail=0 rows=0 open=0 match=0 planned=0 accepted=0 out=0 seen=""
  [ -f "$file" ] || { echo "parity-check: FAIL: missing $file"; return 1; }
  local header
  header=$(head -n1 "$file")
  if [ "$header" != $'ID\tArea\tPi\tOpencode\tCodewhale\tWe\tStatus\tReason' ]; then
    echo "parity-check: FAIL: bad header in $file"; return 1
  fi
  while IFS=$'\t' read -r id area pi oc cw we status reason; do
    [ -z "$id" ] && continue
    [ "$id" = "ID" ] && continue
    rows=$((rows+1))
    if [ -z "$area" ] || [ -z "$pi" ] || [ -z "$oc" ] || [ -z "$cw" ] || [ -z "$we" ] || [ -z "$status" ]; then
      echo "parity-check: FAIL: $id: empty required column"; fail=1; continue
    fi
    if printf '%s\n' "$seen" | grep -qx "$id"; then
      echo "parity-check: FAIL: duplicate id $id"; fail=1
    fi
    seen="$seen
$id"
    case "$status" in
      match) match=$((match+1)) ;;
      planned) planned=$((planned+1)) ;;
      accepted) accepted=$((accepted+1)) ;;
      out-of-scope) out=$((out+1)) ;;
      open) open=$((open+1)); echo "parity-check: FAIL: $id: open/unclassified row"; fail=1 ;;
      *) echo "parity-check: FAIL: $id: invalid status '$status'"; fail=1 ;;
    esac
    if [ "$status" != "match" ] && [ -z "$reason" ]; then
      echo "parity-check: FAIL: $id: status $status requires reason"; fail=1
    fi
    if [ "$status" = "match" ] && [ -z "$we" ]; then
      echo "parity-check: FAIL: $id: match without we column"; fail=1
    fi
  done < "$file"
  if [ "$rows" -eq 0 ]; then echo "parity-check: FAIL: empty matrix"; fail=1; fi
  if [ "$fail" -eq 0 ]; then
    echo "parity-check: ok (rows=$rows match=$match planned=$planned accepted=$accepted out=$out)"
  fi
  return "$fail"
}

if [ "$SELF" -eq 1 ]; then
  tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
  mkdir -p "$tmp/doc/ai/quality"
  printf 'ID\tArea\tPi\tOpencode\tCodewhale\tWe\tStatus\tReason\nP-1\tCLI\tp\to\tc\twe\tmatch\treason\nP-2\tTUI\tp\to\tc\t-\tplanned\tnext\n' > "$tmp/doc/ai/quality/PARITY.tsv"
  check_file "$tmp/doc/ai/quality/PARITY.tsv" >/dev/null || { echo "self-test FAIL: good fixture"; exit 1; }
  printf 'ID\tArea\tPi\tOpencode\tCodewhale\tWe\tStatus\tReason\nP-1\tCLI\tp\to\tc\twe\topen\t\n' > "$tmp/doc/ai/quality/PARITY.tsv"
  if check_file "$tmp/doc/ai/quality/PARITY.tsv" >/dev/null 2>&1; then echo "self-test FAIL: bad fixture passed"; exit 1; fi
  echo "parity-check: self-test ok (2 cases)"; exit 0
fi
check_file "$ROOT/doc/ai/quality/PARITY.tsv"
