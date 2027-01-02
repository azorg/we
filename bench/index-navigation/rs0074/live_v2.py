# File: "live_v2.py"
"""Separately frozen native transcript protocol for the serial RS-0074 A/C series."""

import argparse
from collections import Counter
from pathlib import Path
import re
import subprocess
import sys
from time import monotonic

sys.dont_write_bytecode = True
import live
import native_probe as probe


VERSION = 'rs0074-native-v2-continuation'
OPERATOR = 'rs74-live/complete'
SUITES = ('mediator_test.py', 'live_test.py', 'live_v2_test.py')
V1_REPORT = '9a4b703f5ddd798f2fc66202a3464c023425e241526394cd867938ac1e7ba61f'
V2_FREEZE = '871e3918cee3a84de27e2e2eb0971bede7893f05d4678d979668c0ad925ef2ae'
V2_REPORT = '2435f3cb4e61fedb9b6a4e915834b1bd64daff82a7e6dfcf8e7994b04c15caeb'
EXCLUDED_PAIRS = 2


def pinned(path, digest, code):
    raw = path.read_bytes()
    live.require(live.pf.digest(raw) == digest, code)
    return live.pf.parse(raw)


def continuation(base, historical, interrupted, evidence_dir):
    pf = live.pf
    v1 = pinned(pf.PACK / 'live-freeze.json', probe.V1_FREEZE, 'v1_baseline_mismatch')['protocol']
    pinned(evidence_dir / '0074.live.json', V1_REPORT, 'v1_baseline_mismatch')
    diagnostic = pinned(evidence_dir / '0074.native-probe.json', historical['diagnostic_sha256'],
                        'synthetic_diagnosis_changed')
    live.require(diagnostic['state'] == 'observed' and diagnostic['synthetic_only'] is True and
                 diagnostic['arm'] == 'C' and diagnostic['v1_freeze_sha256'] == probe.V1_FREEZE and
                 diagnostic['v1_shape_gate'] == 'unsupported_native_tool_turn' and
                 diagnostic['usage_parity_confirmed'] == diagnostic['completion_requests'] == 1 and
                 diagnostic['shape']['content_nonempty'] and diagnostic['shape']['calls_with_exact_native_fields'] > 0,
                 'synthetic_diagnosis_required')
    # Only the three path/continuation refactors and their tests have new hashes.
    # Compare the full old protocols with their original code pins, and freeze the actual code separately.
    base_code = dict(base['code_sha256'], **{'live.py': v1['code_sha256']['live.py']})
    old_base = dict(base, code_sha256=base_code)
    live.require(old_base == v1, 'v1_baseline_mismatch')
    old_code = dict(base_code, **{name: historical['code_sha256'][name] for name in
                                 ('live_v2.py', 'live_v2_test.py', 'native_probe.py')})
    old_protocol = dict(old_base, version='rs0074-native-v2', operator=probe.OPERATOR,
                        v1_freeze_sha256=probe.V1_FREEZE, v1_blocked_report_sha256=V1_REPORT,
                        diagnostic_sha256=historical['diagnostic_sha256'], code_sha256=old_code,
                        native_tool_calls_per_turn=live.med.TOOL_CALLS, assistant_replay='exact_validated_message',
                        batch_policy='validate_all_then_mediate_in_order_within_remaining_call_budget',
                        synthetic_controls='A:list,C:structure; exact prompt usage on both turns per arm')
    live.require(old_protocol == historical, 'v2_baseline_mismatch')
    excluded, schedule = historical['schedule'][:EXCLUDED_PAIRS], historical['schedule'][EXCLUDED_PAIRS:]
    prefix = [(task, order, arm) for task, order in excluded for arm in order]
    cells = interrupted['cells']
    live.require(interrupted['freeze_sha256'] == V2_FREEZE and interrupted['state'] == 'blocked' and
                 interrupted['stage'] == 'paired_cells' and 'ended_utc' not in interrupted and
                 [(c['task'], c['order'], c['arm']) for c in cells] == prefix[:-1], 'interrupted_prefix_mismatch')
    excluded_cells = [dict(task=task, order=order, arm=arm,
                           disposition='historical_record' if i < len(cells) else 'unconfirmed_possible_in_flight',
                           **({'status': cells[i]['status']} if i < len(cells) else {}))
                      for i, (task, order, arm) in enumerate(prefix)]
    count = sum(len(order) for _, order in schedule)
    code = dict(base['code_sha256'], **{name: pf.digest((pf.PACK / name).read_bytes()) for name in
                                       ('live_v2.py', 'live_v2_test.py', 'native_probe.py')})
    transport = {Path(module.__file__).name: pf.digest(Path(module.__file__).read_bytes()) for module in
                 (live.tc.bigpc, live.tc.bigpc.frozen_run)}
    return dict(old_protocol, version=VERSION, operator=OPERATOR, code_sha256=code, transport_sha256=transport,
                endpoint_sha256=live.tc.bigpc.ENDPOINT_SHA,
                tokenizer_evidence_sha256=live.tokenizer_pin(base['we_binary_sha256'], evidence_dir),
                v2_freeze_sha256=V2_FREEZE, interrupted_report_sha256=V2_REPORT,
                original_planned_cells=historical['planned_cells'], excluded_cells=excluded_cells,
                planned_cells=count, schedule=schedule, continuation_completion_cap=count * live.CALLS,
                continuation_input_cap=count * live.INPUT_TOTAL)


