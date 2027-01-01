# RS-0070 — Linux final warm coverage

Use `warm-coverage.py` with a completed, **idle** A2 or A4 store for Linux 7.3.11. The example replays the A2 snapshot with the A4 CLI binary and the reviewed C provider. It does not claim that the current provider built the A2 snapshot. The tree, provider inputs, binary and both SQLite databases are copied before the measured series; `we` is never pointed at the original tree or store.

```sh
python3 -B bench/index-navigation/rs0070/linux/warm-coverage.py \
  --tree ~/work/linux/linux-7.3.11 \
  --store dist/rs-0070/rs0070-cont-linux/a2-cold-cli/store \
  --bin bin/we-rs0070-a4 --extensions extensions \
  --out dist/rs-0070/linux/final-warm-replay --snapshot A2 \
  --binary-sha256 5b8fcaa872f454478487900fafba3832d0f4a00563b3a173ceee72413c2d98c7 \
  --c-sha256 089a42068db1cc7ee10ca365bd01100bcd10d10092f6274199d2d6488a0a53b9 \
  --reps 3
```

Requirements: Linux, Python 3.9+, rsync, GNU cp and GNU grep, and room for a private full-tree copy plus the two databases. `--out` must be a new directory under `dist/rs-0070/linux`. The root-key directory of the copied store is keyed to the private tree; the SQLite bytes are not rewritten. The harness refuses to query unless `check` and `stats` agree that both providers are fresh and complete. At the end it checks freshness again and verifies the original and private DB hashes. Do not run with another process writing the source tree or source DBs.

`warm-cases.json` freezes five cases each for `sym`, `search`, `file` and `refs`; cases run serially, in that order, once per round. Structured positive cases check independently annotated source ranges, attribution, query semantics and caps, not exhaustive equality against an independent parser. The structured negative cases require empty, complete answers. The capped C outline verifies the first annotated macro and the cap signal, not the exact outline. Each `refs` repetition compares the ordered `(provider, path, line)` prefix and the truncation signal against GNU `grep -I -H -F -n -Z` on exactly the relevant non-skipped SQLite paths. `refs-rust-space` includes a trailing literal space. A partial empty answer is not evidence of absence.

The filesystem census is separate from the SQLite read: it counts regular files and symlinks and independently classifies C-family/Rust paths by suffix, regular/non-symlink status, excluded directories, size and NUL bytes. It also compares the original and copied P2 path census and reports differences between independently eligible, SQLite-listed and non-skipped paths. The recorded A2 run found 64,591 C-family suffix candidates: 28 symlinks and 74 files excluded by directory policy (71 under `tools/build`, 3 under `arch/riscv/include/uapi/asm/vendor`). The other 64,489 and all 496 Rust paths match their manifests exactly. There were no binary, size, unreadable or skipped rows in the eligible set. Two unrelated regular files were excluded by the private-copy safety filters; no C-family or Rust path was lost in the copy. This is not a claim that other Linux languages are indexed. `*.gaps.json` and `*.manifest.txt` are local diagnostic artifacts.

CLI wall time includes process launch and freshness work; GNU grep timing sums batches and excludes manifest setup. OS caches are not flushed and competing host load is not controlled. The separate A4 cold build overlapped the recorded run. Treat timings as descriptive, not an idle comparison or a general speed claim.

## Recorded A2 result

**Full for this warm matrix:** 60/60 matched, 15/15 per action, no `partial` replies or deadlines. Both providers were fresh before and after; the original and private database hashes were unchanged. `check` before/after: 14,565.140 / 5,199.609 ms; initial `stats`: 17,690.067 ms.

| `refs` case | Returned / grep lines | CLI median (ms) | GNU grep median (ms) |
|---|---:|---:|---:|
| C rare | 1 / 1 | 15,322.733 | 1,215.503 |
| C capped | 20 / 108 (`truncated=true`) | 6,628.747 | 1,252.558 |
| Rust rare | 5 / 5 | 454.951 | 9.440 |
| Rust trailing space | 4 / 4 | 452.000 | 10.307 |
| C+Rust absent | 0 / 0 | 13,742.500 | 1,026.968 |

`results.json` is checkpointed after every sample and excludes absolute paths, CLI text snippets, raw stdout/stderr and raw grep matches. `series: full` requires postflight verification and all samples to match. A finished series with mismatches or partial replies exits 1 (`series: partial`); an interrupted run may contain samples but no postflight verification. Keep raw output under `dist/`; sanitized evidence for the recorded run is [0147.rs0070-warm.json](../../../../doc/ai/qa/evidence/0147.rs0070-warm.json).
