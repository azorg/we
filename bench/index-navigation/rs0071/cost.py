#!/usr/bin/env python3
# File: "cost.py"
"""Emit a local, snapshot-pinned RS-0071 cost ownership inventory as JSON.

Run from the repository root with the document root as a Git tree path.
Needs only Git and Python; no checkout, builds, package downloads, or services.
"""

import argparse
import fnmatch
import json
import re
import shlex
import subprocess
from collections import Counter
from functools import lru_cache
from pathlib import PurePosixPath

REV = "422cb59cc7720e524adf42bb2bb4c325ed135df2"
GO_HOST = ["internal/idxbroker", "internal/idxstore", "internal/idxsvc"]
ADAPTERS = [
    "internal/cmd/idx*.go", "internal/cmd/ext_index*.go",
    "internal/cmd/tui_index_test.go", "internal/tui/index_command*.go",
    "internal/core/idx_permission_test.go", "pkg/ext/index*.go",
]
SHARED_GO = [
    "internal/cmd/cmd.go", "internal/cmd/doctor.go", "internal/cmd/ext_host.go",
    "internal/cmd/ext_runtime.go", "internal/cmd/help.go", "internal/config/config*.go",
    "internal/config/const.go", "internal/config/defaults.go", "internal/config/flow_test.go",
    "internal/config/pi_setup.go", "internal/config/source_branches.go",
    "internal/core/loop.go", "internal/core/system_prompt_test.go", "internal/perm/service*.go",
    "internal/tui/command_picker.go", "internal/tui/command_registry.go",
    "internal/tui/discoverability_test.go", "internal/tui/interface.go",
    "internal/tui/trust_menu.go", "internal/tui/tui_test.go", "pkg/ext/ext.go", "pkg/ext/lua.go",
    "windows/cmd/we/extensions_windows_test.go",
]
MAP_GENERATORS = ["internal/idxmaps", "tools/indexmaps"]


def git(*args, allow_no_match=False):
    """Run Git without shell expansion or user-facing output decoration."""
    result = subprocess.run(["git", "--no-pager", "--no-replace-objects", *args], capture_output=True)
    if not (allow_no_match and result.returncode == 1):
        result.check_returncode()
    return result.stdout


@lru_cache(maxsize=None)
def blob(path):
    return git("cat-file", "blob", f"{REV}:{path}")


def select(paths, patterns):
    return {path for path in paths for pattern in patterns
            if fnmatch.fnmatchcase(path, pattern) or path.startswith(pattern + "/")}


def physical_lines(data):
    return data.count(b"\n") + int(bool(data) and not data.endswith(b"\n"))


def size(paths):
    return {"files": len(paths), "lines": sum(physical_lines(blob(path)) for path in paths)}


def group(paths, classify):
    return {kind: size({p for p in paths if classify(p) == kind})
            for kind in sorted({classify(p) for p in paths})}


def kind(path, maps):
    if "/testdata/" in path:
        return "fixtures"
    if path.endswith(("_test.go", "_test.lua")):
        return "tests"
    if path.endswith("/doc.lua"):
        return "doc_source"
    if path.startswith(maps + "/"):
        return "generated_maps"
    if PurePosixPath(path).name in {"README.md", "README.txt"}:
        return "generated_docs"
    if path.endswith(".yaml"):
        return "manifests"
    if path.endswith((".go", ".lua")):
        return "code"
    raise ValueError(f"Unclassified path: {path}")


def spec(paths):
    def text(path):
        return blob("doc/SPEC/" + path).decode()

    base = text("SPEC.md")
    req = re.findall(r"(?m)^- `(REQ-IDX-\d+) \(", base)
    ac = re.findall(r"(?m)^\| `(AC-IDX-\d+)` \| ([^\n]+)", text("SPEC-Q-acceptance.md"))
    iface = text("SPEC-D-interfaces.md")
    section = re.search(r"(?ms)^### 2\.4d\..*?(?=^### )", iface).group()
    current, historical = section.split("\nУстарело (", 1)
    security = re.search(r"(?ms)^- `REQ-SEC-052 .*?(?=^- `|^#{1,6} )", text("SPEC-F-security.md")).group()
    security_current, security_historical = security.split("\n  Устарело (", 1)
    markers = re.compile(rb"\b(?:REQ|AC|INV)-IDX-\d+\b|\bREQ-SEC-052\b")
    marked = {p: sum(bool(markers.search(line)) for line in blob(p).split(b"\n"))
              for p in sorted(select(paths, ["doc/SPEC/*.md", "doc/SPEC/*.tsv"]))}
    return {
        "req_idx_definitions": len(set(req)), "retained_maps_req": "REQ-IDX-007",
        "inv_idx_markers_in_spec": len({m for p in marked for m in re.findall(rb"\bINV-IDX-\d+\b", blob(p))}),
        "related_security_req": "REQ-SEC-052",
        "ac_idx_rows": dict(Counter("obsolete" if body.startswith("Устарело") else "current" for _, body in ac)),
        "physical_lines_selected_nonoverlapping_excerpts": {
            "SPEC_REQ-IDX-001_to_020": physical_lines(re.search(r"(?ms)^- `REQ-IDX-001 .*?(?=^### 4\.8\.)", base).group().strip("\n").encode()),
            "SPEC-D_2.4d_current": physical_lines(current.strip("\n").encode()),
            "SPEC-D_2.4d_historical": physical_lines(historical.strip("\n").encode()),
            "SPEC-F_REQ-SEC-052_current": physical_lines(security_current.strip("\n").encode()),
            "SPEC-F_REQ-SEC-052_historical": physical_lines(security_historical.strip("\n").encode()),
            "SPEC-Q_AC-IDX_rows": len(ac),
        },
        "marker_bearing_lines_including_cross_references_not_additive": {p: n for p, n in marked.items() if n},
    }


