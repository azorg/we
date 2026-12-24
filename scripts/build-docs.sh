#!/usr/bin/env bash
# File: "build-docs.sh"
#
# Build release documents from Markdown: TXT, ODT, PDF.
# Substitute version/product/date, build manifest and checksums.
#
# Environment: Linux (primary); Windows — via WSL/Git Bash or native
# equivalents (check GNU date, soffice, paths).
# Requires pandoc (TXT/ODT), libreoffice/soffice (PDF from ODT),
# weasyprint or xelatex (PDF fallback). Missing tools — SKIP/FAIL by mode.
#
# Usage:
#   scripts/build-docs.sh [--config FILE] [--formats txt,odt,pdf]
#                         [--book] [--check] [--strict] [--verbose]
#                         [--out DIR] [--version X.Y.Z]
#
# Exit codes:
#   0 — success (SKIP may be reported)
#   1 — configuration/input error
#   2 — failed to build a requested format (strict) or build crashed
#   3 — unresolved placeholders remain
#
# Markdown placeholders: {{VERSION}} {{PRODUCT}} {{DATE}} {{YEAR}} {{BUILD}}
# Sources are never modified: processing happens in a temporary directory.

set -uo pipefail

PROG=${0##*/}
CONFIG="doc/release/release.conf"
FORMATS=""
BOOK=0
CHECK=0
STRICT=0
VERBOSE=0
OUT_OVERRIDE=""
VERSION_OVERRIDE=""

log()  { printf '%s: %s\n' "$PROG" "$*" >&2; }
warn() { printf '%s: WARN: %s\n' "$PROG" "$*" >&2; }
die()  { printf '%s: ERROR: %s\n' "$PROG" "$*" >&2; exit "${2:-1}"; }
vlog() { [ "$VERBOSE" -eq 1 ] && log "$*" || true; }

usage() {
    sed -n '2,30p' "$0" | sed 's/^# \{0,1\}//'
    exit 0
}

while [ $# -gt 0 ]; do
    case "$1" in
        --config)  CONFIG=${2:-}; shift 2 ;;
        --formats) FORMATS=${2:-}; shift 2 ;;
        --book)    BOOK=1; shift ;;
        --check)   CHECK=1; shift ;;
        --strict)  STRICT=1; shift ;;
        --verbose) VERBOSE=1; shift ;;
        --out)     OUT_OVERRIDE=${2:-}; shift 2 ;;
        --version) VERSION_OVERRIDE=${2:-}; shift 2 ;;
        -h|--help) usage ;;
        *) die "unknown argument: $1" 1 ;;
    esac
done

command -v python3 >/dev/null || die "python3 is required" 1
command -v git >/dev/null || die "git is required" 1

# --- configuration ----------------------------------------------------------
[ -f "$CONFIG" ] || die "config not found: $CONFIG (see templates/scripts/release.conf)" 1
# shellcheck disable=SC1090
. "$CONFIG"

PRODUCT=${PRODUCT:-Project}
VERSION_FILE=${VERSION_FILE:-VERSION.txt}
SOURCE_DIR=${SOURCE_DIR:-doc/release}
MANIFEST=${MANIFEST:-$SOURCE_DIR/release-docs.tsv}
OUT_DIR=${OUT_OVERRIDE:-${OUT_DIR:-dist/docs}}
DEFAULT_FORMATS=${FORMATS:-${FORMATS_DEFAULT:-txt,odt,pdf}}
TITLE=${TITLE:-$PRODUCT — документация}
LANG_LC=${LANG_LC:-C.UTF-8}
COLUMNS_TXT=${COLUMNS_TXT:-78}
MD_LIST_CHECK=${MD_LIST_CHECK:-${AI_RND:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)/ai-rnd}/tools/check-md-lists.py}

if [ -n "$VERSION_OVERRIDE" ]; then
    VERSION=$VERSION_OVERRIDE
elif [ -s "$VERSION_FILE" ]; then
    VERSION=$(head -n1 "$VERSION_FILE" | tr -d '[:space:]')
else
    die "version file is missing or empty: $VERSION_FILE" 1
fi
[ -n "$VERSION" ] || die "empty version" 1

BUILD=$(git rev-parse --short HEAD 2>/dev/null || echo "no-git")
if [ -n "$(git status --porcelain --untracked-files=no 2>/dev/null)" ]; then
    BUILD="$BUILD-dirty"
fi
if [ -n "${SOURCE_DATE_EPOCH:-}" ]; then
    DATE=$(date -u -d "@$SOURCE_DATE_EPOCH" +%Y-%m-%d)
