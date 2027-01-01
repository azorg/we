#!/usr/bin/env python3
# File: "cross.py"
"""Offline RS-0071 replay; see --help. Requires cached Go modules and Linux fixtures."""

import argparse
from collections import Counter
from datetime import datetime, timezone
import io
import json
import math
import os
from pathlib import Path
import platform
import random
import selectors
import shutil
import statistics
import subprocess
import sys
import tarfile
import tempfile
import time

sys.dont_write_bytecode = True
from run import HERE, REPO, invoke, required, sha

BLOCKS = 7
LIMIT = 500
PROVIDERS = {'go': 'go', 'lua': 'lua', 'c': 'c-family', 'rust': 'rust'}
ARMS = ('C', 'D_scan', 'D_memo')


def prepare_wrapper(tmp):
    # Reuse the outline parser/validation verbatim, splitting VM setup from
    # source parsing so a query pays for one Lua VM per provider, not per file.
    data = (HERE / 'outline.go.in').read_text()
    prefix, rest = data.split('func outline(language, provider, source string) (reply, error) {\n')
    setup, prepare = rest.split('\tctx, cancel :=', 1)
    deadline, prepare = prepare.split('\tfn, err := vm.LoadString(chunk)', 1)
    prepare, parse = ('\tfn, err := vm.LoadString(chunk)' + prepare).split('\tentry, returns :=', 1)
    parse = ('\tentry, returns :=' + parse).split('\nfunc main()', 1)[0]
    prefix = prefix.replace('\t"encoding/json"\n', '')
    setup = setup.replace('\tsrc := mustRead(source)\n', '').replace('\tdefer vm.Close()\n', '')
    setup = setup.replace('return reply{}, fmt.Errorf', 'return nil, nil, fmt.Errorf')
    prepare = prepare.replace('return reply{}, err', 'vm.Close()\n\t\treturn nil, nil, err')
    wrapper = (prefix + 'func prepareAnalyzer(language, provider string) (*lua.LState, lua.LValue, error) {\n'
               + setup + '\tctx, cancel :=' + deadline + prepare
               + '\tentry := "analyze"\n\tif language == "go" {\n\t\tentry = "parse"\n\t}\n'
               + '\treturn vm, desc.RawGetString(entry), nil\n}\n\n'
               + 'func parseSource(vm *lua.LState, fn lua.LValue, language, source string) (reply, error) {\n'
               + '\tsrc := mustRead(source)\n\tctx, cancel :=' + deadline
               + parse.replace('entry, returns := "analyze", 2', 'returns := 2')
               .replace('entry, returns = "parse", 3', 'returns = 3').replace('desc.RawGetString(entry)', 'fn')
               .replace('\tstatus, rows :=', '\tdefer vm.Pop(returns)\n\tstatus, rows :='))
    outline, cross = tmp/'outline.go', tmp/'cross.go'
    outline.write_text(wrapper)
    shutil.copyfile(HERE/'cross.go.in', cross)
    return outline, cross


def normalized(rows):
    return Counter((r['path'], r['language'], r['kind'], r['name'], r.get('owner', ''),
                    r['start'], r['end']) for r in rows)


def c_records(raw, files):
    body = json.loads(raw)
    rows = body['records'] or []
    if (body['status'] != 'complete' or body.get('truncated') or len(rows) >= LIMIT
            or any(r['status'] != 'complete' or r.get('truncated')
                   or r.get('language') != files.get(r['path'], {}).get('language')
                   or r.get('provider') != PROVIDERS.get(r['language']) for r in rows)):
        raise ValueError('Incomplete, capped, or out-of-corpus C reply')
    return rows


def check_build(raw, expected, action):
    body = json.loads(raw)
    providers = body['providers']
    if (body.get('partial') or body.get('stale') or len(providers) != len(expected)
            or {p['id']: p.get('files', 0) for p in providers} != expected
            or any(p['status'] != 'complete' or (action == 'check' and p['state'] != 'fresh')
                   for p in providers)):
        raise ValueError(f'Unexpected {action} coverage or freshness')
    return body['records']


def receive(proc, q):
    proc.stdin.write(q.encode('ascii') + b'\n')
    output = bytearray()
    with selectors.DefaultSelector() as poll:
        poll.register(proc.stdout, selectors.EVENT_READ)
        while not output.endswith(b'\n'):
            if len(output) > 2**20 or not poll.select(timeout=30):
                raise RuntimeError('D_memo response too large or timed out')
            chunk = os.read(proc.stdout.fileno(), 65536)
            if not chunk:
                raise RuntimeError('D_memo exited before its response')
            output.extend(chunk)
    return output


