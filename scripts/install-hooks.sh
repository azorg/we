#!/usr/bin/env bash
# File: "install-hooks.sh"
#
# Install ai-rnd git hooks: commit message format (§5.12.1), commit/push
# size limit (§5.11), Go blank-line check (CODING-STANDARD §17).
#   scripts/install-hooks.sh            # core.hooksPath=.githooks
#   AI_RND_MAX_MB=32 scripts/install-hooks.sh
# One-off bypass: AI_RND_SKIP_SIZE_CHECK=1 git ...
set -uo pipefail
ROOT=${ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
[ -d "$ROOT/.githooks" ] || { echo "install-hooks: no $ROOT/.githooks" >&2; exit 1; }
chmod +x "$ROOT/.githooks/pre-commit" "$ROOT/.githooks/pre-push" \
    "$ROOT/.githooks/commit-msg" 2>/dev/null || true
git -C "$ROOT" config core.hooksPath .githooks
echo "install-hooks: core.hooksPath=.githooks (commit-msg, size ${AI_RND_MAX_MB:-16} MiB, blanklines)"
