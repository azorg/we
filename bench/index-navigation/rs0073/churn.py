#!/usr/bin/env python3
# File: "churn.py"
"""Replay RS-0073 churn using the shipped CLI and an independent fixture oracle."""

import argparse
from contextlib import closing
import hashlib
import io
import json
import os
from pathlib import Path
import platform
import shutil
import signal
import sqlite3
import subprocess
import tarfile
import tempfile
import time
from datetime import datetime, timezone

REVISION = '77d6284e40a823a513f8f9f969394a8dfe648328'
REPO = Path(__file__).resolve().parents[3]
SCALES = (1, 10, 100, 1000)
NFILES = 1200
TIMEOUT = 90


def sha(data):
    return hashlib.sha256(data).hexdigest()


def digest(rows):
    return sha(json.dumps(rows, separators=(',', ':')).encode())


def elapsed(start):
    return round((time.perf_counter_ns() - start) / 1e6, 3)


def require(ok, label):
    if not ok:
        raise RuntimeError(label)


def invoke(argv, cwd, env, rc=0):
    start = time.perf_counter_ns()
    p = subprocess.run(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                       capture_output=True, timeout=TIMEOUT)
    ms = elapsed(start)
    require(p.returncode == rc and not p.stderr,
            f'{Path(argv[0]).name} {argv[1]}: expected exit {rc} with no stderr, '
            f'got exit {p.returncode}, stdout={len(p.stdout)} B, stderr={len(p.stderr)} B')
    return p.stdout, ms


def path_for(i, prefix='src'):
    return f'{prefix}/bucket{i // 40:02d}/part{i:04d}.go'


def fixture_text(i, generation):
    return (f'package sample\n\n// Fixture {i:04d}\n'
            f'func Marker{generation}{i:04d}() int {{\n\treturn {i}\n}}\n\n'
            f'func Keep{i:04d}() bool {{ return true }}\n\n'
            f'func Extra{i:04d}() int {{ return 1 }}\n\n'
            f'func Last{i:04d}() {{}}\n').encode('ascii')


def fixture_rows(state):
    # Fixed layout: independent of the provider, its analyzer, and SQL.
    return sorted((path, 'go', 'func', name, '', start, end)
                  for path, (i, generation) in state.items()
                  for name, start, end in ((f'Marker{generation}{i:04d}', 4, 6),
                                           (f'Keep{i:04d}', 8, 8),
                                           (f'Extra{i:04d}', 10, 10),
                                           (f'Last{i:04d}', 12, 12)))


def base_state():
    return {path_for(i): (i, 'Base') for i in range(NFILES)}


def modified(state, count):
    return state | {path_for(i): (i, 'Next') for i in range(count)}


def branch_state(state):
    out = modified(state, 90)
    for i in range(90, 110):
        del out[path_for(i)]
    out.update({path_for(i, 'moved'): (i, 'Base') for i in range(100, 110)})
    out.update({path_for(i): (i, 'Next') for i in range(NFILES, NFILES + 10)})
    return out


class Setup:
    def __init__(self, tmp, go):
        self.env = dict(PATH=os.defpath, LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
                        HOME=str(tmp / 'git-home'), GIT_CONFIG_NOSYSTEM='1',
                        GIT_CONFIG_GLOBAL=os.devnull, GIT_NO_LAZY_FETCH='1',
                        GIT_ALLOW_PROTOCOL='', GIT_TERMINAL_PROMPT='0')
        self.git_args = ('git', '--no-replace-objects', '-c', 'core.hooksPath=/dev/null',
                         '-c', 'maintenance.auto=false', '-c', 'gc.auto=0')
        self.provider = {}
        for name in ('main.lua', 'store.lua', 'manifest.yaml'):
            self.provider[name] = self.git(REPO, 'show', f'{REVISION}:extensions/index-go/{name}')[0]
        source = tmp / 'source'
        source.mkdir()
        archive, _ = self.git(REPO, 'archive', REVISION, 'cmd', 'internal', 'pkg',
                              'redact', 'version', 'VERSION.txt', 'go.mod', 'go.sum')
        with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
            tar.extractall(source, filter='data')
        env = {k: os.environ[k] for k in ('HOME', 'GOPATH', 'GOMODCACHE', 'GOCACHE') if k in os.environ}
        env.update(PATH=os.defpath, LC_ALL='C', GOENV='off', GOWORK='off', GOTOOLCHAIN='local',
                   GOPROXY='off', GOSUMDB='off', CGO_ENABLED='0')
        self.we = tmp / 'we'
        toolchain, _ = invoke([go, 'version'], source, env)
        version = (source / 'VERSION.txt').read_text().strip()
        ldflags = (f'-s -w -X github.com/azorg/we/version.GitHash={REVISION[:7]}'
                   f' -X github.com/azorg/we/version.Version={version}')
        _, build_ms = invoke([go, 'build', '-mod=readonly', '-trimpath', '-buildvcs=false',
                              '-ldflags', ldflags, '-o', str(self.we), './cmd/we'], source, env)
        self.identity = dict(revision=REVISION, binary_sha256=sha(self.we.read_bytes()),
                             go=toolchain.decode().strip(), compile_ms=build_ms,
                             provider_sha256={k: sha(v) for k, v in self.provider.items()},
                             replay_sha256=sha(Path(__file__).read_bytes()))

    def git(self, cwd, *args):
        return invoke([*self.git_args, *args], cwd, self.env)


