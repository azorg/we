# File: "diagnostic_test.py"
"""Offline checks for the synthetic diagnostic and sanitized metrics."""

import unittest

import diagnostic as d


class DiagnosticTest(unittest.TestCase):
    def setUp(self):
        self.cases = list(d.cases())

    def run_case(self, case, *, text=None, native=None, delta=0):
        prompts = []
        row = dict(turns=[], status='call_failure')

        def count(wire, _):
            prompts.append(wire)
            return 42

        def complete(wire, _):
            self.assertEqual(wire, dict(prompts[-1], **d.PARAMS))
            has_reply = wire['messages'][-1]['role'] == 'tool'
            message = (dict(role='assistant', content=text if text is not None else case['expected'])
                       if has_reply else (native or d.replay_call()))
            return dict(model=d.PARAMS['model'], usage=dict(prompt_tokens=42 + delta,
                        completion_tokens=3, total_tokens=45 + delta), choices=[dict(
                            finish_reason='stop' if has_reply or not message.get('tool_calls') else 'tool_calls',
                            message=message)])

        d.run_record(case, row, count, complete)
        return row, prompts

    def test_schedule_and_content_equivalence(self):
        self.assertEqual(len(self.cases), 8)
        completions = 0
        for index in range(0, 8, 2):
            a, b = self.cases[index:index+2]
            self.assertEqual(a['source'], b['source'])
            self.assertEqual(a['messages'], b['messages'])
            self.assertNotEqual(d.read_reply(a), d.read_reply(b))
            for case in (a, b):
                row, prompts = self.run_case(case)
                completions += len(prompts)
                self.assertTrue(all(t['parity'] for t in row['turns']))
                self.assertTrue(row['source_sent_to_completion'])
                self.assertTrue(row['marker_in_visible_final'])
                self.assertTrue(row['exact_requested_format'])
                self.assertNotIn(case['marker'], d.pf.emit(row))
        self.assertEqual(completions, 12)

    def test_visible_marker_separate_from_exact(self):
        for case in self.cases[-2:]:
            row, _ = self.run_case(case, text='\n' + case['expected'])
            self.assertTrue(row['marker_in_visible_final'])
            self.assertFalse(row['exact_requested_format'])
            row, _ = self.run_case(case, text='unrelated')
            self.assertFalse(row['marker_in_visible_final'])
            self.assertFalse(row['exact_requested_format'])

    def test_call_failure_does_not_score_answer(self):
        case = self.cases[0]
        row, prompts = self.run_case(case, native=dict(role='assistant', content=case['marker']))
        self.assertEqual(row['status'], 'native_read_not_called')
        self.assertNotIn('marker_in_visible_final', row)
        self.assertEqual(len(prompts), 1)
        bad = d.replay_call()
        bad['tool_calls'][0]['function']['arguments'] = '{"path":"fixture.txt","start":true,"end":1}'
        row, prompts = self.run_case(case, native=bad)
        self.assertEqual(row['status'], 'invalid_native_read')
        self.assertEqual(len(prompts), 1)

    def test_mismatched_usage_rejected(self):
        with self.assertRaisesRegex(d.live.Halt, '^prompt_usage_mismatch$'):
            self.run_case(self.cases[0], delta=1)


if __name__ == '__main__':
    unittest.main()

# EOF: "diagnostic_test.py"
