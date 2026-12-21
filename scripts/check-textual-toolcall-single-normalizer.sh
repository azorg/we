#!/usr/bin/env bash
# File: "check-textual-toolcall-single-normalizer.sh"
#
# Gate: textual tool-call marker literals and recognition logic must live only
# in internal/llm/textual_tool_calls.go. Core, providers, and TUI may only call
# the llm boundary helpers (guard/normalization), never own form lists.
# Exit codes: 0 — PASS, 1 — findings, 2 — usage error.

set -u
ROOT=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
ALLOWED="internal/llm/textual_tool_calls.go"
hits=$(cd "$ROOT" && grep -RIn --include='*.go' --exclude='*_test.go' \
    -E 'DSML|｜DSML｜|<tool_calls|<tool_call|<tool_invoke|<function_call|<parameter' \
    internal cmd pkg tools mcp 2>/dev/null | grep -v "^${ALLOWED}:" || true)
if [ -n "$hits" ]; then
    echo "textual-toolcall-single-normalizer: FAIL: marker literals outside $ALLOWED:" >&2
    printf '%s\n' "$hits" >&2
    exit 1
fi
python3 - "$ROOT" <<'PY'
import os, re, sys
root = sys.argv[1]
allowed = os.path.join(root, "internal/llm/textual_tool_calls.go")
providers = ["anthropic.go", "openai.go", "google.go", "ollama.go"]
problems = []
for rel in providers:
    path = os.path.join(root, "internal/llm", rel)
    text = open(path, encoding="utf-8").read()
    if "NormalizeTextualToolCalls" not in text:
        problems.append("internal/llm/%s: missing NormalizeTextualToolCalls boundary call" % rel)
    if "newTextualToolCallStreamGate" not in text:
        problems.append("internal/llm/%s: missing textual streaming gate" % rel)
core = os.path.join(root, "internal/core", "text_tool_calls.go")
if not os.path.isfile(core):
    problems.append("internal/core/text_tool_calls.go: missing guard/coercion module")
else:
    text = open(core, encoding="utf-8").read()
    if "llm.TextualToolCallMarkupError" not in open(os.path.join(root, "internal/core/agent.go"), encoding="utf-8").read():
        problems.append("internal/core/agent.go: missing llm fail-loud guard")
if problems:
    for p in problems:
        print("textual-toolcall-single-normalizer: FAIL: " + p, file=sys.stderr)
    sys.exit(1)
print("textual-toolcall-single-normalizer: ok")
PY
