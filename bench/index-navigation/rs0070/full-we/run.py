#!/usr/bin/env python3
"""Replay the full-tree we benchmark with isolated profiles and outputs under dist."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import math
import os
from pathlib import Path
import statistics
import subprocess
import sys
import time

REV = '4512bd5827ddc3cf5e2d92123664dbbaa0ad9ffd'
TERMS = ('idxsvc,Provider,RegisterTool,config.Load,index,ReadFile,workspace,provider,'
         'registry,TestExtIndex,sym,refs,grep,find,docs,manual,ERROR,Context,Parse,journal').split(',')

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--repo', type=Path, default=Path(__file__).resolve().parents[4],
                    help='Checkout at the pinned revision (default: harness repository).')
parser.add_argument('--out', type=Path,
                    help='New output directory below the checkout\'s dist/rs-0070/full-we (default: replay there).')
args = parser.parse_args()
repo = args.repo.resolve(strict=True)
track = repo / 'dist/rs-0070/full-we'
out = (args.out if args.out is not None else track / 'replay').resolve()
if track.resolve() != track or track not in out.parents:
    parser.error('--out must be below the canonical dist/rs-0070/full-we directory')
if out.exists():
    parser.error('--out must be a new directory')
binary = repo / 'bin/we'
os.umask(0o077)


def git(*args):
    return subprocess.check_output(['git', '--no-optional-locks', *args], cwd=repo)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def save(name, data):
    (out / name).write_text(json.dumps(data, indent=2, ensure_ascii=False) + '\n')


def now():
    return datetime.now(timezone.utc).isoformat()


assert git('rev-parse', 'HEAD').decode().strip() == REV
build_info = subprocess.check_output(['go', 'version', '-m', str(binary)], text=True, cwd=repo)
assert f'vcs.revision={REV}\n' in build_info
assert not git('status', '--porcelain', '-z', '--untracked-files=all', '--', '*.go', '*.lua'), 'Go/Lua tree changed'
before = sha(git('diff', '--binary', 'HEAD', '--', '.', ':(exclude)agents/STATUS'))
out.mkdir(parents=True, mode=0o700, exist_ok=False)
(out / 'build-info.txt').write_text(build_info)
meta = dict(revision=REV, root='.', binary_sha256=sha(binary.read_bytes()),
            started_utc=now(), terms=TERMS, quota_mib=3072,
            timing='Individual CLI process wall times; OS cache not flushed.',
            profiles={}, assertions={})


def profile(name, ids):
    base = out / name
    base.mkdir()
    home, agent, store = (base / p for p in ('home', 'agent', 'store'))
    for path in (home, agent, store):
        path.mkdir()
    files = {}
    for provider in ids:
        rel = Path('extensions') / f'index-{provider}'
        dest = agent / 'ext' / rel.name
        dest.mkdir(parents=True)
        files[provider] = {}
        for name in ('manifest.yaml', 'main.lua', 'store.lua'):
            path = rel / name
            data = (repo / path).read_bytes()
            assert data == git('show', f'{REV}:{path.as_posix()}')
            (dest / name).write_bytes(data)
            files[provider][name] = sha(data)
    env = dict(PATH=os.environ['PATH'], HOME=str(home), LC_ALL='C', TZ='UTC',
               XDG_CONFIG_HOME=str(home / 'config'), XDG_CACHE_HOME=str(home / 'cache'),
               XDG_DATA_HOME=str(home / 'data'), XDG_STATE_HOME=str(home / 'state'),
               WE_AGENT_DIR=str(agent), WE_MANAGED_POLICY=str(agent / 'managed.yaml'),
               WEIDX_STORE_DIR=str(store.resolve(strict=True)), WEIDX_QUOTA_MB='3072', WE_OFFLINE='1')
    meta['profiles'][base.name] = dict(providers=files, store=store.relative_to(out).as_posix())
    return base, env


def payload(response):
    return response.get('records') or []


def call(base, env, label, *args):
    argv = [str(binary), 'idx', *args, '--root', str(repo), '--json']
    with (base / 'commands.jsonl').open('a') as log:
        start = time.monotonic_ns()
        try:
            proc = subprocess.run(argv, cwd=repo, env=env, capture_output=True, text=True, timeout=120)
        except subprocess.TimeoutExpired:
            log.write(json.dumps(dict(label=label, argv=argv, timeout_s=120)) + '\n')
            return None, {}, (time.monotonic_ns() - start) / 1e6
        ms = (time.monotonic_ns() - start) / 1e6
        try:
            response = json.loads(proc.stdout)
        except ValueError:
            response = {}
        event = dict(label=label, argv=argv, rc=proc.returncode, wall_ms=ms,
                     stderr=proc.stderr, response=response)
        if not response:
            event['stdout'] = proc.stdout
        log.write(json.dumps(event, ensure_ascii=False) + '\n')
        return proc.returncode, response, ms


def inventory(base):
    store = base / 'store'
    files = []
    for p in sorted(store.rglob('*')):
        if p.is_file():
            rel = p.relative_to(store)
            assert len(rel.parts) == 2 and rel.parts[0] == sha(os.fsencode(repo))[:16]
            assert '.sqlite' in p.name
            files.append(dict(path=rel.name, bytes=p.stat().st_size, sha256=sha(p.read_bytes())))
    return dict(bytes=sum(f['bytes'] for f in files), files=files)


def sym_rows(r):
    return [[x['path'], x['start'], x['end'], x.get('name', ''), x.get('owner', '')] for x in payload(r)]


def series_ms(times):
    times = sorted(times)
    return dict(n=len(times), min=times[0], median=statistics.median(times),
                p95=times[math.ceil(.95 * len(times)) - 1], max=times[-1])


qa, env = profile('go-lua-docs', ('go', 'lua', 'docs'))
for args in [('check',), ('build',), ('check',), ('stats',),
             ('sym', 'registerIndexTool'), ('search', 'index provider'),
             ('file', 'internal/idxsvc/registry.go'), ('refs', 'idxsvc'),
             ('map', 'cmd'), ('docs', 'manual'), ('export',)]:
    label = 'before-build' if args == ('check',) and not (qa / 'commands.jsonl').exists() else 'qa-' + args[0]
    call(qa, env, label, *args, '--limit', '20')
series = [call(qa, env, f'p95-{i:02}', 'search', term, '--limit', '20') for i, term in enumerate(TERMS, 1)]
valid_times = [ms for rc, r, ms in series if r.get('status') == 'complete' and rc == (0 if payload(r) else 1)]
meta['profiles'][qa.name]['search_latency_ms'] = series_ms(valid_times) if valid_times else None
meta['profiles'][qa.name]['search_exit_codes'] = [rc for rc, r, ms in series]
meta['assertions']['qa-20-complete-searches'] = len(valid_times) == len(TERMS) == 20
meta['profiles'][qa.name]['persisted'] = inventory(qa)
save('summary.json', meta)

code, env = profile('go-lua-only', ('go', 'lua'))
for label, args in [('before-build', ('check',)), ('build', ('build',)), ('stats', ('stats',))]:
    call(code, env, label, *args)
meta['profiles'][code.name]['persisted_after_build'] = inventory(code)
outline = [x for x in json.loads((repo / 'bench/index-navigation/tasks-outline.json').read_text()) if x['lang'] in ('Go', 'Lua')]
assertions = meta['assertions']
for i in range(1, 6):
    rc, r, _ = call(code, env, f'check-{i}', 'check')
    assertions[f'check-{i}'] = rc == 0 and not r.get('partial') and {
        p['id']: (p.get('status'), p.get('state')) for p in r.get('providers', [])
    } == {'go': ('complete', 'fresh'), 'lua': ('complete', 'fresh')}
    for task in outline:
        label = f'outline-{task["id"]}-{i}'
        rc, r, _ = call(code, env, label, 'file', task['file'], '--provider', task['lang'].lower(), '--limit', '500')
        actual = {x['name']: [x['start'], x['end']] for x in payload(r) if x.get('kind') == 'func'}
        assertions[label] = rc == 0 and not r.get('partial') and actual == task['expected']
    for lang, query, path, owner, span in (
        ('go', 'Run', 'internal/idxsvc/execute.go', 'Registry', [105, 107]),
        ('lua', 'search_records', 'extensions/index-lua/store.lua', 'M', [225, 229]),
    ):
        label = f'sym-{lang}-{i}'
        rc, r, _ = call(code, env, label, 'sym', query, '--provider', lang, '--language', lang,
                        '--path', path, '--limit', '500')
        rows = sym_rows(r)
        selected = [x for x in rows if (x[0], x[3], x[4]) == (path, query, owner)]
        assertions[label] = rc == 0 and not r.get('partial') and selected == [[path, *span, query, owner]]
        meta.setdefault('owner_matches', {})[label] = dict(returned=len(rows), same_name=sum(x[3] == query for x in rows),
                                                          same_name_same_owner=sum(x[3:] == [query, owner] for x in rows),
                                                          selected=selected)
        label = f'sym-outline-{lang}-{i}'
        rc, r, _ = call(code, env, label, 'file', path, '--provider', lang, '--limit', '500')
        assertions[label] = rc == 0 and [x for x in sym_rows(r) if x[3:] == [query, owner]] == selected and bool(selected)
# Reconstruct the four function outlines from exact-name sym lookups as well.
for task in outline:
    lang, path = task['lang'].lower(), task['file']
    for name, span in task['expected'].items():
        label = f'sym-outline-member-{task["id"]}-{name}'
        rc, r, _ = call(code, env, label, 'sym', name, '--provider', lang, '--language', lang,
                        '--path', path, '--limit', '500')
        matched = [x for x in sym_rows(r) if x[0] == path and x[3] == name]
        assertions[label] = rc == 0 and r.get('status') == 'complete' and len(matched) == 1 and matched[0][1:3] == span
for lang, qualified in [('go', 'Registry.Run'), ('lua', 'M.search_records')]:
    rc, r, _ = call(code, env, f'qualified-{lang}', 'sym', qualified, '--provider', lang, '--limit', '500')
    meta.setdefault('qualified', {})[lang] = dict(rc=rc, hits=len(payload(r)))
meta['profiles'][code.name]['persisted'] = inventory(code)
meta['tracked_diff_unchanged_excluding_coord_status'] = before == sha(git('diff', '--binary', 'HEAD', '--', '.', ':(exclude)agents/STATUS'))
meta['go_lua_tree_clean'] = not git('status', '--porcelain', '-z', '--untracked-files=all', '--', '*.go', '*.lua')
meta['finished_utc'] = now()
save('summary.json', meta)
sys.exit(0 if all(assertions.values()) and meta['tracked_diff_unchanged_excluding_coord_status'] and meta['go_lua_tree_clean'] else 1)
