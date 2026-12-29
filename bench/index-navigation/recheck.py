#!/usr/bin/env python3
# File: "recheck.py"
"""Audit frozen navigation evidence. Keep original and sensitivity scores separate."""

import collections
import json
from pathlib import Path
import re
import statistics
import sys

import run
import run_abc
import run_outline_ab

HERE = Path(__file__).resolve().parent
CITATIONS = {
    'detector': {12}, 'case_sensitive': {19}, 'extra_tokens_prevent_detection': {19},
    'main': {302, 304, 305}, 'picker': {743, 762, 763}, 'observation': {1015, 1032, 1033},
    'entry': {8}, 'delegate': {13, 25}, 'splitter': {38}, 'nonpositive_width': {14, 15},
    'function': {1015, 1025}, 'close_key': {1026}, 'footer_line': {948, 1015},
}
DECLARATIONS = {'go': 241, 'python': 28, 'lua': 226, 'bash': 213, 'hint': 1025, 'wav': 182}


def object_in_answer(text):
    # Ignore prose and embedded source snippets; do not split on backticks in JSON strings.
    for start in re.finditer(r'\{\s*"', text):
        try:
            obj, _ = json.JSONDecoder().raw_decode(text[start.start():])
        except ValueError:
            continue
        if any(isinstance(v, dict) and 'value' in v for v in obj.values()):
            return obj
    return {}


def anchored(text, key):
    obj = object_in_answer(text)
    result = {}
    for name, (value, path, _, _) in key.items():
        def matches(k, v):
            if not isinstance(v, dict) or v.get('path') != path or v.get('line') not in CITATIONS[name]:
                return False
            answer = str(v.get('value', '')).strip()
            if name == 'detector':
                return answer == value or answer.startswith(value + '(')
            if name in ('case_sensitive', 'extra_tokens_prevent_detection'):
                topic = 'case' if name == 'case_sensitive' else 'token|trailing|extra'
                equivalent = 'case-insensitive' if name == 'case_sensitive' else 'do not prevent detection'
                negative = re.match(r'no\b', answer, re.I) or equivalent in answer.casefold()
                return bool(re.search(topic, k, re.I) and negative)
            if name == 'nonpositive_width':
                return k == name and bool(re.match(r'(answer )?unchanged\b', answer, re.I))
            return k == name and bool(re.search(r'(?<!\w)' + re.escape(value) + r'(?!\w)', answer))
        result[name] = any(matches(k, v) for k, v in obj.items())
    return result


def exact_citation(text, task):
    target = DECLARATIONS[task['id']]
    literal = task['group'] == 'literal'
    name = re.search(r'\b' + re.escape(task['query']) + r'\b', text)
    return bool((literal or name) and run_abc.grade(text, dict(task, lines=[target, target])))


def score(series, row, task):
    text = row.get('answer', '') if not row['rc'] else ''
    if series == '0108':
        facts = run.grade(text, task['key'])
        if facts != row['facts']:
            raise ValueError('Inconsistent strict facts')
        original = not row['rc'] and all(facts.values())
        points = anchored(text, task['key'])
        row['points'] = sum(points.values())
        row['missing'] = [k for k, v in points.items() if not v]
        alternate = all(points.values())
    elif series == '0109':
        original = not row['rc'] and run_abc.grade(text, task)
        alternate = not row['rc'] and exact_citation(text, task)
    else:
        grade = run_outline_ab.grade(text, task['expected'])
        if grade != row['score'] or row['lookup_rc'] or any(c['tool'] != 'read' for c in row['calls']):
            raise ValueError('Outline score or route mismatch')
        if len(row['lookup'].encode()) != row['lookup_bytes']:
            raise ValueError('Inconsistent lookup size')
        row['points'] = grade['exact']
        return grade['perfect']
    if row['correct'] != original:
        raise ValueError('Stored grade differs from replay')
    return alternate


def delta(pairs, metric):
    data = [(a[metric], b[metric]) for a, b in pairs if a[metric] is not None and b[metric] is not None]
    if not data:
        return None
    diffs = [b-a for a, b in data]
    ratios = [100*(b-a)/a for a, b in data if a > 0]
    return dict(n=len(data), delta=statistics.median(diffs), wins=sum(d < 0 for d in diffs),
                percent=statistics.median(ratios) if ratios else None)


def report(groups, arms):
    result = {}
    for arm in arms:
        rows = [g[arm] for g in groups]
        result[arm] = dict(n=len(rows), original=sum(r.get('correct', r['checked']) for r in rows),
                           checked=sum(r['checked'] for r in rows), rc=dict(collections.Counter(r['rc'] for r in rows)),
                           idx=sum('idx' in r['calls'] for r in rows), points=sum(r.get('points', 0) for r in rows),
                           misses=[(r.get('rep', r.get('block')), r['task'], r.get('missing'))
                                   for r in rows if not r['checked'] and not r['rc']])
    for pair in (['AB'] if arms == 'AB' else ['AB', 'AC', 'BC']):
        pairs = [(g[pair[0]], g[pair[1]]) for g in groups]
        both = [(a, b) for a, b in pairs if a['checked'] and b['checked']]
        result[pair] = {name: {m: delta(items, m) for m in ('wall_s', *run.USAGE)}
                        for name, items in [('all', pairs), ('both', both)]}
    return result


def audit(path):
    series = path.name[:4]
    tasks_file = {'0108': 'tasks.json', '0109': 'tasks-abc.json', '0110': 'tasks-outline.json'}[series]
    tasks = {t['id']: t for t in json.loads((HERE / tasks_file).read_text())}
    arms = 'ABC' if series == '0109' else 'AB'
    blocks = range(1, 5 if series == '0108' else 3)
    groups = collections.defaultdict(dict)
    for line in path.read_text().splitlines():
        row = json.loads(line)
        block, task = row.get('rep', row.get('block')), row['task']
        arm = row.get('variant', row.get('arm'))
        group = groups[block, task]
        if arm not in arms or arm in group or task not in tasks or block not in blocks:
            raise ValueError('Duplicate or out-of-plan observation')
        if 'agent' in row['calls'] or (arm == 'A' and ('idx' in row['calls'] or row['db_present'])):
            raise ValueError('Unexpected tool or database')
        row['checked'] = score(series, row, tasks[task])
        group[arm] = row
    if any(set(groups[b, t]) != set(arms) for b in blocks for t in tasks):
        raise ValueError('Incomplete schedule')
    if series == '0108':
        return {name: report([g for (b, _), g in groups.items() if (b == 4) == cold], arms)
                for name, cold in [('warm', False), ('cold', True)]}
    data = {'all': report(list(groups.values()), arms)}
    if series == '0110':
        readable = [g for (_, task), g in groups.items() if task != 'lua-medium']
        data['without_conformance'] = report(readable, arms)
        data['both_finished_without_conformance'] = report([g for g in readable if not any(r['rc'] for r in g.values())], arms)
    return data


if __name__ == '__main__':
    for name in sys.argv[1:]:
        print(json.dumps(audit(Path(name)), indent=2))

# EOF: "recheck.py"