def benchmark(args, tmp):
    frozen = (HERE/'cross.json').read_bytes()
    spec = json.loads(frozen)
    rev, queries = spec['revision'], spec['queries']
    ws, home, agent, store, src = [tmp/name for name in ('work', 'home', 'agent', 'store', 'src')]
    for directory in (ws, home, agent, src):
        directory.mkdir()
    env = dict(PATH=os.defpath, HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
               WE_MANAGED_POLICY=str(home/'managed.yaml'),
               **{f'XDG_{name}_HOME': str(home/name.lower()) for name in ('CONFIG', 'DATA', 'CACHE', 'STATE')})
    cenv = dict(env, WE_AGENT_DIR=str(agent), WEIDX_STORE_DIR=str(store), WEIDX_QUOTA_MB='128')
    denv = dict(env, WE_AGENT_DIR=str(tmp/'no-agent-D'), WEIDX_STORE_DIR=str(tmp/'no-store-D'))
    build_env = {key: os.environ[key] for key in ('PATH', 'HOME', 'GOPATH', 'GOMODCACHE', 'GOCACHE') if key in os.environ}
    build_env.update(GOENV='off', GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
                     CGO_ENABLED='0', LC_ALL='C')
    go = str(args.go or shutil.which('go') or 'go')

    def git(*argv):
        return required(['git', '--no-replace-objects', *argv], REPO, env)[1]

    # Build from selected tracked paths of the frozen snapshot, not live code.
    with tarfile.open(fileobj=io.BytesIO(git('archive', rev, 'cmd', 'internal', 'pkg', 'version', 'redact',
                                             'VERSION.txt', 'go.mod', 'go.sum'))) as archive:
        archive.extractall(src, filter='data')
    manifest, files, providers, expected = [], {}, {}, {}
    langs = spec['we_files'] | spec['linux_files']
    for lang, paths in langs.items():
        provider = PROVIDERS[lang]
        ext = agent/'ext'/('index-' + provider)
        ext.mkdir(parents=True)
        providers[provider] = {}
        for name in ('manifest.yaml', 'main.lua', 'store.lua'):
            content = git('show', f'{rev}:extensions/index-{provider}/{name}')
            (ext/name).write_bytes(content)
            providers[provider][name] = sha(content)
        for rel in paths:
            if isinstance(paths, list):
                source = git('show', f'{rev}:{rel}')
            else:
                source = (args.linux_tree/rel).read_bytes()
                if sha(source) != paths[rel]:
                    raise ValueError(f'Linux input hash mismatch: {rel}')
            dest = ws/rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(source)
            files[rel] = dict(language=lang, sha256=sha(source), bytes=len(source), lines=len(source.splitlines()))
        manifest.append(dict(language=lang, provider_main=str(ext/'main.lua'), paths=list(paths)))
        expected[provider] = len(paths)
    manifest_path = tmp/'manifest.json'
    manifest_path.write_text(json.dumps(manifest))
    we, d = tmp/'we', tmp/'cross'
    outline, cross = prepare_wrapper(tmp)
    d_sources = [str(outline), str(cross)]
    _, deps = required([go, 'list', '-mod=readonly', '-deps', *d_sources], src, build_env)
    if any(forbidden in deps.lower() for forbidden in (b'sqlite', b'database/sql', b'github.com/azorg/we/')):
        raise RuntimeError('D unexpectedly links an index host or database')
    flags = ['-trimpath', '-mod=readonly', '-buildvcs=false']
    ver = (src/'VERSION.txt').read_text().strip()
    link = f'-s -w -X github.com/azorg/we/version.GitHash={rev[:7]} -X github.com/azorg/we/version.Version={ver}'
    compile_c, _ = required([go, 'build', *flags, '-ldflags', link, '-o', str(we), './cmd/we'], src, build_env)
    compile_d, _ = required([go, 'build', *flags, '-o', str(d), *d_sources], src, build_env)
    _, info = required([go, 'version', '-m', str(d)], src, build_env)
    lua_version = next(line.split()[2] for line in info.decode().splitlines()
                       if 'dep\tgithub.com/yuin/gopher-lua\t' in line)
    _, cinfo = required([go, 'version', '-m', str(we)], src, build_env)
    if f'dep\tgithub.com/yuin/gopher-lua\t{lua_version}\t' not in cinfo.decode():
        raise RuntimeError('C and D use different GopherLua versions')
    idx = [str(we), 'idx']
    builds = []
    for _ in range(3):
        if store.exists():
            shutil.rmtree(store)
        run, raw = required(idx + ['build', '--json'], ws, cenv)
        count = check_build(raw, expected, 'build')
        dbs = list(store.rglob('*.sqlite'))
        if len(dbs) != len(expected):
            raise RuntimeError('Unexpected SQLite file count')
        builds.append([run['ms'], count, sum(p.stat().st_size for p in dbs),
                       sum(p.stat().st_size for p in store.rglob('*') if p.is_file())])
    check_build(required(idx + ['check', '--json'], ws, cenv)[1], expected, 'check')

    def c(q):
        meta, raw = invoke(idx + ['sym', '--json', '--limit', str(LIMIT), q], ws, cenv)
        # The CLI uses exit 1 for a successful empty result. Its JSON
        # envelope must still say complete and contain no records.
        if meta['rc'] not in (0, 1) or meta['stderr_bytes']:
            raise RuntimeError(f'Unexpected C exit status for {q}: {meta}')
        if (meta['rc'] == 0) != bool(json.loads(raw)['records']):
            raise RuntimeError(f'C exit status and result disagree for {q}')
        return meta, raw

    def scan(q):
        return required([str(d), 'scan', str(manifest_path), q], ws, denv)

    evidence = dict(study='RS-0071 cross-file sym', revision=rev, platform=[platform.system(), platform.machine()],
                    utc=datetime.now(timezone.utc).isoformat(timespec='seconds'),
                    python=platform.python_version(), go=info.decode().splitlines()[0].split()[-1], gopher_lua=lua_version,
                    hashes={p.name: sha(p.read_bytes()) for p in (HERE/'cross.py', HERE/'cross.go.in', HERE/'outline.go.in',
                                                                  HERE/'run.py', we, d)},
                    frozen_sha256=sha(frozen), source=files, providers=providers, linux_release=spec['linux_release'],
                    files_per_provider=expected, clean_build_fields=['ms', 'records', 'sqlite_bytes', 'store_bytes'],
                    clean_builds=builds, compile_ms=dict(C=compile_c['ms'], D=compile_d['ms']),
                    semantic_probes=spec['semantic_probes'],
                    limits=['19-file curated slice; not a workspace scale curve.',
                            'Shared analyzers can miss the same declarations; anchors are sampled only.',
                            'Owner is a literal receiver/type/scope label, not a symbol identity. Per-provider '
                            'fallback can mix unrelated substring hits with exact hits in other languages.',
                            'Memo assumes an immutable corpus, no freshness checks or invalidation, and no '
                            'reuse across processes. No memory, edits, maintenance, or agent task quality measured.'])

    observations = {}
    schedules, timings = [], []
    rng = random.Random(710071)
    # First block is an untabulated preflight: do not publish performance for
    # unequal answers. Every measured response must still match the preflight.
    for block in range(-1, BLOCKS):
        order = list(queries)
        if block >= 0:
            rng.shuffle(order)
        samples = {a: [] for a in ARMS}
        proc = None
        try:
            for i, q in enumerate(order):
                outputs = {}
                rotation = (block + i) % len(ARMS)
                arm_order = ARMS[rotation:] + ARMS[:rotation]
                for arm in arm_order:
                    if arm == 'D_memo':
                        start = time.perf_counter_ns()
                        if proc is None:
                            proc = subprocess.Popen([str(d), 'memo', str(manifest_path), '-'], cwd=ws, env=denv,
                                                    stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                                    stderr=None, bufsize=0)
                        raw = receive(proc, q)
                        elapsed = round((time.perf_counter_ns() - start) / 1e6, 3)
                        outputs[arm] = normalized(json.loads(raw))
                    else:
                        meta, raw = (c if arm == 'C' else scan)(q)
                        elapsed = meta['ms']
                        outputs[arm] = normalized(c_records(raw, files) if arm == 'C' else json.loads(raw))
                    samples[arm].append(elapsed)
                rows = outputs['C']
                anchors = [(p, files[p]['language'], k, n, o, s, e) for p, k, n, o, s, e in queries[q]]
                missing = [a for a in anchors if rows[a] != 1]
                same = all(rows == outputs[a] for a in ARMS)
                if not same or missing or (not anchors and rows):
                    evidence.update(status='not_equivalent', failure=dict(query=q, block=block, missing=missing,
                                    rows={a: sorted(r.elements()) for a, r in outputs.items()}))
                    return evidence
                digest = sha(json.dumps(sorted(rows.elements()), separators=(',', ':')).encode())
                if block < 0:
                    observations[q] = dict(rows=sorted(rows.elements()), sha256=digest, anchors=len(anchors))
                elif digest != observations[q]['sha256']:
                    raise ValueError(f'Unstable normalized output for {q}')
            proc.stdin.close()
            if proc.wait(timeout=30) != 0:
                raise RuntimeError('D_memo exited nonzero')
        finally:
            if proc is not None:
                if proc.poll() is None:
                    proc.kill()
                    proc.wait()
                proc.stdin.close()
                proc.stdout.close()
        if block >= 0:
            schedules.append(order)
            timings.append(samples)

    check_build(required(idx + ['check', '--json'], ws, cenv)[1], expected, 'check')
    if any(Path(denv[k]).exists() for k in ('WE_AGENT_DIR', 'WEIDX_STORE_DIR')):
        raise RuntimeError('D created an agent directory or store')
    evidence.update(status='equivalent', queries=observations, schedules=schedules, samples_ms=timings,
                    equivalent_measured_queries=BLOCKS * len(queries), no_D_store=True, fresh_before_after=True,
                    summary=summarize(builds, timings))
    return evidence


