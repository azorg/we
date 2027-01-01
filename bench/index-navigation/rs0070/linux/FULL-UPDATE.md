# RS-0070 — Linux full-root incremental replay

Run from the repository root with Python 3.9+, GNU `cp`, `rsync`,
`findmnt`, and local disk space for an independent Linux source tree and
both SQLite files (allow at least 6 GiB for Linux 7.3.11 and SQLite scratch).
Use the pinned cold run's `launch.json`, `we`, and C-family and Rust provider
files; the runner verifies their hashes. Keep the source tree and snapshot
unchanged for the whole replay.

```sh
python3 -B bench/index-navigation/rs0070/linux/full-update.py --confirmed-idle \
  dist/rs-0070/rs0070-cont-linux/a2-cold-cli dist/rs-0070/update-run-a2
```

Use a **new** output path under `dist/rs-0070` on a supported persistent
filesystem. The Linux copy, offline profile, temporary files, databases and
logs stay there. The tree copy preserves file mtimes and preserves symbolic
links as links without following them. It excludes `.git`, `.we`,
credential-like names and other filesystems. The index broker ignores
symlinks. The replay does not check out, rename, or edit anything in the
source tree or open the original databases with the CLI.

Only use `--confirmed-idle` after confirming that the pinned snapshot has
finished successfully and has no writers. The runner never polls or waits
for a snapshot. It verifies the published fresh check, refuses sidecars,
checks for independent DB inodes and byte-identical copies, and computes
both keys as the first 16 hex characters of SHA-256 of the canonical absolute
root (`internal/idxstore/path.go`). This rehomes the **copies** into the
new store under the copy-root key; it does not rewrite database content.
The C-family/Rust schema stores broker-relative paths and no absolute-root
metadata. Before any edit or update timing, the CLI must confirm both providers
are fresh and complete with the published counts at the new root, and the
canonical baseline must contain only relative paths and match those counts.

If a prior snapshot cannot be safely reused or the relocated check fails,
stop using it and run the same harness with `--fresh` and a different new
output path. That mode builds from an empty private store at the copied root
before timing updates. Neither mode reads the working tree's provider code.

The replay seeds three fixtures per language, makes digest-changing edits with
identical size and nanosecond mtime (including `samples/rust/rust_minimal.rs`),
then adds, renames and deletes fixtures and finally resets the copied source.
For each phase both providers must report `stale` before `idx build` and
`fresh` after it. The harness checks the targeted canonical rows (including
symbol names and owners) after each phase. On reset it hashes the full
ordered multisets of file and structural records, ignoring only SQLite row
IDs and publication metadata, and requires equality with the baseline.
This is not a second independent cold analyzer run of the edited state.

`result.json` marks success; retain `launch.json`, `snapshot-copy.json`,
`same-stat.json`, the per-phase CLI JSON and selected records, and the two
canonical summaries with it. Timings in `steps.json` are individual CLI
wall times, with no OS cache flush. Report snapshot revision, concurrent
workload, and repetition count before comparing performance.
