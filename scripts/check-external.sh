#!/usr/bin/env bash
# File: "check-external.sh"
#
# External modules registry gate (REGULATION §2.10):
#   * go.mod present -> pkg/EXTERNAL.md is mandatory;
#   * every direct dependency is described in the registry (scope "full");
#     for scope "significant", commit pins and replace are mandatory;
#   * replace targets are described when they are external modules
#     (not local paths).
# Local duplicates of external packages are checked by the project's own list
# (it knows what was migrated into modules).
#
# Usage: scripts/check-external.sh [--root DIR] [--self-test]
# Exit codes: 0 — ok/SKIP, 1 — finding, 2 — usage error.
# All messages and comments are English. Russian headings below are data
# matched against Russian pkg/EXTERNAL.md (D-11).

set -u

REGISTRY=${EXTERNAL_FILE:-pkg/EXTERNAL.md}

usage() { sed -n '2,14p' "$0" | sed 's/^# \{0,1\}//'; }

# direct_modules prints direct dependency paths from go.mod.
direct_modules() {
    awk '
        /^require[ \t]*\(/ { block = 1; next }
        block && /^\)/ { block = 0; next }
        block {
            line = $0
            sub(/^[ \t]+/, "", line)
            if (line == "" || line ~ /^\/\//) next
            if (line ~ /indirect/) next
            if (line ~ /^require[ \t]/) sub(/^require[ \t]+/, "", line)
            split(line, a, /[ \t]+/)
            if (a[1] != "") print a[1]
            next
        }
        /^require[ \t]+[^(]/ {
            line = $0
            sub(/^require[ \t]+/, "", line)
            if (line ~ /indirect/) next
            split(line, a, /[ \t]+/)
            if (a[1] != "") print a[1]
        }
    ' go.mod | sort -u
}

# replace_targets prints external replace targets (skips local paths).
replace_targets() {
    awk '
        /^replace[ \t]*\(/ { rblock = 1; next }
        rblock && /^\)/ { rblock = 0; next }
        {
            line = $0
            if (!(rblock || line ~ /^replace[ \t]/)) next
            if (index(line, "=>") == 0) next
            sub(/^replace[ \t]+/, "", line)
            n = split(line, a, "=>")
            if (n < 2) next
            target = a[2]
            sub(/^[ \t]+/, "", target)
            split(target, t, /[ \t]+/)
            if (t[1] ~ /^[.\/]/) next
            print t[1]
        }
    ' go.mod | sort -u
}

# scope_of prints registry scope: full or significant (Russian data matched).
scope_of() {
    local file=$1
    grep -E '^\|[[:space:]]*Область[[:space:]]*\|' "$file" 2>/dev/null \
        | grep -q 'значим' && echo significant || echo full
}

# pinned_modules prints dependencies pinned to a commit (pseudo-version).
pinned_modules() {
    awk '
        /^require[ \t]*\(/ { block = 1; next }
        block && /^\)/ { block = 0; next }
        {
            line = $0
            if (line !~ /require/ && !block) next
            if (line ~ /indirect/) next
            if (line !~ /-(0\.|20[0-9][0-9])/) next
            sub(/^[ \t]+/, "", line)
            sub(/^require[ \t]+/, "", line)
            split(line, a, /[ \t]+/)
            if (a[1] != "") print a[1]
        }
    ' go.mod | sort -u
}

# check [root] — main check, prints the result.
check() {
    local root=${1:-.}
    local fail=0 mods missing="" n=0

    [ -f "$root/go.mod" ] || { echo "check-external: SKIP (no go.mod)"; return 0; }
    [ -f "$root/$REGISTRY" ] || {
        echo "check-external: FAIL: no $REGISTRY (registry is mandatory,"
        echo "  see REGULATION §2.10 and templates/EXTERNAL.md)"
        return 1
    }

    local scope
    scope=$(scope_of "$root/$REGISTRY")
    if [ "$scope" = "significant" ]; then
        mods=$( cd "$root" && { pinned_modules; replace_targets; } )
    else
        mods=$( cd "$root" && { direct_modules; replace_targets; } )
    fi
    for m in $mods; do
        n=$((n + 1))
        grep -qF -- "$m" "$root/$REGISTRY" || missing="$missing $m"
    done
    if [ -n "$missing" ]; then
        echo "check-external: FAIL: dependencies not described in $REGISTRY:$missing"
        fail=1
    fi
    [ "$fail" -eq 0 ] && echo "check-external: ok ($n module(s), scope=$scope)"
    return "$fail"
}

# self_test — checks the gate itself on temporary fixtures.
self_test() {
    local tmp fails=0
    tmp=$(mktemp -d) || return 2
    mkdir -p "$tmp/skip" "$tmp/noreg" "$tmp/partial/pkg" "$tmp/ok/pkg"
    printf 'module example.com/x\n\ngo 1.21\n\nrequire github.com/a/b v1.0.0\n' \
        >"$tmp/noreg/go.mod"
    cp "$tmp/noreg/go.mod" "$tmp/partial/go.mod"
    printf '# Реестр\n\n- github.com/a/c v1\n' >"$tmp/partial/pkg/EXTERNAL.md"
    cp "$tmp/noreg/go.mod" "$tmp/ok/go.mod"
    printf '# Реестр\n\n- github.com/a/b v1.0.0\n' >"$tmp/ok/pkg/EXTERNAL.md"

    expect() { # expected_exit dir description
        local want=$1 dir=$2 what=$3 got
        ( check "$dir" >/dev/null 2>&1 ); got=$?
        if [ "$got" -ne "$want" ]; then
            echo "self-test FAIL: $what: exit=$got, want=$want" >&2
            fails=$((fails + 1))
        fi
    }
    expect 0 "$tmp/skip" "no go.mod -> SKIP"
    expect 1 "$tmp/noreg" "no registry -> FAIL"
    expect 1 "$tmp/partial" "dependency not described -> FAIL"
    expect 0 "$tmp/ok" "complete registry -> OK"

    mkdir -p "$tmp/sig/pkg"
    printf 'module example.com/x\n\ngo 1.21\n\nrequire (\n' >"$tmp/sig/go.mod"
    printf '\tgithub.com/a/b v1.0.0\n' >>"$tmp/sig/go.mod"
    printf '\tgithub.com/a/p v0.0.0-20260101120000-abcdef123456\n' >>"$tmp/sig/go.mod"
    printf ')\n' >>"$tmp/sig/go.mod"
    printf '# Реестр\n\n| Поле | Значение |\n|---|---|\n| Область | значимые модули |\n' \
        >"$tmp/sig/pkg/EXTERNAL.md"
    expect 1 "$tmp/sig" "significant scope: pin not described -> FAIL"
    printf '\n- github.com/a/p v0.0.0-20260101120000-abcdef123456\n' \
        >>"$tmp/sig/pkg/EXTERNAL.md"
    expect 0 "$tmp/sig" "significant scope: pin described -> OK"

    rm -rf "$tmp"
    if [ "$fails" -eq 0 ]; then
        echo "check-external: self-test ok (6 cases)"
        return 0
    fi
    return 1
}

ROOT=""
SELF=0
while [ $# -gt 0 ]; do
    case "$1" in
        --root) ROOT=${2:-}; shift 2 ;;
        --self-test) SELF=1; shift ;;
        -h|--help) usage; exit 0 ;;
        *) echo "check-external: unknown option $1" >&2; exit 2 ;;
    esac
done

if [ "$SELF" -eq 1 ]; then
    self_test
    exit $?
fi

# By default the project root is the directory above scripts/.
if [ -z "$ROOT" ]; then
    ROOT=$(cd "$(dirname "$0")/.." 2>/dev/null && pwd) || ROOT=$(pwd)
fi
[ -d "$ROOT" ] || { echo "check-external: no such directory: $ROOT" >&2; exit 2; }

check "$ROOT"
