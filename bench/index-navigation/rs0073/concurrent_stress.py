#!/usr/bin/env python3
# File: "concurrent_stress.py"
"""Stress unmodified RS-0073 lazy E with a hand-specified synthetic outline oracle."""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from dataclasses import dataclass
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import platform
import shutil
import tempfile
from threading import Barrier
from time import monotonic_ns

from lazy import HERE, REPO, REVISION, RS71, Session, prepare_wrapper, require, run, sha, signature

LAZY_REV = '0a3875fc55b0056ac35aa5c966df16b87a10d267'
LAZY_BASELINE_SHA256 = '1c5b093ec7200f0723bd8a31250c01ecef62cd70c39cb7d1714e78fea73ecc35'
READERS, BLOCKS, CYCLES, FUNCTIONS = 4, 3, 8, 64
LIVE, SIDE, MOVED, CONTROL = 'live.go', 'side.go', 'moved.go', 'control.go'
PATHS = (LIVE, SIDE, MOVED, CONTROL)
MTIME = 1700000000000000000


@dataclass(frozen=True)
class Version:
    raw: bytes
    rows: Counter
    digest: str


def version(tag, generation):
    lines, rows = ['package fixture', ''], []
    for i in range(FUNCTIONS):
        name = f'{tag}{generation:02d}Item{i:02d}'
        start = len(lines) + 1
        lines += [f'func {name}() int {{', f'\treturn {i}', '}', '']
        rows.append(('func', name, '', start, start + 2))
    raw = ('\n'.join(lines) + '\n').encode('ascii')
    return Version(raw, Counter(rows), sha(raw))


def publish(work, path, v):
    staged = work / 'draft.tmp'
    staged.write_bytes(v.raw)
    os.utime(staged, ns=(MTIME, MTIME))
    staged.replace(work / path)


def agrees(raw, expected):
    rows, hit = signature(raw, 'complete' if expected else 'missing',
                          len(expected.raw.splitlines()) if expected else 0)
    require(rows == (expected.rows if expected else {}) and (expected or not hit),
            'reply differs from the synthetic oracle')
    return hit


def race_reply(raw, preceding, following, before, during):
    # A request interval intersects the source-operation interval. The worker's
    # exact read point is not observable; either whole version is admissible.
    body = json.loads(raw)
    variants = [v for v in (preceding, following)
                if body['status'] == ('complete' if v else 'missing')
                and Counter(map(tuple, body['rows'])) == (v.rows if v else {})]
    require(len(variants) == 1, 'racing reply is neither whole source state')
    actual = variants[0]
    require(during or actual is (preceding if before else following), 'stale or early reply outside edit window')
    return ('old' if actual is preceding else 'new'), agrees(raw, actual)


def audit(store, keys, permitted, current):
    entries = {p.name: p for p in store.iterdir()}
    require(set(entries) == {keys[path] for path in permitted}, 'unexpected cache files or pending writes')
    stale = 0
    for path, versions in permitted.items():
        entry = json.loads(entries[keys[path]].read_bytes())
        digest = entry['digest']
        require(type(digest) is list and len(digest) == 32
                and all(type(n) is int and 0 <= n <= 255 for n in digest), 'invalid stored digest')
        item = versions.get(bytes(digest).hex())
        require(item is not None, 'stored digest is not a published version for this path')
        agrees(json.dumps(dict(entry['outline'], hit=True)), item)
        stale += path in current and item is not current[path]
    return stale


