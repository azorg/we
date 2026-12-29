#!/usr/bin/env python3
# File: "kernel_capacity.py"
"""Estimate symbol storage on the public Linux 7.3.11 release, not a we build."""

import argparse
import collections
from contextlib import closing
import hashlib
import json
import os
from pathlib import Path
import re
import sqlite3
import stat
import tempfile

SCHEMA_SHA = '9784efc73d619eff0f388bfd05ba9e79425c75227ead2f3d94974271409feec0'
DEFINE = re.compile(rb'^[ \t]*#[ \t]*define[ \t]+([a-zA-Z_][a-zA-Z_0-9]*)', re.M)


def paths(tree):
    files = []
    for directory, _, names in os.walk(tree):
        for name in names:
            path = Path(directory) / name
            if path.suffix in ('.c', '.h') and stat.S_ISREG(path.lstat().st_mode):
                files.append(path.relative_to(tree).as_posix())
    return sorted(files)


def fill(db, tree, files, omit_dense):
    totals = collections.Counter()
    dense = collections.Counter()
    crossed = {}
    for path in files:
        source = tree / path
        if source.stat().st_size > 4 << 20:
            totals['oversize'] += 1
            continue
        data = source.read_bytes()
        macros = []
        for line, text in enumerate(data.split(b'\n'), 1):
            match = DEFINE.match(text)
            if match:
                macros.append((path, len(macros), match[1].decode('ascii'), 'macro', '', line, line, ''))
        totals['max_count'] = max(totals['max_count'], len(macros))
        if len(macros) > 1000:
            dense[path.split('/')[0]] += 1
            if omit_dense:
                continue
        if not macros:
            continue
        totals['files_with_rows'] += 1
        totals['rows'] += len(macros)
        totals['name_bytes'] += sum(len(row[2]) for row in macros)
        totals['path_bytes'] += len(path.encode()) * len(macros)
        fmt = 'c' if path.endswith('.c') else 'c-family'
        db.execute('INSERT INTO files VALUES (?,?,?,?,?,?,?,?,?,?)',
                   (path, hashlib.sha256(data).hexdigest(), fmt, '', data.count(b'\n'), 0, fmt, '', len(data), 0))
        db.executemany('INSERT INTO symbols VALUES (?,?,?,?,?,?,?,?)', macros)
        if len(crossed) < 3:
            pages = db.execute('PRAGMA page_count').fetchone()[0]
            for mib in (32, 64, 256):
                if pages * 4096 > mib << 20:
                    crossed.setdefault(str(mib), totals['rows'])
    db.commit()
    if db.execute('SELECT count(*) FROM symbols').fetchone()[0] != totals['rows']:
        raise ValueError('Row count mismatch')
    return dict(omit_dense=omit_dense, totals=totals, dense_by_directory=dense,
                rows_at_first_file_over_mib=crossed, pages=db.execute('PRAGMA page_count').fetchone()[0])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--tree', required=True, type=Path)
    args = parser.parse_args()
    schema = (Path(__file__).resolve().parents[2] / 'internal/idx/snapshot_tx.go').read_bytes()
    if hashlib.sha256(schema).hexdigest() != SCHEMA_SHA:
        raise ValueError('Run from the pinned research snapshot')
    statements = re.findall(r'`(CREATE (?:TABLE|INDEX) [^`]+)`', schema.decode())
    files = paths(args.tree)
    if len(statements) != 6 or len(files) != 64556:
        raise ValueError('Unexpected schema or tree; use the full Linux 7.3.11 release')
    results = []
    for omit_dense in (True, False):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'model.sqlite'
            with closing(sqlite3.connect(path)) as db:
                db.execute('PRAGMA page_size=4096')
                db.execute('PRAGMA foreign_keys=ON')
                for sql in statements:
                    db.execute(sql)
                result = fill(db, args.tree, files, omit_dense)
            result['bytes'] = path.stat().st_size
            if result['bytes'] != result['pages'] * 4096:
                raise ValueError('Unexpected page size')
            results.append(result)
    print(json.dumps(dict(schema_sha256=SCHEMA_SHA, sqlite=sqlite3.sqlite_version,
                          files=len(files), models=results), indent=2, sort_keys=True))


if __name__ == '__main__':
    main()

# EOF: "kernel_capacity.py"
