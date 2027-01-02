#!/usr/bin/env python3
# File: "product.py"
"""Offline RS-0075 bridge: registered agent idx, CLI JSON, and two encodings."""

import argparse
import base64
from datetime import datetime, timezone
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
from itertools import groupby

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]
PROVIDERS = {"go": "go", "lua": "lua", "c": "c-family", "rust": "rust"}
MARKER = b"...[truncated]"
RICH_LEGEND = "records.common applies to all rows; records.columns names their values; records.groups holds [path, rows] in order; null cells mean absent."
LOCATION_LEGEND = "g: [path, locations] groups in order; locations are 1-based refs lines or inclusive [start,end] ranges; t means truncated."


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def encode(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode()


def run(argv, cwd, env, timeout=300):
    proc = subprocess.run(argv, cwd=cwd, env=env, capture_output=True, timeout=timeout)
    if proc.returncode:
        # Never echo subprocess streams or machine-specific paths into evidence.
        raise RuntimeError(f"{Path(argv[0]).name} failed: exit {proc.returncode}, "
                           f"stdout {len(proc.stdout)} bytes, stderr {len(proc.stderr)} bytes")
    return proc.stdout


def rich(reply, rows):
    # Keep the envelope and every row field. Factor constant columns once per
    # reply; only group consecutive runs so source row order is recoverable.
    fields = sorted(set().union(*(r.keys() for r in rows)) - {"path"})
    common = {k: rows[0][k] for k in fields if k in rows[0] and all(k in r and r[k] == rows[0][k] for r in rows)}
    columns = [k for k in fields if k not in common]
    assert all(v is not None for r in rows for v in r.values())
    wrapped = {**reply, "records": {"common": common, "columns": columns, "groups": [
        [p, [[r.get(k) for k in columns] for r in grp]] for p, grp in groupby(rows, key=lambda r: r["path"])]}}
    raw = encode(wrapped)
    decoded = json.loads(raw)
    records = decoded["records"]
    unpacked = [{"path": path, **records["common"], **{k: v for k, v in zip(records["columns"], row, strict=True)
                                                       if v is not None}}
                for path, block in records["groups"] for row in block]
    decoded["records"] = unpacked if reply["records"] is not None else None
    if reply["records"] is None:
        # Preserve the wire distinction between null and an empty list.
        wrapped["records"] = None
        raw = encode(wrapped)
        decoded = json.loads(raw)
    assert decoded == reply
    return raw


def location(record, action):
    if action == "refs":
        n = record.get("line") or record.get("start")
        assert n and n > 0
        return n
    a = record.get("start")
    assert a and a > 0
    return [a, max(a, record.get("end", 0))]


def locate(rows, action):
    return [(r["path"], location(r, action)) for r in rows]


def as_text(locations, truncated):
    lines = [f"{p}:{n if isinstance(n, int) else f'{n[0]}-{n[1]}'}".encode() for p, n in locations]
    return b"\n".join((lines or [b"no matches"]) + ([MARKER] if truncated else []))


def loc_json(locations, truncated):
    reply = {"g": [[p, [n for _, n in grp]] for p, grp in groupby(locations, key=lambda row: row[0])]}
    if truncated:
        reply["t"] = True
    raw = encode(reply)
    decoded = json.loads(raw)
    assert [(p, n) for p, block in decoded["g"] for n in block] == locations
    assert decoded.get("t", False) == truncated
    return raw


def anchor_count(locations, anchors):
    return sum(any(p == path and (line == n if isinstance(n, int) else n[0] <= line <= n[1])
                   for p, n in locations) for path, line in anchors)


def measure(case, raw, budget, default_bytes, scope):
    data = base64.b64decode(raw["json"], validate=True)
    assert data.endswith(b"\n")
    payload = data[:-1]
    reply = json.loads(payload)
    rows = reply["records"] or []
    truncated = reply["truncated"]
    assert reply["status"] == "complete" and isinstance(truncated, bool)
    assert raw["exit"] == (0 if rows else 1)
    bad = [r for r in rows if not (r["path"] in scope and r["status"] == "complete" and not r.get("truncated")
               and r["language"] in {case["language"], case["provider"]} and r["provider"] == case["provider"])]
    assert not bad, (case["id"], len(bad))
    locations = locate(rows, case["action"])
    text = base64.b64decode(raw["text"], validate=True)
    budget_text = base64.b64decode(raw["budget_text"], validate=True)
    expected = as_text(locations, truncated)
    assert len(expected) <= default_bytes and text == expected, case["id"]
    cut = len(text) > budget
    assert budget_text == (text[:budget] + b"\n" + MARKER if cut else text)
    # A torn location must not be scored as an intact row, even if its prefix
    # looks like a syntactically valid but shorter line range.
    complete = len(locations)
    if cut:
        prefix = text[:budget]
        complete = min(complete, prefix.count(b"\n") + (text[budget:budget+1] == b"\n"))
    compact = rich(reply, rows)
    loc = loc_json(locations, truncated)
    fields = sorted(set().union(*(r.keys() for r in rows)) - {"path", "start", "end", "line"})
    info = {
        "id": case["id"], "action": case["action"], "language": case["language"],
        "rows": len(rows), "row_truncated": truncated, "cli_status": reply["status"],
        "rows_with_owner": sum(bool(r.get("owner")) for r in rows),
        "rows_with_name": sum(bool(r.get("name")) for r in rows),
        "non_location_record_fields": fields,
        "distinct_locations": len({encode(row) for row in locations}),
        "anchors_expected": len(case["anchors"]), "anchors_in_records": anchor_count(locations, case["anchors"]),
        "anchors_in_budget_text": anchor_count(locations[:complete], case["anchors"]),
        "byte_cut": cut, "partial_location_at_cut": cut and complete < len(locations) and not (
            text[:budget].endswith(b"\n") or text[budget:budget+1] == b"\n"),
        "whole_locations_in_budget_text": complete,
        "budget_text_has_marker": budget_text.endswith(MARKER),
        "bytes": dict(text=len(text), cli_json=len(payload), rich=len(compact), location=len(loc),
                      budget_text=len(budget_text)),
        "full_reply_fits_budget": dict(text=not cut, cli_json=len(payload) <= budget, rich=len(compact) <= budget,
                                       location=len(loc) <= budget),
    }
    return info, rows


def summarize(rows):
    totals = {k: sum(r["bytes"][k] for r in rows) for k in rows[0]["bytes"]}
    def saving(candidate, baseline):
        return round(100 * (1 - totals[candidate] / totals[baseline]), 2)
    return {"cases": len(rows), "bytes": totals, "rich_vs_json_savings_pct": saving("rich", "cli_json"),
            "location_vs_text_savings_pct": saving("location", "text"),
            "rich_vs_text_change_pct": -saving("rich", "text")}


def benchmark(args, tmp, frozen):
    plan = json.loads(frozen)
    revision = plan["revision"]
    src, home = tmp / "src", tmp / "home"
    src.mkdir()
    home.mkdir()
    env = dict(PATH=os.defpath, HOME=str(home), LC_ALL="C", TZ="UTC", WE_OFFLINE="1",
               GIT_NO_LAZY_FETCH="1", GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
               WE_MANAGED_POLICY=str(home / "managed.yaml"), WE_AGENT_DIR=str(tmp / "agent"),
               WEIDX_STORE_DIR=str(tmp / "store"), WEIDX_QUOTA_MB="128",
               **{f"XDG_{k}_HOME": str(home / k.lower()) for k in ("CONFIG", "DATA", "CACHE", "STATE")})

    def git(*argv):
        return run(["git", "--no-replace-objects", *argv], REPO, env)

    with tarfile.open(fileobj=io.BytesIO(git("archive", revision, "cmd", "internal", "pkg", "version", "redact",
                                           "VERSION.txt", "go.mod", "go.sum"))) as archive:
        archive.extractall(src, filter="data")
    task_bytes = (HERE / "tasks.json").read_bytes()
    assert sha(task_bytes) == plan["tasks_sha256"]
    tasks = {t["id"]: t for t in json.loads(task_bytes)["tasks"] if t["id"] in plan["task_ids"]}
    assert set(tasks) == set(plan["task_ids"])
    assert {rel for t in tasks.values() if t["repo"] == "linux" for rel in t["scope"]} == set(plan["linux_sha256"])
    sources, providers, expected = {}, {}, {}
    ws = tmp / "workspace"
    for task in tasks.values():
        lang = task["language"]
        provider = PROVIDERS[lang]
        expected[provider] = sum(Path(p).suffix == ".lua" for p in task["scope"]) if lang == "lua" else len(task["scope"])
        ext = tmp / "agent" / "ext" / f"index-{provider}"
        ext.mkdir(parents=True)
        providers[provider] = {}
        for name in ("manifest.yaml", "main.lua", "store.lua"):
            content = git("show", f"{revision}:extensions/index-{provider}/{name}")
            (ext / name).write_bytes(content)
            providers[provider][name] = sha(content)
        for rel in task["scope"]:
            if task["repo"] == "we":
                source = git("show", f"{revision}:{rel}")
            else:
                source = (args.linux_tree / rel).read_bytes()
                assert sha(source) == plan["linux_sha256"][rel], rel
            target = ws / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(source)
            sources[rel] = dict(sha256=sha(source), bytes=len(source), lines=len(source.splitlines()))

    cases = {}
    config = plan["comparison"]
    for c in plan["cases"]:
        task = tasks[c["task"]]
        lang = task["language"]
        scope = task["scope"]
        assert all(p in scope and 1 <= n <= sources[p]["lines"] for p, n in c["anchors"])
        cases[c["id"]] = dict(c, language=lang, provider=PROVIDERS[lang], limit=config["row_limit"])
    assert len(cases) == 12 and len({(c["language"], c["action"]) for c in cases.values()}) == 12
    control = config["row_limit_control"]
    repeats = [dict(c, id=id + "-coverage", limit=config["coverage_probe_limit"]) for id, c in cases.items()]
    repeats.append(dict(cases[control["case"]], id="row-limit-control", limit=control["limit"]))
    # Supplemental stress after the frozen primary run showed no byte cuts.
    repeats.append(dict(cases["c-file"], id="byte-cut-control", budget=1024))
    all_cases = cases | {c["id"]: c for c in repeats}
    inputs, results = tmp / "plan.json", tmp / "results.json"
    inputs.write_bytes(encode({"budget": config["byte_budget"], "cases": list(all_cases.values())}))
    template = (HERE / "product_probe_test.go.in").read_bytes()
    # Compile just this harness with production files in the disposable snapshot.
    for test in (src / "internal/cmd").glob("*_test.go"):
        test.unlink()
    (src / "internal/cmd/product_probe_test.go").write_bytes(template)
    go = str(args.go or shutil.which("go") or "go")
    build_env = dict(GOENV="off", GOWORK="off", GOTOOLCHAIN="local", GOPROXY="off", GOSUMDB="off",
                     GOVCS="*:off", CGO_ENABLED="0")
    for k in ("HOME", "PATH", "GOPATH", "GOMODCACHE", "GOCACHE", "XDG_CACHE_HOME"):
        if k in os.environ:
            build_env[k] = os.environ[k]
    caches = json.loads(run([go, "env", "-json", "GOMODCACHE", "GOCACHE"], src, build_env))
    build_env = {**build_env, **env, **caches, "RS0074_ROOT": str(ws), "RS0074_PLAN": str(inputs),
                 "RS0074_RESULTS": str(results)}
    version = run([go, "version"], src, build_env).decode().strip()
    run([go, "test", "-mod=readonly", "-trimpath", "-buildvcs=false", "-count=1", "-run",
         "^TestRS0074ProductProbe$", "./internal/cmd"], src, build_env)
    raw = json.loads(results.read_bytes())
    assert raw["default_row_limit"] == config["row_limit"]
    for stage in ("built", "fresh", "after"):
        summary = raw[stage]
        assert not summary.get("partial") and not summary.get("stale")
        counts = {p["id"]: p.get("files", 0) for p in summary["providers"]}
        assert counts == expected, (stage, counts, expected)
        assert all(p["status"] == "complete" and (stage == "built" or p["state"] == "fresh")
                   for p in summary["providers"])

    measured = {}
    for r in raw["rows"]:
        case = all_cases[r["id"]]
        measured[r["id"]] = measure(case, r, case.get("budget", config["byte_budget"]),
                                    raw["default_output_bytes"], tasks[case["task"]]["scope"])
    assert set(measured) == set(all_cases)
    primary = []
    for id in cases:
        info, rows = measured[id]
        higher, high_rows = measured[id + "-coverage"]
        assert not higher["row_truncated"] and len(high_rows) < config["coverage_probe_limit"]
        assert high_rows[:len(rows)] == rows
        info["rows_at_500"] = len(high_rows)
        info["more_rows_at_500"] = len(high_rows) - len(rows)
        info["anchors_at_500"] = higher["anchors_in_records"]
        info["row_limit_signal_matches_probe"] = info["row_truncated"] == bool(info["more_rows_at_500"])
        primary.append(info)
    control_info, control_rows = measured["row-limit-control"]
    assert control_rows == measured[control["case"]][1][:control["limit"]]
    assert control_info["row_truncated"] and control_info["budget_text_has_marker"] and not control_info["byte_cut"]
    byte_info, byte_rows = measured["byte-cut-control"]
    assert byte_rows == measured["c-file"][1]
    assert byte_info["byte_cut"] and byte_info["budget_text_has_marker"] and not byte_info["row_truncated"]
    byte_info["byte_budget"] = all_cases["byte-cut-control"]["budget"]
    return dict(study="RS-0075 / RS-0074 production idx payload bridge", revision=revision,
                utc=datetime.now(timezone.utc).isoformat(timespec="seconds"), go=version,
                freeze_sha256=sha(frozen), runner_sha256=sha(Path(__file__).read_bytes()), probe_sha256=sha(template),
                sources=sources, providers=providers, indexed_files=expected, build_records=raw["built"]["records"],
                fresh_before_after=True,
                default_output_bytes=raw["default_output_bytes"], byte_budget=config["byte_budget"],
                legends=dict(rich=RICH_LEGEND, location=LOCATION_LEGEND),
                legend_bytes=dict(rich=len(RICH_LEGEND.encode()), location=len(LOCATION_LEGEND.encode())),
                primary=primary, row_limit_control=control_info, supplemental_byte_cut_control=byte_info,
                totals=summarize(primary),
                by_action={action: summarize([r for r in primary if r["action"] == action])
                           for action in ("sym", "file", "refs")})


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--linux-tree", required=True, type=Path, help="existing public Linux 7.3.11 tree")
    p.add_argument("--go", type=Path, help="Go 1.27.5 binary; modules must already be cached")
    p.add_argument("--out", required=True, type=Path, help="new path for sanitized evidence")
    args = p.parse_args()
    if args.out.exists():
        p.error("--out must not exist")
    with tempfile.TemporaryDirectory(prefix="rs0075-product-", dir="/tmp") as tmp:
        evidence = benchmark(args, Path(tmp), (HERE / "product-freeze.json").read_bytes())
    with args.out.open("x", encoding="utf-8") as f:
        json.dump(evidence, f, ensure_ascii=False, indent=2)
        f.write("\n")
    print(json.dumps(evidence["totals"], sort_keys=True))


if __name__ == "__main__":
    main()

# EOF: "product.py"
