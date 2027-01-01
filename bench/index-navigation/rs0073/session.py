#!/usr/bin/env python3
# File: "session.py"
"""Run three offline B/C/D session blocks on isolated RS-0071 slices."""

import argparse
from contextlib import contextmanager, ExitStack
from datetime import datetime, timezone
import io
import json
import os
from pathlib import Path
import platform
import shutil
import statistics
import subprocess
import sys
import tarfile
import tempfile
import time

sys.dont_write_bytecode = True
HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / 'rs0071'))
import cross
from run import REPO, invoke, required, sha

ARMS = ('B', 'C', 'D')


def size(root):
    return sum(p.stat().st_size for p in root.rglob('*') if p.is_file())


class Arm:
    def __init__(self, tmp, arm, setup):
        self.arm, self.setup = arm, setup
        self.ws = tmp / arm / 'work'
        self.ws.mkdir(parents=True)
        home = self.ws.parent / 'home'
        home.mkdir()
        self.store = self.ws.parent / 'store'
        self.agent = self.ws.parent / 'agent'
        self.env = dict(setup.env, HOME=str(home), WE_AGENT_DIR=str(self.agent),
                        WEIDX_STORE_DIR=str(self.store), WEIDX_QUOTA_MB='128',
                        WE_MANAGED_POLICY=str(home / 'managed.yaml'),
                        **{f'XDG_{key}_HOME': str(home / key) for key in ('CONFIG', 'DATA', 'CACHE', 'STATE')})
        self.proc = None
        for rel, data in setup.source.items():
            p = self.ws / rel
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_bytes(data)
        if arm == 'B':
            shutil.copytree(setup.agent, self.agent)

    def idx(self, *args):
        return [str(self.setup.we), 'idx', *args]

    def check(self, op, files):
        meta, raw = required(self.idx(op, '--json'), self.ws, self.env)
        expected = {provider: sum(f['language'] == lang for f in files.values())
                    for lang, provider in cross.PROVIDERS.items()}
        records = cross.check_build(raw, expected, op)
        sqlite = list(self.store.rglob('*.sqlite'))
        if {p.stem for p in sqlite} != set(expected) or len(sqlite) != len(expected) or not records:
            raise ValueError('B did not populate the four expected SQLite stores')
        return dict(ms=meta['ms'], records=records, sqlite_bytes=sum(p.stat().st_size for p in sqlite),
                    store_bytes=size(self.store))

    def query(self, q, files, reparsed):
        if self.arm == 'B':
            meta, raw = invoke(self.idx('sym', '--json', '--limit', str(cross.LIMIT), q), self.ws, self.env)
            rows = cross.c_records(raw, files)
            if meta['rc'] != (0 if rows else 1) or meta['stderr_bytes']:
                raise ValueError(f'Unexpected B status for {q}: {meta}')
            return meta['ms'], cross.normalized(rows)
        start = time.perf_counter_ns()
        if self.proc is None:
            mode = 'scan' if self.arm == 'C' else 'memo'
            self.proc = subprocess.Popen([str(self.setup.worker), mode, str(self.setup.providers)],
                                         cwd=self.ws, env=self.env, stdin=subprocess.PIPE,
                                         stdout=subprocess.PIPE, bufsize=0)
        raw = cross.receive(self.proc, q)
        elapsed = round((time.perf_counter_ns() - start) / 1e6, 3)
        body = json.loads(raw)
        expected = dict(files=len(files), bytes=sum(f['bytes'] for f in files.values()),
                        parsed=len(files) if self.arm == 'C' else reparsed)
        if body['counts'] != expected:
            raise ValueError(f'{self.arm} did not verify/parse the expected inputs: {body["counts"]} != {expected}')
        return elapsed, cross.normalized(body['records'])

    def hwm(self):
        with (Path('/proc') / str(self.proc.pid) / 'status').open() as status:
            return next(int(s.split()[1]) for s in status if s.startswith('VmHWM:'))

    def close(self, graceful):
        if self.proc is not None:
            proc, self.proc = self.proc, None
            try:
                if graceful:
                    proc.stdin.close()
                    if proc.wait(timeout=30):
                        raise RuntimeError(f'{self.arm} worker exited nonzero')
            finally:
                if proc.poll() is None:
                    proc.kill()
                    proc.wait()
                proc.stdin.close()
                proc.stdout.close()
        if self.arm != 'B' and (self.agent.exists() or self.store.exists()):
            raise RuntimeError(f'{self.arm} created a profile or store')


