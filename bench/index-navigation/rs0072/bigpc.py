#!/usr/bin/env python3
# File: "bigpc.py"
"""Replay the RS-0072 blocked pilot inputs with BigPC's exact served ID."""

import argparse
import http.client
import json
from pathlib import Path
import subprocess
import sys

sys.dont_write_bytecode = True
import run as frozen_run


MODEL = 'local-llm'
ENDPOINT_SHA = '783152de68ad39707e5111531e25fe44a99ab5689623edf190a1a2176f4ca2f6'
ORIGINAL_SHA = '597fe35f1d9728ebfa1f370e57721893eafad1093c5c331836d5dc28d24398f2'
Blocker = frozen_run.Blocker


def prepare(we, original_evidence):
    raw = original_evidence.read_bytes()
    if frozen_run.sha(raw) != ORIGINAL_SHA:
        raise Blocker('original_evidence_changed')
    original = json.loads(raw)
    protocol, prompts = frozen_run.prepare(we)
    if frozen_run.stable(original['protocol']) != frozen_run.stable(json.loads(json.dumps(protocol))):
        raise Blocker('original_frozen_inputs_changed')
    protocol.update(model_ref='BigPC/' + MODEL, backend_weights='unknown',
                    params={**protocol['params'], 'model': MODEL})
    return dict(version='rs0072-bigpc-local-llm-v1', original_evidence_sha256=ORIGINAL_SHA,
                original_freeze_sha256=original['freeze_sha256'], endpoint_sha256=ENDPOINT_SHA,
                runner_sha256=frozen_run.sha(Path(__file__).read_bytes()), protocol=protocol), prompts


def endpoint_for(we):
    # The old ref is only a local endpoint selector; it is never sent to the server.
    endpoint = frozen_run.configured_endpoint(we)
    if frozen_run.sha(json.dumps(endpoint, separators=(',', ':')).encode()) != ENDPOINT_SHA:
        raise Blocker('endpoint_pin_mismatch')
    return endpoint


def live(we, original_evidence, freeze_raw, out):
    frozen = json.loads(freeze_raw)
    frozen_time = frozen.pop('frozen_utc')
    prepared, prompts = prepare(we, original_evidence)
    protocol = prepared['protocol']
    actual = json.loads(json.dumps(prepared))
    if {**actual, 'protocol': frozen_run.stable(actual['protocol'])} != {
            **frozen, 'protocol': frozen_run.stable(frozen['protocol'])}:
        raise Blocker('followup_frozen_inputs_changed')
    evidence = dict(**frozen, frozen_utc=frozen_time,
                    freeze_sha256=frozen_run.sha(freeze_raw), started_utc=frozen_run.utc(),
                    attempts=[], state='preflight')
    # Retain the current run's offline lookup measurements.
    evidence['protocol'] = protocol
    frozen_run.save(out, evidence, exclusive=True)
    try:
        endpoint = endpoint_for(we)
        status, models = frozen_run.request(endpoint, '/models', 5)
        if status != 200:
            raise Blocker(f'preflight_http_{status}')
        if not isinstance(models, dict) or not isinstance(models.get('data'), list):
            raise Blocker('preflight_invalid_metadata')
        ids = [r.get('id') for r in models['data']]
        evidence['preflight_inventory'] = dict(http_status=status, listed=len(ids),
                                               exact_requested_id_count=ids.count(MODEL))
        if ids != [MODEL]:
            raise Blocker('preflight_model_inventory_mismatch')
        evidence['preflight'] = 'pinned_bigpc_endpoint_exact_served_id_no_auth'
        evidence['state'] = 'running'
        frozen_run.MODEL = MODEL
        frozen_run.PARAMS = protocol['params']
        for pair, (cid, order) in enumerate(protocol['pair_schedule'], 1):
            for pos, arm in enumerate(order, 1):
                case = protocol['cases'][cid]
                record = frozen_run.attempt(endpoint, prompts[cid][arm], case['expected'])
                evidence['attempts'].append(dict(pair=pair, case=cid, order=order, position=pos,
                                                 arm=arm, lookup_ms=case['lookup_ms'][arm], **record))
                print(f'{pair}/{cid}/{arm}: {record["status"]}', flush=True)
                frozen_run.save(out, evidence)
                if record['status'] in {'timeout', 'transport_error', 'response_model_mismatch',
                                         'http_401', 'http_403'}:
                    raise Blocker(record['status'])
        evidence['state'] = 'completed'
    except Blocker as exc:
        evidence.update(state='blocked', blocker=str(exc))
    except TimeoutError:
        evidence.update(state='blocked', blocker='preflight_timeout')
    except (OSError, http.client.HTTPException):
        evidence.update(state='blocked', blocker='preflight_transport_error')
    except (KeyError, TypeError, ValueError, AttributeError, OverflowError):
        evidence.update(state='blocked', blocker='preflight_invalid_metadata')
    finally:
        evidence.update(summary=frozen_run.summary(evidence['attempts']), ended_utc=frozen_run.utc())
        frozen_run.save(out, evidence)
    print(evidence['state'], evidence.get('blocker', ''))
    return 0 if evidence['state'] == 'completed' else 1


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('mode', choices=('freeze', 'live'))
    ap.add_argument('--we', type=Path, default=Path('bin/we-rs0072'))
    ap.add_argument('--original-evidence', type=Path, required=True,
                    help='JSON from the original blocked pilot (must match its pinned SHA-256)')
    ap.add_argument('--freeze', type=Path, required=True)
    ap.add_argument('--out', type=Path)
    args = ap.parse_args()
    we = args.we.resolve()
    if args.mode == 'live':
        if not args.out:
            ap.error('live requires --out and an exclusive BigPC reservation')
        return live(we, args.original_evidence, args.freeze.read_bytes(), args.out)
    prepared, _ = prepare(we, args.original_evidence)
    endpoint_for(we)
    frozen_run.save(args.freeze, dict(frozen_utc=frozen_run.utc(), **prepared), exclusive=True)
    print('Follow-up frozen without model traffic.')
    return 0


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except (OSError, ValueError, TypeError, KeyError, subprocess.TimeoutExpired, Blocker) as error:
        raise SystemExit(str(error) if isinstance(error, Blocker) else type(error).__name__) from None

# EOF: "bigpc.py"
