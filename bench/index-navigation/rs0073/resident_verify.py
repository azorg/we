#!/usr/bin/env python3
# File: "resident_verify.py"
"""Recheck raw RS-0073 replies and measurements without importing the runner."""

import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
from statistics import median

HERE = Path(__file__).resolve().parent
STAGES = ('baseline', 'same_size_mtime', 'add', 'rename', 'delete', 'restart')


def check(ok, context):
    if not ok:
        raise ValueError(context)


def digest(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def verify(data, baseline, runner):
    prior = json.loads(baseline)
    spec, files = prior['protocol'], prior['source']
    check(data['baseline_sha256'] == hashlib.sha256(baseline).hexdigest() and data['revision'] == prior['revision'] and
          data['protocol'] == spec and data['resident_sha256'] == digest(runner), 'input identity')
    check(data['status'] == 'equivalent_on_mcp_projection' and not data['failures'] and not data['exclusions'],
          'excluded or incomplete run: inspect failures/exclusions')
    n_queries = max(spec['prefix_lengths'])
    m = spec['mutation']
    source, peer, added, renamed = (m[k] for k in ('source', 'peer', 'added', 'renamed'))
    old, new = m['old'], m['new']
    lang, kind, owner, lo, hi = m['row']
    old_paths = [[source, peer]] + [[peer]] * 5
    new_paths = [[], [source], [source, added], [source, renamed], [renamed], [renamed]]
    base_bytes = sum(f['bytes'] for f in files.values())
    base_files = len(files)
    extra_bytes = files[source]['bytes']
    seen = Counter()
    metrics = {}
    totals = Counter()
    for case in data['cases']:
        b, p = case['block'], case['profile']
        seen[b, p] += 1
        profile_index = [*spec['profiles'], 'freshness'].index(p)
        check(case['order'] == (['B', 'D'] if (b - 1 + profile_index) % 2 == 0 else ['D', 'B']), 'arm order')
        outputs = case['outputs']
        check(set(outputs) == {'B', 'C', 'D'}, 'missing arm')
        fresh = p == 'freshness'
        expected_stages = STAGES if fresh else ('steady',)
        for arm, out in outputs.items():
            check([s['stage'] for s in out['stages']] == list(expected_stages), 'stage sequence')
            check([s['start_stage'] for s in out['segments']] == (['baseline', 'restart'] if fresh else ['steady']),
                  'resident segment sequence')
            check((out['store_bytes'] > 0) == (arm == 'B'), 'store footprint')
        touched_hashes = set()
        pairs = 0
        for k, stage in enumerate(expected_stages):
            pattern = [old, new] if fresh else spec['profiles'][p]
            queries = pattern if fresh else [pattern[(i + b - 1) % len(pattern)] for i in range(n_queries)]
            for arm, out in outputs.items():
                entry = out['stages'][k]
                check([q['query'] for q in entry['queries']] == queries, 'query order')
                if stage == 'same_size_mtime':
                    before = entry['proof']['before']
                    after = entry['proof']['after']
                    check(before['bytes'] == after['bytes'] == extra_bytes and
                          before['mtime_ns'] == after['mtime_ns'] and before['sha256'] == files[source]['sha256'] and
                          before['sha256'] != after['sha256'], 'same-metadata witness')
                    touched_hashes.add(after['sha256'])
            delta = int(stage in ('add', 'rename'))
            nfiles, nbytes = base_files + delta, base_bytes + delta * extra_bytes
            for j, q in enumerate(queries):
                if fresh:
                    paths = (old_paths if q == old else new_paths)[k]
                    rows = [(path, lang, kind, q, owner, lo, hi) for path in paths]
                else:
                    rows = [tuple(r) for r in prior['steady_answers'][q]]
                expected = Counter(rows)
                for arm, out in outputs.items():
                    label = f'{b}/{p}/{stage}/{j}/{q}/{arm}'
                    s = out['stages'][k]['queries'][j]
                    check(s['ms'] > 0 and s['since_start_ms'] >= s['ms'] and
                          len(s['reply'].encode()) == s['bytes'], f'{label}: sample bounds')
                    reply = json.loads(s['reply'])
                    if arm == 'B':
                        ident = j + 2 + (2 * k if fresh and k < 5 else 0)
                        check(reply['jsonrpc'] == '2.0' and reply['id'] == s['id'] == ident and
                              'error' not in reply and reply['result']['isError'] is False, label)
                        item, = reply['result']['content']
                        lines = Counter({'no matches': 1}) if not rows else Counter(
                            f'{path}:{start}-{end}' + (' owner=' + json.dumps(o) if o else '')
                            for path, _, _, _, o, start, end in rows)
                        check(item['type'] == 'text' and Counter(item['text'].split('\n')) == lines, label)
                    else:
                        keys = ('path', 'language', 'kind', 'name', 'owner', 'start', 'end')
                        check(Counter(tuple(r[key] for key in keys) for r in (reply['records'] or [])) == expected,
                              label)
                        parsed = nfiles if arm == 'C' else (0 if j else
                                 nfiles if stage in ('steady', 'baseline', 'restart') else
                                 int(stage in ('same_size_mtime', 'add', 'rename')))
                        check(reply['counts'] == dict(files=nfiles, bytes=nbytes, parsed=parsed), label)
                pairs += 1
        check(case['checked'] == pairs and (not fresh or len(touched_hashes) == 1), 'coverage/hash agreement')
        totals['freshness' if fresh else 'steady'] += pairs
        if fresh:
            continue
        for arm in ('B', 'D'):
            out = outputs[arm]
            seg, = out['segments']
            q = out['stages'][0]['queries']
            check(0 < seg['spawn_ms'] <= seg['prepared_ms'] < q[0]['since_start_ms'] < seg['wall_ms'],
                  'startup/wall timestamps')
            for n in spec['prefix_lengths']:
                wall = seg['wall_ms'] if n == n_queries else q[n - 1]['since_start_ms']
                metrics.setdefault((p, n, arm), []).append(dict(
                    provision_ms=out['provision_ms'], prepared_ms=seg['prepared_ms'],
                    first_ms=q[0]['since_start_ms'], first_request_ms=q[0]['ms'],
                    warm_ms=sum(r['ms'] for r in q[1:n]), session_ms=wall,
                    provision_plus_session_ms=wall + out['provision_ms'], peak_rss_kib=seg['peak_rss_kib'],
                    store_bytes=out['store_bytes']))
    check(seen == Counter((b, p) for b in range(1, spec['blocks'] + 1)
                          for p in (*spec['profiles'], 'freshness')), 'missing or duplicated block/profile')
    for (profile, n, arm), values in metrics.items():
        actual = data['summary'][profile][str(n)][arm]
        check(actual == {key: round(median(r[key] for r in values), 3) for key in values[0]},
              f'wrong summary: {profile}/{n}/{arm}')
    return totals


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--baseline', type=Path, required=True, help='prior session evidence JSON')
    parser.add_argument('--runner', type=Path, default=HERE / 'resident.py', help='exact runner source for this evidence')
    parser.add_argument('evidence', type=Path)
    args = parser.parse_args()
    counts = verify(json.loads(args.evidence.read_bytes()), args.baseline.read_bytes(), args.runner)
    print(f'Verified {counts["steady"]} steady and {counts["freshness"]} freshness pairs, raw oracle replies, and medians')


if __name__ == '__main__':
    main()

# EOF: "resident_verify.py"
