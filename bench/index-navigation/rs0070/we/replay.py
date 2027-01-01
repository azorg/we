#!/usr/bin/env python3
"""Replay pinned, curated Go/Lua navigation via the real we CLI and GNU grep."""
import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import tarfile
import tempfile
import time

HERE = Path(__file__).resolve().parent
SPEC = json.loads((HERE / 'cases.json').read_text())
REV = SPEC['revision']


def save(path, obj):
    path.write_text(json.dumps(obj, indent=2, ensure_ascii=False) + '\n', encoding='utf-8')


def sha(data):
    return hashlib.sha256(data).hexdigest()


def run(argv, cwd, env, timeout=30):
    start = time.perf_counter()
    try:
        p = subprocess.run(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                           capture_output=True, timeout=timeout)
        rc, out, err = p.returncode, p.stdout, p.stderr
    except subprocess.TimeoutExpired as exc:
        rc, out, err = 124, exc.stdout or b'', (exc.stderr or b'') + b'\nTimeout'
    ms = round((time.perf_counter() - start) * 1000, 3)
    if len(out) > 2_000_000:
        raise RuntimeError('output bound exceeded')
    return {'rc': rc, 'ms': ms, 'bytes': len(out), 'stderr_bytes': len(err),
            **({'stderr': err[:1500].decode('utf-8', 'replace').replace(str(cwd.parent), '<tmp>')} if err else {})}, out


def grep_keys(out):
    return sorted({(m[1], int(m[2])) for m in re.finditer(rb'^([^:\n]+):(\d+):', out, re.M)},
                  key=lambda r: (r[0], r[1]))


