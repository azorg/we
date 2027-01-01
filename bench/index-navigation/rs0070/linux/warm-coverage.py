#!/usr/bin/env python3
# File: "warm-coverage.py"
"""Run a fixed Linux warm CLI series, writing only to a new private directory."""
import argparse
from collections import Counter
from contextlib import closing
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import sqlite3
import statistics
import subprocess as sp
import sys

from run import HERE, OUT_BASE, PROVIDERS, answer, checked_file, digest, now, run, save

EXT = {'c-family': {'c', 'h', 'cc', 'cpp', 'cxx', 'hpp', 'hh', 'hxx', 'h++', 'c++'}, 'rust': {'rs'}}
SKIP = set('.git bin vendor node_modules testdata dist logs .cache build .venv __pycache__ coverage .we'.split())
PRIVATE = ('.git', '.we', '.ssh', '*.key', '*.pem', '*.p12', '*.pfx', '*.kdbx',
           'auth.yaml', 'credentials', 'credentials.json', '.env', '.env.*', '.netrc',
           '.npmrc', '.pypirc', 'id_rsa*', 'id_ed25519*', 'id_ecdsa*', 'id_dsa')
EXT_FILES = ('manifest.yaml', 'main.lua', 'store.lua', 'doc.lua')
LIMIT = 200
TIMEOUT = 65


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def key(path):
    return sha(os.fsencode(path))[:16]


def lines_hash(paths):
    return sha(''.join(path + '\n' for path in sorted(paths)).encode())


def signature(path):
    checked_file(path.parent, path.name)
    st = path.stat()
    require(not any(os.path.lexists(str(path) + s) for s in ('-wal', '-shm', '-journal')),
            'Expected idle SQLite without sidecars')
    return st.st_dev, st.st_ino, st.st_size, st.st_mtime_ns, st.st_ctime_ns


def excluded(rel):
    if any(part in SKIP for part in rel.parts[:-1]) or rel.parts[:3] == ('doc', 'ai', 'index'):
        return 'excluded_directory'
    if any(ord(c) < 32 or ord(c) == 127 or c == '\\' for c in rel.as_posix()):
        return 'invalid_path'
    return None


def enumerate_paths(tree):
    """Independent filesystem census; no DB or we CLI input."""
    counts, scopes = Counter(), {p: {} for p in PROVIDERS}

    def walk_error(exc):
        raise exc

    for directory, dirs, files in os.walk(tree, followlinks=False, onerror=walk_error):
        parent = Path(directory)
        links = [name for name in dirs if (parent / name).is_symlink()]
        for name in links:
            dirs.remove(name)
        for name in files + links:
            path = parent / name
            rel = path.relative_to(tree)
            suffix = path.suffix.lower().lstrip('.')
            provider = next((p for p, exts in EXT.items() if suffix in exts), None)
            if path.is_symlink():
                counts['symlinks'] += 1
                reason = 'symlink'
            elif not path.is_file():
                counts['other_nonregular'] += 1
                reason = 'nonregular'
            else:
                counts['regular_files'] += 1
                reason = excluded(rel)
            if provider:
                scopes[provider][rel.as_posix()] = (suffix, reason)
    return counts, scopes


