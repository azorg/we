#!/usr/bin/env python3
"""File: "check-agent-review.py"

Check required fields of an agent review record against the candidate snapshot.

Usage:
  scripts/check-agent-review.py --author A --reviewer B --reviewed SNAP \
      --candidate SNAP --decision PASS --evidence EV-001
  scripts/check-agent-review.py --self-test

Exit codes: 0 - PASS, 1 - findings, 2 - usage error.
The script checks fields only; identities, snapshot and evidence are reviewed
separately. All messages and comments are English.
"""
import argparse
import sys


def validate(record):
    if any(not value or value in ("-", "—") or value.startswith("<")
           for value in record.values()):
        print("agent-review: missing record data", file=sys.stderr)
        return 1
    if record["author"] == record["reviewer"]:
        print("agent-review: self-approval", file=sys.stderr)
        return 1
    if record["reviewed"] != record["candidate"]:
        print("agent-review: snapshot mismatch", file=sys.stderr)
        return 1
    if record["decision"] != "PASS":
        print("agent-review: decision is not PASS", file=sys.stderr)
        return 1
    print("agent-review: fields OK; verify identities and evidence separately")
    return 0


def self_test():
    valid = dict(author="author-a", reviewer="reviewer-b", reviewed="snap-1",
                 candidate="snap-1", decision="PASS", evidence="EV-001")
    cases = [
        (valid, 0),
        ({**valid, "reviewer": "author-a"}, 1),
        ({**valid, "reviewed": "snap-2"}, 1),
        ({**valid, "decision": "FAIL"}, 1),
        ({**valid, "evidence": ""}, 1),
        ({**valid, "candidate": "<id>"}, 1),
    ]
    for record, expected in cases:
        rc = validate(record)
        if rc != expected:
            print("agent-review self-test: FAIL %r rc=%d expected=%d" %
                  (record, rc, expected), file=sys.stderr)
            return 1
    print("agent-review self-test: ok")
    return 0


def main(argv=None):
    if argv is None:
        argv = sys.argv[1:]
    if argv and argv[0] == "--self-test":
        return self_test()
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("author", "reviewer", "reviewed", "candidate", "decision",
                "evidence"):
        parser.add_argument("--%s" % key, required=True)
    record = {key: value.strip() for key, value in vars(parser.parse_args(argv)).items()}
    return validate(record)


if __name__ == "__main__":
    sys.exit(main())
