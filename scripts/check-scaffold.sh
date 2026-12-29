#!/usr/bin/env bash
# File: "check-scaffold.sh"
#
# Project scaffold check for We Extend: required files, Markdown links,
# IDEA.pdf fingerprint, unresolved template placeholders, version match.
# All messages and comments are English.
# Exit codes: 0 — PASS/SKIP, 1 — findings, 2 — usage error.

set -uo pipefail

ROOT=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
AI_RND=${AI_RND:-$(cd "$ROOT/.." && pwd)/ai-rnd}
fail=0

note() { echo "scaffold-check: $*"; }
err()  { echo "scaffold-check: FAIL: $*" >&2; fail=1; }

required=(
  AGENTS.md
  doc/CODING-STANDARD.md
  doc/GLOSSARY.md
  FEATURES.md
  FEATURES.pdf
  IDEA.md
  IDEA.pdf
  LICENSE
  Makefile
  README.md
  README.en.md
  FAQ.md
  ROADMAP.md
  VERSION.txt
  doc/SECURITY.md
  doc/SPEC/README.md
  doc/ai/README.md
  doc/ai/STATE.md
  doc/ai/quality/DECISIONS.md
  pkg/EXTERNAL.md
  tools/build_idea_pdf.py
  tools/hyphen/hyph_ru_RU.dic
)

for rel in "${required[@]}"; do
  [ -s "$ROOT/$rel" ] || err "missing or empty: $rel"
done

# Version: IDEA.md, doc/SPEC/README.md and doc/SPEC/SPEC*.md (if present)
# must match VERSION.txt (product version we, not ai-rnd).
# The field names below are Russian because the documents are Russian (D-11).
if [ -s "$ROOT/VERSION.txt" ]; then
  project_ver=$(tr -d '[:space:]' < "$ROOT/VERSION.txt")
  check_version_file() {
    local rel=$1
    [ -f "$ROOT/$rel" ] || return 0
    local got
    got=$(grep -m1 -E '^\|[[:space:]]*Версия( продукта)?[[:space:]]*\|' "$ROOT/$rel" \
      | awk -F'|' '{gsub(/^[[:space:]]+|[[:space:]]+$/, "", $3); print $3}' \
      | grep -oE '^[0-9]+\.[0-9]+\.[0-9]+' || true)
    if [ "$got" != "$project_ver" ]; then
      err "$rel version '${got:-missing}' != VERSION.txt '$project_ver'"
    fi
  }
  check_version_file "IDEA.md"
  check_version_file "FEATURES.md"
  check_version_file "doc/SECURITY.md"
  check_version_file "doc/SPEC/README.md"
  for spec in "$ROOT"/doc/SPEC/SPEC*.md; do
    [ -f "$spec" ] || continue
    check_version_file "doc/SPEC/$(basename "$spec")"
  done
fi

# IDEA.pdf must carry the SHA-256 fingerprint of IDEA.md.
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

# FEATURES.pdf must carry the SHA-256 fingerprint of FEATURES.md.
if [ -s "$ROOT/FEATURES.md" ] && [ -s "$ROOT/FEATURES.pdf" ]; then
  digest=$(sha256sum "$ROOT/FEATURES.md" | awk '{print $1}')
  if command -v pdftotext >/dev/null 2>&1; then
    if ! pdftotext "$ROOT/FEATURES.pdf" - 2>/dev/null | grep -F "FEATURES-SHA256:$digest" >/dev/null; then
      err "FEATURES.pdf is stale: FEATURES-SHA256 does not match FEATURES.md"
    fi
  else
    note "SKIP FEATURES.pdf fingerprint check (pdftotext not found)"
  fi
  if command -v pdfinfo >/dev/null 2>&1; then
    if ! urls=$(pdfinfo -url "$ROOT/FEATURES.pdf"); then
      err "cannot inspect FEATURES.pdf links"
    elif grep -Eiq '[[:space:]]file:' <<<"$urls"; then
      err "FEATURES.pdf contains build-local file links"
    fi
  else
    note "SKIP FEATURES.pdf link check (pdfinfo not found)"
  fi
fi

