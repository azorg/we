# File: "native_probe.py"
"""Inspect only the synthetic C control's first turn; persist shape flags only."""

import argparse
from pathlib import Path
import subprocess
import sys

sys.dont_write_bytecode = True
import live


OPERATOR = 'rs74-live/v2'
V1_FREEZE = '68cb26c13d9e92e77c0cdfdc296a2fe4cd9e4b25bd2344add29481bea0f6faed'


def reservation(operator):
    repo = live.pf.REPO
    lock = repo / 'agents/locks/BigPC.lock'
    live.require((repo / 'agents/STATUS').read_text().split()[:2] == ['WORKING', operator] and
                 lock.is_file() and lock.read_text().split()[:1] == [operator], 'exclusive_reservation_missing')


def endpoint(we, evidence_dir, operator):
    reservation(operator)
    tc = live.tc
    live.tokenizer_pin(live.pf.digest(we.read_bytes()), evidence_dir)
    _, port, _ = tc.bigpc.endpoint_for(we)
    origin = f'http://127.0.0.1:{port}'
    tc._verify_model(we, live.HOST, origin)
    return tc._openapi(live.HOST, origin), origin


def transport(origin, operator):
    tc = live.tc

    def count(wire, seconds):
        reservation(operator)
        with tc.bigpc.frozen_run.deadline(seconds):
            return tc._count(live.HOST, origin, wire)

    def completion(wire, seconds):
        reservation(operator)
        with tc.bigpc.frozen_run.deadline(seconds):
            return tc._direct(live.HOST, origin, '/v1/chat/completions', wire)

    return count, completion


def control(arm):
    operation, request = ('list', '{}') if arm == 'A' else ('structure', '{"query":"violet"}')
    return operation, [dict(role='system', content=live.COMMON), dict(role='user', content=
                       f'Call {operation} with {request} now. After receiving the tool response, answer only with the returned path.')]


def kind(obj, key):
    if key not in obj:
        return 'absent'
    value = obj[key]
    return {type(None): 'null', str: 'string', list: 'array', dict: 'object', bool: 'boolean'}.get(type(value), 'other')


def shape(reason, message):
    calls, content = message.get('tool_calls'), message.get('content')
    known = {'role', 'content', 'tool_calls', 'reasoning', 'reasoning_content', 'function_call', 'refusal'}
    return dict(finish_reason=reason if reason in ('tool_calls', 'stop', 'length') else 'other',
                content_type=kind(message, 'content'), content_nonempty=type(content) is str and bool(content),
                tool_calls_type=kind(message, 'tool_calls'), tool_call_count=len(calls) if type(calls) is list else None,
                known_message_fields={field: kind(message, field) for field in sorted(known)},
                other_message_field_count=len(message.keys() - known),
                calls_with_exact_native_fields=sum(
                    type(c) is dict and c.keys() == {'id', 'type', 'function'} and c.get('type') == 'function' and
                    type(c.get('function')) is dict and c['function'].keys() == {'name', 'arguments'} and
                    all(type(c['function'][k]) is str for k in ('name', 'arguments'))
                    for c in (calls if type(calls) is list else [])))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--we', type=lambda s: Path(s).resolve(), required=True)
    parser.add_argument('--evidence-dir', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    report = dict(study='RS-0074', operator=OPERATOR, arm='C', synthetic_only=True, state='blocked',
                  v1_freeze_sha256=V1_FREEZE, started_utc=live.utc(), **live.row())
    live.save(args.out, report, 'x')
    try:
        raw = (live.pf.PACK / 'live-freeze.json').read_bytes()
        live.require(live.pf.digest(raw) == V1_FREEZE, 'v1_freeze_changed')
        report['api'], origin = endpoint(args.we, args.evidence_dir, OPERATOR)
        reason, message = live.turn(live.Budget(), live.prompt(control('C')[1], 'C'),
                                    *transport(origin, OPERATOR), report)
        report['shape'] = shape(reason, message)
        if reason == 'tool_calls':
            try:
                live.tool_call(message, {'structure', 'list', 'search', 'read'}, set())
                report['v1_shape_gate'] = 'accepted'
            except live.Halt as error:
                report['v1_shape_gate'] = str(error)
        report['state'] = 'observed'
    except (live.Halt, live.tc.Blocker) as error:
        report['blocker'] = str(error)
    except (OSError, subprocess.SubprocessError, ValueError, TypeError, KeyError, AttributeError, TimeoutError) as error:
        report['blocker'] = type(error).__name__
    finally:
        report['ended_utc'] = live.utc()
        live.save(args.out, report)
    print(report['state'], report.get('blocker', ''))
    return 0 if report['state'] == 'observed' else 1


if __name__ == '__main__':
    raise SystemExit(main())

# EOF: "native_probe.py"
