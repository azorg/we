#!/usr/bin/env python3
# File: "run.py"
"""Run the local, offline RS-0071 outline comparison."""

import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import statistics
import subprocess
import tempfile
import time

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]
REPEATS = 5


def sha(data):
    return hashlib.sha256(data).hexdigest()


def invoke(argv, cwd, env, timed=True):
    start = time.perf_counter_ns() if timed else None
    p = subprocess.run(argv, cwd=cwd, env=env, capture_output=True,
                       stdin=subprocess.DEVNULL, timeout=90, check=False)
    ms = round((time.perf_counter_ns() - start) / 1e6, 3) if timed else None
    return dict(rc=p.returncode, ms=ms, out_bytes=len(p.stdout), stderr_bytes=len(p.stderr)), p.stdout


def required(argv, cwd, env):
    meta, out = invoke(argv, cwd, env)
    if meta['rc']:
        raise RuntimeError(f'{Path(argv[0]).name} {argv[1]} failed: {meta}')
    return meta, out


def score(data, anchors, arm, path):
    if arm == 'grep':
        lines = {int(first): src for first, _, src in
                 (line.partition(':') for line in data.decode().splitlines())}
        missing = [name for _, name, _, start, _ in anchors
                   if not re.search(r'\b' + re.escape(name) + r'\b', lines.get(start, ''))]
        return dict(rows=len(lines), starts=len(anchors) - len(missing), missing_starts=missing), None
    if arm == 'E':
        tags = [json.loads(line) for line in data.splitlines()]
        tags = [tag for tag in tags if tag['_type'] == 'tag']
        matches = {name: [[t['line'], t.get('end'), t.get('scope', '')] for t in tags if t['name'] == name]
                   for _, name, _, _, _ in anchors}
        return dict(rows=len(tags), starts=sum(any(t[0] == start for t in matches[n]) for _, n, _, start, _ in anchors),
                    exact_ranges=sum(any(t[:2] == [start, end] for t in matches[n]) for _, n, _, start, end in anchors),
                    exact_ranges_with_owner=sum([start, end, o] in matches[n] for _, n, o, start, end in anchors),
                    anchor_tags=matches), None
    body = json.loads(data)
    if arm == 'D':
        rows = [tuple(r) for r in body['rows']]
        complete = body['status'] == 'complete'
    else:
        rows = [(r.get('kind'), r.get('name'), r.get('owner', ''), r.get('start'), r.get('end'))
                for r in body.get('records', [])]
        complete = (bool(rows) and not body.get('partial') and not body.get('truncated')
                    and all(r['path'] == path and not r.get('truncated') and r.get('status') == 'complete'
                            for r in body['records']))
    counts = Counter(rows)
    missing = [a for a in anchors if counts[tuple(a)] != 1]
    return dict(rows=len(rows), complete=complete, exact=len(anchors)-len(missing), missing=missing,
                actual_for_missing={a[1]: [r for r in rows if r[1] == a[1]] for a in missing}), counts