class Setup:
    def __init__(self, args, tmp):
        self.env = dict(PATH=os.defpath, LC_ALL='C', TZ='UTC', WE_OFFLINE='1', HOME=str(tmp / 'git-home'),
                        GIT_CONFIG_NOSYSTEM='1', GIT_NO_LAZY_FETCH='1')
        frozen = (HERE / 'session.json').read_bytes()
        self.spec = json.loads(frozen)
        snap = (cross.HERE / 'cross.json').read_bytes()
        if sha(snap) != self.spec['rs0071_cross_sha256']:
            raise ValueError('RS-0071 frozen query/corpus manifest changed')
        corpus = json.loads(snap)
        rev = self.spec['revision']

        def git(*argv):
            return required(['git', '--no-replace-objects', *argv], REPO, self.env)[1]

        self.source, self.files, self.anchors = {}, {}, {}
        self.agent = tmp / 'agent-template'
        provider_paths, provider_hashes = {}, {}
        for lang, paths in (corpus['we_files'] | corpus['linux_files']).items():
            provider = cross.PROVIDERS[lang]
            ext = self.agent / 'ext' / ('index-' + provider)
            ext.mkdir(parents=True)
            provider_paths[lang] = str(ext / 'main.lua')
            provider_hashes[provider] = {}
            for name in ('manifest.yaml', 'main.lua', 'store.lua'):
                data = git('show', f'{rev}:extensions/index-{provider}/{name}')
                (ext / name).write_bytes(data)
                provider_hashes[provider][name] = sha(data)
            for rel in paths:
                if isinstance(paths, list):
                    data = git('show', f'{rev}:{rel}')
                else:
                    data = (args.linux_tree / rel).read_bytes()
                    if sha(data) != paths[rel]:
                        raise ValueError(f'Unexpected Linux content for {rel}')
                self.source[rel] = data
                self.files[rel] = dict(language=lang, bytes=len(data), sha256=sha(data))
        for q, rows in corpus['queries'].items():
            self.anchors[q] = [(p, self.files[p]['language'], *cols) for p, *cols in rows]
        self.providers = tmp / 'providers.json'
        self.providers.write_text(json.dumps(provider_paths))

        src = tmp / 'src'
        src.mkdir()
        with tarfile.open(fileobj=io.BytesIO(git('archive', rev, 'cmd', 'internal', 'pkg', 'version', 'redact',
                                                'VERSION.txt', 'go.mod', 'go.sum'))) as archive:
            archive.extractall(src, filter='data')
        # Adapt RS-0071 so the bytes parsed are exactly those just hashed.
        outline, shared = cross.prepare_wrapper(tmp)
        parser = outline.read_text()
        before = 'language, source string) (reply, error) {\n\tsrc := mustRead(source)\n'
        if parser.count(before) != 1:
            raise ValueError('Unexpected RS-0071 parseSource signature')
        outline.write_text(parser.replace(before, 'language, src string) (reply, error) {\n'))
        worker = tmp / 'session.go'
        worker.write_bytes((HERE / 'session.go.in').read_bytes())
        # Share the existing record/catalog/lookup implementation, not its immutable memo.
        common = shared.read_text()
        declarations = common[common.index('type record struct'):common.index('func loadGroup')]
        lookup = common[common.index('func lookup('):common.index('func run()')]
        shared.write_text('package main\n\nimport "strings"\n\n' + declarations + lookup)
        build_env = {k: os.environ[k] for k in ('PATH', 'HOME', 'GOPATH', 'GOMODCACHE', 'GOCACHE') if k in os.environ}
        build_env.update(GOENV='off', GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
                         CGO_ENABLED='0', LC_ALL='C')
        go = str(args.go.resolve()) if args.go else shutil.which('go')
        if not go:
            raise RuntimeError('Go is required')
        sources = list(map(str, (outline, shared, worker)))
        _, deps = required([go, 'list', '-mod=readonly', '-deps', *sources], src, build_env)
        if any(term in deps.lower() for term in (b'sqlite', b'database/sql', b'github.com/azorg/we/')):
            raise RuntimeError('Worker must not link the product or a database')
        self.we, self.worker = tmp / 'we', tmp / 'session-worker'
        flags = ['-trimpath', '-mod=readonly', '-buildvcs=false']
        version = (src / 'VERSION.txt').read_text().strip()
        ldflags = f'-s -w -X github.com/azorg/we/version.GitHash={rev[:7]} -X github.com/azorg/we/version.Version={version}'
        b, _ = required([go, 'build', *flags, '-ldflags', ldflags, '-o', str(self.we), './cmd/we'], src, build_env)
        cd, _ = required([go, 'build', *flags, '-o', str(self.worker), *sources], src, build_env)

        def lua_version(binary):
            _, raw = required([go, 'version', '-m', str(binary)], src, build_env)
            return next(line.split()[2] for line in raw.decode().splitlines() if 'dep\tgithub.com/yuin/gopher-lua\t' in line)

        lua = lua_version(self.worker)
        if lua != lua_version(self.we):
            raise ValueError('Analyzer runtime version mismatch')
        _, toolchain = required([go, 'version'], src, build_env)
        paths = [HERE / n for n in ('session.py', 'session.go.in', 'session.json')]
        paths += [cross.HERE / n for n in ('cross.py', 'cross.go.in', 'cross.json', 'outline.go.in', 'run.py')]
        paths += [self.we, self.worker]
        self.evidence = dict(study='RS-0073 B/C/D session mini-pilot', revision=rev, protocol=self.spec,
                             hashes={p.name: sha(p.read_bytes()) for p in paths}, source=self.files,
                             providers=provider_hashes, go=toolchain.decode().strip(), gopher_lua=lua,
                             compile_ms=dict(B=b['ms'], CD=cd['ms']), linux_release=corpus['linux_release'],
                             platform=[platform.system(), platform.machine()], python=platform.python_version(),
                             utc=datetime.now(timezone.utc).isoformat(timespec='seconds'))

    @contextmanager
    def arms(self, root):
        with ExitStack() as cleanup:
            arms = {a: Arm(root, a, self) for a in ARMS}
            for arm in arms.values():
                cleanup.callback(arm.close, False)
            yield arms
            for arm in arms.values():
                arm.close(True)


