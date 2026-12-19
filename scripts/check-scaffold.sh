#!/usr/bin/env bash
# File: "check-scaffold.sh"
#
# Проверка каркаса проекта We Extend: обязательные файлы, ссылки в Markdown,
# отпечаток IDEA.pdf, отсутствие незаполненных шаблонных маркеров.
# Сообщения — English; комментарии — Russian.
# Код возврата: 0 — PASS/SKIP, 1 — находки, 2 — ошибка использования.

set -uo pipefail

ROOT=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
AI_RND=${AI_RND:-$HOME/work/ai-rnd}
fail=0

note() { echo "scaffold-check: $*"; }
err()  { echo "scaffold-check: FAIL: $*" >&2; fail=1; }

required=(
  AGENTS.md
  CODING-STANDARD.md
  IDEA.md
  IDEA.pdf
  LICENSE
  Makefile
  README.md
  README.en.md
  VERSION.txt
  doc/SPEC/README.md
  doc/ai/README.md
  doc/ai/STATE.md
  doc/ai/quality/DECISIONS.md
  pkg/EXTERNAL.md
)

for rel in "${required[@]}"; do
  [ -s "$ROOT/$rel" ] || err "missing or empty: $rel"
done

# IDEA.pdf должен нести отпечаток SHA-256 исходного IDEA.md.
if [ -s "$ROOT/IDEA.md" ] && [ -s "$ROOT/IDEA.pdf" ]; then
  digest=$(sha256sum "$ROOT/IDEA.md" | awk '{print $1}')
  if command -v pdftotext >/dev/null 2>&1; then
    if ! pdftotext "$ROOT/IDEA.pdf" - 2>/dev/null | grep -F "IDEA-SHA256:$digest" >/dev/null; then
      err "IDEA.pdf is stale: IDEA-SHA256 does not match IDEA.md"
    fi
  else
    note "SKIP IDEA.pdf fingerprint check (pdftotext not found)"
  fi
fi

# Незаполненные шаблонные маркеры в корневых документах/STATE.
for rel in AGENTS.md CODING-STANDARD.md README.md README.en.md \
           doc/ai/STATE.md doc/ai/quality/DECISIONS.md; do
  [ -f "$ROOT/$rel" ] || continue
  if grep -nE '<ПРОЕКТ>|<проект>|ГГГГ-ММ-ДД|<\.\.\.>' "$ROOT/$rel" >/dev/null 2>&1; then
    err "unresolved template placeholder in $rel"
  fi
done

# Относительные Markdown-ссылки — внешним инструментом ai-rnd, если есть.
if [ -f "$AI_RND/tools/check-links.py" ]; then
  python3 "$AI_RND/tools/check-links.py" "$ROOT" || fail=1
else
  note "SKIP markdown links (no $AI_RND/tools/check-links.py)"
fi

# Версия в VERSION.txt — SemVer-подобная.
if [ -s "$ROOT/VERSION.txt" ] && \
   ! grep -qE '^[0-9]+\.[0-9]+\.[0-9]+$' "$ROOT/VERSION.txt"; then
  err "VERSION.txt must be X.Y.Z"
fi

if [ "$fail" -eq 0 ]; then
  note "ok"
fi
exit "$fail"