def modules(paths, owned, classify):
    pins = dict(re.findall(rb"(?m)^\s*([\w./-]+) (v[0-9][^\s]+)", blob("go.mod")))
    # Parse import lines only, in single declarations and grouped Go imports.
    prefixes = sorted((name.decode() for name in pins), key=len, reverse=True)
    direct = set()
    for path in sorted(p for p in owned if p.endswith(".go") and classify(p) == "code"):
        source = blob(path).decode()
        imports = re.findall(r"(?m)^import[ \t]+([^\n(][^\n]*)$", source)
        for block in re.findall(r"(?ms)^import \(\n(.*?)^\)", source):
            imports.extend(block.splitlines())
        for line in imports:
            match = re.match(r'^\s*(?:[\w.]+\s+)?"([^" ]+)"', line)
            if not match:
                continue
            target = match[1]
            if "." not in target.split("/")[0] or target.startswith("github.com/azorg/we/"):
                continue
            direct.add(next(p for p in prefixes if target == p or target.startswith(p + "/")))
    found = {}
    for name in sorted(direct):
        # Both import forms used here: import block with optional alias, or standalone import.
        expr = r'^([[:space:]]+|import[[:space:]]+)([[:alnum:]_.]+[[:space:]]+)?"' + re.escape(name) + r'(/[^" ]+)?"'
        matches = set(git("grep", "-lzE", expr, REV, "--", "*.go").decode().split("\0")) - {""}
        imports = {m.split(":", 1)[1] for m in matches} & paths
        prod = {p for p in imports if p.startswith(("internal/", "pkg/", "cmd/"))
                and not p.endswith("_test.go") and "/testdata/" not in p}
        found[name] = {
            "version": pins[name.encode()].decode(),
            "ownership": "shared direct" if prod - owned else "no other production import observed",
            "dedicated_production_import_files": sorted(prod & owned),
            "other_production_import_files": sorted(prod - owned),
        }
    return {
        "direct": found,
        "shared_sqlite_transitives_named_in_pkg_EXTERNAL_md": {
            name.decode(): pins[name].decode() for name in
            (b"modernc.org/sqlite", b"modernc.org/libc", b"modernc.org/mathutil", b"modernc.org/memory")
        },
        "scope": "Direct imports in dedicated production Go files; selected documented SQLite transitives, not a full module graph. No dedicated-only direct module observed. Shared Lua VM and extension SQLite are not savings from dropping the workspace index.",
    }