def block(tmp, binary, manifest, namespace, env):
    tmp.mkdir()
    work, store = tmp / 'work', tmp / 'store'
    work.mkdir()
    keys = {p: sha(f'{namespace}\0go\0{p}'.encode()) + '.json' for p in PATHS}
    counts = Counter()
    scenarios = {}
    current = {LIVE: version('Live', 0), CONTROL: version('Control', 0)}
    permitted = {p: {v.digest: v} for p, v in current.items()}
    for p, v in current.items():
        publish(work, p, v)
    original = (work / LIVE).stat()
    require(original.st_mtime_ns == MTIME, 'filesystem rounded the frozen mtime')

    def worker():
        return Session([str(binary), 'E', str(store), str(manifest), namespace], work, env)

    def start(stack):
        counts['worker_launches'] += 1
        return stack.enter_context(worker())

    def finish(s):
        s.finish()
        counts['clean_exits'] += 1

    def stable(s, stage, must_hit):
        for path in PATHS:
            v = current.get(path)
            hit = agrees(s.ask(path), v)
            require(not must_hit or hit == (v is not None), 'persistence check did not hit a present slot')
            counts[f'{stage}_replies'] += 1
            counts[f'{stage}_hits'] += hit
            counts[f'{stage}_missing'] += v is None
            counts[f'{stage}_present_misses'] += v is not None and not hit

    def restart(stale_live=False):
        with ExitStack() as stack:
            s = start(stack)
            if stale_live:
                require(not agrees(s.ask(LIVE), current[LIVE]), 'first reply after offline edit was a hit')
                counts['restart_stale_live_misses'] += 1
            stable(s, 'restart', True)
            finish(s)
        counts['restart_processes'] += 1
        require(audit(store, keys, permitted, current) == 0, 'restart left an outdated live slot')
        counts['restart_audits'] += 1

    def verify_live(v):
        st = (work / LIVE).stat()
        require((st.st_size, st.st_mtime_ns) == (original.st_size, original.st_mtime_ns)
                and (work / LIVE).read_bytes() == v.raw, 'same-size/mtime source change failed')
        counts['same_size_mtime_replacements'] += 1

    def batch(pool, clients, paths, update):
        gate = Barrier(len(clients) + 1, timeout=30)

        def ask(s, path):
            gate.wait()
            start_ns = monotonic_ns()
            raw = s.ask(path)
            return path, raw, start_ns, monotonic_ns()

        futures = [pool.submit(ask, s, p) for s, p in zip(clients, paths, strict=True)]
        gate.wait()
        edit_start = monotonic_ns()
        update()
        return futures, edit_start, monotonic_ns()

    with ThreadPoolExecutor(max_workers=READERS) as pool:
        with ExitStack() as stack:
            clients = [start(stack) for _ in range(READERS)]
            futures, _, _ = batch(pool, clients, [LIVE] * READERS, lambda: None)
            misses = sum(not agrees(f.result()[1], current[LIVE]) for f in futures)
            require(misses >= 1, 'empty cache gave only hits')
            counts.update(cold_same_key_replies=READERS, cold_same_key_misses=misses)
            stable(clients[0], 'settle', False)
            for s in clients:
                finish(s)
        restart()

        def transition(label, paths, changes, edit):
            stats = scenarios.setdefault(label, Counter())
            prev = {p: current.get(p) for p in changes}
            for p, v in changes.items():
                if v is None:
                    del current[p]
                else:
                    current[p] = v
                    permitted.setdefault(p, {})[v.digest] = v
            with ExitStack() as stack:
                updater = start(stack)
                clients = [start(stack) for _ in range(READERS)]
                futures, begin, end = batch(pool, clients, paths, edit)
                # The updater uses the same unmodified E protocol; it can race
                # a reader saving an outline from an earlier source read.
                for p, v in changes.items():
                    stats['updater_hits'] += agrees(updater.ask(p), v)
                    stats['updater_replies'] += 1
                for f in futures:
                    p, raw, sent, returned = f.result()
                    before, after = returned <= begin, sent >= end
                    window = 'before' if before else 'after' if after else 'overlap'
                    observed, hit = race_reply(raw, prev[p], current.get(p), before, window == 'overlap')
                    stats[f'{window}_{observed}'] += 1
                    stats['reader_hits'] += hit
                    stats['reader_present_misses'] += not hit and json.loads(raw)['status'] == 'complete'
                    stats['reader_replies'] += 1
                stats['outdated_live_slots_before_settle'] += audit(store, keys, permitted, current)
                stable(updater, 'settle', False)
                require(audit(store, keys, permitted, current) == 0, 'stable check left an outdated live slot')
                for s in [*clients, updater]:
                    finish(s)
            restart()
            stats['transitions'] += 1

        for n in range(1, CYCLES + 1):
            live, side = version('Live', n), version('Side', n)
            transition('replace', [LIVE] * READERS, {LIVE: live}, lambda: publish(work, LIVE, live))
            verify_live(live)
            transition('add', [SIDE] * READERS, {SIDE: side}, lambda: publish(work, SIDE, side))
            transition('rename', [SIDE, MOVED] * (READERS // 2), {SIDE: None, MOVED: side},
                       lambda: (work / SIDE).rename(work / MOVED))
            transition('delete', [MOVED] * READERS, {MOVED: None}, lambda: (work / MOVED).unlink())

    # Edit while no worker is running; deliberately carry a stale cache across restart.
    offline = version('Live', CYCLES + 1)
    publish(work, LIVE, offline)
    verify_live(offline)
    current[LIVE] = offline
    permitted[LIVE][offline.digest] = offline
    require(audit(store, keys, permitted, current) == 1, 'offline edit did not leave exactly one stale live slot')
    restart(stale_live=True)

    overlap = sum(s['overlap_old'] + s['overlap_new'] for s in scenarios.values())
    require(overlap > 0, 'no observed request intervals overlapped source edits in this block')
    require(set(p.name for p in work.iterdir()) == set(current), 'unexpected final fixture paths')
    require(counts['clean_exits'] == counts['worker_launches'], 'worker did not shut down cleanly')
    return dict(counts=counts, scenarios=scenarios, overlapping_reader_intervals=overlap,
                final_cache_slots=len(permitted), final_missing_paths_with_retained_slots=len(permitted) - len(current))


def experiment(args, tmp, frozen):
    home, build, modules = (tmp / name for name in ('home', 'build', 'modules'))
    for p in (home, build, modules):
        p.mkdir()
    env = dict(PATH=os.defpath, HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
               **{f'XDG_{key}_HOME': str(home / key.lower()) for key in ('CONFIG', 'CACHE', 'DATA', 'STATE')})
    git_env = dict(env, GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull, GIT_NO_LAZY_FETCH='1')

    def git(*argv):
        return run(['git', '--no-replace-objects', *argv], REPO, git_env)

    revision = git('rev-parse', f'{REVISION}^{{commit}}').decode().strip()
    helpers = [RS71 / name for name in ('cross.py', 'cross.go.in', 'outline.go.in', 'run.py')]
    worker_src = HERE / 'lazy.go.in'
    for p, rev in [(p, revision) for p in helpers] + [(worker_src, LAZY_REV), (HERE / 'lazy.py', LAZY_REV)]:
        require(p.read_bytes() == git('show', f'{rev}:{p.relative_to(REPO)}'), 'reused harness has drifted')
    for name in ('go.mod', 'go.sum'):
        (build / name).write_bytes(git('show', f'{revision}:{name}'))
    module = 'github.com/yuin/gopher-lua'
    lua = next(row.split()[1] for row in (build / 'go.mod').read_text().splitlines()
               if row.split()[:1] == [module])
    download = Path('cache/download') / module / '@v'
    (modules / download).mkdir(parents=True)
    for ext in ('info', 'mod', 'zip', 'ziphash'):
        rel = download / f'{lua}.{ext}'
        shutil.copyfile(args.gomodcache / rel, modules / rel)
    build_env = dict(env, GOENV='off', GOWORK='off', GOTOOLCHAIN='local', CGO_ENABLED='0',
                     GOPROXY='off', GOSUMDB='off', GOVCS='*:off', GOTELEMETRY='off',
                     GOPATH=str(tmp / 'gopath'), GOCACHE=str(tmp / 'gocache'), GOMODCACHE=str(modules))
    wrapper, _ = prepare_wrapper(build)
    old = 'language, source string) (reply, error) {\n\tsrc := mustRead(source)\n'
    text = wrapper.read_text()
    require(text.count(old) == 1, 'unexpected RS-0071 parseSource wrapper')
    wrapper.write_text(text.replace(old, 'language, src string) (reply, error) {\n'))
    worker = build / 'lazy.go'
    shutil.copyfile(worker_src, worker)
    require(all(sha(p.read_bytes()) == frozen[p.name] for p in (worker, wrapper)), 'lazy E build inputs differ')
    binary = build / 'lazy'
    inputs = [str(wrapper), str(worker)]
    deps = run([args.go, 'list', '-mod=readonly', '-deps', *inputs], build, build_env).lower()
    require(not any(x in deps for x in (b'sqlite', b'database/sql', b'github.com/azorg/we/')),
            'worker unexpectedly links a host or database')
    run([args.go, 'build', '-trimpath', '-mod=readonly', '-buildvcs=false', '-o', str(binary), *inputs],
        build, build_env)
    info = run([args.go, 'version', '-m', str(binary)], build, build_env).decode().splitlines()
    require([line.split()[1:3] for line in info if line.strip().startswith('dep\t')] == [[module, lua]],
            'unexpected external module')
    provider = build / 'go.lua'
    provider.write_bytes(git('show', f'{revision}:extensions/index-go/main.lua'))
    hashes = {p.name: sha(p.read_bytes()) for p in (Path(__file__), worker, wrapper, binary, provider)}
    namespace = sha(json.dumps([{'go': hashes['go.lua']}, hashes['lazy']], sort_keys=True).encode())
    manifest = build / 'manifest.json'
    manifest.write_text(json.dumps({p: dict(language='go', provider=str(provider)) for p in PATHS}))
    results = [block(tmp / f'block-{n}', binary, manifest, namespace, env) for n in range(1, BLOCKS + 1)]
    total = sum((r['counts'] for r in results), Counter())
    totals = {label: sum((Counter(r['scenarios'][label]) for r in results), Counter())
              for label in results[0]['scenarios']}
    return dict(study='RS-0073 / RS-0075 lazy E concurrency and clean restart', status='complete',
                utc=datetime.now(timezone.utc).isoformat(timespec='seconds'), revision=revision,
                lazy_revision=LAZY_REV, baseline_sha256=LAZY_BASELINE_SHA256, sha256=hashes,
                os=platform.system(), architecture=platform.machine(),
                python=platform.python_version(), go=info[0].split()[-1], gopher_lua=lua,
                protocol=dict(blocks=BLOCKS, cycles_per_block=CYCLES, readers=READERS, updaters=1,
                              paths=list(PATHS), functions_per_present_file=FUNCTIONS,
                              oracle='exact generated function names and inclusive ranges, empty owner',
                              source_edits='atomic replacement/add, rename, unlink; replacement preserves size and mtime'),
                counts=total, scenarios=totals, blocks=results,
                limits=['B was not run; no index host, SQLite, network or LLM used.',
                        'Only a private local cache, exact manifest paths and synthetic Go; no workspace snapshot.',
                        'Overlap is measured on client request intervals, not instrumented server read/write events.',
                        'Clean EOF and exit only; no fsync, crash, power-loss, I/O fault or corruption guarantee.'])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--go', required=True, type=lambda p: str(Path(p).resolve()), help='installed Go executable')
    parser.add_argument('--gomodcache', required=True, type=Path, help='existing local GopherLua download cache')
    parser.add_argument('--baseline', required=True, type=Path, help='historical lazy E evidence JSON')
    parser.add_argument('--out', required=True, type=Path, help='new JSON artifact, must not exist')
    args = parser.parse_args()
    require(not args.out.exists(), '--out already exists')
    baseline = args.baseline.read_bytes()
    require(sha(baseline) == LAZY_BASELINE_SHA256, 'baseline differs from the historical lazy E evidence')
    frozen = json.loads(baseline)['harness_sha256']
    with tempfile.TemporaryDirectory(prefix='rs0073-concurrent-', dir='/tmp') as p:
        result = experiment(args, Path(p), frozen)
    with args.out.open('x', encoding='utf-8') as out:
        json.dump(result, out, indent=2, sort_keys=True)
        out.write('\n')


if __name__ == '__main__':
    main()

# EOF: "concurrent_stress.py"
