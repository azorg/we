#!/usr/bin/env python3
# File: "summarize.py"
"""Summarize QA-0108 without discarding failures or missing metrics."""

import collections
import json
from pathlib import Path
import statistics
import sys


def main():
    rows = [json.loads(line) for line in Path(sys.argv[1]).read_text().splitlines()]
    for label, reps in [('warm', {1, 2, 3}), ('cold', {4})]:
        observed = [r for r in rows if r['rep'] in reps]
        pairs = collections.defaultdict(dict)
        for row in observed:
            pair = pairs[(row['rep'], row['task'])]
            if row['variant'] in pair:
                raise ValueError('duplicate arm in pair')
            pair[row['variant']] = row
        complete = [pair for pair in pairs.values() if set(pair) == {'A', 'B'}]
        print(f'{label}: complete pairs {len(complete)}/{4*len(reps)}')
        for arm in 'AB':
            rr = [r for r in observed if r['variant'] == arm]
            print(arm, 'runs', len(rr), 'correct', sum(r['correct'] for r in rr),
                  'facts', sum(sum(r['facts'].values()) for r in rr), '/', sum(len(r['facts']) for r in rr),
                  'rc', dict(collections.Counter(r['rc'] for r in rr)),
                  'calls', dict(collections.Counter(c for r in rr for c in r['calls'])),
                  'db', sum(r['db_present'] for r in rr))
        for name, subset in [('all', complete), ('both correct', [p for p in complete if all(r['correct'] for r in p.values())])]:
            print(name, f'({len(subset)} pairs): metric, N, median A, median B, median B-A, min/max B-A')
            for metric in ['wall_s', 'input_tokens', 'output_tokens', 'total_tokens', 'request_bytes', 'response_bytes', 'calls']:
                data = [(p['A'][metric], p['B'][metric]) for p in subset if all(r[metric] is not None for r in p.values())]
                if metric == 'calls':
                    data = [(len(a), len(b)) for a, b in data]
                if not data:
                    print(metric, 0)
                    continue
                aa, bb = zip(*data)
                dd = [b-a for a, b in data]
                print(metric, len(data), *(round(x, 3) for x in (statistics.median(aa), statistics.median(bb), statistics.median(dd), min(dd), max(dd))))


if __name__ == '__main__':
    main()

# EOF: "summarize.py"