def summarize(builds, timings):
    median = statistics.median
    n = len(timings[0]['C'])
    weighted = {a: median(sum(t[a]) / n for t in timings) for a in ('C', 'D_scan')}
    warm = median(sum(t['D_memo'][1:]) / (n-1) for t in timings)
    first = median(t['D_memo'][0] for t in timings)
    cold = median(b[0] for b in builds)
    slope = weighted['D_scan'] - weighted['C']
    batch = {a: median(sum(t[a]) for t in timings) for a in ARMS}
    session_margin = batch['D_memo'] - batch['C']
    memo_margin = first - weighted['C']

    def crossover(margin):
        return max(1, math.ceil(cold / margin)) if margin > 0 else None

    return dict(build_ms=cold, batch_median_ms={a: round(x, 3) for a, x in batch.items()},
                per_query_median_block_mean_ms={a: round(x, 3) for a, x in weighted.items()},
                memo_first_median_ms=round(first, 3), memo_warm_median_block_mean_ms=round(warm, 3),
                C_vs_scan_break_even_queries=crossover(slope),
                C_vs_memo_break_even_queries=(max(1, math.ceil((cold + warm - first) / (warm - weighted['C'])))
                                             if warm > weighted['C'] else None),
                C_vs_memo_break_even_eight_query_sessions=crossover(session_margin),
                C_vs_memo_break_even_single_query_sessions=crossover(memo_margin),
                model='C=B+N*c, scan=N*d, memo=f+(N-1)*m; typical block rates; null=no sustained crossover. '
                      'Repeated-session estimates amortize B once and compare median measured session totals '
                      '(for one query, the median memo first response vs typical C query). '
                      'Excludes compile and profile setup; memo teardown not measured.')


