# RS-0074 v3: compact source replies

[Separate freeze](compact-freeze.json) · [Sanitized evidence](../../../doc/ai/qa/evidence/0074.compact.json)

Both arms use the same JSON for `read` and `search`: `results` is a list of
`[path, [[line, text], ...]]` groups. Each record has an explicit 1-based line
number and belongs to the enclosing explicit path. Text is unchanged after JSON
decoding, including whitespace and escapes. Both arms get the same format
legend in their system prompt; `list`, `structure` (C only), and errors keep
the v2 encoding. The format and the legend are model-visible changes from v2.
The smaller wire representation can expose more whole lines within the same
byte cap; it is not a change to the cap. This pilot is not a causal comparison
against the interrupted v2.

The runner uses the full v2 schedule, task pack, scoring keys, tool schemas,
C guidance, model parameters, index revision, and budgets. The original prose
README is verified against the original pack pin from Git because the current
README includes later reports. The freeze also checks the v2 continuation's
runner and verified tokenizer/transport pins without altering them. BigPC
preflight requires a live reservation; the runner uses the verified helper
via `cssh node-bigpc` and accepts only `local-llm`. It does not persist model
responses, tool arguments/replies, or traces. The output path must not exist;
do not remove the evidence to rerun this freeze.

## Offline and live outcomes

- Four offline suites passed, including rejection of out-of-scope paths,
  metadata-only and truncated-away citation anchors, and a prompt-usage
  mismatch. The frozen grader passed 8 positive and rejected 72 negative
  controls.
- The byte-only comparison reads blocks of up to 48 lines in fresh sessions,
  splitting blocks until both formats fit without truncation. Every compared
  pair decodes to the same ordered path/line/text records. Across 418 pairs
  and 10,509 records, v2 used 932,449 bytes and compact used 442,348 bytes
  (52.6% fewer); no oversized single record was excluded. This measures
  presentation cost, not token use, wall time, accuracy, or live navigation.
- **Blocked before task cells.** The live A synthetic control sent one compact
  source line and confirmed exact tokenizer/completion prompt parity on both
  turns (2/2). The final answer did not match the expected extracted marker.
  Provenance confirms delivery, not successful use of the source. The runner
  stopped at the frozen gate; C preflight was not reached. No calls were
  retried and no task cells ran (0/16). No live quality or efficiency conclusion
  is warranted.

## Commands used

From the repository root with the pinned archive and `we` binary:

```sh
python3 -B bench/index-navigation/rs0074/compact.py freeze \
  --linux-archive ../linux/linux-7.3.11.tar.xz --we bin/we-rs0072 \
  --evidence-dir doc/ai/qa/evidence --freeze bench/index-navigation/rs0074/compact-freeze.json
# One authorized run; execution timeout was 2300000 ms.
python3 -B bench/index-navigation/rs0074/compact.py live \
  --linux-archive ../linux/linux-7.3.11.tar.xz --we bin/we-rs0072 \
  --evidence-dir doc/ai/qa/evidence --freeze bench/index-navigation/rs0074/compact-freeze.json \
  --out doc/ai/qa/evidence/0074.compact.json
```
