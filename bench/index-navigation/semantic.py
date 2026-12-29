#!/usr/bin/env python3
# File: "semantic.py"
"""Apply the disclosed post-hoc human adjudication for QA-0108."""

import json
from pathlib import Path
import sys

# Confirmed facts counted in task order, as manually checked against source.
# Omitted runs have no final answer; keep their original failure.
POINTS = {
    '1-01-A': 3, '1-04-A': 3, '2-02-B': 3,
    '2-01-A': 3, '2-01-B': 3, '3-02-A': 3, '3-02-B': 3,
    '3-03-A': 4, '3-03-B': 4, '3-04-A': 3, '3-04-B': 3,
    '3-01-A': 3, '3-01-B': 3, '4-04-A': 3, '4-04-B': 3,
    '4-03-A': 4, '4-03-B': 4, '4-02-A': 3, '4-02-B': 3,
    '4-01-A': 3, '4-01-B': 3,
}


def main():
    for line in Path(sys.argv[1]).read_text().splitlines():
        row = json.loads(line)
        label = f'{row["rep"]}-{row["task"]}-{row["variant"]}'
        original = row['facts']
        n = POINTS.get(label, 0)
        if (row['rc'] == 0 and 'answer' in row) != (label in POINTS):
            raise ValueError(f'Unexpected or missing answer: {label}')
        if n not in (0, len(original)):
            raise ValueError(f'Unexpected partial score: {label}')
        row['facts'] = dict.fromkeys(original, n > 0)
        row['correct'] = n == len(original)
        print(json.dumps(row))


if __name__ == '__main__':
    main()

# EOF: "semantic.py"
