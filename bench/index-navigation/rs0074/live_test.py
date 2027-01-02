# File: "live_test.py"
"""Offline runner controls: synthetic responses only, no SSH or index calls."""

import unittest

import live


class LiveTests(unittest.TestCase):
    def test_treatment_and_schedule(self):
        self.assertEqual(live.tools('A'), live.tools('C')[:-1])
        self.assertEqual(live.tools('C')[-1]['function']['name'], 'structure')
        self.assertEqual(len({task for task, _ in live.SCHEDULE}), 8)
        for i in range(0, 8, 2):
            first, second = live.SCHEDULE[i:i+2]
            self.assertEqual(first[0].split('-')[0], second[0].split('-')[0])
            self.assertEqual((first[1], second[1]), ('AC', 'CA'))
        a, c = (live.prompt([], arm) for arm in 'AC')
        a.pop('tools')
        c.pop('tools')
        self.assertEqual(a, c)

    def test_exact_token_limits(self):
        budget = live.Budget(lambda: 0)
        with self.assertRaisesRegex(live.med.Stopped, 'turn_token_limit'):
            budget.charge(7169)
        self.assertEqual(budget.calls, 0)
        for _ in range(8):
            budget.charge(7168)
        budget.charge(6656)
        self.assertEqual(budget.input, 64000)
        with self.assertRaisesRegex(live.med.Stopped, 'cell_input_limit'):
            budget.charge(1)
        self.assertEqual(budget.calls, 9)

    def test_call_and_wall_limits(self):
        now = [0]
        budget = live.Budget(lambda: now[0])
        for _ in range(18):
            budget.charge(1)
        with self.assertRaisesRegex(live.med.Stopped, 'generation_call_limit'):
            budget.before_count()
        now[0] = 120
        with self.assertRaisesRegex(live.med.Stopped, 'deadline'):
            budget.time_left()

    def test_usage_parity_and_output_limit(self):
        budget = live.Budget(lambda: 0)
        for usage, error in [(None, 'missing_usage'),
                             (dict(prompt_tokens=7167), 'prompt_usage_mismatch'),
                             (dict(prompt_tokens=7168, completion_tokens=1025, total_tokens=8193), 'generation_usage_mismatch'),
                             (dict(prompt_tokens=7168, completion_tokens=1024, total_tokens=8191), 'generation_usage_mismatch')]:
            with self.assertRaisesRegex(live.Halt, error):
                budget.verify(7168, usage)
        budget.verify(7168, dict(prompt_tokens=7168, completion_tokens=1024, total_tokens=8192))
        self.assertEqual(budget.output, 1024)

    def test_count_every_full_prompt_and_deliver_exact_bytes(self):
        for arm in 'AC':
            requests = []
            sources = {'demo': b'color\n'}
            rows = [dict(path='demo', start=1, end=1, symbol='color')]
            answer = dict(role='assistant', content='done')
            call = dict(id='call_1', type='function', function=dict(name='read', arguments='{"path":"demo","start":1,"end":1}'))
            assistant = dict(role='assistant', content=None, tool_calls=[call])

            def count(wire, timeout):
                self.assertEqual(timeout, 120)
                requests.append(wire)
                return 80 * len(wire['messages'])

            def complete(wire, timeout):
                self.assertEqual(wire, dict(requests[-1], **live.PARAMS))
                is_first = len(requests) == 1
                n = 80 * len(wire['messages'])
                return dict(model='local-llm', usage=dict(prompt_tokens=n, completion_tokens=1, total_tokens=n+1),
                            choices=[dict(finish_reason='tool_calls' if is_first else 'stop', message=assistant if is_first else answer)])

            report = live.row()
            messages = [dict(role='user', content='test')]
            live.execute(arm, messages, sources, rows, count, complete, report,
                         lambda _, data: dict(exact=data == b'done'), clock=lambda: 0)
            expected = live.med.Mediator(sources, sources).call('read', dict(path='demo', start=1, end=1))
            self.assertEqual(requests[0]['messages'], messages)
            self.assertEqual(requests[1]['messages'], messages + [assistant, dict(role='tool', tool_call_id='call_1', content=expected.decode())])
            self.assertEqual((report['completion_requests'], report['usage_parity_confirmed'], report['input_tokens']), (2, 2, 320))
            self.assertTrue(report['exact'])

    def test_oversized_prompt_never_sent_in_either_arm(self):
        for arm in 'AC':
            report = live.row()
            live.execute(arm, [], {'demo': b'color\n'}, [], lambda *_: 7169,
                         lambda *_: self.fail('over-budget completion sent'), report, None)
            self.assertEqual((report['status'], report['tokenize_requests'], report['completion_requests']),
                             ('turn_token_limit', 1, 0))

    def test_out_of_scope_and_unadvertised_calls(self):
        data = {'demo': b'one\n'}
        for arm in 'AC':
            allowed = {t['function']['name'] for t in live.tools(arm)}
            call = dict(id='id', type='function', function=dict(name='shell', arguments='{}'))
            with self.assertRaisesRegex(live.Halt, 'unapproved_tool'):
                live.tool_call(dict(tool_calls=[call]), allowed, set())
            session = live.med.Mediator(data, data, index=[] if arm == 'C' else None)
            self.assertEqual(session.call('read', dict(path='../keys.json', start=1, end=1)), b'{"error":"invalid_request"}')
        self.assertEqual(live.med.Mediator(data, data).call('structure', dict(query='one')), b'{"error":"unknown_tool"}')


if __name__ == '__main__':
    unittest.main()

# EOF: "live_test.py"
