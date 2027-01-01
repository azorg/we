#!/usr/bin/env python3
# File: "lazy.py"
"""Offline RS-0073 known-path outlines. Run with --help for replay usage."""

import argparse
from collections import Counter
from datetime import datetime, timezone
import itertools
import json
import os
from pathlib import Path
import platform
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

HERE = Path(__file__).resolve().parent
RS71 = HERE.parent / 'rs0071'
sys.dont_write_bytecode = True
sys.path.insert(0, str(RS71))
from cross import prepare_wrapper, receive  # noqa: E402
from run import REPO, sha  # noqa: E402

REVISION = '77d6284e'
ARMS = ('C', 'D', 'E')
LENGTHS = (1, 5, 10, 25, 50, 100)
BLOCKS = 6
MUTATIONS = dict(go=('tokenizeInlineMath', 'xokenizeInlineMath'), lua=('wav_file', 'xav_file'),
                 c=('THREADS_NR', 'XHREADS_NR'), rust=('RustMinimal', 'XustMinimal'))


def require(condition, message):
    if not condition:
        raise ValueError(message)


def run(argv, cwd, env):
    return subprocess.run(argv, cwd=cwd, env=env, capture_output=True, stdin=subprocess.DEVNULL,
                          timeout=120, check=True).stdout


def disk(store):
    files = list(store.iterdir()) if store.exists() else []
    require(all(p.is_file() and p.suffix == '.json' for p in files), 'unexpected cache files')
    return dict(files=len(files), apparent_bytes=sum(p.stat().st_size for p in files),
                allocated_file_bytes=sum(p.stat().st_blocks * 512 for p in files))


def signature(raw, expected_status, line_count):
    result = json.loads(raw)
    require(result['status'] == expected_status, 'unexpected outline status')
    rows = result['rows']
    for kind, name, owner, start, end in rows:
        require(all(isinstance(s, str) for s in (kind, name, owner)) and kind and name
                and type(start) is int and type(end) is int and 1 <= start <= end <= line_count,
                'invalid outline row')
    require(expected_status != 'missing' or not rows, 'missing reply has rows')
    require(type(result['hit']) is bool, 'invalid hit flag')
    return Counter(map(tuple, rows)), result['hit']


class Session:
    def __init__(self, argv, work, env):
        self.argv, self.work, self.env = argv, work, env

    def __enter__(self):
        self.start = time.perf_counter_ns()
        self.proc = subprocess.Popen(self.argv, cwd=self.work, env=self.env, stdin=subprocess.PIPE,
                                     stdout=subprocess.PIPE, stderr=subprocess.PIPE, bufsize=0)
        return self

    def ask(self, path):
        return receive(self.proc, path)

    def finish(self):
        self.proc.stdin.close()
        self.proc.stdin = None
        out, err = self.proc.communicate(timeout=30)
        self.end = time.perf_counter_ns()
        require(self.proc.returncode == 0 and not err, f'worker failed ({self.proc.returncode})')
        return json.loads(out)['peak_rss_kib']

    def __exit__(self, *_):
        if self.proc.poll() is None:
            self.proc.kill()
        self.proc.communicate(timeout=10)


