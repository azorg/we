#!/usr/bin/env python3
# File: "resident.py"
"""Offline resident B/D replay of the frozen RS-0073 sessions."""

import argparse
from contextlib import contextmanager
import json
import os
from pathlib import Path
import re
import selectors
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

sys.dont_write_bytecode = True
from session import Arm, HERE, Setup, cross, sha, size, verify_member

ARMS = ('B', 'D')
STAGES = ('baseline', 'same_size_mtime', 'add', 'rename', 'delete', 'restart')
TIMEOUT = 30
MiB = 1024 * 1024
MCP_PROTOCOL = '2024-11-05'


def require(ok, msg):
    if not ok:
        raise ValueError(msg)


def now():
    return time.perf_counter_ns() / 1e6


class Channel:
    def __init__(self, arm, mode):
        self.arm, self.mode, self.seq = arm, mode, 0
        self.err = tempfile.TemporaryFile(dir=arm.ws.parent)
        argv = (arm.idx('mcp') if mode == 'B' else
                [str(arm.setup.worker), 'memo' if mode == 'D' else 'scan', str(arm.setup.providers)])
        self.start = now()
        try:
            self.proc = subprocess.Popen(argv, cwd=arm.ws, env=arm.env, stdin=subprocess.PIPE,
                                         stdout=subprocess.PIPE, stderr=self.err, bufsize=0)
        except BaseException:
            self.err.close()
            raise
        self.spawn_ms = now() - self.start

    def write(self, data):
        require(self.proc.stdin.write(data) == len(data), 'short request write')

    def exchange(self, data):
        start = now()
        self.write(data)
        raw = bytearray()
        with selectors.DefaultSelector() as poll:
            poll.register(self.proc.stdout, selectors.EVENT_READ)
            while b'\n' not in raw:
                remaining = TIMEOUT - (now() - start) / 1000
                require(remaining > 0 and poll.select(remaining), 'response timeout')
                chunk = os.read(self.proc.stdout.fileno(), 65536)
                require(bool(chunk), 'unexpected EOF')
                raw.extend(chunk)
                require(len(raw) <= MiB, 'response exceeds 1 MiB')
        end = now()
        require(raw.endswith(b'\n') and raw.count(b'\n') == 1, 'unexpected stdio framing')
        return end, bytes(raw)

    def rpc(self, method, params=None):
        self.seq += 1
        return self.exchange(json.dumps(dict(jsonrpc='2.0', id=self.seq, method=method,
                                             params=params or {})).encode('ascii') + b'\n')

    def prepare(self):
        if self.mode == 'B':
            _, raw = self.rpc('initialize', dict(protocolVersion=MCP_PROTOCOL,
                                                 capabilities={}, clientInfo=dict(name='rs0073', version='1')))
            result = rpc_result(raw, self.seq)
            require(result['protocolVersion'] == MCP_PROTOCOL and result['serverInfo']['name'] == 'we-idx',
                    'wrong MCP server or protocol')
            self.write(b'{"jsonrpc":"2.0","method":"notifications/initialized"}\n')
        return now() - self.start

    def ask(self, query):
        start = now()
        if self.mode == 'B':
            end, raw = self.rpc('tools/call', dict(name='symbol', arguments=dict(name=query, limit=cross.LIMIT)))
        else:
            end, raw = self.exchange(query.encode('ascii') + b'\n')
        return dict(ms=end - start, since_start_ms=end - self.start,
                    bytes=len(raw), reply=raw.decode(), id=self.seq if self.mode == 'B' else None)

    def finish(self):
        with (Path('/proc') / str(self.proc.pid) / 'status').open() as status:
            hwm = next(int(s.split()[1]) for s in status if s.startswith('VmHWM:'))
        start = now()
        self.proc.stdin.close()
        rc = self.proc.wait(timeout=TIMEOUT)
        end = now()
        require(rc == 0, f'process exited {rc}')
        require(not self.proc.stdout.read(1), 'unsolicited stdout at shutdown')
        require(not self.err.tell(), 'nonempty stderr')
        return dict(shutdown_ms=end - start, wall_ms=end - self.start, peak_rss_kib=hwm)

    def close(self):
        if self.proc.poll() is None:
            self.proc.kill()
            self.proc.wait(timeout=TIMEOUT)
        self.proc.stdin.close()
        self.proc.stdout.close()
        self.err.close()


