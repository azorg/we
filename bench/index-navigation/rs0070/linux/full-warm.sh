#!/usr/bin/env bash
# Run only after the A1 owner confirms a completed, idle P2 store and matching inputs.
set -euo pipefail

if [[ $# -lt 3 || $# -gt 4 || $1 != --confirmed-a1-idle ]]; then
    printf 'Usage: bash full-warm.sh --confirmed-a1-idle LINUX_TREE A1_STORE [NEW_OUTPUT]\n' >&2
    exit 2
fi
here=$(realpath -- "$(dirname -- "$0")")
repo=$(realpath -- "$here/../../../..")
base=$(realpath -m -- "$repo/dist/rs-0070/linux")
tree=$(realpath -e -- "$2")
store=$(realpath -e -- "$3")
out=$(realpath -m -- "${4:-$base/full-warm}")
if [[ $out != "$base/"* || $out == "$tree" || $out == "$tree/"* || $out == "$store" || $out == "$store/"* ]]; then
    printf 'Output must be under dist/rs-0070/linux, outside the tree and A1 store.\n' >&2
    exit 2
fi
umask 077
# Preserve the canonical root key; copy only the two expected clean databases.
root_key=$(printf '%s' "$tree" | sha256sum)
root_key=${root_key:0:16}
src="$store/$root_key"
if [[ ! -d $src || -L $src ]]; then
    printf 'The canonical tree has no regular store directory.\n' >&2
    exit 2
fi
for provider in c-family rust; do
    db="$src/$provider.sqlite"
    if [[ ! -f $db || -L $db || -e $db-journal || -L $db-journal || -e $db-wal || -L $db-wal || -e $db-shm || -L $db-shm ]]; then
        printf 'Expected clean database for %s; refusing to copy it.\n' "$provider" >&2
        exit 2
    fi
done
mkdir -p -- "$(dirname -- "$out")"
mkdir -- "$out"
mkdir -p -- "$out/home" "$out/store/$root_key"
for provider in c-family rust; do
    cp --reflink=auto -- "$src/$provider.sqlite" "$out/store/$root_key/"
    ext="index-$provider"
    mkdir -p -- "$out/agent/ext/$ext"
    cp -- "$repo/extensions/$ext/"{manifest.yaml,main.lua,store.lua} "$out/agent/ext/$ext/"
done
cd -- "$out"

probe() {
    local label=$1
    shift
    local rc=0
    env -i PATH=/usr/bin:/bin HOME="$out/home" LC_ALL=C TZ=UTC WE_OFFLINE=1 \
        XDG_CONFIG_HOME="$out/home/config" XDG_DATA_HOME="$out/home/data" \
        XDG_CACHE_HOME="$out/home/cache" XDG_STATE_HOME="$out/home/state" \
        WE_AGENT_DIR="$out/agent" WE_MANAGED_POLICY="$out/agent/managed.yaml" \
        WEIDX_STORE_DIR="$out/store" WEIDX_QUOTA_MB=3072 \
        timeout 120s "$repo/bin/we" idx "$@" --json --root "$tree" \
        >"$label.json" 2>"$label.stderr" || rc=$?
    printf '%s\n' "$rc" >"$label.rc"
    return "$rc"
}

# Do not run a query that could trigger an implicit rebuild on stale state.
sha256sum "$repo/bin/we" "$out"/agent/ext/*/{manifest.yaml,main.lua,store.lua} > inputs.sha256
probe check check
python3 - check.json <<'PY'
import json
import sys
with open(sys.argv[1]) as stream:
    obj = json.load(stream)
providers = {p['id']: p for p in obj.get('providers', [])}
if (obj.get('partial') or obj.get('stale') or set(providers) != {'c-family', 'rust'} or
        any(p.get('status') != 'complete' or p.get('state') != 'fresh' or not p.get('files')
            for p in providers.values())):
    sys.exit('Both full-root P2 providers must be fresh and complete before querying.')
PY
probe stats stats
probe sched-init sym sched_init --provider c-family --limit 20
probe rust-minimal file samples/rust/rust_minimal.rs --provider rust --limit 20
