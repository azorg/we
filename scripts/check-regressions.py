#!/usr/bin/env python3
"""Validate release regressions. Adapted from ai-rnd 24db216, section 5.9."""
import argparse
from datetime import date
import re
import sys
import tempfile
from pathlib import Path

HEADER = ("id\tstatus\tarea\tsymptom\tfirst_bad\tlast_good\t"
          "resolved_in\tworkaround\tfix\towner\tdue")
STATUSES = {"triage", "ship_with_note", "resolved", "blocking"}
PLACEHOLDER = re.compile(r"^(<.*>|TBD|TODO|—|-)?$", re.I)


def valid_date(value):
    try:
        return date.fromisoformat(value).isoformat() == value
    except ValueError:
        return False


def check(path, release=False):
    errors = []
    seen = set()
    try:
        lines = Path(path).read_text(encoding="utf-8").splitlines()
    except OSError as exc:
        return [f"cannot read {path}: {exc}"]
    rows = [(i, line) for i, line in enumerate(lines, 1)
            if line.strip() and not line.lstrip().startswith("#")]
    if not rows:
        return [f"{path}: missing header"]
    if rows[0][1].rstrip("\r") != HEADER:
        errors.append(f"line {rows[0][0]}: bad header")
    for lineno, line in rows[1:]:
        cols = line.split("\t")
        if len(cols) != 11:
            errors.append(f"line {lineno}: expected 11 columns, got {len(cols)}")
            continue
        key, status, area, symptom, first, last, resolved, work, fix, owner, due = \
            [c.strip() for c in cols]
        if not key or PLACEHOLDER.match(key):
            errors.append(f"line {lineno}: empty id")
        elif key in seen:
            errors.append(f"line {lineno}: duplicate id {key}")
        seen.add(key)
        if status not in STATUSES:
            errors.append(f"line {lineno}: bad status {status!r}")
        for name, value in (("area", area), ("symptom", symptom),
                            ("first_bad", first), ("last_good", last),
                            ("owner", owner)):
            if not value or PLACEHOLDER.match(value):
                errors.append(f"line {lineno}: missing {name}")
        if status == "blocking":
            if release:
                errors.append(f"line {lineno}: release blocked by {key}")
            if not valid_date(due):
                errors.append(f"line {lineno}: blocking needs due YYYY-MM-DD")
        elif due and not valid_date(due):
            errors.append(f"line {lineno}: bad due date {due!r}")
        if status == "resolved":
            if not resolved or PLACEHOLDER.match(resolved):
                errors.append(f"line {lineno}: resolved needs resolved_in")
        if status == "ship_with_note":
            if not work or PLACEHOLDER.match(work):
                errors.append(f"line {lineno}: ship_with_note needs workaround")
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
            print(f"regressions self-test: FAIL valid: {check(good)}", file=sys.stderr)
            return 1
        if len(check(good, release=True)) != 1 or valid_date("2026-02-30"):
            return 1
        for i, row in enumerate(bad_rows):
            p = Path(tmp) / f"bad{i}.tsv"
            p.write_text(HEADER + "\n" + row, encoding="utf-8")
            if not check(p):
                print(f"regressions self-test: FAIL bad row {i}", file=sys.stderr)
                return 1
    print("regressions self-test: ok")
    return 0


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check", metavar="FILE")
    ap.add_argument("--self-test", action="store_true")
    ap.add_argument("--release", action="store_true")
    args = ap.parse_args()
    if args.self_test:
        return self_test()
    if not args.check:
        ap.error("--check FILE or --self-test required")
    errors = check(args.check, args.release)
    for err in errors:
        print(f"regressions: {err}", file=sys.stderr)
    if errors:
        return 1
    print(f"regressions: ok ({args.check})")
    return 0


if __name__ == "__main__":
    sys.exit(main())
