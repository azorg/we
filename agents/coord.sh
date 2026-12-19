#!/usr/bin/env bash
# File: "coord.sh"
#
# Координация нескольких AI-агентов в одном дереве.
# STATUS (светофор), chat.log (append-only), locks/<путь>.lock.
#
# Использование:
#   coord.sh status [WORKING|DONE|WAIT|IDLE] <agent> [текст]
#   coord.sh done <agent> <итог>          # DONE + снять все лочки агента
#   coord.sh claim <agent> <путь>
#   coord.sh release <agent> <путь>
#   coord.sh lock <путь>                  # кто держит
#   coord.sh locks                        # все лочки
#   coord.sh say <agent> <текст>
#   coord.sh sweep [--hours N] [--apply]  # брошенные лочки
#
# В git входят STATUS, coord.sh, README; chat.log и locks/*.lock - нет.

set -uo pipefail

SELF_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd "$SELF_DIR/.." && pwd)
AGENTS="$SELF_DIR"
STATUS="$AGENTS/STATUS"
CHAT="$AGENTS/chat.log"
LOCKS="$AGENTS/locks"

mkdir -p "$LOCKS"
[ -f "$STATUS" ] || printf 'IDLE\n' > "$STATUS"
[ -f "$CHAT" ] || : > "$CHAT"
[ -f "$LOCKS/.gitkeep" ] || : > "$LOCKS/.gitkeep"

ts() { date -u +%Y-%m-%dT%H:%M:%SZ; }

valid_agent() {
    case "$1" in
        ''|*[!A-Za-z0-9_.-]*) return 1 ;;
        *) return 0 ;;
    esac
}

lock_name() {
    # путь -> безопасное имя файла лочки
    printf '%s' "$1" | sed 's#^/##; s#/#_#g; s#[[:space:]]#_#g'
}

write_status() {
    printf '%s\n' "$*" > "$STATUS.tmp.$$" && mv "$STATUS.tmp.$$" "$STATUS"
}

say() {
    local agent=$1; shift
    printf '[%s] [%s] %s\n' "$(ts)" "$agent" "$*" >> "$CHAT"
}

own_locks() {
    local agent=$1 f owner
    for f in "$LOCKS"/*.lock; do
        [ -f "$f" ] || continue
        owner=$(awk 'NR==1{print $1}' "$f" 2>/dev/null)
        [ "$owner" = "$agent" ] && printf '%s\n' "$f"
    done
}

cmd=${1:-help}; shift || true
case "$cmd" in
    status)
        if [ $# -eq 0 ]; then cat "$STATUS"; exit 0; fi
        state=$1; shift
        agent=${1:-}; [ -n "$agent" ] && shift || true
        case "$state" in
            IDLE) write_status IDLE ;;
            WORKING|DONE|WAIT)
                valid_agent "$agent" || { echo "invalid agent: $agent" >&2; exit 2; }
                write_status "$state $agent $(ts) $*"
                ;;
            *) echo "unknown state: $state (IDLE|WORKING|DONE|WAIT)" >&2; exit 2 ;;
        esac
        ;;
    done)
        agent=${1:-}; shift || true
        valid_agent "$agent" || { echo "usage: coord.sh done <agent> <итог>" >&2; exit 2; }
        write_status "DONE $agent $(ts) $*"
        while IFS= read -r f; do [ -n "$f" ] && rm -f "$f"; done < <(own_locks "$agent")
        say "$agent" "DONE: $*"
        ;;
    claim)
        agent=${1:-}; path=${2:-}
        valid_agent "$agent" || { echo "usage: coord.sh claim <agent> <path>" >&2; exit 2; }
        [ -n "$path" ] || { echo "usage: coord.sh claim <agent> <path>" >&2; exit 2; }
        f="$LOCKS/$(lock_name "$path").lock"
        if [ -f "$f" ]; then
            owner=$(awk 'NR==1{print $1}' "$f" 2>/dev/null)
            if [ "$owner" != "$agent" ]; then
                echo "locked by $owner: $path" >&2
                exit 1
            fi
        fi
        printf '%s %s\n' "$agent" "$(ts)" > "$f"
        ;;
    release)
        agent=${1:-}; path=${2:-}
        valid_agent "$agent" || { echo "usage: coord.sh release <agent> <path>" >&2; exit 2; }
        f="$LOCKS/$(lock_name "$path").lock"
        if [ -f "$f" ]; then
            owner=$(awk 'NR==1{print $1}' "$f" 2>/dev/null)
            if [ "$owner" != "$agent" ]; then
                echo "not your lock (owner: $owner): $path" >&2
                exit 1
            fi
            rm -f "$f"
        fi
        ;;
    lock)
        path=${1:-}; [ -n "$path" ] || { echo "usage: coord.sh lock <path>" >&2; exit 2; }
        f="$LOCKS/$(lock_name "$path").lock"
        if [ -f "$f" ]; then cat "$f"; else echo "free: $path"; fi
        ;;
    locks)
        found=0
        for f in "$LOCKS"/*.lock; do
            [ -f "$f" ] || continue
            found=1
            printf '%-24s %s\n' "$(basename "$f" .lock)" "$(cat "$f")"
        done
        [ "$found" -eq 0 ] && echo "no locks"
        ;;
    say)
        agent=${1:-}; shift || true
        valid_agent "$agent" || { echo "usage: coord.sh say <agent> <text>" >&2; exit 2; }
        say "$agent" "$*"
        ;;
    sweep)
        hours=24; apply=0
        while [ $# -gt 0 ]; do
            case "$1" in
                --hours) hours=${2:-24}; shift 2 ;;
                --apply) apply=1; shift ;;
                *) echo "usage: coord.sh sweep [--hours N] [--apply]" >&2; exit 2 ;;
            esac
        done
        mins=$((hours * 60))
        found=0
        while IFS= read -r f; do
            [ -n "$f" ] || continue
            found=1
            owner=$(awk 'NR==1{print $1}' "$f" 2>/dev/null)
            printf 'stale: %s (owner=%s, age>%sh)\n' "$(basename "$f" .lock)" "$owner" "$hours"
            if [ "$apply" -eq 1 ]; then
                rm -f "$f"
                say sweep "снята брошенная лочка $(basename "$f" .lock) (owner=$owner)"
            fi
        done < <(find "$LOCKS" -maxdepth 1 -name '*.lock' -mmin +"$mins" 2>/dev/null | sort)
        [ "$found" -eq 0 ] && echo "no stale locks (>${hours}h)"
        [ "$apply" -eq 0 ] && [ "$found" -eq 1 ] && echo "run with --apply to remove"
        ;;
    help|-h|--help|*)
        sed -n '2,22p' "$0" | sed 's/^# \{0,1\}//'
        ;;
esac
