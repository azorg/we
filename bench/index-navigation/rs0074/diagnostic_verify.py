# File: "diagnostic_verify.py"
"""Verify the saved RS-0074 rows and recompute counts without contacting BigPC."""

import argparse
from pathlib import Path

import diagnostic as d


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--evidence', type=Path, required=True)
    args = ap.parse_args()
    pf = d.pf
    raw = (pf.PACK / 'diagnostic-freeze.json').read_bytes()
    protocol = pf.parse(raw)['protocol']
    evidence = pf.parse(args.evidence.read_bytes())
    if evidence['freeze_sha256'] != pf.digest(raw) or evidence['revision'] != protocol['revision']:
        raise SystemExit('Evidence and freeze do not match')
    rows = evidence['rows']
    counts = {arm: dict(finished=0, marker=0, exact=0, no_native_read=0) for arm in 'VC'}
    turns = 0
    if len(rows) != protocol['planned_records']:
        raise SystemExit('Incomplete record list')
    for row, case in zip(rows, d.cases()):
        if any(row[k] != case[k] for k in ('pair', 'route', 'form', 'encoding')):
            raise SystemExit('Unexpected record order')
        stats = counts[row['encoding']]
        success = row['status'] == 'finished'
        native = row['route'] == 'native'
        if success:
            if (row['source_sent_to_completion'] is not True or
                    row['tool_reply_bytes'] != len(d.read_reply(case).encode()) or
                    row['turns'][-1]['finish_reason'] != 'stop' or
                    any(type(row[k]) is not bool for k in ('marker_in_visible_final', 'exact_requested_format')) or
                    (row['exact_requested_format'] and not row['marker_in_visible_final'])):
                raise SystemExit('Inconsistent finished record')
            stats['finished'] += 1
            stats['marker'] += row['marker_in_visible_final']
            stats['exact'] += row['exact_requested_format']
        elif (native and row['status'] == 'native_read_not_called' and row['marker_in_visible_final'] is None
              and row['exact_requested_format'] is None and 'source_sent_to_completion' not in row):
            stats['no_native_read'] += 1
        else:
            raise SystemExit('Unverified record status')
        phases = (['request_read'] if native else []) + (['final'] if success else [])
        if [t['phase'] for t in row['turns']] != phases:
            raise SystemExit('Unexpected phases')
        for turn in row['turns']:
            if (turn['completion_requested'] is not True or turn['parity'] is not True or
                    turn['tokenize_count'] != turn['usage_prompt_tokens'] or
                    not 0 < turn['tokenize_count'] <= protocol['prompt_tokens_per_turn_cap']):
                raise SystemExit('Prompt parity mismatch')
            turns += 1
    if not 0 < turns <= min(protocol['completion_cap'], protocol['tokenize_cap']):
        raise SystemExit('Unexpected request count')
    print(pf.emit(dict(records=len(rows), exact_prompt_parity=turns, summary=counts)), end='')


if __name__ == '__main__':
    main()

# EOF: "diagnostic_verify.py"
