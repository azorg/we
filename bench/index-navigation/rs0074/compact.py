# File: "compact.py"
"""RS-0074 v3: freeze offline, then run the historical 16-cell order once."""

import argparse
from collections import Counter
from pathlib import Path
import statistics
import subprocess
import sys
import tempfile
from time import monotonic

sys.dont_write_bytecode = True
import compact_mediator as compact
import live_v2 as v2

live, probe = v2.live, v2.probe
pf = live.pf
VERSION = 'rs0074-compact-v3'
OPERATOR = 'rs74c/compact'
CONTINUATION = '01000572b3e70b98286c0e9ff97e1118bc10c9a12aff7b9fc6003fbfcfa5bc15'
SUITES = (*v2.SUITES, 'compact_test.py')
RULE = dict(quality_gain_pp=10, reduction_pct=20, minimum_full_pairs=6,
            accuracy='traced_full over all scheduled cells',
            efficiency='median paired C vs A percentage changes among both-traced-full task pairs',
            tokens='cumulative prompt plus completion', seconds='cell wall time excluding local index setup')
CONTROL_SOURCE = b'opaque marker: cirrus-72\n'
CONTROL_PROMPTS = {
    'A': 'Call read with {"path":"demo.txt","start":1,"end":1}. Reply only with the text after the colon on that line.',
    'C': 'First call structure with {"query":"marker"}, then call read for the returned range. Reply only with the text after the colon on that line.',
}


def byte_comparison(scopes):
    """Cover task-scope lines in blocks recursively split until both formats fit."""
    totals = dict(pairs=0, records=0, v2_bytes=0, compact_bytes=0, oversized_single_records=0,
                  equal_records=True, untruncated_only=True)
    for sources in scopes.values():
        def compare(path, start, end):
            request = dict(path=path, start=start, end=end)
            a, b = (cls(sources, sources, clock=lambda: 0).call('read', request)
                    for cls in (live.med.Mediator, compact.Mediator))
            old, new = pf.parse(a), pf.parse(b)
            if old['truncated'] or new['truncated']:
                if start == end:
                    totals['oversized_single_records'] += 1
                    return
                middle = (start + end) // 2
                compare(path, start, middle)
                compare(path, middle + 1, end)
                return
            live.require(old['results'] == compact.decode(new) and len(old['results']) == end - start + 1,
                         'offline_records_mismatch')
            totals['pairs'] += 1
            totals['records'] += end - start + 1
            totals['v2_bytes'] += len(a)
            totals['compact_bytes'] += len(b)

        for path, data in sorted(sources.items()):
            for start in range(1, len(pf.lines(data)) + 1, live.med.SOURCE_LINES_EACH):
                compare(path, start, min(start + live.med.SOURCE_LINES_EACH - 1, len(pf.lines(data))))
    live.require(totals['pairs'] > 0 and totals['compact_bytes'] < totals['v2_bytes'], 'offline_savings_missing')
    return totals


