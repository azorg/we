# RS-0070 — full-tree `we` benchmark

From the repository root, with Python 3.9+, Git, Go 1.27.5, and a `bin/we` whose Go build metadata matches the pinned checkout (`4512bd5827ddc3cf5e2d92123664dbbaa0ad9ffd`):

```sh
python3 bench/index-navigation/rs0070/full-we/run.py
```

The default output is a new `dist/rs-0070/full-we/replay` directory. `--out` selects another new directory below the same track; relative arguments are resolved from the current directory. `--repo` selects another checkout at the pinned revision and uses its `bin/we` and `dist`. The harness does not overwrite an existing run. It requires unchanged Go and Lua sources and checks that it did not change the tracked diff (excluding `agents/STATUS`); concurrent edits can fail that check.

The harness indexes the canonical, actual checkout using separate Go + Lua + docs and Go + Lua profiles. Each starts with a private empty store (3,072 MiB quota), isolated HOME/XDG, and revision-checked provider files. It runs offline without a model or real user configuration. The docs profile can see uncommitted documents, so a different working tree can change counts and search results.

The docs profile repeats the 20 QA-0138 search terms with a limit of 20. The code profile checks provider freshness, exact function outlines, and symbol ranges and owners. The replay writes `summary.json`, `build-info.txt`, and per-profile `commands.jsonl`; the command logs are local diagnostics and can contain absolute paths. Exit zero means the 77 assertions and the source-tree guards passed. Per-command outcomes, including probes outside those assertions, are in the logs.

The [historical sanitized summary](../../../../doc/ai/qa/evidence/0145.rs0070-full-we.json) records 77/77 checks, 5,644,288 and 2,134,016 persisted bytes for the two profiles, and a CLI search p95 of 145.14 ms (20 queries). Its source is the completed `dist/rs-0070/full-we/summary.json`, not the earlier `initial/` attempt. Timings are separate CLI process wall times, not QA-0138 in-process measurements. The original run overlapped a full-Linux run and did not flush the OS cache. This harness neither reads nor writes that Linux run's files or store.
