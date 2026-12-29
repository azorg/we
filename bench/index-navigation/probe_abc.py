#!/usr/bin/env python3
# File: "probe_abc.py"
"""Measure direct CLI lookup versus GNU grep (separate from agent latency)."""

import argparse
import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import tempfile

from run import digest, run
from run_abc import REV, fixture


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--bin', required=True, type=Path)
    a = p.parse_args()
    binary = str(a.bin.resolve())
    here = Path(__file__).resolve().parent
    tasks = json.loads((here / 'tasks-abc.json').read_text())
    with tempfile.TemporaryDirectory(prefix='we-index-probe-') as tmp:
        root = Path(tmp)
        ws = root / 'work'
        ws.mkdir()
        manifest = fixture(here.parents[1], ws)
        env = dict(os.environ, LC_ALL='C', WEIDX_CACHE=str(root / 'cache'), WE_IDX_ANALYZERS_DIR=str(root / 'none'))
        rc, wall, _, err = run([binary, 'idx', 'build'], ws, env)
        if rc:
            raise RuntimeError(err)
        print(json.dumps(dict(rev=REV, binary_sha256=digest(Path(binary)), files=len(manifest.splitlines()),
                              grep_version=subprocess.check_output(['grep', '--version'], text=True).splitlines()[0],
                              index_build_s=wall)), flush=True)
        for task in tasks:
            idx = [binary, 'idx', task['action'], task['query']]
            grep = ['grep', '-r', '-n', '-E', '--exclude=*_test.go', '--', task['grep'], '.']
            items = {'idx': [], 'grep': []}
            for i in range(10):
                order = [('grep', grep), ('idx', idx)]
                if i % 2:
                    order.reverse()
                for key, cmd in order:
                    rc, wall, out, err = run(cmd, ws, env)
                    hits = [int(x) for x in re.findall(re.escape(task['file']) + r':(\d+)', out)]
                    lo, hi = task['lines']
                    items[key].append(dict(ms=wall*1000, rc=rc, hit=any(lo <= n <= hi for n in hits),
                                           bytes=len(out.encode()), error_bytes=len(err.encode())))
            print(json.dumps(dict(task=task['id'], samples=items,
                                  median_ms={k: statistics.median(a['ms'] for a in v) for k, v in items.items()})), flush=True)


if __name__ == '__main__':
    main()

# EOF: "probe_abc.py"
