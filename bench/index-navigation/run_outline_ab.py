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
ROUTES = {'A': 'GNU grep', 'B': 'we idx file'}
FOLLOWUP = ('The output below is the result of a lookup scoped to the requested file. '
            'Use read with targeted ranges to confirm any boundaries that are uncertain or not supplied.')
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
        cmd = base + ['--tools', 'read']
        rc, _, stdout, stderr = run(cmd + ['--preview-request', 'Inspect a source file.'], ws, env)
        (out / 'preview.stderr').write_text(stderr)
        req = json.loads(stdout) if rc == 0 else {}
        preview_tools = [x.get('name') or x.get('function', {}).get('name') for x in req.get('tools', [])]
        if set(preview_tools) != {'read', 'agent'}:
            raise ValueError(f'Unexpected preview tools: {preview_tools}')
        save(out / 'preview.json', req)
        grep_version = subprocess.check_output(['grep', '--version'], text=True).splitlines()[0]
        if 'GNU grep' not in grep_version:
            raise ValueError('GNU grep is required')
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
                                    argv=cmd[1:], format=FORMAT, routes=ROUTES, timeout_s=120,
                                    grep_version=grep_version, followup=FOLLOWUP,
                                    version=subprocess.check_output([str(binary), '--version'], text=True).strip()))
        for block, i, arms in schedule:
            task = tasks[i]
            for arm in arms:
                if store.exists():
                    shutil.rmtree(store)
                if arm == 'B':
                    shutil.copytree(root / 'warm', store)
                label = f'{block}-{task["id"]}-{arm}'
                lookup = (['grep', '-nE', '--', task['grep'], task['file']] if arm == 'A'
                          else [str(binary), 'idx', 'file', task['file']])
                lookup_rc, lookup_s, data, lookup_err = run(lookup, ws, dict(env, LC_ALL='C'), timeout=10)
                (out / f'{label}.lookup.txt').write_text(data)
                (out / f'{label}.lookup.stderr').write_text(lookup_err)
                prompt = FORMAT.format(**task) + '\n\n' + FOLLOWUP + '\n\n' + data
                rc, model_s, stdout, stderr = run(cmd + [prompt], ws, env, timeout=120)
                wall = lookup_s + model_s
                (out / f'{label}.jsonl').write_text(stdout)
                (out / f'{label}.stderr').write_text(stderr)
                ev = events(stdout)
                usage = next((e for e in reversed(ev) if e.get('type') == 'usage'), {})
                answer = next((e['text'] for e in reversed(ev) if e.get('type') == 'done'), '')
                calls = [dict(tool=e['tool'], input=e['input']) for e in ev if e.get('type') == 'tool_call']
                trace = [dict(tool=e['tool'], ms=e['duration_ms'], bytes=len(e['output'].encode()),
                              error=e['is_error']) for e in ev if e.get('type') == 'tool_result']
                adherence = all(c['tool'] == 'read' and c['input'].get('path') == task['file'] for c in calls)
                row = dict(block=block, task=task['id'], arm=arm, rc=rc, wall_s=wall, model_s=model_s,
                           lookup_rc=lookup_rc, lookup_s=lookup_s, lookup_bytes=len(data.encode()),
                           lookup=data, calls=calls, trace=trace, answer=answer, adherence=adherence,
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
