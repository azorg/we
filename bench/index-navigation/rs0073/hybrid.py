#!/usr/bin/env python3
# File: "hybrid.py"
"""Offline RS-0073 grep/structural equivalence probe; see hybrid.md."""

import argparse
from collections import Counter
from datetime import datetime, timezone
import io
import json
import os
from pathlib import Path
import platform
import random
import shutil
import subprocess
import sys
import tarfile
import tempfile

sys.dont_write_bytecode = True
HERE = Path(__file__).resolve().parent
CROSS = HERE.parent/'rs0071'
sys.path.insert(0, str(CROSS))
from cross import check_build, normalized, prepare_wrapper, sha
from run import REPO

PROVIDERS = {'go': 'go', 'lua': 'lua', 'c': 'c-family', 'cpp': 'c-family', 'rust': 'rust'}
LIMIT = 500


def command(argv, cwd, env, allowed=(0,)):
    p = subprocess.run(argv, cwd=cwd, env=env, capture_output=True,
                       stdin=subprocess.DEVNULL, timeout=120, check=False)
    if p.returncode not in allowed or p.stderr:
        raise RuntimeError(f'{[str(a) for a in argv[:3]]}: exit {p.returncode}: {p.stderr.decode(errors="replace")}')
    return p.returncode, p.stdout


def select(rows, key):
    # Exact-before-substring independently per provider, then filter literal owner.
    # In particular, C and C++ do not have independent fallback policies.
    query = key['query']
    exact = {PROVIDERS[r['language']] for r in rows if r['name'] == query}
    return [r for r in rows if (r['name'] == query or
            (PROVIDERS[r['language']] not in exact and query in r['name']))
            and ('owner' not in key or r.get('owner', '') == key['owner'])]


def scope(rows, key):
    return normalized([r for r in rows if 'owner' not in key or r.get('owner', '') == key['owner']])


def audit(reference, f, candidates):
    required = {r[0] for r in reference}
    missing = sorted(required - candidates)
    return dict(required_paths=sorted(required), missed_paths=missing, missed_path_count=len(missing),
                missed_rows=sorted((reference-f).elements()), missed_row_count=sum((reference-f).values()),
                extra_rows=sorted((f-reference).elements()), extra_row_count=sum((f-reference).values()))


