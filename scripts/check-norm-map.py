#!/usr/bin/env python3
"""File: "check-norm-map.py"

Applicability matrix gate for doc/SPEC/NORM-MAP.tsv (SPEC-J, make norm-map-check).

Required columns:
  id source clause title status artifact evidence owner review reason

Allowed status: APPLIED, INFORMATIVE, NOT_APPLICABLE, DEPRECATED.
Every APPLIED row needs artifact and evidence.
Every NOT_APPLICABLE row needs reason.
Placeholders (<...>, TBD, todo, fill-in) are rejected.

Usage:
  scripts/check-norm-map.py [--root DIR] [--file PATH] [--self-test]

Exit codes: 0 - PASS/SKIP, 1 - findings, 2 - usage error.
All messages and comments are English.
"""
import argparse
import csv
import os
import sys
import tempfile

COLS = ("id", "source", "clause", "title", "status", "artifact",
        "evidence", "owner", "review", "reason")
STATUSES = {"APPLIED", "INFORMATIVE", "NOT_APPLICABLE", "DEPRECATED"}
BAD = ("<...>", "tbd", "todo", "fill-in")
SOURCES = {"GOST", "SSDF", "NIST-800-188", "ISO", "OWASP", "SLSA"}


def check(path):
    errors = []
    with open(path, encoding="utf-8") as fh:
        lines = [ln for ln in fh if ln.strip() and not ln.startswith("#")]
    if not lines:
        return ["norm-map: empty file"]
    rows = list(csv.DictReader(lines, delimiter="\t"))
    if not rows:
        return ["norm-map: no rows"]
    if tuple(rows[0].keys()) != COLS:
        return ["norm-map: header %s != %s" % (list(rows[0].keys()), list(COLS))]
    seen = set()
    for n, row in enumerate(rows, 2):
        rid = (row.get("id") or "").strip()
        if not rid:
            errors.append("line %d: empty id" % n)
            continue
        if rid in seen:
            errors.append("line %d: duplicate id %s" % (n, rid))
        seen.add(rid)
        if (row.get("source") or "").strip() not in SOURCES:
            errors.append("line %d: bad source" % n)
        status = (row.get("status") or "").strip()
        if status not in STATUSES:
            errors.append("line %d: bad status %r" % (n, status))
        for col in ("title", "owner", "review"):
            if not (row.get(col) or "").strip():
                errors.append("line %d: empty %s" % (n, col))
        for col in ("title", "artifact", "evidence", "reason"):
            val = (row.get(col) or "").strip()
            if val.lower() in BAD:
                errors.append("line %d: placeholder %s" % (n, col))
        if status == "APPLIED":
            for col in ("artifact", "evidence"):
                if not (row.get(col) or "").strip() or (row.get(col) or "").strip() in ("-", "—"):
                    errors.append("line %d: APPLIED needs %s" % (n, col))
        if status == "NOT_APPLICABLE":
            if not (row.get("reason") or "").strip() or (row.get("reason") or "").strip() in ("-", "—"):
                errors.append("line %d: NOT_APPLICABLE needs reason" % n)
    return errors


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default=".")
    ap.add_argument("--file")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args(argv)
    if args.self_test:
        ok = ("id\tsource\tclause\ttitle\tstatus\tartifact\tevidence\towner\treview\treason\n"
              "N-01\tGOST\t5.9\tReview\tAPPLIED\tchecklists/secure-development.md\tmake secdev-check\treviewer\t2027-03-31\t\n")
        bad = ok.replace("APPLIED\tchecklists/secure-development.md", "APPLIED\t")
        with tempfile.TemporaryDirectory() as tmp:
            p1 = os.path.join(tmp, "ok.tsv")
            p2 = os.path.join(tmp, "bad.tsv")
            with open(p1, "w", encoding="utf-8") as fh:
                fh.write(ok)
            with open(p2, "w", encoding="utf-8") as fh:
                fh.write(bad)
            if check(p1):
                print("norm-map self-test: FAIL valid sample")
                return 1
            if not check(p2):
                print("norm-map self-test: FAIL invalid accepted")
                return 1
        print("norm-map self-test: ok")
        return 0
    path = args.file or os.path.join(args.root, "doc/SPEC/NORM-MAP.tsv")
    if not os.path.isfile(path):
        print("norm-map-check: SKIP (no doc/SPEC/NORM-MAP.tsv)")
        return 0
    errors = check(path)
    for e in errors:
        print("FAIL: %s" % e, file=sys.stderr)
    print("norm-map-check: %s" % ("FAIL" if errors else "ok"))
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