else
    DATE=$(date -u +%Y-%m-%d)
    SOURCE_DATE_EPOCH=$(date -u +%s)
fi
YEAR=${DATE:0:4}
export SOURCE_DATE_EPOCH TZ=UTC LC_ALL=$LANG_LC LANG=$LANG_LC

IFS=',' read -r -a REQ_FORMATS <<< "$DEFAULT_FORMATS"
[ ${#REQ_FORMATS[@]} -gt 0 ] || die "no formats requested" 1

# --- input validation -------------------------------------------------------
[ -d "$SOURCE_DIR" ] || die "source dir not found: $SOURCE_DIR" 1
[ -f "$MANIFEST" ] || die "manifest not found: $MANIFEST" 1

mapfile -t LINES < <(grep -vE '^[[:space:]]*(#|$)' "$MANIFEST" || true)
[ ${#LINES[@]} -gt 0 ] || die "manifest is empty: $MANIFEST" 1

declare -a SRC=() BASE=() TITLE_ITEM=() FMT_ITEM=()
declare -A SEEN=()
for line in "${LINES[@]}"; do
    IFS=$'\t' read -r src base title fmts <<< "$line"
    [ -n "$src" ] && [ -n "$base" ] || die "bad manifest line: $line" 1
    [ -f "$SOURCE_DIR/$src" ] || die "source not found: $SOURCE_DIR/$src" 1
    if [ -n "${SEEN[$base]:-}" ]; then
        die "duplicate output basename in manifest: $base" 1
    fi
    SEEN[$base]=1
    SRC+=("$src"); BASE+=("$base"); TITLE_ITEM+=("${title:-$base}")
    FMT_ITEM+=("${fmts:-$DEFAULT_FORMATS}")
done

# --- tools ------------------------------------------------------------------
have() { command -v "$1" >/dev/null 2>&1; }
PANDOC=0; SOFFICE=0; WEASY=0; XELATEX=0
have pandoc && PANDOC=1
have soffice && SOFFICE=1
have libreoffice && SOFFICE=1
have weasyprint && WEASY=1
have xelatex && XELATEX=1

tool_ver() {
    case "$1" in
        pandoc)    pandoc --version 2>/dev/null | head -n1 ;;
        soffice)   soffice --version 2>/dev/null | head -n1 ;;
        libreoffice) libreoffice --version 2>/dev/null | head -n1 ;;
        weasyprint) weasyprint --version 2>/dev/null | head -n1 ;;
        xelatex)   xelatex --version 2>/dev/null | head -n1 ;;
        python3)   python3 --version 2>/dev/null ;;
        git)       git --version 2>/dev/null ;;
        *)         echo "unknown" ;;
    esac
}

need_fmt() {
    # $1 format; returns 0 if available
    case "$1" in
        txt)  [ "$PANDOC" -eq 1 ] || return 0 ;; # python fallback
        odt)  [ "$PANDOC" -eq 1 ] || return 1 ;;
        pdf)  { [ "$PANDOC" -eq 1 ] && [ "$SOFFICE" -eq 1 ]; } \
              || { [ "$PANDOC" -eq 1 ] && [ "$WEASY" -eq 1 ]; } \
              || { [ "$PANDOC" -eq 1 ] && [ "$XELATEX" -eq 1 ]; } || return 1 ;;
        *) return 1 ;;
    esac
}

missing=0
for f in "${REQ_FORMATS[@]}"; do
    if ! need_fmt "$f"; then
        missing=1
        if [ "$STRICT" -eq 1 ]; then
            die "format '$f' requested but tools are missing (pandoc/soffice/weasyprint/xelatex)" 2
        else
            warn "format '$f' requested but tools are missing — will SKIP"
        fi
    fi
done
[ "$CHECK" -eq 1 ] && [ "$missing" -eq 1 ] && exit 2

# --- check mode -------------------------------------------------------------
if [ "$CHECK" -eq 1 ]; then
    log "check OK: $PRODUCT $VERSION, ${#SRC[@]} document(s), formats: ${REQ_FORMATS[*]}"
    for i in "${!SRC[@]}"; do
        printf '  %-28s %-24s %s\n' "${SRC[$i]}" "${BASE[$i]}" "${FMT_ITEM[$i]}" >&2
    done
    log "tools: pandoc=$PANDOC soffice=$SOFFICE weasyprint=$WEASY xelatex=$XELATEX"
    exit 0
