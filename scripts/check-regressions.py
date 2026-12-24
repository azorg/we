#!/usr/bin/env python3
"""File: "check-regressions.py"

Known regressions registry gate (REGULATION section 5.9, SPEC-M).

TSV columns: id, status, area, symptom, first_bad, last_good, resolved_in,
workaround, fix, owner, due.
Statuses: triage, ship_with_note, resolved, blocking.
blocking requires owner and due YYYY-MM-DD; resolved requires resolved_in;
ship_with_note requires workaround.

Usage:
  scripts/check-regressions.py --check doc/ai/quality/KNOWN-REGRESSIONS.tsv
  scripts/check-regressions.py --self-test

Exit codes: 0 - PASS/SKIP, 1 - findings, 2 - usage error.
All messages and comments are English.
"""
import argparse
import re
import sys
import tempfile
from pathlib import Path

HEADER = ("id\tstatus\tarea\tsymptom\tfirst_bad\tlast_good\t"
          "resolved_in\tworkaround\tfix\towner\tdue")
STATUSES = {"triage", "ship_with_note", "resolved", "blocking"}
DATE = re.compile(r"^\d{4}-\d{2}-\d{2}$")
PLACEHOLDER = re.compile(r"^(<.*>|TBD|TODO|—|-)?$", re.I)


def check(path):
    errors = []
    seen = set()
    try:
        lines = Path(path).read_text(encoding="utf-8").splitlines()
    except OSError as exc:
        return ["cannot read %s: %s" % (path, exc)]
    rows = [(i, line) for i, line in enumerate(lines, 1)
            if line.strip() and not line.lstrip().startswith("#")]
    if not rows:
        return ["%s: missing header" % path]
    if rows[0][1].rstrip("\r") != HEADER:
        errors.append("line %d: bad header" % rows[0][0])
    for lineno, line in rows[1:]:
        cols = line.split("\t")
        if len(cols) != 11:
            errors.append("line %d: expected 11 columns, got %d" % (lineno, len(cols)))
            continue
        key, status, area, symptom, first, last, resolved, work, fix, owner, due = \
            [c.strip() for c in cols]
        if not key or PLACEHOLDER.match(key):
            errors.append("line %d: empty id" % lineno)
        elif key in seen:
            errors.append("line %d: duplicate id %s" % (lineno, key))
        seen.add(key)
        if status not in STATUSES:
            errors.append("line %d: bad status %r" % (lineno, status))
        for name, value in (("area", area), ("symptom", symptom),
                            ("first_bad", first), ("last_good", last),
                            ("owner", owner)):
            if not value or PLACEHOLDER.match(value):
                errors.append("line %d: missing %s" % (lineno, name))
        if status == "blocking":
            if not owner or PLACEHOLDER.match(owner):
                errors.append("line %d: blocking needs owner" % lineno)
            if not DATE.match(due):
                errors.append("line %d: blocking needs due YYYY-MM-DD" % lineno)
        elif due and not DATE.match(due):
            errors.append("line %d: bad due date %r" % (lineno, due))
        if status == "resolved":
            if not resolved or PLACEHOLDER.match(resolved):
                errors.append("line %d: resolved needs resolved_in" % lineno)
        if status == "ship_with_note":
            if not work or PLACEHOLDER.match(work):
                errors.append("line %d: ship_with_note needs workaround" % lineno)
    return errors


def self_test():
    valid = ("# comment\n" + HEADER + "\n"
             "REG-001\ttriage\tapi\tflow fails\t1.2.0\t1.1.0\t\t\t\t"
             "owner\t\n"
             "REG-002\tship_with_note\tapi\tretry slow\t1.2.0\t1.1.0\t\t"
             "retry manually\t\towner\t\n"
             "REG-003\tresolved\tapi\tbad token\t1.2.0\t1.1.0\t1.2.1\t\t"
             "PR-12\towner\t\n"
             "REG-004\tblocking\tapi\tlogin broken\t1.2.0\t1.1.0\t\t"
             "restart\t\towner\t2026-12-31\n")
    bad_rows = [
        "REG-001\tunknown\tapi\tx\t1\t1\t\t\t\towner\t\n",
        "REG-002\tblocking\tapi\tx\t1\t1\t\t\t\towner\t\n",
        "REG-003\tresolved\tapi\tx\t1\t1\t\t\t\towner\t\n",
        "REG-004\ttriage\tapi\tx\t1\t1\t\t\t\towner\tbad-date\n",
        "REG-005\ttriage\tapi\tx\t1\t1\t\t\t\towner\n",
    ]
    with tempfile.TemporaryDirectory() as tmp:
        good = Path(tmp) / "good.tsv"
        good.write_text(valid, encoding="utf-8")
        if check(good):
            print("regressions self-test: FAIL valid: %s" % check(good), file=sys.stderr)
            return 1
        for i, row in enumerate(bad_rows):
            p = Path(tmp) / ("bad%d.tsv" % i)
            p.write_text(HEADER + "\n" + row, encoding="utf-8")
            if not check(p):
                print("regressions self-test: FAIL bad row %d" % i, file=sys.stderr)
                return 1
    print("regressions self-test: ok")
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check", metavar="FILE")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args(argv)
    if args.self_test:
        return self_test()
    if not args.check:
        ap.error("--check FILE or --self-test required")
    errors = check(args.check)
    for err in errors:
        print("regressions: %s" % err, file=sys.stderr)
    if errors:
        return 1
    print("regressions: ok (%s)" % args.check)
    return 0


if __name__ == "__main__":
    sys.exit(main())