def run(args, tmp):
    snap = (HERE / 'anchors.json').read_bytes()
    oracle = json.loads(snap)
    rev = oracle['revision']
    frozen_at = datetime.now(timezone.utc).isoformat()
    ws, home, agent, cstore = [tmp / name for name in ('work', 'home', 'agent', 'store-C')]
    for d in (ws, home, agent):
        d.mkdir()
    env = dict(PATH=os.defpath, HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
               WE_MANAGED_POLICY=str(home/'managed.yaml'),
               **{f'XDG_{name}_HOME': str(home/name.lower()) for name in ('CONFIG', 'DATA', 'CACHE', 'STATE')})
    cenv = dict(env, WE_AGENT_DIR=str(agent), WEIDX_STORE_DIR=str(cstore), WEIDX_QUOTA_MB='128')
    dstore = tmp/'must-not-exist-D'
    denv = dict(env, WE_AGENT_DIR=str(tmp/'agent-D'), WEIDX_STORE_DIR=str(dstore))
    go = str(args.go) if args.go else shutil.which('go')
    if not go:
        raise RuntimeError('Go is required')
    build_env = {key: os.environ[key] for key in ('PATH', 'HOME', 'GOPATH', 'GOMODCACHE', 'GOCACHE') if key in os.environ}
    build_env.update(GOENV='off', GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
                     CGO_ENABLED='0', LC_ALL='C')
    _, head = required(['git', 'rev-parse', 'HEAD'], REPO, env)
    if head.decode().strip() != rev:
        raise RuntimeError('Run from the pinned we revision')
    required(['git', 'diff', '--quiet', rev, '--', 'cmd', 'internal', 'pkg', 'version', 'go.mod', 'go.sum'], REPO, env)
    providers, files = {}, {}
    for case in oracle['cases'].values():
        rel = case['path']
        if case['origin'].startswith('we '):
            _, source = required(['git', 'show', f'{rev}:{rel}'], REPO, env)
        else:
            source = (args.linux_tree / rel).read_bytes()
        if sha(source) != case['sha256']:
            raise RuntimeError(f'Fixture hash mismatch: {rel}')
        dest = ws / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(source)
        files[rel] = dict(sha256=sha(source), bytes=len(source), lines=len(source.splitlines()), origin=case['origin'])
        ext = 'index-' + case['provider']
        dest = agent/'ext'/ext
        dest.mkdir(parents=True)
        providers[ext] = {}
        for name in ('manifest.yaml', 'main.lua', 'store.lua'):
            _, blob = required(['git', 'show', f'{rev}:extensions/{ext}/{name}'], REPO, env)
            (dest/name).write_bytes(blob)
            providers[ext][name] = sha(blob)

    tool, wrapper = tmp/'outline', tmp/'outline.go'
    wrapper.write_bytes((HERE/'outline.go.in').read_bytes())
    flags = ['-trimpath', '-mod=readonly']
    _, deps = required([go, 'list', '-mod=readonly', '-deps', str(wrapper)], REPO, build_env)
    if b'sqlite' in deps.lower() or b'database/sql' in deps or b'github.com/azorg/we/' in deps:
        raise RuntimeError('D must not link any index host or database packages')
    d_compile, _ = required([go, 'build', *flags, '-o', str(tool), str(wrapper)], REPO, build_env)
    _, modinfo = required([go, 'version', '-m', str(tool)], REPO, build_env)
    toolchain = re.search(rb': (go[0-9.]+)$', modinfo.splitlines()[0]).group(1).decode()
    if tuple(map(int, toolchain[2:].split('.'))) < (1, 27, 5):
        raise RuntimeError('Pass --go pointing to an installed Go 1.27.5+ binary')
    lua_dep = next(line.split()[1:3] for line in modinfo.decode().splitlines()
                   if 'dep\tgithub.com/yuin/gopher-lua\t' in line)
    binary = args.bin or tmp/'we'
    c_compile = None
    if args.bin is None:
        version = required(['git', 'show', f'{rev}:VERSION.txt'], REPO, env)[1].decode().strip()
        link = f'-s -w -X github.com/azorg/we/version.GitHash={rev[:7]} -X github.com/azorg/we/version.Version={version}'
        c_compile, _ = required([go, 'build', *flags, '-ldflags', link, '-o', str(binary), './cmd/we'], REPO, build_env)
    _, ver = required([str(binary), '--version'], ws, cenv)
    _, c_info = required([go, 'version', '-m', str(binary)], REPO, build_env)
    if f'vcs.revision={rev}\n' not in c_info.decode():
        raise RuntimeError('C binary VCS revision must match the frozen snapshot')
    _, grep = required(['grep', '--version'], ws, env)
    ctags = shutil.which('ctags', path=env['PATH'])
    e_version = None
    if ctags:
        _, v = required([ctags, '--version'], ws, env)
        if v.startswith(b'Universal Ctags ') and b'+json' in v:
            e_version = v.decode().splitlines()[0]

    build = []
    for _ in range(3):
        if cstore.exists():
            shutil.rmtree(cstore)
        meta, data = required([str(binary), 'idx', 'build', '--json'], ws, cenv)
        reply = json.loads(data)
        seen = {p['id']: p.get('files', 0) for p in reply.get('providers', [])}
        if reply.get('partial') or seen != {case['provider']: 1 for case in oracle['cases'].values()}:
            raise RuntimeError(f'Unexpected C build coverage: {seen}')
        dbs = list(cstore.rglob('*.sqlite'))
        if len(dbs) != len(seen):
            raise RuntimeError('C store does not contain four provider databases')
        build.append(dict(meta, files=seen, sqlite_bytes=sum(p.stat().st_size for p in dbs),
                          store_bytes=sum(p.stat().st_size for p in cstore.rglob('*') if p.is_file())))

    results = {}
    for lang, case in oracle['cases'].items():
        path, provider = case['path'], case['provider']
        main_lua = agent/'ext'/('index-'+provider)/'main.lua'
        routes = {
            'C': ([str(binary), 'idx', 'file', '--json', '--provider', provider, '--limit', '500', path], cenv),
            'D': ([str(tool), lang, str(main_lua), path], denv),
            'grep': (['grep', '-nE', '--', case['grep_ere'], path], env),
        }
        if e_version:
            routes['E'] = ([ctags, '--options=NONE', '--output-format=json', '--fields=+neZK', '-o', '-', path], env)
        trials = {arm: [] for arm in routes}
        comparisons = []
        timed = True
        for block in range(REPEATS):
            counts = {}
            # Swap which structural route goes first, keeping controls after them.
            order = ['C', 'D'] if block % 2 == 0 else ['D', 'C']
            for arm in order + list(routes)[2:]:
                argv, arm_env = routes[arm]
                meta, data = invoke(argv, ws, arm_env, timed=timed)
                grade, counts[arm] = ({}, None) if meta['rc'] else score(data, case['anchors'], arm, path)
                trials[arm].append(dict(meta, score=grade))
            valid = all(trials[a][-1]['score'].get('exact') == len(case['anchors'])
                        and trials[a][-1]['score'].get('complete') for a in ('C', 'D'))
            same = counts['C'] is not None and counts['C'] == counts['D']
            comparison = dict(equal_row_multisets=same, valid_anchors=valid)
            if not same and counts['C'] is not None and counts['D'] is not None:
                comparison.update(only_C=list((counts['C']-counts['D']).elements()),
                                  only_D=list((counts['D']-counts['C']).elements()))
            comparisons.append(comparison)
            timed = timed and valid and same
        if dstore.exists() or Path(denv['WE_AGENT_DIR']).exists():
            raise RuntimeError('D created agent/store state')
        arms = {}
        for arm, items in trials.items():
            def stable(key):
                first = items[0][key]
                return first if all(r[key] == first for r in items) else [r[key] for r in items]

            arms[arm] = dict(samples_ms=[r['ms'] for r in items], out_bytes=stable('out_bytes'),
                             stderr_bytes=stable('stderr_bytes'), rc=stable('rc'), score=stable('score'))
        medians = {a: round(statistics.median(arms[a]['samples_ms']), 3) for a in ('C', 'D')} if timed else None
        first = comparisons[0]
        results[lang] = dict(path=path, anchors=len(case['anchors']), arms=arms,
                             C_D=first if all(r == first for r in comparisons) else comparisons,
                             equivalent_median_ms=medians)
    return dict(study='RS-0071 C vs D; four-file outline pilot', revision=rev, frozen_at_utc=frozen_at,
                anchors_sha256=sha(snap), runner_sha256=sha(Path(__file__).read_bytes()),
                wrapper_sha256=sha(wrapper.read_bytes()),
                linux_release=oracle['linux_release'], source_files=files, providers=providers,
                C_binary=dict(version=ver.decode().strip(), sha256=sha(binary.read_bytes())),
                D_binary=dict(sha256=sha(tool.read_bytes()), toolchain=toolchain, lua_dependency=lua_dep,
                              no_sqlite_dependencies=True, no_store_or_agent_state=True), grep=grep.decode().splitlines()[0],
                E=e_version or 'SKIP: Universal Ctags with JSON support not found',
                preparation=dict(C_compile=c_compile, D_compile=d_compile, C_clean_builds=build),
                repeats=REPEATS, results=results)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--linux-tree', type=Path, required=True)
    parser.add_argument('--bin', type=lambda s: Path(s).resolve(strict=True), help='we built at the frozen revision')
    parser.add_argument('--go', type=lambda s: Path(s).resolve(strict=True), help='installed Go 1.27.5+ executable (default: go on PATH)')
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='we-rs0071-') as tmp:
        evidence = run(args, Path(tmp))
    rendered = json.dumps(evidence, indent=2, ensure_ascii=True) + '\n'
    if any(str(p) in rendered for p in (REPO, Path(tmp), args.linux_tree.resolve(), Path.home())):
        raise RuntimeError('Output contains an absolute input or private path')
    with args.out.open('x', encoding='utf-8') as f:
        f.write(rendered)


if __name__ == '__main__':
    main()

# EOF: "run.py"
