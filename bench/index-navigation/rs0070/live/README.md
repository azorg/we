# RS-0070 — guidance pilot (offline by default)

This is one four-task A/B/C block: A exposes read/grep/find/ls, B adds the provider-backed index, and C adds routing guidance to B. Delegation is denied in all arms. Direct grep, slice reads, provider anchors, and matched request previews are checked before an arm runs. Strict grading compares JSON citations to `tasks.json`; it is not a semantic assessment or evidence of a general speedup.

From the repository root, use Python 3.9+, GNU grep and sed, and a `bin/we` built at `4512bd5827ddc3cf5e2d92123664dbbaa0ad9ffd` (at that revision, `make build` stamps the required version). `--bin` can point to a separately preserved build. Go/Lua fixtures come from pinned Git blobs; C/Rust fixtures require unmodified Linux 7.3.11 sources (default `~/work/linux/linux-7.3.11`, or pass `--tree`).

```sh
python3 bench/index-navigation/rs0070/live/pilot.py
python3 bench/index-navigation/rs0070/live/summarize.py
```

These commands run offline controls and previews, then summarize the 12 unattempted cells. The default run directory is `dist/rs-0070/live/replay`. Use `--out` for another new directory under `dist/rs-0070/live` and pass it to `summarize.py` as its positional argument.

## Optional live model calls

Only opt in if the endpoint is authorized to receive the prompts and selected source slices. Create a small private JSON file outside the repository containing **only** the anonymous OpenAI Chat Completions base URL and model ID, for example `{"base_url":"http://127.0.0.1:8080/v1","model":"your-tool-capable-model"}`. Do not use URL credentials, query parameters, proxies, auth headers, or tokens. Use a trusted private endpoint; offline or managed policy blocks opt-in. The example URL is not a default live endpoint.

```sh
python3 bench/index-navigation/rs0070/live/pilot.py --live \
  --endpoint-config /path/to/private-endpoint.json --out dist/rs-0070/live/live-01
python3 bench/index-navigation/rs0070/live/summarize.py dist/rs-0070/live/live-01
```

Only the config **path** is passed on the command line. `we` receives an allowlisted environment and a temporary isolated profile with the anonymous endpoint settings; normal user config and credential files are not imported. The harness writes control outcomes, strict scores, timings, usage counters, and allowlisted tool metrics. It does not save endpoint settings, raw previews, model text, tool payloads, reasoning, or subprocess diagnostics. TX/RX are CLI telemetry, not wire byte counts. Missing usage is not zero, and an offline run does not test live model behavior.
