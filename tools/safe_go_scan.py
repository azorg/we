#!/usr/bin/env python3
"""File: "safe_go_scan.py"

Secure Go development detectors (transfer from ai-rnd research 0018).

  python3 tools/safe_go_scan.py --root . [--gate] [--json]
  python3 tools/safe_go_scan.py --root . --baseline FILE [--update-baseline]
  python3 tools/safe_go_scan.py --self-test

Scans Go sources and CI/scripts with regex rules. This is a lightweight
detector, not a replacement for SAST/gosec: `--gate` returns 1 only when
error-level findings exceed the baseline (or appear without a baseline);
warnings are candidates for review. Excluded: vendor/, forked/, testdata/,
templates/, build/, dist/, bin/, tests/pilot/, *_test.go.
"""
import argparse
import collections
import json
import os
import re
import sys
import tempfile

SKIP_DIRS = {".git", "vendor", "node_modules", "dist", "build", "bin",
             "forked", "testdata", "templates", "tests/pilot"}
GO_EXT = (".go",)
CI_NAMES = {"Makefile", "makefile", ".gitlab-ci.yml", "go.mod", "go.sum"}

# (id, class, severity, mode, regex, message)
RULES = [
    ("D-001", "C-01", "error", "go",
     r"os\.OpenFile\([^\n]*O_(?:CREATE|WRONLY|RDWR)(?![^\n]*O_NOFOLLOW)",
     "OpenFile with O_CREATE without O_NOFOLLOW (paths/symlinks)"),
    ("D-001w", "C-01", "warn", "go",
     r"\bos\.Create\(|Chmod\(0?[0-7]*(?:644|755)\)",
     "file creation/mode without explicit check (review)"),
    ("D-004", "C-02", "warn", "go",
     r"make\(\[\][^,\n]+,\s*[A-Za-z_][A-Za-z0-9_]*\)|"
     r"\bint32\(|\buint32\(",
     "size/conversion from a variable (check bounds before allocation)"),
    ("D-006", "C-03", "error", "go",
     r"InsecureSkipVerify\s*:\s*true",
     "InsecureSkipVerify=true (TLS verification disabled)"),
    ("D-006w", "C-03", "warn", "go",
     r"CommonName\s*==|VerifyHostname\s*\(",
     "subject/name comparison (check chain/NameConstraints)"),
    ("D-008", "C-04", "error", "go",
     r'"math/rand"|\bmath/rand\b',
     "math/rand in production code (use crypto/rand for secrets)"),
    ("D-008w", "C-04", "warn", "go",
     r'"crypto/(?:md5|sha1|des)"|\bmd5\.|\bsha1\.|\bdes\.New',
     "obsolete crypto algorithm (check SPEC compliance)"),
    ("D-010", "C-05", "warn", "go",
     r"\bunsafe\.|\buintptr\(|runtime\.SetFinalizer|runtime\.KeepAlive",
     "unsafe/uintptr/finalizer/KeepAlive - check ABI/GC"),
    ("D-012", "C-06", "warn", "go",
     r"\bgo func\(|time\.Sleep\(|sync\.(?:RW)?Mutex",
     "concurrency/sleep/lock - check ownership/timeout"),
    ("D-014", "C-07", "error", "go",
     r"exec\.Command\(",
     "exec.Command without Context (use CommandContext/no shell)"),
    ("D-014w", "C-07", "warn", "go",
     r'"sh"\s*,\s*"-c"|/bin/sh|/bin/bash|\bosc\b|\bbidi\b',
     "shell/escape/terminal sequences - check sanitizing"),
    ("D-020", "C-10", "error", "ci",
     r"@latest|curl[^\n]*\|\s*(?:sh|bash)|wget[^\n]*\|\s*(?:sh|bash)|"
     r"allow_failure\s*:\s*true",
     "CI/delivery: @latest, curl|sh, allow_failure=true"),
    ("D-020w", "C-10", "warn", "ci",
     r"\bxargs\b(?![^\n]*(?:-0|-d))|SAST_REQUIRE",
     "xargs without -0/-d or SAST_REQUIRE (check)"),
    ("D-022", "C-11", "error", "go",
     r"\b_\s*=\s*err\b|\b_\s*,\s*_\s*=",
     "ignored error (fail-open/swallowing)"),
    ("D-022w", "C-11", "warn", "go",
     r"\bos\.Getenv\(|\bLookupEnv\(|if\s+err\s*==\s*nil\b",
     "configuration/error handling - check fail-closed"),
    ("D-024", "C-12", "warn", "go",
     r"for\s*\{\s*$|make\(chan\b|time\.NewTicker\(|sync\.WaitGroup",
     "resources/queues/goroutines - check limits/timeout/cleanup"),
]
COMPILED = [(rid, cid, sev, mode, re.compile(rx, re.M), msg)
            for rid, cid, sev, mode, rx, msg in RULES]