# PDF layout: every word must stay inside the page content box
# (A4 page, right margin 17mm as set by tools/build_idea_pdf.py).
pdf_layout_check() {
  local pdf=$1
  if ! command -v pdftotext >/dev/null 2>&1; then
    note "SKIP $pdf layout check (pdftotext not found)"
    return 0
  fi
  local overflow
  overflow=$(pdftotext -bbox "$pdf" - 2>/dev/null | awk -F'"' '
    /<page width=/ { pagew = $2 + 0; next }
    /<word / {
      limit = pagew - 17 * 72 / 25.4 + 0.6
      over = $6 - limit
      if (over > worst) worst = over
    }
    END { if (worst > 0.6) printf "%.1f", worst }
  ')
  if [ -n "$overflow" ]; then
    err "$pdf has text past the right page margin (${overflow}pt overflow)"
  else
    note "$pdf layout check: ok"
  fi
  # Russian auto hyphenation must be active: Cyrillic word fragments split
  # with a hyphen appear in the bbox text (the build registers the bundled
  # dictionary tools/hyphen/hyph_ru_RU.dic with Pyphen).
  local cyr
  cyr=$(pdftotext -bbox "$pdf" - 2>/dev/null |
    LC_ALL=C.UTF-8 grep -cP '>[^<]*\p{Cyrillic}[^<]*-</word>' || true)
  if [ "${cyr:-0}" -lt 30 ]; then
    err "$pdf Russian hyphenation is not active (${cyr:-0} Cyrillic hyphenated fragments; tools/hyphen/hyph_ru_RU.dic)"
  else
    note "$pdf hyphenation: ${cyr} Cyrillic hyphenated fragments"
  fi
}
pdf_layout_check "$ROOT/FEATURES.pdf"
pdf_layout_check "$ROOT/IDEA.pdf"

# Unresolved template placeholders in root documents/STATE.
for rel in AGENTS.md doc/CODING-STANDARD.md README.md README.en.md \
           doc/ai/STATE.md doc/ai/quality/DECISIONS.md; do
  [ -f "$ROOT/$rel" ] || continue
  if grep -nE '<ПРОЕКТ>|<проект>|ГГГГ-ММ-ДД|<\.\.\.>' "$ROOT/$rel" >/dev/null 2>&1; then
    err "unresolved template placeholder in $rel"
  fi
done

# Relative Markdown links via the ai-rnd tool if present.
if [ -f "$AI_RND/tools/check-links.py" ]; then
  python3 "$AI_RND/tools/check-links.py" "$ROOT" || fail=1
else
  note "SKIP markdown links (no $AI_RND/tools/check-links.py)"
fi

# The project TUI testing skill must cover current normative TUI
# requirements and the current TUI check registry range (drift gate).
skill_rel=".agents/skills/we-tui-testing/SKILL.md"
if [ -s "$ROOT/$skill_rel" ] && [ -s "$ROOT/doc/SPEC/SPEC.md" ]; then
  req_min=$(grep -hoE 'REQ-TUI-[0-9]{3}' "$ROOT"/doc/SPEC/SPEC*.md 2>/dev/null \
    | sed -E 's/^REQ-TUI-([0-9]{3})$/\1/' | sort -n | head -1 || true)
  req_max=$(grep -hoE 'REQ-TUI-[0-9]{3}' "$ROOT"/doc/SPEC/SPEC*.md 2>/dev/null \
    | sed -E 's/^REQ-TUI-([0-9]{3})$/\1/' | sort -n | tail -1 || true)
  if [ -n "$req_min" ] && [ -n "$req_max" ]; then
    covered=0
    while IFS= read -r range; do
      [ -n "$range" ] || continue
      lo=$(printf '%s\n' "$range" | sed -E 's/^REQ-TUI-([0-9]{3})\.\..*$/\1/')
      hi=$(printf '%s\n' "$range" | sed -E 's/^.*\.\.([0-9]{3})$/\1/')
      if [ "$lo" = "$req_min" ] && [ "$hi" = "$req_max" ]; then
        covered=1
      fi
    done < <(grep -oE 'REQ-TUI-[0-9]{3}\.\.[0-9]{3}' "$ROOT/$skill_rel" 2>/dev/null || true)
    [ "$covered" -eq 1 ] || err "$skill_rel REQ-TUI range must cover $req_min..$req_max"
  fi
fi

if [ -s "$ROOT/$skill_rel" ] && [ -s "$ROOT/doc/ai/qa/TUI-CHECKS.tsv" ]; then
  ui_min=$(awk -F'\t' 'NR>1 && $1 ~ /^UI-[0-9][0-9][0-9]$/ {print substr($1,4)}' \
    "$ROOT/doc/ai/qa/TUI-CHECKS.tsv" | sort -n | head -1 || true)
  ui_max=$(awk -F'\t' 'NR>1 && $1 ~ /^UI-[0-9][0-9][0-9]$/ {print substr($1,4)}' \
    "$ROOT/doc/ai/qa/TUI-CHECKS.tsv" | sort -n | tail -1 || true)
  if [ -n "$ui_min" ] && [ -n "$ui_max" ]; then
    covered=0
    while IFS= read -r range; do
      [ -n "$range" ] || continue
      lo=$(printf '%s\n' "$range" | sed -E 's/^UI-([0-9]{3})\.\..*$/\1/')
      hi=$(printf '%s\n' "$range" | sed -E 's/^.*\.\.(UI-)?([0-9]{3})$/\2/')
      if [ "$lo" = "$ui_min" ] && [ "$hi" = "$ui_max" ]; then
        covered=1
      fi
    done < <(grep -oE '(^|[^A-Z-])UI-[0-9]{3}\.\.(UI-)?[0-9]{3}' "$ROOT/$skill_rel" 2>/dev/null \
      | sed -E 's/^[^U]+//' || true)
    [ "$covered" -eq 1 ] || err "$skill_rel UI range must cover UI-$ui_min..UI-$ui_max"
  fi
fi

# VERSION.txt must be X.Y.Z.
if [ -s "$ROOT/VERSION.txt" ] && \
   ! grep -qE '^[0-9]+\.[0-9]+\.[0-9]+$' "$ROOT/VERSION.txt"; then
  err "VERSION.txt must be X.Y.Z"
fi

if [ "$fail" -eq 0 ]; then
  note "ok"
fi
exit "$fail"
