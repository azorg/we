#!/usr/bin/env python3
# File: "preflight.py"

"""Stage frozen RS-0074 inputs, check controls, or grade a saved answer. Offline only."""

import argparse
from collections import Counter
from copy import deepcopy
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tarfile


PACK = Path(__file__).resolve().parent
REPO = PACK.parents[2]


def require(condition, message):
    if not condition:
        raise ValueError(message)


def unique_object(pairs):
    obj = dict(pairs)
    require(len(obj) == len(pairs), 'Duplicate JSON key')
    return obj


def reject_constant(_value):
    raise ValueError('Non-JSON numeric constant')


def parse(data):
    return json.loads(data.decode('utf-8'), object_pairs_hook=unique_object,
                      parse_constant=reject_constant)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def emit(obj):
    return json.dumps(obj, ensure_ascii=False, indent=2, sort_keys=True) + '\n'


def lines(data):
    return data.decode('utf-8').split('\n')[:data.count(b'\n') + int(not data.endswith(b'\n'))]


def source_inputs(tasks, freeze, archive):
    files = {repo: set() for repo in ('we', 'linux')}
    for task in tasks:
        files[task['repo']].update(task['scope'])
    corpus = {}
    require(files.keys() == freeze['files'].keys(), 'Unexpected repository labels')
    for repo, paths in files.items():
        require(paths == freeze['files'][repo].keys(), f'Scope differs for {repo}')
        for path in paths:
            p = Path(path)
            require(not p.is_absolute() and p.as_posix() == path and
                    '..' not in p.parts and all(not item.startswith('.') for item in p.parts),
                    'Invalid corpus path')
    for path in sorted(files['we']):
        corpus['we', path] = subprocess.check_output(
            ['git', 'show', f"{freeze['we_revision']}:{path}"], cwd=REPO,
            env={**os.environ, 'GIT_NO_LAZY_FETCH': '1', 'GIT_ALLOW_PROTOCOL': ''})
    with archive.open('rb') as raw:
        sha = hashlib.sha256()
        for chunk in iter(lambda: raw.read(1024 * 1024), b''):
            sha.update(chunk)
        require(sha.hexdigest() == freeze['linux_archive_sha256'], 'Linux archive digest differs')
        raw.seek(0)
        prefix = f"linux-{freeze['linux_release']}/"
        needed = {prefix + path for path in files['linux'] | {'Makefile'}}
        with tarfile.open(fileobj=raw, mode='r|xz') as tar:
            for member in tar:
                if member.name not in needed:
                    continue
                require(member.isfile() and member.size <= 1024 * 1024, 'Invalid Linux member')
                with tar.extractfile(member) as src:
                    corpus['linux', member.name[len(prefix):]] = src.read()
                needed.remove(member.name)
                if not needed:
                    break
        require(not needed, 'Required Linux members missing')
        version = freeze['linux_release'].split('.')
        makefile = lines(corpus.pop(('linux', 'Makefile')))
        require(all(f'{key} = {val}' in makefile[:8] for key, val in
                    zip(('VERSION', 'PATCHLEVEL', 'SUBLEVEL'), version)), 'Linux version differs')
    for (repo, path), data in corpus.items():
        require(digest(data) == freeze['files'][repo][path], f'Source digest differs: {repo}/{path}')
    return corpus


def matching_value(got, want):
    if type(got) is not type(want):
        return False
    if isinstance(want, str):
        return ' '.join(got.split()) == ' '.join(want.split())
    if isinstance(want, list):
        return len(got) == len(want) and all(matching_value(a, b) for a, b in zip(got, want))
    return got == want


