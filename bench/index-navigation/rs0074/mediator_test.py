# File: "mediator_test.py"

"""Offline controls for the RS-0074 mediator (no real clock waits)."""

import json
from pathlib import Path
import unittest

from mediator import Mediator, Stopped


PATH = 'src/sample.go'
OTHER = 'src/other.go'
ROW = {'path': PATH, 'start': 1, 'end': 2, 'symbol': 'Sample.Run'}
ANCHOR = (PATH, 1, 2)


def session(data=b'first\nsecond\nthird\n', *, index=None, clock=lambda: 0):
    return Mediator([PATH], {PATH: data}, index=index, clock=clock)


def read(m, start=1, end=1):
    return m.call('read', {'path': PATH, 'start': start, 'end': end})


def submit(m, path=PATH, start=1, end=2):
    m.finish(json.dumps({'field': {'value': True, 'cite': {'path': path, 'start': start,
                                                          'end': end}}}).encode())


class MediatorTest(unittest.TestCase):
    def test_frozen_budget(self):
        import mediator

        frozen = json.loads(Path(__file__).with_name('tasks.json').read_text(encoding='utf-8'))
        self.assertEqual(frozen['budgets'], {key: getattr(mediator, key.upper())
                                             for key in frozen['budgets']})

    def test_snapshot_list_search_and_read(self):
        sources = {PATH: 'first\n\n café\\n\nlast'.encode(), OTHER: b'first\r\n'}
        m = Mediator([PATH, OTHER], sources)
        sources[PATH] = b'replaced'
        self.assertEqual(json.loads(m.call('list', {})), {
            'results': [{'path': OTHER}, {'path': PATH}], 'truncated': 0})
        self.assertEqual(json.loads(m.call('search', {'query': 'first'}))['results'], [
            {'path': OTHER, 'line': 1, 'text': 'first\r'},
            {'path': PATH, 'line': 1, 'text': 'first'}])
        wire = read(m, 2, 4)
        self.assertEqual([r['text'] for r in json.loads(wire)['results']], ['', ' café\\n', 'last'])
        self.assertIn('é'.encode(), wire)
        self.assertEqual([(e.reply_bytes, e.source_lines) for e in m.trace()][-1], (len(wire), 3))
        self.assertEqual(m.trace()[0].source, ())
        self.assertEqual(m.trace()[1].source, ((OTHER, 1, 1), (PATH, 1, 1)))
        self.assertEqual(m.trace()[2].request, (('path', PATH), ('start', 2), ('end', 4)))

    def test_closed_tool_allowlist_and_request_shapes(self):
        m = session()
        for operation, args in [('shell', {'command': 'forbidden'}), ('structure', {'query': 'Sample'}),
                                ('__dict__', {}), (['read'], {})]:
            with self.subTest(operation=operation):
                self.assertEqual(m.call(operation, args), b'{"error":"unknown_tool"}')
        bad = [('list', {'extra': 'forbidden'}), ('search', []),
               ('search', {'query': 'first', 'raw': True}), ('search', {'query': ''}),
               ('search', {'query': 'é' * 1801}), ('search', {'query': chr(0xd800)}),
               ('search', {'query': 'first', 'path': './' + PATH}),
               ('read', {'path': '/etc/passwd', 'start': 1, 'end': 1}),
               ('read', {'path': '../' + PATH, 'start': 1, 'end': 1}),
               ('read', {'path': [], 'start': 1, 'end': 1}),
               ('read', {'path': PATH, 'start': True, 'end': 1}),
               ('read', {'path': PATH, 'start': 0, 'end': 1}),
               ('read', {'path': PATH, 'start': 2, 'end': 1}),
               ('read', {'path': PATH, 'start': 1, 'end': 4})]
        for operation, args in bad:
            with self.subTest(args=args):
                wire = m.call(operation, args)
                self.assertEqual(wire, b'{"error":"invalid_request"}')
                event = m.trace()[-1]
                self.assertEqual((event.reply_bytes, event.source_lines), (len(wire), 0))
                self.assertIsNone(event.request)
        with self.assertRaisesRegex(Stopped, 'call_limit'):
            read(m)
        self.assertEqual(m.trace()[-1].result, 'call_limit')
        self.assertEqual(m.trace()[-1].reply_bytes, 0)

    def test_empty_file_has_no_source_rows(self):
        m = session(b'')
        self.assertEqual(json.loads(m.call('search', {'query': 'x'}))['results'], [])
        self.assertEqual(read(m), b'{"error":"invalid_request"}')

    def test_manifest_and_index_reject_out_of_scope_or_extra_content(self):
        for scope, sources in [([], {}), ([PATH, PATH], {PATH: b''}),
                               ([PATH], {PATH: b'', OTHER: b''}), ([PATH], {}),
                               (['a/../x'], {'a/../x': b''}), (['.git/x'], {'.git/x': b''}),
                               ([PATH], {PATH: 'not bytes'}), ([PATH], {PATH: b'\xff'})]:
            with self.subTest(scope=scope), self.assertRaises(ValueError):
                Mediator(scope, sources)
        for row in [dict(ROW, path=OTHER), dict(ROW, end=4), dict(ROW, start=True),
                    dict(ROW, snippet='unmetered'), dict(ROW, symbol='two words')]:
            with self.subTest(row=row), self.assertRaises(ValueError):
                session(index=[row])
        with self.assertRaises(ValueError):
            session(index=lambda: self.fail('Index provider must not be executed'))
        index = [dict(ROW), dict(ROW)]
        m = session(index=index)
        index[0]['symbol'] = 'Replaced'
        wire = m.call('structure', {'path': PATH, 'query': 'Run'})
        self.assertEqual(json.loads(wire), {'results': [ROW], 'truncated': 0})
        self.assertEqual(m.trace()[-1].structure, ((PATH, 1, 2, 'Sample.Run'),))
        self.assertEqual(m.trace()[-1].source_lines, 0)
        self.assertEqual(m.trace()[-1].reply_bytes, len(wire))
        self.assertEqual(m.call('structure', {'query': 'Run', 'snippet': True}),
                         b'{"error":"invalid_request"}')
        self.assertEqual(json.loads(m.call('structure', {'query': 'run'}))['results'], [])

    def test_source_line_caps_and_repeated_receipts(self):
        m = session(b'x\n' * 200)
        for operation in ('read', 'search', 'search', 'read', 'read'):
            wire = (read(m, 1, 100) if operation == 'read' else
                    m.call('search', {'query': 'x'}))
            reply = json.loads(wire)
            self.assertEqual(reply['truncated'], 1)
            self.assertEqual(m.trace()[-1].source_lines, len(reply['results']))
            self.assertLessEqual(len(wire), 3600)
        self.assertEqual([e.source_lines for e in m.trace()], [48, 48, 48, 36, 0])
        self.assertEqual(m.trace()[0].source, m.trace()[1].source)
        self.assertEqual(json.loads(m.call('list', {}))['truncated'], 0)
        self.assertEqual(json.loads(m.call('search', {'query': 'no matches'}))['truncated'], 0)

    def test_exact_utf8_reply_and_session_byte_caps(self):
        overhead = len(read(session(b'\n')))
        # UTF-8 and escaped quotes both cost two wire bytes each.
        prefix = 'é"'.encode()
        long = prefix + b'x' * (3600 - overhead - 4)
        for last_size in (1200, 1180):
            with self.subTest(last_size=last_size):
                short = b'y' * (last_size - overhead)
                m = session(b'\n'.join((long, short)))
                kept = [read(m, 1, 2), read(m), m.call('search', {'query': 'é'}), read(m, 2, 2)]
                self.assertEqual([len(w) for w in kept], [3600, 3600, 3600, last_size])
                self.assertEqual(json.loads(kept[0])['truncated'], 1)
                self.assertEqual(json.loads(kept[2])['truncated'], 0)
                self.assertEqual(sum(e.reply_bytes for e in m.trace()), 10800 + last_size)
                with self.assertRaisesRegex(Stopped, 'reply_budget'):
                    read(m)
                self.assertEqual(m.trace()[-1].reply_bytes, 0)
        for op in ('read', 'search'):
            m = session(long + b'!')
            wire = read(m) if op == 'read' else m.call('search', {'query': 'é'})
            self.assertEqual(wire, b'{"results":[],"truncated":1}')
            self.assertEqual(m.trace()[-1].source, ())

    def test_shared_byte_policy_for_metadata_list_and_errors(self):
        paths = [f'src/{n:03d}-' + 'p' * 200 for n in range(60)]
        records = [dict(ROW, path=p) for p in paths]
        m = Mediator(paths, dict.fromkeys(paths, b'one\ntwo'), index=records)
        for operation, args in [('structure', {'query': 'Sample'}), ('list', {}),
                                ('structure', {'query': 'Sample'}), ('list', {})]:
            wire = m.call(operation, args)
            reply = json.loads(wire)
            self.assertEqual(reply['truncated'], 1)
            self.assertGreater(len(reply['results']), 0)
            self.assertEqual(m.trace()[-1].source_lines, 0)
            self.assertEqual(len(wire), m.trace()[-1].reply_bytes)
            self.assertLessEqual(len(wire), 3600)
        while True:
            try:
                m.call('read', {})
            except Stopped as exc:
                self.assertEqual(str(exc), 'reply_budget')
                break
        self.assertLessEqual(sum(e.reply_bytes for e in m.trace()), 12000)
        self.assertLess(12000 - sum(e.reply_bytes for e in m.trace()),
                        len(b'{"error":"invalid_request"}'))

    def test_deadline_at_entry_and_before_return(self):
        for samples in [(0, 120, 120), (0, 119, 119, 120, 120)]:
            with self.subTest(samples=samples):
                m = session(clock=iter(samples).__next__)
                with self.assertRaisesRegex(Stopped, 'deadline'):
                    read(m)
                self.assertEqual(sum(e.reply_bytes for e in m.trace()), 0)
                self.assertFalse(any(e.source for e in m.trace()))
                with self.assertRaisesRegex(Stopped, 'deadline'):
                    m.finish(b'{}')
        m = session(clock=iter((0, 119, 120)).__next__)
        with self.assertRaisesRegex(Stopped, 'deadline'):
            m.finish(b'{}')

    def test_finish_exact_bytes_and_one_shot(self):
        m = session()
        for _ in range(18):
            m.call('list', {})
        m.finish('é'.encode() * 2048)
        with self.assertRaisesRegex(Stopped, 'finished'):
            m.call('list', {})
        with self.assertRaisesRegex(Stopped, 'finished'):
            m.finish(b'{}')
        with self.assertRaisesRegex(Stopped, 'answer_bytes'):
            session().finish('é'.encode() * 2048 + b'!')
        with self.assertRaisesRegex(Stopped, 'answer_utf8'):
            session().finish(b'\xff')

    def test_citation_visibility_and_structure_order(self):
        for order, expected in [('h12', (True, True)), ('12h', (True, False)),
                                ('1h2', (True, False)), ('h1', (False, False)),
                                ('h', (False, False)), ('12', (True, False))]:
            with self.subTest(order=order):
                m = session(index=[ROW])
                for op in order:
                    if op == 'h':
                        m.call('structure', {'query': 'Run'})
                    elif op == '1':
                        m.call('search', {'query': 'first'})
                    else:
                        read(m, 2, 2)
                self.assertEqual(m.citation_evidence('field', ANCHOR), (False, False))
                submit(m)
                self.assertEqual(m.citation_evidence('field', ANCHOR), expected)
                self.assertEqual(m.citation_evidence('unknown', ANCHOR), (False, False))

    def test_uncited_or_undelivered_coordinates_are_not_evidence(self):
        for cite in [(PATH, 2, 3), (OTHER, 1, 2), (PATH, 1, 20)]:
            m = session(b'x\n' * 20, index=[ROW])
            m.call('structure', {'query': 'Run'})
            read(m, 1, 2)
            submit(m, *cite)
            self.assertEqual(m.citation_evidence('field', ANCHOR), (False, False))
        m = session(b'first\n' + b'x' * 3600, index=[dict(ROW, start=2)])
        read(m, 1, 2)
        submit(m)
        self.assertEqual(m.citation_evidence('field', ANCHOR), (False, False))
        m = session(index=[dict(ROW, start=2)])
        m.call('structure', {'query': 'Run'})
        read(m, 1, 2)
        submit(m)
        self.assertEqual(m.citation_evidence('field', ANCHOR), (True, False))
        for bad in (b'[]', b'{"field":0,"field":1}', b'{"field":NaN}'):
            m = session()
            read(m, 1, 2)
            m.finish(bad)
            self.assertEqual(m.citation_evidence('field', ANCHOR), (False, False))


if __name__ == '__main__':
    unittest.main()

# EOF: "mediator_test.py"
