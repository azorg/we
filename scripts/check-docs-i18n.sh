#!/usr/bin/env bash
# File: "check-docs-i18n.sh"
#
# Documentation i18n gate (REQ-DOC-001/REQ-DOC-005, plan 0057 item 3.2):
#   * required RU/EN pairs exist and are non-empty;
#   * Markdown pairs have the same heading level sequence, per-section
#     fence/table/list/link counts and the same key sets (environment
#     variables, config/state files, .we paths, TUI slash commands);
#   * local Markdown links in the checked documents resolve to files;
#   * man pages RU/EN have the same roff section structure;
#   * release manifest sources exist; both extension user guides are PDF entries;
#   * both extension user guides cover the shipped Lua and MCP manifests.
#
# Usage: scripts/check-docs-i18n.sh [--root DIR] [--self-test]
# Exit codes: 0 — ok, 1 — findings, 2 — usage/environment error.
# All messages and comments are English.

set -uo pipefail

PROG="docs-i18n-check"
ROOT="."
SELF=0

usage() {
  sed -n '2,15p' "$0" | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
  case "$1" in
    --root) ROOT=${2:-}; shift 2 ;;
    --self-test) SELF=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "$PROG: unknown option $1" >&2; exit 2 ;;
  esac
done

check_root() {
  command -v python3 >/dev/null 2>&1 || {
    echo "$PROG: python3 is required" >&2
    return 2
  }
  python3 - "$1" <<'PY'
from collections import Counter
from pathlib import Path
import os
import re
import sys

root = sys.argv[1]
fail = 0
errors = []


def err(msg):
    global fail
    fail = 1
    errors.append(msg)


def read_text(rel):
    path = os.path.join(root, rel)
    with open(path, encoding="utf-8") as fh:
        return fh.read()


GUIDES = {
    "doc/manual/extension-user-guide.ru.md": "extension-user-guide",
    "doc/manual/extension-user-guide.en.md": "extension-user-guide.en",
}

PAIRS = [
    ("README.md", "README.en.md", "markdown"),
    ("doc/manual/manual.ru.md", "doc/manual/manual.en.md", "markdown"),
    ("doc/manual/extensions.ru.md", "doc/manual/extensions.en.md", "markdown"),
    (*GUIDES, "markdown"),
    ("doc/man/we.ru.1", "doc/man/we.1", "man"),
]

# 1. Required RU/EN pairs exist and are non-empty.
for ru, en, _kind in PAIRS:
    for rel in (ru, en):
        path = os.path.join(root, rel)
        if not os.path.isfile(path) or os.path.getsize(path) == 0:
            err(f"missing or empty: {rel}")

FENCE_RE = re.compile(r"^\s{0,3}(`{3,}|~{3,})(.*)$")
HEADING_RE = re.compile(r"^(#{1,6})[ \t]+(.+?)\s*#*\s*$")
LIST_RE = re.compile(r"^\s*[-*+]\s+\S")
LINK_RE = re.compile(r"!?\[[^\]]*\]\(([^)]+)\)")


def new_section(level=None):
    return {
        "level": level,
        "fences": 0,
        "tables": [],
        "lists": 0,
        "links": 0,
    }


def parse_markdown(rel):
    lines = read_text(rel).splitlines()
    sections = [new_section()]
    headings = []
    local_links = []
    in_fence = False
    fence_char = ""
    fence_len = 0
    intable = False
    docdir = os.path.dirname(os.path.join(root, rel))

    for lineno, line in enumerate(lines, 1):
        fm = FENCE_RE.match(line)
        if in_fence:
            if (fm and fm.group(1)[0] == fence_char
                    and len(fm.group(1)) >= fence_len
                    and not fm.group(2).strip()):
                in_fence = False
            continue
        if fm:
            sections[-1]["fences"] += 1
            in_fence = True
            fence_char = fm.group(1)[0]
            fence_len = len(fm.group(1))
            intable = False
            continue

        hm = HEADING_RE.match(line)
        if hm:
            level = len(hm.group(1))
            headings.append(level)
            sections.append(new_section(level))
            intable = False
            continue

        stripped = line.strip()
        if (len(stripped) > 1 and stripped.startswith("|")
                and stripped.endswith("|")):
            if not intable:
                sections[-1]["tables"].append(0)
                intable = True
            cells = [c.strip() for c in stripped.strip("|").split("|")]
            is_sep = bool(cells) and all(
                re.fullmatch(r":?-+:?", c) for c in cells
            )
            if not is_sep:
                sections[-1]["tables"][-1] += 1
        else:
            intable = False

        if LIST_RE.match(line):
            sections[-1]["lists"] += 1

        for raw in LINK_RE.findall(line):
            target = raw.strip()
            if target.startswith("<") and ">" in target:
                target = target[1:target.index(">")]
            else:
                target = target.split()[0] if target.split() else ""
            if not target:
                continue
            sections[-1]["links"] += 1
            if target.startswith(("http://", "https://", "mailto:", "#")):
                continue
            target = target.split("#", 1)[0].strip("<>")
            if not target:
                continue
            local_links.append((lineno, target))
            resolved = os.path.normpath(os.path.join(docdir, target))
            if not os.path.exists(resolved):
                err(f"broken local link in {rel}:{lineno}: {target}")

    return {
        "headings": headings,
        "sections": sections,
        "links": local_links,
    }


def key_sets(rel):
    text = read_text(rel)
    lines = text.splitlines()
    outside = []
    in_fence = False
    fence_char = ""
    fence_len = 0
    for line in lines:
        fm = FENCE_RE.match(line)
        if in_fence:
            if (fm and fm.group(1)[0] == fence_char
                    and len(fm.group(1)) >= fence_len
                    and not fm.group(2).strip()):
                in_fence = False
            continue
        if fm:
            in_fence = True
            fence_char = fm.group(1)[0]
            fence_len = len(fm.group(1))
            continue
        outside.append(line)
    outside_text = "\n".join(outside)
    inline = re.findall(r"`([^`]+)`", outside_text, re.S)

    envs = set(re.findall(
        r"(?<![\w])[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+(?![\w])", text))
    configs = set(re.findall(
        r"(?<![\w.-])(?:[A-Za-z0-9_.-]+/)*"
        r"(?:[A-Za-z0-9_.-]+)\.(?:ya?ml|json|jsonl)\b", text))
    paths = set(re.findall(
        r"(?:~?/)?\.we(?:\/[A-Za-z0-9_.<>*\/-]+)?", text))
    slashes = {
        tok for tok in inline
        if re.fullmatch(r"/[a-z][a-z0-9-]*(?::<name>)?", tok)
    }
    return {
        "env": envs,
        "config-file": configs,
        ".we-path": paths,
        "slash-command": slashes,
    }


def compare_markdown(ru, en):
    ar = parse_markdown(ru)
    be = parse_markdown(en)

    if ar["headings"] != be["headings"]:
        err(f"heading level sequence mismatch: {ru} {ar['headings']}"
            f" != {en} {be['headings']}")
        return ar, be

    labels = ("fences", "tables", "lists", "links")
    for idx, (sr, se) in enumerate(zip(ar["sections"], be["sections"])):
        for label in labels:
            if sr[label] != se[label]:
                err(f"section {idx} {label} mismatch: {ru} {sr[label]}"
                    f" != {en} {se[label]}")

    kr = key_sets(ru)
    ke = key_sets(en)
    for category in kr:
        only_r = sorted(kr[category] - ke[category])
        only_e = sorted(ke[category] - kr[category])
        if only_r or only_e:
            err(f"key parity mismatch ({category}): {ru} only={only_r};"
                f" {en} only={only_e}")
    return ar, be


def man_structure(rel):
    sh = 0
    ss = 0
    th = 0
    with open(os.path.join(root, rel), encoding="utf-8") as fh:
        for line in fh:
            if line.startswith(".TH "):
                th += 1
            elif line.startswith(".SH "):
                sh += 1
            elif line.startswith(".SS "):
                ss += 1
    return {"TH": th, "SH": sh, "SS": ss}


headings_total = 0
fences_total = 0
tables_total = 0
links_total = 0
keys_total = 0
markdown_pairs = 0
man_pairs = 0
pair_count = 0

for ru, en, kind in PAIRS:
    if (not os.path.isfile(os.path.join(root, ru))
            or not os.path.getsize(os.path.join(root, ru))
            or not os.path.isfile(os.path.join(root, en))
            or os.path.getsize(os.path.join(root, en)) == 0):
        continue
    pair_count += 1
    if kind == "markdown":
        markdown_pairs += 1
        ar, be = compare_markdown(ru, en)
        for parsed in (ar, be):
            headings_total += len(parsed["headings"])
            fences_total += sum(
                s["fences"] for s in parsed["sections"])
            tables_total += sum(
                len(s["tables"]) for s in parsed["sections"])
            links_total += len(parsed["links"])
        for rel in (ru, en):
            keys_total += sum(len(v) for v in key_sets(rel).values())
    else:
        man_pairs += 1
        sr = man_structure(ru)
        se = man_structure(en)
        for field in ("TH", "SH", "SS"):
            if sr[field] != se[field]:
                err(f"man structure mismatch ({field}): {ru} {sr[field]}"
                    f" != {en} {se[field]}")
        if sr["TH"] != 1 or se["TH"] != 1:
            err(f"man page must have exactly one .TH: {ru}/{en}")

# Cover each shipped runtime package once in each guide. Package names are
# checked by section, not by mentions in commands or incidental prose.
extension_root = Path(root, "extensions")
shipped = Counter(
    path.parent.name for path in extension_root.glob("*/manifest.yaml")
    if re.search(r"^runtime:[ \t]*(lua|mcp)[ \t]*$",
                 path.read_text(encoding="utf-8"), re.M)
)
if not shipped:
    err("no shipped Lua or MCP extension manifests found")
for rel in GUIDES:
    if not Path(root, rel).is_file():
        continue
    covered = Counter(re.findall(r"^### `([^`]+)`$", read_text(rel), re.M))
    if covered != shipped:
        err(f"extension coverage mismatch: {rel}; "
            f"missing={sorted((shipped - covered).elements())}; "
            f"extra={sorted((covered - shipped).elements())}")

# Release manifest: sources must exist and declare all required artifacts.
manifest_rel = "doc/release/release-docs.tsv"
manifest_path = os.path.join(root, manifest_rel)
manifest_entries = 0
if not os.path.isfile(manifest_path) or os.path.getsize(manifest_path) == 0:
    err(f"missing or empty: {manifest_rel}")
else:
    mdir = os.path.dirname(manifest_path)
    sources = []
    with open(manifest_path, encoding="utf-8") as fh:
        for lineno, line in enumerate(fh, 1):
            stripped = line.strip()
            if not stripped or stripped.startswith("#"):
                continue
            fields = line.rstrip("\n").split("\t")
            if len(fields) < 2 or not fields[0].strip():
                err(f"{manifest_rel}:{lineno}: malformed manifest row")
                continue
            src = fields[0].strip()
            sources.append(os.path.normpath(src))
            guide = os.path.normpath(os.path.join("doc/release", src))
            if guide in GUIDES and (len(fields) != 4 or fields[1] != GUIDES[guide]
                                    or fields[3] != "pdf"):
                err(f"{manifest_rel} must publish {src} as {GUIDES[guide]}.pdf")
            manifest_entries += 1
            resolved = os.path.normpath(os.path.join(mdir, src))
            if not os.path.isfile(resolved) or os.path.getsize(resolved) == 0:
                err(f"release manifest source missing or empty: {src}")
    for required in (
        "../manual/manual.ru.md", "../manual/manual.en.md",
        "../manual/extensions.ru.md", "../manual/extensions.en.md",
        "../manual/extension-user-guide.ru.md", "../manual/extension-user-guide.en.md",
    ):
        if os.path.normpath(required) not in sources:
            err(f"{manifest_rel} must declare {required}")

for msg in errors:
    print(f"docs-i18n-check: FAIL: {msg}", file=sys.stderr)

if fail == 0:
    print(
        "docs-i18n-check: ok "
        f"(pairs={pair_count}, markdown={markdown_pairs}, "
        f"man={man_pairs}, headings={headings_total}, "
        f"fences={fences_total}, tables={tables_total}, "
        f"links={links_total}, keys={keys_total}, "
        f"manifest={manifest_entries})"
    )
sys.exit(fail)
PY
}

