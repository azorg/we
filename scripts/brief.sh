#!/usr/bin/env bash
# brief.sh — project state summary for the agent's first reply.
#
# REGULATION §5.1: at session start the agent reads AGENTS.md and gives a
# brief summary of open work instead of starting edits. Summary contents:
# TODO, tech debt, plans, open audits, open bugs, unimplemented ADR;
# priority order — §5.14b.
#
#   scripts/brief.sh [path]        # defaults to the current directory
#
# Output: text (<= 12 lines). Exit code is always 0: brief is not a gate.

set -uo pipefail
ROOT=${1:-.}
cd "$ROOT" 2>/dev/null || { echo "brief: no such directory $ROOT"; exit 0; }

todo=0; todo_top=""
if [ -f TODO.md ]; then
	# items: line "[ ] ..." or table row "| [ ] ID ..."
	todo=$(grep -cE '^(\|[[:space:]]*)?\[ \]' TODO.md 2>/dev/null || true)
	todo_top=$(grep -E '^(\|[[:space:]]*)?\[ \]' TODO.md 2>/dev/null \
		| grep -oE '\[[[:space:]]*\][^A-Za-zА-Яа-я]*[A-Za-zА-Яа-я]+-[0-9]+' \
		| grep -oE '[A-Za-zА-Яа-я]+-[0-9]+' | head -3 | tr '\n' ' ')
fi
todo=${todo:-0}

debt=0; debt_ids=""; debt_brief=""; debt_flag=""
for tool in "$ROOT/tools/debt_check.py" "${AI_RND:-../ai-rnd}/tools/debt_check.py" \
            "$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." 2>/dev/null && pwd)/tools/debt_check.py"; do
	if [ -f "$tool" ] && command -v python3 >/dev/null 2>&1; then
		line=$(python3 "$tool" --brief --root "$ROOT" 2>/dev/null || true)
		if [ -n "$line" ]; then
			# The ai-rnd debt tool prints Russian labels (doc/ai is Russian).
			debt_brief=$(printf '%s' "$line" | sed 's/^долг: //; s/ | красный флаг:.*//')
			debt_flag=$(printf '%s' "$line" | sed -n 's/.*красный флаг: //p')
			debt=$(printf '%s' "$debt_brief" | grep -oE '^[0-9]+' || true)
			debt_ids=$(printf '%s' "$debt_brief" | grep -oE 'TD-[0-9]+' | tr '\n' ' ')
			break
		fi
	fi
done
if [ -z "$debt_brief" ]; then
for f in doc/ai/debt/[0-9][0-9][0-9][0-9].*.md; do
	[ -f "$f" ] || continue
	case "$(basename "$f")" in 0000.*) continue ;; esac
	id=$(grep -m1 -oE 'TD-[0-9]{3,}' "$f" 2>/dev/null | head -1 || true)
	[ -n "$id" ] || continue
	st=$(grep -m1 -E '^- Статус:' "$f" 2>/dev/null \
		| sed 's/^- Статус:[[:space:]]*//' || true)
	if printf '%s' "$st" | grep -qE \
		'^(ОТКРЫТ|В РАБОТЕ|ЗАБЛОКИРОВАН)([[:space:]]|$)'; then
		debt=$((debt + 1)); debt_ids="$debt_ids$id "
	fi
done
fi

plans=0; plans_ids=""; drafts=0; draft_ids=""
for f in doc/ai/plans/[0-9][0-9][0-9][0-9].plan-*.md; do
	[ -f "$f" ] || continue
	# Read only header metadata, including the legacy date · status line.
	st=''; rows=0
	while IFS= read -r line || [[ -n $line ]]; do
		((++rows <= 20)) || break
		[[ $line == '## '* ]] && break
		if [[ $line =~ ^[\|*\ -]*(Статус|статус|СТАТУС)[\ *]*[:\|][\ *]*([^\|]*) ]]; then
			st=${BASH_REMATCH[2]}
			break
		elif [[ $line =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}\ ·\ +(.+) ]]; then
			st=${BASH_REMATCH[1]}
			break
		fi
	done < "$f"
	id=${f##*/}; id=${id%%.*}
	# Match the start of the status, not stage notes. Use explicit case
	# variants because make exports LC_ALL=C (no Cyrillic case folding).
	case "$st" in
		''|В\ РАБОТЕ/ВЫПОЛНЕНО*|'в работе/выполнено'*|'В работе/выполнено'*) continue ;;
		выполн*|Выполн*|ВЫПОЛН*|исполн*|Исполн*|ИСПОЛН*|закрыт*|Закрыт*|ЗАКРЫТ*|заверш*|Заверш*|ЗАВЕРШ*|отмен*|Отмен*|ОТМЕН*|отозв*|Отозв*|ОТОЗВ*|реализован*|Реализован*|РЕАЛИЗОВАН*)
			continue ;;
		черновик*|Черновик*|ЧЕРНОВИК*|предложен*|Предложен*|ПРЕДЛОЖЕН*|согласован*|Согласован*|СОГЛАСОВАН*)
			drafts=$((drafts + 1)); draft_ids="$draft_ids$id " ;;
		*) plans=$((plans + 1)); plans_ids="$plans_ids$id " ;;
	esac
done

