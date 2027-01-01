# RS-0070 — Linux 7.3.11 C/Rust navigation

From the repository root with Python 3.9+, GNU grep, a local unmodified Linux 7.3.11 source tree, and a `bin/we` built from the same revision as the provider files in this checkout:

```sh
python3 bench/index-navigation/rs0070/linux/run.py --tree /path/to/linux-7.3.11
```

The default tree is `~/work/linux/linux-7.3.11`. `--bin` selects another built CLI. For an exact historical comparison use the binary and provider files from `4512bd5827ddc3cf5e2d92123664dbbaa0ad9ffd`. The default new output directory is `dist/rs-0070/linux/run`; use `--out` for another new directory under `dist/rs-0070/linux`. The default is three repetitions (`--reps 1` for a quick replay).

`cases.json` fixes the source slices, declaration anchors, and query cases. The script indexes copies of nine source files in an isolated offline profile, not the original tree, and compares literal references with GNU grep. It writes a frozen oracle and per-case evidence to the output directory; source copies and SQLite stores stay there too. Exit 0 means the assertions matched, 1 means a query or setup assertion differed, and 2 means a harness blocker. Mismatches in the historical replay include cutoff signaling, literal whitespace, and range/scope conventions. This is not a full-tree coverage or timing estimate.

## Optional full-root warm smoke

Only run this after the owner confirms the A1 P2 store is complete, idle, and was built with the same binary and provider inputs. The store argument is the parent of the root-hash directory. Keep the Linux tree unchanged during the smoke.

```sh
bash bench/index-navigation/rs0070/linux/full-warm.sh --confirmed-a1-idle \
  /path/to/linux-7.3.11 /path/to/a1/store
```

The script copies only the two clean databases for the canonical tree, installs providers from this checkout, and checks that both providers are fresh and complete before any query. The default new output is `dist/rs-0070/linux/full-warm`; an optional fourth argument selects another new directory under `dist/rs-0070/linux`. Budget space for both databases if reflinks are unavailable. This smoke records status and two queries, not a full-root grep oracle.