def triplet(arms, files, q, order, reparsed):
    times, answers = {}, {}
    for a in order:
        times[a], counts = arms[a].query(q, files, reparsed)
        answers[a] = sorted(counts.elements())
    if any(answers[a] != answers['C'] for a in ARMS):
        raise ValueError(f'Non-equivalent {q}: {answers}')
    return times, answers['C']


def rotation(i):
    i %= len(ARMS)
    return ARMS[i:] + ARMS[:i]


def verify_member(arm, files):
    found = {p.relative_to(arm.ws).as_posix(): (p.stat().st_size, sha(p.read_bytes()))
             for p in arm.ws.rglob('*') if p.is_file()}
    if found != {p: (f['bytes'], f['sha256']) for p, f in files.items()}:
        raise ValueError(f'{arm.arm} source snapshot diverged')


def mutate(setup, root, block):
    spec = setup.spec['mutation']
    src, peer, added, renamed, old, new = (spec[k] for k in ('source', 'peer', 'added', 'renamed', 'old', 'new'))
    lang, kind, owner, start, end = spec['row']
    initial = setup.source[src]
    encoded_old, encoded_new = old.encode(), new.encode()
    if initial.count(encoded_old) != 3 or len(encoded_old) != len(encoded_new):
        raise ValueError('Frozen replacement no longer applicable')
    changed = initial.replace(b'libperf_print(', encoded_new + b'(').replace(b'libperf_init(libperf_print)',
                                                                            b'libperf_init(' + encoded_new + b')')
    if changed == initial or len(changed) != len(initial):
        raise ValueError('Invalid same-size edit')
    metadata = dict(language=lang, bytes=len(changed), sha256=sha(changed))
    files = dict(setup.files)
    expected = {old: {src, peer}, new: set()}
    stages = []
    with setup.arms(root) as arms:
        build = arms['B'].check('build', files)
        for stage in ('baseline', 'same_size_mtime', 'add', 'rename', 'delete', 'restart'):
            stats = {}
            reparsed = 0
            if stage == 'baseline' or stage == 'restart':
                reparsed = len(files)
            if stage == 'same_size_mtime':
                files[src] = metadata
                expected = {old: {peer}, new: {src}}
                reparsed = 1
            if stage == 'add':
                files[added] = metadata
                expected[new] = {src, added}
                reparsed = 1
            if stage == 'rename':
                files[renamed] = files.pop(added)
                expected[new] = {src, renamed}
                reparsed = 1
            if stage == 'delete':
                del files[src]
                expected[new] = {renamed}
            for a, arm in arms.items():
                ws = arm.ws
                if stage == 'same_size_mtime':
                    p = ws / src
                    before = p.stat()
                    p.write_bytes(changed)
                    os.utime(p, ns=(before.st_atime_ns, before.st_mtime_ns))
                    after = p.stat()
                    if (before.st_size, before.st_mtime_ns) != (after.st_size, after.st_mtime_ns):
                        raise ValueError(f'{a} did not preserve source size and mtime')
                    stats[a] = dict(size=after.st_size, mtime_ns=after.st_mtime_ns,
                                    before_sha256=setup.files[src]['sha256'], after_sha256=metadata['sha256'])
                elif stage == 'add':
                    (ws / added).parent.mkdir()
                    (ws / added).write_bytes(changed)
                elif stage == 'rename':
                    (ws / renamed).parent.mkdir()
                    (ws / added).rename(ws / renamed)
                elif stage == 'delete':
                    (ws / src).unlink()
                elif stage == 'restart':
                    arm.close(True)
                verify_member(arm, files)
            queries = []
            for i, q in enumerate((old, new)):
                order = rotation(block + len(stages) + i)
                times, rows = triplet(arms, files, q, order, reparsed if i == 0 else 0)
                if rows != sorted((p, lang, kind, q, owner, start, end) for p in expected[q]):
                    raise ValueError(f'Wrong freshness result at {stage} for {q}: {rows}')
                queries.append(dict(query=q, rows=rows, order=order, ms=times))
            stages.append(dict(stage=stage, files=len(files), source_bytes=sum(f['bytes'] for f in files.values()),
                               first_D_parsed=reparsed, metadata_preserved=stats, queries=queries))
        return dict(build=build, stages=stages, final_check=arms['B'].check('check', files))