audits=0
for f in doc/ai/audit/*.md doc/ai/audit/*.txt; do
	[ -f "$f" ] || continue
	case "$(basename "$f")" in README*) continue ;; esac
	if grep -qiE '^[|* -]*Статус[ *]*[:|][ *]*(ОТКРЫТ|В РАБОТЕ|НЕ ЗАКРЫТ)' "$f" 2>/dev/null; then
		audits=$((audits + 1))
	fi
done

bugs=0; bugs_ids=""
for f in doc/ai/bugs/*.md doc/ai/bugs/*.txt; do
	[ -f "$f" ] || continue
	case "$(basename "$f")" in README*) continue ;; esac
	# Only an explicit status field can close a report. Ignore narrative text.
	st=''
	rows=0
	while IFS= read -r line; do
		((++rows <= 20)) || break
		[[ $line == '## '* ]] && break
		if [[ $line =~ ^[\|*\ -]*Статус[\ *]*[:\|][\ *]*([^\|]*) ]]; then
			st=${BASH_REMATCH[1]}
			break
		fi
	done < "$f"
	case "$st" in
		ИСПРАВЛЕН*|ЗАКРЫТ*|РЕШЕН*|РЕШЁН*|ОТМЕН*|ПРИНЯТ*|НЕ\ ВОСПРОИЗВЕДЁН*|НЕ\ ВОСПРОИЗВЕДЕН*) continue ;;
	esac
	bugs=$((bugs + 1)); bugs_ids="$bugs_ids$(basename "$f" | grep -oE '^[0-9]+' || true) "
done

adr=0; adr_ids=""
for f in doc/ai/adr/*.md; do
	[ -f "$f" ] || continue
	case "$(basename "$f")" in README*) continue ;; esac
	if grep -qiE 'Статус.*(ПРЕДЛОЖ|ОБСУЖД|НЕ ПРИНЯТ|ЧЕРНОВИК|ОТКРЫТ)' "$f" 2>/dev/null; then
		adr=$((adr + 1))
		adr_ids="$adr_ids$(basename "$f" | grep -oE '^[0-9]+' || true) "
	fi
done

debt=${debt:-0}
[ -n "$debt_ids" ] && debt_ids=$(printf '%s' "$debt_ids" | xargs -r -d '\n' || true)
# The external debt tool prints Russian YES/NO labels; display English.
debt_flag_disp=""
case "$debt_flag" in
	ДА) debt_flag_disp="YES" ;;
	НЕТ) debt_flag_disp="NO" ;;
	"") ;;
	*) debt_flag_disp="$debt_flag" ;;
esac
backlog_line=""
for tool in "${AI_RND:-../ai-rnd}/tools/backlog_check.py" "$ROOT/tools/backlog_check.py" \
            "$HOME/work/ai-rnd/tools/backlog_check.py"; do
	if [ -f "$tool" ] && command -v python3 >/dev/null 2>&1; then
		line=$(python3 "$tool" --brief --root "$ROOT" 2>/dev/null || true)
		if [ -n "$line" ]; then backlog_line=$line; break; fi
	fi
done
if [ -z "$backlog_line" ] && [ -d doc/ai/backlog ]; then
	bn=0; bids=""
	for f in doc/ai/backlog/[0-9]*.md; do
		[ -f "$f" ] || continue
		st=$(grep -m1 -E '^- Статус:' "$f" 2>/dev/null | sed 's/^- Статус:[[:space:]]*//' || true)
		case "$st" in В\ ПЛАНАХ*|В\ ПРОЦЕССЕ*|ОТЛОЖЕНО*) bn=$((bn+1));
			bids="$bids BL-$(basename "$f" | grep -oE '^[0-9]+')" ;; esac
	done
	if [ "$bn" -gt 0 ]; then backlog_line="Бэклог: $bn [$bids ]"; backlog_line=${backlog_line% ]}]; else backlog_line="Бэклог: 0"; fi
fi

echo "[BRIEF] TODO: $todo${todo_top:+ (${todo_top% })} | debt: $debt${debt_ids:+ [$debt_ids]}${debt_flag_disp:+ | red flag: $debt_flag_disp}"
draft_summary=""
if [ "$drafts" -gt 0 ]; then draft_summary=" +$drafts draft [${draft_ids% }]"; fi
echo "Plans: $plans${plans_ids:+ [${plans_ids% }]}$draft_summary | audits: $audits | bugs: $bugs${bugs_ids:+ [${bugs_ids% }]} | ADR: $adr${adr_ids:+ [${adr_ids% }]}"
if [ "$todo" -gt 6 ]; then
	echo "Warning: more than 6 open items — §5.14a (the list became storage)"
fi
if [ "$debt_flag" = "ДА" ]; then
	echo "DEBT RED FLAG: do not take new features until the owner decides (§5.7.5)."
fi
if [ -n "$backlog_line" ]; then echo "Backlog: ${backlog_line#Бэклог: }"; fi
lessons_line=""
for tool in "${AI_RND:-../ai-rnd}/tools/lessons_check.py" "$ROOT/tools/lessons_check.py" \
            "$HOME/work/ai-rnd/tools/lessons_check.py"; do
	if [ -f "$tool" ] && command -v python3 >/dev/null 2>&1; then
		line=$(python3 "$tool" --brief --root "$ROOT" 2>/dev/null || true)
		if [ -n "$line" ]; then lessons_line=$line; break; fi
	fi
done
if [ -n "$lessons_line" ]; then
	echo "Lessons: ${lessons_line#Уроки: }"
fi
echo "Order: class I (no decisions) -> II (§5.14b): TODO, bugs, debt, audit, plans, leftovers."
# EOF: "brief.sh"