def source_data(src, ws, env):
    bench = src / 'bench/index-navigation'
    prior, abc, outline = [json.loads((bench / f'tasks{s}.json').read_text()) for s in ('', '-abc', '-outline')]
    cases = []
    for task in outline:
        if task['lang'] in ('Go', 'Lua'):
            path = task['file']
            cases.append(dict(id='outline-' + task['id'], source='tasks-outline:' + task['id'],
                              action='file', query=path, grep=task['grep'],
                              rows=[[path, *span, name, ''] for name, span in task['expected'].items()]))
    cases.extend(SPEC['symbol_and_search'])
    cases.extend(dict(t, id='abc-' + t['id'], source='tasks-abc:' + t['id'],
                      rows=[[t['file'], *SPEC['abc_symbol_spans'][t['id']], t['query'], '']])
                 for t in abc if t['action'] == 'sym' and t['id'] in SPEC['abc_symbol_spans'])
    cases.extend(dict(t, action='refs') for t in SPEC['refs'])
    cases.extend(dict(id='abc-' + t['id'], source='tasks-abc:' + t['id'] + (';tasks:04' if t['id'] == 'hint' else ''),
                      action='refs', query=t['query'], frequency='rare', anchor=[t['file'], t['lines'][0]],
                      provider='go' if t['id'] == 'hint' else 'lua') for t in abc if t['action'] == 'refs')
    by_id = {t['id']: t for t in cases}
    for t in SPEC['limit_probes']:
        if 'from' in t:
            cases.append(dict(by_id[t['from']], **t))
        else:
            cases.append(t)
    paths = sorted(set(SPEC['extra_files']) | {t['file'] for t in abc if t['id'] in ('go','lua','hint','wav')}
                   | {t['query'] for t in cases if t['action'] == 'file'})
    manifest = {}
    for path in paths:
        dest = ws / path
        dest.parent.mkdir(parents=True, exist_ok=True)
        data = (src / path).read_bytes()
        dest.write_bytes(data)
        manifest[path] = dict(sha256=sha(data), bytes=len(data), lines=len(data.splitlines()))
    (ws / 'go.mod').write_bytes((src / 'go.mod').read_bytes())
    for t in cases:
        a, q = t['action'], t['query']
        ext = {'go': '.go', 'lua': '.lua'}.get(t.get('provider'), '')
        scope = [p for p in paths if p.endswith(ext)]
        if a == 'file':
            scope = [q]
        lim = t.get('effective_limit', t.get('limit', 200))
        if 'expected_rc' in t:
            continue
        if a == 'refs':
            pattern, switches = q, ['-F']
        elif a == 'file':
            pattern, switches = t['grep'], ['-E']
        else:
            # A locator baseline, not a parser: validate declaration starts only.
            ident = re.escape(q) if a == 'sym' else '[[:alnum:]_]*' + re.escape(q) + '[[:alnum:]_]*'
            suffix = '' if '.' in q else '([[:alnum:]_]+[.:])*'
            pattern = rf'^[[:space:]]*(func ([^[:space:]]+ |\([^)]*\) )?|((local )?function ){suffix}){ident}\('
            switches = ['-E'] + (['-i'] if a == 'search' else [])
        t['grep_argv'] = ['grep','-H','-n',*switches,'--',pattern,*scope]
        sample, out = run(t['grep_argv'], ws, env)
        if sample['rc'] not in (0, 1) or sample['stderr_bytes']:
            raise RuntimeError((t['id'], sample))
        keys = [[p.decode(), n] for p, n in grep_keys(out)]
        t['grep_oracle'] = {'rc': sample['rc'], 'count': len(keys), 'locations_sha256': sha(json.dumps(keys).encode()),
                            'first': keys[:5], 'last': keys[-1:]}
        if a == 'refs':
            t['unlimited_count'] = len(keys)
            t['expected'] = keys[:lim]
            if 'anchor' in t:
                assert t['anchor'] in keys, t['id']
            assert {'absent': len(keys) == 0, 'rare': 0 < len(keys) < 10,
                    'common': len(keys) > 100}[t['frequency']], (t['id'],len(keys))
            if t.get('manual_callers'):
                assert all(any(p == ap and lo <= n <= hi for ap, lo, hi, _ in t['manual_callers']) for p,n in keys)
        else:
            t['expected'] = t['rows'][:lim]
            t['unlimited_count'] = len(t['rows'])
            for path, start, end, name, owner in t['rows']:
                lines = (ws / path).read_text().splitlines()
                assert re.search(r'\b' + re.escape(name) + r'\b', lines[start-1]), (t['id'], path, start)
                assert lines[end-1].strip().endswith(('}', 'end')), (t['id'], path, end)
                assert [path,start] in keys, (t['id'], path, start, keys)
    prior_answers = {t['id']: t['key'] for t in prior}
    return cases, manifest, prior_answers