def run(setup, tmp):
    spec, files = setup.spec, setup.files
    sessions, freshness, answers = [], [], {}
    for block in range(spec['blocks']):
        profiles = list(spec['profiles'])
        if block % 2:
            profiles.reverse()
        for profile in profiles:
            pattern = spec['profiles'][profile]
            rows = []
            with setup.arms(tmp / f'{block}-{profile}') as arms:
                build = arms['B'].check('build', files)
                for i in range(max(spec['prefix_lengths'])):
                    q = pattern[(i + block) % len(pattern)]
                    order = rotation(block + i)
                    ms, output = triplet(arms, files, q, order, len(files) if i == 0 else 0)
                    if q not in answers:
                        anchors = setup.anchors[q]
                        if any(output.count(r) != 1 for r in anchors) or (not anchors and output):
                            raise ValueError(f'Incorrect anchored answer for {q}: {output}')
                        answers[q] = output
                    if output != answers[q]:
                        raise ValueError(f'Unstable {q} answer')
                    rows.append(dict(query=q, order=order, ms=ms))
                for arm in arms.values():
                    verify_member(arm, files)
                sessions.append(dict(block=block + 1, profile=profile, build=build, samples=rows,
                                     final_check=arms['B'].check('check', files),
                                     peak_worker_rss_kib={a: arms[a].hwm() for a in ('C', 'D')}))
        freshness.append(dict(block=block + 1, **mutate(setup, tmp / f'{block}-freshness', block)))
    summary = {}
    for profile in spec['profiles']:
        subset = [s for s in sessions if s['profile'] == profile]
        summary[profile] = {}
        for n in spec['prefix_lengths']:
            totals = {a: [sum(r['ms'][a] for r in s['samples'][:n]) for s in subset] for a in ARMS}
            prepared = [t + s['build']['ms'] for t, s in zip(totals['B'], subset)]
            medians = {a: round(statistics.median(t), 3) for a, t in totals.items()}
            summary[profile][n] = dict(query_only_ms=medians, B_including_build_ms=round(statistics.median(prepared), 3),
                                       D_savings_pct={a: round(100 * (1 - medians['D'] / medians[a]), 2) for a in ('B', 'C')})
    return dict(status='equivalent', sessions=sessions, freshness=freshness, steady_answers=answers,
                steady_triplets=sum(len(s['samples']) for s in sessions),
                freshness_triplets=sum(len(t['queries']) for s in freshness for t in s['stages']), summary=summary,
                limits=['Curated 19-file slice, no full-tree or known-path benchmark; shared analyzers and sampled anchors.',
                        'B uses a CLI process per answer with the production broker and SQLite; C/D use resident '
                        'standalone workers with no production broker, workspace policy, or DB. Not a storage-only delta.',
                        'Warm OS cache uncontrolled; steady prefixes from the same sessions. Quiescent edits between queries.',
                        'Memory is worker VmHWM for C/D only; no comparable B memory or peak disk allocation sample.',
                        'Restart preserves B disk, but not C/D workers. No concurrency, interruption, or branch-switch test.'])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--go', type=Path)
    parser.add_argument('--linux-tree', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    if args.out.exists():
        parser.error('--out must not exist')
    with tempfile.TemporaryDirectory(prefix='rs0073-sessions-', dir='/tmp') as directory:
        tmp = Path(directory)
        setup = Setup(args, tmp)
        result = dict(setup.evidence, **run(setup, tmp))
    with args.out.open('x') as file:
        file.write(json.dumps(result, indent=2) + '\n')
    print(f'{result["steady_triplets"]} steady and {result["freshness_triplets"]} freshness triplets equivalent')


if __name__ == '__main__':
    main()

# EOF: "session.py"
