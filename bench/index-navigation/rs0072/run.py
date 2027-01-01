#!/usr/bin/env python3
# File: "run.py"
"""Freeze/replay the RS-0072 context-only local pilot; run from the repository root."""

import argparse
from collections import Counter
from contextlib import contextmanager
from datetime import datetime, timezone
import hashlib
import http.client
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
from statistics import median
import subprocess
import tempfile
import time
from urllib.parse import urlsplit


HERE = Path(__file__).resolve().parent
REV = '422cb59cc7720e524adf42bb2bb4c325ed135df2'
REF = 'bigpc-q4/qwen4-35b-a3b'
PROVIDER, MODEL = REF.split('/')
TIMEOUT = 120
MAX_BODY = 65536
ROW = re.compile(r'([A-Za-z_][A-Za-z_0-9]*): ([1-9][0-9]{0,4})-([1-9][0-9]{0,4})')
PARAMS = dict(model=MODEL, temperature=0, max_tokens=512, stream=False,
              chat_template_kwargs={'enable_thinking': False})
RULE = ('Exact ASCII lines Name: START-END, optional single trailing LF, no whitespace '
        'outside the grammar. Format requires stop, at least one row, all lines matching '
        'the grammar and no reversed ranges. Order ignored. Per expected name, count presence '
        'when parsed at least once and exact range only when parsed exactly once with both '
        'coordinates correct. Full requires format, all exact ranges, no extras or duplicates. '
        'Missing/error attempts score zero. No repairs, reruns or substitutions.')


def sha(data):
    return hashlib.sha256(data).hexdigest()


def utc():
    return datetime.now(timezone.utc).isoformat()


def run(args, env=None, timeout=30):
    start = time.monotonic()
    proc = subprocess.run(args, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                          timeout=timeout, check=False)
    return proc.returncode, proc.stdout, round((time.monotonic() - start) * 1000, 3)


def output(args, env=None):
    rc, data, ms = run(args, env)
    if rc:
        label = args[2] if len(args) > 2 and args[1] == 'idx' else Path(args[0]).name
        raise Blocker(f'local_{label}_exit_{rc}')
    return data, ms


def blob(path):
    return output(['git', 'show', f'{REV}:{path}'])[0]


def prompt(path, lookup, source):
    return (f'File: {path}\nList every named top-level function definition in the file. '
            'Include file-local definitions; exclude prototypes, comments, strings and nested functions. '
            'Use exact inclusive lines from the declaration to the end of the body. '
            'The lookup may contain non-targets or imprecise boundaries; verify against source. '
            'Return only one plain line per definition: Name: START-END. No prose or Markdown.\n\n'
            f'Lookup output:\n{lookup}\nNumbered source (complete file):\n{source}')


