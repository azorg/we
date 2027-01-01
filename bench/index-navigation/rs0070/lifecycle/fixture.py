#!/usr/bin/env python3
"""Check the index lifecycle on a generated, disposable four-language corpus."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile
import time

repo = Path(__file__).resolve().parents[4]
binary = repo / 'bin/we-rs0070-lifecycle'
base = (repo / 'dist/rs-0070/lifecycle').resolve()
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--out', type=Path, default=base / 'fixture/fixture.jsonl')
evidence = parser.parse_args().out.resolve()
if base not in evidence.parents:
    parser.error('Output must be under dist/rs-0070/lifecycle')
os.umask(0o077)
evidence.parent.mkdir(parents=True, exist_ok=True)
failures = 0
languages = {'go': 'go', 'lua': 'lua', 'c': 'c-family', 'rs': 'rust'}


def log(**event):
    print(json.dumps(event, sort_keys=True), file=out, flush=True)


def expect(label, ok, actual=None):
    global failures
    failures += not ok
    log(type='assert', label=label, passed=bool(ok), actual=actual)
    if not ok:
        print(f'FAIL {label}: {actual!r}')


def mkdir(path):
    path.mkdir(mode=0o700, parents=True, exist_ok=True)
    return path


def profile(name, providers=(), quota=64):
    base = mkdir(work / name)
    home, agent = mkdir(base / 'home'), mkdir(base / 'agent')
    for provider in providers:
        src = repo / 'extensions' / f'index-{provider}'
        shutil.copytree(src, mkdir(agent / 'ext') / src.name)
    env = {k: os.environ[k] for k in ('PATH', 'LANG', 'LC_ALL', 'GOMAXPROCS') if k in os.environ}
    env.update(HOME=str(home), XDG_CONFIG_HOME=str(home / 'config'),
               XDG_CACHE_HOME=str(home / 'cache'), XDG_DATA_HOME=str(home / 'data'),
               WE_AGENT_DIR=str(agent), WE_MANAGED_POLICY=str(agent / 'managed.yaml'),
               WEIDX_STORE_DIR=str(base / 'store'), WEIDX_QUOTA_MB=str(quota), WE_OFFLINE='1')
    return env


def call(label, env, *args, stdin=''):
    argv = [str(binary), 'idx', *args, '--root', str(root)]
    start = time.monotonic_ns()
    p = subprocess.run(argv, cwd=root, env=env, input=stdin, capture_output=True,
                       text=True, timeout=90)
    log(type='command', label=label, argv=argv, cwd=str(root), env=env, stdin=stdin,
        rc=p.returncode, stdout=p.stdout, stderr=p.stderr,
        wall_ms=(time.monotonic_ns() - start) / 1e6)
    return p


def cli(label, env, *args):
    p = call(label, env, *args, '--json')
    return p, json.loads(p.stdout) if p.stdout.strip() else {}


def mcp(label, env, items):
    init = {'id': 1, 'method': 'initialize', 'params': {'protocolVersion': '2025-03-26'}}
    ready = {'method': 'notifications/initialized'}
    requests = [init, ready, {'id': 2, 'method': 'tools/list'}]
    requests.extend({'id': i, 'method': 'tools/call', 'params': {'name': tool, 'arguments': args}}
                    for i, (tool, args) in enumerate(items, 3))
    p = call(label, env, 'mcp', stdin=''.join(json.dumps(dict(r, jsonrpc='2.0')) + '\n' for r in requests))
    objs = {r['id']: r for line in p.stdout.splitlines() if (r := json.loads(line))}
    r1 = objs.get(1, {}).get('result', {})
    tools = {x['name'] for x in objs.get(2, {}).get('result', {}).get('tools', [])}
    expect(label + '.protocol', p.returncode == 0 and not p.stderr
           and r1.get('protocolVersion') == '2025-03-26'
           and r1.get('serverInfo', {}).get('name') == 'we-idx'
           and tools == {'search', 'symbol', 'refs', 'file', 'map', 'docs', 'stats'}
           and len(objs) == 2 + len(items), list(objs))
    return [objs.get(i, {}).get('result', {}) for i in range(3, 3 + len(items))]


def mtext(result):
    return '\n'.join(x['text'] for x in result.get('content', []) if x['type'] == 'text')


def content(ext, name):
    return {'go': f'package fixture\n\nfunc {name}() {{}}\n',
            'lua': f'function {name}()\nend\n',
            'c': f'int {name}(void) {{\n    return 1;\n}}\n',
            'rs': f'pub fn {name}() {{\n}}\n'}[ext]


def snapshot(path):
    info = path.stat()
    return {'size': info.st_size, 'mtime_ns': info.st_mtime_ns,
            'sha256': hashlib.sha256(path.read_bytes()).hexdigest()}


def store_files(env):
    base = Path(env['WEIDX_STORE_DIR'])
    return {str(p.relative_to(base)): p.stat().st_size for p in sorted(base.rglob('*')) if p.is_file()}


def freshness(label, env, changed=(), before_build=False, files=None):
    state = {p: ('missing' if before_build else 'stale' if p in changed else 'fresh')
             for p in languages.values()}
    for action in ('check', 'stats'):
        p, d = cli(label + '.' + action, env, action)
        actual = {x['id']: (x['state'], x['status']) for x in d.get('providers', [])}
        expected_rc = int(action == 'check' and (bool(changed) or before_build))
        expect(label + '.' + action, p.returncode == expected_rc and not p.stderr
               and not d.get('partial') and actual == {k: (s, 'complete') for k, s in state.items()}
               and (action != 'check' or bool(d.get('stale')) == bool(expected_rc))
               and (files is None or d.get('files') == files),
               {'rc': p.returncode, 'providers': actual, 'files': d.get('files')})
    log(type='store', label=label, files=store_files(env))


def symbol(label, env, provider, name, path=None, *, mcp_first=False):
    def cli_symbol():
        return cli(label + '.cli', env, 'sym', name, '--provider', provider)
    def mcp_symbol():
        return mcp(label + '.mcp', env, [('symbol', {'name': name, 'provider': provider})])[0]
    if mcp_first:
        m = mcp_symbol()
        p, j = cli_symbol()
    else:
        p, j = cli_symbol()
        m = mcp_symbol()
    recs = j.get('records') or []
    # Derive the declaration line from the fixture, not from the index.
    decl = next((i for i, line in enumerate((root / path).read_text().splitlines(), 1)
                 if name + '(' in line), 0) if path else 0
    got = [(r.get('path'), r.get('name'), r.get('provider'), r.get('start'), r.get('end')) for r in recs]
    expect(label + '.anchor', p.returncode == (0 if path else 1) and not p.stderr
           and j.get('status') == 'complete' and not j.get('truncated')
           and (len(got) == 1 and got[0][:4] == (path, name, provider, decl)
                and decl <= got[0][4] <= len((root / path).read_text().splitlines()) if path else not got), got)
    # CLI uses rc=1 for no matches; MCP intentionally returns successful empty text.
    locations = [f"{r['path']}:{r['start']}-{r['end']}" for r in recs]
    expect(label + '.parity', m.get('isError') is False
           and (mtext(m).splitlines() == locations if path else mtext(m).strip() in ('', 'no matches')),
           {'mcp': m, 'locations': locations})


def build(label, env):
    p, j = cli(label, env, 'build')
    expect(label, p.returncode == 0 and not p.stderr and not j.get('partial')
           and {s['id']: s['status'] for s in j.get('providers', [])} == {x: 'complete' for x in languages.values()}, j)


def sqlite_snapshot(env):
    matches = list(Path(env['WEIDX_STORE_DIR']).rglob('go.sqlite'))
    if len(matches) != 1:
        return {'db_count': len(matches)}
    path = matches[0]
    with sqlite3.connect(path.as_uri() + '?mode=ro', uri=True) as db:
        return {table: db.execute(f'SELECT * FROM {table} ORDER BY rowid').fetchall()
                for table in ('meta', 'files', 'records')}


with evidence.open('x', encoding='utf-8') as out, tempfile.TemporaryDirectory(prefix='rs0070-lifecycle-') as td:
    work = Path(td)
    root = mkdir(work / 'workspace')
    env = profile('main', languages.values())
    for ext in languages:
        (root / f'base.{ext}').write_text(content(ext, f'old_{ext}'))
    freshness('initial', env, before_build=True, files=0)
    build('cold_build', env)
    freshness('clean', env, files=4)
    for ext, provider in languages.items():
        rel = f'base.{ext}'
        path = root / rel
        symbol(f'{ext}.baseline', env, provider, f'old_{ext}', rel)
        st, before = path.stat(), snapshot(path)
        path.write_text(content(ext, f'new_{ext}'))
        os.utime(path, ns=(st.st_atime_ns, st.st_mtime_ns))
        after = snapshot(path)
        expect(f'{ext}.same_metadata', before['size'] == after['size'] and before['mtime_ns'] == after['mtime_ns']
               and before['sha256'] != after['sha256'], [before, after])
        freshness(f'{ext}.same_metadata.stale', env, [provider], files=4)
        symbol(f'{ext}.same_metadata.new', env, provider, f'new_{ext}', rel, mcp_first=ext in ('lua', 'rs'))
        symbol(f'{ext}.same_metadata.old', env, provider, f'old_{ext}')
        freshness(f'{ext}.same_metadata.fresh', env, files=4)

    (root / 'base.lua').write_text('\n' + content('lua', 'ordinary_lua'))
    freshness('ordinary.stale', env, ['lua'], files=4)
    symbol('ordinary.new', env, 'lua', 'ordinary_lua', 'base.lua', mcp_first=True)
    symbol('ordinary.old', env, 'lua', 'new_lua')
    freshness('ordinary.fresh', env, files=4)

    (root / 'extra.c').write_text(content('c', 'added_c'))
    freshness('add.stale', env, ['c-family'], files=4)
    symbol('add.new', env, 'c-family', 'added_c', 'extra.c')
    freshness('add.fresh', env, files=5)
    (root / 'extra.c').unlink()
    freshness('delete.stale', env, ['c-family'], files=5)
    symbol('delete.old', env, 'c-family', 'added_c')
    freshness('delete.fresh', env, files=4)

    (root / 'base.rs').rename(root / 'moved.rs')
    freshness('rename.stale', env, ['rust'], files=4)
    symbol('rename.new', env, 'rust', 'new_rs', 'moved.rs', mcp_first=True)
    p, j = cli('rename.old_file', env, 'file', 'base.rs')
    expect('rename.old_file', p.returncode == 1 and j.get('status') == 'complete' and not j.get('records'), j)
    freshness('rename.fresh', env, files=4)

    for i in range(3):
        (root / 'base.go').write_text('\n' * i + content('go', f'repeat_{i}'))
        freshness(f'repeat{i}.stale', env, ['go'], files=4)
        symbol(f'repeat{i}.new', env, 'go', f'repeat_{i}', 'base.go', mcp_first=i == 1)
        symbol(f'repeat{i}.old', env, 'go', f'repeat_{i - 1}' if i else 'new_go')
        freshness(f'repeat{i}.fresh', env, files=4)

    clean = profile('clean_rebuild', languages.values())
    build('clean_rebuild', clean)
    inc_p, incremental = cli('export.incremental', env, 'export')
    clean_p, rebuilt = cli('export.rebuilt', clean, 'export')
    def exported(d):
        return {v['id']: v['items'] for v in d.get('providers', []) if v['status'] == 'complete'}
    inc_items, clean_items = exported(incremental), exported(rebuilt)
    expect('export.clean_equivalence', inc_p.returncode == clean_p.returncode == 0
           and not inc_p.stderr and not clean_p.stderr and not incremental.get('partial') and not rebuilt.get('partial')
           and not incremental.get('truncated') and not rebuilt.get('truncated')
           and set(inc_items) == set(languages.values()) and inc_items == clean_items
           and all(len(items) == 1 for items in inc_items.values()),
           {'incremental': inc_items, 'rebuilt': clean_items})

    queries = [('search', 'repeat_', {'query': 'repeat_'}), ('refs', 'repeat_2', {'name': 'repeat_2'}),
               ('file', 'moved.rs', {'path': 'moved.rs'}), ('stats', '', {})]
    replies = mcp('warm.parity.mcp', env, [(a, params) for a, _, params in queries])
    for (a, term, _), reply in zip(queries, replies, strict=True):
        p = call(f'warm.parity.{a}.cli', env, a, *([term] if term else []))
        expect(f'warm.parity.{a}', p.returncode == 0 and not p.stderr and reply.get('isError') is False
               and p.stdout.strip() == mtext(reply).strip(), {'cli': p.stdout, 'mcp': mtext(reply)})
    ref = subprocess.run(['grep', '-nH', '-F', '--', 'repeat_2', 'base.go', 'base.lua', 'base.c', 'moved.rs'],
                         cwd=root, capture_output=True, text=True, check=True)
    grep_locations = [':'.join(s.split(':', 2)[:2]) for s in ref.stdout.splitlines()]
    expect('warm.refs.grep', grep_locations == mtext(replies[1]).splitlines(),
           {'argv': ref.args, 'stdout': ref.stdout, 'mcp': mtext(replies[1])})

    none = profile('no_provider')
    for action, args in [('build', ()), ('check', ()), ('stats', ()), ('sym', ('repeat_2',))]:
        p, _ = cli('none.' + action, none, action, *args)
        expect('none.' + action, p.returncode == 1 and not p.stdout and 'no index provider available' in p.stderr, p.stderr)
    m = mcp('none.mcp', none, [('symbol', {'name': 'repeat_2'}), ('stats', {})])
    expect('none.mcp.fail_closed', all(r.get('isError') is True and 'no index provider available' in mtext(r) for r in m), m)
    expect('none.store_absent', not Path(none['WEIDX_STORE_DIR']).exists())

    q = dict(env, WEIDX_QUOTA_MB='1')
    before = sqlite_snapshot(q)
    log(type='quota_baseline', snapshot=before, store=store_files(q))
    quota_src = root / 'oversized_index.go'
    # Make prospective SQL records exceed one MiB without hitting the broker file size cap.
    quota_src.write_text('package fixture\n\n' + ''.join(f'func QuotaProbe{i:05d}_{"z" * 180}() {{}}\n' for i in range(6000)))
    log(type='quota_source', **snapshot(quota_src))
    freshness('quota.stale', q, ['go'], files=4)
    def quota_snapshot(stage):
        snap = sqlite_snapshot(q)
        log(type='quota_snapshot', stage=stage, snapshot=snap, store=store_files(q), matches_ready=(snap == before))
        return snap

    p, _ = cli('quota.build', q, 'build', '--provider', 'go')
    expect('quota.build.fail_closed', p.returncode == 1 and not p.stdout and 'quota' in p.stderr.lower(), p.stderr)
    after_build = quota_snapshot('after_build')
    expect('quota.first_batch_rollback', all(after_build.get(k) == before.get(k) for k in ('files', 'records'))
           and 'records' in before)
    expect('quota.first_snapshot_preserved', after_build == before,
           {'before_state': dict(before.get('meta', [])).get('state'),
            'after_state': dict(after_build.get('meta', [])).get('state')})
    p, _ = cli('quota.sym', q, 'sym', 'repeat_2', '--provider', 'go')
    expect('quota.sym.fail_closed', p.returncode == 1 and not p.stdout and 'quota' in p.stderr.lower(), p.stderr)
    quota_snapshot('after_sym')
    m = mcp('quota.mcp', q, [('symbol', {'name': 'repeat_2', 'provider': 'go'})])[0]
    expect('quota.mcp.fail_closed', m.get('isError') is True and 'quota' in mtext(m).lower()
           and 'base.go:' not in mtext(m), m)
    after = quota_snapshot('after_mcp')
    expect('quota.rollback', 'records' in before and after == before,
           {'before_rows': {k: len(v) for k, v in before.items() if isinstance(v, list)},
            'after_rows': {k: len(v) for k, v in after.items() if isinstance(v, list)}})
    quota_src.unlink()
    freshness('quota.recovery', q, files=4)
    symbol('quota.recovery.symbol', q, 'go', 'repeat_2', 'base.go')
    freshness('quota.rebuilt', q, files=4)
    log(type='summary', failures=failures)

print(f'fixture assertions failed: {failures}; evidence: {evidence}')
raise SystemExit(bool(failures))