def experiment(args, tmp):
    home, work, build = (tmp / name for name in ('home', 'work', 'build'))
    for p in (home, work, build):
        p.mkdir()
    env = dict(PATH=os.defpath, HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
               **{f'XDG_{key}_HOME': str(home / key.lower()) for key in ('CONFIG', 'CACHE', 'DATA', 'STATE')})

    def git(*argv):
        return run(['git', '--no-replace-objects', *argv], REPO, env)

    revision = git('rev-parse', f'{REVISION}^{{commit}}').decode().strip()
    helpers = [RS71 / name for name in ('anchors.json', 'cross.py', 'outline.go.in', 'run.py')]
    for p in helpers:
        require(p.read_bytes() == git('show', f'{revision}:{p.relative_to(REPO)}'), 'RS-0071 helper drift')
    anchors = json.loads(helpers[0].read_bytes())
    paths, manifest, source, replacement, aliases, meta, expected = [], {}, {}, {}, {}, {}, {}
    file_provenance, provider_provenance = {}, {}
    for lang, case in anchors['cases'].items():
        path = case['path']
        raw = (git('show', f'{revision}:{path}') if case['origin'].startswith('we ')
               else (args.linux_tree / path).read_bytes())
        require(sha(raw) == case['sha256'], f'fixture hash mismatch: {path}')
        provider = build / f'{lang}.lua'
        provider.write_bytes(git('show', f"{revision}:extensions/index-{case['provider']}/main.lua"))
        provider_provenance[lang] = sha(provider.read_bytes())
        paths.append(path)
        alias = str(Path(path).with_stem(Path(path).stem + '-renamed'))
        aliases[path] = alias
        manifest[path] = manifest[alias] = dict(language=lang, provider=str(provider))
        source[path] = raw
        old, new = MUTATIONS[lang]
        replacement[path] = raw.replace(old.encode(), new.encode())
        require(replacement[path] != raw and len(replacement[path]) == len(raw), 'invalid mutation')
        expected[path] = case['anchors']
        file_provenance[path] = dict(language=lang, sha256=sha(raw), bytes=len(raw),
                                     lines=len(raw.splitlines()), anchors=case['anchors'],
                                     mutation=[old, new], changed_sha256=sha(replacement[path]), rename=alias)
        dest = work / path
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(raw)
        meta[path] = dest.stat()
    manifest_path = build / 'manifest.json'
    manifest_path.write_text(json.dumps(manifest))
    for name in ('go.mod', 'go.sum'):
        (build / name).write_bytes(git('show', f'{revision}:{name}'))
    wrapper, _ = prepare_wrapper(build)
    text = wrapper.read_text()
    old = 'language, source string) (reply, error) {\n\tsrc := mustRead(source)\n'
    require(text.count(old) == 1, 'unexpected RS-0071 parseSource wrapper')
    wrapper.write_text(text.replace(old, 'language, src string) (reply, error) {\n'))
    worker = build / 'lazy.go'
    shutil.copyfile(HERE / 'lazy.go.in', worker)
    build_env = {key: os.environ[key] for key in ('PATH', 'HOME', 'GOPATH', 'GOMODCACHE', 'GOCACHE') if key in os.environ}
    build_env.update(GOENV='off', GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
                     CGO_ENABLED='0', LC_ALL='C')
    binary = build / 'lazy'
    inputs = [str(wrapper), str(worker)]
    deps = run([args.go, 'list', '-mod=readonly', '-deps', *inputs], build, build_env).lower()
    require(not any(x in deps for x in (b'sqlite', b'database/sql', b'github.com/azorg/we/')),
            'the benchmark should not link the index host or a database')
    run([args.go, 'build', '-trimpath', '-mod=readonly', '-buildvcs=false', '-o', str(binary), *inputs],
        build, build_env)
    info = run([args.go, 'version', '-m', str(binary)], build, build_env).decode().splitlines()
    require([line.split()[1] for line in info if line.strip().startswith('dep\t')] ==
            ['github.com/yuin/gopher-lua'], 'unexpected external module')
    namespace = sha(json.dumps([provider_provenance, sha(binary.read_bytes())], sort_keys=True).encode())

    def session(arm, store):
        return Session([str(binary), arm, str(store), str(manifest_path), namespace], work, env)

    def replace(path, raw):
        dest = work / path
        dest.write_bytes(raw)
        os.utime(dest, ns=(meta[path].st_atime_ns, meta[path].st_mtime_ns))
        st = dest.stat()
        require((st.st_size, st.st_mtime_ns) == (meta[path].st_size, meta[path].st_mtime_ns)
                and dest.read_bytes() == raw, 'same-size/mtime replacement failed')

    # Independent sampled anchors plus whole-result equality against uncached C.
    baseline, changed = {}, {}
    counts = Counter()
    checks = []

    def check(s, arm, path, stage, wanted, hit, original=None):
        original = original or path
        rows, actual_hit = signature(s.ask(path), 'missing' if wanted == 'missing' else 'complete',
                                     file_provenance[original]['lines'])
        require(actual_hit == hit, f'{arm}/{stage}/{path}: unexpected hit')
        if wanted != 'missing':
            ref = baseline if wanted == 'baseline' else changed
            if arm == 'C':
                require(ref.setdefault(original, rows) == rows, f'{stage}/{path}: fresh replay drift')
            else:
                require(ref[original] == rows, f'{arm}/{stage}/{path}: entire outline differs')
        checks.append(dict(arm=arm, stage=stage, path=path, rows=sum(rows.values()), hit=hit))
        counts[arm] += 1

    for arm in ARMS:
        store = tmp / f'correct-{arm}'
        with session(arm, store) as s:
            for path in paths:
                check(s, arm, aliases[path], 'before-add', 'missing', False, path)
                check(s, arm, path, 'first', 'baseline', False)
                check(s, arm, path, 'repeat', 'baseline', arm != 'C')
                for anchor in expected[path]:
                    require(baseline[path][tuple(anchor)] == 1, f'{path}: anchor mismatch: {anchor}')
                replace(path, replacement[path])
                check(s, arm, path, 'same-size-mtime', 'changed', False)
                check(s, arm, path, 'repeat-changed', 'changed', arm != 'C')
                old, new = file_provenance[path]['mutation']
                delta = [(k, n, o, a, b) for k, n, o, a, b in expected[path] if old in (n, o)]
                updated = [(k, new if n == old else n, new if o == old else o, a, b)
                           for k, n, o, a, b in delta]
                require(delta and not any(row in changed[path] for row in delta)
                        and all(changed[path][row] == 1 for row in updated),
                        f'{path}: mutation did not cause the independently expected outline change')
                (work / aliases[path]).write_bytes(replacement[path])
                check(s, arm, aliases[path], 'after-add', 'changed', False, path)
                (work / aliases[path]).unlink()
                (work / path).rename(work / aliases[path])
                check(s, arm, path, 'rename-old', 'missing', False)
                check(s, arm, aliases[path], 'rename-new', 'changed', arm != 'C', path)
                (work / aliases[path]).rename(work / path)
                (work / path).unlink()
                check(s, arm, path, 'after-delete', 'missing', False)
                replace(path, replacement[path])
            s.finish()
        with session(arm, store) as s:
            for path in paths:
                check(s, arm, path, 'restart-warm', 'changed', arm == 'E')
                check(s, arm, aliases[path], 'restart-missing', 'missing', False, path)
            s.finish()
        for path in paths:
            replace(path, source[path])
        with session(arm, store) as s:
            for path in paths:
                check(s, arm, path, 'restart-stale-same-size-mtime', 'baseline', False)
            s.finish()
        require(disk(store)['files'] == (2 * len(paths) if arm == 'E' else 0), 'unexpected cache footprint')

    def measure(arm, store, queries, seeded):
        raw = []
        before = disk(store)
        with session(arm, store) as s:
            for path in queries:
                raw.append(s.ask(path))
                if len(raw) == 1:
                    first = time.perf_counter_ns()
            rss = s.finish()
        seen = set(seeded)
        hits = 0
        for path, answer in zip(queries, raw, strict=True):
            rows, hit = signature(answer, 'complete', file_provenance[path]['lines'])
            require(rows == baseline[path] and hit == (arm != 'C' and path in seen),
                    f'{arm}/{path}: timing block failed outline or hit check')
            hits += hit
            seen.add(path)
        after = disk(store)
        require(after['files'] == (len(seen) if arm == 'E' else 0), 'unexpected timed cache footprint')
        return dict(first_ms=(first - s.start) / 1e6, wall_ms=(s.end - s.start) / 1e6,
                    peak_rss_kib=rss, hits=hits, stdout_bytes=sum(map(len, raw)),
                    disk_before=before, disk_after=after)

    profiles = {'repeat': {str(length): [p] * length for length in LENGTHS for p in paths[:1]},
                'interfile': {str(length): list(itertools.islice(itertools.cycle(paths), length))
                              for length in LENGTHS}}
    samples = []
    for block, order in enumerate(itertools.permutations(ARMS), 1):
        for profile, sequences in profiles.items():
            for length, queries in sequences.items():
                for arm in order:
                    store = tmp / f'{block}-{profile}-{length}-{arm}'
                    cold = measure(arm, store, queries, [])
                    # The very same cold session seeds E. C and D restart without data.
                    warm = measure(arm, store, queries, set(queries) if arm == 'E' else [])
                    samples.append(dict(block=block, profile=profile, length=int(length), arm=arm,
                                        cold=cold, restart=warm, cold_plus_restart_ms=cold['wall_ms'] + warm['wall_ms']))
    require(not any(home.iterdir()), 'sandbox acquired unexpected home/profile state')
    summaries = []
    for profile, length, arm in itertools.product(profiles, LENGTHS, ARMS):
        group = [row for row in samples if (row['profile'], row['length'], row['arm']) == (profile, length, arm)]
        medians = {phase: {key: statistics.median(row[phase][key] for row in group)
                           for key in ('first_ms', 'wall_ms', 'peak_rss_kib')}
                   for phase in ('cold', 'restart')}
        summaries.append(dict(profile=profile, length=length, arm=arm, medians=medians,
                              median_cold_plus_restart_ms=statistics.median(row['cold_plus_restart_ms'] for row in group),
                              disk_after=group[0]['cold']['disk_after']))
    return dict(study='RS-0073 known-file outlines', status='complete', revision=revision,
                utc=datetime.now(timezone.utc).isoformat(timespec='seconds'), blocks=BLOCKS,
                platform=[platform.system(), platform.machine(), platform.release()],
                python=platform.python_version(), go=info[0].split()[-1], gopher_lua=info[2].split()[2],
                harness_sha256={p.name: sha(p.read_bytes()) for p in [*helpers, Path(__file__), worker, wrapper, binary]},
                linux_release=anchors['linux_release'], source=file_provenance, provider_sha256=provider_provenance,
                profiles=profiles, correctness=dict(check_counts=counts, anchors=sum(map(len, expected.values())),
                    baseline_rows={p: sum(c.values()) for p, c in baseline.items()}, cases=checks),
                methods=dict(C='parse current bytes every request', D='in-process map by known path and source digest',
                    E='one JSON entry per known path, namespaced by executable/provider and checked against source digest',
                    first='parent before spawn through first reply, including process and lazy setup',
                    wall='parent before spawn through worker exit and drained pipes; equality checking excluded',
                    cold='fresh process and empty logical cache; no OS cache flush',
                    restart='fresh process, reuses cold session disk only; no OS cache flush',
                    cold_plus_restart_ms='sum of both full sessions; the first session did real work (no separate prebuild)',
                    peak_rss_kib='worker Linux /proc/self/status VmHWM, no parent or OS page cache',
                    disk='regular cache files only; excludes directory metadata and temporary write peak'),
                limitations=['Four small RS-0071 fixtures; repeat is Go only, interfile cycles four exact paths.',
                             'Shared analyzers may share blind spots. No workspace discovery; rename target is a known query.',
                             'Cache entries for missing paths are retained but never served; no eviction, quota or pruning.',
                             'Trusted local cache in a private directory; no adversarial cache tests.',
                             'Atomic rename without fsync: clean process restarts only, not power loss or crash durability.',
                             'No concurrent edits, readers or writers, no full Linux or branch switches.',
                             'OS page cache not flushed; one host, no CPU or contention isolation.'],
                samples=samples, summaries=summaries)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--linux-tree', type=Path, required=True, help='Linux 7.3.11 fixture tree or matching slice')
    parser.add_argument('--go', default=shutil.which('go'), type=lambda p: str(Path(p).resolve()),
                        help='installed Go 1.27.5+ binary, not an older launcher')
    parser.add_argument('--out', type=Path, required=True, help='new JSON evidence path')
    args = parser.parse_args()
    if not args.go or args.out.exists():
        parser.error('an installed Go toolchain and a new output path are required')
    with tempfile.TemporaryDirectory(prefix='rs0073-lazy-', dir='/tmp') as temp:
        result = experiment(args, Path(temp))
    with args.out.open('x') as f:
        json.dump(result, f, indent=2, sort_keys=True)
        f.write('\n')


if __name__ == '__main__':
    main()

# EOF: "lazy.py"
