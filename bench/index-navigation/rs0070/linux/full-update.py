#!/usr/bin/env python3
# File: "full-update.py"
"""Run the RS-0070 Linux full-root incremental experiment in a private copy."""

import argparse
from contextlib import closing
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import sqlite3
import stat
import subprocess as sp
import sys
import time

BASE = Path(__file__).resolve().parents[4] / 'dist/rs-0070'
PROVIDERS = ('c-family', 'rust')
EXT_FILES = ('manifest.yaml', 'main.lua', 'store.lua', 'doc.lua')
REAL = 'samples/rust/rust_minimal.rs'
FIX = 'rs0070_update_fixtures'
FILE_COLS = 'path,size,mtime,sha,language,lines,status,records'
RECORD_COLS = 'path,start,"end",line,kind,name,owner,language,status'
DISK_FS = {'btrfs', 'ext4', 'f2fs', 'xfs', 'zfs'}


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def load(path):
    return json.loads(path.read_text())


def dump(path, obj):
    path.write_text(json.dumps(obj, indent=2, sort_keys=True) + '\n')


def sha(path):
    with path.open('rb') as stream:
        digest = hashlib.sha256()
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            digest.update(block)
        return digest.hexdigest()


def key(root):
    return hashlib.sha256(os.fsencode(root)).hexdigest()[:16]


def regular(path):
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and path.resolve(strict=True) == path,
            f'Expected regular file without symlink components: {path}')
    return info


def database_signature(path):
    info = regular(path)
    for suffix in ('-wal', '-shm', '-journal'):
        require(not os.path.lexists(str(path) + suffix), f'Database has a sidecar: {path}{suffix}')
    return (info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns, info.st_ctime_ns)


def relative_path(value):
    path = PurePosixPath(value)
    require(not path.is_absolute() and path.parts and '..' not in path.parts
            and path.as_posix() == value, f'Unexpected stored path: {value!r}')


def connect(db):
    return closing(sqlite3.connect(db.as_uri() + '?mode=ro&immutable=1', uri=True))


def canonical(db, files_only=False):
    """Hash ordered multisets, retaining duplicate records but not row IDs."""
    database_signature(db)
    result = {}
    tables = [('files', FILE_COLS)]
    if not files_only:
        tables.append(('records', RECORD_COLS))
    with connect(db) as conn:
        for table, cols in tables:
            digest = hashlib.sha256()
            count = 0
            last = None
            for row in conn.execute(f'SELECT {cols} FROM {table} ORDER BY {cols}'):
                if row[0] != last:
                    relative_path(row[0])
                    last = row[0]
                digest.update(json.dumps(row, separators=(',', ':')).encode() + b'\n')
                count += 1
            result[table] = {'count': count, 'sha256': digest.hexdigest()}
    return result


def selection(db, paths):
    database_signature(db)
    with connect(db) as conn:
        return {
            path: {
                'file': conn.execute(f'SELECT {FILE_COLS} FROM files WHERE path=?', (path,)).fetchone(),
                'records': list(conn.execute(
                    f'SELECT {RECORD_COLS} FROM records WHERE path=? ORDER BY {RECORD_COLS}', (path,))),
            } for path in sorted(paths)
        }


def fixture_path(ext, op):
    return f'{FIX}/{op}.{ext}'


def fixture(root, ext, op):
    name = f'rs0070_{op}_old'
    code = f'int {name}(void) {{\n    return 1;\n}}\n' if ext == 'c' else (
        f'pub fn {name}() -> i32 {{\n    1\n}}\n')
    with (root / fixture_path(ext, op)).open('xb') as stream:
        stream.write(code.encode())


def edit_same_stat(path, old, new):
    info = regular(path)
    before = path.read_bytes()
    after = before.replace(old, new)
    require(after != before and len(before) == len(after) and info.st_nlink == 1,
            f'Expected a same-size edit of a private file: {path}')
    path.write_bytes(after)
    os.utime(path, ns=(info.st_atime_ns, info.st_mtime_ns))
    updated = path.stat()
    require((updated.st_size, updated.st_mtime_ns) == (info.st_size, info.st_mtime_ns),
            f'Edit failed to preserve size and mtime: {path}')
    return {'before_sha256': hashlib.sha256(before).hexdigest(),
            'after_sha256': hashlib.sha256(after).hexdigest(),
            'size': info.st_size, 'mtime_ns': info.st_mtime_ns}


