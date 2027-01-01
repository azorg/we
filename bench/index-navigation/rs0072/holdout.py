#!/usr/bin/env python3
# File: "holdout.py"
"""Freeze, run or verify the RS-0072 real-file holdout from the we root."""

import argparse
from collections import Counter
import json
import os
from pathlib import Path
import re
from statistics import median
import subprocess
import sys
import tempfile
from unittest.mock import patch

sys.dont_write_bytecode = True
import bigpc


pilot = bigpc.frozen_run
Blocker = bigpc.Blocker
HERE = Path(__file__).resolve().parent
KEY_SHA = '5c02a9a973e740f1559f7deaa937900b71445381731710249a8fb0d4de4dc768'
BIN_SHA = '215cc01d853bb7d1c2ba03f572e5a58a80cf275c2f5119c4455b677f198c9184'
HELPERS = {'bigpc.py': 'ca8af499e1ce12498249142fe75c0833b41a056d7a40cd536cf97ff70dd90892',
           'run.py': '06b16f77054e2e7bc8339d33b4a5ba32a18921fd4136c5f3b8e7071ade91085d'}
GREP = {
    'go': r'^func[[:space:]]',
    'lua': r'^[[:space:]]*(local[[:space:]]+)?function[[:space:]]',
    'c-family': r'^([[:alpha:]_][[:alnum:]_]*[[:space:]]+)+[*]*[[:alpha:]_][[:alnum:]_]*[[:space:]]*\(',
    'rust': r'^[[:space:]]*((pub(\([^)]*\))?|unsafe|async|const|extern)[[:space:]]+)*fn[[:space:]]',
}
TASK = ('List every named top-level free function definition in this file. Include file-local '
        'functions; exclude methods, nested definitions, functions inside modules or impl blocks, '
        'prototypes, macro declarations, comments and strings. Report the unqualified identifier '
        'and exact inclusive lines from the signature (excluding preceding standalone attributes '
        'and comments) to the end of the body. Verify against the source: lookup output can '
        'contain non-targets and imprecise boundaries. Return only one plain line per definition: '
        'Name: START-END. No prose or Markdown.')
SEMANTIC_ROW = re.compile(
    r'\s*(?:[-*+]\s+|[0-9]+[.)]\s+)?`?([A-Za-z_][A-Za-z_0-9]*)`?\s*:'
    r'\s*`?([1-9][0-9]{0,4})\s*[-–—]\s*([1-9][0-9]{0,4})`?\s*')
SCORER = ('Semantic: full-line extraction tolerates bullets, numbering, backticks, surrounding '
          'whitespace and en/em dashes; non-row prose/fences ignored. Full truth requires every '
          'expected range exactly once, no extra or duplicate candidates. Strict format separately '
          'uses the pilot ASCII grammar and stop. Strict full requires both pilot format and pilot '
          'truth. Missing visible content and errors are separate from a nonempty unparsed answer.')
GATE = ('On the full 32-slot schedule only: C minus A semantic exact-file response rate >=10 pp '
        'and no worse exact-range count; or C no worse on semantic exact files, exact ranges and '
        'strict full, with >=20% median paired token or API+lookup reduction over >=8 pairs where '
        'both arms are strict full. Build time excluded; timing, reuse and per-file repeats reported separately.')
PILOT_SCORE = pilot.score


def pinned(path, digest):
    raw = path.read_bytes()
    if pilot.sha(raw) != digest:
        raise Blocker('pinned_input_mismatch_' + path.name)
    return raw


def oracle():
    return json.loads(pinned(HERE / 'holdout-cases.json', KEY_SHA))


def schedule(keys):
    ids = [case['id'] for case in keys['cases']]
    first = list(zip(ids, ['AC', 'CA'] * 4))
    return [[cid, order] for cid, order in first] + [[cid, order[::-1]] for cid, order in reversed(first)]


