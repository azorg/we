#!/usr/bin/env python3
# File: "kernel_layouts.py"
"""Compare temporary SQLite layouts on the full RS-0063 macro stream (Linux)."""

import argparse
from contextlib import closing
import hashlib
import json
from pathlib import Path
import re
import resource
import sqlite3
import subprocess
import sys
import tempfile
import threading
import time
import zlib

from kernel_capacity import DEFINE, SCHEMA_SHA, paths

LAYOUTS = ('path', 'id', 'block', 'filtered')


def positions(name, size):
    # A false positive costs a block read; only a full string match is a hit.
    value = zlib.crc32(name.encode('ascii'))
    step = (value >> 16) | 1
    for i in range(5):
        yield (value + i * step) % (size * 8)


def signature(rows):
    bits = bytearray(max(8, len(rows) * 2))
    for row in rows:
        for bit in positions(row[1], len(bits)):
            bits[bit // 8] |= 1 << (bit % 8)
    return bytes(bits)


def possible(bits, name):
    return all(bits[bit // 8] & (1 << (bit % 8)) for bit in positions(name, len(bits)))


ARCHIVE_SHA = '8113b22d40f3b971283e134e5c666b3ad7f3874d9c1e9bbc0356ca3ff6cfc65e'
SQL_SOURCE = Path(__file__).resolve().parents[2] / 'internal/idx/snapshot_tx.go'


def digest(path):
    with path.open('rb') as f:
        return hashlib.file_digest(f, 'sha256').hexdigest()


def encode(rows):
    return json.dumps(rows, separators=(',', ':'), ensure_ascii=False).encode()


def schema(db, layout):
    if digest(SQL_SOURCE) != SCHEMA_SHA:
        raise ValueError('Unexpected DDL source revision')
    ddl = re.findall(r'`(CREATE (?:TABLE|INDEX) [^`]+)`', SQL_SOURCE.read_text())
    if len(ddl) != 6:
        raise ValueError('Incomplete DDL')
    for sql in ddl:
        if layout == 'id':
            if sql.startswith('CREATE TABLE files '):
                sql = sql.replace('path TEXT PRIMARY KEY', 'id INTEGER PRIMARY KEY, path TEXT NOT NULL UNIQUE')
            if sql.startswith('CREATE TABLE symbols '):
                sql = sql.replace('path TEXT NOT NULL REFERENCES files(path)',
                                  'id INTEGER NOT NULL REFERENCES files(id)')
                sql = sql.replace('PRIMARY KEY (path, ordinal)', 'PRIMARY KEY (id, ordinal)')
                sql += ', WITHOUT ROWID'
        if layout in ('block', 'filtered'):
            if sql.startswith('CREATE INDEX symbols_name'):
                continue
            if sql.startswith('CREATE TABLE symbols '):
                sql = ('CREATE TABLE symbols (path TEXT PRIMARY KEY REFERENCES files(path) '
                       'ON DELETE CASCADE, payload BLOB NOT NULL) STRICT, WITHOUT ROWID')
        db.execute(sql)
    if layout == 'filtered':
        db.execute('CREATE TABLE filters(path TEXT PRIMARY KEY REFERENCES files(path) ON DELETE CASCADE, '
                   'bits BLOB NOT NULL) STRICT, WITHOUT ROWID')


def measure(db, path, operation):
    # A sample is the simultaneous sum, not the sum of independent maxima.
    peak = [0, 0]
    stop = threading.Event()

    def sample():
        try:
            journal = Path(str(path) + '-journal').stat().st_size
        except FileNotFoundError:
            journal = 0
        peak[0] = max(peak[0], path.stat().st_size + journal)
        peak[1] = max(peak[1], journal)

    def monitor():
        while not stop.wait(0.001):
            sample()

    worker = threading.Thread(target=monitor)
    worker.start()
    start = time.monotonic()
    try:
        db.execute('BEGIN IMMEDIATE')
        operation()
        sample()
        db.commit()
        elapsed = time.monotonic() - start
    finally:
        stop.set()
        worker.join()
    sample()
    return dict(wall_s=elapsed, db_bytes=path.stat().st_size, observed_peak_bytes=peak[0],
                journal_peak_bytes=peak[1], process_peak_kib=resource.getrusage(resource.RUSAGE_SELF).ru_maxrss)


def put(db, layout, path, data, rows):
    fmt = 'c' if path.endswith('.c') else 'c-family'
    cursor = db.execute('INSERT INTO files(path,revision,format,package,lines,partial,kind,title,size,mtime_ns) '
                        'VALUES (?,?,?,?,?,?,?,?,?,?)', (path, hashlib.sha256(data).hexdigest(), fmt, '',
                                                         data.count(b'\n'), 0, fmt, '', len(data), 0))
    if layout in ('block', 'filtered'):
        db.execute('INSERT INTO symbols VALUES (?,?)', (path, zlib.compress(encode(rows), 6)))
        if layout == 'filtered':
            db.execute('INSERT INTO filters VALUES (?,?)', (path, signature(rows)))
    else:
        key = cursor.lastrowid if layout == 'id' else path
        db.executemany('INSERT INTO symbols VALUES (?,?,?,?,?,?,?,?)', ((key, *row) for row in rows))


def extract(data):
    rows = []
    for line, text in enumerate(data.split(b'\n'), 1):
        match = DEFINE.match(text)
        if match:
            rows.append((len(rows), match[1].decode('ascii'), 'macro', '', line, line, ''))
    return rows


def load(db, layout, path):
    if layout in ('block', 'filtered'):
        packed, = db.execute('SELECT payload FROM symbols WHERE path=?', (path,)).fetchone()
        return json.loads(zlib.decompress(packed))
    cols = 'ordinal,name,symbols.kind,owner,start_line,end_line,doc'
    source = 'files JOIN symbols USING(id)' if layout == 'id' else 'symbols'
    return db.execute(f'SELECT {cols} FROM {source} WHERE path=? ORDER BY ordinal', (path,)).fetchall()


def lookup(db, layout, name):
    start = time.monotonic()
    if layout == 'filtered':
        candidates = [path for path, bits in db.execute('SELECT path,bits FROM filters') if possible(bits, name)]
        hits = [(path, row[0]) for path in candidates for row in load(db, layout, path) if row[1] == name]
    elif layout == 'block':
        hits = [(path, row[0]) for path, packed in db.execute('SELECT path,payload FROM symbols')
                for row in json.loads(zlib.decompress(packed)) if row[1] == name]
    else:
        source = 'files JOIN symbols USING(id)' if layout == 'id' else 'symbols'
        hits = db.execute(f'SELECT path,ordinal FROM {source} WHERE name=?', (name,)).fetchall()
    return hits, time.monotonic() - start


def connect(path):
    db = sqlite3.connect(path)
    db.execute('PRAGMA page_size=4096')
    db.execute('PRAGMA foreign_keys=ON')
    db.execute('PRAGMA synchronous=FULL')
    if db.execute('PRAGMA journal_mode=DELETE').fetchone()[0] != 'delete':
        raise ValueError('Expected rollback journal')
    return db


def probe(tree, path, layout):
    files = paths(tree)
    if len(files) != 64556:
        raise ValueError('Expected Linux 7.3.11')
    expected = {}
    samples = {}
    total = 0
    with closing(connect(path)) as db:
        schema(db, layout)

        def build():
            nonlocal total
            for rel in files:
                src = tree / rel
                if src.stat().st_size > 4 << 20:
                    continue
                data = src.read_bytes()
                rows = extract(data)
                if not rows:
                    continue
                total += len(rows)
                if len(rows) in (5, 45051):
                    samples.setdefault(len(rows), rel)
                expected[rel] = hashlib.sha256(encode(rows)).digest()
                put(db, layout, rel, data, rows)

        result = dict(layout=layout, build=measure(db, path, build))
    if total != 3508917 or len(expected) != 48998 or set(samples) != {5, 45051}:
        raise ValueError('Macro stream differs from the full baseline')
    result.update(rows=total, files=len(expected))
    with closing(connect(path)) as db:
        start = time.monotonic()
        fingerprint = hashlib.sha256()
        count = 0
        for rel, in db.execute('SELECT path FROM files ORDER BY path'):
            rows = load(db, layout, rel)
            if layout == 'filtered':
                bits, = db.execute('SELECT bits FROM filters WHERE path=?', (rel,)).fetchone()
                if not all(possible(bits, row[1]) for row in rows):
                    raise ValueError('False negative in filter')
            checksum = hashlib.sha256(encode(rows)).digest()
            if checksum != expected.pop(rel):
                raise ValueError('Ordered projection mismatch')
            fingerprint.update(rel.encode() + b'\0' + checksum)
            count += len(rows)
        if expected or count != total or db.execute('PRAGMA foreign_key_check').fetchone():
            raise ValueError('Incomplete readback or broken reference')
        result.update(projection_sha256=fingerprint.hexdigest(), readback_s=time.monotonic() - start)
        for n in (5, 45051):
            rel = samples[n]
            data = (tree / rel).read_bytes()
            rows = extract(data)
            # Rename a single macro in memory, keeping length and line numbers fixed.
            match = DEFINE.search(data)
            changed = (b'Z' if match[1][:1] != b'Z' else b'Y') + match[1][1:]
            updated = data[:match.start(1)] + changed + data[match.end(1):]
            new_rows = extract(updated)
            if len(new_rows) != n or rows[0] == new_rows[0] or rows[1:] != new_rows[1:]:
                raise ValueError('Invalid edit')

            def edit():
                db.execute('DELETE FROM files WHERE path=?', (rel,))
                put(db, layout, rel, updated, new_rows)

            update = measure(db, path, edit)
            if encode(load(db, layout, rel)) != encode(new_rows):
                raise ValueError('Update mismatch')
            update['path_sha256'] = hashlib.sha256(rel.encode()).hexdigest()
            result[f'edit_{n}'] = update
        hits, result['hit_s'] = lookup(db, layout, changed.decode('ascii'))
        if (rel, 0) not in hits:
            raise ValueError('Updated symbol not found')
        result['hit_count'] = len(hits)
        hits, result['miss_s'] = lookup(db, layout, 'WE_RS_0064_ABSENT_MACRO')
        if hits:
            raise ValueError('Unexpected match')
        result['process_peak_kib'] = resource.getrusage(resource.RUSAGE_SELF).ru_maxrss
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--tree', type=Path, required=True)
    parser.add_argument('--layout', choices=LAYOUTS)
    args = parser.parse_args()
    tree = args.tree.resolve(strict=True)
    if args.layout:
        with tempfile.TemporaryDirectory() as tmp:
            print(json.dumps(probe(tree, Path(tmp) / 'model.sqlite', args.layout)))
        return
    if digest(tree.parent / 'linux-7.3.11.tar.xz') != ARCHIVE_SHA:
        raise ValueError('Release archive mismatch')
    results = []
    for layout in LAYOUTS:
        print('Measuring', layout, file=sys.stderr, flush=True)
        cmd = [sys.executable, '-B', __file__, '--tree', tree, '--layout', layout]
        results.append(json.loads(subprocess.check_output(cmd, timeout=900)))
    for field in ('projection_sha256', 'hit_count'):
        if len({r[field] for r in results}) != 1:
            raise ValueError('Different results for ' + field)
    print(json.dumps(dict(schema_sha256=SCHEMA_SHA, archive_sha256=ARCHIVE_SHA,
                          driver_sha256=digest(Path(__file__)), sqlite=sqlite3.sqlite_version,
                          python=sys.version.split()[0], zlib=zlib.ZLIB_RUNTIME_VERSION, models=results), indent=2))


if __name__ == '__main__':
    main()

# EOF: "kernel_layouts.py"