def coverage(tree, source_scopes, dbs, out):
    counts, scopes = enumerate_paths(tree)
    report, manifests = {}, {}
    for p in PROVIDERS:
        candidates = scopes[p]
        require(candidates == source_scopes[p], f'{p}: private copy changed the P2 path census')
        with closing(sqlite3.connect(dbs[p].as_uri() + '?mode=ro&immutable=1', uri=True)) as db:
            rows = dict(db.execute('SELECT path, status FROM files'))
        scan = {path for path, (_, reason) in candidates.items() if reason is None}
        text, rejected = set(), Counter()
        for rel in sorted(scan):
            path = checked_file(tree, rel)
            if path.stat().st_size > 32 << 20:
                rejected['too_large'] += 1
                continue
            try:
                if b'\0' in path.read_bytes():
                    rejected['binary_nul'] += 1
                    continue
            except PermissionError:
                rejected['unreadable'] += 1
                continue
            text.add(rel)
        manifest = {path for path, status in rows.items() if status != 'skipped'}
        require(manifest <= text, f'{p}: manifest contains a noneligible path; not running grep')
        manifests[p] = sorted(manifest)
        (out / f'{p}.manifest.txt').write_text(''.join(x + '\n' for x in manifests[p]))
        save(out / f'{p}.gaps.json', dict(scan_missing_from_db=sorted(scan - rows.keys()),
                                         eligible_missing_from_manifest=sorted(text - manifest),
                                         index_rows_outside_scan=sorted(rows.keys() - scan),
                                         outside_scan={path: reason for path, (_, reason) in candidates.items() if reason}))
        report[p] = dict(extension_candidates=len(candidates), extensions=Counter(ext for ext, _ in candidates.values()),
                         excluded_before_scan=Counter(reason for _, reason in candidates.values() if reason),
                         scan_eligible=len(scan), read_rejections=rejected, eligible_text=len(text),
                         files_table_status=Counter(rows.values()), grep_manifest=len(manifest),
                         manifest_sha256=lines_hash(manifest), eligible_sha256=lines_hash(text),
                         scan_missing_from_db=len(scan - rows.keys()), db_outside_scan=len(rows.keys() - scan),
                         eligible_missing_from_manifest=len(text - manifest),
                         excluded_candidate_dirs=Counter(Path(path).parent.name for path, (_, reason)
                                                        in candidates.items() if reason == 'excluded_directory'))
    return dict(private_tree_counts=counts, providers=report), manifests


def grep(case, tree, manifests, env):
    head = ['/usr/bin/grep', '-I', '-H', '-F', '-n', '-Z', '-e', case['q'], '--']
    keys, wall, batches = [], 0, 0
    for provider in (PROVIDERS if case['scope'] == 'mixed' else [case['scope']]):
        paths = manifests[provider]
        for i in range(0, len(paths), 1500):
            stat, raw = run(head + paths[i:i + 1500], tree, env, TIMEOUT)
            require(stat['rc'] in (0, 1) and not stat['stderr_bytes'], 'GNU grep batch failed')
            wall += stat['wall_ms']
            batches += 1
            for row in raw.split(b'\n'):
                if row:
                    path, _, result = row.partition(b'\0')
                    keys.append((provider, path.decode(), int(result.split(b':', 1)[0])))
    keys.sort(key=lambda row: (row[1], row[2], row[0]))
    require(len(set(keys)) == len(keys), 'Duplicate grep locations')
    require('grep_anchor' not in case or tuple(case['grep_anchor']) in keys, 'Missing grep source anchor')
    require(not case.get('absent') or not keys, 'Absence sentinel occurs in grep oracle')
    return keys, dict(lines=len(keys), wall_ms_summed=round(wall, 3), batches=batches, locations_sha256=sha(json.dumps(keys).encode()))


def invoke(ctx, label, args):
    binary, tree, out, env = ctx
    stat, raw = run([binary, 'idx', *args, '--json', '--root', tree], out, env, TIMEOUT)
    (out / f'{label}.stdout').write_bytes(raw)
    (out / f'{label}.stderr').write_text(stat['stderr'])
    safe = {k: v for k, v in stat.items() if k not in ('argv', 'stderr')}
    return answer(raw), safe


def status(reply):
    return dict(status=reply.get('status'), stale=bool(reply.get('stale')), partial_flag=bool(reply.get('partial')),
                providers=[{k: p[k] for k in ('id', 'status', 'state', 'files', 'records') if k in p}
                           for p in reply.get('providers', [])])


