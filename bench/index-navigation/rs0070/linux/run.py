#!/usr/bin/env python3
"""Replay RS-0070 on explicit copies; never index or modify the source tree."""
import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import resource
import statistics
import subprocess
import time

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[3]
OUT_BASE = REPO / 'dist/rs-0070/linux'
PROVIDERS = {'c-family': 'index-c-family', 'rust': 'index-rust'}
ARCHIVE_SHA = '8113b22d40f3b971283e134e5c666b3ad7f3874d9c1e9bbc0356ca3ff6cfc65e'


def now():
    return datetime.now(timezone.utc).isoformat()


def digest(path):
    with path.open('rb') as stream:
        h = hashlib.sha256()
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            h.update(block)
        return h.hexdigest()


def save(path, value):
    temp = path.with_suffix('.tmp')
    temp.write_text(json.dumps(value, indent=2, ensure_ascii=True) + '\n')
    temp.replace(path)


def run(argv, cwd, env, timeout=30):
    argv = list(map(str, argv))
    start = time.perf_counter()
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    try:
        p = subprocess.run(argv, cwd=cwd, env=env, capture_output=True,
                           stdin=subprocess.DEVNULL, timeout=timeout)
        rc, out, err = p.returncode, p.stdout, p.stderr
    except subprocess.TimeoutExpired as exc:
        rc, out, err = 124, exc.stdout or b'', (exc.stderr or b'') + b'\nTimeout'
    except OSError as exc:
        rc, out, err = 127, b'', str(exc).encode()
    after = resource.getrusage(resource.RUSAGE_CHILDREN)
    return dict(argv=argv, rc=rc, wall_ms=round(1000*(time.perf_counter()-start), 3),
                user_ms=round(1000*(after.ru_utime-before.ru_utime), 3),
                system_ms=round(1000*(after.ru_stime-before.ru_stime), 3),
                stdout_bytes=len(out), stderr_bytes=len(err),
                stdout_sha256=hashlib.sha256(out).hexdigest(),
                stderr=err[:8000].decode(errors='replace')), out


def answer(raw):
    try:
        obj = json.loads(raw)
    except (ValueError, UnicodeError):
        return {}
    return obj if isinstance(obj, dict) else {}


def checked_file(src, rel):
    path = src / rel
    if path.resolve(strict=True) != path or not path.is_file() or not path.is_relative_to(src):
        raise ValueError(f'Not a regular, non-symlink source file: {rel}')
    return path


def owner(path):
    return 'rust' if path.endswith('.rs') else 'c-family'


def grep_locations(result, raw):
    if result['rc'] not in (0, 1) or result['stderr_bytes']:
        raise ValueError(result)
    keys = []
    for row in raw.split(b'\n'):
        if row:
            path, number, _ = row.split(b':', 2)
            keys.append([path.decode(), int(number)])
    return sorted(keys)