def rpc_result(raw, ident):
    envelope = json.loads(raw)
    require(envelope['jsonrpc'] == '2.0' and envelope['id'] == ident and 'error' not in envelope,
            f'invalid RPC result: {envelope}')
    return envelope['result']


def source_rows(sample, files, expected_parsed):
    body = json.loads(sample['reply'])
    require(body['counts'] == dict(files=len(files), bytes=sum(f['bytes'] for f in files.values()),
                                   parsed=expected_parsed), f'wrong worker counts: {body["counts"]}')
    records = sorted(cross.normalized(body['records'] or []).elements())
    require(len(records) < cross.LIMIT and all(
        path in files and lang == files[path]['language'] and kind and name and
        type(lo) is int and type(hi) is int and 1 <= lo <= hi <= files[path]['lines']
        for path, lang, kind, name, owner, lo, hi in records), 'invalid or capped worker rows')
    return records


def resident_rows(sample, files):
    result = rpc_result(sample['reply'], sample['id'])
    require(result['isError'] is False and len(result['content']) == 1 and
            result['content'][0]['type'] == 'text', f'not a successful MCP symbol reply: {result}')
    text = result['content'][0]['text']
    if text == 'no matches':
        return []
    rows = []
    for line in text.split('\n'):
        m = re.fullmatch(r'([^:]+):([1-9]\d*)-([1-9]\d*)(?: owner=(".*"))?', line)
        require(m is not None, f'unrecognized/partial/capped MCP line: {line!r}')
        path, lo, hi, owner = m.groups()
        require(path in files and int(lo) <= int(hi) <= files[path]['lines'], f'invalid MCP range: {line}')
        rows.append((path, int(lo), int(hi), json.loads(owner) if owner else ''))
    require(len(rows) < cross.LIMIT and len(text.encode()) <= 64 * 1024, 'possibly capped MCP result')
    return sorted(rows)


@contextmanager
def sandbox(root, setup):
    # Recreate *the same absolute paths and env values* for each arm, including
    # the provider profile. No persistent B state leaks into D or the oracle.
    start = now()
    arm = Arm(root, 'B', setup)
    epoch = 1700000000000000000
    for rel in setup.source:
        os.utime(arm.ws / rel, ns=(epoch, epoch))
    provision = now() - start
    try:
        require(not arm.store.exists(), 'store existed before process startup')
        yield arm, provision
    finally:
        shutil.rmtree(root)


def fixture(setup, stage):
    files = dict(setup.files)
    m = setup.spec['mutation']
    src, old, new = (m[k] for k in ('source', 'old', 'new'))
    original = setup.source[src]
    changed = original.replace(old.encode() + b'(', new.encode() + b'(').replace(
        b'libperf_init(' + old.encode() + b')', b'libperf_init(' + new.encode() + b')')
    require(changed != original and len(changed) == len(original), 'frozen same-size edit failed')
    updated = dict(files[src], sha256=sha(changed))
    if stage in STAGES[1:4]:
        files[src] = updated
    if stage == 'add':
        files[m['added']] = updated
    if stage in STAGES[3:]:
        files[m['renamed']] = updated
    if stage in STAGES[4:]:
        del files[src]
    return files, changed


def edit_stage(arm, setup, stage):
    files, changed = fixture(setup, stage)
    m = setup.spec['mutation']
    src, added, renamed = (arm.ws / m[k] for k in ('source', 'added', 'renamed'))
    proof = None
    if stage == 'same_size_mtime':
        def stat():
            s = src.stat()
            return dict(bytes=s.st_size, mtime_ns=s.st_mtime_ns, sha256=sha(src.read_bytes()))
        before = stat()
        src.write_bytes(changed)
        os.utime(src, ns=(before['mtime_ns'], before['mtime_ns']))
        proof = dict(before=before, after=stat())
    elif stage == 'add':
        added.parent.mkdir()
        added.write_bytes(changed)
    elif stage == 'rename':
        renamed.parent.mkdir()
        added.rename(renamed)
    elif stage == 'delete':
        src.unlink()
    if stage in STAGES:
        verify_member(arm, files)
    return proof