def prepare(we):
    build_info = output(['go', 'version', '-m', str(we)])[0].decode()
    if f'vcs.revision={REV}\n' not in build_info:
        raise Blocker('index_binary_revision_mismatch')
    cases_bytes = (HERE / 'cases.json').read_bytes()
    cases = json.loads(cases_bytes)
    prompts, data, provider_hashes = {}, {}, {}
    with tempfile.TemporaryDirectory(prefix='rs0072-') as work:
        base = Path(work)
        ws, agent, home, store = (base / p for p in ('workspace', 'agent', 'home', 'store'))
        for p in (ws, agent, home, store):
            p.mkdir(mode=0o700)
        env = dict(PATH=os.environ['PATH'], HOME=str(home), LC_ALL='C', TZ='UTC',
                   XDG_CONFIG_HOME=str(home/'config'), XDG_CACHE_HOME=str(home/'cache'),
                   XDG_DATA_HOME=str(home/'data'), XDG_STATE_HOME=str(home/'state'),
                   WE_AGENT_DIR=str(agent), WE_MANAGED_POLICY=str(agent/'managed.yaml'),
                   WEIDX_STORE_DIR=str(store), WE_OFFLINE='1')
        for case in cases:
            ext = 'index-' + case['provider']
            dest = agent / 'ext' / ext
            dest.mkdir(parents=True)
            provider_hashes[ext] = {}
            for name in ('manifest.yaml', 'main.lua', 'store.lua'):
                raw = blob(f'extensions/{ext}/{name}')
                (dest / name).write_bytes(raw)
                provider_hashes[ext][name] = sha(raw)
            path = ws / case['path']
            path.parent.mkdir(parents=True, exist_ok=True)
            raw = ('\n'.join(case['source']) + '\n').encode() if 'source' in case else blob(case['path'])
            path.write_bytes(raw)
        _, build_ms = output([str(we), 'idx', 'build', '--root', str(ws), '--json'], env)
        for case in cases:
            cid, path = case['id'], case['path']
            raw = (ws / path).read_bytes()
            numbered = '\n'.join(f'{i}: {line}' for i, line in enumerate(raw.decode().splitlines(), 1))
            a, ams = output(['grep', '-nE', '--', case['grep'], str(ws / path)], env)
            c, cms = output([str(we), 'idx', 'file', path, '--root', str(ws),
                             '--provider', case['provider'], '--json'], env)
            records = json.loads(c).get('records')
            if not records or len(records) > 30:
                raise Blocker(f'index_records_missing_or_over_cap_{cid}')
            # Pass through the real per-record data, but no CLI wrapper or local paths.
            for r in records:
                if r.get('path') != path:
                    raise Blocker(f'index_record_path_mismatch_{cid}')
            lookup = {'A': a.decode().rstrip('\n'), 'C': json.dumps(records, separators=(',', ':'))}
            prompts[cid] = {arm: prompt(path, lookup[arm], numbered) for arm in 'AC'}
            if any(len(p.encode()) > 8000 for p in prompts[cid].values()):
                raise Blocker(f'prompt_over_cap_{cid}')
            data[cid] = dict(path=path, source_sha256=sha(raw), expected=case['expected'],
                             grep=case['grep'], source_lines=len(numbered.splitlines()),
                             shared_read_sha256=sha(numbered.encode()), lookup=lookup,
                             lookup_ms={'A': ams, 'C': cms},
                             prompt_sha256={arm: sha(p.encode()) for arm, p in prompts[cid].items()})
    ids = [c['id'] for c in cases]
    pairs = [(case, order) for group, seq in enumerate((ids, ids[::-1]))
             for case in seq for order in ['AC' if (ids.index(case) + group) % 2 == 0 else 'CA']]
    return dict(source_revision=REV, binary_sha256=sha(we.read_bytes()),
                script_sha256=sha(Path(__file__).read_bytes()), cases_sha256=sha(cases_bytes),
                provider_sha256=provider_hashes, index_build_ms=build_ms, model_ref=REF,
                isolating_setup='Offline index in temporary four-file workspace; provider data only. '
                'Stateless one-message API, no tools, retrieval, history or session. Same complete numbered '
                'source in both prompts. A: GNU grep exact-path candidates. C: we idx file JSON records.',
                oracle='Independent manual source inventory: Go tracked source; Lua/C/Rust public '
                'authored fixtures, answer spans fixed directly from definition and close lines.',
                scorer=RULE, params=PARAMS, attempt_deadline_s=TIMEOUT, pair_schedule=pairs,
                signal_rule='C-A full rate >= 10 percentage points; or C full rate and exact range count '
                'not worse and >= 20% median paired reduction in prompt+completion tokens or '
                'API+lookup wall time among pairs with both full (at least 4 eligible pairs).',
                cases=data), prompts


class Blocker(Exception):
    """Only use safe fixed labels for blocker exceptions."""


@contextmanager
def deadline(seconds):
    def expired(*_):
        raise TimeoutError
    previous = signal.signal(signal.SIGALRM, expired)
    signal.setitimer(signal.ITIMER_REAL, seconds)
    try:
        yield
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)
        signal.signal(signal.SIGALRM, previous)


def configured_endpoint(we):
    # Inspect only the non-auth model inventory. Do not load credential stores,
    # forward auth, resolve DNS, follow redirects or use inherited proxies.
    env = dict(PATH=os.environ['PATH'], HOME=str(Path.home()), LC_ALL='C', WE_OFFLINE='1')
    raw, _ = output([str(we), 'models', 'list', '--provider', PROVIDER, '--json'], env)
    matches = [r for r in json.loads(raw) if r.get('ref') == REF]
    if len(matches) != 1 or matches[0].get('api') != 'openai-completions':
        raise Blocker('configured_model_or_api_mismatch')
    u = urlsplit(matches[0].get('base-url', ''))
    try:
        host = ipaddress.IPv6Address(u.hostname or '')
        if (u.scheme != 'http' or u.username is not None or u.password is not None
                or u.query or u.fragment or u.path.rstrip('/') != '/v1'
                or host.packed[0] & 0xFE != 0xFC or '%' in str(host) or not u.port):
            raise ValueError
    except ValueError:
        raise Blocker('configured_endpoint_not_unauthenticated_overlay_shape') from None
    return str(host), u.port, u.path.rstrip('/')


