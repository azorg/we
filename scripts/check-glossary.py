#!/usr/bin/env python3
"""File: "check-glossary.py"

Glossary jargon gate (REQ-DOC-031, AC-DOC-03, SPEC-P).

Reads the machine block `<!-- glossary:jargon -->` from the project
glossary (doc/GLOSSARY.md; legacy doc/SPEC/SPEC-P-glossary.md) and checks normative/user documentation for chat jargon outside
code spans, fenced code blocks and glossary itself. Findings show the
offending form and the normative replacement.

Usage:
  scripts/check-glossary.py [--root DIR] [--glossary FILE] [--self-test]

Exit codes: 0 - PASS, 1 - findings, 2 - usage/configuration error.
All messages and comments are English.
"""
import argparse
import glob
import os
import re
import subprocess
import sys
import tempfile

BLOCK_RE = re.compile(
    r"^<!--\s*glossary:jargon\s*-->\s*$(.*?)^<!--\s*/glossary:jargon\s*-->\s*$",
    re.S | re.M)

DOC_FILES = (
    "README.md", "README.en.md", "FAQ.md", "ROADMAP.md", "FEATURES.md", "IDEA.md", "AGENTS.md",
    "PLAN.md", "TODO.md", "doc/SECURITY.md", "doc/ARCHITECTURE.md", "doc/CODING-STANDARD.md",
    "pkg/EXTERNAL.md",
)
DOC_GLOBS = (
    "doc/SPEC/*.md",
    "doc/manual/*.md",
    "doc/man/*.1",
    "doc/release/*.md",
)
GLOSSARY_CANDIDATES = (
    "doc/GLOSSARY.md",
    "doc/SPEC/SPEC-P-glossary.md",
    "doc/SPEC/P.glossary.md",
)


def find_glossary(root, explicit=None):
    if explicit:
        path = explicit if os.path.isabs(explicit) else os.path.join(root, explicit)
        return path
    for rel in GLOSSARY_CANDIDATES:
        path = os.path.join(root, rel)
        if os.path.isfile(path):
            return path
    return ""


def load_rules(path):
    text = open(path, encoding="utf-8").read()
    m = BLOCK_RE.search(text)
    if not m:
        raise ValueError(f"{path}: missing glossary:jargon block")
    rules = []
    for lineno, raw in enumerate(m.group(1).splitlines(), 1):
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        parts = line.split("\t")
        if len(parts) != 3:
            raise ValueError(f"{path}: block line {lineno}: want 3 tab-separated columns")
        lang, pattern, replacement = (p.strip() for p in parts)
        if not lang or not pattern or not replacement:
            raise ValueError(f"{path}: block line {lineno}: empty field")
        try:
            rx = re.compile(pattern, re.IGNORECASE)
        except re.error as exc:
            raise ValueError(f"{path}: block line {lineno}: bad regex: {exc}") from exc
        rules.append((lang, pattern, rx, replacement))
    if not rules:
        raise ValueError(f"{path}: glossary:jargon block is empty")
    return rules


def mask_line(line):
    line = re.sub(r"(`+)[^`]*?\1", "", line)
    line = re.sub(r"\]\([^)]*\)", "]", line)
    # roff command headings/examples: ".B config ..." names a command.
    line = re.sub(r"^\.B[I]?\s+[A-Za-z0-9_.-]+", ".B ", line)
    # inline roff font spans: "\fB/config\fR" names a command.
    line = re.sub(r"\\f(?:B|I|BI|CW)(.*?)\\f(?:R|P)", "", line)
    return line


def iter_masked_lines(text):
    fence = ""
    nf = False
    for lineno, line in enumerate(text.splitlines(), 1):
        stripped = re.sub(r"^\s{0,3}", "", line)
        if nf:
            if stripped.startswith(".fi"):
                nf = False
            yield lineno, ""
            continue
        if stripped.startswith(".nf"):
            nf = True
            yield lineno, ""
            continue
        if fence:
            if stripped.startswith(fence[:3]):
                fence = ""
            yield lineno, ""
            continue
        m = re.match(r"^(`{3,}|~{3,})", stripped)
        if m:
            fence = m.group(1)
            yield lineno, ""
            continue
        yield lineno, mask_line(line)


def is_english(rel):
    base = os.path.basename(rel)
    return base in ("README.en.md", "we.1") or base.endswith(".en.md")


def scan_text(text, rules, english=False):
    hits = []
    for lineno, line in iter_masked_lines(text):
        if not line:
            continue
        for lang, _pattern, rx, replacement in rules:
            if lang == "en" and not english:
                continue
            for m in rx.finditer(line):
                hits.append((lineno, m.group(0), lang, replacement))
    return hits