def prepare(args):
    base, *rest = live.prepare(args)
    historical = pinned(live.pf.PACK / 'live-v2-freeze.json', V2_FREEZE, 'v2_freeze_changed')['protocol']
    interrupted = pinned(args.evidence_dir / '0074.live-v2.json', V2_REPORT, 'interrupted_report_changed')
    return continuation(base, historical, interrupted, args.evidence_dir), *rest


def check_message(message):
    live.require(type(message) is dict and message.get('role') == 'assistant' and
                 all(value is None for key, value in message.items() if key not in {'role', 'content', 'tool_calls'}) and
                 (message.get('content') is None or type(message['content']) is str), 'unsupported_assistant_message')
    if type(message.get('content')) is str:
        message['content'].encode('utf-8')


def validated_calls(message, allowed, used, session):
    calls = message.get('tool_calls')
    live.require(type(calls) is list and len(calls) > 0, 'unsupported_native_tool_turn')
    if len(calls) > live.med.TOOL_CALLS - len(session.trace()):
        raise live.med.Stopped('call_limit')
    ids = set(used)
    batch = []
    for call in calls:
        live.require(type(call) is dict and call.keys() == {'id', 'type', 'function'}, 'invalid_tool_call')
        func = call['function']
        live.require(type(func) is dict and func.keys() == {'name', 'arguments'} and
                     type(func['name']) is str, 'invalid_tool_call')
        # Reuse the frozen single-call validator without rewriting the message sent back.
        _, name, args = live.tool_call({'tool_calls': [call]}, allowed, ids)
        live.require(type(args) is dict, 'invalid_tool_arguments')
        batch.append((call['id'], name, args))
    used.update(ids)
    return batch


def execute(arm, messages, sources, rows, count, completion, stats, grade, *, clock=monotonic):
    budget = live.Budget(clock)
    session = live.med.Mediator(sources, sources, index=rows if arm == 'C' else None, clock=clock)
    allowed = {t['function']['name'] for t in live.tools(arm)}
    used = set()
    status = 'protocol_failure'
    try:
        while True:
            reason, message = live.turn(budget, live.prompt(messages, arm), count, completion, stats)
            check_message(message)
            if reason == 'tool_calls':
                batch = validated_calls(message, allowed, used, session)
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


def run_controls(count, completion, controls):
    for arm in 'AC':
        operation, messages = probe.control(arm)
        result = live.row(arm=arm)
        controls.append(result)
        execute(arm, messages, {'demo.txt': b'violet\n'}, [dict(path='demo.txt', start=1, end=1, symbol='violet')],
                count, completion, result, lambda _, answer: dict(expected_path=answer.strip() == b'demo.txt'))
        live.require(result['status'] == 'finished' and result.get('expected_path') is True and
                     result['operations'] == {operation: 1} and not result['tool_errors'] and
                     result['tokenize_requests'] == result['completion_requests'] == result['usage_parity_confirmed'] == 2,
                     'native_tool_roundtrip_failed')


