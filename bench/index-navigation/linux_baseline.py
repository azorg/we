#!/usr/bin/env python3
# File: "linux_baseline.py"
"""Collect release diagnostics; exit nonzero when source coverage is incomplete."""

import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
NVME = ['host/apple.c:1585', 'host/core.c:5271', 'host/fc.c:3538', 'host/nvme.h:912',
        'host/pci.c:3736', 'host/rdma.c:2347', 'host/tcp.c:3345', 'target/loop.c:566']


def digest(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def run(args, cwd, env):
    return subprocess.run(args, cwd=cwd, env=env, capture_output=True, text=True, timeout=300)


def check_refs(root, binary, env, term, expected):
    result = run([binary, 'idx', 'refs', term, '--root', root, '--limit', '500'], root, env)
    if result.returncode or result.stderr:
        raise RuntimeError('Reference query failed')
    actual = sorted(re.findall(r'^([^:\n]+:\d+):', result.stdout, re.M))
    if len(actual) != len(result.stdout.splitlines()):
        raise ValueError('Unrecognized reference line')
    # Do not publish unknown paths from an unexpected tree.
    return dict(count=len(actual), missing=list((Counter(expected) - Counter(actual)).elements()),
                extra=sum((Counter(actual) - Counter(expected)).values()), matches=actual == expected)


def coverage(root, binary, env, term, expected, candidate):
    with tempfile.TemporaryDirectory() as tmp:
        local = dict(env, WEIDX_CACHE=tmp)
        result = run([binary, 'idx', 'build', '--json', '--root', root], root, local)
        if result.returncode or result.stderr:
            raise RuntimeError('Fixture build failed')
        check = run([binary, 'idx', 'check', '--root', root], root, local)
        if check.returncode:
            raise RuntimeError('Fresh fixture failed check')
        row = dict(files=json.loads(result.stdout)['files'], expected=expected, check=check.returncode,
                   **check_refs(root, binary, local, term, expected))
        if candidate:
            check_cmd = [candidate, 'idx', 'check', '--root', root]
            db = Path(json.loads(result.stdout)['cache'])
            before = digest(db)
            row['old_check'] = run(check_cmd, root, local).returncode
            row['check_preserved_db'] = digest(db) == before
            row['refreshed'] = check_refs(root, candidate, local, term, expected)
            row['new_check'] = run(check_cmd, root, local).returncode
            row['clean'] = coverage(root, candidate, env, term, expected, None)
        return row


def target_probes(tree, binary, env, candidate=None):
    result = {}
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        for directory in ('source', 'target'):
            (root / directory).mkdir()
            (root / directory / 'probe.c').write_text('int indexed_probe(void) { return 0; }\n')
        # Include a real compiler output, not an assumption that all target files are sources.
        obj = root / 'target' / 'probe.o'
        subprocess.run(['cc', '-c', 'source/probe.c', '-o', obj], cwd=root, check=True)
        if b'\0' not in obj.read_bytes():
            raise ValueError('Invalid binary control')
        (root / 'source/probe.o').write_bytes(obj.read_bytes())
        (root / 'build').mkdir()
        (root / 'build/probe.c').write_text('int indexed_probe(void) { return 0; }\n')
        expected = ['source/probe.c:1', 'target/probe.c:1']
        result['synthetic'] = coverage(root, binary, env, 'indexed_probe(', expected, candidate)
        # A separate control checks both a recognized binary and a build directory.
        (root / 'source/binary.c').write_bytes(obj.read_bytes())
        result['binary_control'] = coverage(root, binary, env, 'indexed_probe(', expected, candidate)
    root = tree / 'drivers/nvme'
    grep = run(['grep', '-rnF', '--include=*.c', '--include=*.h', '--', 'nvme_init_ctrl(', '.'], root, env)
    if grep.returncode or grep.stderr or sorted(re.findall(r'^\./([^:\n]+:\d+):', grep.stdout, re.M)) != NVME:
        raise ValueError('Release reference set changed')
    result['nvme'] = coverage(root, binary, env, 'nvme_init_ctrl(', NVME, candidate)
    return result


def diagnostics(repo, tree, out, env):
    overlays = {'internal/ext-idx/release_probe_test.go': 'c_limits_test.go.in',
                'internal/idx/release_probe_test.go': 'scan_test.go.in'}
    overlay = out / 'overlay.json'
    overlay.write_text(json.dumps({'Replace': {str(repo / k): str(HERE / v) for k, v in overlays.items()}}))
    env = dict(env, LINUX_TREE=str(tree), GOMAXPROCS='2')
    result = {'sources': {v: digest(HERE / v) for v in overlays.values()}}
    for name, pkg in [('ReleaseLimits', 'ext-idx'), ('ProfileMixed', 'idx'), ('ReleaseScan', 'idx')]:
        cmd = ['go', 'test', '-overlay', overlay, '-count=1', '-v', '-run', '^Test' + name + '$']
        if name == 'ProfileMixed':
            cmd.extend(['-cpuprofile', out / 'mixed.cpu', '-o', repo / 'bin/idx-profile.test'])
        proc = run(cmd + ['./internal/' + pkg], repo, env)
        (out / (name + '.log')).write_text(proc.stdout + proc.stderr)
        if proc.returncode or '--- PASS: Test' + name not in proc.stdout:
            raise RuntimeError('See local log for ' + name)
        if name == 'ReleaseLimits':
            sites = re.findall(r'LIMIT (\w+) idx-c-family:(\d+):', proc.stdout)
            result['lua_sites'] = {k: int(v) for k, v in sites}
            if len(sites) != 4 or set(result['lua_sites']) != {'rows', 'tokens', 'header', 'verifier'}:
                raise ValueError('Incomplete limit diagnostics')
        if name == 'ProfileMixed':
            result['phase_us'] = {k: int(v) for k, v in re.findall(r'^PHASE (\w+) (\d+)$', proc.stdout, re.M)}
            if set(result['phase_us']) != {'build', 'fresh', 'edit_go', 'edit_c'}:
                raise ValueError('Incomplete profile')
        if name == 'ReleaseScan':
            result['scan'] = [json.loads(line[5:]) for line in proc.stdout.splitlines() if line.startswith('SCAN ')]
            if [r['root'] for r in result['scan']] != ['init', 'kernel/sched', 'drivers/nvme', 'kernel', '.']:
                raise ValueError('Unexpected roots')
            if any(sum(row[key].values()) != row['files'] for key in ('scan', 'analysis') for row in result['scan']):
                raise ValueError('Incomplete release inventory')
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--tree', required=True, type=Path)
    parser.add_argument('--repo', required=True, type=Path)
    parser.add_argument('--out', required=True, type=Path)
    parser.add_argument('--target-candidate', type=Path, help='Check a new CLI against the baseline cache')
    args = parser.parse_args()
    tree, repo, out = args.tree.resolve(strict=True), args.repo.resolve(strict=True), args.out.resolve()
    archive = tree.parent / 'linux-7.3.11.tar.xz'
    if digest(archive) != '8113b22d40f3b971283e134e5c666b3ad7f3874d9c1e9bbc0356ca3ff6cfc65e':
        raise ValueError('Expected the Linux 7.3.11 release archive next to the tree')
    if tree.name != 'linux-7.3.11' or out.is_relative_to(tree) or repo == tree:
        raise ValueError('Use a separate output directory and an unmodified release tree')
    candidate = args.target_candidate.resolve(strict=True) if args.target_candidate else None
    out.mkdir(mode=0o700, parents=True, exist_ok=False)
    empty = out / 'empty'
    empty.mkdir(mode=0o700)
    env = dict(os.environ, LC_ALL='C', WE_IDX_ANALYZERS_DIR=str(empty))
    rev = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=repo, text=True).strip()
    if rev != 'c3adadb760cebc21e82aaec352db801f3f2ab82e' or subprocess.check_output(['git', 'status', '--porcelain'], cwd=repo):
        raise ValueError('Use a clean worktree at c3adadb7')
    binary = repo / 'bin/we'
    if candidate == binary.resolve():
        raise ValueError('Keep the candidate separate from the baseline build')
    subprocess.run(['make', 'build'], cwd=repo, env=env, check=True, stdout=subprocess.DEVNULL)
    result = dict(rev=rev, binary_sha256=digest(binary), driver_sha256=digest(Path(__file__)),
                  target=target_probes(tree, binary, env, candidate))
    if candidate:
        result['candidate_sha256'] = digest(candidate)
        passed = all(r['old_check'] == 1 and r['check_preserved_db'] and r['new_check'] == 0
                     and r['refreshed']['matches'] and r['clean']['matches'] for r in result['target'].values())
    else:
        result.update(diagnostics(repo, tree, out, env))
        passed = all(row['matches'] for row in result['target'].values())
    (out / 'result.json').write_text(json.dumps(result, indent=2) + '\n')
    if not passed:
        raise SystemExit('Incomplete source coverage; see result.json')


if __name__ == '__main__':
    main()

# EOF: "linux_baseline.py"
