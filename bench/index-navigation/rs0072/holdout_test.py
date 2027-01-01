# File: "holdout_test.py"
"""Offline checks for the RS-0072 holdout scorer and schedule."""

from collections import Counter
import unittest

import holdout


class HoldoutTest(unittest.TestCase):
    def test_order(self):
        keys = holdout.oracle()
        schedule = holdout.schedule(keys)
        self.assertEqual(len(schedule), 16)
        self.assertEqual(len({case['sha256'] for case in keys['cases']}), 8)
        self.assertEqual(schedule[8:], [[cid, order[::-1]] for cid, order in reversed(schedule[:8])])
        for half in (schedule[:8], schedule[8:]):
            languages = {case['id']: case['provider'] for case in keys['cases']}
            self.assertEqual(Counter((languages[cid], order) for cid, order in half),
                             Counter((lang, order) for lang in holdout.GREP for order in ('AC', 'CA')))

    def test_scoring(self):
        expected = {'foo': [2, 4]}
        for text, stopped, visible, semantic, strict in (
            ('foo: 2-4\n', True, True, True, True),
            ('```txt\n- `foo`: `2–4`\n```', True, True, True, False),
            ('foo: 2-4', False, True, True, False),
            ('foo: 2-3', True, True, False, False),
            ('foo: 4-2', True, True, False, False),
            ('foo: 2-4\nextra: 8-9', True, True, False, False),
            ('foo: 2-4\nfoo: 2-4', True, True, False, False),
            ('No function found.', True, True, False, False),
            (' \t\n', True, False, False, False),
            ('', False, False, False, False),
        ):
            with self.subTest(text=text, stopped=stopped):
                score = holdout.score(text, stopped, expected)
                self.assertEqual((score['visible'], score['semantic']['full'], score['strict']['full']),
                                 (visible, semantic, strict))

    def test_gates_and_blocked_run(self):
        keys = holdout.oracle()
        cases = {c['id']: c['expected'] for c in keys['cases']}
        rows = []
        for pair, (cid, order) in enumerate(holdout.schedule(keys), 1):
            expected = cases[cid]
            text = '\n'.join(f'{n}: {a}-{b}' for n, (a, b) in expected.items())
            for pos, arm in enumerate(order, 1):
                rows.append(dict(pair=pair, case=cid, order=order, position=pos, arm=arm,
                                 status='ok', finish='stop', api_ms=100, lookup_ms=0,
                                 usage={'total_tokens': 100 if arm == 'A' else 80},
                                 score=holdout.score(text, True, expected)))
        both = holdout.summarize(rows)
        self.assertFalse(both['quality_signal'])
        self.assertTrue(both['cost_signal'])
        self.assertEqual(both['files_exact_in_both_orders'], {'A': 8, 'C': 8})
        partial = holdout.summarize(rows[:3])
        self.assertEqual(partial['not_attempted'], 29)
        self.assertIsNone(partial['quality_signal'])
        self.assertIsNone(partial['cost_signal'])
        for row in rows:
            if row['case'] == 'go-wrap' and row['arm'] == 'A':
                row['score'] = holdout.score('', True, cases['go-wrap'])
        improved = holdout.summarize(rows)
        self.assertEqual(improved['arms']['A']['missing_visible'], 2)
        self.assertEqual(improved['c_minus_a_pp']['semantic_full'], 12.5)
        self.assertTrue(improved['quality_signal'])
        with self.assertRaises(holdout.Blocker):
            holdout.summarize(rows[1:])


if __name__ == '__main__':
    unittest.main()

# EOF: "holdout_test.py"
