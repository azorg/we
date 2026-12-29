#!/usr/bin/env python3
# File: "run_abc.py"
"""Run QA-0109 with balanced A/B/C order and flexible source citations."""

import argparse
import json
import os
from pathlib import Path
import random
import re
import shutil
import subprocess
import tempfile

from run import SYSTEM, USAGE, digest, events, run

REV = '949e1bf0fa0236d24ffcf76b7902b6066f9090cf'
MODEL = 'backpc-q4/qwen4-35b-a3b'
HINT = ('For declarations or code structure, start with idx (sym for a known name, search for a topic). '
        'It indexes Go, Lua, Python, Bash and other supported languages. Verify the answer with read. '
        'For exact text, regexes or call expressions, use grep first. If idx misses, switch to grep.')
FORMAT = 'Give a concise answer with one repository-relative path:line citation. Do not edit anything.'
FLAGS = {'A': 'read,grep,find,ls', 'B': 'read,grep,find,ls,idx', 'C': 'read,grep,find,ls,idx'}


def grade(answer, task):
    lo, hi = task['lines']
    path = re.escape(task['file'])
    pattern = rf'(?<![\w/.-]){path}`?(?:\s*[:#]\s*L?|\s*[, (]+lines?\s+)(\d+)'
    return any(lo <= int(m.group(1)) <= hi for m in re.finditer(pattern, answer, re.I))


def fixture(repo, ws):
    manifest = []
    for entry in subprocess.check_output(['git', 'ls-tree', '-rz', REV], cwd=repo).split(b'\0'):
        if not entry:
            continue
        info, name = entry.decode().split('\t', 1)
        path = Path(name)
        if not info.startswith('100') or 'testdata' in path.parts:
            continue
        if path.suffix not in ('.go', '.lua', '.py', '.sh') and name not in ('go.mod', 'go.sum'):
            continue
        sha = info.split()[2]
        dest = ws / path
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(subprocess.check_output(['git', 'cat-file', 'blob', sha], cwd=repo))
        manifest.append(f'{sha}\t{name}')
    return '\n'.join(manifest) + '\n'


def save(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--bin', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--pilot', action='store_true')
    args = parser.parse_args()
    binary, out = args.bin.resolve(), args.out.resolve()
    out.mkdir(mode=0o700, parents=True, exist_ok=True)
    if any(out.iterdir()):
        parser.error('--out must be empty')
    here = Path(__file__).resolve().parent
    tasks_file = here / 'tasks-abc.json'
    tasks = json.loads(tasks_file.read_text())
    # The second block rotates conditions and reverses task traversal.
    perms = ['ABC', 'BCA', 'CAB', 'ACB', 'CBA', 'BAC']
    order = list(range(len(tasks)))
    random.Random(109).shuffle(order)
    schedule = ([(0, 1, 'ABC')] if args.pilot else
                [(b + 1, i, perms[(i + 2*b) % len(perms)])
                 for b in range(2) for i in (order if b == 0 else list(reversed(order)))])
    with tempfile.TemporaryDirectory(prefix='we-index-abc-') as tmp:
        root = Path(tmp)
        ws, store = root / 'work', root / 'cache'
        ws.mkdir()
        (out / 'fixture.tsv').write_text(fixture(here.parents[1], ws))
        env = dict(os.environ, WEIDX_CACHE=str(store), WE_IDX_ANALYZERS_DIR=str(root / 'no-analyzers'))
        base = [str(binary), 'run', '--model', MODEL, '--mode', 'json', '--no-session', '--no-mcp',
                '--no-extensions', '--no-skills', '--no-prompt-templates', '--no-context-files',
                '--thinking', 'off', '--offline', '--permission-mode', 'read-all', '--redaction-policy', 'mask',
                '--max-steps', '8', '--max-tokens', '1536']
        cmds = {v: base + ['--tools', t, '--system-prompt', SYSTEM + ('\n' + HINT if v == 'C' else '')]
                for v, t in FLAGS.items()}
        previews = {}
        for v, cmd in cmds.items():
            rc, _, stdout, stderr = run(cmd + ['--preview-request', 'Inspect a source file.'], ws, env)
            (out / f'preview-{v}.stderr').write_text(stderr)
            req = json.loads(stdout) if rc == 0 else {}
            actual = [x.get('name') or x.get('function', {}).get('name') for x in req.get('tools', [])]
            if set(actual) != set(FLAGS[v].split(',')) | {'agent'}:
                raise ValueError(f'Unexpected preview tools: {v}, {actual}')
            if (HINT in stdout.replace('\\n', '\n')) != (v == 'C'):
                raise ValueError(f'Unexpected system prompt: {v}')
            save(out / f'preview-{v}.json', req)
            previews[v] = actual
        rc, wall, stdout, stderr = run([str(binary), 'idx', 'build', '--json'], ws, env)
        (out / 'build.json').write_text(stdout)
        (out / 'build.stderr').write_text(stderr)
        if rc:
            raise RuntimeError('Index build failed')
        shutil.move(store, root / 'warm')
        save(out / 'meta.json', dict(rev=REV, model=MODEL, binary_sha256=digest(binary),
                                    runner_sha256=digest(Path(__file__)), tasks_sha256=digest(tasks_file),
                                    fixture_sha256=digest(out / 'fixture.tsv'), schedule=schedule,
                                    preview_tools=previews, build_s=wall, base=base[1:], hint=HINT))
        for block, i, variants in schedule:
            t = tasks[i]
            for v in variants:
                if store.exists():
                    shutil.rmtree(store)
                if v != 'A':
                    shutil.copytree(root / 'warm', store)
                label = f'{block}-{t["id"]}-{v}'
                rc, wall, stdout, stderr = run(cmds[v] + [t['prompt'] + '\n\n' + FORMAT], ws, env, timeout=100)
                (out / f'{label}.jsonl').write_text(stdout)
                (out / f'{label}.stderr').write_text(stderr)
                ev = events(stdout)
                usage = next((e for e in reversed(ev) if e.get('type') == 'usage'), {})
                answer = next((e['text'] for e in reversed(ev) if e.get('type') == 'done'), '')
                calls = [e['tool'] for e in ev if e.get('type') == 'tool_call']
                trace = [dict(tool=e['tool'], ms=e['duration_ms'], bytes=len(e['output'].encode()),
                              error=e['is_error']) for e in ev if e.get('type') == 'tool_result']
                row = dict(block=block, task=t['id'], group=t['group'], arm=v, rc=rc, wall_s=wall,
                           correct=rc == 0 and grade(answer, t), calls=calls, trace=trace, answer=answer,
                           thinking=any(e.get('kind') == 'thinking' for e in ev),
                           db_present=any(store.rglob('*.db')))
                row.update({key: usage.get(key) for key in USAGE})
                with (out / 'runs.jsonl').open('a') as f:
                    f.write(json.dumps(row, ensure_ascii=False) + '\n')
                print(label, rc, round(wall, 2), row['correct'], calls, flush=True)


if __name__ == '__main__':
    main()

# EOF: "run_abc.py"