def request(endpoint, suffix, timeout, body=None):
    host, port, base = endpoint
    conn = http.client.HTTPConnection(host, port, timeout=timeout)
    try:
        with deadline(timeout):
            if body is None:
                conn.request('GET', base + suffix)
            else:
                conn.request('POST', base + suffix, body=json.dumps(body, ensure_ascii=True),
                             headers={'Content-Type': 'application/json'})
            response = conn.getresponse()
            if response.status != 200:
                return response.status, None
            raw = response.read(MAX_BODY + 1)
            if len(raw) > MAX_BODY:
                raise OverflowError
            return response.status, json.loads(raw)
    finally:
        conn.close()


def score(text, stopped, expected):
    rows = text.removesuffix('\n').split('\n') if text else []
    parsed = [m.groups() for row in rows if (m := ROW.fullmatch(row)) and int(m[3]) >= int(m[2])]
    names = Counter(n for n, _, _ in parsed)
    coords = {n: [int(a), int(b)] for n, a, b in parsed}
    by_name = {n: dict(name=n in names, range=names[n] == 1 and coords.get(n) == limits)
               for n, limits in expected.items()}
    fmt = bool(stopped and rows and len(rows) == len(parsed))
    extras = sum(count for n, count in names.items() if n not in expected)
    duplicates = sum(count - 1 for count in names.values())
    return dict(format=fmt, malformed_rows=len(rows) - len(parsed), extra_rows=extras,
                duplicate_rows=duplicates, by_name=by_name,
                full=fmt and not extras and not duplicates and all(v['range'] for v in by_name.values()))


def attempt(endpoint, text, expected):
    start = time.monotonic()
    state, finish, visible, usage, stop = 'ok', None, '', {}, False
    try:
        status, response = request(endpoint, '/chat/completions', TIMEOUT,
                                   dict(PARAMS, messages=[dict(role='user', content=text)]))
        if status != 200:
            state = f'http_{status}'
        elif not isinstance(response, dict) or response.get('model') != MODEL:
            state = 'response_model_mismatch'
        else:
            choice, = response['choices']
            finish = choice['finish_reason']
            if finish not in ('stop', 'length', 'content_filter', 'tool_calls'):
                finish = 'other'
            stop = finish == 'stop'
            content = choice['message'].get('content')
            if isinstance(content, str) and len(content) <= 8192:
                visible = content
            else:
                state = 'missing_or_over_cap_content'
            for key in ('prompt_tokens', 'completion_tokens', 'total_tokens'):
                value = (response.get('usage') or {}).get(key)
                if type(value) is int and 0 <= value <= 65536:
                    usage[key] = value
    except TimeoutError:
        state = 'timeout'
    except (OSError, http.client.HTTPException):
        state = 'transport_error'
    except (KeyError, TypeError, ValueError, AttributeError, OverflowError):
        state = 'malformed_response'
    return dict(status=state, finish=finish, api_ms=round((time.monotonic()-start)*1000, 3),
                usage=usage, score=score(visible if state == 'ok' else '', stop, expected))


def summary(attempts):
    arms = {}
    for arm in 'AC':
        rows = [a for a in attempts if a['arm'] == arm]
        arms[arm] = dict(attempted=len(rows), full=sum(a['score']['full'] for a in rows),
                         format=sum(a['score']['format'] for a in rows),
                         names=sum(v['name'] for a in rows for v in a['score']['by_name'].values()),
                         ranges=sum(v['range'] for a in rows for v in a['score']['by_name'].values()),
                         statuses=dict(Counter(a['status'] for a in rows)),
                         finishes=dict(Counter(a['finish'] or 'none' for a in rows)))
    pairs = [{a['arm']: a for a in attempts if a['pair'] == pair} for pair in range(1, 9)]
    finished = [p for p in pairs if len(p) == 2]
    full = [p for p in finished if all(a['score']['full'] for a in p.values())]
    outcomes = Counter('both' if a and c else 'A_only' if a else 'C_only' if c else 'neither'
                       for a, c in ((p['A']['score']['full'], p['C']['score']['full']) for p in finished))
    costs = {}
    for metric, key in [('api_ms', lambda a: a['api_ms']),
                        ('api_plus_lookup_ms', lambda a: a['api_ms'] + a['lookup_ms']),
                        ('total_tokens', lambda a: a['usage'].get('total_tokens'))]:
        for label, subset in [('completed_pairs', finished), ('both_full', full)]:
            values = [(key(p['A']), key(p['C'])) for p in subset]
            pct = [(a-c)*100/a for a, c in values if a and c is not None]
            costs[f'{label}_{metric}'] = dict(pairs=len(pct), median_c_reduction_pct=round(median(pct), 3) if pct else None)
    quality = (arms['C']['full']-arms['A']['full'])*100/8 if len(attempts) == 16 else None
    comparable = arms['C']['full'] >= arms['A']['full'] and arms['C']['ranges'] >= arms['A']['ranges']
    use_cost = any(costs['both_full_'+k]['pairs'] >= 4 and costs['both_full_'+k]['median_c_reduction_pct'] >= 20
                   for k in ('api_plus_lookup_ms', 'total_tokens'))
    return dict(arms=arms, pair_outcomes=dict(outcomes), paired_costs=costs, c_minus_a_full_pp=quality,
                pilot_signal=(quality >= 10 or comparable and use_cost) if quality is not None else None)