def score(text, stopped, expected):
    strict = PILOT_SCORE(text, stopped, expected)
    candidates = {}
    for line in text.splitlines():
        match = SEMANTIC_ROW.fullmatch(line)
        if match:
            name, a, b = match.groups()
            candidates.setdefault(name, []).append([int(a), int(b)])
    by_name = {name: dict(ranges=candidates.get(name, []),
                          exact=candidates.get(name) == [span]) for name, span in expected.items()}
    extras = sum(len(rows) for name, rows in candidates.items() if name not in expected)
    dupes = sum(len(rows) - 1 for rows in candidates.values())
    return dict(visible=bool(text.strip()), strict=strict, semantic=dict(
        by_name=by_name, extra_rows=extras, duplicate_rows=dupes,
        full=bool(candidates and not extras and not dupes and all(v['exact'] for v in by_name.values()))))


def prepare(we, linux_tree):
    pinned(we, BIN_SHA)
    keys = oracle()
    cases, prompts, providers = {}, {}, {}
    with tempfile.TemporaryDirectory(prefix='rs0072-holdout-') as tmp:
        base = Path(tmp)
        ws, agent, home, store = (base / p for p in ('workspace', 'agent', 'home', 'store'))
        for p in (ws, agent, home, store):
            p.mkdir(mode=0o700)
        env = dict(PATH=os.environ['PATH'], HOME=str(home), LC_ALL='C', TZ='UTC', WE_OFFLINE='1',
                   XDG_CONFIG_HOME=str(home/'config'), XDG_CACHE_HOME=str(home/'cache'),
                   XDG_DATA_HOME=str(home/'data'), XDG_STATE_HOME=str(home/'state'),
                   WE_AGENT_DIR=str(agent), WE_MANAGED_POLICY=str(agent/'managed.yaml'),
                   WEIDX_STORE_DIR=str(store))
        for lang in GREP:
            ext = 'index-' + lang
            dest = agent / 'ext' / ext
            dest.mkdir(parents=True)
            providers[ext] = {}
            for name in ('manifest.yaml', 'main.lua', 'store.lua'):
                raw = pilot.blob(f'extensions/{ext}/{name}')
                (dest / name).write_bytes(raw)
                providers[ext][name] = pilot.sha(raw)
        for case in keys['cases']:
            rel = case['path']
            if case['repo'] == 'we':
                raw, _ = pilot.output(['git', 'show', f"{keys['we_revision']}:{rel}"])
                if pilot.sha(raw) != case['sha256']:
                    raise Blocker('we_source_hash_mismatch_' + case['id'])
            else:
                raw = pinned(linux_tree / rel, case['sha256'])
            path = ws / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(raw)
        _, build_ms = pilot.output([str(we), 'idx', 'build', '--root', str(ws), '--json'], env)
        for case in keys['cases']:
            cid, rel, lang = (case[k] for k in ('id', 'path', 'provider'))
            lines = (ws / rel).read_bytes().decode().splitlines()
            numbered = '\n'.join(f'{i}: {line}' for i, line in enumerate(lines, 1))
            a, ams = pilot.output(['grep', '-nE', '--', GREP[lang], str(ws / rel)], env)
            c, cms = pilot.output([str(we), 'idx', 'file', rel, '--root', str(ws),
                                   '--provider', lang, '--limit', '30', '--json'], env)
            result = json.loads(c)
            records = result.get('records') or []
            if (len(records) >= 30 or result.get('truncated') or
                    any(r.get('path') != rel or r.get('warnings') or not set(r) <= {
                        'path', 'start', 'end', 'line', 'kind', 'name', 'owner', 'language',
                        'provider', 'status', 'truncated'} for r in records)):
                raise Blocker('unsafe_or_capped_index_result_' + cid)
            lookup = {'A': a.decode().rstrip('\n'), 'C': json.dumps(records, separators=(',', ':'))}
            if str(base) in lookup['C']:
                raise Blocker('temporary_path_in_index_result')
            prompts[cid] = {arm: f'File: {rel}\n{TASK}\n\nLookup output:\n{value}\n\n'
                                 f'Numbered source (complete file):\n{numbered}'
                            for arm, value in lookup.items()}
            if any(len(p.encode()) > 8000 for p in prompts[cid].values()):
                raise Blocker('prompt_over_cap_' + cid)
            cases[cid] = dict(**case, lines=len(lines), grep=GREP[lang], index_rows=len(records),
                              index_status=result.get('status'), lookup_ms={'A': ams, 'C': cms},
                              shared_read_sha256=pilot.sha(numbered.encode()),
                              lookup_sha256={arm: pilot.sha(v.encode()) for arm, v in lookup.items()},
                              prompt_sha256={arm: pilot.sha(p.encode()) for arm, p in prompts[cid].items()})
    protocol = dict(we_source_revision=keys['we_revision'], index_revision=pilot.REV,
                    linux_release=keys['linux_release'], binary_sha256=BIN_SHA,
                    provider_sha256=providers, index_build_ms=build_ms, oracle_sha256=KEY_SHA,
                    oracle_method=keys['oracle_method'], cases=cases, pair_schedule=schedule(keys),
                    params={**pilot.PARAMS, 'model': bigpc.MODEL}, model_ref='BigPC/' + bigpc.MODEL,
                    backend_weights='unknown', attempt_deadline_s=pilot.TIMEOUT,
                    task=TASK, scorer=SCORER, signal_rule=GATE)
    return dict(version='rs0072-real-file-holdout-v1', endpoint_sha256=bigpc.ENDPOINT_SHA,
                helper_sha256=HELPERS, runner_sha256=pilot.sha(Path(__file__).read_bytes()),
                protocol=protocol), prompts


