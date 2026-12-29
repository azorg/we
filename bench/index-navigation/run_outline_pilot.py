#!/usr/bin/env python3
# File: "run_outline_ab.py"
"""Run the frozen QA-0110 file-outline experiment."""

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
from run_abc import MODEL, REV, fixture, save

FORMAT = ('List every file-level named function in {file}, including private/local definitions. '
          'Exclude nested functions, anonymous functions, variables and types. '
          'For each output one row `Name: START-END` (1-based, inclusive, from its declaration to '
          'its last code line; exclude leading comments and trailing blanks). '
          'For a one-line function repeat the line number. Do not edit anything.')
ROUTES = {
    'A': ('grep', 'Start with grep scoped to that exact file, using this declaration-prefix regex: {grep}. '
                  'Use read with targeted ranges when needed to confirm the end lines.'),
    'B': ('idx', 'Start with idx action=file and query set to that exact file. '
                 'Use read with targeted ranges when needed to confirm the line boundaries.'),
}
ROW = re.compile(r'(?m)^\s*(?:[-*]\s+|\d+[.)]\s+)?`?([A-Za-z_][A-Za-z_0-9]*)`?\s*[:|]\s*`?(\d+)\s*[-–—]\s*(\d+)`?\s*\|?\s*$')


def grade(answer, expected):
    rows = {name: [] for name in expected}
    extras = []
    for name, start, end in ROW.findall(answer):
        if name in rows:
            rows[name].append([int(start), int(end)])
        else:
            extras.append(name)
    names = sum(bool(spans) for spans in rows.values())
    exact = sum(spans == [expected[name]] for name, spans in rows.items())
    return dict(names=names, exact=exact, expected=len(expected), extras=extras, rows=rows,
                perfect=exact == len(expected) and not extras)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--bin', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--pilot', action='store_true')
    parser.add_argument('--model', default=MODEL)
    args = parser.parse_args()
    binary, out = args.bin.resolve(), args.out.resolve()
    out.mkdir(mode=0o700, parents=True, exist_ok=True)
    if any(out.iterdir()):
        parser.error('--out must be empty')
    here = Path(__file__).resolve().parent
    keys = here / 'tasks-outline.json'
    tasks = json.loads(keys.read_text())
    order = list(range(len(tasks)))
    random.Random(110).shuffle(order)
    schedule = [(0, 0, 'AB')] if args.pilot else [
        (block, i, 'AB' if (i + block) % 2 == 0 else 'BA')
        for block in (1, 2) for i in (order if block == 1 else reversed(order))]
    with tempfile.TemporaryDirectory(prefix='we-outline-ab-') as tmp:
        root = Path(tmp)
        ws, store = root / 'work', root / 'cache'
        ws.mkdir()
        (out / 'fixture.tsv').write_text(fixture(here.parents[1], ws))
        env = dict(os.environ, WEIDX_CACHE=str(store), WE_IDX_ANALYZERS_DIR=str(root / 'no-analyzers'))
        sizes = {task['id']: dict(bytes=(ws / task['file']).stat().st_size,
                                 lines=len((ws / task['file']).read_bytes().splitlines())) for task in tasks}
        base = [str(binary), 'run', '--model', args.model, '--mode', 'json', '--no-session', '--no-mcp',
                '--no-extensions', '--no-skills', '--no-prompt-templates', '--no-context-files',
                '--thinking', 'off', '--offline', '--permission-mode', 'read-all', '--redaction-policy', 'mask',
                '--max-steps', '8', '--max-tokens', '2048', '--system-prompt', SYSTEM]
        cmds = {arm: base + ['--tools', f'{route},read'] for arm, (route, _) in ROUTES.items()}
        preview_tools = {}
        for arm, cmd in cmds.items():
            rc, _, stdout, stderr = run(cmd + ['--preview-request', 'Inspect a source file.'], ws, env)
            (out / f'preview-{arm}.stderr').write_text(stderr)
            req = json.loads(stdout) if rc == 0 else {}
            actual = [x.get('name') or x.get('function', {}).get('name') for x in req.get('tools', [])]
            if set(actual) != {ROUTES[arm][0], 'read', 'agent'}:
                raise ValueError(f'Unexpected preview tools {arm}: {actual}')
            save(out / f'preview-{arm}.json', req)
            preview_tools[arm] = actual
        rc, build_s, stdout, stderr = run([str(binary), 'idx', 'build', '--json'], ws, env)
        (out / 'build.json').write_text(stdout)
        (out / 'build.stderr').write_text(stderr)
        if rc:
            raise RuntimeError('Index build failed')
        shutil.move(store, root / 'warm')
        save(out / 'meta.json', dict(rev=REV, model=args.model, binary_sha256=digest(binary),
                                    tasks_sha256=digest(keys), runner_sha256=digest(Path(__file__)),
                                    fixture_sha256=digest(out / 'fixture.tsv'), schedule=schedule,
                                    sizes=sizes, preview_tools=preview_tools, build_s=build_s,
                                    argv=base[1:], format=FORMAT, routes=ROUTES, timeout_s=120,
                                    version=subprocess.check_output([str(binary), '--version'], text=True).strip()))
        for block, i, arms in schedule:
            task = tasks[i]
            for arm in arms:
                if store.exists():
                    shutil.rmtree(store)
                if arm == 'B':
                    shutil.copytree(root / 'warm', store)
                label = f'{block}-{task["id"]}-{arm}'
                prompt = FORMAT.format(**task) + '\n\n' + ROUTES[arm][1].format(**task)
                rc, wall, stdout, stderr = run(cmds[arm] + [prompt], ws, env, timeout=120)
                (out / f'{label}.jsonl').write_text(stdout)
                (out / f'{label}.stderr').write_text(stderr)
                ev = events(stdout)
                usage = next((e for e in reversed(ev) if e.get('type') == 'usage'), {})
                answer = next((e['text'] for e in reversed(ev) if e.get('type') == 'done'), '')
                calls = [dict(tool=e['tool'], input=e['input']) for e in ev if e.get('type') == 'tool_call']
                trace = [dict(tool=e['tool'], ms=e['duration_ms'], bytes=len(e['output'].encode()),
                              error=e['is_error']) for e in ev if e.get('type') == 'tool_result']
                route = ROUTES[arm][0]
                first = calls[0] if calls else {}
                params = first.get('input', {})
                adherence = first.get('tool') == route and (params.get('path') == task['file'] if arm == 'A'
                            else params.get('action') == 'file' and params.get('query') == task['file'])
                row = dict(block=block, task=task['id'], arm=arm, rc=rc, wall_s=wall,
                           calls=calls, trace=trace, answer=answer, adherence=adherence,
                           db_present=any(store.rglob('*.db')),
                           thinking=any(e.get('kind') == 'thinking' for e in ev),
                           score=grade(answer if rc == 0 else '', task['expected']))
                row.update({key: usage.get(key) for key in USAGE})
                with (out / 'runs.jsonl').open('a') as f:
                    f.write(json.dumps(row, ensure_ascii=False) + '\n')
                print(label, rc, round(wall, 2), row['score']['exact'], row['score']['expected'], adherence, flush=True)


if __name__ == '__main__':
    main()

# EOF: "run_outline_ab.py"
