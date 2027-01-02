# File: "diagnostic.py"
"""Bounded synthetic source-read control; persist metrics and fixed codes only."""

import argparse
import json
from pathlib import Path
import subprocess
import sys
from time import monotonic

sys.dont_write_bytecode = True
import compact_mediator as compact
import live_v2 as v2

live, probe = v2.live, v2.probe
pf = live.pf
OPERATOR = 'rs75-plan/bigpc'
BASELINE = 'a03d62d72d232247c89392e3bec2198644c4687119cdc2a73548b5312323b1f9'
PARAMS = dict(live.PARAMS, max_tokens=128)
INPUT_CAP, SECONDS = 2048, 60
ORDER = (('native_bare', 'VC'), ('native_json', 'CV'), ('replay_bare', 'CV'), ('replay_json', 'VC'))
REQUEST = dict(path='fixture.txt', start=1, end=1)
SYSTEM = (live.COMMON + ' A read result contains either objects with path, line, and text fields, '
          'or groups of [path, [[line, text], ...]]. In either format text is the whole source line.')


def cases():
    for (pair, order), marker in zip(ORDER, ('cobalt-518', 'spruce-462', 'pebble-837', 'willow-295')):
        route, form = pair.split('_')
        expected = marker if form == 'bare' else '{"marker":"' + marker + '"}'
        instruction = ('Reply with only the value after the colon, without surrounding whitespace.'
                       if form == 'bare' else
                       'Reply with only a JSON object with the single string key "marker" set to the value after the colon. '
                       'Use double quotes and no spaces, newline, or Markdown.')
        source = {REQUEST['path']: f'opaque marker: {marker}\n'.encode()}
        user = 'Call read with ' + json.dumps(REQUEST, separators=(',', ':')) + '. ' + instruction
        for encoding in order:
            yield dict(pair=pair, route=route, form=form, encoding=encoding, marker=marker,
                       expected=expected, source=source, messages=[dict(role='system', content=SYSTEM),
                                                                  dict(role='user', content=user)])


def read_reply(case):
    cls = live.med.Mediator if case['encoding'] == 'V' else compact.Mediator
    session = cls(case['source'], case['source'])
    wire = session.call('read', REQUEST)
    obj = pf.parse(wire)
    expected = [dict(path=REQUEST['path'], line=1, text=case['source'][REQUEST['path']].decode().rstrip('\n'))]
    rows = obj['results'] if case['encoding'] == 'V' else compact.decode(obj)
    live.require(not obj['truncated'] and rows == expected, 'fixture_records_mismatch')
    return wire.decode()


def replay_call():
    return dict(role='assistant', content=None, tool_calls=[dict(
        id='call_diagnostic_read', type='function', function=dict(
            name='read', arguments=json.dumps(REQUEST, separators=(',', ':'))))])


def turn(messages, phase, row, count, complete, deadline):
    def remaining():
        left = deadline - monotonic()
        live.require(left > 0, 'record_deadline')
        return left

    prompt = live.prompt(messages, 'A')
    stats = dict(phase=phase, completion_requested=False, parity=False)
    row['turns'].append(stats)
    tokens = count(prompt, remaining())
    stats['tokenize_count'] = tokens
    live.require(type(tokens) is int and 0 < tokens <= INPUT_CAP, 'input_limit')
    seconds = remaining()
    stats['completion_requested'] = True
    response = complete(dict(prompt, **PARAMS), seconds)
    usage = response.get('usage')
    actual = usage.get('prompt_tokens') if type(usage) is dict else None
    generated = usage.get('completion_tokens') if type(usage) is dict else None
    stats['usage_prompt_tokens'] = actual if type(actual) is int and 0 < actual <= live.WINDOW else None
    live.require(type(actual) is int and actual == tokens, 'prompt_usage_mismatch')
    stats['parity'] = True
    live.require(type(generated) is int and 0 <= generated <= PARAMS['max_tokens'] and
                 type(usage.get('total_tokens')) is int and usage['total_tokens'] == actual + generated,
                 'generation_usage_mismatch')
    stats['completion_tokens'] = generated
    remaining()
    live.require(response.get('model') == PARAMS['model'], 'response_model_mismatch')
    choices = response.get('choices')
    live.require(type(choices) is list and len(choices) == 1, 'unsupported_completion_shape')
    message = choices[0]['message']
    v2.check_message(message)
    reason = choices[0].get('finish_reason')
    stats['finish_reason'] = reason if reason in ('stop', 'length', 'tool_calls') else 'other'
    return reason, message


