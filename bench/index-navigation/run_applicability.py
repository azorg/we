#!/usr/bin/env python3
# File: "run_applicability.py"
"""Verify QA-0114 source anchors, run CLI probes, or run one paired model block."""

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

from run import SYSTEM, USAGE, digest, events, parse_answer, run

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[1]
REV = '4918aa85dd4b87e5dbeae2c8afad6b2b1abb7812'
TASKS = HERE / 'tasks-applicability.json'
ARMS = {'A': 'read,grep,find,ls', 'B': 'read,grep,find,ls,idx'}
FORMAT = ('Return one JSON object with exactly the named keys. For each key return an object '
          'with value (a short answer in English), path (workspace-relative), and line (a 1-based '
          'integer citing the source). When asked for an exact body span, put the declaration line '
          'in line and the last code line in end (inclusive, no leading comments). '
          'Use specific source citations, not broad ranges. Read only; do not delegate.')
ORDER = ('c01', 'n01', 'd01', 'c02', 'n02', 'd02', 'c03', 'n03', 'd03', 'c04', 'n04', 'd04')
TIMEOUT = 90


def fixture(corpus, ws, linux):
    ws.mkdir()
    if corpus == 'linux':
        lines = (linux / 'Makefile').read_text().splitlines()
        version = [next((ln for ln in lines if ln.startswith(name + ' = ')), '')
                   for name in ('VERSION', 'PATCHLEVEL', 'SUBLEVEL', 'EXTRAVERSION')]
        if [s.partition('=')[2].strip() for s in version] != ['7', '0', '11', '']:
            raise ValueError('Expected Linux 7.0.11')
        paths = sorted(p.relative_to(linux) for p in (linux / 'lib').glob('*.c'))
        paths += list(map(Path, ('lib/math/int_sqrt.c', 'include/linux/bsearch.h', 'include/linux/hex.h')))
        sources = ((p, (linux / p).read_bytes()) for p in paths if (linux / p).is_file() and not (linux / p).is_symlink())
    else:
        blob_list = subprocess.check_output(['git', 'ls-tree', '-rz', REV, '--', 'doc/SPEC',
                                             'internal/cmd', 'internal/idx', 'internal/tools'], cwd=REPO)
        entries = [record.decode().split('\t', 1) for record in blob_list.split(b'\0') if record]
        sources = ((p, subprocess.check_output(['git', 'cat-file', 'blob', meta.split()[2]], cwd=REPO))
                   for meta, path in entries if meta.startswith('100') and
                   ((p := Path(path)).parts[:2] == ('doc', 'SPEC') or (len(p.parts) == 3 and p.suffix == '.go')))
    manifest = []
    for rel, data in sources:
        dst = ws / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        dst.write_bytes(data)
        manifest.append(f'{digest(dst)}\t{rel}')
    return '\n'.join(sorted(manifest)) + '\n'


def verify(tasks, roots):
    count = fragments = 0
    for task in tasks:
        for field, rule in task['key'].items():
            for _, path, lo, hi, *anchors in [rule, *task.get('alternatives', {}).get(field, [])]:
                lines = (roots[task['corpus']] / path).read_text().splitlines()
                slab = lines[lo - 1:hi]
                if not (1 <= lo <= hi <= len(lines)) or not anchors or any(not any(a in line for line in slab) for a in anchors):
                    raise ValueError(f'{task["id"]}/{field}: source anchor mismatch at {path}:{lo}-{hi}')
                if field in task.get('spans', ()) and (anchors[0] not in slab[0] or slab[-1].strip() != '}'):
                    raise ValueError(f'{task["id"]}/{field}: body endpoints differ')
                fragments += len(anchors)
                count += 1
    return dict(tasks=len(tasks), canonical=sum(len(t['key']) for t in tasks), windows=count, fragments=fragments)