def prepare(args):
    historical = v2.pinned(pf.PACK / 'live-v2-freeze.json', v2.V2_FREEZE, 'historical_freeze_changed')['protocol']
    prior = v2.pinned(pf.PACK / 'live-v2-continuation-freeze.json', CONTINUATION, 'continuation_freeze_changed')['protocol']
    source_raw = (pf.PACK / 'freeze.json').read_bytes()
    live.require(pf.digest(source_raw) == historical['source_freeze_sha256'], 'task_freeze_changed')
    source_freeze = pf.parse(source_raw)
    blobs = {name: (pf.PACK / name).read_bytes() for name in source_freeze['pack_sha256'] if name != 'README.md'}
    # The current README includes later reports; verify the original frozen prose from Git.
    blobs['README.md'] = live.git('show', f"{historical['revision']}:bench/index-navigation/rs0074/README.md")
    live.require(all(pf.digest(data) == source_freeze['pack_sha256'][name] for name, data in blobs.items()),
                 'task_pack_changed')
    pack, key_pack = (pf.parse(blobs[name]) for name in ('tasks.json', 'keys.json'))
    corpus, controls = pf.verification(pack, key_pack, source_freeze, args.linux_archive)
    keys = key_pack['keys']
    tasks = {t['id']: t for t in pack['tasks']}
    scopes, indexes, metrics = {}, {}, {}
    with tempfile.TemporaryDirectory(prefix='rs0074-compact-') as tmp:
        for ident, _ in historical['schedule']:
            task = tasks[ident]
            scopes[ident] = sources = {p: corpus[task['repo'], p] for p in task['scope']}
            indexes[ident], metrics[ident] = live.index_rows(args.we, Path(tmp) / ident, historical['revision'],
                                                             task, sources)
    limits = dict(tool_calls=live.med.TOOL_CALLS, wall_seconds=live.med.WALL_SECONDS,
                  reply_bytes_each=live.med.REPLY_BYTES_EACH, reply_bytes_total=live.med.REPLY_BYTES_TOTAL,
                  source_lines_each=live.med.SOURCE_LINES_EACH, source_lines_total=live.med.SOURCE_LINES_TOTAL,
                  answer_bytes=live.med.ANSWER_BYTES, citation_lines=live.med.CITATION_LINES)
    actual = dict(schedule=[list(pair) for pair in live.SCHEDULE], generation_calls_per_cell=live.CALLS,
                  wall_seconds_per_cell=live.SECONDS, window=live.WINDOW, cumulative_input=live.INPUT_TOTAL,
                  mediator_limits=limits, tool_schemas={arm: live.tools(arm) for arm in 'AC'},
                  common_instruction=live.COMMON, c_instruction=live.GUIDE,
                  index={k: {f: v[f] for f in ('rows', 'sha256')} for k, v in metrics.items()},
                  positive_controls=len(controls), negative_controls=sum(c['negative_controls'] for c in controls),
                  we_binary_sha256=pf.digest(args.we.read_bytes()), generation=live.PARAMS)
    live.require(all(v == historical[k] for k, v in actual.items()) and
                 pack['budgets'] == limits and historical['planned_cells'] == 16 and
                 historical['series_completion_cap'] == 16 * live.CALLS and
                 historical['series_input_cap'] == 16 * live.INPUT_TOTAL and
                 historical['native_tool_calls_per_turn'] == live.med.TOOL_CALLS, 'historical_protocol_mismatch')
    code = {name: pf.digest((pf.PACK / name).read_bytes()) for name in prior['code_sha256']}
    transport = {Path(m.__file__).name: pf.digest(Path(m.__file__).read_bytes())
                 for m in (live.tc.bigpc, live.tc.bigpc.frozen_run)}
    token_pin = live.tokenizer_pin(actual['we_binary_sha256'], args.evidence_dir)
    live.require(code == prior['code_sha256'] and transport == prior['transport_sha256'] and
                 live.tc.bigpc.ENDPOINT_SHA == prior['endpoint_sha256'] and
                 token_pin == prior['tokenizer_evidence_sha256'], 'verified_dependencies_changed')
    for name in ('compact.py', 'compact_mediator.py', 'compact_test.py'):
        code[name] = pf.digest((pf.PACK / name).read_bytes())
    protocol = dict(historical, version=VERSION, operator=OPERATOR, code_sha256=code,
                    revision=live.git('rev-parse', 'HEAD').decode().strip(), index_revision=historical['revision'],
                    endpoint_sha256=prior['endpoint_sha256'], transport_sha256=transport,
                    tokenizer_evidence_sha256=token_pin, historical_v2_sha256=v2.V2_FREEZE,
                    continuation_freeze_sha256=CONTINUATION, native_tool_calls_per_turn=live.med.TOOL_CALLS,
                    assistant_replay=historical['assistant_replay'], batch_policy=historical['batch_policy'],
                    presentation=dict(changed=['read', 'search'], unchanged=['list', 'structure', 'errors'],
                                      layout='UTF-8 JSON results: [[path, [[line, text], ...]], ...]',
                                      legend_both_arms=compact.LEGEND),
                    offline_bytes=byte_comparison(scopes), offline_suites=list(SUITES), analysis_rule=RULE,
                    synthetic_controls=dict(prompts=CONTROL_PROMPTS, source_sha256=pf.digest(CONTROL_SOURCE)))
    return protocol, metrics, tasks, scopes, indexes, keys, source_freeze, pack


