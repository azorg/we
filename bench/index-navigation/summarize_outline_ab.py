#!/usr/bin/env python3
# File: "summarize_outline_ab.py"
"""Validate and summarize QA-0110 evidence without removing failed runs."""

import collections
import json
from pathlib import Path
import statistics
import sys

from run import USAGE
from run_outline_ab import grade


def med(values):
    return statistics.median(values) if values else None


def deltas(pairs, metric):
    ab = [(a[metric], b[metric]) for a, b in pairs if a[metric] is not None and b[metric] is not None]
    dd = [b-a for a, b in ab]
    pct = [100*(b-a)/a for a, b in ab if a > 0]
    return dict(n=len(dd), n_relative=len(pct), median_A=med([a for a, _ in ab]), median_B=med([b for _, b in ab]),
                delta=med(dd), pct=med(pct), lo=min(dd, default=None), hi=max(dd, default=None),
                faster_or_less_B=sum(d < 0 for d in dd), ties=sum(d == 0 for d in dd))


def summarize(rows, tasks):
    by_pair = collections.defaultdict(dict)
    for row in rows:
        pair = by_pair[row['block'], row['task']]
        a = row['arm']
        if a in pair or a not in ('A','B'):
            raise ValueError('Duplicate or invalid arm')
        if row['score'] != grade(row['answer'] if row['rc'] == 0 else '', tasks[row['task']]['expected']):
            raise ValueError('Score does not match answer')
        if any(c['tool'] != 'read' for c in row['calls']):
            raise ValueError('Unexpected tool used')
        if row['db_present'] != (a == 'B'):
            raise ValueError('Unexpected cache state')
        row['tool_bytes'] = sum(t['bytes'] for t in row['trace'])
        row['tool_calls'] = len(row['calls'])
        pair[a] = row
    pairs = [(p['A'], p['B']) for p in by_pair.values() if set(p) == {'A','B'}]
    both = [(a,b) for a,b in pairs if a['score']['perfect'] and b['score']['perfect']]
    counts = {}
    for arm in 'AB':
        rr = [r for r in rows if r['arm'] == arm]
        counts[arm] = dict(runs=len(rr), perfect=sum(r['score']['perfect'] for r in rr),
                           exact=sum(r['score']['exact'] for r in rr), names=sum(r['score']['names'] for r in rr),
                           expected=sum(r['score']['expected'] for r in rr), extras=sum(len(r['score']['extras']) for r in rr),
                           timeouts=sum(r['rc']==124 for r in rr), route=sum(r['adherence'] for r in rr),
                           thinking=sum(r['thinking'] for r in rr))
    metrics = ('wall_s', 'lookup_s', 'lookup_bytes', *USAGE, 'tool_bytes', 'tool_calls')
    matched = {m: deltas(both, m) for m in metrics}
    verdict = 'not-assessed'
    if len(pairs) == 2*len(tasks) and set(by_pair) == {(i, t) for i in (1, 2) for t in tasks}:
        for target, other in ('BA', 'AB'):
            tt, oo = counts[target], counts[other]
            if tt['perfect'] < oo['perfect'] or tt['exact'] < oo['exact']:
                continue
            subset = both if target == 'B' else [(b,a) for a,b in both]
            summary = [deltas(subset, m) for m in ('wall_s','total_tokens')]
            if tt['perfect']-oo['perfect'] >= 2 or any(
                    s['n_relative'] >= 6 and s['pct'] <= -10 and 2*s['faster_or_less_B'] > s['n'] for s in summary):
                verdict = target
    return dict(complete_pairs=len(pairs), both_perfect=len(both), counts=counts,
                all={m: deltas(pairs, m) for m in metrics}, both=matched, verdict=verdict)


def main():
    tasks = {t['id']: t for t in json.loads(Path(__file__).with_name('tasks-outline.json').read_text())}
    rows = [json.loads(l) for l in Path(sys.argv[1]).read_text().splitlines()]
    print(json.dumps(summarize(rows, tasks), indent=2))


if __name__ == '__main__':
    main()

# EOF: "summarize_outline_ab.py"
