#!/usr/bin/env bash
# File: "wine-smoke.sh"
#
# Windows smoke test: build bin/we.exe and run basic CLI checks under Wine.
# If Wine is not installed the target reports SKIP and exits 0.
# Requires: go (cross build), wine when available.

set -u
ROOT=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
if ! command -v wine >/dev/null 2>&1; then
  echo "wine-smoke: SKIP (wine not installed; install wine to run Windows smoke tests)"
  exit 0
fi
if ! command -v go >/dev/null 2>&1; then
  echo "wine-smoke: SKIP (go not installed)"
  exit 0
fi
cd "$ROOT" || exit 1
if [ ! -x bin/we.exe ] && [ ! -f bin/we.exe ]; then
  echo "wine-smoke: building bin/we.exe..."
  make --no-print-directory build-windows || { echo "wine-smoke: FAIL (build)"; exit 1; }
fi
export WINEDEBUG=-all
# Never use or remove a caller-owned Wine profile.
prefix=$(mktemp -d) || exit 1
trap 'rm -rf -- "$prefix"' EXIT
export WINEPREFIX="$prefix"
out=$(timeout 90 wine bin/we.exe --version 2>/dev/null) || { echo "wine-smoke: FAIL (wine --version)"; exit 1; }
echo "$out" | grep -q '^we ' || { echo "wine-smoke: FAIL (unexpected --version: $out)"; exit 1; }
help=$(timeout 90 wine bin/we.exe -h 2>/dev/null) || { echo "wine-smoke: FAIL (wine -h)"; exit 1; }
echo "$help" | grep -q 'Usage:' || { echo "wine-smoke: FAIL (missing Usage in -h)"; exit 1; }
echo "wine-smoke: ok ($out)"