def execute(arm, messages, sources, rows, count, completion, stats, grade, *, clock=monotonic):
    budget = live.Budget(clock)
    session = compact.Mediator(sources, sources, index=rows if arm == 'C' else None, clock=clock)
    allowed = {t['function']['name'] for t in live.tools(arm)}
    used = set()
    status = 'protocol_failure'
    try:
        while True:
            reason, message = live.turn(budget, live.prompt(messages, arm), count, completion, stats)
            v2.check_message(message)
            if reason == 'tool_calls':
                batch = v2.validated_calls(message, allowed, used, session)
                replies = []
                for ident, name, args in batch:
                    budget.time_left()
                    reply = session.call(name, args)
                    budget.time_left()
                    replies.append(dict(role='tool', tool_call_id=ident, content=reply.decode('utf-8')))
                messages = messages + [message] + replies
                continue
            live.require(message.get('tool_calls') in (None, []), 'unsupported_finish_reason')
            if reason == 'length':
                raise live.med.Stopped('generation_limit')
            live.require(reason == 'stop' and type(message.get('content')) is str, 'unsupported_final_turn')
            answer = message['content'].encode('utf-8')
            session.finish(answer)
            stats.update(grade(session, answer))
            status = 'finished'
            break
    except live.med.Stopped as error:
        status = str(error)
    finally:
        events = session.trace()
        stats.update(status=status, seconds=round(clock() - budget.started, 3),
                     input_tokens=budget.input, output_tokens=budget.output,
                     tool_calls=len(events), tool_bytes=sum(e.reply_bytes for e in events),
                     source_lines=sum(e.source_lines for e in events), truncations=sum(e.truncated for e in events),
                     operations=dict(Counter(e.operation for e in events)),
                     tool_errors=sum(e.result != 'ok' for e in events))


def control_grade(arm, session, answer):
    events = session.trace()
    return dict(expected_value=answer.strip() == b'cirrus-72',
                expected_visibility=[(e.operation, e.source, e.structure) for e in events] == (
                    ([('structure', (), (('demo.txt', 1, 1, 'marker'),))] if arm == 'C' else []) +
                    [('read', (('demo.txt', 1, 1),), ())]))


def run_controls(count, completion, controls):
    for arm, turns in (('A', 2), ('C', 3)):
        result = live.row(arm=arm)
        controls.append(result)
        messages = [dict(role='system', content=live.COMMON + '\n' + compact.LEGEND),
                    dict(role='user', content=CONTROL_PROMPTS[arm])]
        execute(arm, messages, {'demo.txt': CONTROL_SOURCE}, [dict(path='demo.txt', start=1, end=1, symbol='marker')],
                count, completion, result, lambda session, answer: control_grade(arm, session, answer))
        live.require(result['status'] == 'finished' and result['expected_value'] and result['expected_visibility'] and
                     not result['tool_errors'] and result['tokenize_requests'] == result['completion_requests'] ==
                     result['usage_parity_confirmed'] == turns, 'compact_source_roundtrip_failed')


def paired(schedule, cells):
    lookup = {(r['task'], r['arm']): r for r in cells}
    complete = []
    for task, _ in schedule:
        a, c = (lookup.get((task, arm), {}) for arm in 'AC')
        if a.get('traced_full') and c.get('traced_full'):
            complete.append((a, c))
    result = dict(full_pairs=len(complete), minimum_full_pairs=RULE['minimum_full_pairs'],
                  efficiency_evaluated=len(complete) >= RULE['minimum_full_pairs'])
    if len(cells) == 16 and all('status' in row for row in cells):
        counts = {arm: sum(r['arm'] == arm and r.get('traced_full', False) for r in cells) for arm in 'AC'}
        gain = 100 * (counts['C'] - counts['A']) / len(schedule)
        result.update(quality_gain_pp=gain, quality_signal=gain >= RULE['quality_gain_pp'],
                      accuracy_ceiling=counts['A'] == counts['C'] == len(schedule))
        if result['efficiency_evaluated']:
            for name, metric in (('wall', lambda r: r['seconds']),
                                 ('tokens', lambda r: r['input_tokens'] + r['output_tokens'])):
                reduction = statistics.median(100 * (metric(a) - metric(c)) / metric(a) for a, c in complete)
                result[name + '_median_reduction_pct'] = round(reduction, 3)
                result[name + '_efficiency_signal'] = gain >= 0 and reduction >= RULE['reduction_pct']
    return result