fi

# --- workspace --------------------------------------------------------------
WORK=$(mktemp -d "${TMPDIR:-/tmp}/build-docs.XXXXXX") || die "mktemp failed" 2
cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT INT TERM

OUT="$OUT_DIR/$VERSION"
mkdir -p "$OUT" || die "cannot create $OUT" 2

subst() {
    # $1 input, $2 output
    local in=$1 out=$2
    python3 - "$in" "$out" "$VERSION" "$PRODUCT" "$DATE" "$YEAR" "$BUILD" <<'PY'
import sys
src, dst, version, product, date, year, build = sys.argv[1:8]
data = open(src, encoding='utf-8').read()
repl = {
    '{{VERSION}}': version,
    '{{PRODUCT}}': product,
    '{{DATE}}': date,
    '{{YEAR}}': year,
    '{{BUILD}}': build,
}
for k, v in repl.items():
    data = data.replace(k, v)
open(dst, 'w', encoding='utf-8').write(data)
PY
}

check_placeholders() {
    local f=$1
    if grep -qE '\{\{[A-Z_]+\}\}' "$f"; then
        warn "unresolved placeholders in $f: $(grep -oE '\{\{[A-Z_]+\}\}' "$f" | sort -u | tr '\n' ' ')"
        return 1
    fi
    return 0
}

md_to_txt_fallback() {
    # $1 in, $2 out, $3 title
    python3 - "$1" "$2" "$3" "$PRODUCT" "$VERSION" "$DATE" "$COLUMNS_TXT" <<'PY'
import re, sys, textwrap
src, dst, title, product, version, date, cols = sys.argv[1:8]
cols = int(cols)
text = open(src, encoding='utf-8').read()
text = re.sub(r'```[^\n]*\n', '', text)
text = text.replace('```', '')
text = re.sub(r'!\[([^\]]*)\]\([^)]*\)', r'\1', text)
text = re.sub(r'\[([^\]]+)\]\(([^)]+)\)', r'\1 (\2)', text)
text = re.sub(r'^\s{0,3}#{1,6}\s*(.*)$', lambda m: '\n' + m.group(1).upper() + '\n' + '=' * min(len(m.group(1)), 78), text, flags=re.M)
text = re.sub(r'\*\*([^*]+)\*\*', r'\1', text)
text = re.sub(r'(?<!\*)\*([^*]+)\*(?!\*)', r'\1', text)
text = re.sub(r'`([^`]+)`', r'\1', text)
text = re.sub(r'^\s*[-*+]\s+', '- ', text, flags=re.M)
lines = []
for line in text.splitlines():
    if line.startswith('|') and line.endswith('|'):
        cells = [c.strip() for c in line.strip('|').split('|')]
        if all(re.fullmatch(r':?-{3,}:?', c) for c in cells if c):
            continue
        line = '  '.join(cells)
    if line.strip() and not line.startswith(' '):
        lines.extend(textwrap.wrap(line, width=cols, break_long_words=False,
                                   break_on_hyphens=False) or [''])
    else:
        lines.append(line)
header = f"{product} — {title}\nВерсия: {version}    Дата: {date}\n" + "=" * cols + "\n"
open(dst, 'w', encoding='utf-8').write(header + '\n'.join(lines).strip() + '\n')
PY
}

run_pandoc_txt() { # $1 in $2 out $3 title
    if [ "$PANDOC" -eq 1 ]; then
        pandoc -f markdown -t plain --wrap=auto --columns="$COLUMNS_TXT" \
               --metadata title="$3" -o "$2.tmp" "$1" 2>>"$WORK/pandoc.log" || return 1
        { printf '%s — %s\nВерсия: %s    Дата: %s\n' "$PRODUCT" "$3" "$VERSION" "$DATE";
          printf '=%.0s' $(seq 1 "$COLUMNS_TXT"); printf '\n';
          cat "$2.tmp"; } > "$2"
        rm -f "$2.tmp"
    else
        md_to_txt_fallback "$1" "$2" "$3" || return 1
    fi
}

