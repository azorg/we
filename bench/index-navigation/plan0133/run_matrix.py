#!/usr/bin/env python3
# File: "run_matrix.py"
"""Build and exercise the shipped index providers through the production CLI."""

import argparse
from collections import Counter
from dataclasses import replace
import hashlib
import io
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import tarfile
import tempfile

from fixtures import Fixture, TEMPLATES

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]
REVISION = 'f9e32101ae2a3a5f974c7b8bbb9568c991f15c55'
PROTOCOL = '2024-11-05'
TOOLS = {'search', 'symbol', 'refs', 'file', 'map', 'docs', 'stats'}
MARKER = '...[truncated]'


def digest(data):
    return hashlib.sha256(data).hexdigest()


def spawn(argv, cwd, env, stdin=b'', timeout=90):
    return subprocess.run(argv, cwd=cwd, env=env, input=stdin, capture_output=True, timeout=timeout)


def output(proc, label):
    if proc.returncode:
        raise RuntimeError(f'{label}: exit {proc.returncode}, stderr bytes={len(proc.stderr)}')
    return proc.stdout


def parse_json(raw):
    try:
        return json.loads(raw)
    except (ValueError, UnicodeError):
        return None


def manifest_map(raw, package):
    # Strictly read the shipped inline-flow-list subset; fail on unfamiliar YAML instead
    # of dropping new mappings. The release pack/install path also validates each manifest.
    mat = re.search(r'^provides:\n  index:\n    id: ([a-z][a-z0-9-]*)\n'
                    r'    contract: 1\n    languages:\n((?:      [^\n]+\n)+)'
                    r'    kinds: \[[a-z, ]+\]\n    actions: \[build, query, status\]\n',
                    raw.decode(), re.M)
    if not mat or package != f'index-{mat[1]}':
        raise ValueError('Unrecognized index manifest layout')
    mapping = {}
    for line in mat[2].splitlines():
        entry = re.fullmatch(r'      ([a-z][a-z0-9-]*): \[(.+)\]', line)
        if entry is None or entry[1] in mapping:
            raise ValueError('Invalid or duplicate language line')
        extensions = [token.strip() for token in entry[2].split(',')]
        if not all(re.fullmatch(r'(?:[a-z][a-z0-9+]*|"[0-9]+")', token) for token in extensions):
            raise ValueError('Unrecognized suffix')
        mapping[entry[1]] = [token.strip('"') for token in extensions]
    return mat[1], mapping


def row(record):
    return tuple(record.get(key) for key in ('path', 'language', 'provider', 'kind', 'name', 'start', 'end'))


def text_lines(action, records, truncated=False, owners=False):
    lines = []
    for rec in records:
        loc = (f"{rec['path']}:{rec['line']}" if action == 'refs' else
               f"{rec['path']}:{rec['start']}-{rec['end']}")
        if owners and action in {'search', 'sym', 'file'} and rec.get('owner'):
            loc += ' owner=' + json.dumps(rec['owner'], ensure_ascii=False)
        lines.append(loc)
    return (lines or ['no matches']) + ([MARKER] if truncated else [])


