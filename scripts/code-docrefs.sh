#!/usr/bin/env bash
# File: "code-docrefs.sh"
#
# Гейт «чистого кода при передаче» (REGULATION §6.12,
# templates/CODING-STANDARD.md §10.7): в коде продукта (комментарии,
# doc-комментарии, строки) не должно быть ссылок на исторические
# документы ИИ-разработки (doc/ai: планы, дефекты, аудиты, журналы,
# решения). Основание: исходный код может быть передан в испытательную
# лабораторию или на аудит вместе с SPEC; исторические документы
# ИИ-разработки не передаются, а ссылка в коде обязывает раскрывать
# документы. Ссылки на SPEC и нормативные документы проекта допустимы.
#
# Область — отслеживаемые исходные файлы (расширения SOURCE_EXTS).
# Инфраструктура сборки (Makefile, CI) вне области; исключения путей —
# файл code-docrefs.conf (строки-префиксы путей, комментарии — #),
# с причиной в проекте.
#
# Запуск: scripts/code-docrefs.sh [--root DIR] [--self-test]
# Код возврата: 0 — ок/SKIP, 1 — находка, 2 — ошибка использования.
# Messages are English, comments are Russian.

set -u

SOURCE_EXTS="go py js mjs cjs ts jsx tsx c h cc cpp cxx hpp java kt kts rs sh bash zsh sql proto rb php cs swift scala groovy gradle m mm ex exs erl hs lua pl pm tcl ps1 psm1 bat cmd f90 f f03 cbl asm s S"

usage() { sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'; }

ext_re() {
    local ext pat=""
    for ext in $SOURCE_EXTS; do pat="${pat:+$pat|}\.$ext$"; done
    printf '%s' "$pat"
}

# scan <root>: печатает file:line:текст для всех находок.
# Сам скрипт исключается (гейт не судит себя; инфраструктура).
scan() {
    local root=$1 f ln body self_abs
    self_abs=$(readlink -f "${0}" 2>/dev/null || printf '%s' "$0")
    git -C "$root" ls-files -z 2>/dev/null |
    grep -zE "$(ext_re)" |
    while IFS= read -r -d '' f; do
        case "$f" in
            Makefile|*.mk|.github/*|.gitlab-ci*|*/.gitlab-ci*) continue ;;
        esac
        if [ "$(readlink -f "$root/$f" 2>/dev/null || printf '%s' "$root/$f")" = "$self_abs" ]; then
            continue
        fi
        if [ -f "$root/code-docrefs.conf" ]; then
            local skip=0 line
            while IFS= read -r line || [ -n "$line" ]; do
                line=${line%%#*}
                line=${line#"${line%%[![:space:]]*}"}
                line=${line%"${line##*[![:space:]]}"}
                [ -n "$line" ] || continue
                case "$f" in "$line"*) skip=1; break ;; esac
            done < "$root/code-docrefs.conf"
            [ "$skip" = 1 ] && continue
        fi
        while IFS=: read -r ln body; do
            [ -n "$ln" ] || continue
            printf '%s:%s:%s\n' "$f" "$ln" "$body"
        done < <(grep -n 'doc/ai' "$root/$f" 2>/dev/null)
    done
}

if [ "${1:-}" = "--self-test" ]; then
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    git -C "$tmp" init -q .
    printf 'package main\n\n// see doc/ai/plans/0001.plan-x.md\nfunc main() {}\n' > "$tmp/main.go"
    git -C "$tmp" add -A >/dev/null 2>&1
    out=$(bash "$0" --root "$tmp" 2>&1); rc=$?
    if [ "$rc" != 1 ] || ! printf '%s' "$out" | grep -q 'main.go:3:'; then
        echo "self-test: FAIL (positive case: expect 1 finding)"; exit 1
    fi
    printf 'package main\n\n// clean product code\nfunc main() {}\n' > "$tmp/main.go"
    git -C "$tmp" add -A >/dev/null 2>&1
    bash "$0" --root "$tmp" >/dev/null 2>&1
    if [ $? != 0 ]; then
        echo "self-test: FAIL (negative case: expect ok)"; exit 1
    fi
    echo "self-test: ok"
    exit 0
fi

case "${1:-}" in
    --root) root=${2:?}; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    "") root=. ;;
    *) usage; exit 2 ;;
esac

if ! git -C "$root" rev-parse --git-dir >/dev/null 2>&1; then
    echo "code-docrefs: SKIP (not a git repository)"
    exit 0
fi

found=$(scan "$root")
if [ -n "$found" ]; then
    echo "code-docrefs: FAIL: references to doc/ai in product code:" >&2
    printf '%s\n' "$found" >&2
    echo "  fix: remove the reference or move it to SPEC/README;" >&2
    echo "  infra exceptions: code-docrefs.conf (path prefix + reason)" >&2
    exit 1
fi
echo "code-docrefs: ok"
exit 0