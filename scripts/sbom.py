#!/usr/bin/env python3
"""File: "sbom.py"

Generate or check a minimal deterministic SBOM (CycloneDX-like JSON) for we.

Inputs: go.mod (require lines) and optional requirements.txt (name==version).
The document is deterministic: sorted components, no timestamps/serials.

Usage:
  scripts/sbom.py --root . --out dist/sbom.json
  scripts/sbom.py --root . --out dist/sbom.json --check
  scripts/sbom.py --self-test

Exit codes: 0 - PASS, 1 - findings, 2 - usage error.
All messages and comments are English.
"""
import argparse
import hashlib
import json
import os
import re
import sys
import tempfile

MODULE_RE = re.compile(r"^module\s+(\S+)")


def read_go(root):
    path = os.path.join(root, "go.mod")
    if not os.path.isfile(path):
        return "", []
    module = ""
    rows = []
    in_block = False
    with open(path, encoding="utf-8") as fh:
        for raw in fh:
            line = raw.split("//", 1)[0].strip()
            if not line:
                continue
            m = MODULE_RE.match(line)
            if m:
                module = m.group(1)
                continue
            if line.startswith("require ("):
                in_block = True
                continue
            if in_block and line == ")":
                in_block = False
                continue
            if line.startswith("require ") and not line.startswith("require ("):
                parts = line.split()[1:]
            elif in_block:
                parts = line.split()
            else:
                continue
            if len(parts) >= 2 and not parts[0].startswith("("):
                rows.append((parts[0], parts[1]))
    return module, rows


def read_reqs(root):
    path = os.path.join(root, "requirements.txt")
    if not os.path.isfile(path):
        return []
    rows = []
    with open(path, encoding="utf-8") as fh:
        for raw in fh:
            line = raw.split("#", 1)[0].strip()
            if "==" in line:
                name, ver = line.split("==", 1)
                rows.append((name.strip(), ver.strip()))
    return rows


def read_version(root):
    path = os.path.join(root, "VERSION.txt")
    if not os.path.isfile(path):
        return "0.0.0"
    with open(path, encoding="utf-8") as fh:
        return fh.read().strip() or "0.0.0"


def build(root):
    module, rows = read_go(root)
    rows = rows + read_reqs(root)
    components = []
    for name, version in sorted(set(rows)):
        components.append({
            "bom-ref": "pkg:golang/%s@%s" % (name, version),
            "type": "library",
            "name": name,
            "version": version,
            "purl": "pkg:golang/%s@%s" % (name, version),
            "licenses": [{"expression": "NOASSERTION"}],
        })
    name = module.rsplit("/", 1)[-1] if module else "we"
    return {
        "bomFormat": "CycloneDX",
        "specVersion": "1.5",
        "version": 1,
        "metadata": {
            "component": {
                "type": "application",
                "name": name,
                "version": read_version(root),
                "bom-ref": "pkg:golang/%s@%s" % (module or name, read_version(root)),
            }
        },
        "components": components,
    }


def render(data):
    return json.dumps(data, ensure_ascii=False, sort_keys=True,
                      separators=(",", ":")) + "\n"


def self_test():
    with tempfile.TemporaryDirectory() as tmp:
        with open(os.path.join(tmp, "go.mod"), "w", encoding="utf-8") as fh:
            fh.write("module example.com/demo\n\ngo 1.27.0\n\nrequire (\n"
                     "\tgithub.com/a/b v1.2.3 // indirect\n)\n")
        with open(os.path.join(tmp, "requirements.txt"), "w", encoding="utf-8") as fh:
            fh.write("lib-x==2.0.1\n")
        with open(os.path.join(tmp, "VERSION.txt"), "w", encoding="utf-8") as fh:
            fh.write("1.2.3\n")
        first = render(build(tmp))
        second = render(build(tmp))
        if first != second:
            print("sbom self-test: FAIL nondeterministic")
            return 1
        if "github.com/a/b" not in first or "lib-x" not in first:
            print("sbom self-test: FAIL missing components")
            return 1
        if '"version":"1.2.3"' not in first:
            print("sbom self-test: FAIL missing application version")
            return 1
    print("sbom self-test: ok")
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default=".")
    ap.add_argument("--out", default="dist/sbom.json")
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args(argv)
    if args.self_test:
        return self_test()
    data = render(build(args.root))
    path = args.out if os.path.isabs(args.out) else os.path.join(args.root, args.out)
    if args.check:
        if not os.path.isfile(path):
            print("sbom-check: FAIL missing %s" % args.out, file=sys.stderr)
            return 1
        with open(path, encoding="utf-8") as fh:
            current = fh.read()
        if current != data:
            print("sbom-check: FAIL stale %s" % args.out, file=sys.stderr)
            return 1
        print("sbom-check: ok (%s)" % args.out)
        return 0
    out_dir = os.path.dirname(path)
    if out_dir:
        os.makedirs(out_dir, exist_ok=True)
    with open(path, "w", encoding="utf-8") as fh:
        fh.write(data)
    print("sbom: %s (%s)" % (args.out, hashlib.sha256(data.encode()).hexdigest()[:12]))
    return 0


if __name__ == "__main__":
    sys.exit(main())