def history(pathspec):
    # One hash per non-merge path-touching commit, no rename following.
    return set(git("log", "--format=%H", "--no-merges", "--no-renames", REV, "--", *pathspec).splitlines())


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--research-doc-root", type=PurePosixPath, required=True,
                    help="repository-relative document root in the pinned Git snapshot")
    root = ap.parse_args().research_doc_root
    if root.is_absolute() or not root.parts or ".." in root.parts:
        ap.error("--research-doc-root must be a repository-relative Git tree path")
    maps = str(root / "index")
    bugs = [str(root / "bugs" / name) for name in
            ("????.idx-*.md", "????.index-*.md", "0115.escape-idx.md")]
    upstream = str(root / "bugs" / "0162.lua-swap.md")

    def classify(path):
        return kind(path, maps)

    if git("rev-parse", "--is-shallow-repository").strip() != b"false":
        raise SystemExit("Full Git history is required for path-touch counts")
    tree = git("ls-tree", "-r", "-z", REV).decode().split("\0")
    blobs = {p: meta.split()[2] for meta, p in (item.split("\t", 1) for item in tree if item)
             if meta.split()[0] in {"100644", "100755"}}
    paths = set(blobs)
    mapped_docs = {p for p in paths if p.startswith(maps + "/")}
    if upstream not in paths or not mapped_docs:
        ap.error("--research-doc-root does not identify the document tree in the pinned revision")
    host = select(paths, GO_HOST)
    adapters = select(paths, ADAPTERS)
    providers = select(paths, ["extensions/index-*"])
    fixtures = select(paths, ["internal/cmd/testdata/index-*"])
    retained = select(paths, MAP_GENERATORS) | mapped_docs
    owned = host | adapters | providers | fixtures
    stores = {blobs[p]: p for p in sorted(providers) if p.endswith("/store.lua")}
    bug_paths = select(paths, bugs)
    statuses = {p: re.search(r"(?m)^\| Статус \| ([^|]+)\|", blob(p).decode())[1].strip().split()[0]
                for p in sorted(bug_paths)}
    docs = {
        "handbook_ru_en_authored": ["doc/handbook/*/14-index.md"],
        "handbook_ru_en_generated_embed": ["internal/handbook/content/*/topics/14-index.txt"],
        "skills_mixed_or_generic": [".agents/skills/context-index/SKILL.md", ".agents/skills/index-search/SKILL.md"],
        "research_bench_markdown": ["bench/index-navigation/*.md"],
        "defect_records_selected": bugs,
    }
    changes = {
        "host_and_adapters": GO_HOST + ADAPTERS,
        "providers": ["extensions/index-*"],
        "fixtures": ["internal/cmd/testdata/index-*"],
        "retained_static_maps_generator": MAP_GENERATORS,
        "retained_static_maps_generated": [maps],
        "deleted_predecessors": ["internal/idx", "internal/ext-idx", "internal/tools/idx*.go",
                                 "windows/cmd/we/index_windows_test.go"],
        "defect_records": bugs + [upstream],
        "bench": ["bench/index-navigation"],
    }
    commits = {name: history(patterns) for name, patterns in changes.items()}
    result = {
        "study": "RS-0071", "revision": REV,
        "reproduce": "python3 bench/index-navigation/rs0071/cost.py --research-doc-root " + shlex.quote(str(root)),
        "physical_line_rule": "Tracked regular blobs only; LF-delimited physical lines, including blanks, comments and an unterminated last line. One count per tracked path (not deduplicated). Docs and fixtures are separate from code/testing.",
        "dynamic": {
            "total": group(owned, classify),
            "go_host": {p: group(select(paths, [p]), classify) for p in GO_HOST},
            "adapters_including_cli_static_maps_hook": group(adapters, classify),
            "external_providers": group(providers, classify),
            "per_provider": {p: group(select(paths, [p]), classify)
                             for p in sorted({str(PurePosixPath(f).parent) for f in providers})},
            "fixtures": size(fixtures),
            "store_lua_duplicate_check": {"path_weighted": size({p for p in providers if p.endswith("/store.lua")}),
                                          "distinct_blobs": size(set(stores.values()))},
        },
        "retained_static_maps": group(retained, classify),
        "shared_go_integration_whole_files_not_chargeable": group(select(paths, SHARED_GO), classify),
        "other_docs_selected": {name: size(select(paths, patterns)) for name, patterns in docs.items()},
        "spec": spec(paths),
        "modules": modules(paths, owned, classify),
        "defects": {"selected_by_path": len(statuses), "status_at_snapshot": dict(Counter(statuses.values())),
                    "records": statuses, "related_upstream_shared_not_counted": upstream},
        "history": {"rule": "Non-merge git log path touches at revision, includes docs/tests in selected paths, not author time or all conceptual changes. Rows overlap; one commit can touch multiple groups. No rename following.",
                    "rows": {name: {"pathspec": changes[name], "commits": len(hashes)} for name, hashes in commits.items()},
                    "union_current_dynamic": len(commits["host_and_adapters"] | commits["providers"] | commits["fixtures"]),
                    "union_current_and_predecessors": len(commits["host_and_adapters"] | commits["providers"] | commits["fixtures"] | commits["deleted_predecessors"])},
        "limits": [
            "Whole-file footprint, not deletion estimate. Static maps, their generator/gate, and shared Go/extension/security plumbing still serve other work. idx.go includes the static maps CLI hook; no whole-file charge of mixed integration paths.",
            "Selected docs and bug records are not exhaustive: scattered mixed-topic manuals, trace text beyond marker lines, audits, debt, and undocumented defects are not charged. Bench is research, not shipped code.",
            "No inference of engineering hours, money, incident rate, CPU/RSS, binary delta, or savings from replacing persistent storage with on-demand analysis. Analyzer and adapter costs are not all costs of persistence.",
        ],
    }
    print(json.dumps(result, ensure_ascii=False, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()

# EOF: "cost.py"
