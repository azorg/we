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
for f in doc/ai/debt/TECH-DEBT.md doc/ai/debt/TECH-DEBT.txt doc/ai/debt/*.md; do
	[ -f "$f" ] || continue
	ids=$(grep -oE 'TD-[0-9]+' "$f" 2>/dev/null | sort -u | tr '\n' ' ')
	for id in $ids; do
		# registry entry is a paragraph starting with the ID (up to a blank
		# line); status at the end
		line=$(awk -v id="$id" '
			index($0, id ".") == 1 { p = 1 }
			p { print; if ($0 ~ /^[[:space:]]*$/) exit }
			' "$f" 2>/dev/null || true)
		# no entry (mention/transfer) — not open debt
		[ -z "$line" ] && continue
		if printf '%s' "$line" | grep -qiE \
			'закрыт|принят|передан|отмен|решён|решен'; then
			:
		else
			debt=$((debt + 1)); debt_ids="$debt_ids$id "
		fi
	done
	break
done
fi

plans=0; plans_ids=""; drafts=0
for f in doc/ai/plans/*.md; do
	[ -f "$f" ] || continue
	case "$(basename "$f")" in README*|PLANS-STATUS*|INDEX*) continue ;; esac
	# status is in the header; "in progress" and "draft" counted separately
	frag=$(head -10 "$f" 2>/dev/null | grep -m1 -i 'статус' \
		| sed 's/.*[Сс]татус//' | sed 's/^[[:space:]:|]*//' | cut -d'|' -f1 | cut -d';' -f1 | cut -d',' -f1)
	[ -z "${frag// /}" ] && continue
	if printf '%s' "$frag" | grep -qiE 'исполнен|выполнен|закрыт|заверш|отмен|принят|действует'; then
		continue
	fi
	if printf '%s' "$frag" | grep -qiE 'в работе|ожида|идёт|идет'; then
		plans=$((plans + 1))
		plans_ids="$plans_ids$(basename "$f" | grep -oE '^[0-9]+' || true) "
	elif printf '%s' "$frag" | grep -qiE 'черновик|предложен|согласован'; then
		drafts=$((drafts + 1))
	fi
done

audits=0
for f in doc/ai/audit/*.md doc/ai/audit/*.txt; do
	[ -f "$f" ] || continue
	case "$(basename "$f")" in README*) continue ;; esac
	if grep -qiE 'Статус[:|][^|]*\b(ОТКРЫТ|В РАБОТЕ|НЕ ЗАКРЫТ)' "$f" 2>/dev/null; then
		audits=$((audits + 1))
	fi
done

bugs=0; bugs_ids=""
for f in doc/ai/bugs/*.md doc/ai/bugs/*.txt; do
	[ -f "$f" ] || continue
	case "$(basename "$f")" in README*) continue ;; esac
	# Status is in the report header: a table row "| Статус | ... |" or a
	# prose line "ИСПРАВЛЕНО, P2, ..."; closed markers are Russian (D-11).
	# A header without a closed marker counts as an unclosed bug.
	hdr=$(head -20 "$f" 2>/dev/null || true)
	st=$(printf '%s\n' "$hdr" | grep -m1 -E 'Статус[[:space:]]*[:|]' || true)
	# Patterns spell out case variants because LC_ALL=C does not fold
	# Cyrillic in grep -i.
	closed_re='ИСПРАВЛЕН|исправлен|Исправлен|ЗАКРЫТ|закрыт|Закрыт|РЕШЕН|решен|Решен|РЕШЁН|решён|ОТМЕН|отмен|Отмен'
	open_re='ОТКРЫТ|открыт|Открыт|В РАБОТЕ|в работе|В работе|АКТИВ|актив|Актив|NEW|ВОСПРОИЗВ|воспроизвед|Воспроизвед|НЕ ЗАКРЫТ|не закрыт|Не закрыт'
	neg_re='(НЕ|не|Не)[[:space:]]+'
	if [ -n "$st" ]; then
		if printf '%s' "$st" | grep -qE "$open_re"; then
			bugs=$((bugs + 1)); bugs_ids="$bugs_ids$(basename "$f" | grep -oE '^[0-9]+' || true) "
			continue
		fi
		printf '%s' "$st" | grep -qE "$closed_re" && continue
	else
		if printf '%s' "$hdr" | grep -qE "$neg_re($closed_re)"; then
			bugs=$((bugs + 1)); bugs_ids="$bugs_ids$(basename "$f" | grep -oE '^[0-9]+' || true) "
			continue
		fi
		printf '%s' "$hdr" | grep -qE "$closed_re" && continue
	fi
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
[ -n "$debt_ids" ] && debt_ids=$(printf '%s' "$debt_ids" | xargs || true)
# The external debt tool prints Russian YES/NO labels; display English.
debt_flag_disp=""
case "$debt_flag" in
	ДА) debt_flag_disp="YES" ;;
	НЕТ) debt_flag_disp="NO" ;;
	"") ;;
	*) debt_flag_disp="$debt_flag" ;;
esac
echo "[BRIEF] TODO: $todo${todo_top:+ (${todo_top% })} | debt: $debt${debt_ids:+ [$debt_ids]}${debt_flag_disp:+ | red flag: $debt_flag_disp}"
echo "Plans: $plans${plans_ids:+ [${plans_ids% }]}${drafts:+ +${drafts} draft} | audits: $audits | bugs: $bugs${bugs_ids:+ [${bugs_ids% }]} | ADR: $adr${adr_ids:+ [${adr_ids% }]}"
if [ "$todo" -gt 6 ]; then
	echo "Warning: more than 6 open items — §5.14a (the list became storage)"
fi
if [ "$debt_flag" = "ДА" ]; then
	echo "DEBT RED FLAG: do not take new features until the owner decides (§5.7.5)."
fi
echo "Order: class I (no decisions) -> II (§5.14b): TODO, bugs, debt, audit, plans, leftovers."
# EOF: "brief.sh"
