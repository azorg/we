# RS-0075: production `idx` payload bridge

[Primary freeze](product-freeze.json) · [Sanitized evidence](../../../doc/ai/qa/evidence/0074.product.json) · [RS-0074 compact result](compact.md)

**Result:** the prior 52.6% is not a transferable estimate for production
`idx`. A location-only alternative beat it on this file-heavy slice (61.69%
fewer bytes than agent text), but made every `sym` reply larger. An alternative
that preserves JSON metadata was 72.40% smaller than CLI JSON, but 58.36%
larger than agent text. Those percentages answer different questions.

## What ran

The primary freeze was written before querying `idx`. It pins 12 queries: one
`sym`, `file`, and `refs` for each of four existing RS-0074 tasks (`go-menu`,
`lua-todo`, `c-argv`, `rust-delay`). The corpus is those tasks' public source
scopes, not full workspaces. There were 14 indexed files; the Lua task's YAML
manifest was staged but not indexed. The queries and source-line anchors were
chosen from the tasks and source, not retrieval output. Go/Lua and all four
production Lua providers came from `0e03d734998e90d78d22cc9cc1ab462a6a96a045`;
C/Rust came from the local public Linux 7.3.11 snapshot with individual hashes.

The probe compiles unmodified production sources in a temporary archive of the
pinned revision. It builds the actual index, checks freshness before and after,
invokes the registered `idx` via `tools.Registry.Execute`, and invokes the real
`idxApp.Run --json` code with the same query and filters. It measures only
`tools.Result.Output` and CLI JSON minus the CLI framing newline, not stderr,
request schemas, model envelopes, or source reads. No model, simulated `search`
JSON, network fetch, or change to the production tree is involved. Raw replies
exist only in the private temporary directory. The evidence contains counts,
flags, hashes, and public relative source paths, not raw replies.

Both alternatives are offline encodings of the real CLI results. **Grouped
locations** preserves order, path, line/range, and the row truncation flag;
the runner checks that the projection renders back to the actual agent text.
**Full compact JSON** factors common record fields and groups successive rows
by path; decoding restores the same ordered records and complete JSON envelope.
Bytes exclude the format legends (122 and 139 bytes respectively, once if
shared across a session). No alternative was installed in `we`.

## Bytes (sum over four cases per action)

| Action | Actual agent text | CLI JSON | Grouped locations | Full compact JSON |
|---|---:|---:|---:|---:|
| `sym` | 139 | 1,026 | 211 | 1,052 |
| `file` | 6,186 | 34,928 | 2,170 | 8,782 |
| `refs` | 783 | 4,835 | 342 | 1,422 |
| **Total** | **7,108** | **40,789** | **2,723** | **11,256** |

The four file outlines account for 87% of baseline text bytes. They save
64.92% with grouped locations; refs save 56.32%; symbols cost 51.80% more.
Including a one-time 122-byte legend yields 59.97% location-only savings on
this batch, not a prediction for other mixes. Full compact JSON was also larger
than CLI JSON for the symbol group. The 52.6% in RS-0074 was for repeated
path/line/text source records, not the short path/range baseline measured here.

## What plain text loses

- All 246 returned locations and all 20 preselected source anchors survived
  in primary text. But text did not identify **any** record's `name` or `kind`
  and omitted all **74** nonempty `owner` fields. For example, Go `Enter`'s
  `Session` receiver and Rust `as_micros_ceil`'s `Delta` owner are explicit in
  JSON; text has only the locations. Owner is a provider label, not proof of
  symbol identity or dispatch. That distinction matters for refs: none of the
  31 returned refs had an owner even in JSON; matching an anchor does not
  establish semantic binding, precision, or complete reference coverage.
- No primary reply was row-capped (200 and 500 yielded identical records) or
  byte-cut at 3,600. Whole replies fitting that cap: agent text and grouped
  locations 12/12, CLI JSON 9/12, full compact JSON 11/12.
- The frozen `lua-file` **row-cap control** at limit 1 retained 1 of 19 records
  and neither anchor, with CLI `status: complete` *and* `truncated: true`.
  The agent appended `...[truncated]`. The supplemental `c-file` **byte-cut
  control**, added after the primary run, used 1,024 bytes: the handler emitted
  1,039 bytes including the same marker, leaving 33 whole locations out of 95,
  a torn line, and neither anchor. The matching CLI JSON was not row-truncated.
  The marker alone does not identify the layer responsible. The 958-byte
  grouped locations payload would fit that cap and preserve both anchors if
  the legend were already available; the 3,755-byte full compact reply would
  not fit. The controls are excluded from the reported savings.

## Replay and scope

Run from the repository root with cached Go 1.27.5 modules and the local Linux
tree. Choose a new `--out` path on each replay.

```sh
python3 -B bench/index-navigation/rs0074/product.py \
  --linux-tree ../linux/linux-7.3.11 --out /tmp/rs0075-product-replay.json
```

This is a payload/metadata measurement, not an agent task replay or evidence
of token, latency, or correctness improvements. It makes no product or feature
recommendation based on a universal savings factor.
