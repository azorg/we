# RS-0072: replay of the BigPC pilot

See the [recorded protocol and results](../../../doc/ai/qa/evidence/0072.bigpc-replay.md) and the [holdout instructions](HOLDOUT.md).

## Current runner

From the repository root, use Python 3 and the pinned `bin/we-rs0072` binary
(or `--we` with a different path to the same binary). Pass the original
blocked pilot evidence to **both** commands. Its SHA-256 and the frozen
protocol are checked before any model request. `freeze` makes no network
requests, but checks the locally configured endpoint against its pin. Use
new output names in an existing directory.

```sh
python3 -B bench/index-navigation/rs0072/bigpc.py freeze \
  --original-evidence doc/ai/qa/evidence/0072.local-pilot.json \
  --freeze dist/rs0072/bigpc-new-freeze.json
```

A live replay requires separate authorization and an exclusive BigPC window:

```sh
python3 -B bench/index-navigation/rs0072/bigpc.py live \
  --original-evidence doc/ai/qa/evidence/0072.local-pilot.json \
  --freeze dist/rs0072/bigpc-new-freeze.json --out dist/rs0072/bigpc-new-live.json
```

The new runner records its own SHA-256. Do not use it with a historical
freeze: the runner hash is part of the check.

## Historical runner and holdout helper

The recorded pilot and holdout pin the original `bigpc.py` from `c6daa324`.
To replay either with those exact bytes, run the following from the repository
root. This copies the benchmark files to a temporary directory and replaces
only the copied helper, without changing the checkout or evidence.

```sh
replay_dir=$(mktemp -d)
cp -a bench/index-navigation/rs0072/. "$replay_dir/"
git show c6daa324:bench/index-navigation/rs0072/bigpc.py > "$replay_dir/bigpc.py"
```

Keep the repository root as the working directory. The historical pilot
uses the original CLI from the recorded protocol (no `--original-evidence`)
and reads the original evidence at its recorded path. Use
`python3 -B "$replay_dir/bigpc.py"` for that protocol or
`python3 -B "$replay_dir/holdout.py"` for the holdout. The existing
SHA-256 checks remain in force. Use fresh output paths for any new freeze or
run; the historical evidence remains unchanged.
