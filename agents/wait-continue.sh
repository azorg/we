#!/usr/bin/env bash
# File: "wait-continue.sh"
#
# Watcher: ждёт STATUS=DONE, сбрасывает IDLE и запускает следующий run.
# Запускать ВНЕ активной сессии; два watcher'а одновременно запрещены.
#
# env:
#   POLL=5                 интервал опроса, с
#   PROMPT="продолжи"      текст задания
#   CMD='pi -p "$PROMPT"'  команда run (по умолчанию pi -p)
#   DRY_RUN=1              только показать, не запускать
#
# Watcher не делает commit/push/clean.

set -uo pipefail

SELF_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
AGENTS=$SELF_DIR
STATUS="$AGENTS/STATUS"
POLL=${POLL:-5}
PROMPT=${PROMPT:-"продолжи работу по AGENTS.md и последнему отчёту"}
CMD=${CMD:-'pi -p "$PROMPT"'}
DRY_RUN=${DRY_RUN:-0}

command -v flock >/dev/null 2>&1 || { echo "flock not found" >&2; exit 2; }
exec 9>"$AGENTS/.watcher.lock"
if ! flock -n 9; then
    echo "watcher already running" >&2
    exit 0
fi

echo "watching $STATUS every ${POLL}s; CMD=$CMD"
while :; do
    line=$(cat "$STATUS" 2>/dev/null || echo IDLE)
    case "$line" in
        DONE*)
            printf 'IDLE\n' > "$STATUS"
            printf '[%s] [watcher] DONE -> IDLE, start run\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "$AGENTS/chat.log"
            if [ "$DRY_RUN" = "1" ]; then
                echo "DRY_RUN: $CMD"
            else
                ( cd "$(dirname "$AGENTS")" && PROMPT="$PROMPT" bash -c "$CMD" ) || \
                    echo "run failed: $?" >&2
            fi
            ;;
    esac
    sleep "$POLL"
done