self_test() {
  local tmp
  tmp=$(mktemp -d) || return 2
  trap 'rm -rf "${tmp:-}"' EXIT

  make_fixture() {
    local dir=$1
    mkdir -p "$dir/doc/manual" "$dir/doc/man" "$dir/doc/release" "$dir/extensions/example"
    printf 'name: example\nruntime: lua\n' >"$dir/extensions/example/manifest.yaml"
    printf '# Guide\n\n## Lua\n\n### `example`\n' >"$dir/doc/manual/extension-user-guide.ru.md"
    cp "$dir/doc/manual/extension-user-guide.ru.md" "$dir/doc/manual/extension-user-guide.en.md"
    cat >"$dir/README.md" <<'EOF'
# Title RU

## Features

- item `WE_MODEL`, `config.yaml`, `/help`

```bash
we --help
```

## Links

- [manual](doc/manual/manual.ru.md)
- [en](README.en.md)
EOF
    cat >"$dir/README.en.md" <<'EOF'
# Title EN

## Features

- item `WE_MODEL`, `config.yaml`, `/help`

```bash
we --help
```

## Links

- [manual](doc/manual/manual.en.md)
- [ru](README.md)
EOF
    cat >"$dir/doc/manual/manual.ru.md" <<'EOF'
# Manual RU

## Setup

```bash
we --help
```

| Key | Value |
|---|---|
| `WE_MODEL` | model |

### Options

| Option | Purpose |
|---|---|
| `--help` | help |

- item
EOF
    cat >"$dir/doc/manual/manual.en.md" <<'EOF'
# Manual EN

## Setup

```bash
we --help
```

| Key | Value |
|---|---|
| `WE_MODEL` | model |

### Options

| Option | Purpose |
|---|---|
| `--help` | help |

- item
EOF
    cp "$dir/doc/manual/manual.ru.md" "$dir/doc/manual/extensions.ru.md"
    cp "$dir/doc/manual/manual.en.md" "$dir/doc/manual/extensions.en.md"
    cat >"$dir/doc/man/we.ru.1" <<'EOF'
.TH WE 1
.SH NAME
we - tool
.SH SYNOPSIS
we --help
EOF
    cat >"$dir/doc/man/we.1" <<'EOF'
.TH WE 1
.SH NAME
we - tool
.SH SYNOPSIS
we --help
EOF
    printf '../manual/manual.ru.md\tmanual\tRU\n../manual/manual.en.md\tmanual.en\tEN\n../manual/extensions.ru.md\textensions\tRU\tpdf\n../manual/extensions.en.md\textensions.en\tEN\tpdf\n' \
      >"$dir/doc/release/release-docs.tsv"
    printf '../manual/extension-user-guide.ru.md\textension-user-guide\tRU\tpdf\n../manual/extension-user-guide.en.md\textension-user-guide.en\tEN\tpdf\n' \
      >>"$dir/doc/release/release-docs.tsv"
  }

  local fails=0 cases=0
  expect_case() {
    local want=$1 dir=$2 what=$3 pattern=$4 got out
    out=$(bash "$0" --root "$dir" 2>&1)
    got=$?
    cases=$((cases + 1))
    if [ "$got" -ne "$want" ]; then
      echo "docs-i18n-check: FAIL: self-test $what: exit=$got want=$want" >&2
      fails=$((fails + 1))
      return
    fi
    if [ -n "$pattern" ] && ! printf '%s\n' "$out" | grep -q "$pattern"; then
      echo "docs-i18n-check: FAIL: self-test $what: missing '$pattern'" >&2
      fails=$((fails + 1))
    fi
  }

  local base="$tmp/base"
  make_fixture "$base"
  expect_case 0 "$base" "valid fixture" "docs-i18n-check: ok"

  local d
  d="$tmp/missing"; make_fixture "$d"; rm "$d/README.en.md"
  expect_case 1 "$d" "missing pair" "missing or empty: README.en.md"

  d="$tmp/heading"; make_fixture "$d"; printf '\n## Extra\n' >>"$d/doc/manual/manual.en.md"
  expect_case 1 "$d" "heading mismatch" "heading level sequence mismatch"

  d="$tmp/fence"; make_fixture "$d"
  printf '\n```bash\nwe status\n```\n' >>"$d/doc/manual/manual.en.md"
  expect_case 1 "$d" "fence mismatch" "fence"

  d="$tmp/table"; make_fixture "$d"
  sed -i '/^| `--help` | help |$/a | `--version` | version |' \
    "$d/doc/manual/manual.en.md"
  expect_case 1 "$d" "table row mismatch" "tables mismatch"

  d="$tmp/link"; make_fixture "$d"
  sed -i 's|(README.md)|(missing.md)|' "$d/README.en.md"
  expect_case 1 "$d" "broken link" "broken local link"

  d="$tmp/key"; make_fixture "$d"
  sed -i 's/WE_MODEL/WE_OTHER/g' "$d/README.en.md"
  expect_case 1 "$d" "key mismatch" "key parity mismatch"

  d="$tmp/manifest"; make_fixture "$d"
  sed -i '/manual.en.md/d' "$d/doc/release/release-docs.tsv"
  expect_case 1 "$d" "manifest pair" "must declare ../manual/manual.en.md"

  d="$tmp/manifest-ext"; make_fixture "$d"
  sed -i '/extensions.en.md/d' "$d/doc/release/release-docs.tsv"
  expect_case 1 "$d" "manifest extensions pair" "must declare ../manual/extensions.en.md"

  d="$tmp/undocumented"; make_fixture "$d"
  mkdir -p "$d/extensions/new-mcp"
  printf 'name: new-mcp\nruntime: mcp\n' >"$d/extensions/new-mcp/manifest.yaml"
  expect_case 1 "$d" "undocumented extension" "extension coverage mismatch"

  d="$tmp/no-guide-pdf"; make_fixture "$d"
  sed -i '/extension-user-guide.en.md/s/pdf$/odt/' "$d/doc/release/release-docs.tsv"
  expect_case 1 "$d" "missing guide PDF" "as extension-user-guide.en.pdf"

  if [ "$fails" -eq 0 ]; then
    echo "docs-i18n-check: self-test ok ($cases cases)"
    return 0
  fi
  return 1
}

if [ "$SELF" -eq 1 ]; then
  self_test
  exit $?
fi

[ -d "$ROOT" ] || {
  echo "$PROG: no such directory: $ROOT" >&2
  exit 2
}
check_root "$ROOT"
exit $?

# EOF: "check-docs-i18n.sh"