def fresh(ctx, label, action):
    obj, meta = invoke(ctx, label, [action])
    s = status(obj)
    require(meta['rc'] == 0 and not meta['stderr_bytes'] and s['status'] in (None, 'complete') and
            not s['stale'] and not s['partial_flag'] and {p['id'] for p in s['providers']} == set(PROVIDERS) and
            all(p['status'] == 'complete' and p['state'] == 'fresh' and p['files'] for p in s['providers']),
            f'{label}: expected complete/fresh P2')
    return obj, dict(meta, **s)


def probe(ctx, case, rep, anchors, manifests):
    _, tree, out, env = ctx
    action, term, scope = (case[k] for k in ('action', 'q', 'scope'))
    limit = case.get('limit', LIMIT)
    label = f'{rep:02d}-{case["id"]}'
    grep_meta = None
    expected_truncated = case.get('truncated')
    exact = case.get('exact', False)
    if action == 'refs':
        oracle, grep_meta = grep(case, tree, manifests, env)
        save(out / f'{label}.grep.json', oracle)
        expected, expected_truncated, exact = oracle[:limit], len(oracle) > limit, True
    else:
        expected = [tuple(anchors[name]) for name in case.get('anchors', [])]
    args = [action, '--limit', str(limit)]
    if scope != 'mixed':
        args += ['--provider', scope]
    # The positional literal goes after --; root/json flags must precede it.
    binary, tree, out, env = ctx
    argv = [binary, 'idx', *args, '--json', '--root', tree, '--', term]
    stat, raw = run(argv, out, env, TIMEOUT)
    (out / f'{label}.stdout').write_bytes(raw)
    (out / f'{label}.stderr').write_text(stat['stderr'])
    reply = answer(raw)
    meta = {k: v for k, v in stat.items() if k not in ('argv', 'stderr')}
    s = status(reply)
    rows = reply.get('records') or []
    if action == 'refs':
        keys = [(r['provider'], r['path'], r['line']) for r in rows]
        semantic = all(r['kind'] == 'ref' and len(set(keys)) == len(keys) for r in rows)
    else:
        keys = [(r['path'], r['start'], r['end'], r['name'], r['kind']) for r in rows]
        semantic = all((term.lower() in (r['path'] if action == 'file' else r['name']).lower()) and
                       0 < r['start'] <= r['end'] for r in rows)
    providers = set(PROVIDERS if scope == 'mixed' else [scope])
    # Query JSON omits provider summaries; verify its row attribution, plus any summaries present.
    scope_ok = (not s['providers'] or {p['id'] for p in s['providers']} == providers) and all(
        r['provider'] in providers for r in rows)
    missing = list((Counter(expected) - Counter(keys)).elements())
    extra = list((Counter(keys) - Counter(expected)).elements()) if exact else []
    full = s['status'] == 'complete' and not s['partial_flag'] and not s['stale'] and scope_ok and all(
        p['status'] == 'complete' for p in s['providers'])
    capped_ok = expected_truncated is None or reply.get('truncated') == expected_truncated
    match = not missing and not extra and (action != 'refs' or keys == expected)
    timing_ok = meta['rc'] == (0 if rows else 1) and not meta['stderr_bytes']
    verdict = ('match' if full and semantic and match and capped_ok and timing_ok and len(rows) <= limit else
               'wrapper_timeout' if meta['rc'] == 124 else 'partial' if s['status'] == 'partial' or s['partial_flag'] else
               'mismatch')
    diagnostic = ' '.join([str(reply.get('message', '')), str(reply.get('diagnostics', ''))]).lower()
    return dict(rep=rep, **meta, **s, outcome=verdict, full=full, rows=len(rows), scope_ok=scope_ok, semantic=semantic,
                truncated=reply.get('truncated'), expected_truncated=expected_truncated,
                provider_deadline='context deadline exceeded' in diagnostic or 'timed out' in diagnostic,
                missing=missing, extra_count=len(extra), oracle_match=match,
                locations_sha256=sha(json.dumps(keys).encode()), grep=grep_meta)


