#!/usr/bin/env bash
# File: "coord.sh"
#
# Coordination of multiple AI agents in one worktree.
# STATUS (traffic light), chat.log (append-only), locks/<path>.lock.
#
# Usage:
#   coord.sh status [WORKING|DONE|WAIT|IDLE] <agent> [text]
#   coord.sh done <agent> <result>       # DONE + release all agent locks
#   coord.sh claim <agent> <path>
#   coord.sh release <agent> <path>
#   coord.sh lock <path>                 # who holds it
#   coord.sh locks                       # all locks
#   coord.sh say <agent> <text>
#   coord.sh sweep [--hours N] [--apply] # stale locks
#
# In git: STATUS, coord.sh, README; chat.log and locks/*.lock are not.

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
        ''|*[!A-Za-z0-9_./-]*) return 1 ;;
        *) return 0 ;;
    esac
}

lock_name() {
    # path -> safe lock file name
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
        if [ "$owner" = "$agent" ] || is_subagent_of "$owner" "$agent"; then
            printf '%s\n' "$f"
        fi
    done
}

is_subagent_of() {
    # $1 = owner, $2 = parent; subagent ids are "<parent>/<child>".
    case "$1" in
        "$2"/*) return 0 ;;
        *) return 1 ;;
    esac
}

same_agent_family() {
    # $1 and $2 are the same agent or one is a subagent of the other.
    local a=$1 b=$2
    [ "$a" = "$b" ] && return 0
    is_subagent_of "$a" "$b" || is_subagent_of "$b" "$a"
}

status_working_agent() {
    # Prints the agent id when STATUS is "WORKING <agent> ...".
    local line state agent
    line=$(head -n1 "$STATUS" 2>/dev/null)
    state=${line%% *}
    [ "$state" = "WORKING" ] || return 1
    agent=${line#WORKING }
    agent=${agent%% *}
    [ -n "$agent" ] || return 1
    printf '%s\n' "$agent"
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
        valid_agent "$agent" || { echo "usage: coord.sh done <agent> <result>" >&2; exit 2; }
        write_status "DONE $agent $(ts) $*"
        while IFS= read -r f; do [ -n "$f" ] && rm -f "$f"; done < <(own_locks "$agent")
        say "$agent" "DONE: $*"
        ;;
    claim)
        agent=${1:-}; path=${2:-}
        valid_agent "$agent" || { echo "usage: coord.sh claim <agent> <path>" >&2; exit 2; }
        [ -n "$path" ] || { echo "usage: coord.sh claim <agent> <path>" >&2; exit 2; }
        f="$LOCKS/$(lock_name "$path").lock"
        owner=""
        if [ -f "$f" ]; then
            owner=$(awk 'NR==1{print $1}' "$f" 2>/dev/null)
            if ! same_agent_family "$owner" "$agent"; then
                echo "locked by $owner: $path" >&2
                exit 1
            fi
        fi
        # A subagent claim keeps the parent's owner line, so parent `done`
        # releases the lock and other agents stay blocked.
        printf '%s %s\n' "${owner:-$agent}" "$(ts)" > "$f"
        ;;
    release)
        agent=${1:-}; path=${2:-}
        valid_agent "$agent" || { echo "usage: coord.sh release <agent> <path>" >&2; exit 2; }
        f="$LOCKS/$(lock_name "$path").lock"
        if [ -f "$f" ]; then
            owner=$(awk 'NR==1{print $1}' "$f" 2>/dev/null)
            if ! same_agent_family "$owner" "$agent"; then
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
        working=$(status_working_agent || true)
        while IFS= read -r f; do
            [ -n "$f" ] || continue
            owner=$(awk 'NR==1{print $1}' "$f" 2>/dev/null)
            if [ -n "$working" ] && same_agent_family "$owner" "$working"; then
                echo "keep: $(basename "$f" .lock) (owner=$owner is WORKING)" >&2
                continue
            fi
            found=1
            printf 'stale: %s (owner=%s, age>%sh)\n' "$(basename "$f" .lock)" "$owner" "$hours"
            if [ "$apply" -eq 1 ]; then
                rm -f "$f"
                say sweep "removed stale lock $(basename "$f" .lock) (owner=$owner)"
            fi
        done < <(find "$LOCKS" -maxdepth 1 -name '*.lock' -mmin +"$mins" 2>/dev/null | sort)
        [ "$found" -eq 0 ] && echo "no stale locks (>${hours}h)"
        [ "$apply" -eq 0 ] && [ "$found" -eq 1 ] && echo "run with --apply to remove"
        exit 0
        ;;
    help|-h|--help|*)
        sed -n '2,22p' "$0" | sed 's/^# \{0,1\}//'
        ;;
esac