def main():
    parser = argparse.ArgumentParser(description=__doc__, epilog='From the repository root, run: python3 '
        'bench/index-navigation/rs0071/cross.py --linux-tree /path/to/linux-7.3.11 --out /tmp/cross.json. '
        'Use --go if PATH contains a toolchain launcher rather than installed Go 1.27.5+.')
    parser.add_argument('--go', type=Path, help='installed Go executable (default: go on PATH)')
    parser.add_argument('--linux-tree', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True, help='new file; parent directory must exist')
    args = parser.parse_args()
    if args.go is not None:
        args.go = args.go.resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix='we-rs0071-cross-') as directory:
        evidence = benchmark(args, Path(directory))
    evidence['method'] = ('C is the real CLI with a warm SQLite store (including normal provider freshness work); '
                          'D_scan is one process per query, re-reading and parsing ALL frozen files, with parallel '
                          'providers and one VM per provider; D_memo uses the same parser once per block, retains '
                          'its row maps, then receives one query per stdin line. No source changes or OS cache flush. '
                          'Each provider chooses case-sensitive exact name before substring fallback. Compare '
                          'multisets of path, language, kind, name, owner and inclusive lines, excluding wrapper '
                          'fields/order. Times include command startup where applicable and response I/O, not '
                          'Python validation. Rotate arm order by (zero-based block + query position) mod 3; '
                          'no BigPC, model or network calls.')
    rendered = json.dumps(evidence, separators=(',', ':'), ensure_ascii=True) + '\n'
    if any(str(p) in rendered for p in (REPO, Path(directory), args.linux_tree.resolve(), Path.home())):
        raise RuntimeError('Output contains an absolute input or private path')
    with args.out.open('x', encoding='utf-8') as f:
        f.write(rendered)
    if evidence['status'] != 'equivalent':
        raise SystemExit('Normalization or anchor check failed; timing withheld')


if __name__ == '__main__':
    main()

# EOF: "cross.py"