def benchmark(args, tmp, spec, cross):
    ws, src, home, agent, store = (tmp/name for name in ('work', 'src', 'home', 'agent', 'store'))
    for path in (ws, src, home, agent):
        path.mkdir()
    env = dict(PATH=os.defpath, HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
               GIT_ALLOW_PROTOCOL='', GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull,
               WE_MANAGED_POLICY=str(home/'managed.yaml'),
               **{f'XDG_{name}_HOME': str(home/name.lower()) for name in ('CONFIG', 'DATA', 'CACHE', 'STATE')})
    benv = dict(env, WE_AGENT_DIR=str(agent), WEIDX_STORE_DIR=str(store), WEIDX_QUOTA_MB='128')
    fenv = dict(env, WE_AGENT_DIR=str(tmp/'no-agent'), WEIDX_STORE_DIR=str(tmp/'no-store'))
    build_env = {key: os.environ[key] for key in ('PATH', 'HOME', 'GOPATH', 'GOMODCACHE', 'GOCACHE') if key in os.environ}
    build_env.update(GOENV='off', GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
                     CGO_ENABLED='0', LC_ALL='C')
    go = args.go or shutil.which('go') or 'go'

    def git(*argv):
        return command(['git', '--no-replace-objects', *argv], REPO, env)[1]

    revision = spec['revision']
    with tarfile.open(fileobj=io.BytesIO(git('archive', revision, 'cmd', 'internal', 'pkg', 'version', 'redact',
                                             'VERSION.txt', 'go.mod', 'go.sum'))) as archive:
        archive.extractall(src, filter='data')
    wrapper_hashes = {}
    for name in ('run.py', 'cross.py', 'cross.go.in', 'outline.go.in'):
        data = (CROSS/name).read_bytes()
        if data != git('show', f'{revision}:{(CROSS/name).relative_to(REPO)}'):
            raise ValueError(f'RS-0071 helper differs from frozen revision: {name}')
        wrapper_hashes[name] = sha(data)
    provider_hashes = {}
    for provider in sorted(set(PROVIDERS.values())):
        ext = agent/'ext'/f'index-{provider}'
        ext.mkdir(parents=True)
        provider_hashes[provider] = {}
        for name in ('main.lua', 'store.lua', 'manifest.yaml'):
            data = git('show', f'{revision}:extensions/index-{provider}/{name}')
            (ext/name).write_bytes(data)
            provider_hashes[provider][name] = sha(data)

    files, source = {}, {}
    for language, paths in (cross['we_files'] | cross['linux_files']).items():
        for path in paths:
            if isinstance(paths, list):
                data = git('show', f'{revision}:{path}')
                if data != git('show', f'{cross["revision"]}:{path}'):
                    raise ValueError(f'RS-0071 source changed: {path}')
            else:
                data = (args.linux_tree/path).read_bytes()
                if sha(data) != paths[path]:
                    raise ValueError(f'Linux input hash mismatch: {path}')
            files[path], source[path] = language, data
    fixture = spec['fixture']
    files[fixture['path']], source[fixture['path']] = fixture['language'], fixture['source'].encode()
    for path, data in source.items():
        dest = ws/path
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(data)
    paths = sorted(files)
    expected = Counter(PROVIDERS[lang] for lang in files.values())
    for d in (ws, agent, home):
        # Distinct roots; neither user's profile nor original sources are used at runtime.
        if d.is_symlink() or not d.is_relative_to(tmp):
            raise ValueError('Unexpected profile or corpus location')

    we, analyzer = tmp/'we', tmp/'analyzer'
    flags = ['-trimpath', '-mod=readonly', '-buildvcs=false']
    outline, wrapper = prepare_wrapper(tmp)
    command([go, 'build', *flags, '-o', we, './cmd/we'], src, build_env)
    command([go, 'build', *flags, '-o', analyzer, outline, wrapper], src, build_env)
    version = command([go, 'version'], src, build_env)[1].decode().strip()
    grep = shutil.which('grep', path=os.defpath)
    grep_version = command([grep, '--version'], ws, env)[1].decode().splitlines()[0]
    if 'GNU grep' not in grep_version:
        raise ValueError('GNU grep is required')

    def scan(selected):
        if not selected:
            return []
        groups = []
        for language in sorted(set(files.values())):
            group_paths = [path for path in sorted(selected) if files[path] == language]
            if group_paths:
                groups.append(dict(language=language, paths=group_paths, provider_main=str(
                    agent/'ext'/f'index-{PROVIDERS[language]}'/'main.lua')))
        manifest = tmp/'scan.json'
        manifest.write_text(json.dumps(groups))
        # Empty lookup returns the whole catalog. A keyed lookup prunes by language,
        # so always request unfiltered rows and apply provider semantics ourselves.
        rows = json.loads(command([analyzer, 'scan', manifest, ''], ws, fenv)[1])
        if any(r['path'] not in selected or r['language'] != files[r['path']] for r in rows):
            raise ValueError('Analyzer returned an out-of-scope row')
        return rows

    def b_lookup(query):
        rc, raw = command([we, 'idx', 'sym', '--json', '--limit', str(LIMIT), query], ws, benv, (0, 1))
        body = json.loads(raw)
        rows = body['records'] or []
        if (body['status'] != 'complete' or body.get('partial') or body.get('truncated') or len(rows) >= LIMIT
                or (rc == 0) != bool(rows)
                or any(r['status'] != 'complete' or r.get('truncated') or files.get(r['path']) != r['language']
                       or r['provider'] != PROVIDERS[r['language']] for r in rows)):
            raise ValueError(f'Unexpected B envelope for {query}')
        return rows

    def a_grep(query):
        rc, raw = command([grep, '-aHnZF', '--', query, *paths], ws, env, (0, 1))
        lines = []
        for hit in raw.split(b'\n')[:-1]:
            path, _, location = hit.partition(b'\0')
            line, _, _ = location.partition(b':')
            lines.append((path.decode(), int(line)))
        # Separate byte-based check of A output, not a structural oracle.
        text_oracle = [(path, i) for path in paths for i, line in enumerate(source[path].split(b'\n'), 1)
                       if query.encode() in line]
        if lines != text_oracle or (rc == 0) != bool(lines):
            raise ValueError(f'Incomplete or malformed grep output for {query}')
        return lines

    def freshness():
        return check_build(command([we, 'idx', 'check', '--json'], ws, benv)[1], expected, 'check')

    built = check_build(command([we, 'idx', 'build', '--json'], ws, benv)[1], expected, 'build')
    freshness()
    keys = spec['keys']
    rows_by_key, blocks = {}, []
    rng = random.Random(spec['schedule_seed'])
    totals = Counter()
    for block in range(spec['blocks']):
        complete = scan(paths)
        if len(complete) != built:
            raise ValueError('Full catalog count differs from B build')
        interfile = list(spec['profiles']['interfile'])
        rng.shuffle(interfile)
        profiles = dict(interfile=interfile, repeated=spec['profiles']['repeated'])
        for profile, schedule in profiles.items():
            counts = Counter()
            for key_id in schedule:
                key = keys[key_id]
                query = key['query']
                a = a_grep(query)
                candidates = {path for path, _ in a}
                f = normalized(select(scan(candidates), key))
                b = scope(b_lookup(query), key)
                full = normalized(select(complete, key))
                anchors = [tuple([path, files[path], *rest]) for path, *rest in
                           (cross['queries'][key['cross_anchors']] if 'cross_anchors' in key else key['anchors'])]
                if b != full or any(full[row] != 1 for row in anchors) or (not anchors and full):
                    raise ValueError(f'B/scan/anchor disagreement for {key_id}: {sorted(b.elements())} / {sorted(full.elements())}')
                # Also check lexical preselection before exact fallback and owner filtering.
                # These are prospective parse candidates, not necessarily final results.
                raw_structural_paths = {r['path'] for r in complete if query in r['name']}
                missing_raw = sorted(raw_structural_paths - candidates)
                a_paths = sorted(candidates)
                observation = dict(a_hits=a, a_paths=a_paths, parsed_file_count=len(a_paths),
                                   pre_filter_structural_paths=sorted(raw_structural_paths),
                                   pre_filter_missed_paths=missing_raw, pre_filter_missed_path_count=len(missing_raw),
                                   raw_text_only_paths=sorted(candidates - raw_structural_paths),
                                   b_rows=sorted(b.elements()), scan_rows=sorted(full.elements()),
                                   f_rows=sorted(f.elements()), anchors=anchors,
                                   vs_b=audit(b, f, candidates), vs_scan=audit(full, f, candidates))
                if rows_by_key.setdefault(key_id, observation) != observation:
                    raise ValueError(f'Unstable observations for {key_id}')
                counts['queries'] += 1
                counts['equivalent_queries'] += f == b == full
                counts['prefilter_path_misses'] += len(missing_raw)
                for label in ('vs_b', 'vs_scan'):
                    for metric in ('missed_path_count', 'missed_row_count', 'extra_row_count'):
                        counts[f'{label}_{metric}'] += observation[label][metric]
            totals.update(counts)
            blocks.append(dict(block=block+1, profile=profile, schedule=schedule, counts=dict(counts)))
    freshness()
    if (any(Path(fenv[k]).exists() for k in ('WE_AGENT_DIR', 'WEIDX_STORE_DIR'))
            or {p.relative_to(ws).as_posix() for p in ws.rglob('*') if p.is_file()} != set(paths)
            or any((ws/path).read_bytes() != data for path, data in source.items())):
        raise ValueError('Workspace or standalone analyzer isolation changed')
    return dict(study='RS-0073 A/F offline', revision=revision, platform=[platform.system(), platform.machine()],
                utc=datetime.now(timezone.utc).isoformat(timespec='seconds'), go=version,
                python=platform.python_version(), grep=grep_version, linux_release=cross['linux_release'],
                hashes=dict(wrapper_hashes, **{p.name: sha(p.read_bytes()) for p in (Path(__file__), we, analyzer)}),
                corpus={path: dict(language=files[path], bytes=len(data), sha256=sha(data)) for path, data in source.items()},
                providers=provider_hashes, files_per_provider=dict(expected), records_in_b=built,
                b_fresh_before_and_after=True, standalone_store_absent=True, blocks=blocks, totals=dict(totals),
                keys=keys, observations=rows_by_key,
                status='equivalent' if totals['equivalent_queries'] == totals['queries'] else 'not_equivalent',
                timing=dict(status='not_measured', reason='Correctness-only pilot; no session, warm/cold, memory or disk comparisons.'))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--linux-tree', required=True, type=Path)
    parser.add_argument('--go', type=Path, help='Installed Go executable, not a toolchain download')
    parser.add_argument('--out', required=True, type=Path)
    args = parser.parse_args()
    frozen = (HERE/'hybrid.json').read_bytes()
    cross = (CROSS/'cross.json').read_bytes()
    spec = json.loads(frozen)
    if sha(cross) != spec['cross_manifest_sha256']:
        raise ValueError('RS-0071 cross manifest differs from the freeze')
    with tempfile.TemporaryDirectory(prefix='rs0073-hybrid-', dir='/tmp') as directory:
        report = benchmark(args, Path(directory), spec, json.loads(cross))
        report.update(frozen_sha256=sha(frozen), cross_manifest_sha256=sha(cross))
        with args.out.open('x') as output:
            json.dump(report, output, indent=2, sort_keys=True)
            output.write('\n')
    print(report['status'], report['totals'])


if __name__ == '__main__':
    main()

# EOF: "hybrid.py"
