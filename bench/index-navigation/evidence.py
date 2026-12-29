#!/usr/bin/env python3
# File: "evidence.py"
"""Export QA-0108 evidence without host paths or streamed reasoning."""

import json
from pathlib import Path
import sys


def main():
    root = Path(sys.argv[1])
    for line in (root / 'runs.jsonl').read_text().splitlines():
        row = json.loads(line)
        label = f'{row["rep"]}-{row["task"]}-{row["variant"]}'
        trace = []
        for event_line in (root / f'{label}.jsonl').read_text().splitlines():
            try:
                e = json.loads(event_line)
            except json.JSONDecodeError:
                continue
            kind = e.get('type')
            if kind == 'tool_call':
                trace.append(dict(type=kind, tool=e['tool'], input=e['input']))
            elif kind == 'tool_result':
                trace.append(dict(type=kind, tool=e['tool'], duration_ms=e['duration_ms'],
                                  is_error=e['is_error'], output_bytes=len(e['output'].encode())))
            elif kind == 'done':
                row['answer'] = e['text']
                row['outcome'] = e.get('outcome')
        row['trace'] = trace
        print(json.dumps(row, ensure_ascii=False))


if __name__ == '__main__':
    main()

# EOF: "evidence.py"