class Fixture:
    def __init__(self, folder, setup):
        self.setup = setup
        self.ws = folder / 'work'
        self.ws.mkdir(parents=True)
        self.store = folder / 'store'
        self.home = folder / 'home'
        self.home.mkdir()
        self.agent = folder / 'agent'
        extension = self.agent / 'ext' / 'index-go'
        extension.mkdir(parents=True)
        for name, data in setup.provider.items():
            (extension / name).write_bytes(data)
        self.env = dict(setup.env, HOME=str(self.home), WE_AGENT_DIR=str(self.agent),
                        WE_MANAGED_POLICY=str(self.home / 'managed.yaml'),
                        WEIDX_STORE_DIR=str(self.store), WEIDX_QUOTA_MB='128',
                        **{f'XDG_{key}_HOME': str(self.home / key) for key in ('CONFIG', 'DATA', 'CACHE', 'STATE')})
        self.base = base_state()
        self.write_state({}, self.base)

    def write_state(self, before, after):
        for rel in sorted(before.keys() - after.keys()):
            (self.ws / rel).unlink()
        for rel, (i, generation) in sorted(after.items()):
            if before.get(rel) != (i, generation):
                p = self.ws / rel
                p.parent.mkdir(parents=True, exist_ok=True)
                p.write_bytes(fixture_text(i, generation))

    @staticmethod
    def expected_hashes(state):
        return [(path, len(data), sha(data)) for path, (i, gen) in sorted(state.items())
                for data in (fixture_text(i, gen),)]

    def hashes(self, state):
        paths = {p.relative_to(self.ws).as_posix(): p for p in self.ws.rglob('*.go')}
        require(paths.keys() == state.keys(), 'Fixture path set differs from oracle')
        fingerprints = []
        for path, p in sorted(paths.items()):
            data = p.read_bytes()
            fingerprints.append((path, len(data), sha(data)))
        require(fingerprints == self.expected_hashes(state), 'Fixture bytes differ from oracle')
        return fingerprints

    def same_stat_edit(self, count):
        state = modified(self.base, count)
        start = time.perf_counter_ns()
        for i in range(count):
            p = self.ws / path_for(i)
            old = p.read_bytes()
            st = p.stat()
            new = fixture_text(i, 'Next')
            p.write_bytes(new)
            os.utime(p, ns=(st.st_atime_ns, st.st_mtime_ns))
            new_st = p.stat()
            require(st.st_size == new_st.st_size and st.st_mtime_ns == new_st.st_mtime_ns
                    and sha(old) != sha(new), 'Same-stat edit control failed')
        return state, elapsed(start)

    def command(self, action, *args):
        return [str(self.setup.we), 'idx', action, '--json', '--provider', 'go', *args]

    def idx(self, action, *args, rc=0):
        raw, ms = invoke(self.command(action, *args), self.ws, self.env, rc)
        return json.loads(raw), dict(ms=ms, rc=rc)

    def disk(self):
        out = {}
        for p in sorted(self.store.rglob('*')):
            if p.is_file():
                require(p.name in ('go.sqlite', 'go.sqlite-journal', 'go.sqlite-wal', 'go.sqlite-shm')
                        and p.name not in out, 'Unexpected index store file')
                st = p.stat()
                out[p.name] = dict(bytes=st.st_size, allocated_bytes=st.st_blocks * 512)
        return dict(files=out, bytes=sum(x['bytes'] for x in out.values()),
                    allocated_bytes=sum(x['allocated_bytes'] for x in out.values()))

    def db_path(self):
        paths = list(self.store.rglob('go.sqlite'))
        require(len(paths) == 1, 'Expected exactly one private Go database')
        return paths[0]

    def summary(self, action, state, freshness=None):
        body, metrics = self.idx(action, rc=int(freshness in ('missing', 'stale')))
        count = len(state)
        providers = body['providers']
        require(len(providers) == 1 and providers[0]['id'] == 'go', 'Unexpected provider selection')
        p = providers[0]
        require(body['action'] == action and not body.get('partial') and not body.get('warnings')
                and p['status'] == 'complete' and not p.get('warnings') and not p.get('message')
                and body['files'] == p.get('files', 0) == count
                and body['records'] == p.get('records', 0) == 4 * count
                and (freshness is None or p.get('state') == freshness)
                and (freshness is None or bool(body.get('stale')) == (freshness != 'fresh')),
                f'Unexpected {action} summary (expected {freshness or "complete"})')
        return dict(metrics, files=count, records=4 * count, state=p.get('state'),
                    reported_db_bytes=body['db-bytes'], disk=self.disk())

    def query(self, action, query, expected):
        body, metrics = self.idx(action, query, rc=0 if expected else 1)
        rows = body.get('records') or []
        actual = sorted((r['path'], r['language'], r['kind'], r['name'], r.get('owner', ''),
                         r['start'], r['end']) for r in rows)
        require(body['status'] == 'complete' and not body.get('partial') and not body.get('truncated')
                and not body.get('warnings') and not body.get('diagnostics')
                and all(r['provider'] == 'go' and r['status'] == 'complete' and not r.get('truncated')
                        and not r.get('warnings') for r in rows)
                and actual == expected, f'CLI {action} oracle mismatch')
        return dict(metrics, action=action, query=query, rows=len(actual), rows_sha256=digest(actual),
                    disk=self.disk())

    def probe(self, state, name):
        return self.query('sym', name, [row for row in fixture_rows(state) if row[3] == name])

    def audit(self, state, workspace_state=None):
        expected = fixture_rows(state)
        live = self.hashes(state if workspace_state is None else workspace_state)
        fingerprints = live if workspace_state is None else self.expected_hashes(state)
        # Reopen only after the CLI exits. Read-only so the audit cannot repair the store.
        with closing(sqlite3.connect(self.db_path().as_uri() + '?mode=ro', uri=True)) as db:
            def read(sql):
                return db.execute(sql).fetchall()

            require(read('PRAGMA integrity_check') == [('ok',)], 'SQLite integrity_check failed')
            files = read('SELECT * FROM files ORDER BY path')
            rows = read('SELECT * FROM records ORDER BY id')
            meta = read('SELECT * FROM meta ORDER BY key')
            actual = sorted((path, lang, kind, name, owner, start, end)
                            for _, path, start, end, _, kind, name, owner, lang, _ in rows)
            require(actual == expected and all(row[-1] == 'complete' for row in rows),
                    'SQLite declaration multiset differs from oracle')
            require([(p, n, h) for p, n, _, h, *_ in files] == fingerprints
                    and all(row[4:] == ('go', 12, 'complete', 4, 'sample') for row in files),
                    'SQLite file inventory or fingerprints differ from oracle')
        return dict(integrity_check='ok', files=len(files), rows=len(actual),
                    fixture_sha256=digest(fingerprints), canonical_rows_sha256=digest(expected),
                    actual_rows_sha256=digest(actual), generation_sha256=digest([files, rows, meta]),
                    disk=self.disk())

    def cancel_in_journal(self):
        # Signal the stock CLI only after observing its nonempty rollback journal.
        journal = self.db_path().with_name('go.sqlite-journal')
        require(not journal.exists(), 'Unexpected journal before interrupt trial')
        start = time.perf_counter_ns()
        observed = None
        with subprocess.Popen(self.command('build'), cwd=self.ws, env=self.env,
                              stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE) as p:
            try:
                while p.poll() is None and elapsed(start) < TIMEOUT * 1000:
                    try:
                        size = journal.stat().st_size
                    except FileNotFoundError:
                        size = 0
                    if size:
                        observed = dict(journal_bytes=size, signal_ms=elapsed(start))
                        p.send_signal(signal.SIGINT)
                        break
                    time.sleep(0.001)
                stdout, stderr = p.communicate(timeout=5)
            except BaseException:
                p.kill()
                p.communicate()
                raise
        return dict(observation=observed, rc=p.returncode, ms=elapsed(start),
                    stdout_bytes=len(stdout), stderr_bytes=len(stderr), disk=self.disk())