def prepare(spec, src, out, env):
    manifest, roots, content = {}, {}, {}
    for corpus, paths in spec['corpora'].items():
        root = roots[corpus] = out / 'trees' / corpus
        for path in paths:
            source = checked_file(src, path)
            dest = root / path
            dest.parent.mkdir(parents=True, exist_ok=True)
            data = source.read_bytes()
            if b'\0' in data:
                raise ValueError(f'Binary slice: {path}')
            dest.write_bytes(data)
            dest.chmod(0o444)
            lines = content[path] = data.decode().split('\n')
            manifest[path] = dict(corpus=corpus, provider=owner(path), mode=oct(source.stat().st_mode & 0o777),
                                  bytes=len(data), lines=len(data.splitlines()), sha256=digest(dest))
    for path, start, end, name, kind in spec['anchors'].values():
        lines = content[path]
        if not (0 < start <= end <= len(lines) and end-start < 300 and
                any(re.search(r'\b'+re.escape(name)+r'\b', line) for line in lines[start-1:min(end, start+6)]) and
                (kind == 'macro' or lines[end-1].rstrip().endswith(('}', ';')))):
            raise ValueError(f'Source anchor invalid: {path}:{start}-{end} {name}')
    cases = []
    for seed in spec['cases']:
        case = dict(seed, corpus=seed.get('corpus', 'navigation'))
        paths = spec['corpora'][case['corpus']]
        mode = case.get('mode', 'exact')
        expected = [spec['anchors'][key] for key in case.get('anchors', [])]
        if case.get('macro_oracle'):
            expected = []
            for path in paths:
                for i, line in enumerate(content[path], 1):
                    match = re.match(r'^\s*#\s*define\s+(\w+)', line)
                    if match and match[1].startswith('MX53_PAD_'):
                        expected.append([path, i, i, match[1], 'macro'])
            if len(expected) != 1175:
                raise ValueError(f'Unexpected dense macro census: {len(expected)}')
            if manifest[paths[0]]['sha256'] != '97c922a09242a1ca306e50bc14a8bb8f8de1ade276c61afc76777fbb4affa50e':
                raise ValueError('Unexpected dense header bytes')
            # The include guard is not part of the counted pin-macro family.
            case['filter_macro_prefix'] = 'MX53_PAD_'
        if case['action'] == 'refs':
            scope = sorted(p for p in paths if case.get('provider', owner(p)) == owner(p))
            case['grep_argv'] = ['grep', '-nHF', '--', case['q'], *scope]
            result, raw = run(case['grep_argv'], roots[case['corpus']], env)
            expected = grep_locations(result, raw)
            if 'grep_anchor' in case and case['grep_anchor'] not in expected:
                raise ValueError(f'Grep anchor not found: {case["id"]}')
        expected.sort()
        limit = min(500, case.get('limit', 200))
        case.update(mode=mode, oracle_total=len(expected), effective_limit=limit,
                    expected=expected[:limit], expected_truncated=(len(expected) > limit if mode == 'exact' else None))
        cases.append(case)
    return roots, manifest, cases


def query_case(binary, root, env, case):
    provider = case.get('provider')
    cmd = [binary, 'idx', case['action'], '--json', '--root', root]
    if provider:
        cmd += ['--provider', provider]
    if 'limit' in case:
        cmd += ['--limit', case['limit']]
    stat, raw = run(cmd + ['--', case['q']], root, env)
    obj = answer(raw)
    rows = obj.get('records') or []
    if case['action'] == 'refs':
        keys = [[r['path'], r['line']] for r in rows]
    else:
        keys = [[r['path'], r['start'], r['end'], r['name'], r['kind']] for r in rows
                if not case.get('filter_macro_prefix') or r['name'].startswith(case['filter_macro_prefix'])]
    expected = Counter(map(tuple, case['expected']))
    missing = list((expected - Counter(map(tuple, keys))).elements())
    extra = list((Counter(map(tuple, keys)) - expected).elements())
    mode = case['mode']
    truncated = bool(obj.get('truncated'))
    failures = []
    if obj.get('status') != 'complete' or obj.get('partial'):
        failures.append('incomplete')
    if stat['rc'] != (0 if expected else 1) or stat['stderr_bytes']:
        failures.append('rc-or-stderr')
    if missing or (mode == 'exact' and extra):
        failures.append('oracle-rows')
    if len(rows) > case['effective_limit']:
        failures.append('exceeds-limit')
    if case['expected_truncated'] is not None and truncated != case['expected_truncated']:
        failures.append('truncation-signal')
    stat.update(status=obj.get('status'), partial=bool(obj.get('partial')), truncated=truncated,
                diagnostics=obj.get('diagnostics'), providers=obj.get('providers'),
                rows=len(rows), compared_rows=len(keys), first=keys[:4], last=keys[-1:],
                actual_sha256=hashlib.sha256(json.dumps(sorted(keys)).encode()).hexdigest(),
                missing_count=len(missing), extra_count=len(extra), missing=missing[:10], extra=extra[:10],
                failures=failures)
    return stat


