#!/usr/bin/env python3
# File: "large.py"
"""Replay RS-0071 with larger files, a real warm index, and a source-only oracle."""

import argparse
from collections import Counter
from contextlib import closing
from datetime import datetime, timezone
import io
import json
import os
from pathlib import Path
import platform
import re
import shutil
import sqlite3
import statistics
import sys
import tarfile
import tempfile

sys.dont_write_bytecode = True
from run import HERE, REPO, invoke, required, sha

REPEATS = 9
LIMIT = 500
ORACLE_SHA = '4cce561c861a143b2466ced51504b0d07ac8fab5e29bfa49944dae8a91e180dd'


def fingerprint(rows):
    return sha(json.dumps(sorted(rows), ensure_ascii=True, separators=(',', ':')).encode())


def summary(rows, anchors):
    counts = Counter(rows)
    missing = [a for a in anchors if counts[tuple(a)] != 1]
    return dict(rows=len(rows), unique_rows=len(counts), rows_sha256=fingerprint(rows),
                exact_anchors=len(anchors) - len(missing), missing_anchors=missing,
                actual_for_missing=[dict(expected=a, same_name_count=sum(r[1] == a[1] for r in rows),
                                         overlapping=[r for r in rows if r[1] == a[1] and r[3] <= a[4] and r[4] >= a[3]])
                                    for a in missing])


def difference(left, right):
    a, b = Counter(left), Counter(right)
    def side(counter):
        rows = sorted(counter.elements(), key=lambda r: (r[3], r[4], r[:3]))
        return dict(count=len(rows), sha256=fingerprint(rows), first=rows[:4], last=rows[-4:])

    return dict(equal=a == b, only_C=side(a-b), only_D=side(b-a))


def cli_reply(argv, ws, env, timed, case):
    meta, out = invoke(argv, ws, env, timed=timed)
    body = json.loads(out) if out.strip() else {}
    records = body.get('records') or []
    rows = [(r['kind'], r['name'], r.get('owner', ''), r['start'], r['end']) for r in records]
    complete = (meta['rc'] == 0 and body.get('status') == 'complete' and body.get('truncated') is False
                and all(r['path'] == case['path'] and r['provider'] == case['provider']
                        and r['language'] == case['language'] and r['status'] == 'complete'
                        and not r.get('truncated') for r in records))
    return dict(meta, status=body.get('status'), truncated=body.get('truncated'), complete=complete), rows


def direct_reply(argv, ws, env, timed):
    meta, out = invoke(argv, ws, env, timed=timed)
    body = json.loads(out) if out.strip() else {}
    return dict(meta, status=body.get('status'), complete=meta['rc'] == 0 and body.get('status') == 'complete'), [tuple(r) for r in body.get('rows', [])]


def sql_snapshot(store, path):
    dbs = list(store.rglob('*.sqlite'))
    if len(dbs) != 1:
        raise RuntimeError('Expected exactly one provider database per case')
    with closing(sqlite3.connect(dbs[0].as_uri() + '?mode=ro')) as conn:
        state = conn.execute('SELECT path, sha, status, records FROM files').fetchall()
        rows = conn.execute('SELECT kind, name, owner, start, "end" FROM records WHERE path = ?', (path,)).fetchall()
        meta = conn.execute('SELECT * FROM meta ORDER BY key').fetchall()
        sequence = conn.execute('SELECT * FROM sqlite_sequence ORDER BY name').fetchall()
    if len(state) != 1 or state[0][0] != path or state[0][3] != len(rows):
        raise RuntimeError(f'Unexpected stored file or record count: {path}')
    return state[0], rows, dict(meta_sha256=sha(json.dumps(meta).encode()), sequence=sequence,
                                sqlite_sha256=sha(dbs[0].read_bytes()), sqlite_bytes=dbs[0].stat().st_size,
                                store_bytes=sum(p.stat().st_size for p in store.rglob('*') if p.is_file()))


def without_time(meta):
    return {k: v for k, v in meta.items() if k != 'ms'}


def measure(commands, check, ws, label):
    # The semantic preflight is untimed. An unstable timed result invalidates the entire series.
    first = check(commands, ws, False, ('C', 'D'))
    status = dict(preflight=first['evidence'], equivalent=first['valid'], measurements=None)
    if not first['valid']:
        return status
    samples = {'C': [], 'D': []}
    for i in range(REPEATS):
        trial = check(commands, ws, True, ('D', 'C') if i % 2 else ('C', 'D'))
        if not trial['valid'] or trial['evidence'] != first['evidence']:
            status.update(equivalent=False, unstable_trial=i + 1, unstable_evidence=trial['evidence'])
            return status
        for arm in samples:
            samples[arm].append(trial['ms'][arm])
    med = {arm: statistics.median(times) for arm, times in samples.items()}
    status['measurements'] = dict(task=label, samples_ms=samples, median_ms=med,
                                  C_over_D=round(med['C']/med['D'], 3))
    return status


