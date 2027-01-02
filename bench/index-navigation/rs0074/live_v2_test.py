# File: "live_v2_test.py"
"""Offline tests for exact native replay and the live gate; no model or SSH."""

import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import live_v2 as v2


live = v2.live
SOURCES = {'demo.txt': b'violet\n'}
ROWS = [dict(path='demo.txt', start=1, end=1, symbol='violet')]


def call(ident, name='list', arguments='{}'):
    return dict(id=ident, type='function', function=dict(name=name, arguments=arguments))


class V2Tests(unittest.TestCase):
    def run_turns(self, turns, arm='A', report=None, mismatch_at=None):
        counted, sent = [], []
        report = live.row() if report is None else report

        def count(wire, _):
            counted.append(wire)
            return 100 + len(counted)

        def complete(wire, _):
            sent.append(wire)
            self.assertEqual(wire, dict(counted[-1], **live.PARAMS))
            reason, message = turns[len(sent) - 1]
            n = 100 + len(sent) + (len(sent) == mismatch_at)
            return dict(model='local-llm', usage=dict(prompt_tokens=n, completion_tokens=2, total_tokens=n+2),
                        choices=[dict(finish_reason=reason, message=message)])

        v2.execute(arm, [dict(role='user', content='synthetic')], SOURCES, ROWS, count, complete, report,
                   lambda _, answer: dict(expected=answer == b'demo.txt'), clock=lambda: 0)
        return counted, sent, report

    def test_exact_full_replay_both_arms_multiple_calls(self):
        for arm in 'AC':
            for content in ({}, {'content': None}, {'content': ''}, {'content': '  visible\n🙂  '}):
                with self.subTest(arm=arm, content=content):
                    calls = [call('id1', 'search', ' { "query" : "violet" } '), call('id2')]
                    msg = dict(role='assistant', tool_calls=calls, reasoning=None, annotations=None, **content)
                    counted, _, report = self.run_turns([('tool_calls', msg),
                                                         ('stop', dict(role='assistant', content='demo.txt'))], arm)
                    mediator = live.med.Mediator(SOURCES, SOURCES)
                    replies = [dict(role='tool', tool_call_id=ident, content=mediator.call(op, args).decode())
                               for ident, op, args in [('id1', 'search', {'query': 'violet'}), ('id2', 'list', {})]]
                    self.assertEqual(counted[-1]['messages'], counted[0]['messages'] + [msg] + replies)
                    self.assertEqual((report['completion_requests'], report['usage_parity_confirmed']), (2, 2))
                    self.assertTrue(report['expected'])

    def test_reject_late_invalid_call_before_any_dispatch(self):
        for second, code in [(call('id'), 'invalid_tool_call'), (call('other', 'structure'), 'unapproved_tool'),
                             (call('other', arguments='{"x":1,"x":2}'), 'invalid_tool_arguments'),
                             (call('other', arguments='[]'), 'invalid_tool_arguments'),
                             (dict(call('other'), index=0), 'invalid_tool_call')]:
            with self.subTest(code=code):
                report = live.row()
                with self.assertRaisesRegex(live.Halt, code):
                    self.run_turns([('tool_calls', dict(role='assistant', tool_calls=[call('id'), second]))], report=report)
                self.assertEqual((report['status'], report['tool_calls'], report['completion_requests']),
                                 ('protocol_failure', 0, 1))

    def test_mediator_scope_error_is_not_dropped(self):
        msg = dict(role='assistant', tool_calls=[call('id', 'read', '{"path":"../keys.json","start":1,"end":1}')])
        counted, _, report = self.run_turns([('tool_calls', msg), ('stop', dict(role='assistant', content='demo.txt'))])
        self.assertEqual(counted[-1]['messages'][-1], dict(role='tool', tool_call_id='id',
                                                           content='{"error":"invalid_request"}'))
        self.assertEqual(report['tool_errors'], 1)

    def test_reject_batch_over_remaining_call_budget(self):
        msg = dict(role='assistant', tool_calls=[call(f'id{i}') for i in range(17)])
        next_msg = dict(role='assistant', tool_calls=[call('id17'), call('id18')])
        _, _, report = self.run_turns([('tool_calls', msg), ('tool_calls', next_msg)])
        self.assertEqual((report['status'], report['tool_calls'], report['completion_requests']), ('call_limit', 17, 2))

    def test_reject_reused_id_across_turns(self):
        report = live.row()
        msg = dict(role='assistant', tool_calls=[call('id')])
        with self.assertRaisesRegex(live.Halt, 'invalid_tool_call'):
            self.run_turns([('tool_calls', msg), ('tool_calls', msg)], report=report)
        self.assertEqual((report['tool_calls'], report['completion_requests']), (1, 2))

    def test_no_textual_or_hidden_channel_fallback(self):
        for reason, fields in [('tool_calls', {'content': 'call list()'}),
                               ('tool_calls', {'tool_calls': [call('id')], 'annotations': []}),
                               ('stop', {'content': 'done', 'tool_calls': [call('id')]}),
                               ('stop', {'content': 'done', 'reasoning': ''})]:
            report = live.row()
            with self.assertRaises(live.Halt):
                self.run_turns([(reason, dict(role='assistant', **fields))], report=report)
            self.assertEqual((report['tool_calls'], report['completion_requests']), (0, 1))

    def test_second_turn_parity_failure_is_not_retried(self):
        report = live.row()
        with self.assertRaisesRegex(live.Halt, 'prompt_usage_mismatch'):
            self.run_turns([('tool_calls', dict(role='assistant', content='visible', tool_calls=[call('id')])),
                            ('stop', dict(role='assistant', content='demo.txt'))], report=report, mismatch_at=2)
        self.assertEqual((report['status'], report['completion_requests'], report['usage_parity_confirmed']),
                         ('protocol_failure', 2, 1))

    def test_both_controls_require_second_turn_parity(self):
        for failing_arm in ('A', 'C', None):
            controls = []

            def execute(arm, messages, sample, rows, count, completion, result, grade):
                result.update(status='finished', expected_path=True, operations={'list' if arm == 'A' else 'structure': 1},
                              tool_errors=0, tokenize_requests=2, completion_requests=2,
                              usage_parity_confirmed=1 if arm == failing_arm else 2)

            with patch.object(v2, 'execute', execute):
                if failing_arm:
                    with self.assertRaisesRegex(live.Halt, 'native_tool_roundtrip_failed'):
                        v2.run_controls(None, None, controls)
                else:
                    v2.run_controls(None, None, controls)
            self.assertEqual([c['arm'] for c in controls], ['A'] if failing_arm == 'A' else ['A', 'C'])

    def test_evidence_pin_rejects_modified_bytes(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'evidence.json'
            path.write_bytes(b'{}')
            digest = live.pf.digest(b'{}')
            self.assertEqual(v2.pinned(path, digest, 'bad_pin'), {})
            path.write_bytes(b'{}\n')
            with self.assertRaisesRegex(live.Halt, 'bad_pin'):
                v2.pinned(path, digest, 'bad_pin')

    def test_live_loop_uses_only_continuation_schedule_and_stops_on_failure(self):
        from types import SimpleNamespace

        schedule = [list(pair) for pair in live.SCHEDULE[2:]]
        protocol = dict(schedule=schedule, excluded_cells=[], original_planned_cells=16)
        tasks = {task: {'prompt': 'synthetic'} for task, _ in schedule}
        inputs = {task: {} for task in tasks}
        expected = [(task, arm) for task, order in schedule for arm in order]
        for fail in (False, True):
            executed = []

            def execute(arm, messages, sources, rows, count, completion, result, grade):
                executed.append((result['task'], arm))
                if fail:
                    result['status'] = 'protocol_failure'
                    raise live.Halt('prompt_usage_mismatch')
                result['status'] = 'reply_budget'

            with tempfile.TemporaryDirectory() as tmp, \
                 patch.object(v2, 'prepare', return_value=(protocol, {}, tasks, inputs, inputs, inputs, {},
                                                           {'instruction': 'synthetic', 'budgets': {}})), \
                 patch.object(v2.subprocess, 'run', return_value=SimpleNamespace(returncode=0)), \
                 patch.object(v2.probe, 'endpoint', return_value=({}, None)), \
                 patch.object(v2.probe, 'transport', return_value=(None, None)), \
                 patch.object(v2, 'run_controls'), patch.object(v2, 'execute', execute):
                args = SimpleNamespace(mode='live', freeze=Path(tmp) / 'freeze.json',
                                       out=Path(tmp) / 'report.json', we=None, evidence_dir=Path(tmp))
                live.save(args.freeze, {'protocol': protocol}, 'x')
                self.assertEqual(v2.run(args), int(fail))
                report = live.pf.parse(args.out.read_bytes())
                self.assertEqual(report['planned_cells'], 12)
                self.assertEqual(executed, expected[:1] if fail else expected)
                self.assertEqual(report['summary']['A']['unattempted'], 5 if fail else 0)
                self.assertEqual(report['summary']['A']['stops'],
                                 {'protocol_failure': 1} if fail else {'reply_budget': 6})


if __name__ == '__main__':
    unittest.main()

# EOF: "live_v2_test.py"