def execute(args, out, evidence):
    src = args.tree.resolve(strict=True)
    binary = args.bin.resolve(strict=True)
    spec = json.loads((HERE / 'cases.json').read_text())
    for folder in ('home', 'agent', 'store'):
        (out / folder).mkdir(mode=0o700)
    home, agent = out / 'home', out / 'agent'
    env = dict(PATH=os.defpath, HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
               XDG_CONFIG_HOME=str(home/'config'), XDG_DATA_HOME=str(home/'data'),
               XDG_STATE_HOME=str(home/'state'), XDG_CACHE_HOME=str(home/'cache'),
               WE_AGENT_DIR=str(agent), WE_MANAGED_POLICY=str(agent/'managed.yaml'),
               WEIDX_STORE_DIR=str(out/'store'), WEIDX_QUOTA_MB='3072')
    make = checked_file(src, 'Makefile').read_text()
    version = dict(re.findall(r'^(VERSION|PATCHLEVEL|SUBLEVEL)\s*=\s*(\d+)', make, re.M))
    if version != {'VERSION':'7', 'PATCHLEVEL':'3', 'SUBLEVEL':'11'}:
        raise ValueError(f'Unexpected Linux Makefile version: {version}')
    roots, manifest, cases = prepare(spec, src, out, env)
    save(out/'oracle.json', dict(frozen_utc=now(), cases_sha256=digest(HERE/'cases.json'),
                                 script_sha256=digest(Path(__file__)), manifest=manifest, cases=cases))
    archive = src.parent / 'linux-7.3.11.tar.xz'
    evidence.update(tree=str(src), linux_version=version, binary=str(binary), binary_sha256=digest(binary),
                    oracle_sha256=digest(out/'oracle.json'), repetitions=args.reps, quota_mib=3072,
                    platform=platform.platform(), cpu_count=os.cpu_count(),
                    concurrent_load='uncontrolled (A1 may be running); no cache reset',
                    slice_files_by_provider=dict(Counter(v['provider'] for v in manifest.values())),
                    slice_lines=sum(v['lines'] for v in manifest.values()),
                    slice_bytes=sum(v['bytes'] for v in manifest.values()), stages={}, samples={}, blockers=[])
    if archive.is_file():
        sha = digest(archive)
        evidence['archive'] = dict(path=str(archive), bytes=archive.stat().st_size, sha256=sha,
                                   matches_rs0070=sha == ARCHIVE_SHA)
    for key, cmd in [('we_version', [binary, '--version']), ('grep_version', ['grep', '--version']),
                     ('repo_revision', ['git', 'rev-parse', 'HEAD'])]:
        stat, raw = run(cmd, REPO, env)
        if stat['rc']:
            raise ValueError(stat)
        evidence[key] = raw.decode().splitlines()[0]
    evidence['extensions'] = {}
    for name in PROVIDERS.values():
        destination = agent / 'ext' / name
        destination.mkdir(parents=True)
        files = evidence['extensions'][name] = {}
        for file in ('manifest.yaml', 'main.lua', 'store.lua'):
            dest = destination / file
            dest.write_bytes((REPO/'extensions'/name/file).read_bytes())
            files[file] = digest(dest)
    save(out/'evidence.json', evidence)
    for corpus, root in roots.items():
        wanted = Counter(owner(p) for p in spec['corpora'][corpus])
        stages = evidence['stages'][corpus] = []
        for action in ('check', 'build', 'check', 'stats'):
            stat, raw = run([binary, 'idx', action, '--json', '--root', root], root, env, timeout=60)
            stat.update(action=action, response=answer(raw))
            stages.append(stat)
        def counts(stat):
            return {p['id']:p.get('files', 0) for p in stat['response'].get('providers', [])}
        wanted = {p:wanted[p] for p in PROVIDERS}
        setup_ok = (stages[0]['rc'] == 1 and {p['id']:p.get('state') for p in stages[0]['response'].get('providers', [])}
                    == dict.fromkeys(PROVIDERS, 'missing') and
                    all(s['rc'] == 0 and not s['stderr_bytes'] and not s['response'].get('partial') for s in stages[1:]) and
                    counts(stages[1]) == counts(stages[3]) == wanted and
                    {p['id']:p.get('state') for p in stages[3]['response'].get('providers', [])}
                    == dict.fromkeys(PROVIDERS, 'fresh'))
        if not setup_ok:
            evidence['blockers'].append(dict(corpus=corpus, reason='Setup not complete, fresh and scope-matched; correctness probes only', expected_files=wanted))
        group = [case for case in cases if case['corpus'] == corpus]
        samples = evidence['samples']
        for rep in range(args.reps if setup_ok else 1):
            offset = (rep * 7) % len(group)
            for position, case in enumerate(group[offset:] + group[:offset]):
                trial = dict(rep=rep+1, position=position+1, warm_eligible=setup_ok)
                order = ['idx']
                if 'grep_argv' in case:
                    order = ['grep','idx'] if (rep+position)%2 == 0 else ['idx','grep']
                trial['order'] = order
                for tool in order:
                    if tool == 'idx':
                        trial[tool] = query_case(binary, root, env, case)
                    else:
                        stat, raw = run(case['grep_argv'], root, env)
                        keys = grep_locations(stat, raw)
                        stat.update(rows=len(keys), stable=(len(keys) == case['oracle_total'] and
                                    keys[:case['effective_limit']] == case['expected']))
                        trial[tool] = stat
                samples.setdefault(case['id'], []).append(trial)
        save(out/'evidence.json', evidence)
    for path, attrs in manifest.items():
        if digest(roots[attrs['corpus']]/path) != attrs['sha256'] or digest(checked_file(src, path)) != attrs['sha256']:
            raise ValueError(f'Source or copy changed during the run: {path}')
    evidence['verified_source_and_copy_after'] = True
    results = evidence['summary'] = {}
    for case in cases:
        trials = evidence['samples'][case['id']]
        reasons = Counter(r for t in trials for r in t['idx']['failures'])
        times = [t['idx']['wall_ms'] for t in trials if t['warm_eligible']]
        results[case['id']] = dict(attempts=len(trials), failed=sum(bool(t['idx']['failures']) for t in trials),
                                   reasons=dict(reasons), grep_unstable=sum(not t['grep']['stable'] for t in trials if 'grep' in t),
                                   warm_idx_ms=[min(times),statistics.median(times),max(times)] if times else None)
    evidence['totals'] = dict(cases=len(results), failed_cases=sum(bool(v['failed']) for v in results.values()),
                             attempts=sum(v['attempts'] for v in results.values()),
                             failures=sum(v['failed'] for v in results.values()),
                             grep_unstable=sum(v['grep_unstable'] for v in results.values()),
                             setup_blockers=len(evidence['blockers']))
    return int(any(evidence['totals'][k] for k in ('failures','grep_unstable','setup_blockers')))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--tree', type=Path, default=Path.home()/'work/linux/linux-7.3.11')
    parser.add_argument('--bin', type=Path, default=REPO/'bin/we')
    parser.add_argument('--out', type=Path, default=OUT_BASE/'run')
    parser.add_argument('--reps', type=int, default=3, choices=range(1, 11))
    args = parser.parse_args()
    out = args.out.resolve()
    if OUT_BASE.resolve() not in out.parents or out.is_relative_to(args.tree.resolve()):
        parser.error('Output must be under dist/rs-0070/linux, outside the source tree')
    out.parent.mkdir(parents=True, exist_ok=True)
    try:
        out.mkdir(mode=0o700)
    except FileExistsError:
        parser.error('Use a new output directory')
    evidence = dict(started_utc=now())
    try:
        rc = execute(args, out, evidence)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        evidence['fatal_blocker'] = str(exc)
        rc = 2
    evidence['finished_utc'] = now()
    save(out/'evidence.json', evidence)
    print(json.dumps(evidence.get('totals', {'fatal_blocker': evidence.get('fatal_blocker')})))
    return rc


if __name__ == '__main__':
    raise SystemExit(main())
