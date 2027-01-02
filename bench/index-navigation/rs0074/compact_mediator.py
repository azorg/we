# File: "compact_mediator.py"
"""Compact source replies for both arms; other replies keep their v2 encoding."""

import mediator as v2


LEGEND = ('Read/search results are grouped as [path, [[line, text], ...]]. '
          'Line numbers are 1-based. A truncated flag of 1 means more records were omitted.')


def encode(records, truncated=False):
    groups = []
    for row in records:
        if not groups or groups[-1][0] != row['path']:
            groups.append([row['path'], []])
        groups[-1][1].append([row['line'], row['text']])
    return v2._wire(dict(results=groups, truncated=int(truncated)))


def decode(reply):
    """Invert the compact source encoding for offline parity checks."""
    return [dict(path=path, line=line, text=text)
            for path, rows in reply['results'] for line, text in rows]


class Mediator(v2.Mediator):
    """Apply all v2 limits before sending whole compact source records."""

    def call(self, operation, args):
        if type(operation) is not str or operation not in ('read', 'search'):
            return super().call(operation, args)
        if self._closed is not None:
            raise v2.Stopped(self._closed)
        started = self._clock()
        byte_cap = min(v2.REPLY_BYTES_EACH, v2.REPLY_BYTES_TOTAL - self._bytes)
        row_cap = min(v2.SOURCE_LINES_EACH, v2.SOURCE_LINES_TOTAL - self._rows)
        request = None
        source, results = [], []
        truncated = False
        status = 'ok'
        try:
            self._check_time(started)
            if len(self._events) == v2.TOOL_CALLS:
                self._stop('call_limit')
            request = self._request(operation, args)
            if request is None:
                status = 'invalid_request'
                reply = v2._wire(dict(error=status))
            else:
                reply = encode([])
                for data, raw, _ in self._results(operation, dict(request)):
                    if len(source) == row_cap:
                        truncated = True
                        break
                    candidate = encode(results + [data])
                    if len(candidate) > byte_cap:
                        truncated = True
                        break
                    reply = candidate
                    results.append(data)
                    source.append(raw)
                if truncated:
                    reply = encode(results, True)
            ended = self._clock()
            self._check_time(ended)
            if len(reply) > byte_cap:
                self._stop('reply_budget')
        except v2.Stopped as error:
            self._events.append(v2.Event(operation, request, (), (), 0, 0, False,
                                         self._clock() - started, str(error)))
            raise
        self._bytes += len(reply)
        self._rows += len(source)
        self._events.append(v2.Event(operation, request, tuple(source), (), len(reply),
                                     len(source), truncated, ended - started, status))
        return reply

# EOF: "compact_mediator.py"