def baseline(f):
    return dict(missing=f.summary('check', {}, 'missing'), build=f.summary('build', f.base),
                audit=f.audit(f.base), fresh=f.summary('check', f.base, 'fresh'))


def stale_snapshot(f, before, after, prior_audit):
    check = f.summary('check', before, 'stale')
    audit = f.audit(before, workspace_state=after)
    require(audit['generation_sha256'] == prior_audit['generation_sha256'],
            'Stale check changed the committed generation')
    return dict(check=check, audit=audit)


def edit_case(f, count):
    case = dict(edits=count, baseline=baseline(f))
    state, case['edit_ms'] = f.same_stat_edit(count)
    case['same_size_same_mtime_different_content'] = count
    case['stale'] = stale_snapshot(f, f.base, state, case['baseline']['audit'])
    case['first_query_refresh'] = f.probe(state, f'MarkerNext{count - 1:04d}')
    case['fresh'] = f.summary('check', state, 'fresh')
    case['audit'] = f.audit(state)
    case['old_symbol'] = f.probe(state, f'MarkerBase{count - 1:04d}')
    return case


def branch_case(f):
    git = f.setup.git
    git(f.ws, 'init', '-q', '--template=', '-b', 'base')

    def commit(message):
        git(f.ws, 'add', '--all')
        git(f.ws, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@localhost',
            'commit', '--no-gpg-sign', '-qm', message)

    commit('base fixture')
    git(f.ws, 'switch', '-qc', 'churn')
    branch = branch_state(f.base)
    f.write_state(f.base, branch)
    commit('churn fixture')
    git(f.ws, 'switch', '-q', 'base')
    evidence = dict(changes=dict(replacements=90, deletions=10, additions=10, moves=10), baseline=baseline(f))
    prior_audit = evidence['baseline']['audit']
    for name, prior, state, probe_name, absent in (
        ('churn', f.base, branch, 'MarkerNext0000', 'MarkerBase0090'),
        ('base', branch, f.base, 'MarkerBase0000', 'MarkerNext0000'),
    ):
        _, checkout_ms = git(f.ws, 'switch', '-q', name)
        evidence[name] = dict(checkout_ms=checkout_ms, stale=stale_snapshot(f, prior, state, prior_audit),
                              first_query_refresh=f.probe(state, probe_name),
                              fresh=f.summary('check', state, 'fresh'), audit=f.audit(state),
                              absent_symbol=f.probe(state, absent))
        prior_audit = evidence[name]['audit']
    require(evidence['base']['audit']['actual_rows_sha256'] ==
            evidence['baseline']['audit']['actual_rows_sha256'], 'Return checkout did not reset rows')
    start = time.perf_counter_ns()
    shutil.rmtree(f.store)
    evidence['reset_delete_ms'] = elapsed(start)
    evidence['reset'] = baseline(f)
    require(evidence['reset']['audit']['actual_rows_sha256'] ==
            evidence['base']['audit']['actual_rows_sha256'], 'Clean rebuild differs from incremental return')
    return evidence


