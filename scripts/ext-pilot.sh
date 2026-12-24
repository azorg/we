#!/usr/bin/env bash
# File: "ext-pilot.sh"
#
# Extension authoring pilot (REQ-TEST-005, AC-EXT-01): 12 tasks across
# prompt/skill/lua/go/python/mcp runtimes in RU and EN. Each task creates a
# scaffold with `we ext new`, validates it with `we ext lint` and
# `we ext test`, and verifies loading or tool invocation (ext invoke for
# Lua/Go/Python, MCP probe/call for MCP, lint/list for prompt/skill).
#
# Usage: scripts/ext-pilot.sh [--keep]
# Requires: bin/we (run make build first), go, python3, bwrap for Python.

set -u

ROOT=$(cd "$(dirname "$0")/.." && pwd)
WE_BIN=${WE_BIN:-"$ROOT/bin/we"}
if [ ! -x "$WE_BIN" ]; then
  echo "ext-pilot: missing binary $WE_BIN (run make build)" >&2
  exit 2
fi
if [ ! -x /usr/bin/bwrap ] && ! command -v bwrap >/dev/null 2>&1; then
  echo "ext-pilot: bwrap is required for Go/Python process runtimes" >&2
  exit 2
fi

KEEP=0
if [ "${1:-}" = "--keep" ]; then
  KEEP=1
fi

TMP=$(mktemp -d "${TMPDIR:-/tmp}/we-ext-pilot.XXXXXX") || exit 2
if [ "$KEEP" -eq 0 ]; then
  trap 'rm -rf "$TMP"' EXIT
fi

export WE_AGENT_DIR="$TMP/agent"
export WE_SESSION_DIR="$TMP/sessions"
export WE_AUDIT_DIR="$TMP/audit"
export WE_PROVIDER=""
export WE_MODEL=""
mkdir -p "$WE_AGENT_DIR/ext" "$WE_SESSION_DIR" "$WE_AUDIT_DIR"
WS="$TMP/workspace"
mkdir -p "$WS"

MCP_SCRIPT="$TMP/mock_mcp.py"
cat >"$MCP_SCRIPT" <<'PY'
import sys, json
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    req = json.loads(line)
    if "id" not in req:
        continue
    method = req.get("method", "")
    if method == "initialize":
        res = {"protocolVersion": "2024-11-05", "serverInfo": {"name": "pilot-mcp", "version": "0.1"}}
    elif method == "tools/list":
        res = {"tools": [{"name": "echo", "description": "echo tool", "inputSchema": {"type": "object"}}]}
    elif method == "tools/call":
        args = (req.get("params") or {}).get("arguments") or {}
        res = {"content": [{"type": "text", "text": "echo:" + str(args.get("text", ""))}]}
    else:
        res = {}
    sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": req["id"], "result": res}) + "\n")
    sys.stdout.flush()
PY

pass=0
total=0
printf 'task\truntime\tlang\tlint\ttest\tinvoke\tresult\n'

run_task() {
  local runtime=$1 name=$2 lang=$3 prompt=$4
  total=$((total + 1))
  local dir="$WE_AGENT_DIR/ext/$name"
  local lint=FAIL test=FAIL invoke=FAIL result=FAIL
  if "$WE_BIN" ext new --runtime "$runtime" --dir "$WE_AGENT_DIR/ext" "$name" >/dev/null 2>"$TMP/$name.new.err"; then
    case "$runtime" in
      prompt)
        printf '\nTask: %s\nArguments: $ARGUMENTS\n' "$prompt" >"$dir/prompts/task.md"
        ;;
      skill)
        printf '\nTask: %s\n' "$prompt" >>"$dir/SKILL.md"
        ;;
      go)
        if (cd "$dir" && CGO_ENABLED=0 go build -o main main.go) >/dev/null 2>"$TMP/$name.build.err"; then
          :
        fi
        ;;
    esac
    if "$WE_BIN" ext lint "$dir" >/dev/null 2>"$TMP/$name.lint.err"; then
      lint=ok
    fi
    if "$WE_BIN" ext test "$dir" >/dev/null 2>"$TMP/$name.test.err"; then
      test=ok
    fi
    if [ "$lint" = ok ] && [ "$test" = ok ]; then
      case "$runtime" in
        lua|go|python)
          if out=$("$WE_BIN" ext invoke "$dir" "${name}_echo" '{"text":"hi"}' 2>"$TMP/$name.invoke.err") && printf '%s' "$out" | grep -q 'hi'; then
            invoke=ok
          fi
          ;;
        prompt|skill)
          if "$WE_BIN" ext list --dir "$WE_AGENT_DIR/ext" --json 2>/dev/null | grep -q "\"name\": \"$name\""; then
            invoke=ok
          fi
          ;;
        mcp)
          if "$WE_BIN" mcp --scope project --project "$WS" add "$name" --command python3 --arg "$MCP_SCRIPT" >/dev/null 2>"$TMP/$name.mcp.err" &&
             "$WE_BIN" mcp --scope project --project "$WS" probe "$name" 2>>"$TMP/$name.mcp.err" | grep -q 'echo' &&
             call_out=$("$WE_BIN" mcp --scope project --project "$WS" call "$name" echo '{"text":"hi"}' 2>>"$TMP/$name.mcp.err") &&
             [ "$call_out" = "echo:hi" ]; then
            invoke=ok
          fi
          ;;
      esac
    fi
  fi
  if [ "$lint" = ok ] && [ "$test" = ok ] && [ "$invoke" = ok ]; then
    result=PASS
    pass=$((pass + 1))
  fi
  printf 'EXT-%02d\t%s\t%s\t%s\t%s\t%s\t%s\n' "$total" "$runtime" "$lang" "$lint" "$test" "$invoke" "$result"
}

run_task prompt p_en en "Summarize the repository changes"
run_task prompt p_ru ru "Кратко опиши изменения репозитория"
run_task skill s_en en "Review a patch for security issues"
run_task skill s_ru ru "Проверь патч на проблемы безопасности"
run_task lua l_en en "Echo text through a sandboxed Lua tool"
run_task lua l_ru ru "Верни текст через Lua-инструмент в песочнице"
run_task go g_en en "Echo text through a Go JSON-RPC tool"
run_task go g_ru ru "Верни текст через Go JSON-RPC инструмент"
run_task python py_en en "Echo text through a Python sandboxed tool"
run_task python py_ru ru "Верни текст через Python-инструмент в песочнице"
run_task mcp mcp_en en "Call an MCP echo tool"
run_task mcp mcp_ru ru "Вызови MCP-инструмент echo"

printf 'summary\tPASS %d/%d\n' "$pass" "$total"
if [ "$pass" -ne "$total" ]; then
  exit 1
fi
exit 0
