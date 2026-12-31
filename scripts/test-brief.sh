#!/usr/bin/env bash
# File: "test-brief.sh"

set -eu
root=$(mktemp -d)
trap 'rm -rf -- "$root"' EXIT
mkdir -p "$root/doc/ai/plans"
plan() {
	printf '# Test plan\n\n%s\n' "$2" > "$root/doc/ai/plans/$1.md"
}
plan 0001.plan-active '| Статус | В РАБОТЕ — один этап завершён, другой отменён |'
plan 0002.plan-closed 'Статус: ЗАКРЫТ.'
plan 0003.plan-cancelled '**Статус:** Отменён'
plan 0004.plan-deferred '| Статус | ОТЛОЖЕНО |'
plan 0005.plan-draft '- Статус: черновик'
plan 0006.plan-legacy-done '2026-12-23 · в работе/выполнено (D-206) ·'
plan 0007.plan-legacy-open '2026-12-23 · в работе ·'
plan 0008.plan-not-closed '| Статус | НЕ ЗАКРЫТ |'
plan 0009.findings '| Статус | В РАБОТЕ |'
plan 0010.plan-no-status $'## Narrative\n\nСтатус: В РАБОТЕ'
plan 0011.plan-revoked 'Статус: ОТОЗВАНО 2026-12-29 по решению Автора.'

out=$(LC_ALL=C bash scripts/brief.sh "$root")
if [[ $out != *'Plans: 4 [0001 0004 0007 0008] +1 draft [0005] | audits:'* ]]; then
	printf 'brief: unexpected plan summary:\n%s\n' "$out" >&2
	exit 1
fi

# EOF: "test-brief.sh"