def interrupt_case(f):
    case = dict(edits=1000, baseline=baseline(f))
    state, case['edit_ms'] = f.same_stat_edit(case['edits'])
    case['stale'] = stale_snapshot(f, f.base, state, case['baseline']['audit'])
    case['interrupted_build'] = interruption = f.cancel_in_journal()
    if interruption['observation'] is None or interruption['rc'] != -signal.SIGINT:
        case['result'] = 'inconclusive: journal not observed or process did not exit by SIGINT'
    else:
        require(not interruption['stdout_bytes'] and not interruption['stderr_bytes'],
                'Interrupted CLI emitted a reply or diagnostic')
        case['reopened'] = stale_snapshot(f, f.base, state, case['baseline']['audit'])
        case['result'] = 'previous generation preserved after SIGINT'
    case['retry_build'] = f.summary('build', state)
    case['fresh'] = f.summary('check', state, 'fresh')
    case['retry_audit'] = f.audit(state)
    case['new_symbol'] = f.probe(state, 'MarkerNext0999')
    case['old_symbol'] = f.probe(state, 'MarkerBase0999')
    return case


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--go', type=Path, help='installed Go toolchain (local cache only)')
    parser.add_argument('--out', type=Path, required=True, help='new evidence JSON file')
    args = parser.parse_args()
    if args.out.exists():
        parser.error('--out must not exist')
    go = str(args.go.resolve()) if args.go else shutil.which('go')
    if not go:
        parser.error('installed Go toolchain required')
    with tempfile.TemporaryDirectory(prefix='rs0073-churn-', dir='/tmp') as work:
        tmp = Path(work)
        setup = Setup(tmp, go)
        evidence = dict(study='RS-0073 B synthetic index churn', identity=setup.identity,
                        utc=datetime.now(timezone.utc).isoformat(timespec='seconds'),
                        platform=[platform.system(), platform.machine()], python=platform.python_version(),
                        audit_sqlite=sqlite3.sqlite_version, fixture=dict(files=NFILES, lines=NFILES * 12),
                        edits=[edit_case(Fixture(tmp / f'edit-{n}', setup), n) for n in SCALES],
                        branch=branch_case(Fixture(tmp / 'branch', setup)),
                        interrupt=interrupt_case(Fixture(tmp / 'interrupt', setup)))
    with args.out.open('x') as out:
        json.dump(evidence, out, indent=2)
        out.write('\n')


if __name__ == '__main__':
    main()

# EOF: "churn.py"