def grade(data, key, task, freeze, budget):
    try:
        require(len(data) <= budget['answer_bytes'], 'Oversized answer')
        obj = parse(data)
        require(type(obj) is dict, 'Expected a JSON object')
    except (ValueError, RecursionError):
        return {'format': False, 'values': 0, 'citations': 0, 'grounded': 0,
                'fields': len(key), 'full': False}
    counts = freeze['line_counts'][task['repo']]
    valid_format = obj.keys() == key.keys()
    values = citations = grounded = 0
    for name, expect in key.items():
        field = obj.get(name)
        if type(field) is not dict or field.keys() != {'value', 'cite'}:
            valid_format = False
            continue
        correct = matching_value(field['value'], expect['value'])
        values += correct
        cite = field['cite']
        valid = cite is None or (type(cite) is dict and cite.keys() == {'path', 'start', 'end'} and
                                 type(cite['path']) is str and type(cite['start']) is int and
                                 type(cite['end']) is int)
        valid_format &= valid
        supported = bool(valid and cite and cite['path'] in task['scope'] and
                         1 <= cite['start'] <= cite['end'] <= counts[cite['path']] and
                         cite['end'] - cite['start'] + 1 <= budget['citation_lines'] and
                         any(cite['path'] == p and cite['start'] <= lo <= hi <= cite['end']
                             for p, lo, hi in expect['anchors']))
        citations += supported
        grounded += correct and supported
    return {'format': valid_format, 'values': values, 'citations': citations,
            'grounded': grounded, 'fields': len(key), 'full': valid_format and grounded == len(key)}


def verify_controls(task, key, mutants, freeze, budget, corpus):
    def evaluate(obj):
        return grade(emit(obj).encode(), key, task, freeze, budget)

    answer = {}
    for name, field in key.items():
        require(field['anchors'] and field['why'], 'Unjustified key entry')
        for p, lo, hi in field['anchors']:
            require(p in task['scope'] and 1 <= lo <= hi <= len(lines(corpus[task['repo'], p]))
                    and hi - lo + 1 <= budget['citation_lines'], 'Invalid key anchor')
        p, lo, hi = field['anchors'][0]
        answer[name] = {'value': field['value'], 'cite': {'path': p, 'start': lo, 'end': hi}}
    n = len(key)
    require(evaluate(answer) == {'format': True, 'values': n, 'citations': n,
                                 'grounded': n, 'fields': n, 'full': True}, 'Positive control rejected')
    syntax = [b'not JSON', b'[]', b'{"x":1,"x":1}', b'{"x":NaN}']
    require(all(not grade(data, key, task, freeze, budget)['format'] for data in syntax),
            'Invalid JSON passed')
    name = next(iter(answer))
    missing = deepcopy(answer)
    del missing[name]
    require(not evaluate(missing)['format'] and not evaluate(missing)['full'], 'Missing field passed')
    uncited = {k: {'value': v['value'], 'cite': None} for k, v in answer.items()}
    result = evaluate(uncited)
    require(result['format'] and result['values'] == n and result['grounded'] == 0 and
            not result['full'], 'Answer with no source evidence passed')
    broad = deepcopy(answer)
    broad[name]['cite']['start'] = 1
    broad[name]['cite']['end'] = max(budget['citation_lines'] + 1, broad[name]['cite']['end'])
    require(evaluate(broad)['values'] == n and evaluate(broad)['grounded'] == n - 1 and
            not evaluate(broad)['full'], 'Overbroad citation passed')
    require({mutant['kind'] for mutant in mutants} == {'value', 'citation'}, 'Missing targeted control')
    for mutant in mutants:
        changed = deepcopy(answer)
        item = changed[mutant['field']]
        kind = mutant['kind']
        item['value' if kind == 'value' else 'cite'] = mutant['replacement']
        if kind == 'citation':
            c = item['cite']
            require(c['path'] in task['scope'] and 1 <= c['start'] <= c['end'] <=
                    len(lines(corpus[task['repo'], c['path']])) and
                    c['end'] - c['start'] + 1 <= budget['citation_lines'], 'Unrealistic citation control')
        result = evaluate(changed)
        require(result['format'] and result['grounded'] == n - 1 and not result['full'] and
                result['values'] == n - (kind == 'value') and
                result['citations'] == n - (kind == 'citation'), f"Negative control passed: {task['id']}")
    return 7 + len(mutants)


