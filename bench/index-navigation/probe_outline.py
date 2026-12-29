#!/usr/bin/env python3
# File: "probe_outline.py"
"""Check compact declaration outlines versus reading complete source files."""

import argparse
import json
import os
from pathlib import Path
import re
import statistics
import tempfile

from run import run
from run_abc import REV, fixture


CASES = {
    'pkg/markdown/math.go': ['tokenizeInlineMath', 'restoreInlineMath', 'RenderInlineMath', 'matchBlockMath'],
    'extensions/beep/main.lua': ['wav_file', 'volume_arg', 'play', 'event'],
    'scripts/sbom.py': ['read_go', 'read_reqs', 'build', 'render'],
    'scripts/build-docs.sh': ['subst', 'check_placeholders', 'md_to_txt_fallback', 'build_one'],
}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--bin', required=True, type=Path)
    binary = str(p.parse_args().bin.resolve())
    with tempfile.TemporaryDirectory(prefix='we-outline-') as tmp:
        root = Path(tmp)
        ws = root / 'work'
        ws.mkdir()
        fixture(Path(__file__).resolve().parents[2], ws)
        env = dict(os.environ, LC_ALL='C', WEIDX_CACHE=str(root / 'cache'), WE_IDX_ANALYZERS_DIR=str(root / 'none'))
        rc, wall, _, err = run([binary, 'idx', 'build'], ws, env)
        if rc:
            raise RuntimeError(err)
        print(json.dumps(dict(rev=REV, index_build_s=wall)))
        for path, names in CASES.items():
            cmd = [binary, 'idx', 'file', path]
            probes = [run(cmd, ws, env) for _ in range(5)]
            source = (ws / path).read_bytes()
            results = []
            for rc, secs, out, err in probes:
                rows = [s for s in out.splitlines() if s.startswith(path + ':')]
                hits = {n: any(re.search(r'\b' + n + r'\b', s.partition(': ')[2].split(' // ', 1)[0]) for s in rows) for n in names}
                results.append(dict(rc=rc, ms=secs*1000, bytes=len(out.encode()), hits=hits,
                                    stderr_bytes=len(err.encode())))
            print(json.dumps(dict(file=path, source_bytes=len(source), expected_names=names, results=results,
                                  median_ms=statistics.median(r['ms'] for r in results),
                                  outline=probes[0][2])))


if __name__ == '__main__':
    main()

# EOF: "probe_outline.py"