def walk(root):
    out = []
    for base, dirs, files in os.walk(root):
        dirs[:] = [d for d in dirs if d not in SKIP_DIRS]
        for fn in files:
            p = os.path.join(base, fn)
            if fn.endswith(GO_EXT) and not fn.endswith("_test.go"):
                out.append((p, "go"))
            elif fn in CI_NAMES or fn.endswith(".sh"):
                out.append((p, "ci"))
    return sorted(out)


def scan_file(path, kind):
    try:
        with open(path, encoding="utf-8", errors="ignore") as fh:
            text = fh.read()
    except OSError:
        return []
    lines = text.splitlines()
    hits = []
    for rid, cid, sev, mode, rx, msg in COMPILED:
        if mode != kind:
            continue
        for i, line in enumerate(lines, 1):
            if rx.search(line):
                rel = os.path.relpath(path)
                hits.append({"rule": rid, "class": cid, "severity": sev,
                             "file": rel, "line": i, "message": msg})
    return hits


def scan(root):
    cwd = os.getcwd()
    os.chdir(root)
    try:
        hits = []
        for path, kind in walk(root):
            hits.extend(scan_file(path, kind))
        return hits
    finally:
        os.chdir(cwd)


def self_test():
    good = [
        "package x\nimport \"crypto/rand\"\nvar _ = rand.Reader\n",
        "package x\n// exec.Command in comment\n",
    ]
    bad = [
        "package x\nimport \"math/rand\"\nvar _ = rand.Int\n",
        "package x\nfunc f() { exec.Command(\"ls\") }\n",
        "package x\nimport \"crypto/tls\"\nvar c = tls.Config{InsecureSkipVerify: true}\n",
        "package x\nfunc f(err error) { _ = err }\n",
    ]
    with tempfile.TemporaryDirectory() as td:
        os.makedirs(os.path.join(td, "pkg"))
        for i, src in enumerate(good, 1):
            with open(os.path.join(td, "pkg", "good%d.go" % i),
                      "w", encoding="utf-8") as fh:
                fh.write(src)
        h = scan(td)
        assert not h, "good flagged: %r" % (h,)
        for i, src in enumerate(bad, 1):
            with open(os.path.join(td, "pkg", "bad%d.go" % i),
                      "w", encoding="utf-8") as fh:
                fh.write(src)
        h = scan(td)
        ids = {x["rule"] for x in h}
        for need in ("D-008", "D-014", "D-006", "D-022"):
            assert need in ids, "missing %s: %s" % (need, ids)
    print("safe-go-scan: self-test ok")


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default=".")
    ap.add_argument("--gate", action="store_true")
    ap.add_argument("--json", action="store_true")
    ap.add_argument("--baseline", default="")
    ap.add_argument("--update-baseline", action="store_true")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args(argv)
    if args.self_test:
        self_test()
        return 0
    if not os.path.isdir(args.root):
        print("safe-go-scan: no directory %s" % args.root, file=sys.stderr)
        return 2
    hits = scan(os.path.abspath(args.root))
    errs_by_rule = collections.Counter(
        x["rule"] for x in hits if x["severity"] == "error")
    if args.update_baseline:
        if not args.baseline:
            print("safe-go-scan: --update-baseline needs --baseline",
                  file=sys.stderr)
            return 2
        os.makedirs(os.path.dirname(os.path.abspath(args.baseline)),
                    exist_ok=True)
        with open(args.baseline, "w", encoding="utf-8") as fh:
            fh.write("# rule_id\tcount - safe-go-scan ratchet (errors)\n")
            for r in sorted(errs_by_rule):
                fh.write("%s\t%d\n" % (r, errs_by_rule[r]))
        print("safe-go-scan: baseline written %s rules=%d errors=%d" % (
            args.baseline, len(errs_by_rule), sum(errs_by_rule.values())))
        return 0
    base = {}
    if args.baseline and os.path.isfile(args.baseline):
        with open(args.baseline, encoding="utf-8") as fh:
            for line in fh:
                line = line.strip()
                if not line or line.startswith("#"):
                    continue
                parts = line.split("\t")
                if len(parts) >= 2 and parts[1].strip().isdigit():
                    base[parts[0].strip()] = int(parts[1].strip())
    if args.json:
        print(json.dumps(hits, ensure_ascii=False, indent=1))
    else:
        for x in hits:
            print("%s:%d: %s [%s/%s] %s" % (
                x["file"], x["line"], x["rule"], x["class"],
                x["severity"], x["message"]))
        errs = sum(errs_by_rule.values())
        warns = len(hits) - errs
        print("safe-go-scan: findings=%d errors=%d warnings=%d" % (
            len(hits), errs, warns))
    grew = []
    for r in sorted(set(errs_by_rule) | set(base)):
        cur = errs_by_rule.get(r, 0)
        lim = base.get(r, 0)
        if cur > lim:
            grew.append("%s: %d>%d" % (r, cur, lim))
    if grew:
        print("safe-go-scan: ratchet FAIL: " + ", ".join(grew),
              file=sys.stderr)
    if args.gate and (grew if args.baseline else
                      any(x["severity"] == "error" for x in hits)):
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