def probe(task, ws, idx, env, out):
    field = next(iter(task['key']))
    _, path, lo, hi, *_ = task['key'][field]
    spec = task['probe']
    commands = {'A': ['grep', '-nEH', '--', spec['grep'], path], 'B': idx + spec['idx']}
    observed = {}
    for arm, cmd in commands.items():
        rc, wall, stdout, stderr = run(cmd, ws, env, timeout=12)
        (out / f'{task["id"]}-{arm}.lookup').write_text(stdout + stderr)
        # The baseline only finds the start of the body; targeted reads below
        # verify the endpoints independently for both command routes.
        target = re.escape(path) + ':' + str(lo)
        suffix = rf'-{hi}(?:\\s|:|$)' if arm == 'B' and field in task.get('spans', ()) else r'(?:\s|:|$)'
        hit = rc == 0 and bool(re.search('^' + target + suffix, stdout, re.M))
        observed[arm] = dict(rc=rc, hit=hit, wall_s=round(wall, 4), bytes=len(stdout.encode()))
    result = dict(task=task['id'], source=f'{path}:{lo}-{hi}', lookup=observed)
    print(json.dumps(result), flush=True)
    return all(row['hit'] for row in observed.values())


def save(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n')


def run_model(base, task, arm, ws, env, out):
    rc, wall, stdout, stderr = run(base + ['--tools', ARMS[arm], task['prompt'] + '\n\n' + FORMAT], ws, env, TIMEOUT)
    ev = events(stdout)
    label = task['id'] + '-' + arm
    (out / f'{label}.stderr').write_text(stderr)
    answer = next((e.get('text', '') for e in reversed(ev) if e.get('type') == 'done'), '')
    calls = [e.get('tool', e.get('name')) for e in ev if e.get('type') == 'tool_call']
    usage = next((e for e in reversed(ev) if e.get('type') == 'usage'), {})
    trace = [dict(tool=e.get('tool'), error=e.get('is_error'), ms=e.get('duration_ms'),
                  partial='partial analysis' in e.get('output', '').lower())
             for e in ev if e.get('type') == 'tool_result']
    row = dict(task=task['id'], group=task['group'], variant=arm, rc=rc, wall_s=wall, calls=calls, trace=trace,
               adherence=set(calls) <= set(ARMS[arm].split(',')), json_format=set(parse_answer(answer)) == set(task['key']),
               thinking=any(e.get('kind') == 'thinking' for e in ev), db_present=any(Path(env['WEIDX_CACHE']).rglob('*.db')),
               **{name: usage.get(name) for name in USAGE})
    save(out / f'{label}.answer.json', dict(task=task['id'], answer=answer))
    with (out / 'runs.jsonl').open('a') as f:
        f.write(json.dumps(row) + '\n')
    print(label, rc, round(wall, 2), calls, flush=True)
    if not row['adherence'] or (arm == 'A' and row['db_present']):
        raise ValueError(f'{label}: contaminated arm')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--bin', type=Path, required=True)
    parser.add_argument('--linux', type=Path, default=REPO.parent / 'linux/linux-7.0.11')
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--model', help='Configured offline-capable provider/model; omit for CLI probes only')
    args = parser.parse_args()
    out = args.out.resolve()
    if not out.is_relative_to(REPO / 'dist') or (out.exists() and any(out.iterdir())):
        parser.error('--out must be an empty directory under dist/')
    if args.model and ('/' not in args.model or not all(args.model.split('/', 1))):
        parser.error('--model must be provider/model')
    binary = str(args.bin.resolve(strict=True))
    linux = args.linux.resolve(strict=True)
    out.mkdir(mode=0o700, parents=True, exist_ok=True)
    tasks = {t['id']: t for t in json.loads(TASKS.read_text())}
    if len(tasks) != len(ORDER) or set(tasks) != set(ORDER):
        raise ValueError('Task IDs do not match the fixed schedule')
    with tempfile.TemporaryDirectory(prefix='we-applicability-') as tmp:
        root = Path(tmp)
        roots = {corpus: root / corpus for corpus in ('linux', 'we')}
        manifests = {}
        for corpus, ws in roots.items():
            path = out / f'{corpus}-fixture.tsv'
            rows = fixture(corpus, ws, linux)
            path.write_text(rows)
            manifests[corpus] = dict(files=len(rows.splitlines()), sha256=digest(path))
        checked = verify(tasks.values(), roots)
        schedule = [(key, 'AB' if ((i // 3) + (i % 3)) % 2 == 0 else 'BA') for i, key in enumerate(ORDER)]
        meta = dict(rev=REV, binary_sha256=digest(Path(binary)), script_sha256=digest(Path(__file__)),
                    tasks_sha256=digest(TASKS), manifests=manifests, anchors=checked, schedule=schedule,
                    model=args.model, timeout_s=TIMEOUT, version=subprocess.check_output([binary, '--version'], text=True).strip())
        print(json.dumps(checked), flush=True)
        store = root / 'cache'
        env = dict(os.environ, LC_ALL='C', WEIDX_CACHE=str(store), WE_IDX_ANALYZERS_DIR=str(root / 'no-analyzers'))
        idx = [binary, 'idx']
        base = [binary, 'run', '--mode', 'json', '--no-session', '--no-mcp', '--no-extensions', '--no-skills',
                '--no-prompt-templates', '--no-context-files', '--no-approve', '--thinking', 'off', '--offline',
                '--permission-mode', 'read-all', '--redaction-policy', 'mask', '--max-steps', '8', '--max-tokens', '1536',
                '--system-prompt', SYSTEM]
        if args.model:
            env['WE_PROVIDER'], env['WE_MODEL'] = args.model.split('/', 1)
            base += ['--model', args.model]
            meta.update(flags=base[1:], tools=ARMS, answer_format=FORMAT)
            for corpus, ws in roots.items():
                previews = {}
                for arm, tools in ARMS.items():
                    rc, _, stdout, stderr = run(base + ['--tools', tools, '--preview-request', 'Inspect a source file.'], ws, env, 12)
                    (out / f'{corpus}-{arm}.preview.stderr').write_text(stderr)
                    if rc:
                        raise RuntimeError(f'{corpus}/{arm} preview failed ({rc})')
                    req = json.loads(stdout)
                    save(out / f'{corpus}-{arm}.preview.json', req)
                    previews[arm] = req
                extra = set()
                for arm in ARMS:
                    actual = {t.get('name') or t.get('function', {}).get('name') for t in previews[arm].pop('tools')}
                    expected = set(ARMS[arm].split(','))
                    if actual not in (expected, expected | {'agent'}):
                        raise ValueError(f'Unexpected tool set {corpus}/{arm}: {actual}')
                    extra.add(frozenset(actual - expected))
                if len(extra) != 1 or previews['A'] != previews['B']:
                    raise ValueError(f'{corpus}: previews differ outside allowed tools')
        build_results = {}
        for corpus, ws in roots.items():
            rc, elapsed, stdout, stderr = run(idx + ['build', '--json'], ws, env, 30)
            (out / f'{corpus}-build.json').write_text(stdout)
            (out / f'{corpus}-build.stderr').write_text(stderr)
            check, _, check_out, check_err = run(idx + ['check'], ws, env, 12) if rc == 0 else (None, 0, '', '')
            (out / f'{corpus}-check.txt').write_text(check_out + check_err)
            build_results[corpus] = dict(rc=rc, check=check, wall_s=elapsed,
                                         bytes=sum(p.stat().st_size for p in store.rglob('*') if p.is_file()))
            if rc or check != 0:
                save(out / 'meta.json', dict(meta, builds=build_results))
                raise RuntimeError(f'{corpus}: warm index build/check failed; no substitute scores')
        save(out / 'meta.json', dict(meta, builds=build_results))
        if not args.model:
            if not all([probe(t, roots[t['corpus']], idx, env, out) for t in tasks.values() if 'probe' in t]):
                raise RuntimeError('A lookup missed the known anchor; see local lookup logs')
            return
        warm = root / 'warm'
        store.rename(warm)
        for key, arms in schedule:
            for arm in arms:
                if store.exists():
                    shutil.rmtree(store)
                if arm == 'B':
                    shutil.copytree(warm, store)
                task = tasks[key]
                run_model(base, task, arm, roots[task['corpus']], env, out)


if __name__ == '__main__':
    main()

# EOF: "run_applicability.py"