add_odt_table_borders() { # $1 odt
    python3 - "$1" <<'PY'
import os
import re
import sys
import zipfile

path = sys.argv[1]
tmp = path + ".borders.tmp"
border = "0.5pt solid #b9ceda"
style_re = re.compile(
    r'(<style:style\b[^>]*style:name="(?:TableHeaderRowCell|TableRowCell)"[^>]*>'
    r'\s*<style:table-cell-properties\b)([^>]*)(/>)',
    re.S,
)

def patch_attrs(m):
    attrs = m.group(2)
    if 'fo:border=' in attrs:
        attrs = re.sub(r'fo:border="[^"]*"', 'fo:border="' + border + '"', attrs)
    else:
        attrs += ' fo:border="' + border + '"'
    return m.group(1) + attrs + m.group(3)

with zipfile.ZipFile(path, "r") as zin, zipfile.ZipFile(tmp, "w") as zout:
    for item in zin.infolist():
        data = zin.read(item.filename)
        if item.filename == "content.xml":
            text = data.decode("utf-8")
            text, count = style_re.subn(patch_attrs, text)
            # Add a border attribute to pandoc cell styles that omit it.
            if count == 0:
                text = re.sub(
                    r'(style:family="table-cell"[^>]*>\s*<style:table-cell-properties\b)([^>]*)(/>)',
                    patch_attrs, text, flags=re.S)
            data = text.encode("utf-8")
        zout.writestr(item, data)
os.replace(tmp, path)
PY
}

run_odt() { # $1 in $2 out $3 title
    [ "$PANDOC" -eq 1 ] || return 1
    pandoc -f markdown -t odt --toc --toc-depth=2 \
           --metadata title="$3" --metadata author="$PRODUCT" \
           --metadata date="$DATE" -o "$2" "$1" 2>>"$WORK/pandoc.log" || return 1
    add_odt_table_borders "$2" || return 1
}

run_pdf() { # $1 md $2 odt $3 pdf $4 title
    # primary path: ODT -> PDF via LibreOffice (Cyrillic-safe)
    if [ "$SOFFICE" -eq 1 ] && [ -f "$2" ]; then
        local prof="$WORK/lo-profile"
        mkdir -p "$prof"
        soffice --headless --norestore \
            -env:UserInstallation="file://$prof" \
            --convert-to pdf --outdir "$(dirname "$3")" "$2" \
            >>"$WORK/soffice.log" 2>&1 || true
        [ -f "$3" ] && return 0
        # soffice may name the output file differently
        local alt
        alt=$(find "$(dirname "$3")" -maxdepth 1 -name '*.pdf' -newer "$2" | head -n1)
        if [ -n "$alt" ] && [ "$alt" != "$3" ]; then mv "$alt" "$3"; return 0; fi
    fi
    # fallback 1: HTML -> weasyprint
    if [ "$PANDOC" -eq 1 ] && [ "$WEASY" -eq 1 ]; then
        cat >"$WORK/doc.css" <<'CSS'
@page { size: A4; margin: 18mm 16mm; }
body { font-family: "DejaVu Sans", sans-serif; font-size: 10pt; line-height: 1.4; }
table { width: 100%; border-collapse: collapse; margin: 4mm 0 6mm; }
th, td { border: 0.5pt solid #b9ceda; padding: 1.6mm 2mm; vertical-align: top; }
th { background: #e8f1f6; text-align: left; }
code, pre { font-family: "DejaVu Sans Mono", monospace; font-size: 8.5pt; }
CSS
        pandoc -f markdown -t html5 --standalone --toc --css "$WORK/doc.css" \
               --metadata title="$4" -o "$WORK/doc.html" "$1" 2>>"$WORK/pandoc.log" || return 1
        weasyprint "$WORK/doc.html" "$3" >>"$WORK/weasy.log" 2>&1 || return 1
        [ -f "$3" ] && return 0
    fi
    # fallback 2: xelatex
    if [ "$PANDOC" -eq 1 ] && [ "$XELATEX" -eq 1 ]; then
        pandoc -f markdown -t pdf --pdf-engine=xelatex \
               -V geometry:a4paper -V mainfont="DejaVu Sans" \
               --toc --metadata title="$4" -o "$3" "$1" 2>>"$WORK/pandoc.log" || return 1
        [ -f "$3" ] && return 0
    fi
    return 1
}

# --- build ------------------------------------------------------------------
PRODUCED=(); SKIPPED=(); FAILED=()
build_one() { # $1 md $2 base $3 title $4 formats
    local md=$1 base=$2 title=$3 fmts=$4 f rc out
    IFS=',' read -r -a fl <<< "$fmts"
    for f in "${fl[@]}"; do
        f=${f// /}
        [ -n "$f" ] || continue
        if ! need_fmt "$f"; then SKIPPED+=("$base.$f (no tools)"); continue; fi
        out="$OUT/$base.$f"
        rc=0
        case "$f" in
            txt) run_pandoc_txt "$md" "$out" "$title" || rc=1 ;;
            odt) run_odt "$md" "$out" "$title" || rc=1 ;;
            pdf)
                local odt="$WORK/$base.odt"
                run_odt "$md" "$odt" "$title" || rc=1
                if [ "$rc" -eq 0 ]; then run_pdf "$md" "$odt" "$out" "$title" || rc=1; fi
                ;;
            *) warn "unknown format: $f"; rc=1 ;;
        esac
        if [ "$rc" -eq 0 ] && [ -s "$out" ]; then
            PRODUCED+=("$base.$f")
            vlog "built $out"
        else
            rm -f "$out"
            FAILED+=("$base.$f")
        fi
    done
}

