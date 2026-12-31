#!/usr/bin/env bash
# File: "test-coord.sh"
#
# Behaviour tests for agents/coord.sh: claims, subagent family, sweep.

set -eu
root=$(mktemp -d)
trap 'rm -rf -- "$root"' EXIT
mkdir -p "$root/agents/locks"
cp agents/coord.sh "$root/agents/coord.sh"
cd "$root"

coord() { bash agents/coord.sh "$@"; }

# 1. claim / conflict / release.
coord status WORKING parent "test"
coord claim parent a.txt
out=$(coord claim other a.txt 2>&1) && { echo "test-coord: foreign claim must fail" >&2; exit 1; }
[[ $out == *"locked by parent"* ]]
coord release other a.txt >/dev/null 2>&1 && { echo "test-coord: foreign release must fail" >&2; exit 1; }
coord release parent a.txt

# 2. A subagent shares the parent's lock and cannot take a foreign lock.
coord claim parent b.txt
coord claim parent/sub b.txt
[[ $(coord lock b.txt | awk '{print $1}') == parent ]]
coord claim other/sub b.txt >/dev/null 2>&1 && { echo "test-coord: other subagent claim must fail" >&2; exit 1; }
coord release parent/sub b.txt
coord done parent "done"
[[ ! -e agents/locks/b.txt.lock ]]

# 3. sweep keeps a lock of the WORKING agent, removes it when DONE.
coord status WORKING parent "test"
coord claim parent c.txt
coord claim parent/sub d.txt
coord release parent c.txt
coord claim parent c.txt
touch -d '25 hours ago' agents/locks/c.txt.lock agents/locks/d.txt.lock
out=$(coord sweep --hours 24 --apply 2>&1)
[[ $out == *"keep: c.txt"* && $out == *"keep: d.txt"* ]]
[[ -f agents/locks/c.txt.lock && -f agents/locks/d.txt.lock ]]
coord status DONE parent "done"
out=$(coord sweep --hours 24 --apply 2>&1)
[[ $out == *"stale: c.txt"* && ! -e agents/locks/c.txt.lock ]]

# 4. sweep still removes a lock of an agent that is not WORKING.
coord claim stale-agent e.txt
touch -d '25 hours ago' agents/locks/e.txt.lock
coord status WORKING parent "test"
out=$(coord sweep --hours 24 --apply 2>&1)
[[ $out == *"stale: e.txt"* && ! -e agents/locks/e.txt.lock ]]

# EOF: "test-coord.sh"
