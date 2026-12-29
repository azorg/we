#!/usr/bin/env python3
# File: "summarize_abc.py"
"""Compute paired QA-0109 tables and the predeclared recommendation gate."""

import collections
import json
from pathlib import Path
import statistics
import sys


METRICS = ('wall_s', 'input_tokens', 'output_tokens', 'total_tokens', 'request_bytes', 'response_bytes')


def stats(pairs, metric):
    available = [(a[metric], b[metric]) for a, b in pairs if a[metric] is not None and b[metric] is not None]
    diffs = [b-a for a, b in available]
    ratios = [100*(b-a)/a for a, b in available if a > 0]
    return dict(n=len(diffs), delta=statistics.median(diffs) if diffs else None,
                min=min(diffs, default=None), max=max(diffs, default=None),
                pct=statistics.median(ratios) if ratios else None, nr=len(ratios),
                wins=sum(x < 0 for x in diffs), ties=sum(x == 0 for x in diffs))


def summarize(rows):
    sets = collections.defaultdict(dict)
    for row in rows:
        triple = sets[row['block'], row['task']]
        if row['arm'] in triple:
            raise ValueError('Duplicate arm')
        if 'agent' in row['calls'] or (row['arm'] == 'A' and ('idx' in row['calls'] or row['db_present'])):
            raise ValueError('Unexpected tool access')
        triple[row['arm']] = row
    complete = [v for v in sets.values() if set(v) == {'A', 'B', 'C'}]
    counts = {}
    for arm in 'ABC':
        rr = [r for r in rows if r['arm'] == arm]
        counts[arm] = dict(runs=len(rr), correct=sum(r['correct'] for r in rr),
                           literal_correct=sum(r['correct'] for r in rr if r['group'] == 'literal'),
                           structure_correct=sum(r['correct'] for r in rr if r['group'] == 'structure'),
                           timeouts=sum(r['rc'] == 124 for r in rr), idx=sum('idx' in r['calls'] for r in rr),
                           idx_first=sum(r['calls'][:1] == ['idx'] for r in rr),
                           thinking=sum(r['thinking'] for r in rr))
    comparisons = {}
    for left, right in ('AB', 'AC', 'BC'):
        pairs = [(v[left], v[right]) for v in complete]
        both = [(a,b) for a,b in pairs if a['correct'] and b['correct']]
        comparisons[right+left] = dict(all={m: stats(pairs, m) for m in METRICS},
                                       both={m: stats(both, m) for m in METRICS})
    quality = all(counts['C'][m] >= max(counts[a][m] for a in 'AB') for m in ('correct', 'literal_correct'))
    passing = []
    if len(complete) == 12 and quality:
        for metric in ('wall_s', 'total_tokens'):
            ss = [comparisons[k]['both'][metric] for k in ('CA','CB')]
            if all(s['nr'] >= 8 and s['pct'] <= -10 and 2*s['wins'] > s['n'] for s in ss):
                passing.append(metric)
    return dict(complete=len(complete), counts=counts, comparisons=comparisons, passing=passing)


def main():
    rows = [json.loads(l) for l in Path(sys.argv[1]).read_text().splitlines()]
    print(json.dumps(summarize(rows), ensure_ascii=False, indent=2))


if __name__ == '__main__':
    main()

# EOF: "summarize_abc.py"