def summary(schedule, cells):
    return {arm: dict(planned=sum(arm in order for _, order in schedule),
                      attempted=len(rows), unattempted=sum(arm in order for _, order in schedule) - len(rows),
                      finished=sum(c.get('status') == 'finished' for c in rows),
                      traced_full=sum(c.get('traced_full', False) for c in rows),
                      stops=dict(Counter(c.get('status', 'unconfirmed_in_flight') for c in rows
                                         if c.get('status') != 'finished')))
            for arm in 'AC' for rows in [[c for c in cells if c['arm'] == arm]]}


def run(args):
    schedule = live.SCHEDULE[EXCLUDED_PAIRS:]
    report = dict(study='RS-0074', version=VERSION, operator=OPERATOR, started_utc=live.utc(),
                  planned_cells=sum(len(order) for _, order in schedule),
                  state='blocked', stage='offline', controls=[], cells=[])
    live.save(args.out, report, 'x')
    try:
        protocol, metrics, tasks, scopes, indexes, keys, source_freeze, pack = prepare(args)
        schedule = protocol['schedule']
        report.update(index=metrics, schedule=schedule, excluded_cells=protocol['excluded_cells'],
                      original_planned_cells=protocol['original_planned_cells'],
                      v2_freeze_sha256=V2_FREEZE, interrupted_report_sha256=V2_REPORT)
        report['stage'] = 'offline_tests'
        for suite in SUITES:
            result = subprocess.run([sys.executable, '-B', str(live.pf.PACK / suite)], capture_output=True, timeout=30)
            live.require(result.returncode == 0, 'offline_tests_failed')
        report['offline_tests'] = list(SUITES)
        if args.mode == 'freeze':
            live.save(args.freeze, dict(frozen_utc=live.utc(), protocol=protocol), 'x')
            report.update(state='frozen', stage='offline')
            return 0
        raw = args.freeze.read_bytes()
        live.require(live.pf.parse(raw)['protocol'] == protocol, 'continuation_freeze_mismatch')
        report['freeze_sha256'] = live.pf.digest(raw)
        report['stage'] = 'endpoint_preflight'
        report['api'], origin = probe.endpoint(args.we, args.evidence_dir, OPERATOR)
        count, completion = probe.transport(origin, OPERATOR)
        report['stage'] = 'native_tool_preflight'
        run_controls(count, completion, report['controls'])
        report['stage'] = 'paired_cells'
        for ident, order in schedule:
            for arm in order:
                result = live.row(task=ident, order=order, arm=arm)
                report['cells'].append(result)
                live.save(args.out, report)
                messages = [dict(role='system', content=pack['instruction'] + '\n' + live.COMMON +
                                 ('\n' + live.GUIDE if arm == 'C' else '')),
                            dict(role='user', content=tasks[ident]['prompt'])]
                try:
                    execute(arm, messages, scopes[ident], indexes[ident], count, completion, result,
                            live.grader(tasks[ident], keys[ident], source_freeze, pack['budgets']))
                finally:
                    live.save(args.out, report)
        report['state'] = 'completed'
        return 0
    except live.Halt as error:
        report['blocker'] = str(error)
    except live.tc.Blocker as error:
        code = str(error)
        report['blocker'] = code if re.fullmatch(r'[a-z_0-9]{1,80}', code) else 'helper_blocked'
    except (TimeoutError, subprocess.TimeoutExpired):
        report['blocker'] = 'transport_timeout'
    except KeyboardInterrupt:
        report['blocker'] = 'interrupted'
    except (OSError, subprocess.SubprocessError, ValueError, TypeError, KeyError, AttributeError,
            OverflowError, RecursionError) as error:
        report['blocker'] = type(error).__name__
    finally:
        report['ended_utc'] = live.utc()
        report['summary'] = summary(schedule, report['cells'])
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
    parser.add_argument('--out', type=Path, required=True)
    return run(parser.parse_args())


if __name__ == '__main__':
    raise SystemExit(main())

# EOF: "live_v2.py"