log "build $PRODUCT $VERSION ($DATE, $BUILD) -> $OUT"
for i in "${!SRC[@]}"; do
    md="$WORK/${BASE[$i]}.md"
    subst "$SOURCE_DIR/${SRC[$i]}" "$md" || die "substitution failed" 2
    if ! check_placeholders "$md"; then
        [ "$STRICT" -eq 1 ] && exit 3
    fi
    if [ -f "$MD_LIST_CHECK" ]; then
        if ! python3 "$MD_LIST_CHECK" --check "$md"; then
            FAILED+=("${BASE[$i]}.* (MD-01)")
            [ "$STRICT" -eq 1 ] && exit 2
        fi
    else
        warn "SKIP MD-01 list check (no $MD_LIST_CHECK)"
    fi
    build_one "$md" "${BASE[$i]}" "${TITLE_ITEM[$i]}" "${FMT_ITEM[$i]}"
done

if [ "$BOOK" -eq 1 ]; then
    book="$WORK/book.md"
    {
        printf -- '---\ntitle: "%s"\nsubtitle: "Версия %s"\ndate: "%s"\n---\n\n' \
            "$TITLE" "$VERSION" "$DATE"
        for i in "${!SRC[@]}"; do
            printf '\n\n```{=openxml}\n<w:p><w:r><w:br w:type="page"/></w:r></w:p>\n```\n\n'
            subst "$SOURCE_DIR/${SRC[$i]}" "$WORK/_part.md"
            cat "$WORK/_part.md"
        done
    } > "$book"
    SKIPPED_BOOK=()
    build_one "$book" "book" "$TITLE" "$DEFAULT_FORMATS"
fi

# --- manifest and checksums -------------------------------------------------
MANIFEST_OUT="$OUT/MANIFEST.txt"
{
    echo "$PRODUCT — $TITLE"
    echo "Версия: $VERSION"
    echo "Дата: $DATE"
    echo "Сборка: $BUILD"
    echo "Источник: $MANIFEST"
    echo "Инструменты:"
    for t in pandoc soffice libreoffice weasyprint xelatex python3 git; do
        have "$t" && printf '  %-12s %s\n' "$t" "$(tool_ver "$t")"
    done
    echo
    echo "Файлы:"
    for f in "$OUT"/*; do
        [ -f "$f" ] || continue
        [ "$(basename "$f")" = "MANIFEST.txt" ] && continue
        [ "$(basename "$f")" = "SHA256SUMS" ] && continue
        printf '  %-32s %10s bytes\n' "$(basename "$f")" "$(stat -c%s "$f")"
    done
    echo
    echo "SKIP: ${SKIPPED[*]:-none}"
    echo "FAIL: ${FAILED[*]:-none}"
} > "$MANIFEST_OUT"

( cd "$OUT" && sha256sum -- *.txt *.odt *.pdf 2>/dev/null > SHA256SUMS ) || true
[ -s "$OUT/SHA256SUMS" ] && sed -i '/MANIFEST.txt/d' "$OUT/SHA256SUMS" || true

# --- summary ----------------------------------------------------------------
if [ ${#FAILED[@]} -gt 0 ]; then
    warn "failed: ${FAILED[*]}"
    if [ -f "$WORK/pandoc.log" ]; then tail -n 20 "$WORK/pandoc.log" >&2; fi
    if [ -f "$WORK/soffice.log" ]; then tail -n 20 "$WORK/soffice.log" >&2; fi
    if [ -f "$WORK/weasy.log" ]; then tail -n 20 "$WORK/weasy.log" >&2; fi
    exit 2
fi
log "done: ${#PRODUCED[@]} file(s) in $OUT"
[ ${#SKIPPED[@]} -gt 0 ] && warn "skipped: ${SKIPPED[*]}"
exit 0
