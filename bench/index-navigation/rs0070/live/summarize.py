#!/usr/bin/env python3
"""Summarize saved rows without interpreting missing usage as zero."""
from collections import Counter
from pathlib import Path
from statistics import median
import argparse
import json

here = Path(__file__).resolve().parent
base = (here.parents[3] / 'dist/rs-0070/live').resolve()
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('run', nargs='?', type=Path, default=base/'replay')
out = parser.parse_args().run.resolve()
if base not in out.parents:
    parser.error('Run must be under dist/rs-0070/live')
load = lambda p: json.loads((out/p).read_text())
tasks = json.loads((here/'tasks.json').read_text())
rows = [json.loads(s) for s in (out/'runs.jsonl').read_text().splitlines()]
preview = load('preview.json')
controls = {r['task']: r for r in load('controls.json')}
expected = [(t['id'], v) for t in tasks for v in t['order']]
assert [(r['task'],r['arm']) for r in rows] == expected[:len(rows)]
by_cell = {(r['task'],r['arm']):r for r in rows}
lines = ['# RS-0070 live pilot: compact results','','Not run and missing telemetry are not zero. Strict quality uses the frozen source key; a JSON-format failure is reported separately. Deltas below are descriptive only.','',
         '| Task | Arm | Outcome | Strict | Wall, s | Input | Output | Total | TX, B | RX, B | Tool calls | First | idx |',
         '|---|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---|']
val = lambda x: '—' if x is None else str(x)
for t,v in expected:
    r = by_cell.get((t,v),{})
    calls=r.get('calls')
    correct=r.get('strict_correct')
    label= 'yes' if correct else ('no' if correct is False else ('format/no parsed answer' if r.get('rc')==0 else '—'))
    fields = [t,v,r.get('status','not recorded'),label,round(r['wall_ms']/1000,3) if r.get('wall_ms') is not None else None,
        *[r.get(k) for k in ('input_tokens','output_tokens','total_tokens','request_bytes','response_bytes')],
        len(calls) if calls is not None else None,calls[0] if calls else None,calls.count('idx') if calls is not None else None]
    lines.append('| '+' | '.join(map(val,fields))+' |')
lines += ['','## Checks and within-task contrasts','',
          '| Task | Matched preview | GNU grep + slice read | Provider anchor | Build, ms | Index query, ms | GNU grep only, ms |',
          '|---|---|---|---|---:|---:|---:|']
for t in tasks:
    key=t['id']
    c=controls.get(key,{})
    p=preview.get(key,{})
    fields=[key,p.get('matched'),c.get('grep_pass') and all(c.get('read_pass',[])),c.get('idx_pass'),c.get('build',{}).get('wall_ms'),c.get('idx',{}).get('wall_ms'),c.get('grep',{}).get('wall_ms')]
    lines.append('| '+' | '.join(map(val,fields))+' |')
lines += ['','Direct controls use oracle-informed queries and separate CLI subprocesses. They are not agent measurements.','',
          '| Contrast | Paired wall, all attempts (N, median [min, max], s) | Paired wall, two strict passes | Total tokens, two strict passes |',
          '|---|---|---|---|']
def delta(pairs,key,scale=1):
    d=[(x[key]-y[key])/scale for x,y in pairs if x.get(key) is not None and y.get(key) is not None]
    return f'{len(d)}, {median(d):.3f} [{min(d):.3f}, {max(d):.3f}]' if d else '0, —'
for x,y in ('BA','CA','CB'):
    pairs=[(by_cell.get((t['id'],x),{}),by_cell.get((t['id'],y),{})) for t in tasks]
    strict=[(a,b) for a,b in pairs if a.get('strict_correct') and b.get('strict_correct')]
    lines.append(f'| {x}−{y} | {delta(pairs,"wall_ms",1000)} | {delta(strict,"wall_ms",1000)} | {delta(strict,"total_tokens")} |')
lines += ['','## Counts','']
for v in 'ABC':
    r=[x for x in rows if x['arm']==v]
    lines.append(f'- {v}: statuses {dict(Counter(x["status"] for x in r))}; {sum(x["strict_correct"] is True for x in r)}/{len(tasks)} strict; idx chosen in {sum("idx" in x.get("calls",[]) for x in r)}; idx first in {sum(x.get("calls",[])[:1]==["idx"] for x in r)}.')
lines.append(f'- Thinking markers in {sum(bool(x.get("thinking")) for x in rows)} recorded attempts; agent calls in {sum("agent" in x.get("calls",[]) for x in rows)}.')
lines.append('')
(out/'SUMMARY.md').write_text('\n'.join(lines))
