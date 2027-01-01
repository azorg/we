# RS-0070 — index lifecycle

From the repository root, with Go 1.27.5 and cached modules, Bash, GNU coreutils, GNU grep, `make`, `lscpu`, and Python 3.10+ with `sqlite3`:

```sh
bash bench/index-navigation/rs0070/lifecycle/replay.sh
```

The script builds `bin/we-rs0070-lifecycle` from the current checkout, runs the synthetic fixture, then runs the index/core and command tests, map and Lua checks, and three performance measurements. Use the original revision `4512bd5827ddc3cf5e2d92123664dbbaa0ad9ffd` for a historical comparison. The default output is a new `dist/rs-0070/lifecycle/replay`; an optional positional argument selects another new directory below `dist/rs-0070/lifecycle`. Each stage reports its exit code; the wrapper returns nonzero if any stage fails. The map check verifies existing generated maps and does not rewrite them.

To rerun just the fixture after building that binary:

```sh
python3 bench/index-navigation/rs0070/lifecycle/fixture.py
```

The fixture generates Go/Lua/C/Rust cases in a temporary workspace. It checks CLI/MCP parity, freshness under same-size/same-mtime edits as well as ordinary updates, incremental versus clean export, missing providers, and quota rollback and recovery. It never uses a live model or store. The standalone default output is `dist/rs-0070/lifecycle/fixture/fixture.jsonl`; `--out` selects a different new file under the same track in `dist`.