def measure(cases, binary, ws, env):
    for t in cases:
        a = t['action']
        cmd = ['idx', a, '--json']
        if 'provider' in t:
            cmd.extend(['--provider', t['provider']])
        if 'limit' in t:
            cmd.extend(['--limit', str(t['limit'])])
        cmd.extend(['--', t['query']])
        t['idx_argv'] = ['we', *cmd]
        t['samples'] = []
    for i in range(SPEC['repetitions']):
        # Rotate case order and alternate baseline/index ordering within each pair.
        offset = (i * 7) % len(cases)
        for j, t in enumerate(cases[offset:] + cases[:offset]):
            a = t['action']
            trial = {'rep': i + 1, 'position': j + 1}
            t['samples'].append(trial)
            order = ['grep', 'idx'] if (i + j) % 2 == 0 else ['idx', 'grep']
            trial['order'] = []
            for tool in order:
                if tool == 'grep':
                    if 'grep_argv' not in t:
                        continue
                    sample, out = run(t['grep_argv'], ws, env)
                    keys = [[p.decode(), n] for p,n in grep_keys(out)]
                    g = t['grep_oracle']
                    sample.update(count=len(keys), stable=(sample['rc'] == g['rc'] and not sample['stderr_bytes']
                                                          and sha(json.dumps(keys).encode()) == g['locations_sha256']))
                else:
                    sample, out = run([str(binary), *t['idx_argv'][1:]], ws, env)
                    if 'expected_rc' in t:
                        sample['pass'] = sample['rc'] == t['expected_rc'] and not out and 'must not be negative' in sample.get('stderr','')
                    else:
                        try:
                            answer = json.loads(out)
                        except (ValueError, UnicodeError):
                            answer = {}
                        rows = answer.get('records') or []
                        if a == 'refs':
                            keys = [[r.get('path'),r.get('line')] for r in rows]
                        else:
                            if a == 'file':
                                rows = [r for r in rows if r.get('kind') in ('func','method')]
                            keys = [[r.get('path'),r.get('start'),r.get('end'),r.get('name'),r.get('owner','')] for r in rows]
                        expected = t['expected']
                        sample.update(status=answer.get('status'), truncated=answer.get('truncated'), count=len(keys),
                                      returned_total=len(answer.get('records') or []),
                                      expected_count=len(expected), first=keys[:5], last=keys[-1:],
                                      locations_sha256=sha(json.dumps(keys).encode()),
                                      missing=[k for k in expected if k not in keys][:5],
                                      extra=[k for k in keys if k not in expected][:5])
                        sample['pass'] = (keys == expected and sample['status'] == 'complete'
                                          and sample['rc'] == (0 if expected else 1) and not sample['stderr_bytes'])
                        if t['unlimited_count'] > len(expected):
                            sample['signals_cutoff'] = sample['truncated'] is True
                        if 'applied_target' in t:
                            sample['finds_target'] = t['applied_target'] in keys
                        if 'top_record' in t:
                            sample['returned_records'] = answer.get('records') or []
                            top = t['top_record']
                            actual = sample['returned_records']
                            sample['raw_cap_pass'] = (len(actual) == t['limit'] and actual
                                                      and all(actual[0].get(k) == v for k,v in top.items()))
                trial['order'].append(tool)
                trial[tool] = sample
    results = []
    for t in cases:
        s = t['samples']
        record = dict(id=t['id'], action=t['action'], passes=sum(o['idx']['pass'] for o in s),
                      samples=len(s), rc=sorted(set(o['idx']['rc'] for o in s)))
        for key in ('idx','grep'):
            values = [o[key]['ms'] for o in s if key in o]
            if values:
                record[key + '_ms'] = [min(values), statistics.median(values), max(values)]
        if 'expected' in t:
            record.update(expected=len(t['expected']), uncapped=t['unlimited_count'],
                          observed=[min(o['idx']['count'] for o in s), max(o['idx']['count'] for o in s)],
                          truncated=list(dict.fromkeys(o['idx']['truncated'] for o in s)),
                          grep_unstable=sum(not o['grep']['stable'] for o in s))
        if 'applied_target' in t:
            record['finds_target'] = sum(o['idx']['finds_target'] for o in s)
        if 'top_record' in t:
            record['raw_cap_passes'] = sum(bool(o['idx']['raw_cap_pass']) for o in s)
        results.append(record)
    return results


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--repo', type=Path, default=HERE.parents[3])
    ap.add_argument('--out', type=Path, help='new directory (default: dist/rs-0070/we/replay)')
    args = ap.parse_args()
    out = (args.out or args.repo / 'dist/rs-0070/we/replay').resolve()
    out.parent.mkdir(parents=True, exist_ok=True)
    try:
        out.mkdir(mode=0o700)
    except FileExistsError:
        ap.error('use a new output directory; existing evidence is not overwritten')
    with tempfile.TemporaryDirectory(prefix='rs0070-we-') as tmp:
        tmp = Path(tmp)
        src, ws, home, agent, store = (tmp / p for p in ('src','workspace','home','agent','store'))
        for d in (src, ws, home, agent, store):
            d.mkdir(mode=0o700)
        with (tmp / 'src.tar').open('wb') as tar:
            subprocess.run(['git','archive','--format=tar',REV], cwd=args.repo, stdout=tar, check=True)
        with tarfile.open(tmp / 'src.tar') as tar:
            tar.extractall(src, filter='data')
        env = dict(PATH=os.environ['PATH'], HOME=str(home), LC_ALL='C', TZ='UTC',
                   XDG_CONFIG_HOME=str(home / 'config'), XDG_DATA_HOME=str(home / 'data'),
                   XDG_CACHE_HOME=str(home / 'cache'), XDG_STATE_HOME=str(home / 'state'),
                   WE_AGENT_DIR=str(agent), WE_MANAGED_POLICY=str(agent / 'managed.yaml'),
                   WEIDX_STORE_DIR=str(store), WE_OFFLINE='1')
        cases, manifest, prior_answers = source_data(src, ws, env)
        providers = {}
        for name in ('index-go', 'index-lua'):
            dest = agent / 'ext' / name
            dest.mkdir(parents=True)
            providers[name] = {}
            for file in ('manifest.yaml', 'main.lua', 'store.lua'):
                data = (src / 'extensions' / name / file).read_bytes()
                (dest / file).write_bytes(data)
                providers[name][file] = sha(data)
        now = lambda: datetime.now(timezone.utc).isoformat()
        save(out / 'oracle.json', dict(revision=REV, frozen_utc=now(), script_sha256=sha(Path(__file__).read_bytes()),
                                       cases_sha256=sha((HERE/'cases.json').read_bytes()), manifest=manifest,
                                       providers=providers, prior_source_answers=prior_answers, cases=cases))
        binary = tmp / 'we'
        # Resolve the installed toolchain without inheriting module proxy settings.
        goenv = dict(os.environ, GOPROXY='off', GONOPROXY='none', GOPRIVATE='', GOSUMDB='sum.golang.org',
                     GOWORK='off', GOENV='off', CGO_ENABLED='0', GOFLAGS='')
        goroot = subprocess.check_output(['go', 'env', 'GOROOT'], cwd=src, env=goenv, text=True).strip()
        go = str(Path(goroot) / 'bin/go')
        goenv.update(GOSUMDB='off', GOTOOLCHAIN='local')
        cc, _ = run([go,'build','-trimpath','-buildvcs=false','-mod=readonly','-o',str(binary),'./cmd/we'], src, goenv, timeout=240)
        evidence = dict(revision=REV, oracle_sha256=sha((out/'oracle.json').read_bytes()),
                        repetitions=SPEC['repetitions'], cli_timeout_s=30, compiler=cc,
                        go_version=run([go,'version'], src, goenv)[1].decode().strip(),
                        grep_version=run(['grep','--version'], ws, env)[1].decode().splitlines()[0],
                        bytes_in_scope=sum(m['bytes'] for m in manifest.values()),
                        loc_in_scope=sum(m['lines'] for m in manifest.values()),
                        files_in_scope=dict(Counter(Path(p).suffix for p in manifest)), started_utc=now())
        save(out / 'evidence.json', evidence)
        if cc['rc']:
            raise SystemExit('compiler failed; see evidence.json')
        evidence['binary_sha256'] = sha(binary.read_bytes())
        stages = []
        for action, expected_rc in [('check',1),('build',0),('check',0)]:
            stat, data = run([str(binary), 'idx', action, '--json'], ws, env)
            try:
                fields = json.loads(data)
            except ValueError:
                fields = {}
            fields.pop('root', None)
            stat.update(action=action, response=fields)
            stages.append(stat)
            evidence['stages'] = stages
            save(out / 'evidence.json', evidence)
            if stat['rc'] != expected_rc or stat['stderr_bytes'] or not fields or fields.get('partial'):
                raise SystemExit('index setup failed; see evidence.json')
            if action != 'build':
                assert bool(fields.get('stale')) == bool(expected_rc), fields
            else:
                assert {p['id']:p['files'] for p in fields['providers']} == {
                    'go': evidence['files_in_scope']['.go'], 'lua': evidence['files_in_scope']['.lua']}, fields
        evidence['summary'] = measure(cases, binary, ws, env)
        evidence['samples'] = {t['id']:t['samples'] for t in cases}
        evidence['finished_utc'] = now()
        save(out / 'evidence.json', evidence)
        for row in evidence['summary']:
            print(json.dumps(row))


if __name__ == '__main__':
    main()