def documentation_files(root, glossary):
    files = []
    seen = set()
    for rel in DOC_FILES:
        path = os.path.join(root, rel)
        if os.path.isfile(path):
            files.append(path)
            seen.add(os.path.realpath(path))
    for pattern in DOC_GLOBS:
        for path in sorted(glob.glob(os.path.join(root, pattern))):
            key = os.path.realpath(path)
            if key not in seen:
                files.append(path)
                seen.add(key)
    glossary_real = os.path.realpath(glossary)
    return [p for p in files if os.path.realpath(p) != glossary_real]


def scan(root, glossary, rules):
    hits = []
    files = documentation_files(root, glossary)
    for path in files:
        rel = os.path.relpath(path, root)
        try:
            text = open(path, encoding="utf-8").read()
        except OSError as exc:
            print(f"glossary-check: cannot read {rel}: {exc}", file=sys.stderr)
            return 2, files, []
        for lineno, found, lang, replacement in scan_text(
                text, rules, english=is_english(rel)):
            print(f"{rel}:{lineno}: [{lang}] \"{found}\" -> {replacement}")
            hits.append((rel, lineno, found, replacement))
    return (1 if hits else 0), files, hits


def run_cli(root, glossary=None):
    path = find_glossary(root, glossary)
    if not path or not os.path.isfile(path):
        print(f"glossary-check: glossary not found: {glossary or GLOSSARY_CANDIDATES[0]}",
              file=sys.stderr)
        return 2
    try:
        rules = load_rules(path)
    except (OSError, ValueError) as exc:
        print(f"glossary-check: {exc}", file=sys.stderr)
        return 2
    code, files, hits = scan(root, path, rules)
    if code == 0:
        print(f"glossary-check: PASS (docs={len(files)}, rules={len(rules)})")
    else:
        print(f"glossary-check: FAIL (findings={len(hits)})", file=sys.stderr)
    return code


def self_test():
    ok = True
    script = os.path.abspath(__file__)
    with tempfile.TemporaryDirectory() as tmp:
        os.makedirs(os.path.join(tmp, "doc"))
        glossary = os.path.join(tmp, "doc", "GLOSSARY.md")
        with open(glossary, "w", encoding="utf-8") as fh:
            fh.write(
                "# Glossary\n\n"
                "<!-- glossary:jargon -->\n"
                "# lang\tregex\treplacement\n"
                "ru\tбинар(?:ник|[ьяёюеи])[а-яё]*\tисполняемый файл\n"
                "ru\tконфиг(?!ур)[а-яё]*\tфайл конфигурации\n"
                "en\t\\b(?:binary|binaries)\\b\texecutable file\n"
                "en\t(?<![\\w-])configs?\\b(?![.\\w-])\tconfiguration file\n"
                "<!-- /glossary:jargon -->\n"
            )
        readme = os.path.join(tmp, "README.md")
        readme_en = os.path.join(tmp, "README.en.md")

        def run(text, want_rc, want_out="", path=readme):
            nonlocal ok
            with open(path, "w", encoding="utf-8") as fh:
                fh.write(text)
            res = subprocess.run(
                [sys.executable, script, "--root", tmp],
                capture_output=True, text=True)
            out = res.stdout + res.stderr
            if res.returncode != want_rc or (want_out and want_out not in out):
                print(f"glossary-check self-test: FAIL rc={res.returncode} "
                      f"want={want_rc} out={out.strip()}", file=sys.stderr)
                ok = False

        run("# Demo\n\nUse `config` and `bin/we`; `бинарник` is inline code.\n", 0)
        run("# Demo\n\nСтатический бинарник и конфиг.\n", 1, "исполняемый файл")
        run("# Demo\n\n```\nбинарник и конфиг\n```\n", 0)
        run("# Demo\n\nThe config controls the binary.\n", 1, "configuration file", readme_en)
        os.remove(readme_en)
        os.makedirs(os.path.join(tmp, "doc", "man"), exist_ok=True)
        man = os.path.join(tmp, "doc", "man", "we.1")
        run('.SH TUI COMMANDS\n\\fB/config\\fR configures settings.\n', 0, path=man)
    print("glossary-check self-test: " + ("ok" if ok else "FAIL"))
    return 0 if ok else 1


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--root", default=None)
    ap.add_argument("--glossary", default=None)
    ap.add_argument("--validate", default=None,
                    help="validate glossary machine block and exit")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args(argv)

    if args.validate:
        try:
            rules = load_rules(args.validate)
        except (OSError, ValueError) as exc:
            print(f"glossary-check: {exc}", file=sys.stderr)
            return 2
        print(f"glossary-check: block ok (rules={len(rules)})")
        return 0
    if args.self_test:
        rc = self_test()
        if rc or args.root is None:
            return rc
    root = args.root or "."
    return run_cli(root, args.glossary)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
