# File: "compact_test.py"
"""Offline compact format, provenance and exact visible-prompt controls."""

import unittest

import compact as pilot
from live_v2_test import call

compact, live, pf = pilot.compact, pilot.live, pilot.pf


class CompactTests(unittest.TestCase):
    def test_roundtrip_across_paths_and_source_escaping(self):
        scope = {'z.go': b'key\n', 'a b.go': 'key "\\ λ\r\n\nkey\x00'.encode()}
        for operation, args in [('search', {'query': 'key'}), ('search', {'query': 'missing'}),
                                ('read', {'path': 'a b.go', 'start': 1, 'end': 3})]:
            old, new = [pf.parse(cls(scope, scope).call(operation, args))
                        for cls in (live.med.Mediator, compact.Mediator)]
            self.assertEqual(old['results'], compact.decode(new))
            self.assertEqual((old['truncated'], new['truncated']), (0, 0))
        measured = pilot.byte_comparison({'demo': scope})
        self.assertEqual(measured['records'], 4)
        self.assertLess(measured['compact_bytes'], measured['v2_bytes'])

    def test_metadata_and_errors_are_unchanged(self):
        scope = {'a.go': b'needle\n'}
        index = [dict(path='a.go', start=1, end=1, symbol='needle')]
        for rows in (None, index):
            old, new = [cls(scope, scope, index=rows) for cls in (live.med.Mediator, compact.Mediator)]
            for operation, args in [('list', {}), ('structure', {'query': 'needle'}),
                                    ('read', dict(path='../keys.json', start=1, end=1)),
                                    ('read', dict(path='a.go', start=True, end=1)),
                                    ('search', {'query': 'needle', 'path': 'outside.go'}),
                                    ('search', {'query': ''}), ('shell', {})]:
                self.assertEqual(old.call(operation, args), new.call(operation, args))
                self.assertEqual(new.trace()[-1].source, ())

    def test_whole_records_and_source_visibility(self):
        scope = {'a.go': b'yes\n' + 'λ'.encode() * 2200 + b'\n'}
        index = [dict(path='a.go', start=1, end=2, symbol='needle')]
        cite = dict(path='a.go', start=1, end=2)
        for kind, expected in [('structure', (False, False)), ('both', (False, False)), ('first', (True, True))]:
            m = compact.Mediator(scope, scope, index=index)
            m.call('structure', {'query': 'needle'})
            if kind != 'structure':
                raw = m.call('read', cite)
                self.assertEqual(pf.parse(raw), dict(results=[['a.go', [[1, 'yes']]]], truncated=1))
                self.assertEqual(m.trace()[-1].reply_bytes, len(raw))
                self.assertEqual(m.trace()[-1].source, (('a.go', 1, 1),))
            m.finish(pf.emit({'field': {'value': 'yes', 'cite': cite}}).encode())
            anchor = ('a.go', 1, 1 if kind == 'first' else 2)
            self.assertEqual(m.citation_evidence('field', anchor), expected)

    def test_row_byte_call_and_deadline_limits(self):
        scope = {'a.go': b'a\n' * 80}
        m = compact.Mediator(scope, scope)
        for n in (48, 48, 48, 36, 0):
            reply = pf.parse(m.call('search', {'query': 'a'}))
            self.assertEqual((len(compact.decode(reply)), reply['truncated']), (n, 1))
        for _ in range(live.med.TOOL_CALLS - 5):
            m.call('search', {'query': 'a'})
        with self.assertRaisesRegex(live.med.Stopped, 'call_limit'):
            m.call('search', {'query': 'a'})
        framing = len(compact.encode([dict(path='a.go', line=1, text='')]))
        big = {'a.go': b'a' * (3000 - framing) + b'\n'}
        m = compact.Mediator(big, big)
        for _ in range(4):
            self.assertEqual(len(m.call('search', {'query': 'a'})), 3000)
        with self.assertRaisesRegex(live.med.Stopped, 'reply_budget'):
            m.call('search', {'query': 'a'})
        self.assertEqual(sum(e.reply_bytes for e in m.trace()), live.med.REPLY_BYTES_TOTAL)
        current = [0]
        m = compact.Mediator(scope, scope, clock=lambda: current[0])
        current[0] = live.med.WALL_SECONDS
        with self.assertRaisesRegex(live.med.Stopped, 'deadline'):
            m.call('search', {'query': 'a'})
        self.assertEqual(m.trace()[-1].reply_bytes, 0)

    def test_exact_shared_prompt_and_stop_on_mismatch(self):
        scope = {'a.go': b'yes\n'}
        request = call('id', 'read', '{"path":"a.go","start":1,"end":1}')
        original = dict(role='assistant', content='native content', tool_calls=[request])
        for arm in 'AC':
            for mismatch in (False, True):
                counted, sent = [], []
                result = live.row()

                def count(wire, _):
                    counted.append(wire)
                    return 41

                def completion(wire, _):
                    sent.append(wire)
                    self.assertEqual(wire, dict(counted[-1], **live.PARAMS))
                    if len(sent) == 1:
                        reason, message, n = 'tool_calls', original, 41
                    else:
                        reason, message, n = 'stop', dict(role='assistant', content='yes'), 41 + mismatch
                        self.assertEqual(wire['messages'][-2], original)
                        self.assertEqual(wire['messages'][-1]['content'], '{"results":[["a.go",[[1,"yes"]]]],"truncated":0}')
                    return dict(model='local-llm', usage=dict(prompt_tokens=n, completion_tokens=1, total_tokens=n+1),
                                choices=[dict(finish_reason=reason, message=message)])

                def run():
                    pilot.execute(arm, [dict(role='user', content='synthetic')], scope, [], count, completion,
                                  result, lambda _, answer: dict(expected=answer == b'yes'), clock=lambda: 0)

                if mismatch:
                    with self.assertRaisesRegex(live.Halt, 'prompt_usage_mismatch'):
                        run()
                    self.assertEqual(result['status'], 'protocol_failure')
                    self.assertNotIn('expected', result)
                else:
                    run()
                    self.assertTrue(result['expected'])
                self.assertEqual((len(counted), len(sent), result['usage_parity_confirmed']), (2, 2, 2 - mismatch))


if __name__ == '__main__':
    unittest.main()

# EOF: "compact_test.py"
