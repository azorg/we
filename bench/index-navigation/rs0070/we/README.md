# RS-0070 — Go/Lua navigation replay

From the repository root, with the pinned Git revision `4512bd5827ddc3cf5e2d92123664dbbaa0ad9ffd` available, Go 1.27.5 and cached modules, GNU grep, and Python 3 with the `tarfile` data filter (for example, Python 3.12+):

```sh
python3 bench/index-navigation/rs0070/we/replay.py
```

The default output is a new `dist/rs-0070/we/replay` directory; use `--out` to select another new directory. `--repo` can point to a different checkout containing the pinned revision. The harness builds a temporary `we` from `git archive`, copies the Go/Lua slices and providers from that revision, uses a fresh isolated store, and does not invoke a model.

`cases.json` fixes the manual anchors and probes; the pinned revision supplies the earlier `tasks*.json` inputs. The replay writes `oracle.json` before invoking `we` and `evidence.json` with per-case measurements, mismatch counts, and command outcomes. It runs five repetitions, rotating cases and alternating index/grep order. Literal `refs` compares locations with GNU grep; for declarations and outlines grep is only a line locator, not a syntax oracle.

A completed replay exits zero even if individual comparisons disagree: read `evidence.json`. In particular, the row pass count does not include the separate cutoff and target-discovery checks. These are process timings on small slices, not whole-tree or agent measurements, and a new index does not imply a cold OS cache.