def score(case, text):
    return dict(marker_in_visible_final=case['marker'] in text,
                exact_requested_format=text == case['expected'])


def run_record(case, row, count, complete):
    deadline = monotonic() + SECONDS
    messages = case['messages']
    if case['route'] == 'native':
        reason, assistant = turn(messages, 'request_read', row, count, complete, deadline)
        calls = assistant.get('tool_calls')
        if reason != 'tool_calls' or type(calls) is not list or len(calls) != 1:
            row['status'] = 'native_read_not_called'
            return
        try:
            session = live.med.Mediator(case['source'], case['source'])
            [(ident, name, args)] = v2.validated_calls(assistant, {'read'}, set(), session)
            live.require(name == 'read' and args.keys() == REQUEST.keys() and
                         all(type(args[k]) is type(v) and args[k] == v for k, v in REQUEST.items()),
                         'wrong_read_request')
        except (live.Halt, live.med.Stopped, KeyError, TypeError, UnicodeError):
            row['status'] = 'invalid_native_read'
            return
    else:
        assistant = replay_call()
        ident = assistant['tool_calls'][0]['id']
    reply = read_reply(case)
    row['tool_reply_bytes'] = len(reply.encode())
    messages = messages + [assistant, dict(role='tool', tool_call_id=ident, content=reply)]
    row['source_sent_to_completion'] = False
    try:
        reason, final = turn(messages, 'final', row, count, complete, deadline)
    finally:
        row['source_sent_to_completion'] = (row['turns'][-1]['phase'] == 'final' and
                                             row['turns'][-1]['completion_requested'])
    text = final.get('content')
    if reason in ('stop', 'length') and final.get('tool_calls') in (None, []) and type(text) is str:
        row.update(score(case, text), status='finished' if reason == 'stop' else 'output_limit')
    else:
        row['status'] = 'unsupported_final_turn'


def prepared(we, evidence_dir):
    base = v2.pinned(pf.PACK / 'compact-freeze.json', BASELINE, 'baseline_changed')['protocol']
    binary = pf.digest(we.read_bytes())
    tokenizer = live.tokenizer_pin(binary, evidence_dir)
    names = ('compact_mediator.py', 'live.py', 'live_v2.py', 'mediator.py', 'native_probe.py', 'token_counter.py')
    code = {name: pf.digest((pf.PACK / name).read_bytes()) for name in names}
    transport = {Path(module.__file__).name: pf.digest(Path(module.__file__).read_bytes())
                 for module in (live.tc.bigpc, live.tc.bigpc.frozen_run)}
    live.require(code == {name: base['code_sha256'][name] for name in names} and
                 transport == base['transport_sha256'] and live.tc.bigpc.ENDPOINT_SHA == base['endpoint_sha256'] and
                 tokenizer == base['tokenizer_evidence_sha256'], 'historical_pins_changed')
    for name in ('diagnostic.py', 'diagnostic_test.py', 'preflight.py'):
        code[name] = pf.digest((pf.PACK / name).read_bytes())
    return dict(study='RS-0074', operator=OPERATOR, revision=live.git('rev-parse', 'HEAD').decode().strip(),
                code_sha256=code, transport_sha256=transport, binary_sha256=binary,
                compact_freeze_sha256=BASELINE, tokenizer_evidence_sha256=tokenizer,
                schedule=[list(p) for p in ORDER], planned_records=8, completion_cap=12, tokenize_cap=12,
                prompt_tokens_per_turn_cap=INPUT_CAP, wall_seconds_per_record=SECONDS, generation=PARAMS,
                fixture_prompt_sha256=[pf.digest(pf.emit(live.prompt(c['messages'], 'A')).encode()) for c in cases()],
                fixture_reply_sha256=[pf.digest(read_reply(c).encode()) for c in cases()],
                serial=True, retries=False, real_task_cells=0, synthetic_only=True)