def measured(root, setup, mode, schedule):
    samples, segments = [], []
    with sandbox(root, setup) as (arm, provision):
        channel = None
        try:
            for stage, queries in schedule:
                if stage == 'restart' and channel:
                    segments[-1].update(channel.finish())
                    channel.close()
                    channel = None
                proof = edit_stage(arm, setup, stage)
                if channel is None:
                    channel = Channel(arm, mode)
                    segments.append(dict(start_stage=stage, spawn_ms=channel.spawn_ms,
                                         prepared_ms=channel.prepare()))
                samples.append(dict(stage=stage, proof=proof, queries=[dict(query=q, **channel.ask(q)) for q in queries]))
            segments[-1].update(channel.finish())
        except Exception as exc:
            if channel:
                channel.err.seek(0)
                stderr = channel.err.read(4096).decode(errors='replace')
                if stderr:
                    raise RuntimeError(f'{exc}; stderr: {stderr.strip()}') from exc
            raise
        finally:
            if channel:
                channel.close()
        files, _ = fixture(setup, schedule[-1][0])
        verify_member(arm, files)
        store_bytes = size(arm.store)
        if mode == 'B':
            # Query populated real SQLite stores; read-only freshness audit is untimed.
            require(store_bytes > 0, 'no resident index materialized')
            check = arm.check('check', files)
        else:
            require(not arm.store.exists(), 'worker wrote an index store')
            check = None
        return dict(provision_ms=provision, segments=segments, store_bytes=store_bytes,
                    final_check=check, stages=samples)


def expected_mutation(m, stage, query):
    paths = {m['old']: [m['source'], m['peer']] if stage == 'baseline' else [m['peer']],
             m['new']: dict(baseline=[], same_size_mtime=[m['source']], add=[m['source'], m['added']],
                            rename=[m['source'], m['renamed']], delete=[m['renamed']],
                            restart=[m['renamed']])[stage]}
    lang, kind, owner, lo, hi = m['row']
    return sorted((p, lang, kind, query, owner, lo, hi) for p in paths[query])


def verify_case(setup, profile, outputs, reference, schedule):
    """Untimed oracle: scan without memo, cross-checked by prior rows and source anchors."""
    checked = 0
    for i, (stage, queries) in enumerate(schedule):
        files, _ = fixture(setup, stage)
        replies = {a: outputs[a]['stages'][i]['queries'] for a in (*ARMS, 'C')}
        if stage == 'same_size_mtime':
            src = setup.spec['mutation']['source']
            for out in outputs.values():
                p = out['stages'][i]['proof']
                require(p['before']['bytes'] == p['after']['bytes'] == files[src]['bytes'] and
                        p['before']['mtime_ns'] == p['after']['mtime_ns'] and
                        p['before']['sha256'] == setup.files[src]['sha256'] != p['after']['sha256'] == files[src]['sha256'],
                        'same size/mtime edit not witnessed')
        for j, q in enumerate(queries):
            b, d, c = (replies[a][j] for a in ('B', 'D', 'C'))
            require(b['query'] == d['query'] == c['query'] == q, 'query transcript mismatch')
            expected = source_rows(c, files, len(files))
            if profile == 'freshness':
                require(expected == expected_mutation(setup.spec['mutation'], stage, q), 'mutation oracle mismatch')
            else:
                anchors = setup.anchors[q]
                require(expected == list(map(tuple, reference[q])) and all(expected.count(a) == 1 for a in anchors)
                        and (bool(anchors) or not expected), f'{q}: prior full rows or source anchors differ')
            parsed = len(files) if stage in ('steady', 'baseline', 'restart') else int(stage in STAGES[1:4])
            require(source_rows(d, files, parsed if j == 0 else 0) == expected,
                    f'{stage}/{q}: D differs from fresh C')
            projection = sorted((p, lo, hi, owner) for p, _, _, _, owner, lo, hi in expected)
            require(resident_rows(b, files) == projection, f'{stage}/{q}: B differs from projected fresh C')
            checked += 1
    return checked