def case_run(case, ws, cenv, denv, binary, tool, sym_tool, profiler, main, src, control):
    path, anchors, probe = case['path'], case['anchors'], case.get('probe')
    c_base = [str(binary), 'idx']
    d_cmd = [str(tool), case['language'], str(main), path]
    def c_cmd(action, limit, term):
        return c_base + [action, '--json', '--provider', case['provider'], '--limit', str(limit), term]

    build, out = required(c_base + ['build', '--json', '--provider', case['provider']], ws, cenv)
    build_doc = json.loads(out)
    provider = build_doc['providers'][0]
    store = Path(cenv['WEIDX_STORE_DIR'])
    if provider['id'] != case['provider'] or provider.get('files') != 1 or len(build_doc['providers']) != 1:
        raise RuntimeError(f'Unexpected C build coverage: {path}')
    state, stored, before = sql_snapshot(store, path)
    if state[1] != case['sha256'] or provider.get('records', 0) != len(stored):
        raise RuntimeError(f'Unexpected C build fingerprint/count: {path}')

    _, full_direct = direct_reply(d_cmd, ws, denv, False)

    def compare(commands, cwd, timed, order):
        meta, rows = {}, {}
        task, term = commands
        target = anchors if task == 'file' else [a for a in anchors if a[1] == term]
        for arm in order:
            if arm == 'C':
                meta[arm], rows[arm] = cli_reply(c_cmd(task, LIMIT, term), cwd, cenv, timed, case)
            else:
                cmd = d_cmd if task == 'file' else [str(sym_tool), *d_cmd[1:], term]
                meta[arm], rows[arm] = direct_reply(cmd, cwd, denv, timed)
        vs = difference(rows['C'], rows['D'])
        grades = {a: summary(rows[a], target) for a in rows}
        stored_target = stored if task == 'file' else [r for r in stored if r[1] == term]
        direct_target = full_direct if task == 'file' else [r for r in full_direct if r[1] == term]
        valid = (bool(target) and vs['equal'] and state[2] == 'complete'
                 and Counter(rows['C']) == Counter(stored_target) and Counter(rows['D']) == Counter(direct_target)
                 and all(meta[a]['complete'] and grades[a]['exact_anchors'] == len(target) for a in rows))
        return dict(valid=valid, ms={a: meta[a]['ms'] for a in rows},
                    evidence=dict(C=without_time(meta['C']), D=without_time(meta['D']),
                                  grades=grades, C_vs_D=vs, db_vs_D=difference(stored_target, rows['D'])))

    outline = measure(('file', path), compare, ws, 'full file')
    symbol = measure(('sym', probe), compare, ws, 'all exact-name hits in the one-file workspace') if probe else None
    caps = {}
    default_meta, default_rows = cli_reply(c_cmd('file', LIMIT, path), ws, cenv, False, case)
    for limit in (1, LIMIT, LIMIT + 1):
        meta, rows = cli_reply(c_cmd('file', limit, path), ws, cenv, False, case)
        caps[str(limit)] = dict(without_time(meta), rows=len(rows), rows_sha256=fingerprint(rows),
                                first=rows[0] if rows else None, last=rows[-1] if rows else None,
                                matches_ordered_max_prefix=rows == default_rows[:min(limit, LIMIT)])
    if caps[str(LIMIT + 1)] != caps[str(LIMIT)]:
        raise RuntimeError(f'Expected CLI clamp at {LIMIT}: {path}')
    if default_meta['rc'] == 0 and len(stored) > LIMIT:
        if not default_meta['truncated'] or len(default_rows) != LIMIT:
            raise RuntimeError(f'Unexpected successful capped reply: {path}')

    parse_ms = None
    if outline['equivalent'] or (symbol and symbol['equivalent']):
        parse_ms = []
        for _ in range(REPEATS):
            _, blob = required([str(profiler), *d_cmd[1:]], ws, denv)
            body = json.loads(blob)
            if fingerprint([tuple(r) for r in body['rows']]) != outline['preflight']['grades']['D']['rows_sha256']:
                raise RuntimeError(f'Parse-only instrumentation changed results: {path}')
            parse_ms.append(round(body['parse_ns']/1e6, 3))
    state_after, rows_after, after = sql_snapshot(store, path)
    if state_after != state or Counter(rows_after) != Counter(stored) or before != after:
        raise RuntimeError(f'Expected unchanged warm generation and database: {path}')
    if Path(denv['WEIDX_STORE_DIR']).exists() or Path(denv['WE_AGENT_DIR']).exists():
        raise RuntimeError('D wrote profile or store state')
    return dict(**case, control=control, bytes=len(src), lines=src.count(b'\n') + int(not src.endswith(b'\n')),
                build=dict(build, provider_status=provider['status'], partial=bool(build_doc.get('partial')),
                           contents_status=state[2], stored_records=len(stored), **before),
                warm_db_unchanged=True, outline=outline, symbol=symbol, file_limit_probes=caps,
                D_parse_only_ms=dict(samples=parse_ms, median_ms=statistics.median(parse_ms)) if parse_ms else None)