def main(args):
    src, store, binary, extensions = [p.resolve(strict=True) for p in (args.tree, args.store, args.bin, args.extensions)]
    out = args.out.resolve()
    require(out.is_relative_to(OUT_BASE) and out != OUT_BASE and
            all(not out.is_relative_to(p) for p in (src, store, extensions)), 'Output must be a new dist/rs-0070/linux directory')
    require(args.reps > 0, 'Repetitions must be positive')
    out.mkdir(mode=0o700)
    tree, agent, home = (out / name for name in ('tree', 'agent', 'home'))
    for path in (tree, agent, home):
        path.mkdir()
    ds = [*PRIVATE, *(s.upper() for s in PRIVATE)]
    sp.run(['rsync', '-rltp', '--one-file-system', '--omit-dir-times', *[f'--exclude={s}' for s in ds],
            '--', str(src) + '/', str(tree) + '/'], check=True)
    version = checked_file(tree, 'Makefile').read_bytes()
    require(dict(re.findall(rb'^(VERSION|PATCHLEVEL|SUBLEVEL)\s*=\s*(\d+)', version, re.M)) ==
            {b'VERSION': b'7', b'PATCHLEVEL': b'3', b'SUBLEVEL': b'11'}, 'Expected Linux 7.3.11')
    store_key = store / key(src)
    dst = out / 'store' / key(tree)
    dst.mkdir(parents=True)
    dbs, originals, sig, db_hashes = {}, {}, {}, {}
    pins = json.loads((HERE / 'warm-cases.json').read_text())
    for provider, extension in PROVIDERS.items():
        name = provider + '.sqlite'
        originals[provider], dbs[provider] = store_key / name, dst / name
        sig[provider] = signature(originals[provider])
        db_hashes[provider] = digest(originals[provider])
        sp.run(['cp', '--reflink=auto', '--', originals[provider], dbs[provider]], check=True)
        require(signature(dbs[provider])[:2] != sig[provider][:2] and digest(dbs[provider]) == db_hashes[provider],
                'Database copy not independent or byte-identical')
        (agent / 'ext' / extension).mkdir(parents=True)
        for filename in EXT_FILES:
            shutil.copyfile(checked_file(extensions / extension, filename), agent / 'ext' / extension / filename)
    pinned = out / 'we'
    shutil.copy2(binary, pinned)
    require(digest(pinned) == args.binary_sha256, 'Pinned binary hash mismatch')
    provider_hashes = {p.relative_to(agent / 'ext').as_posix(): digest(p) for p in sorted((agent / 'ext').glob('*/*'))}
    require(provider_hashes['index-c-family/main.lua'] == args.c_sha256, 'Patched C provider hash mismatch')
    env = dict(PATH=os.defpath, HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1', TMPDIR=str(out),
               WE_AGENT_DIR=str(agent), WE_MANAGED_POLICY=str(agent / 'managed.yaml'), WEIDX_QUOTA_MB='3072',
               WEIDX_STORE_DIR=str(out / 'store'), **{f'XDG_{k.upper()}_HOME': str(home / k) for k in
                                                     ('config', 'cache', 'state', 'data')})
    ctx = pinned, tree, out, env
    evidence = dict(schema=1, track='RS-0070 Linux final warm coverage', started_utc=now(),
                    linux='7.3.11', snapshot=args.snapshot, binary_sha256=digest(pinned),
                    provider_sha256=provider_hashes, db_sha256=db_hashes, cases_sha256=digest(HERE / 'warm-cases.json'),
                    harness_sha256=digest(Path(__file__)), helper_sha256=digest(HERE / 'run.py'),
                    planned_repetitions=args.reps, platform=platform.system() + ' ' + platform.release(),
                    cpu_count=os.cpu_count(), quota_mib=3072, wrapper_timeout_s=TIMEOUT,
                    environment='offline, isolated HOME, agent and store; serial probes, no OS cache flush; concurrent host load uncontrolled',
                    cases=[dict(case, samples=[]) for case in pins['cases']])
    for label, cmd in [('we_version', [pinned, '--version']), ('grep_version', ['/usr/bin/grep', '--version'])]:
        meta, raw = run(cmd, out, env, TIMEOUT)
        require(meta['rc'] == 0 and not meta['stderr_bytes'], f'{label} unavailable')
        evidence[label] = raw.decode().splitlines()[0]
    require('GNU grep' in evidence['grep_version'], 'Need GNU grep')
    before, evidence['check_before'] = fresh(ctx, 'check-before', 'check')
    _, evidence['stats_before'] = fresh(ctx, 'stats-before', 'stats')
    source_counts, source_scopes = enumerate_paths(src)
    evidence['coverage'], manifests = coverage(tree, source_scopes, dbs, out)
    evidence['coverage']['source_tree_counts'] = source_counts
    for provider in evidence['check_before']['providers']:
        require(sum(evidence['coverage']['providers'][provider['id']]['files_table_status'].values()) == provider['files'],
                'Check/provider manifest count mismatch')
    anchors = pins['anchors']
    evidence['source_anchors'] = anchors
    evidence['anchor_files_sha256'] = {}
    for name, (rel, start, end, symbol, kind) in anchors.items():
        path = checked_file(tree, rel)
        text = path.read_bytes().split(b'\n')
        require(0 < start <= end <= len(text) and re.search(rb'\b' + re.escape(symbol.encode()) + rb'\b',
                b'\n'.join(text[start - 1:min(start + 6, end)])) and
                (kind == 'macro' or text[end - 1].rstrip().endswith((b'}', b';'))), f'Invalid source anchor: {name}')
        evidence['anchor_files_sha256'][rel] = digest(path)
    save(out / 'results.json', evidence)
    for rep in range(1, args.reps + 1):
        for case in evidence['cases']:
            sample = probe(ctx, case, rep, anchors, manifests)
            case['samples'].append(sample)
            save(out / 'results.json', evidence)
            print(f'{rep} {case["id"]}: {sample["outcome"]} {sample["wall_ms"]} ms ({sample["rows"]} rows)', flush=True)
    after, evidence['check_after'] = fresh(ctx, 'check-after', 'check')
    require(after == before, 'Post-series check changed')
    for provider in PROVIDERS:
        require(signature(originals[provider]) == sig[provider] and digest(originals[provider]) == db_hashes[provider],
                'Original SQLite changed during series')
        signature(dbs[provider])
        require(digest(dbs[provider]) == db_hashes[provider], 'Private SQLite changed during series')
    require(provider_hashes == {p.relative_to(agent / 'ext').as_posix(): digest(p) for p in sorted((agent / 'ext').glob('*/*'))}
            and digest(pinned) == args.binary_sha256, 'Pinned inputs changed')
    totals = Counter()
    for case in evidence['cases']:
        samples = case['samples']
        outcomes = Counter(s['outcome'] for s in samples)
        totals.update(outcomes)
        walls = [s['wall_ms'] for s in samples if s['outcome'] == 'match']
        case['summary'] = dict(outcomes=outcomes, full=sum(s['full'] for s in samples),
                               matching_wall_ms_min_median_max=[min(walls), statistics.median(walls), max(walls)] if walls else None)
    evidence.update(finished_utc=now(), postflight_verified=True, outcomes=totals,
                    series='full' if totals == {'match': len(pins['cases']) * args.reps} else 'partial')
    save(out / 'results.json', evidence)
    return 0 if evidence['series'] == 'full' else 1


if __name__ == '__main__':
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ('tree', 'store', 'bin', 'extensions', 'out'):
        parser.add_argument(f'--{arg}', type=Path, required=True)
    for arg in ('snapshot', 'binary-sha256', 'c-sha256'):
        parser.add_argument(f'--{arg}', required=True)
    parser.add_argument('--reps', type=int, default=3)
    sys.exit(main(parser.parse_args()))

# EOF: "warm-coverage.py"
