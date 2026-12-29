#!/usr/bin/env python3
# File: "kernel_smoke.py"
"""Time Linux tree builds and literal queries with stock limits on Linux."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile
import time

CASES = {
    '.': ('start_kernel', 'init/main.c'),
    'kernel': ('wake_up_process', 'sched/core.c'),
    'kernel/sched': ('wake_up_process', 'core.c'),
    'drivers/nvme': ('nvme_init_ctrl', 'host/core.c'),
    'init': ('start_kernel', 'main.c'),
}
MISS = 'we_qa_absent_symbol_0111('


def census(root):
    regular = size = sources = source_bytes = large = lines = 0
    for directory, _, files in os.walk(root):
        for filename in files:
            path = Path(directory) / filename
            info = path.lstat()
            if not stat.S_ISREG(info.st_mode):
                continue
            regular += 1
            size += info.st_size
            if path.suffix not in ('.c', '.h'):
                continue
            sources += 1
            source_bytes += info.st_size
            large += info.st_size > 4 << 20
            with path.open('rb') as stream:
                for chunk in iter(lambda: stream.read(1 << 20), b''):
                    lines += chunk.count(b'\n')
    return dict(regular=regular, bytes=size, c_h=sources, c_h_bytes=source_bytes,
                c_h_newlines=lines, c_h_over_4MiB=large)


def measure(cmd, cwd, env):
    # File descriptors prevent blocked pipes while wait4 collects per-process RSS.
    with tempfile.TemporaryFile() as stdout, tempfile.TemporaryFile() as stderr:
        start = time.monotonic()
        with subprocess.Popen(cmd, cwd=cwd, env=env, stdout=stdout, stderr=stderr) as proc:
            _, status, usage = os.wait4(proc.pid, 0)
            proc.returncode = os.waitstatus_to_exitcode(status)
        elapsed = time.monotonic() - start
        stdout.seek(0)
        stderr.seek(0)
        data = stdout.read()
        error = stderr.read().decode(errors='replace').strip()
    result = dict(rc=proc.returncode, wall_s=elapsed, user_s=usage.ru_utime,
                  system_s=usage.ru_stime, peak_kib=usage.ru_maxrss, stdout_bytes=len(data))
    if error:
        result['error'] = error.replace(str(cwd), '<root>')[:300]
    return result, data


def query(cmd, root, env):
    result, data = measure(cmd, root, env)
    locations = sorted(re.findall(rb'^(?:\./)?([^:\n]+:[0-9]+):', data, re.M))
    result.update(hits=len(locations), locations_sha256=hashlib.sha256(b'\n'.join(locations)).hexdigest())
    return result


def probe(binary, tree, rel, cache, rep):
    root = tree / rel
    symbol, filename = CASES[rel]
    env = dict(os.environ, LC_ALL='C', WEIDX_CACHE=str(cache), WE_IDX_ANALYZERS_DIR=str(cache / 'empty'))
    idx = [binary, 'idx']
    grep = ['grep', '-rnF', '--include=*.c', '--include=*.h', '--']
    build, data = measure(idx + ['build', '--root', root, '--json'], root, env)
    if build['rc'] == 0:
        info = json.loads(data)
        build.update({k: info[k] for k in ('files', 'decls', 'docs')})
        build['db_bytes'] = Path(info['cache']).stat().st_size
    check, _ = measure(idx + ['check', '--root', root], root, env)
    print(json.dumps(dict(root=rel, rep=rep, build=build, check=check)), flush=True)
    for text in (symbol + '(', MISS):
        commands = {'grep': grep + [text, '.'], 'refs': idx + ['refs', text, '--root', root, '--limit', '500']}
        if build['rc']:
            # A failed rebuild is not a warm query. Retry once per root, never time it as a hit.
            if rep != 1 or text == MISS:
                del commands['refs']
        order = list(commands) if rep % 2 else list(reversed(commands))
        results = {name: query(commands[name], root, env) for name in order}
        print(json.dumps(dict(root=rel, rep=rep, literal=text, **results)), flush=True)
    if build['rc']:
        return
    for action, arg in [('sym', symbol), ('search', symbol), ('file', filename)]:
        result, data = measure(idx + [action, arg, '--root', root, '--limit', '500'], root, env)
        result['rows'] = len(data.splitlines()) if result['rc'] == 0 else 0
        result['target'] = bool(re.search(rb'\b' + symbol.encode() + rb'\b', data))
        print(json.dumps(dict(root=rel, rep=rep, action=action, arg=arg, **result)), flush=True)


def controls(binary, tree):
    # Use the release header in isolation, retaining its closing guard in every variant.
    header = tree / 'arch/arm/boot/dts/nxp/imx/imx53-pinfunc.h'
    lines = header.read_bytes().splitlines(keepends=True)
    ids = [i for i, line in enumerate(lines) if re.match(rb'^\s*#\s*define\s+', line)]
    if len(ids) != 1176:
        raise ValueError('Expected the Linux 7.3.11 header')
    for count in [999, 1000, 1001, len(ids)]:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'tree'
            root.mkdir()
            env = dict(os.environ, LC_ALL='C', WEIDX_CACHE=str(Path(tmp) / 'cache'),
                       WE_IDX_ANALYZERS_DIR=str(Path(tmp) / 'empty'))
            part = lines[:ids[count]] + lines[ids[-1]+1:] if count < len(ids) else lines
            data = b''.join(part)
            (root / header.name).write_bytes(data)
            result, raw = measure([binary, 'idx', 'build', '--root', root, '--json'], root, env)
            print(json.dumps(dict(defines=count, bytes=len(data), sha256=hashlib.sha256(data).hexdigest(),
                                  rc=result['rc'], decls=json.loads(raw)['decls'] if raw else None,
                                  error=result.get('error', ''))))
    root = tree / 'drivers/nvme'
    with tempfile.TemporaryDirectory() as tmp:
        env = dict(os.environ, LC_ALL='C', WEIDX_CACHE=tmp, WE_IDX_ANALYZERS_DIR=str(Path(tmp) / 'empty'))
        idx = [binary, 'idx']
        subprocess.run(idx + ['build', '--root', root], cwd=root, env=env, check=True, stdout=subprocess.DEVNULL)
        text = 'nvme_init_ctrl('
        commands = {'grep': ['grep', '-rnF', '--include=*.c', '--include=*.h', '--exclude-dir=target', '--', text, '.'],
                    'refs': idx + ['refs', text, '--root', root, '--limit', '500']}
        for rep in range(1, 11):
            order = list(commands) if rep % 2 else list(reversed(commands))
            results = {k: query(commands[k], root, env) for k in order}
            print(json.dumps(dict(control='nvme-without-target', rep=rep, literal=text, **results)))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--bin', type=Path, required=True)
    parser.add_argument('--tree', type=Path, required=True)
    parser.add_argument('--controls', action='store_true')
    args = parser.parse_args()
    binary, tree = args.bin.resolve(strict=True), args.tree.resolve(strict=True)
    if args.controls:
        controls(binary, tree)
        return
    print(json.dumps(dict(binary_sha256=hashlib.sha256(binary.read_bytes()).hexdigest(),
                          version=subprocess.check_output([binary, '--version'], text=True).strip(),
                          grep=subprocess.check_output(['grep', '--version'], text=True).splitlines()[0])))
    for rel in CASES:
        print(json.dumps(dict(root=rel, census=census(tree / rel))), flush=True)
    for rep in range(1, 4):
        for rel in CASES:
            with tempfile.TemporaryDirectory(prefix='we-kernel-') as tmp:
                probe(binary, tree, rel, Path(tmp), rep)


if __name__ == '__main__':
    main()

# EOF: "kernel_smoke.py"