def instrument(source):
    # Instrument only the temporary diagnostic binary; the main D executable is byte-for-byte the prototype source.
    def replace(old, new):
        nonlocal source
        if source.count(old) != 1:
            raise RuntimeError('Prototype no longer matches instrumentation points')
        source = source.replace(old, new)
    replace(b'type reply struct {', b'type reply struct {\n\tParseNS int64 `json:"parse_ns"`')
    replace(b'\tif err := vm.CallByParam(lua.P{Fn: desc.RawGetString(entry)',
            b'\tstartParse := time.Now()\n\tif err := vm.CallByParam(lua.P{Fn: desc.RawGetString(entry)')
    replace(b'\tstatus, rows :=', b'\tparseNS := time.Since(startParse).Nanoseconds()\n\tstatus, rows :=')
    replace(b'out := reply{Status:', b'out := reply{ParseNS: parseNS, Status:')
    return source


def filter_symbols(source):
    # Preserve the prototype analysis and filter only the response before serialization.
    original = b'if len(os.Args) != 4 {'
    encode = b'\t\terr = json.NewEncoder(os.Stdout).Encode(out)'
    if source.count(original) != 1 or source.count(encode) != 1:
        raise RuntimeError('Prototype no longer matches exact-name wrapper points')
    return source.replace(original, b'if len(os.Args) != 5 {').replace(
        b'usage: outline LANGUAGE PROVIDER_MAIN SOURCE', b'usage: outline LANGUAGE PROVIDER_MAIN SOURCE NAME').replace(
        encode, b'\t\tselected := out.Rows[:0]\n\t\tfor _, row := range out.Rows {\n'
        b'\t\t\tif name, ok := row[1].(lua.LString); ok && string(name) == os.Args[4] {\n'
        b'\t\t\t\tselected = append(selected, row)\n'
        b'\t\t\t}\n\t\t}\n\t\tout.Rows = selected\n' + encode)


