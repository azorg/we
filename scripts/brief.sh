#!/usr/bin/env bash
# brief.sh — сводка состояния проекта для первой реплики агента.
#
# Регламент §5.1: в начале сессии агент читает AGENTS.md и даёт краткую
# справку по открытым работам, а не начинает с правок. Состав справки:
# TODO, техдолг, планы, незакрытые аудиты, нереализованные ADR; порядок
# выбора — §5.14b.
#
#   scripts/brief.sh [путь]        # по умолчанию текущий каталог
#
# Выход: текст (≤ 12 строк). Код 0 всегда: справка — не гейт.

set -uo pipefail
ROOT=${1:-.}
cd "$ROOT" 2>/dev/null || { echo "brief: нет каталога $ROOT"; exit 0; }

todo=0; todo_top=""
if [ -f TODO.md ]; then
	# пункты: строкой «[ ] …» или строкой таблицы «| [ ] ID …»
	todo=$(grep -cE '^(\|[[:space:]]*)?\[ \]' TODO.md 2>/dev/null || true)
	todo_top=$(grep -E '^(\|[[:space:]]*)?\[ \]' TODO.md 2>/dev/null \
		| grep -oE '\[[[:space:]]*\][^A-Za-zА-Яа-я]*[A-Za-zА-Яа-я]+-[0-9]+' \
		| grep -oE '[A-Za-zА-Яа-я]+-[0-9]+' | head -3 | tr '\n' ' ')
fi
todo=${todo:-0}

debt=0; debt_ids=""; debt_brief=""; debt_flag=""
for tool in "$ROOT/tools/debt_check.py" "${AI_RND:-$HOME/work/ai-rnd}/tools/debt_check.py" \
            "$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." 2>/dev/null && pwd)/tools/debt_check.py"; do
	if [ -f "$tool" ] && command -v python3 >/dev/null 2>&1; then
		line=$(python3 "$tool" --brief --root "$ROOT" 2>/dev/null || true)
		if [ -n "$line" ]; then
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
		# запись реестра — абзац с ID (до пустой строки): статус в конце
		line=$(awk -v id="$id" '
			index($0, id ".") == 1 { p = 1 }
			p { print; if ($0 ~ /^[[:space:]]*$/) exit }
			' "$f" 2>/dev/null || true)
		# нет записи (упоминание/перенос) — не открытый долг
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
	# статус — в шапке; отдельно «в работе» и «черновик»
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
echo "[BRIEF] TODO: $todo${todo_top:+ (${todo_top% })} | долг: $debt${debt_ids:+ [$debt_ids]}${debt_flag:+ | красный флаг: $debt_flag}"
echo "Планы: $plans${plans_ids:+ [${plans_ids% }]}${drafts:+ +${drafts} черновик} | аудиты: $audits | ADR: $adr${adr_ids:+ [${adr_ids% }]}"
if [ "$todo" -gt 6 ]; then
	echo "Внимание: открытых пунктов больше 6 — §5.14a (список стал хранилищем)"
fi
if [ "$debt_flag" = "ДА" ]; then
	echo "КРАСНЫЙ ФЛАГ ДОЛГА: новые функции не брать до решения владельца (§5.7.5)."
fi
echo "Порядок: класс I (без решений) → II (§5.14b): TODO, долг, аудит, планы, остатки."
# EOF: "brief.sh"