def run(args):
    protocol, metrics, tasks, scopes, indexes, keys, source_freeze, pack = prepare(args)
    for suite in SUITES:
        result = subprocess.run([sys.executable, '-B', str(pf.PACK / suite)], capture_output=True, timeout=30)
        live.require(result.returncode == 0, 'offline_tests_failed')
    if args.mode == 'freeze':
        live.save(args.freeze, dict(frozen_utc=live.utc(), protocol=protocol), 'x')
        print('frozen', pf.digest(args.freeze.read_bytes()))
        return 0
    raw = args.freeze.read_bytes()
    freeze = pf.parse(raw)
    live.require(freeze['protocol'] == protocol, 'compact_freeze_mismatch')
    schedule = protocol['schedule']
    report = dict(study='RS-0074', version=VERSION, operator=OPERATOR, model=live.PARAMS['model'],
                  revision=protocol['revision'], started_utc=live.utc(), frozen_utc=freeze['frozen_utc'],
                  planned_cells=16, state='blocked', stage='endpoint_preflight', controls=[], cells=[],
                  schedule=schedule, freeze_sha256=pf.digest(raw), historical_v2_sha256=v2.V2_FREEZE,
                  index=metrics, offline_bytes=protocol['offline_bytes'], offline_suites=list(SUITES),
                  offline_grading_controls={k: protocol[k] for k in ('positive_controls', 'negative_controls')},
                  source_reply_presentation=protocol['presentation'], no_retries=True)
    live.save(args.out, report, 'x')
    try:
        report['api'], origin = probe.endpoint(args.we, args.evidence_dir, OPERATOR)
        count, completion = probe.transport(origin, OPERATOR)
        report['stage'] = 'source_visibility_preflight'
        run_controls(count, completion, report['controls'])
        report['stage'] = 'paired_cells'
        for ident, order in schedule:
            for arm in order:
                result = live.row(task=ident, order=order, arm=arm)
                report['cells'].append(result)
                live.save(args.out, report)
                messages = [dict(role='system', content=pack['instruction'] + '\n' + live.COMMON + '\n' +
                                 compact.LEGEND + ('\n' + live.GUIDE if arm == 'C' else '')),
                            dict(role='user', content=tasks[ident]['prompt'])]
                try:
                    execute(arm, messages, scopes[ident], indexes[ident], count, completion, result,
                            live.grader(tasks[ident], keys[ident], source_freeze, pack['budgets']))
                except live.Halt as error:
                    # An invalid model turn with accounted usage is a cell outcome, not a retry.
                    if str(error) not in {'unsupported_native_tool_turn', 'invalid_tool_call',
                                          'invalid_tool_arguments', 'unapproved_tool_or_arguments',
                                          'unsupported_assistant_message', 'unsupported_finish_reason',
                                          'unsupported_final_turn'}:
                        raise
                    result['cell_error'] = str(error)
                finally:
                    live.save(args.out, report)
        report['state'] = 'completed'
        return 0
    except live.Halt as error:
        report['blocker'] = str(error)
    except live.tc.Blocker:
        report['blocker'] = 'verified_helper_blocked'
    except (TimeoutError, subprocess.TimeoutExpired):
        report['blocker'] = 'transport_timeout'
    except KeyboardInterrupt:
        report['blocker'] = 'interrupted'
    except (OSError, subprocess.SubprocessError, ValueError, TypeError, KeyError, AttributeError,
            OverflowError, RecursionError) as error:
        report['blocker'] = type(error).__name__
    finally:
        report['ended_utc'] = live.utc()
        report['summary'] = v2.summary(schedule, report['cells'])
        report['paired'] = paired(schedule, report['cells'])
        report['usage_parity'] = {k: sum(r[k] for r in report['controls'] + report['cells'])
                                  for k in ('tokenize_requests', 'completion_requests', 'usage_parity_confirmed')}
        live.save(args.out, report)
        print(report['state'], report.get('blocker', ''))
    return 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=('freeze', 'live'))
    parser.add_argument('--linux-archive', type=Path, required=True)
    parser.add_argument('--we', type=lambda s: Path(s).resolve(), required=True)
    parser.add_argument('--evidence-dir', type=Path, required=True)
    parser.add_argument('--freeze', type=Path, required=True)
    parser.add_argument('--out', type=Path)
    args = parser.parse_args()
    if (args.mode == 'live') != (args.out is not None):
        parser.error('Only live mode takes --out')
    try:
        return run(args)
    except live.Halt as error:
        print('blocked', str(error))
    except (OSError, subprocess.SubprocessError, ValueError, TypeError, KeyError, AttributeError) as error:
        print('blocked', type(error).__name__)
    return 1


if __name__ == '__main__':
    raise SystemExit(main())

# EOF: "compact.py"