def run(go, linux, tmp):
    oracle_blob = (HERE/'large-anchors.json').read_bytes()
    if sha(oracle_blob) != ORACLE_SHA:
        raise RuntimeError('Frozen source-only oracle SHA-256 changed')
    oracle = json.loads(oracle_blob)
    rev = oracle['revision']
    pilot_blob = (HERE/'anchors.json').read_bytes()
    pilot = json.loads(pilot_blob)
    if rev != pilot['revision'] or oracle['linux_release'] != pilot['linux_release']:
        raise RuntimeError('Baseline and challenge snapshots must match')
    cases = [(dict(v, language=lang), True) for lang, v in pilot['cases'].items()] + [(v, False) for v in oracle['cases']]
    home = tmp/'home'
    home.mkdir()
    iso = dict(PATH=os.defpath, HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
               WE_MANAGED_POLICY=str(home/'managed.yaml'),
               **{f'XDG_{name}_HOME': str(home/name.lower()) for name in ('CONFIG', 'DATA', 'CACHE', 'STATE')})
    build_env = {k: os.environ[k] for k in ('PATH', 'HOME', 'GOPATH', 'GOMODCACHE', 'GOCACHE') if k in os.environ}
    build_env.update(GOENV='off', GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
                     CGO_ENABLED='0', LC_ALL='C')
    version = required([go, 'version'], REPO, build_env)[1].decode().strip()
    version_numbers = re.search(r'\bgo(\d+\.\d+\.\d+)\b', version)
    if not version_numbers or tuple(map(int, version_numbers[1].split('.'))) < (1, 27, 5):
        raise RuntimeError('Pass --go pointing to an installed Go 1.27.5+ executable')
    archive = required(['git', 'archive', rev, 'cmd', 'internal', 'pkg', 'redact', 'version', 'go.mod', 'go.sum', 'VERSION.txt'], REPO, iso)[1]
    product = tmp/'product'
    with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
        tar.extractall(product, filter='data')
    binary, tool, sym_tool, profiler = (tmp/name for name in ('we', 'outline', 'exact-symbol', 'parse-profile'))
    wrapper, sym_src, profile_src = (tmp/name for name in ('outline.go', 'symbol.go', 'profile.go'))
    prototype = (HERE/'outline.go.in').read_bytes()
    wrapper.write_bytes(prototype)
    sym_src.write_bytes(filter_symbols(prototype))
    profile_src.write_bytes(instrument(prototype))
    for variant in (wrapper, sym_src, profile_src):
        deps = required([go, 'list', '-mod=readonly', '-deps', str(variant)], product, build_env)[1]
        if b'sqlite' in deps.lower() or b'database/sql' in deps or b'github.com/azorg/we/' in deps:
            raise RuntimeError('D must not link any index host or database packages')
    flags = ['-trimpath', '-mod=readonly', '-buildvcs=false']
    link = f'-s -w -X github.com/azorg/we/version.GitHash={rev[:7]} -X github.com/azorg/we/version.Version=' + (product/'VERSION.txt').read_text().strip()
    builds = dict(C=required([go, 'build', *flags, '-ldflags', link, '-o', str(binary), './cmd/we'], product, build_env)[0],
                  D=required([go, 'build', *flags, '-o', str(tool), str(wrapper)], product, build_env)[0],
                  D_symbol=required([go, 'build', *flags, '-o', str(sym_tool), str(sym_src)], product, build_env)[0],
                  profiler=required([go, 'build', *flags, '-o', str(profiler), str(profile_src)], product, build_env)[0])
    agent = tmp/'agent'
    providers = {}
    for provider in sorted({case['provider'] for case, _ in cases}):
        ext = f'index-{provider}'
        dest = agent/'ext'/ext
        dest.mkdir(parents=True)
        providers[provider] = {}
        for name in ('manifest.yaml', 'main.lua', 'store.lua'):
            _, blob = required(['git', 'show', f'{rev}:extensions/{ext}/{name}'], REPO, iso)
            (dest/name).write_bytes(blob)
            providers[provider][name] = sha(blob)
    results = []
    for i, (case, control) in enumerate(cases):
        path = case['path']
        if case['origin'].startswith('we '):
            _, source = required(['git', 'show', f'{rev}:{path}'], REPO, iso)
        else:
            source = (linux/path).read_bytes()
        if sha(source) != case['sha256']:
            raise RuntimeError(f'Fixture hash mismatch: {path}')
        ws = tmp/f'work-{i}'
        dest = ws/path
        dest.parent.mkdir(parents=True)
        dest.write_bytes(source)
        cenv = dict(iso, WE_AGENT_DIR=str(agent), WEIDX_STORE_DIR=str(tmp/f'store-{i}'), WEIDX_QUOTA_MB='128')
        denv = dict(iso, WE_AGENT_DIR=str(tmp/'profile-D-denied'), WEIDX_STORE_DIR=str(tmp/'store-D-denied'))
        main = agent/'ext'/f"index-{case['provider']}"/'main.lua'
        results.append(case_run(case, ws, cenv, denv, binary, tool, sym_tool, profiler, main, source, control))
    return dict(study='RS-0071 larger single-file challenge', revision=rev, linux_release=oracle['linux_release'],
                recorded_utc=datetime.now(timezone.utc).isoformat(), platform=f'{platform.system()} {platform.machine()}',
                oracle_sha256=sha(oracle_blob), control_oracle_sha256=sha(pilot_blob), runner_sha256=sha(Path(__file__).read_bytes()),
                shared_runner_sha256=sha((HERE/'run.py').read_bytes()), prototype_sha256=sha(prototype),
                symbol_source_sha256=sha(sym_src.read_bytes()), profiler_source_sha256=sha(profile_src.read_bytes()),
                providers=providers, go=version, compilation_ms={a: m['ms'] for a, m in builds.items()},
                binaries_sha256=dict(C=sha(binary.read_bytes()), D=sha(tool.read_bytes()),
                                     D_symbol=sha(sym_tool.read_bytes()), profiler=sha(profiler.read_bytes())),
                D_links_no_sqlite_or_index_host=True, repeats=REPEATS, query_limit=LIMIT, analyzer_row_limit=220000,
                results=results)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--go', type=lambda s: str(Path(s).resolve(strict=True)), default=shutil.which('go'))
    parser.add_argument('--linux-tree', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    if args.go is None:
        parser.error('Go is required')
    with tempfile.TemporaryDirectory(prefix='we-rs0071-large-') as temp:
        evidence = run(args.go, args.linux_tree, Path(temp))
    rendered = json.dumps(evidence, indent=2, ensure_ascii=True) + '\n'
    if any(str(p) in rendered for p in (REPO, Path(temp), args.linux_tree.resolve(), Path.home(), args.go)):
        raise RuntimeError('Output contains an absolute input or private path')
    with args.out.open('x', encoding='utf-8') as f:
        f.write(rendered)


if __name__ == '__main__':
    main()

# EOF: "large.py"