class Matrix:
    def __init__(self, tmp, evidence):
        self.tmp, self.evidence = tmp, evidence
        self.results = evidence['checks']
        self.root, self.binary = tmp / 'work', tmp / 'bin' / 'we'
        self.home, self.agent, self.store = (tmp / n for n in ('home', 'agent', 'store'))
        for path in (self.root, self.home, self.binary.parent, tmp / 'runtime-tmp'):
            path.mkdir()
        self.env = dict(PATH=os.defpath, LC_ALL='C.UTF-8', TZ='UTC', HOME=str(self.home),
                        TMPDIR=str(tmp / 'runtime-tmp'), WE_AGENT_DIR=str(self.agent), WE_OFFLINE='1',
                        WE_MANAGED_POLICY=str(self.home / 'managed.yaml'), WEIDX_STORE_DIR=str(self.store),
                        WEIDX_QUOTA_MB='128', GIT_CONFIG_NOSYSTEM='1', GIT_NO_LAZY_FETCH='1',
                        **{f'XDG_{key}_HOME': str(self.home / key.lower())
                           for key in ('CONFIG', 'DATA', 'CACHE', 'STATE')})
        self.files = {}
        self.names = set()
        self.mcp_cases = []

    def git(self, *args):
        return output(spawn(['git', '--no-replace-objects', *args], REPO, self.env), 'git')

    def prepare(self, args):
        rev = self.git('rev-parse', '--verify', args.revision + '^{commit}').decode().strip()
        self.evidence['revision'] = rev
        tracked = self.git('ls-tree', '-r', '--name-only', rev, 'extensions').decode().splitlines()
        manifests = [p for p in tracked if re.fullmatch(r'extensions/index-[\w-]+/manifest.yaml', p)]
        if len(manifests) != 10:
            raise ValueError('Expected ten shipped index extension manifests')
        dirs = [str(Path(p).parent) for p in manifests]
        src = self.tmp / 'src'
        src.mkdir()
        paths = ('cmd', 'internal', 'pkg', 'version', 'redact', 'VERSION.txt', 'go.mod', 'go.sum', *dirs)
        with tarfile.open(fileobj=io.BytesIO(self.git('archive', rev, *paths)), mode='r:') as archive:
            archive.extractall(src, filter='data')
        go = str(args.go.resolve())
        build_env = dict(self.env, GOENV='off', GOWORK='off', GOTOOLCHAIN='local',
                         GOPROXY='off', GOSUMDB='off', CGO_ENABLED='0',
                         GOCACHE=str(args.go_cache.resolve()), GOMODCACHE=str(args.module_cache.resolve()))
        ver = (src / 'VERSION.txt').read_text().strip()
        flags = f'-s -w -X github.com/azorg/we/version.Version={ver} -X github.com/azorg/we/version.GitHash={rev[:7]}'
        output(spawn([go, 'build', '-trimpath', '-mod=readonly', '-buildvcs=false', '-ldflags', flags,
                      '-o', self.binary, './cmd/we'], src, build_env, timeout=300), 'production build')
        self.evidence.update(binary_sha256=digest(self.binary.read_bytes()), version=ver,
                             go=output(spawn([go, 'version'], src, build_env), 'go version').decode().strip())
        providers = self.evidence['providers']
        for directory, manifest in zip(dirs, manifests):
            package_dir = src / directory
            package = package_dir.name
            provider, mapping = manifest_map((src / manifest).read_bytes(), package)
            hashes = {f.name: digest(f.read_bytes()) for f in sorted(package_dir.iterdir()) if f.is_file()}
            pack = self.tmp / f'{package}.we-pack'
            self.require_cli(f'{package}.pack', 'ext', 'pack', package_dir, pack)
            self.require_cli(f'{package}.install', 'ext', 'install', pack, '--yes')
            installed = self.agent / 'ext' / package
            runtime_files = ('manifest.yaml', 'main.lua', 'store.lua')
            self.check(f'{package}.installed-bytes', all((installed / name).is_file() and
                       digest((installed / name).read_bytes()) == hashes[name] for name in runtime_files))
            providers[provider] = dict(package=package, languages=mapping, runtime_sha256={
                name: hashes[name] for name in runtime_files})
        listed = parse_json(self.require_cli('ext.list', 'ext', 'list', '--json').stdout)
        self.check('ext.list.exact', isinstance(listed, list) and
                   {item['name'] for item in listed if item.get('valid') and item.get('runtime') == 'lua'} ==
                   {p['package'] for p in providers.values()} and len(listed) == len(providers))
        self.cases = [Fixture(provider, lang, suffix) for provider, info in providers.items()
                      for lang, suffixes in info['languages'].items() for suffix in suffixes]
        if (Counter(c.language for c in self.cases).keys() != TEMPLATES.keys() or
                len({c.suffix for c in self.cases}) != len(self.cases)):
            raise ValueError('Fixture templates do not cover the manifest or suffixes overlap')
        self.src = src

    def check(self, label, ok, **details):
        self.results.append(dict(id=label, status='PASS' if ok else 'FAIL', **details))
        return ok

    def store_files(self):
        known = self.evidence['providers']
        return [{'provider': p.stem if p.stem in known else '<other>', 'bytes': p.stat().st_size,
                 'mode': oct(p.stat().st_mode & 0o777)} for p in sorted(self.store.rglob('*.sqlite'))]

    def cli(self, *argv, stdin=b''):
        return spawn([self.binary, *argv], self.root, self.env, stdin)

    def require_cli(self, label, *argv):
        p = self.cli(*argv)
        if not self.check(label, p.returncode == 0 and not p.stderr, rc=p.returncode, stderr_bytes=len(p.stderr)):
            raise RuntimeError(f'{label}: setup command failed')
        return p

    def idx(self, *args, mode='json'):
        return self.cli('idx', *args, '--root', self.root, *(['--json'] if mode == 'json' else []))

    def put(self, path, data):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)
        self.files[path] = len(data.decode().splitlines())
        return target

    def write_case(self, case, new=False):
        self.names.update((case.name(new), case.anchor(new)[4]))
        return self.put(case.path, case.source(new).encode())

    def safe_rows(self, records):
        # Fixed fields only: no arbitrary strings, absolute paths, diagnostics or raw stdout.
        providers = self.evidence['providers']
        fields = (self.files, TEMPLATES, providers,
                  {k for k in ('doc', 'section', 'ref', 'func', 'class', 'macro', 'package',
                               'interface', 'object', 'enum', 'property', 'typealias', 'const', 'method',
                               'type', 'var', 'import', 'source', 'prototype', 'typedef', 'struct',
                               'namespace', 'record', 'delegate', 'arrow', 'union', 'module', 'trait')}, self.names)
        return [[value if value is None or (isinstance(value, str) and value in allowed) else '<other>'
                 for value, allowed in zip(row(rec)[:5], fields)] +
                [value if type(value) is int else None for value in row(rec)[5:]] for rec in records[:12]]

    def valid_rows(self, records):
        return all(r.get('path') in self.files and r.get('provider') in self.evidence['providers'] and
                   r.get('language') in TEMPLATES and r.get('kind') and r.get('name') and
                   r.get('status', 'complete') == 'complete' and not r.get('truncated') and
                   type(r.get('start')) is int and type(r.get('end')) is int and
                   1 <= r['start'] <= r['end'] <= self.files[r['path']] for r in records)

    def summary(self, label, action, counts, states=None, flags=()):
        p = self.idx(action, *flags)
        j = parse_json(p.stdout)
        j = j if isinstance(j, dict) else {}
        providers = j.get('providers') or []
        expected_rc = int(action == 'check' and states is not None and set(states.values()) != {'fresh'})
        actual_counts = {x['id']: x.get('files', 0) for x in providers}
        actual_states = {x['id']: x.get('state') for x in providers}
        known = self.evidence['providers']
        counters = [{key: x[key] for key in ('files', 'records', 'db-bytes') if type(x.get(key)) is int} |
                    {'id': x['id'] if x['id'] in known else '<other>',
                     'state': x.get('state') if x.get('state') in (None, 'missing', 'stale', 'fresh') else '<other>',
                     'status': x.get('status') if x.get('status') in ('complete', 'partial', 'error') else '<other>'}
                    for x in providers]
        ok = (p.returncode == expected_rc and not p.stderr and j.get('root') == str(self.root) and
              j.get('action') == action and j.get('contract-version') == 1 and not j.get('partial') and
              bool(j.get('stale')) == bool(expected_rc) and len(providers) == len(counts) and
              all(x.get('status') == 'complete' for x in providers) and actual_counts == counts and
              (states is None or actual_states == states) and
              all(j.get(k) == sum(x.get(k, 0) for x in providers) for k in ('files', 'records', 'db-bytes')))
        self.check(label, ok, rc=p.returncode, stderr_bytes=len(p.stderr), providers=counters,
                   expected_files=counts, expected_states=states)

    def query(self, label, action, arg, *, anchor=None, exact=None, count=None, limit=None,
              truncated=False, flags=(), mcp_args=None, plain=False, same_file=None):
        limit_flags = ('--limit', str(limit)) if limit is not None else ()
        p = self.idx(action, arg, *flags, *limit_flags)
        j = parse_json(p.stdout)
        j = j if isinstance(j, dict) else {}
        recs = j.get('records') or []
        rows = list(map(row, recs))
        want_count = len(exact) if exact is not None else count
        valid = self.valid_rows(recs) and len(set(rows)) == len(rows) and (action != 'refs' or
                all(r.get('line') == r['start'] == r['end'] for r in recs))
        rc = int(want_count == 0)
        ok = (p.returncode == rc and not p.stderr and j.get('status') == 'complete' and
              j.get('truncated') is truncated and valid and
              (want_count is None or len(rows) == want_count) and
              (exact is None or rows == exact) and (anchor is None or anchor in rows) and
              (same_file is None or all(r['path'] == same_file for r in recs)))
        self.check(label + '.json', ok, rc=p.returncode, stderr_bytes=len(p.stderr), records=len(rows),
                   truncated=j.get('truncated') if isinstance(j.get('truncated'), bool) else None,
                   reply_status=j.get('status') if j.get('status') in ('complete', 'partial', 'error') else None,
                   sample=self.safe_rows(recs), expected_count=want_count, expected_anchor=anchor,
                   expected_truncated=truncated)
        if plain:
            t = self.idx(action, arg, *flags, *limit_flags, mode='text')
            expected = text_lines(action, recs, truncated) if valid else []
            self.check(label + '.cli', ok and t.returncode == rc and not t.stderr and
                       t.stdout.decode('utf-8', errors='replace').splitlines() == expected,
                       rc=t.returncode, stderr_bytes=len(t.stderr), lines=len(t.stdout.splitlines()))
        if mcp_args is not None:
            tool = 'symbol' if action == 'sym' else action
            if limit is not None:
                mcp_args = dict(mcp_args, limit=limit)
            self.mcp_cases.append((label, tool, mcp_args, ok,
                                   text_lines(action, recs, truncated, owners=True) if valid else [], None, False))
        return rows

    def mcp(self, label):
        if not self.mcp_cases:
            return
        requests = [dict(id=1, method='initialize', params=dict(protocolVersion=PROTOCOL,
                    capabilities={}, clientInfo=dict(name='plan0133', version='1'))),
                    dict(method='notifications/initialized'), dict(id=2, method='tools/list')]
        requests.extend(dict(id=i, method='tools/call', params=dict(name=tool, arguments=args))
                        for i, (_, tool, args, _, _, _, _) in enumerate(self.mcp_cases, 3))
        data = b''.join(json.dumps(dict(req, jsonrpc='2.0')).encode() + b'\n' for req in requests)
        p = self.cli('idx', 'mcp', '--root', self.root, stdin=data)
        envelopes = [parse_json(line) for line in p.stdout.splitlines()]
        protocol_ok = (p.returncode == 0 and not p.stderr and len(envelopes) == len(self.mcp_cases) + 2 and
                       all(isinstance(e, dict) and e.get('jsonrpc') == '2.0' and e.get('id') == i and
                           isinstance(e.get('result'), dict) and 'error' not in e
                           for i, e in enumerate(envelopes, 1)))
        results = [e['result'] for e in envelopes] if protocol_ok else []
        self.check(label + '.mcp.protocol', protocol_ok and results[0].get('protocolVersion') == PROTOCOL and
                   results[0].get('serverInfo', {}).get('name') == 'we-idx' and
                   {tool['name'] for tool in results[1].get('tools', [])} == TOOLS,
                   rc=p.returncode, stderr_bytes=len(p.stderr), responses=len(envelopes), calls=len(self.mcp_cases))
        for i, (case, _, _, cli_ok, expected, prefix, is_error) in enumerate(self.mcp_cases, 2):
            result = results[i] if protocol_ok else {}
            content = result.get('content') or []
            text = content[0].get('text') if len(content) == 1 and content[0].get('type') == 'text' else None
            lines = text.splitlines() if isinstance(text, str) else []
            self.check(case + '.mcp', protocol_ok and cli_ok and result.get('isError') is is_error and
                       (lines == expected if prefix is None else bool(lines and lines[0].startswith(prefix))),
                       is_error=result.get('isError') if isinstance(result.get('isError'), bool) else None,
                       lines=len(lines), markers=lines.count(MARKER), expected_lines=len(expected))
        self.mcp_cases.clear()

    def export(self, label, providers, limit, truncated=False):
        p = self.idx('export', '--limit', str(limit))
        j = parse_json(p.stdout)
        j = j if isinstance(j, dict) else {}
        exported = j.get('providers') or []
        records = {e['id']: e.get('items') or [] for e in exported}
        ok = (p.returncode == 0 and not p.stderr and j.get('root') == str(self.root) and
              j.get('schema-version') == 1 and j.get('partial') is False and
              bool(j.get('truncated')) == truncated and len(exported) == len(providers) and
              set(records) == set(providers) and
              all(e.get('status') == 'complete' and bool(e.get('truncated')) == truncated and
                  self.valid_rows(records[e['id']]) and
                  all(r['provider'] == e['id'] and r['kind'] != 'ref' for r in records[e['id']]) and
                  (len(records[e['id']]) == limit if truncated else len(records[e['id']]) <= limit)
                  for e in exported))
        self.check(label, ok, rc=p.returncode, stderr_bytes=len(p.stderr),
                   truncated=j.get('truncated') if isinstance(j.get('truncated'), bool) else None,
                   records={k: len(records.get(k, [])) for k in providers})
        return {k: list(map(row, records.get(k, []))) for k in providers}

    def corpus(self):
        labels = {}
        for provider, info in self.evidence['providers'].items():
            directory = self.src / 'internal/cmd/testdata' / info['package']
            table = directory / 'expected.tsv'
            expected = {}
            for line in table.read_text().splitlines():
                if not line or line.startswith('#'):
                    continue
                path, kind, name, lo, hi = line.split('\t')
                actual = 'corpus/' + provider + '/' + Path(path).name
                suffix = Path(path).suffix[1:]
                lang = next(lang for lang, suffixes in info['languages'].items() if suffix in suffixes)
                expected.setdefault(actual, []).append((actual, lang, provider, kind, name, int(lo), int(hi)))
                self.names.add(name)
            if not expected:
                raise ValueError('Empty checked-in corpus oracle')
            complete = {p.name for p in directory.glob('Comments.*')} | {Path(path).name for path in expected}
            for filename in sorted(complete):
                path = f'corpus/{provider}/{filename}'
                source = (directory / filename).read_bytes()
                self.put(path, source)
                labels[path] = dict(provider=provider, sha256=digest(source), anchors=expected.get(path, []))
        self.evidence['repository_corpus'] = labels
        return labels

    def run(self):
        cases = self.cases
        providers = self.evidence['providers']
        zero = dict.fromkeys(providers, 0)
        self.evidence['applicability'] = {
            'doc_symbol': 'documented empty CLI (exit 1) and successful empty MCP result',
            'mcp_build_check_export': 'N/A: not advertised by tools/list',
            'language_filter': 'selects the provider, not an intra-provider record filter',
            'cold.no-store': 'side-effect probe: provider status says without writing; empty files do not imply an indexed snapshot',
        }
        self.evidence['fixtures'] = {}
        for c in cases:
            self.write_case(c)
            self.evidence['fixtures'][c.path] = dict(provider=c.provider, language=c.language, suffix=c.suffix,
                anchor=c.anchor(), refs=c.refs(), sha256=digest(c.source().encode()))
        corpus = self.corpus()
        self.evidence['coverage'] = dict(providers=len(providers), languages=len({c.language for c in cases}),
                                         suffixes=len(cases), complete_repository_files=len(corpus))
        counts = dict(Counter(c.provider for c in cases) + Counter(x['provider'] for x in corpus.values()))
        empty = self.store_files()
        self.summary('cold.check', 'check', zero, dict.fromkeys(providers, 'missing'))
        after_check = self.store_files()
        self.summary('cold.stats', 'stats', zero, dict.fromkeys(providers, 'missing'))
        after_stats = self.store_files()
        saved_store = self.store
        self.store = self.tmp / 'cold-stats-store'
        saved_env = self.env['WEIDX_STORE_DIR']
        self.env['WEIDX_STORE_DIR'] = str(self.store)
        try:
            self.summary('cold.stats-alone', 'stats', zero, dict.fromkeys(providers, 'missing'))
            stats_alone = self.store_files()
        finally:
            self.store = saved_store
            self.env['WEIDX_STORE_DIR'] = saved_env
        self.check('cold.no-store', not (empty or after_check or after_stats or stats_alone),
                   before=empty, after_check=after_check, after_stats=after_stats, stats_alone=stats_alone)
        self.summary('baseline.build', 'build', counts)
        fresh = dict.fromkeys(providers, 'fresh')
        self.summary('baseline.check', 'check', counts, fresh)
        self.summary('baseline.stats', 'stats', counts, fresh)
        stores = sorted(p.stem for p in self.store.rglob('*.sqlite'))
        self.check('baseline.private-stores', stores == sorted(providers) and
                   all(e['bytes'] > 0 and e['mode'] == '0o600' for e in self.store_files()), store_count=len(stores))
        self.package_map()
        exports = self.export('baseline.export', providers, 500)
        capped = self.export('cap.export', providers, 1, truncated=True)
        self.check('cap.export.prefix', all(capped[p] == exports[p][:1] for p in providers))
        for path, info in corpus.items():
            anchors = info['anchors']
            provider = info['provider']
            label = f'corpus.{provider}.{Path(path).name}'
            got = self.query(label + '.file', 'file', path, count=len(anchors), plain=True,
                             same_file=path, mcp_args={'path': path})
            self.check(label + '.oracle', Counter(got) == Counter(anchors), expected=anchors)
            self.check(label + '.export', Counter(r for r in exports[provider] if r[0] == path) == Counter(anchors))
        for c in cases:
            self.exercise(c, exports)
        for lang, provider in sorted({(c.language, c.provider) for c in cases}):
            self.summary(f'baseline.{lang}.stats', 'stats', {provider: counts[provider]}, {provider: 'fresh'},
                         ('--language', lang))
        self.mcp_cases.append(('baseline.stats', 'stats', {}, True, [],
                               f'stats: providers={len(providers)} files={sum(counts.values())} ', False))
        self.mcp('baseline')
        self.refresh(cases, counts, fresh)
        self.record_caps(cases)
        self.global_cap(cases)
        self.partial()

    def package_map(self):
        directory = 'sample/go/go'
        p = self.idx('map', directory, '--provider', 'go')
        plain = self.idx('map', directory, '--provider', 'go', mode='text')
        j = parse_json(p.stdout) or {}
        got = list(map(row, j.get('records') or []))
        want = [(directory, 'go', 'go', 'package', 'fixture', None, None)]
        self.check('baseline.go.map.json', p.returncode == 0 and not p.stderr and
                   j.get('status') == 'complete' and j.get('truncated') is False and got == want,
                   rc=p.returncode, records=len(got), expected=want)
        self.check('baseline.go.map.cli', plain.returncode == 0 and not plain.stderr and
                   plain.stdout.splitlines() == [directory.encode()], rc=plain.returncode)
        self.mcp_cases.append(('baseline.go.map', 'map', {'provider': 'go', 'filter': directory}, True,
                               [directory], None, False))

    def exercise(self, c, exports):
        label = f'{c.language}.{c.suffix}'
        arg = c.name()
        anchor = c.anchor()
        by_lang = ('--language', c.language)
        mlang = {'language': c.language}
        by_provider = ('--provider', c.provider)
        mp = {'provider': c.provider}
        doc = c.provider == 'docs'
        self.query(label + '.sym', 'sym', arg, **({'exact': []} if doc else {'exact': [anchor]}),
                   flags=by_lang, mcp_args=dict(mlang, name=arg), plain=True)
        file_rows = [anchor]
        if c.language == 'markdown':
            file_rows.append((*anchor[:3], 'section', *anchor[4:]))
        self.query(label + '.file', 'file', c.path, exact=file_rows, same_file=c.path,
                   mcp_args={'path': c.path}, plain=True)
        self.query(label + '.search', 'search', arg.lower(), exact=file_rows,
                   flags=('--path', c.path), mcp_args={'query': arg.lower(), 'path': c.path}, plain=True)
        refs = c.refs()
        for limit in (len(refs) + 1, len(refs), len(refs) - 1):
            self.query(f'{label}.refs.limit{limit}', 'refs', arg, exact=refs[:limit], limit=limit,
                       truncated=len(refs) > limit, flags=by_provider, mcp_args=dict(mp, name=arg), plain=True)
        if doc:
            self.query(label + '.docs', 'docs', c.path, exact=[anchor], flags=by_lang,
                       mcp_args=dict(mlang, filter=c.path), plain=True)
        self.check(label + '.export.anchor', anchor in exports[c.provider], expected=anchor)

    def refresh(self, cases, counts, fresh):
        for c in cases:
            file = self.root / c.path
            before = file.stat()
            self.write_case(c, new=True)
            os.utime(file, ns=(before.st_atime_ns, before.st_mtime_ns))
            after = file.stat()
            self.check(f'refresh.{c.language}.{c.suffix}.same-size-mtime',
                       (before.st_size, before.st_mtime_ns) == (after.st_size, after.st_mtime_ns))
        stale = dict.fromkeys(counts, 'stale')
        self.summary('refresh.stale.check', 'check', counts, stale)
        self.summary('refresh.stale.stats', 'stats', counts, stale)
        # Query first, before an explicit rebuild: the new content must already be visible.
        for c in cases:
            self.changed(c, 'refresh.edit')
        self.summary('refresh.edit.check', 'check', counts, fresh)
        self.mcp('refresh.edit')
        moved = [replace(c, renamed=True) for c in cases]
        for c, m in zip(cases, moved):
            (self.root / m.path).parent.mkdir(parents=True, exist_ok=True)
            (self.root / c.path).rename(self.root / m.path)
            self.files[m.path] = self.files.pop(c.path)
        self.summary('refresh.move.check-stale', 'check', counts, stale)
        self.summary('refresh.move.build', 'build', counts)
        self.summary('refresh.move.check-fresh', 'check', counts, fresh)
        for c, m in zip(cases, moved):
            self.changed(m, 'refresh.move')
            self.query(f'refresh.move.{c.language}.{c.suffix}.old-file', 'file', c.path, exact=[],
                       mcp_args={'path': c.path})
        self.mcp('refresh.move')
        for m in moved:
            (self.root / m.path).unlink()
            del self.files[m.path]
        self.summary('refresh.delete.check-stale', 'check', counts, stale)
        for m in moved:
            self.query(f'refresh.delete.{m.language}.{m.suffix}', 'file', m.path, exact=[], mcp_args={'path': m.path})
        corpus_counts = dict(Counter(x['provider'] for x in self.evidence['repository_corpus'].values()))
        self.summary('refresh.delete.check-fresh', 'check', corpus_counts, fresh)
        self.mcp('refresh.delete')
        for c in cases:
            self.write_case(replace(c, renamed=True), new=True)
        self.summary('refresh.add.check-stale', 'check', corpus_counts, stale)
        for m in moved:
            self.changed(m, 'refresh.add')
        self.summary('refresh.add.check-fresh', 'check', counts, fresh)
        self.mcp('refresh.add')

    def changed(self, case, stage):
        label = f'{stage}.{case.language}.{case.suffix}'
        action, param = ('search', 'query') if case.provider == 'docs' else ('sym', 'name')
        provider = {'provider': case.provider}
        flags = ('--provider', case.provider)
        self.query(label + '.new', action, case.name(True), anchor=case.anchor(True), flags=flags,
                   mcp_args={param: case.name(True), **provider})
        self.query(label + '.old', action, case.name(), exact=[], flags=flags,
                   mcp_args={param: case.name(), **provider})

    def record_caps(self, cases):
        # Shared lowercase substring selects precisely two valid fixture declarations/titles.
        controls = []
        for c in cases:
            token = f'MatrixPair{c.language.replace("-", "").title()}{c.suffix.replace("+", "Plus")}End'
            entries = []
            for tag in ('a', 'b'):
                rel = f'cap/{c.language}/{c.suffix}/{tag}.{c.suffix}'
                fixture_name = token + tag
                a = c.anchor()
                name = a[4].replace(c.name(), fixture_name)
                self.names.add(name)
                self.put(rel, c.source().replace(c.name(), fixture_name).encode())
                entries.append((rel, *a[1:4], name, *a[5:]))
            controls.append((c, token, entries))
        for c, token, entries in controls:
            for limit in (2, 1):
                flags = ('--language', c.language)
                label = f'cap.{c.language}.{c.suffix}.limit{limit}'
                mcp = {'language': c.language}
                expected = entries
                if c.language == 'markdown':
                    expected = [r for a in entries for r in (a, (*a[:3], 'section', *a[4:]))]
                # Markdown has two rows per file: probe exact 4 and overflow at 3.
                n = len(expected) if limit == 2 else len(expected) - 1
                self.query(label + '.search', 'search', token, exact=expected[:n], limit=n,
                           truncated=limit == 1, flags=flags, mcp_args=dict(mcp, query=token), plain=True)
                if c.provider != 'docs':
                    self.query(label + '.sym', 'sym', token, exact=entries[:limit], limit=limit,
                               truncated=limit == 1, flags=flags, mcp_args=dict(mcp, name=token), plain=True)
                else:
                    self.query(label + '.docs', 'docs', token, exact=entries[:limit], limit=limit,
                               truncated=limit == 1, flags=flags, mcp_args=dict(mcp, filter=token), plain=True)
                if c.language == 'markdown':
                    self.query(label + '.file', 'file', expected[0][0], exact=expected[:limit], limit=limit,
                               truncated=limit == 1, mcp_args={'path': expected[0][0]}, plain=True)
        self.mcp('cap.records')
        for _, _, entries in controls:
            for rel, *_ in entries:
                (self.root / rel).unlink()
                del self.files[rel]

    def global_cap(self, cases):
        token = 'MatrixCrossProviderCap'
        self.names.add(token)
        wanted = []
        for c in sorted((replace(c, renamed=True) for c in cases), key=lambda c: c.path):
            comment = {'bash': '# ', 'python': '# ', 'lua': '-- ', 'man': '.\\" ',
                       'markdown': '', 'txt': ''}.get(c.language, '// ')
            p = self.root / c.path
            current = p.read_text()
            lines = len(current.splitlines())
            self.put(c.path, (current + (comment + token + '\n') * 16).encode())
            wanted.extend((c.path, c.language, c.provider, 'ref', token, i, i)
                          for i in range(lines + 1, lines + 17))
        for label, limit, count in [('default', None, 200), ('max', 500, 500), ('over-max', 501, 500)]:
            self.query(f'cap.fanout.{label}', 'refs', token, exact=wanted[:count], limit=limit,
                       truncated=True, plain=True, mcp_args={'name': token})
        self.mcp('cap.fanout')

    def partial(self):
        self.evidence['partial_corpus'] = {}
        for provider, info in self.evidence['providers'].items():
            directory = self.src / 'internal/cmd/testdata' / info['package']
            source, = directory.glob('Open.*')
            suffix = '.go' if provider == 'go' else source.suffix
            rel = f'incomplete/{provider}/Open{suffix}'
            data = source.read_bytes()
            self.put(rel, data)
            self.evidence['partial_corpus'][rel] = digest(data)
            flags = ('--provider', provider)
            for action, arg in [('build', None), ('file', rel), ('sym', 'kept'), ('export', None)]:
                p = self.idx(action, *([arg] if arg else []), *flags)
                label = f'partial.{provider}.{action}'
                diagnostic = f'{provider}: partial'.encode() in p.stderr
                self.check(label + '.json', p.returncode == 1 and not p.stdout and diagnostic,
                           rc=p.returncode, stdout_bytes=len(p.stdout), provider_diagnostic=diagnostic)
                if action in ('file', 'sym'):
                    tool, key = ('file', 'path') if action == 'file' else ('symbol', 'name')
                    # Strip only the known CLI wrapper; compare the complete shared diagnostic.
                    first = p.stderr.decode('utf-8', errors='replace').strip()
                    message = first.removeprefix(f'we idx {action}: ')
                    self.mcp_cases.append((label, tool, {key: arg, 'provider': provider}, diagnostic,
                                           [message], None, True))
            self.names.add('kept')
            p = self.idx('refs', 'kept', *flags)
            j = parse_json(p.stdout) or {}
            recs = j.get('records') or []
            expected_lines = [i for i, line in enumerate(data.decode().splitlines(), 1) if 'kept' in line]
            hits = [r.get('line') for r in recs if r.get('path') == rel and r.get('provider') == provider]
            marked = f'{provider}: partial' in j.get('message', '')
            label = f'partial.{provider}.refs'
            self.check(label + '.json', p.returncode == 0 and not p.stderr and j.get('status') == 'partial' and
                       not j.get('truncated') and marked and hits == expected_lines, rc=p.returncode,
                       expected_lines=expected_lines, hits=hits, provider_diagnostic=marked)
            plain = self.idx('refs', 'kept', *flags, mode='text')
            lines = plain.stdout.decode('utf-8', errors='replace').splitlines()
            coords = text_lines('refs', recs)
            self.check(label + '.cli', plain.returncode == 0 and not plain.stderr and
                       lines[:len(coords)] == coords and
                       any(s.startswith(f'partial: {provider}: partial') for s in lines[len(coords):]),
                       rc=plain.returncode, lines=len(lines), records=len(recs))
            self.mcp_cases.append((label, 'refs', {'name': 'kept', 'provider': provider}, True, lines, None, False))
        self.mcp('partial')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--revision', default=REVISION)
    parser.add_argument('--go', type=Path, required=True, help='Absolute path to the pinned local Go toolchain')
    parser.add_argument('--go-cache', type=Path, required=True)
    parser.add_argument('--module-cache', type=Path, required=True, help='Prepopulated module cache (no downloads)')
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    os.umask(0o077)
    report = dict(schema=1, task='PLAN-0133', platform=[platform.system(), platform.machine()],
                  python=platform.python_version(), checks=[], providers={},
                  scripts_sha256={p.name: digest(p.read_bytes()) for p in (Path(__file__), HERE / 'fixtures.py')})
    with tempfile.TemporaryDirectory(prefix='we-plan0133-', dir='/tmp') as directory:
        matrix = Matrix(Path(directory), report)
        try:
            matrix.prepare(args)
            matrix.run()
        except (OSError, subprocess.TimeoutExpired, ValueError, RuntimeError) as exc:
            # No raw tool diagnostics, environment, or host paths in evidence.
            report['blocked'] = type(exc).__name__
            print(f'Matrix blocked: {type(exc).__name__}' +
                  (f': {exc}' if type(exc) in (ValueError, RuntimeError) else ''))
    report['summary'] = dict(Counter(c['status'] for c in report['checks']))
    report['unexpected_failures'] = [c['id'] for c in report['checks'] if c['status'] == 'FAIL']
    report['findings'] = ({'cold.no-store': {
        'observation': 'Cold check and standalone cold stats create empty private SQLite files for active providers.',
        'scope': 'The reported index remains missing with zero files and records; no snapshot is published.',
        'basis': 'Shipped provider status comments say without writing; REQ-IDX-002 does not forbid creating empty files.',
    }} if 'cold.no-store' in report['unexpected_failures'] else {})
    if len({c['id'] for c in report['checks']}) != len(report['checks']):
        raise RuntimeError('Duplicate check identifiers')
    # Compact each check onto one line to keep this evidence reviewable in git.
    checks = report.pop('checks')
    header = json.dumps(report, sort_keys=True, indent=2, ensure_ascii=True)
    args.out.write_text(header[:-2] + ',\n  "checks": [\n' + ',\n'.join(
        '    ' + json.dumps(c, sort_keys=True, ensure_ascii=True, separators=(',', ':')) for c in checks
    ) + '\n  ]\n}\n', encoding='utf-8')
    print(f"PLAN-0133: {report['summary']}, blocked={report.get('blocked', False)}")
    for failure in report['unexpected_failures']:
        print(f'FAIL {failure}')
    return int(bool(report['unexpected_failures'] or report.get('blocked')))


if __name__ == '__main__':
    raise SystemExit(main())

# EOF: "run_matrix.py"