def verification(pack, keys, freeze, archive):
    tasks, budget = pack['tasks'], pack['budgets']
    ids = {task['id'] for task in tasks}
    require(len(ids) == 8 and ids == keys['keys'].keys() == keys['controls'].keys(), 'Task IDs differ')
    counts = Counter(task['language'] for task in tasks)
    require(counts == dict.fromkeys(('go', 'lua', 'c', 'rust'), 2), 'Unbalanced language set')
    corpus = source_inputs(tasks, freeze, archive)
    for (repo, path), data in corpus.items():
        require(len(lines(data)) == freeze['line_counts'][repo][path], f'Line count differs: {path}')
    coverage = []
    for task in tasks:
        ident, repo = task['id'], task['repo']
        key = keys['keys'][ident]
        source_lines = sum(freeze['line_counts'][repo][p] for p in task['scope'])
        require(source_lines > budget['source_lines_total'], 'Entire scope fits the source-line budget')
        anchor_files = {p for field in key.values() for p, _, _ in field['anchors']}
        require(len(anchor_files) >= 2, 'Keys do not require multi-file evidence')
        witness = {(p, i) for field in key.values() for p, lo, hi in field['anchors'][:1]
                   for i in range(lo, hi + 1)}
        witness_bytes = sum(len(lines(corpus[repo, p])[i - 1].encode('utf-8')) + 1 for p, i in witness)
        require(len(witness) <= budget['source_lines_total'] and
                witness_bytes <= budget['reply_bytes_total'], 'Anchor text alone exceeds budget')
        negative = verify_controls(task, key, keys['controls'][ident], freeze, budget, corpus)
        coverage.append({'id': ident, 'files': len(task['scope']), 'anchor_files': len(anchor_files),
                         'source_lines': source_lines, 'anchor_lines': len(witness),
                         'fields': len(key), 'negative_controls': negative})
    return corpus, coverage


def stage(out, task, instruction, budget, corpus):
    out.mkdir(mode=0o700)
    for path in task['scope']:
        dst = out / 'corpus' / path
        dst.parent.mkdir(parents=True, exist_ok=True)
        dst.write_bytes(corpus[task['repo'], path])
        dst.chmod(0o444)
    (out / 'prompt.txt').write_text(instruction + '\n\n' + task['prompt'] + '\n', encoding='utf-8')
    (out / 'budget.json').write_text(emit(budget), encoding='utf-8')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    modes = parser.add_subparsers(dest='mode', required=True)
    check = modes.add_parser('check')
    prepare = modes.add_parser('stage')
    for sub in (check, prepare):
        sub.add_argument('--linux-archive', required=True, type=Path)
    prepare.add_argument('task')
    prepare.add_argument('out', type=Path)
    score = modes.add_parser('grade')
    score.add_argument('task')
    score.add_argument('answer', type=Path)
    args = parser.parse_args()
    freeze_bytes = (PACK / 'freeze.json').read_bytes()
    freeze = parse(freeze_bytes)
    require(freeze['schema'] == 1, 'Unsupported freeze schema')
    inputs = {}
    for name in ('README.md', 'tasks.json', 'keys.json', 'preflight.py'):
        inputs[name] = (PACK / name).read_bytes()
        require(digest(inputs[name]) == freeze['pack_sha256'][name], f'Pack digest differs: {name}')
    pack, keys = (parse(inputs[name]) for name in ('tasks.json', 'keys.json'))
    require(pack['schema'] == keys['schema'] == 1, 'Unsupported task or key schema')
    budget = pack['budgets']
    if args.mode in ('stage', 'grade'):
        task = next((t for t in pack['tasks'] if t['id'] == args.task), None)
        require(task is not None, 'Unknown task')
    if args.mode == 'grade':
        with args.answer.open('rb') as answer:
            result = grade(answer.read(budget['answer_bytes'] + 1), keys['keys'][args.task],
                           task, freeze, budget)
        print(emit(result), end='')
        return 0 if result['full'] else 1
    corpus, coverage = verification(pack, keys, freeze, args.linux_archive)
    if args.mode == 'stage':
        require(not args.out.resolve().is_relative_to(REPO), 'Stage outside the repository')
        stage(args.out, task, pack['instruction'], budget, corpus)
    else:
        evidence = {'study': 'RS-0074', 'phase': 'offline preflight', 'we_revision': freeze['we_revision'],
                    'linux_release': freeze['linux_release'], 'freeze_sha256': digest(freeze_bytes),
                    'unique_source_files_verified': len(corpus), 'budgets': budget, 'tasks': coverage,
                    'fields': sum(row['fields'] for row in coverage),
                    'positive_controls_passed': len(coverage),
                    'negative_controls_rejected': sum(row['negative_controls'] for row in coverage),
                    'model_calls': 0, 'agent_attempts': 0, 'navigation_arms_run': 0,
                    'live_budget_and_isolation': 'not exercised'}
        print(emit(evidence), end='')
    return 0


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except (ValueError, OSError, tarfile.TarError, subprocess.CalledProcessError) as error:
        raise SystemExit(f'Preflight error: {error}') from None

# EOF: "preflight.py"
