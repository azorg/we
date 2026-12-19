#!/usr/bin/env bash
# File: "commands-check.sh"
#
# Verify that the TUI command registry matches the normative command list
# (SPEC-V), user guide RU/EN, man pages RU/EN and the /help golden screen.
# Exit codes: 0 — PASS, 1 — drift/findings, 2 — usage/environment error.

set -uo pipefail

ROOT=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
REG="$ROOT/internal/tui/command_registry.go"
if [ ! -f "$REG" ]; then
  echo "commands-check: registry not found: $REG" >&2
  exit 2
fi
fail=0
err() { echo "commands-check: FAIL: $*" >&2; fail=1; }

cmds=$(grep -oE 'Name:[[:space:]]+"/[A-Za-z0-9_-]+"' "$REG" \
  | sed -E 's/.*"(\/[^"]+)".*/\1/' | sort -u)
count=$(printf '%s\n' "$cmds" | grep -c '^/' || true)
if [ "$count" -eq 0 ]; then
  echo "commands-check: no commands parsed from $REG" >&2
  exit 2
fi

files=(
  doc/SPEC/SPEC-V-tui-commands.md
  doc/manual/guide.ru.md
  doc/manual/guide.en.md
  doc/man/we.1
  doc/man/we.ru.1
  internal/tui/testdata/golden/help-80x24.txt
)
for f in "${files[@]}"; do
  [ -s "$ROOT/$f" ] || err "missing documentation file: $f"
done

while IFS= read -r cmd; do
  [ -n "$cmd" ] || continue
  for f in "${files[@]}"; do
    [ -s "$ROOT/$f" ] || continue
    if ! grep -Fq -- "$cmd" "$ROOT/$f"; then
      err "$f missing command $cmd"
    fi
  done
done <<< "$cmds"

if [ "$fail" -eq 0 ]; then
  echo "commands-check: ok ($count commands)"
fi
exit "$fail"

# EOF: "commands-check.sh"
