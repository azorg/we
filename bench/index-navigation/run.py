#!/usr/bin/env python3
# File: "run.py"
"""Run the frozen paired navigation experiment (QA-0108)."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

REV = "a6d2d25becf29ef8537b67d30a667e329cac2254"
MODEL = "backpc-q4/qwen4-35b-a3b"
SYSTEM = "You are a read-only code navigation assistant. Inspect source using the available tools. Do not delegate to subagents."
FORMAT = ('Answer with a JSON object keyed by the requested field names, each value an object '
          'with string fields value and path and an integer field line. Use only repository-relative '
          'paths and cite a source line supporting each fact. Do not edit anything.')
USAGE = ('input_tokens', 'output_tokens', 'total_tokens', 'request_bytes', 'response_bytes')


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def run(cmd, cwd, env, timeout=120):
    start = time.monotonic()
    try:
        p = subprocess.run(cmd, cwd=cwd, env=env, text=True, capture_output=True, timeout=timeout)
        return p.returncode, time.monotonic() - start, p.stdout, p.stderr
    except subprocess.TimeoutExpired as exc:
        return 124, time.monotonic() - start, (exc.stdout or b'').decode(errors='replace'), (exc.stderr or b'').decode(errors='replace')


def events(out):
    records = []
    for line in out.splitlines():
        try:
            records.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    return [x for x in records if isinstance(x, dict)]


def parse_answer(text):
    text = text.strip()
    if text.startswith('```') and text.endswith('```') and '\n' in text:
        text = text.split('\n', 1)[1][:-3].strip()
    try:
        value = json.loads(text)
    except json.JSONDecodeError:
        return {}
    return value if isinstance(value, dict) else {}


def grade(text, key):
    answer = parse_answer(text)
    points = {}
    for k, (value, path, lo, hi) in key.items():
        a = answer.get(k)
        points[k] = (isinstance(a, dict) and str(a.get('value', '')).casefold() == value.casefold()
                     and a.get('path') == path and type(a.get('line')) is int and lo <= a['line'] <= hi)
    return points


def create_fixture(repo, ws):
    files = subprocess.check_output(['git', 'ls-tree', '-rz', REV], cwd=repo)
    selected = []
    for entry in files.split(b'\0'):
        if not entry:
            continue
        info, name = entry.decode().split('\t', 1)
        p = Path(name)
        if info.startswith('100') and 'testdata' not in p.parts and (p.suffix in ('.go', '.lua') or name in ('go.mod', 'go.sum')):
            selected.append((p, info.split()[2]))
    inputs = bytearray()
    for path, sha in selected:
        dest = ws / path
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(subprocess.check_output(['git', 'cat-file', 'blob', sha], cwd=repo))
        inputs.extend(f'{sha}\t{path}\n'.encode())
    return bytes(inputs)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--bin', required=True, type=Path)
    parser.add_argument('--out', required=True, type=Path)
    args = parser.parse_args()
    binary = args.bin.resolve()
    out = args.out.resolve()
    out.mkdir(mode=0o700, parents=True, exist_ok=True)
    if any(out.iterdir()):
        parser.error('--out must be empty')
    here = Path(__file__).resolve().parent
    tasks = json.loads((here / 'tasks.json').read_text())
    repo = here.parents[1]
    order = [[1, 2, 3, 4], [4, 3, 2, 1], [2, 3, 4, 1], [4, 3, 2, 1]]
    with tempfile.TemporaryDirectory(prefix='we-index-ab-') as tmp:
        root = Path(tmp)
        ws = root / 'work'
        ws.mkdir()
        manifest = create_fixture(repo, ws)
        (out / 'fixture.tsv').write_bytes(manifest)
        env = dict(os.environ, WEIDX_CACHE=str(root / 'cache'), WE_IDX_ANALYZERS_DIR=str(root / 'no-analyzers'))
        base = [str(binary), 'run', '--model', MODEL, '--mode', 'json', '--no-session',
                '--no-mcp', '--no-extensions', '--no-skills', '--no-prompt-templates', '--no-context-files',
                '--thinking', 'off', '--offline', '--permission-mode', 'read-all', '--redaction-policy', 'mask',
                '--max-steps', '12', '--max-tokens', '2048', '--system-prompt', SYSTEM]
        flags = {'A': 'read,grep,find,ls', 'B': 'read,grep,find,ls,idx'}
        meta = dict(rev=REV, binary_sha256=digest(binary), model=MODEL, script_sha256=digest(Path(__file__)),
                    tasks_sha256=digest(here / 'tasks.json'), fixture_sha256=digest(out / 'fixture.tsv'),
                    fixture_files=len(manifest.splitlines()), argv=base[1:], tools=flags, order=order, format=FORMAT)
        for variant, tools in flags.items():
            rc, _, stdout, stderr = run(base + ['--tools', tools, '--preview-request', 'Inspect a source file.'], ws, env)
            (out / f'preview-{variant}.json').write_text(stdout)
            (out / f'preview-{variant}.stderr').write_text(stderr)
            req = json.loads(stdout) if rc == 0 else {}
            actual = [x.get('name') or x.get('function', {}).get('name') for x in req.get('tools', [])]
            if set(actual) != set(tools.split(',')) | {'agent'}:
                raise ValueError(f'Unexpected preview tool set {variant}: {actual} (rc={rc})')
        rc, wall, stdout, stderr = run([str(binary), 'idx', 'build', '--json'], ws, env)
        (out / 'index-build.json').write_text(stdout)
        (out / 'index-build.stderr').write_text(stderr)
        meta.update(index_build_wall_s=wall, index_build_rc=rc)
        (out / 'meta.json').write_text(json.dumps(meta, indent=2) + '\n')
        if rc:
            raise RuntimeError('Warm index build failed')
        store = root / 'cache'
        shutil.move(store, root / 'warm')
        for rep, ids in enumerate(order, 1):
            for i in ids:
                task = tasks[i-1]
                for variant in ('AB' if (rep+i) % 2 == 0 else 'BA'):
                    if store.exists():
                        shutil.rmtree(store)
                    if rep <= 3 and variant == 'B':
                        shutil.copytree(root / 'warm', store)
                    label = f'{rep}-{task["id"]}-{variant}'
                    rc, wall, stdout, stderr = run(base + ['--tools', flags[variant], task['prompt'] + '\n\n' + FORMAT], ws, env)
                    (out / f'{label}.jsonl').write_text(stdout)
                    (out / f'{label}.stderr').write_text(stderr)
                    ev = events(stdout)
                    usage = next((e for e in reversed(ev) if e.get('type') == 'usage'), {})
                    tool_calls = [e.get('tool', e.get('name')) for e in ev if e.get('type') == 'tool_call']
                    text = next((e.get('text', '') for e in reversed(ev) if e.get('type') == 'done'), '')
                    facts = grade(text, task['key'])
                    row = dict(rep=rep, task=task['id'], variant=variant, rc=rc, wall_s=wall, calls=tool_calls,
                               facts=facts, correct=rc == 0 and all(facts.values()),
                               db_present=any(store.rglob('*.db')))
                    row.update({k: usage.get(k) for k in USAGE})
                    with (out / 'runs.jsonl').open('a') as file:
                        file.write(json.dumps(row) + '\n')
                    print(label, rc, round(wall, 2), row['correct'], tool_calls, flush=True)


if __name__ == '__main__':
    main()

# EOF: "run.py"