def truth(a):
    return a['status'] == 'ok' and a['score']['semantic']['full']


def strict_full(a):
    return a['status'] == 'ok' and a['score']['strict']['full']


def summarize(attempts):
    keys = oracle()
    plan = schedule(keys)
    pairs = [{} for _ in plan]
    slots = [(pair, cid, order, pos, arm) for pair, (cid, order) in enumerate(plan, 1)
             for pos, arm in enumerate(order, 1)]
    actual = [tuple(a[k] for k in ('pair', 'case', 'order', 'position', 'arm')) for a in attempts]
    if actual != slots[:len(actual)]:
        raise Blocker('attempt_schedule_mismatch')
    for a in attempts:
        pairs[a['pair'] - 1][a['arm']] = a

    def totals(rows):
        ok = [a for a in rows if a['status'] == 'ok']
        names = [v for a in ok for v in a['score']['semantic']['by_name'].values()]
        return dict(attempted=len(rows), semantic_full=sum(map(truth, rows)),
                    strict_format=sum(a['score']['strict']['format'] for a in ok),
                    strict_full=sum(map(strict_full, rows)), names_found=sum(bool(v['ranges']) for v in names),
                    exact_ranges=sum(v['exact'] for v in names),
                    missing_visible=sum(not a['score']['visible'] for a in ok),
                    missing_content_field=sum(a['status'] == 'missing_or_over_cap_content' for a in rows),
                    unparsed_visible=sum(a['score']['visible'] and not any(
                        v['ranges'] for v in a['score']['semantic']['by_name'].values()) and
                        not a['score']['semantic']['extra_rows'] for a in ok),
                    failure_statuses=dict(Counter(a['status'] for a in rows if a['status'] != 'ok')),
                    finishes=dict(Counter(a['finish'] or 'none' for a in rows)))

    arms = {arm: totals([a for a in attempts if a['arm'] == arm]) for arm in 'AC'}
    by_file = {case['id']: {arm: totals([a for a in attempts if a['arm'] == arm and
                                       a['case'] == case['id']]) for arm in 'AC'} for case in keys['cases']}
    both = [p for p in pairs if len(p) == 2]
    both_full = [p for p in both if all(strict_full(a) for a in p.values())]
    costs = {}
    for metric, value in [('api_ms', lambda a: a['api_ms']),
                          ('api_plus_lookup_ms', lambda a: a['api_ms'] + a['lookup_ms']),
                          ('total_tokens', lambda a: a['usage'].get('total_tokens'))]:
        for label, subset in [('attempted_pairs', both), ('both_strict_full', both_full)]:
            samples = [(value(p['A']), value(p['C'])) for p in subset]
            reductions = [(a-c)*100/a for a, c in samples if a and c is not None]
            costs[f'{label}_{metric}'] = dict(pairs=len(reductions),
                                             median_reduction_pct=median(reductions) if reductions else None)
    done = len(attempts) == len(slots)
    delta = {k: (arms['C'][k] - arms['A'][k])*100/len(plan) if done else None
             for k in ('semantic_full', 'strict_full', 'strict_format')}
    no_worse = all(arms['C'][k] >= arms['A'][k] for k in ('semantic_full', 'exact_ranges'))
    savings = any(x['pairs'] >= 8 and x['median_reduction_pct'] >= 20 for k, x in costs.items()
                  if k in ('both_strict_full_total_tokens', 'both_strict_full_api_plus_lookup_ms'))
    return dict(planned=len(slots), attempted=len(attempts), not_attempted=len(slots)-len(attempts),
                target_ranges_per_arm=2*sum(len(c['expected']) for c in keys['cases']),
                arms=arms, by_file=by_file, paired_costs=costs, c_minus_a_pp=delta,
                semantic_pair_outcomes=dict(Counter(f'A{int(truth(p["A"]))}_C{int(truth(p["C"]))}' for p in both)),
                files_exact_in_both_orders={arm: sum(t[arm]['semantic_full'] == 2 for t in by_file.values())
                                            for arm in 'AC'},
                quality_signal=(delta['semantic_full'] >= 10 and no_worse) if done else None,
                cost_signal=(no_worse and arms['C']['strict_full'] >= arms['A']['strict_full'] and
                             savings) if done else None)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('mode', choices=('freeze', 'live', 'verify'))
    ap.add_argument('--linux-tree', type=Path)
    ap.add_argument('--we', type=Path, default=Path('bin/we-rs0072'))
    ap.add_argument('--freeze', type=Path, required=True)
    ap.add_argument('--out', type=Path)
    args = ap.parse_args()
    if args.mode == 'verify':
        if not args.out:
            ap.error('verify requires --out')
        raw = args.freeze.read_bytes()
        evidence = json.loads(args.out.read_bytes())
        frozen = json.loads(raw)
        if (evidence['freeze_sha256'] != pilot.sha(raw) or
                pilot.stable(frozen['protocol']) != pilot.stable(evidence['protocol']) or
                any(evidence[k] != frozen[k] for k in frozen if k != 'protocol') or
                summarize(evidence['attempts']) != evidence['summary'] or
                (evidence['state'] == 'completed' and evidence['summary']['not_attempted'])):
            raise Blocker('evidence_verification_failed')
        print('Frozen protocol and evidence summary verified offline.')
        return 0
    if not args.linux_tree:
        ap.error(f'{args.mode} requires --linux-tree')
    for name, digest in HELPERS.items():
        pinned(HERE / name, digest)
    assemble = lambda we: prepare(we, args.linux_tree)
    if args.mode == 'freeze':
        prepared, _ = assemble(args.we.resolve())
        pilot.save(args.freeze, dict(frozen_utc=pilot.utc(), **prepared), exclusive=True)
        print('Holdout frozen without network traffic.')
        return 0
    if not args.out:
        ap.error('live requires --out and an exclusive BigPC reservation')
    # Reuse the vetted preflight, network, alias checks, and serial loop unchanged.
    with patch.object(bigpc, 'prepare', assemble), patch.object(pilot, 'score', score), \
            patch.object(pilot, 'summary', summarize):
        return bigpc.live(args.we.resolve(), args.freeze.read_bytes(), args.out)


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except (OSError, ValueError, KeyError, TypeError, subprocess.TimeoutExpired, Blocker) as exc:
        raise SystemExit(str(exc) if isinstance(exc, Blocker) else type(exc).__name__) from None

# EOF: "holdout.py"