def validate_cli(obj, providers, state=None):
    results = {p['id']: p for p in obj['providers']}
    require(len(obj['providers']) == len(providers) and set(results) == set(providers)
            and not obj.get('partial') and all(p['status'] == 'complete' and p['files'] > 0
                                               for p in results.values()),
            f'Expected complete providers: {obj}')
    if state:
        require(bool(obj.get('stale')) == (state == 'stale')
                and all(p.get('state') == state for p in results.values()),
                f'Expected {state} providers: {obj}')
    return {name: [p['files'], p['records']] for name, p in results.items()}


def run(source, out, seed_store=True):
    launch = load(source / 'launch.json')
    tree = Path(launch['root']).resolve(strict=True)
    store = Path(launch['env']['WEIDX_STORE_DIR'])
    require(tree.is_dir() and tree != Path('/') and tree != out and tree not in out.parents
            and out not in tree.parents and source not in out.parents and out not in source.parents,
            'Source and output must be separate')
    if seed_store:
        require(store == source / 'store' and store.resolve(strict=True) == store,
                'Expected the original private store in the pinned run directory')
        require(load(source / 'result.json')['build_complete'], 'Snapshot build is incomplete')
        source_check = load(source / 'check.json')
        require(source_check['root'] == str(tree), 'Published check names another root')
        expected_counts = validate_cli(source_check, PROVIDERS, 'fresh')
    require(not os.path.lexists(tree / FIX), 'Fixture namespace already exists in source tree')
    real_source = tree / REAL
    real_stat = regular(real_source)
    real_sha = sha(real_source)
    fstype = sp.check_output(['findmnt', '-n', '-o', 'FSTYPE', '-T', out.parent], text=True).strip()
    require(fstype in DISK_FS, f'Refusing non-disk or unrecognized scratch filesystem: {fstype}')
    out.mkdir(mode=0o700)
    root = out / 'tree'
    home = out / 'home'
    home.mkdir()
    data = out / 'store'
    data.mkdir()
    db_dir = data / key(root)
    profile = out / 'agent'
    binary = out / 'we'
    pins = {source / 'we': (binary, launch['binary_sha256'])}
    for provider in PROVIDERS:
        for filename in EXT_FILES:
            path = Path(f'index-{provider}') / filename
            pins[source / 'agent/ext' / path] = (profile / 'ext' / path,
                                                  launch['provider_sha256'][f'extensions/{path}'])
    for src, (dest, expected) in pins.items():
        regular(src)
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(src, dest)
        require(sha(dest) == expected, f'Pinned input differs: {src}')

    env = dict(PATH='/usr/bin:/bin', HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
               WE_AGENT_DIR=str(profile), WE_MANAGED_POLICY=str(profile / 'managed.yaml'),
               WEIDX_STORE_DIR=str(data), WEIDX_QUOTA_MB=launch['env']['WEIDX_QUOTA_MB'],
               SQLITE_TMPDIR=str(out), TMPDIR=str(out))
    for name in ('CONFIG', 'DATA', 'CACHE', 'STATE'):
        env[f'XDG_{name}_HOME'] = str(home / name.lower())
    os.environ['SQLITE_TMPDIR'] = str(out)
    # Preserve symlinks as links, not their targets. Copy regular files and directories only.
    copy = ['rsync', '-rltp', '--one-file-system', '--omit-dir-times', '--exclude=.git',
            '--exclude=.we', '--exclude=*.key', '--exclude=*.pem', '--exclude=auth.yaml',
            '--exclude=credentials', '--exclude=.ssh', str(tree) + '/', str(root) + '/']
    dump(out / 'launch.json', dict(source=str(source), source_tree=str(tree), copied_root=str(root),
                                  source_root_key=key(tree), copied_root_key=key(root),
                                  snapshot_reuse=seed_store, revision=launch['revision'], fstype=fstype,
                                  env=env, copy=copy, binary_sha256=launch['binary_sha256'],
                                  provider_sha256=launch['provider_sha256'], harness_sha256=sha(Path(__file__)),
                                  started_utc=datetime.now(timezone.utc).isoformat()))
    with (out / 'copy.log').open('wb') as log:
        sp.run(copy, cwd=out, env=env, stdout=log, stderr=sp.STDOUT, timeout=900, check=True)
    require(root.resolve(strict=True) == root and root.stat().st_dev == out.stat().st_dev,
            'Copy root unexpectedly aliases another filesystem or path')
    real = root / REAL
    real_info = regular(real)
    require((real_info.st_dev, real_info.st_ino) != (real_stat.st_dev, real_stat.st_ino)
            and sha(real) == real_sha and real_info.st_mtime_ns == real_stat.st_mtime_ns,
            'Real file was not independently copied with its original bytes and mtime')

    dbs = {name: db_dir / f'{name}.sqlite' for name in PROVIDERS}
    snapshots = {}
    steps = {}

    def cli(label, action, state=None):
        command = [str(binary), 'idx', action, '--json', '--root', str(root)]
        start = time.monotonic()
        with (out / f'{label}.json').open('wb') as std, (out / f'{label}.stderr').open('wb') as err:
            proc = sp.run(command, cwd=out, env=env, stdout=std, stderr=err,
                          timeout=3600 if label == 'cold-build' else 180, check=False)
        steps[label] = {'argv': command, 'seconds': time.monotonic() - start, 'rc': proc.returncode}
        dump(out / 'steps.json', steps)
        require(proc.returncode == (1 if state == 'stale' else 0), f'{label}: wrong exit status')
        obj = load(out / f'{label}.json')
        require(obj['root'] == str(root) and obj['action'] == action, f'{label}: wrong root or action')
        return validate_cli(obj, PROVIDERS, state)

    if seed_store:
        require(key(tree) != key(root), 'Unexpected root-key collision')
        db_dir.mkdir(mode=0o700)
        for name, dest in dbs.items():
            src = store / key(tree) / dest.name
            identity = database_signature(src)
            digest = sha(src)
            sp.run(['cp', '--reflink=auto', '--', str(src), str(dest)], timeout=300, check=True)
            require(database_signature(dest)[:2] != identity[:2] and sha(dest) == digest
                    and database_signature(src) == identity, f'Unsafe or nonidentical copy: {src}')
            snapshots[name] = {'source': str(src), 'identity': identity, 'sha256': digest}
        dump(out / 'snapshot-copy.json', snapshots)
    else:
        print('Building a fresh copy-root baseline (no snapshot reuse).', flush=True)
        expected_counts = cli('cold-build', 'build')
    # Fail closed before modifying the tree or recording any update timings.
    require(cli('baseline-check', 'check', 'fresh') == expected_counts,
            'Relocated root does not match the baseline; retry in a new output with --fresh')
    baseline = {name: canonical(db) for name, db in dbs.items()}
    for name, tables in baseline.items():
        require([tables[t]['count'] for t in ('files', 'records')] == expected_counts[name],
                f'Baseline SQL counts differ from check: {name}')
        if seed_store:
            require(sha(dbs[name]) == snapshots[name]['sha256'], f'Baseline check changed {name} bytes')
    dump(out / 'baseline-canonical.json', baseline)
    print(f'Full-root baseline verified: {expected_counts}', flush=True)

    paths = {name: [fixture_path(ext, op) for op in ('edit', 'move', 'moved', 'delete', 'add')]
             for name, ext in zip(PROVIDERS, ('c', 'rs'))}
    paths['rust'].append(REAL)

    def selected(label):
        answer = {name: selection(db, paths[name]) for name, db in dbs.items()}
        dump(out / f'{label}-selected.json', answer)
        return answer

    def build(label, before_rows):
        stale = cli(label + '-before', 'check', 'stale')
        require(stale == expected_counts and selected(label + '-stale') == before_rows,
                f'{label}: stale check changed relevant rows')
        counts = cli(label + '-build', 'build')
        require(cli(label + '-after', 'check', 'fresh') == counts, f'{label}: check/build counters differ')
        expected_counts.update(counts)
        print(f'{label}: build {steps[label + "-build"]["seconds"]:.3f}s', flush=True)
        return selected(label)

    def present(rows, ext, op):
        row = rows[fixture_path(ext, op)]
        require(row['file'] and [(r[4], r[5]) for r in row['records']] == [('func', f'rs0070_{op}_old')],
                f'Wrong {ext} {op} fixture declaration: {row}')

    original = selected('baseline')
    (root / FIX).mkdir()
    for ext in ('c', 'rs'):
        for op in ('edit', 'move', 'delete'):
            fixture(root, ext, op)
    seeded = build('seed', original)
    for name, ext in zip(PROVIDERS, ('c', 'rs')):
        for op in ('edit', 'move', 'delete'):
            present(seeded[name], ext, op)

    edited_paths = [fixture_path(ext, 'edit') for ext in ('c', 'rs')] + [REAL]
    old_real, new_real = 'RustMinimal', 'RustChanged'
    edits = {}
    for path in edited_paths:
        old, new = (old_real, new_real) if path == REAL else ('rs0070_edit_old', 'rs0070_edit_new')
        edits[path] = edit_same_stat(root / path, old.encode(), new.encode())
    dump(out / 'same-stat.json', edits)
    edited = build('same-stat', seeded)
    for name, rows in edited.items():
        for path, row in rows.items():
            old_row = seeded[name][path]
            if path not in edited_paths:
                require(row == old_row, f'Unedited targeted row changed: {path}')
                continue
            of, nf = old_row['file'], row['file']
            require(of[:3] == nf[:3] and of[4:] == nf[4:]
                    and (of[3], nf[3]) == (edits[path]['before_sha256'], edits[path]['after_sha256']),
                    f'Expected a digest-only change in files row: {path}')
            old, new = (old_real, new_real) if path == REAL else ('rs0070_edit_old', 'rs0070_edit_new')
            transformed = sorted(tuple(v.replace(old, new) if i in (5, 6) and isinstance(v, str) else v
                                       for i, v in enumerate(r)) for r in old_row['records'])
            require(transformed != sorted(old_row['records']) and sorted(row['records']) == transformed,
                    f'Wrong canonical record changes after same-stat edit: {path}')

    for ext in ('c', 'rs'):
        fixture(root, ext, 'add')
        (root / fixture_path(ext, 'move')).rename(root / fixture_path(ext, 'moved'))
        (root / fixture_path(ext, 'delete')).unlink()
    changed = build('add-rename-delete', edited)
    absent = {'file': None, 'records': []}
    for name, ext in zip(PROVIDERS, ('c', 'rs')):
        rows = changed[name]
        present(rows, ext, 'add')
        for op in ('move', 'delete'):
            require(rows[fixture_path(ext, op)] == absent, f'{ext}: residual {op} rows')
        prior = edited[name][fixture_path(ext, 'move')]
        moved = rows[fixture_path(ext, 'moved')]
        require(moved['file'][1:] == prior['file'][1:]
                and [r[1:] for r in moved['records']] == [r[1:] for r in prior['records']],
                f'{ext}: rename changed more than the path')
        require(rows[fixture_path(ext, 'edit')] == edited[name][fixture_path(ext, 'edit')],
                f'{ext}: previously edited fixture changed unexpectedly')
    require(changed['rust'][REAL] == edited['rust'][REAL], 'Real file records changed unexpectedly')

    reset = edit_same_stat(real, new_real.encode(), old_real.encode())
    require(reset['after_sha256'] == real_sha, 'Real file content was not restored')
    for ext in ('c', 'rs'):
        for op in ('edit', 'moved', 'add'):
            (root / fixture_path(ext, op)).unlink()
    (root / FIX).rmdir()
    require(build('reset', changed) == original, 'Reset did not restore targeted canonical rows')
    final = {name: canonical(db) for name, db in dbs.items()}
    dump(out / 'reset-canonical.json', final)
    require(final == baseline, 'Reset did not restore full canonical file and record multisets')
    for item in snapshots.values():
        src = Path(item['source'])
        require(database_signature(src) == item['identity'] and sha(src) == item['sha256']
                and database_signature(src) == item['identity'], f'Original DB changed: {src}')
    end = regular(real_source)
    require((end.st_size, end.st_mtime_ns, end.st_ctime_ns) ==
            (real_stat.st_size, real_stat.st_mtime_ns, real_stat.st_ctime_ns)
            and sha(real_source) == real_sha, 'Original real file changed')
    dump(out / 'result.json', dict(status='matched', canonical=final, steps=steps,
                                  original_databases_unchanged=seed_store, original_real_file_unchanged=True))
    print(f'Canonical records and files match after reset: {out / "result.json"}', flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path, help='Pinned A2/A4 cold run directory')
    parser.add_argument('out', type=Path, help='New directory in dist/rs-0070')
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument('--confirmed-idle', action='store_true',
                      help='Owner confirmed complete, idle source snapshot; reuse byte copies')
    mode.add_argument('--fresh', action='store_true', help='Build from an empty store at the copy root')
    args = parser.parse_args()
    out = args.out.resolve()
    require(BASE in out.parents and out.parent.is_dir(), 'Use a new path with an existing parent under dist/rs-0070')
    os.umask(0o077)
    run(args.source.resolve(strict=True), out, args.confirmed_idle)


if __name__ == '__main__':
    try:
        main()
    except (OSError, ValueError, RuntimeError, KeyError, sqlite3.Error, sp.SubprocessError) as exc:
        sys.exit(f'Full-root replay stopped: {exc}')

# EOF: "full-update.py"