def run(setup, tmp, baseline):
    prior = json.loads(baseline)
    require(prior['revision'] == setup.spec['revision'] and prior['protocol'] == setup.spec and
            prior['source'] == setup.files, 'prior session evidence does not match build inputs')
    for p, data in setup.source.items():
        setup.files[p]['lines'] = len(data.splitlines())
    spec = setup.spec
    cases, failures = [], []
    profile_order = [*spec['profiles'], 'freshness']
    for block in range(spec['blocks']):
        profiles = list(spec['profiles'])
        if block % 2:
            profiles.reverse()
        for profile in [*profiles, 'freshness']:
            if profile == 'freshness':
                m = spec['mutation']
                schedule = [(s, [m['old'], m['new']]) for s in STAGES]
            else:
                pattern = spec['profiles'][profile]
                schedule = [('steady', [pattern[(i + block) % len(pattern)] for i in range(max(spec['prefix_lengths']))])]
            order = ARMS if (block + profile_order.index(profile)) % 2 == 0 else ARMS[::-1]
            case = dict(block=block + 1, profile=profile, order=order, outputs={})
            cases.append(case)
            for mode in (*order, 'C'):
                try:
                    case['outputs'][mode] = measured(tmp / 'lane', setup, mode, schedule)
                except Exception as exc:
                    failures.append(dict(block=block + 1, profile=profile, arm=mode, error=str(exc)))
            try:
                case['checked'] = verify_case(setup, profile, case['outputs'], prior['steady_answers'], schedule)
            except Exception as exc:
                case['checked'] = 0
                failures.append(dict(block=block + 1, profile=profile, arm='verification', error=str(exc)))
            print(f'Block {block + 1} {profile}: {case["checked"]} verified pairs', flush=True)
    exclusions = [dict(block=c['block'], profile=c['profile']) for c in cases if not c['checked']]
    summary = {}
    if not failures:  # Require all three blocks and all freshness controls before any speed claim.
        for profile in spec['profiles']:
            group = [c['outputs'] for c in cases if c['profile'] == profile]
            for n in spec['prefix_lengths']:
                def metrics(out):
                    seg = out['segments'][0]
                    q = out['stages'][0]['queries'][:n]
                    # Only N=100 actually shuts down at this prefix.
                    wall = seg['wall_ms'] if n == max(spec['prefix_lengths']) else q[-1]['since_start_ms']
                    return dict(provision_ms=out['provision_ms'], prepared_ms=seg['prepared_ms'],
                                first_ms=q[0]['since_start_ms'], first_request_ms=q[0]['ms'],
                                warm_ms=sum(r['ms'] for r in q[1:]),
                                session_ms=wall, provision_plus_session_ms=out['provision_ms'] + wall,
                                peak_rss_kib=seg['peak_rss_kib'], store_bytes=out['store_bytes'])
                group_metrics = {a: [metrics(out[a]) for out in group] for a in ARMS}
                summary.setdefault(profile, {})[n] = {
                    a: {key: round(statistics.median(r[key] for r in group_metrics[a]), 3)
                        for key in group_metrics[a][0]} for a in ARMS}
    return dict(status='equivalent_on_mcp_projection' if not failures else 'excluded', cases=cases,
                failures=failures, exclusions=exclusions, summary=summary,
                baseline_sha256=sha(baseline), verifier_only_arm='C',
                limits=dict(response_bytes=MiB, mcp_text_bytes=65536, hits=cross.LIMIT, timeout_s=TIMEOUT,
                            index_quota_mb=128, worker_memory_limit=None, os_cache_flush=False))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--go', type=Path)
    parser.add_argument('--linux-tree', type=Path, required=True)
    parser.add_argument('--baseline', type=Path, required=True, help='prior session evidence JSON')
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    if args.out.exists():
        parser.error('--out must not exist')
    baseline = args.baseline.read_bytes()
    with tempfile.TemporaryDirectory(prefix='rs0073-resident-', dir='/tmp') as d:
        tmp = Path(d)
        setup = Setup(args, tmp)
        result = dict(setup.evidence)
        result.update(study='RS-0073 resident B/D', resident_sha256=sha(Path(__file__).read_bytes()))
        result.update(run(setup, tmp, baseline))
    with args.out.open('x') as file:
        json.dump(result, file, indent=2)
        file.write('\n')
    return bool(result['failures'])


if __name__ == '__main__':
    sys.exit(main())

# EOF: "resident.py"
