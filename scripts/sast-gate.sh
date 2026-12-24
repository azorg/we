#!/usr/bin/env bash
# sast-gate.sh [--update] — secrets and SAST with a baseline (REGULATION §6.4, §6.9).
# Secrets are searched in TRACKED files: local (not in git) stand keys are not
# a gate finding, but must not get into git either (§6.9).
# Baseline doc/ai/quality/SAST-BASELINE.tsv, lines:
#   <tool>\t<findings>\t<date>   (tool: secrets | sast)
# Growth above the baseline is FAIL; reduction — update in a separate commit (--update).
# Known findings live with a defect and due date (like KNOWN-FAILURES, §6.5).
set -uo pipefail
SELF=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$SELF
while [ "$ROOT" != "/" ] && [ ! -d "$ROOT/.git" ] && [ ! -f "$ROOT/VERSION.txt" ]; do
    ROOT=$(dirname "$ROOT")
done
cd "$ROOT" || exit 2
BASE=${SAST_BASELINE:-doc/ai/quality/SAST-BASELINE.tsv}
mkdir -p "$(dirname "$BASE")"

files=$(git ls-files 2>/dev/null | grep -vE '^(vendor|node_modules|build|dist|bin)/') \
    || files=$(find . -type f -not -path './.git/*' -not -path './vendor/*')
[ -n "$files" ] || { echo "sast: skip (no files)"; exit 0; }

# Exceptions (§6.9): named deviations with a decision and due date.
EXC=${SAST_EXCEPTIONS:-doc/ai/quality/SAST-EXCEPTIONS.tsv}
apply_exceptions() { # stdin: finding paths -> stdout: non-excepted; side effect WARN/FAIL
    [ -f "$EXC" ] || { cat; return; }
    local f line rx why dec until today
    today=$(date -u +%F)
    while IFS= read -r f; do
        [ -n "$f" ] || continue
        line=$(awk -F'\t' -v p="$f" '$1 !~ /^#/ && $1 != "" && p ~ $1 {print; exit}' "$EXC")
        if [ -z "$line" ]; then printf '%s\n' "$f"; continue; fi
        rx=$(printf '%s' "$line" | cut -f1)
        why=$(printf '%s' "$line" | cut -f2)
        dec=$(printf '%s' "$line" | cut -f3)
        until=$(printf '%s' "$line" | cut -f4)
        if [ -n "$until" ] && [ "$until" \< "$today" ]; then
            echo "FAIL: exception expired ($dec, until $until): $f" >&2
            EXC_EXPIRED=1
            continue
        fi
        echo "EXC: $f — $why ($dec, until ${until:-no expiry})" >&2
    done
}

secret_hits=$(printf '%s\n' "$files" \
    | xargs -r -d '\n' grep -IlE 'BEGIN [A-Z ]*PRIVATE KEY|glpat-[A-Za-z0-9_-]{15,}|ghp_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|sk-[A-Za-z0-9]{32,}' 2>/dev/null \
    | grep -vE '(testdata|/test/|_test\.go$|/examples?/|\.example$)' | head -n 20)
EXC_EXPIRED=0
if [ -n "$secret_hits" ]; then
    secret_hits=$(printf '%s\n' "$secret_hits" | apply_exceptions)
fi
secret_count=$(printf '%s' "$secret_hits" | grep -c . || true)
if command -v gitleaks >/dev/null 2>&1; then
    gl=$(gitleaks detect --no-git --redact -q -f json -r /dev/stdout 2>/dev/null \
        | grep -o '"File":' | wc -l | tr -d ' ')
    [ "${gl:-0}" -gt "$secret_count" ] && secret_count=$gl
fi

sast_count=0
if [ -n "${SAST_CMD:-}" ]; then
    sast_count=$(eval "$SAST_CMD" 2>/dev/null | grep -cE '^[^:]+\.go:[0-9]+' || true)
elif command -v golangci-lint >/dev/null 2>&1; then
    sast_count=$(golangci-lint run --out-format=line-number ./... 2>/dev/null \
        | grep -cE '^[^:]+\.go:[0-9]+' || true)
fi

show() { awk -F'\t' -v k="$1" '$1==k{print $2}' "$BASE" 2>/dev/null | tail -n1; }
b_secrets=$(show secrets); b_sast=$(show sast)
b_secrets=${b_secrets:-0}; b_sast=${b_sast:-0}

if [ "${1:-}" = "--update" ]; then
    printf 'secrets\t%s\t%s\nsast\t%s\t%s\n' "$secret_count" "$(date -u +%F)" \
        "$sast_count" "$(date -u +%F)" >> "$BASE"
    echo "sast: baseline updated (secrets=$secret_count sast=$sast_count)"
    exit 0
fi

fail=0
[ "${EXC_EXPIRED:-0}" -eq 1 ] && fail=1
echo "sast: secrets $secret_count (baseline $b_secrets), SAST findings $sast_count (baseline $b_sast)"
if [ "$secret_count" -gt "$b_secrets" ]; then
    echo "FAIL: new secret in tracked files: $(echo "$secret_hits" | tr '\n' ' ')" >&2
    fail=1
elif [ "$secret_count" -gt 0 ]; then
    echo "WARN: known secrets ($secret_count) — defect with a due date, not a norm (§6.9)"
    echo "  $(echo "$secret_hits" | tr '\n' ' ')"
fi
if [ "$sast_count" -gt "$b_sast" ]; then
    echo "FAIL: SAST findings grew ($sast_count > $b_sast) — fix code, not the baseline" >&2
    fail=1
fi
if [ "$secret_count" -lt "$b_secrets" ] || [ "$sast_count" -lt "$b_sast" ]; then
    echo "hint: findings below baseline — update in a separate commit (--update)"
fi
[ "$fail" -eq 0 ] && echo "sast: ok"
exit "$fail"