def save(path, data, exclusive=False):
    raw = json.dumps(data, indent=2, ensure_ascii=True) + '\n'
    if exclusive:
        with path.open('x', encoding='utf-8') as f:
            f.write(raw)
    else:
        tmp = path.with_suffix('.tmp')
        tmp.write_text(raw, encoding='utf-8')
        tmp.replace(path)


def stable(protocol):
    return {**protocol, 'index_build_ms': None,
            'cases': {cid: {**case, 'lookup_ms': None} for cid, case in protocol['cases'].items()}}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('mode', choices=('freeze', 'live'))
    ap.add_argument('--we', type=Path, default=Path('bin/we-rs0072'))
    ap.add_argument('--freeze', type=Path, required=True)
    ap.add_argument('--out', type=Path)
    args = ap.parse_args()
    if args.mode == 'live' and not args.out:
        ap.error('live requires --out and an exclusive BigPC reservation')
    protocol, prompts = prepare(args.we.resolve())
    if args.mode == 'freeze':
        save(args.freeze, dict(frozen_utc=utc(), protocol=protocol), exclusive=True)
        print('Frozen without model traffic.')
        return 0
    freeze_raw = args.freeze.read_bytes()
    frozen = json.loads(freeze_raw)
    if stable(frozen['protocol']) != stable(json.loads(json.dumps(protocol))):
        raise Blocker('frozen_inputs_changed')
    evidence = dict(**frozen, freeze_sha256=sha(freeze_raw), started_utc=utc(), attempts=[],
                    state='preflight')
    save(args.out, evidence, exclusive=True)
    try:
        endpoint = configured_endpoint(args.we.resolve())
        status, models = request(endpoint, '/models', 5)
        if status != 200:
            raise Blocker(f'preflight_http_{status}')
        if not isinstance(models, dict) or not isinstance(models.get('data'), list):
            raise Blocker('preflight_invalid_metadata')
        ids = [r.get('id') for r in models['data']]
        evidence['preflight_inventory'] = dict(http_status=status, listed=len(ids),
                                               exact_requested_id_count=ids.count(MODEL))
        if ids != [MODEL]:
            raise Blocker('preflight_model_inventory_mismatch')
        evidence['preflight'] = 'configured_overlay_model_id_verified_no_auth'
        evidence['state'] = 'running'
        for pair, (cid, order) in enumerate(protocol['pair_schedule'], 1):
            for pos, arm in enumerate(order, 1):
                case = protocol['cases'][cid]
                record = attempt(endpoint, prompts[cid][arm], case['expected'])
                evidence['attempts'].append(dict(pair=pair, case=cid, order=order, position=pos,
                                                 arm=arm, lookup_ms=case['lookup_ms'][arm], **record))
                print(f'{pair}/{cid}/{arm}: {record["status"]}', flush=True)
                save(args.out, evidence)
                if record['status'] in {'timeout', 'transport_error', 'response_model_mismatch',
                                         'http_401', 'http_403'}:
                    raise Blocker(record['status'])
        evidence['state'] = 'completed'
    except Blocker as exc:
        evidence.update(state='blocked', blocker=str(exc))
    except TimeoutError:
        evidence.update(state='blocked', blocker='preflight_timeout')
    except (OSError, http.client.HTTPException) as exc:
        evidence.update(state='blocked', blocker='preflight_transport_error',
                        errno=exc.errno if isinstance(exc, OSError) else None)
    except (KeyError, TypeError, ValueError, AttributeError, OverflowError):
        evidence.update(state='blocked', blocker='preflight_invalid_metadata')
    finally:
        evidence.update(summary=summary(evidence['attempts']), ended_utc=utc())
        save(args.out, evidence)
    print(evidence['state'], evidence.get('blocker', ''))
    return 0 if evidence['state'] == 'completed' else 1


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except (OSError, ValueError, TypeError, KeyError, subprocess.TimeoutExpired, Blocker) as error:
        # Only Blocker messages contain fixed labels; never print config or API data.
        raise SystemExit(str(error) if isinstance(error, Blocker) else type(error).__name__) from None

# EOF: "run.py"