def summary(rows):
    return {encoding: dict(planned=4, attempted=len(group),
                           finished=sum(r['status'] == 'finished' for r in group),
                           marker_in_visible_final=sum(r.get('marker_in_visible_final', False) for r in group),
                           exact_requested_format=sum(r.get('exact_requested_format', False) for r in group),
                           call_or_finish_failure=sum(r['status'] != 'finished' for r in group))
            for encoding in 'VC' for group in [[r for r in rows if r['encoding'] == encoding]]}


ERRORS = (OSError, subprocess.SubprocessError, ValueError, TypeError, KeyError, AttributeError,
          OverflowError, RecursionError, live.Halt, live.tc.Blocker)


def error_code(error):
    if isinstance(error, live.Halt):
        return str(error)  # Only hard-coded local codes.
    if isinstance(error, live.tc.Blocker):
        code = str(error)
        return code if code in {f'direct_http_{n}' for n in (400, 401, 403, 404, 422, 500, 503)} else 'helper_blocked'
    return type(error).__name__


def run(args, protocol, raw):
    report = dict(study='RS-0074', operator=OPERATOR, revision=protocol['revision'], model=PARAMS['model'],
                  synthetic_only=True, serial=True, retries=False, real_task_cells=0,
                  freeze_sha256=pf.digest(raw), started_utc=live.utc(), state='blocked',
                  stage='preflight', planned_records=8, rows=[])
    live.save(args.out, report, 'x')
    row = None
    try:
        report['api'], origin = probe.endpoint(args.we, args.evidence_dir, OPERATOR)
        count, complete = probe.transport(origin, OPERATOR)
        report['stage'] = 'synthetic_records'
        for case in cases():
            row = dict(**{k: case[k] for k in ('pair', 'encoding', 'route', 'form')},
                       turns=[], status='call_failure', marker_in_visible_final=None, exact_requested_format=None)
            report['rows'].append(row)
            run_record(case, row, count, complete)
            live.save(args.out, report)
            row = None
        report['state'] = 'completed'
    except ERRORS as error:
        report['blocker'] = error_code(error)
        if row is not None:
            row['failure'] = report['blocker']
    finally:
        report.update(summary=summary(report['rows']), ended_utc=live.utc())
        live.save(args.out, report)
    print(report['state'], report.get('blocker', ''))
    return 0 if report['state'] == 'completed' else 1


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('mode', choices=('freeze', 'check', 'live'))
    ap.add_argument('--we', type=lambda s: Path(s).resolve(), default=Path('bin/we-rs0072'))
    ap.add_argument('--evidence-dir', type=Path, required=True)
    ap.add_argument('--freeze', type=Path, default=pf.PACK / 'diagnostic-freeze.json')
    ap.add_argument('--out', type=Path, help='Required for live mode')
    args = ap.parse_args()
    if args.mode == 'live' and args.out is None:
        ap.error('live mode requires --out')
    protocol = prepared(args.we, args.evidence_dir)
    if args.mode == 'freeze':
        live.save(args.freeze, dict(frozen_utc=live.utc(), protocol=protocol), 'x')
    raw = args.freeze.read_bytes()
    digest = pf.digest(raw)
    frozen = pf.parse(raw)['protocol']
    if args.mode == 'check' and digest == 'e1ef5ca18894fb5905cb93743f566082f19676c8e07b51c95d30a65a2e103327':
        # Only this immutable historical freeze records the pre-CLI-change runner.
        # Verify its revision is in local history and compare every other pin as usual.
        live.git('--no-replace-objects', 'merge-base', '--is-ancestor', frozen['revision'], protocol['revision'])
        protocol['revision'] = frozen['revision']
        protocol['code_sha256']['diagnostic.py'] = frozen['code_sha256']['diagnostic.py']
    live.require(frozen == protocol, 'diagnostic_freeze_mismatch')
    if args.mode == 'live':
        return run(args, protocol, raw)
    print(args.mode, digest)
    return 0


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except ERRORS as error:
        raise SystemExit(error_code(error)) from None

# EOF: "diagnostic.py"
