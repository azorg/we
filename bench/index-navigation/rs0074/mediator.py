# File: "mediator.py"

"""Offline RS-0074 tool boundary. Only call() replies go to the model."""

from dataclasses import dataclass
import json
from time import monotonic
from typing import Optional


TOOL_CALLS = 18
REPLY_BYTES_EACH = 3600
REPLY_BYTES_TOTAL = 12000
SOURCE_LINES_EACH = 48
SOURCE_LINES_TOTAL = 180
WALL_SECONDS = 120
ANSWER_BYTES = 4096
CITATION_LINES = 18

_TOOLS = ('list', 'search', 'read', 'structure')


class Stopped(Exception):
    """Terminal condition for the observer; never turn it into a tool reply."""


@dataclass(frozen=True)
class Event:
    operation: str
    request: Optional[tuple]
    source: tuple
    structure: tuple
    reply_bytes: int
    source_lines: int
    truncated: bool
    seconds: float
    result: str


def _path(value):
    return (type(value) is str and value.isprintable() and '\\' not in value and
            ':' not in value and all(p and not p.startswith('.') for p in value.split('/')))


def _wire(value):
    return json.dumps(value, ensure_ascii=False, separators=(',', ':'), allow_nan=False).encode('utf-8')


def _unique(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ValueError('Duplicate JSON key')
    return obj


def _non_json(_value):
    raise ValueError('Invalid JSON constant')


class Mediator:
    """Single-use, sequential session over a trusted task scope and UTF-8 files."""

    def __init__(self, scope, sources, *, index=None, clock=monotonic):
        paths = tuple(scope)
        if (not paths or not all(_path(p) for p in paths) or len(set(paths)) != len(paths) or
                type(sources) is not dict or sources.keys() != set(paths) or
                not all(type(data) is bytes for data in sources.values())):
            raise ValueError('Expected exactly the manifest paths and source bytes')
        self._sources = {}
        for path in sorted(paths):
            text = sources[path].decode('utf-8')
            rows = text.split('\n') if text else []
            self._sources[path] = tuple(rows[:-1] if text.endswith('\n') else rows)
        self._index = None if index is None else self._validate_index(index)
        self._events = []
        self._bytes = self._rows = 0
        self._answer = None
        self._closed = None
        self._clock = clock
        self._deadline = clock() + WALL_SECONDS

    def _span(self, path, start, end):
        return (type(path) is str and path in self._sources and
                type(start) is int and type(end) is int and
                1 <= start <= end <= len(self._sources[path]))

    def _validate_index(self, index):
        if type(index) not in (list, tuple):
            raise ValueError('Expected normalized index records')
        entries = set()
        for item in index:
            if type(item) is not dict or item.keys() != {'path', 'start', 'end', 'symbol'}:
                raise ValueError('Invalid index record shape')
            path, start, end, symbol = (item[k] for k in ('path', 'start', 'end', 'symbol'))
            if (not self._span(path, start, end) or type(symbol) is not str or
                    not 1 <= len(symbol) <= 256 or
                    not all(c.isalnum() or c in '_:.#<>' for c in symbol)):
                raise ValueError('Invalid index record')
            entries.add((path, start, end, symbol))
        return tuple(sorted(entries))

    def _stop(self, reason):
        self._closed = reason
        raise Stopped(reason)

    def _check_time(self, now):
        if now >= self._deadline:
            self._stop('deadline')

    def _request(self, operation, args):
        if type(args) is not dict or not all(type(k) is str for k in args):
            return None
        if operation == 'list':
            return () if not args else None
        if operation == 'read':
            if args.keys() == {'path', 'start', 'end'}:
                path, start, end = (args[k] for k in ('path', 'start', 'end'))
                if self._span(path, start, end):
                    return tuple(zip(('path', 'start', 'end'), (path, start, end)))
            return None
        if operation not in ('search', 'structure') or args.keys() not in ({'query'}, {'path', 'query'}):
            return None
        query = args['query']
        if type(query) is not str or not 1 <= len(query) <= REPLY_BYTES_EACH:
            return None
        try:
            if len(query.encode('utf-8')) > REPLY_BYTES_EACH:
                return None
        except UnicodeEncodeError:
            return None
        if 'path' not in args:
            return (('query', query),)
        path = args['path']
        if type(path) is str and path in self._sources:
            return (('path', path), ('query', query))
        return None

    def _results(self, operation, args):
        """Yield model data with separate, observer-only provenance."""
        path = args.get('path')
        if operation == 'list':
            for name in self._sources:
                yield {'path': name}, None, None
        elif operation == 'structure':
            for entry in self._index:
                self._check_time(self._clock())
                name, _, _, symbol = entry
                if (path is None or path == name) and args['query'] in symbol:
                    yield dict(zip(('path', 'start', 'end', 'symbol'), entry)), None, entry
        else:
            paths = (path,) if path is not None else self._sources
            for name in paths:
                rows = self._sources[name]
                for line in range(args.get('start', 1), args.get('end', len(rows)) + 1):
                    self._check_time(self._clock())
                    text = rows[line - 1]
                    if operation == 'read' or args['query'] in text:
                        yield {'path': name, 'line': line, 'text': text}, (name, line, line), None

    def call(self, operation, args):
        """Return the exact UTF-8 bytes to deliver, or raise Stopped without a reply."""
        if self._closed is not None:
            raise Stopped(self._closed)
        started = self._clock()
        if type(operation) is not str or operation not in _TOOLS:
            operation = 'unknown'
        request = None
        byte_cap = min(REPLY_BYTES_EACH, REPLY_BYTES_TOTAL - self._bytes)
        row_cap = min(SOURCE_LINES_EACH, SOURCE_LINES_TOTAL - self._rows)
        source, structure, results = [], [], []
        truncated = False
        status = 'ok'
        try:
            self._check_time(started)
            if len(self._events) == TOOL_CALLS:
                self._stop('call_limit')
            if operation == 'unknown' or (operation == 'structure' and self._index is None):
                status = 'unknown_tool'
            else:
                request = self._request(operation, args)
                if request is None:
                    status = 'invalid_request'
            if status == 'ok':
                reply = _wire({'results': results, 'truncated': 0})
                for data, raw, meta in self._results(operation, dict(request)):
                    if raw is not None and len(source) == row_cap:
                        truncated = True
                        break
                    candidate = _wire({'results': results + [data], 'truncated': 0})
                    if len(candidate) > byte_cap:
                        truncated = True
                        break
                    reply = candidate
                    results.append(data)
                    if raw is not None:
                        source.append(raw)
                    if meta is not None:
                        structure.append(meta)
                if truncated:
                    reply = _wire({'results': results, 'truncated': 1})
            else:
                reply = _wire({'error': status})
            ended = self._clock()
            self._check_time(ended)
            if len(reply) > byte_cap:
                self._stop('reply_budget')
        except Stopped as exc:
            self._events.append(Event(operation, request, (), (), 0, 0, False,
                                      self._clock() - started, str(exc)))
            raise
        self._bytes += len(reply)
        self._rows += len(source)
        self._events.append(Event(operation, request, tuple(source), tuple(structure), len(reply),
                                  len(source), truncated, ended - started, status))
        return reply

    def finish(self, answer):
        """Close the session with the exact UTF-8 answer bytes; grade separately."""
        if self._closed is not None:
            raise Stopped(self._closed)
        self._check_time(self._clock())
        if type(answer) is not bytes or len(answer) > ANSWER_BYTES:
            self._stop('answer_bytes')
        try:
            answer.decode('utf-8')
        except UnicodeDecodeError:
            self._stop('answer_utf8')
        self._check_time(self._clock())
        self._answer = answer
        self._closed = 'finished'

    def trace(self):
        """Return immutable observer-only events in call order."""
        return tuple(self._events)

    def citation_evidence(self, field, anchor):
        """Audit a grader-selected anchor against the submitted field's actual citation."""
        if self._answer is None or not self._span(*anchor):
            return False, False
        try:
            answer = json.loads(self._answer.decode('utf-8'), object_pairs_hook=_unique,
                                parse_constant=_non_json)
        except (ValueError, RecursionError):
            return False, False
        item = answer.get(field) if type(answer) is dict else None
        cite = item.get('cite') if type(item) is dict else None
        if type(cite) is not dict or cite.keys() != {'path', 'start', 'end'}:
            return False, False
        path, start, end = (cite[k] for k in ('path', 'start', 'end'))
        name, lo, hi = anchor
        if (not self._span(path, start, end) or end - start + 1 > CITATION_LINES or
                path != name or not start <= lo <= hi <= end):
            return False, False
        remaining = set(range(lo, hi + 1))
        first_read = None
        offered = None
        for i, event in enumerate(self._events):
            if offered is None and any(p == name and a <= lo <= hi <= b
                                       for p, a, b, _ in event.structure):
                offered = i
            for p, line, _ in event.source:
                if p == name and line in remaining:
                    if first_read is None:
                        first_read = i
                    remaining.remove(line)
            if not remaining:
                return True, offered is not None and offered < first_read
        return False, False


# EOF: "mediator.py"
