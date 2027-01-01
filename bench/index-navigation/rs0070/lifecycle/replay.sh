#!/usr/bin/env bash
set -euo pipefail
if (( $# > 1 )); then
    printf 'Usage: bash replay.sh [NEW_OUTPUT]\n' >&2
    exit 2
fi
here=$(realpath -- "$(dirname -- "$0")")
repo=$(realpath -- "$here/../../../..")
dist=$(realpath -m -- "$repo/dist/rs-0070/lifecycle")
base=$(realpath -m -- "${1:-$dist/replay}")
if [[ $base != "$dist/"* ]]; then
    printf 'Output must be a new directory under dist/rs-0070/lifecycle.\n' >&2
    exit 2
fi
umask 077
mkdir -p -- "$(dirname -- "$base")" "$repo/bin"
mkdir -- "$base"
cd -- "$repo"
export CGO_ENABLED=0 WE_OFFLINE=1
# Resolve the installed toolchain before disabling checksum lookup for cached modules.
export GOPROXY=off GONOPROXY=none GOPRIVATE= GOENV=off GOWORK=off GOFLAGS=
if ! goroot=$(GOSUMDB=sum.golang.org go env GOROOT 2>/dev/null); then
    printf 'Cannot resolve the cached Go toolchain; see README.\n' >&2
    exit 2
fi
export PATH="$goroot/bin:$PATH" GOTOOLCHAIN=local GOSUMDB=off
run() {
    local name=$1 rc=0
    shift
    {
        printf 'COMMAND:'; printf ' %q' "$@"; printf '\n'
        "$@" || rc=$?
        printf 'EXIT: %d\n' "$rc"
    } > "$base/$name.log" 2>&1
    printf '%s %s\n' "$name" "$rc"
    if ((rc != 0)); then failed=1; fi
    return "$rc"
}
failed=0
run evidence bash -c 'date -u -Iseconds; git rev-parse HEAD; git diff --quiet HEAD && printf "tracked tree clean\n" || printf "tracked tree modified\n"; uname -srmo; go version; go env GOOS GOARCH CGO_ENABLED; nproc; lscpu | grep -E "^Model name:|^CPU\(s\):"; grep MemTotal /proc/meminfo; stat -f -c "fs=%T" .; cat /proc/loadavg; sha256sum extensions/index-{go,lua,c-family,rust}/{manifest.yaml,main.lua,store.lua}' || true
if run build go build -trimpath -o bin/we-rs0070-lifecycle ./cmd/we; then
    run binary bash -c 'bin/we-rs0070-lifecycle --version; sha256sum bin/we-rs0070-lifecycle' || true
    run fixture python3 "$here/fixture.py" --out "$base/fixture.jsonl" || true
fi
run core go test -count=1 -json ./internal/idxsvc ./internal/idxbroker ./internal/idxstore ./internal/idxmaps ./tools/indexmaps ./pkg/ext ./internal/luaload ./tools/luatest || true
run cmd go test -count=1 -json ./internal/cmd -run 'TestExtIndex|TestIdx|TestIndexLang|TestIndexProvider|TestTUIIndex|TestIndexConfig' || true
run maps make index-check || true
run lua make lua-check || true
run perf env WE_IDX_MEASURE_PERF=1 go test -count=3 -v ./internal/cmd -run '^TestExtIndexMeasurePerf$' || true
exit "$failed"
