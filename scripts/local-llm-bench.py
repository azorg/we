#!/usr/bin/env python3
"""File: "local-llm-bench.py"

Local LLM calibration benchmark for subagent delegation.

Discovers every local LLM from the we configuration (`we models list --json`),
measures its endpoint over the configured network (overlay IPv6 or loopback)
and derives scheduling weights and task-size caps:

  * connect time and /v1/models round-trip (network health);
  * TTFT and decode tokens/s on a short greedy non-thinking answer;
  * prefill tokens/s on a ~1.2k-token prompt;
  * coverage estimate: prompt tokens and output tokens that fit the
    prefill/decode time budgets.

Model selection (local LLM) is derived from config, not hardcoded:
  power-watts > 0, or energy-j-per-token > 0, or a plain-http base URL.

Weights:
  speed weight   = decode_tps / best decode_tps      (host priority)
  prefill weight = prefill_tps / best prefill_tps
Caps:
  prompt cap = floor(prefill_tps * prefill_budget_s)
  output cap = min(floor(decode_tps * decode_budget_s), output_cap_max)

Output: Markdown table (stdout / --md-out) and raw JSON (--json-out).

Usage: scripts/local-llm-bench.py [--we bin/we] [--models-json FILE]
  [--filter SUBSTR] [--short-runs N] [--prefill-tokens N]
  [--prefill-budget-s S] [--decode-budget-s S] [--output-cap-max N]
  [--md-out FILE] [--json-out FILE] [--timeout-s S]
Exit codes: 0 - ok, 1 - environment error, 2 - usage error.
All messages and comments are English. No secrets are read or printed.
"""
import argparse
import http.client
import json
import math
import os
import random
import socket
import statistics
import subprocess
import sys
import time
import urllib.parse

SHORT_PROMPT = ("Write the integers from 1 to 64 separated by commas. "
                "Output only the numbers, no other text.")

FILLER_WORDS = ["alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf",
                "hotel", "india", "juliet", "kilo", "lima", "mike", "november",
                "oscar", "papa", "quebec", "romeo", "sierra", "tango"]


def parse_url(url):
    """Return (host, port, base_path) for an OpenAI-compatible base URL."""
    u = urllib.parse.urlsplit(url)
    if not u.hostname:
        raise ValueError("base URL has no host: %r" % url)
    port = u.port or (443 if u.scheme == "https" else 80)
    path = u.path.rstrip("/")
    if not path.endswith("/v1"):
        path = path + "/v1" if path else "/v1"
    return u.hostname, port, path


def is_local_model(m):
    """True for a local LLM entry derived from config fields."""
    try:
        if float(m.get("power-watts") or 0) > 0:
            return True
        if float(m.get("energy-j-per-token") or 0) > 0:
            return True
    except (TypeError, ValueError):
        pass
    url = (m.get("base-url") or "").strip().lower()
    return url.startswith("http://")


def load_models(args):
    if args.models_json:
        with open(args.models_json, encoding="utf-8") as fh:
            return json.load(fh)
    we = args.we
    if not we or not os.path.exists(we):
        we = "we"
    out = subprocess.run([we, "models", "list", "--json"],
                         capture_output=True, text=True, check=False)
    if out.returncode != 0:
        raise RuntimeError("`%s models list --json` failed: %s"
                           % (we, out.stderr.strip()[:300]))
    return json.loads(out.stdout)


def connect_time(host, port, timeout, n=3):
    vals = []
    for _ in range(n):
        t0 = time.perf_counter()
        sock = socket.create_connection((host, port), timeout=timeout)
        vals.append(time.perf_counter() - t0)
        sock.close()
    return statistics.median(vals)


def models_rtt(host, port, base, timeout, n=3):
    vals = []
    for _ in range(n):
        t0 = time.perf_counter()
        conn = http.client.HTTPConnection(host, port, timeout=timeout)
        conn.request("GET", base + "/models")
        resp = conn.getresponse()
        resp.read()
        vals.append(time.perf_counter() - t0)
        conn.close()
    return statistics.median(vals)


def stream_chat(host, port, base, model, messages, max_tokens, timeout):
    """One streaming chat completion; returns timing, usage and server timings."""
    body = {
        "model": model,
        "messages": messages,
        "max_tokens": max_tokens,
        "temperature": 0,
        "stream": True,
        "stream_options": {"include_usage": True},
        "chat_template_kwargs": {"enable_thinking": False},
    }
    payload = json.dumps(body).encode()
    conn = http.client.HTTPConnection(host, port, timeout=timeout)
    t0 = time.perf_counter()
    conn.request("POST", base + "/chat/completions", payload,
                 {"Content-Type": "application/json"})
    resp = conn.getresponse()
    if resp.status != 200:
        raise RuntimeError("HTTP %d: %s"
                           % (resp.status, resp.read(400).decode("utf-8", "replace")))
    t_first = None
    t_last = None
    usage = {}
    timings = None
    while True:
        line = resp.readline()
        if not line:
            break
        line = line.strip()
        if not line.startswith(b"data:"):
            continue
        data = line[5:].strip()
        if data == b"[DONE]":
            break
        obj = json.loads(data)
        if obj.get("usage"):
            usage = obj["usage"]
        if obj.get("timings"):
            timings = obj["timings"]
        choices = obj.get("choices") or []
        if choices:
            delta = choices[0].get("delta") or {}
            if (delta.get("content") or delta.get("reasoning")
                    or delta.get("reasoning_content")):
                now = time.perf_counter()
                if t_first is None:
                    t_first = now
                t_last = now
    t_end = time.perf_counter()
    conn.close()
    return {
        "t_total": t_end - t0,
        "ttft": (t_first - t0) if t_first else None,
        "decode_s": (t_last - t_first) if (t_first and t_last) else 0.0,
        "usage": usage,
        "timings": timings,
    }


def long_prompt(target_tokens, seed):
    rnd = random.Random(seed)
    words = [rnd.choice(FILLER_WORDS) + str(i % 97)
             for i in range(max(64, int(target_tokens * 0.75)))]
    words.insert(len(words) // 2, "The special code is 4711.")
    return ("Read the following log and answer the question at the end.\n\n"
            + " ".join(words)
            + "\n\nQuestion: what is the special code? Answer with digits only.")


def bench_host(m, short_runs, prefill_tokens, timeout):
    host, port, base = parse_url(m["base-url"])
    res = {"host": host, "port": port, "base_path": base,
           "reachable": True, "short": [], "prefill": []}
    try:
        res["connect_s"] = connect_time(host, port, timeout)
        res["models_rtt_s"] = models_rtt(host, port, base, timeout)
        for _ in range(short_runs):
            out = stream_chat(host, port, base, m["model"],
                              [{"role": "user", "content": SHORT_PROMPT}],
                              256, timeout)
            comp = out["usage"].get("completion_tokens", 0)
            tps = None
            if out["decode_s"] > 0 and comp > 1:
                tps = (comp - 1) / out["decode_s"]
            res["short"].append({
                "ttft": out["ttft"], "t_total": out["t_total"], "tps": tps,
                "completion_tokens": comp,
                "prompt_tokens": out["usage"].get("prompt_tokens", 0),
                "server_tps": (out["timings"] or {}).get("predicted_per_second"),
            })
        for i in range(2):
            text = long_prompt(prefill_tokens, 100 + i)
            out = stream_chat(host, port, base, m["model"],
                              [{"role": "user", "content": text}], 24, timeout)
            pt = out["usage"].get("prompt_tokens", 0)
            res["prefill"].append({
                "prompt_tokens": pt, "ttft": out["ttft"],
                "prefill_tps": (pt / out["ttft"]) if out["ttft"] else None,
                "completion_tokens": out["usage"].get("completion_tokens", 0),
                "server_prompt_tps": (out["timings"] or {}).get("prompt_per_second"),
            })
    except (OSError, RuntimeError, ValueError, json.JSONDecodeError) as exc:
        res["reachable"] = False
        res["error"] = str(exc)[:200]
    return res


def med(values):
    vals = [v for v in values if v is not None]
    return statistics.median(vals) if vals else None


def round_down_nice(n):
    if not n or n <= 0:
        return 0
    if n < 100:
        return int(math.floor(n / 10.0) * 10)
    digits = int(math.floor(math.log10(n)))
    step = 10 ** (digits - 1)
    return int(math.floor(n / step) * step)


def summarize(models, raw, args):
    """Compute medians, weights and caps for every measured model."""
    rows = []
    for m in models:
        ref = m["ref"]
        r = raw[ref]
        row = {
            "ref": ref, "provider": m.get("provider"), "model": m.get("model"),
            "name": m.get("name"), "base_url": m.get("base-url"),
            "context_window": m.get("context-window"),
            "max_tokens": m.get("max-tokens"),
            "power_watts": m.get("power-watts"),
            "energy_j_per_token": m.get("energy-j-per-token"),
            "reachable": r["reachable"],
        }
        if r["reachable"]:
            short, prefill = r["short"], r["prefill"]
            row["connect_ms"] = round(r["connect_s"] * 1000, 1)
            row["models_rtt_ms"] = round(r["models_rtt_s"] * 1000, 1)
            row["ttft_s"] = round(med([x["ttft"] for x in short]) or 0, 3)
            row["decode_tps"] = round(med([x["tps"] for x in short]) or 0, 1)
            row["prefill_tps"] = round(med([x["prefill_tps"] for x in prefill]) or 0, 1)
            row["short_total_s"] = round(med([x["t_total"] for x in short]) or 0, 2)
            row["samples_short"] = len(short)
            row["samples_prefill"] = len(prefill)
            row["prefill_prompt_tokens"] = med([x["prompt_tokens"] for x in prefill])
        else:
            row["error"] = r.get("error", "unreachable")
        rows.append(row)

    best_decode = max([r.get("decode_tps") or 0 for r in rows] or [0])
    best_prefill = max([r.get("prefill_tps") or 0 for r in rows] or [0])
    for row in rows:
        if not row["reachable"]:
            row["speed_weight"] = 0.0
            row["prefill_weight"] = 0.0
            row["prompt_cap_tokens"] = 0
            row["output_cap_tokens"] = 0
            row["class"] = "down"
            continue
        row["speed_weight"] = round(row["decode_tps"] / best_decode, 2) if best_decode else 0.0
        row["prefill_weight"] = round(row["prefill_tps"] / best_prefill, 2) if best_prefill else 0.0
        row["prompt_cap_tokens"] = round_down_nice(
            row["prefill_tps"] * args.prefill_budget_s)
        row["output_cap_tokens"] = min(
            round_down_nice(row["decode_tps"] * args.decode_budget_s),
            args.output_cap_max)
        row["class"] = "fast" if row["speed_weight"] >= 0.5 else "slow"
    rows.sort(key=lambda r: (-r["speed_weight"], -r["prefill_weight"], r["ref"]))
    return rows


def md_table(headers, rows):
    out = ["| " + " | ".join(headers) + " |",
           "|" + "|".join(["---"] * len(headers)) + "|"]
    for row in rows:
        out.append("| " + " | ".join(str(c) for c in row) + " |")
    return "\n".join(out)


def node_label(r):
    """Derive a short node label from the model name or provider."""
    name = r.get("name") or ""
    if "(" in name and ")" in name:
        inside = name[name.index("(") + 1:name.rindex(")")]
        node = inside.split(",")[0].strip()
        if node:
            return node
    return r.get("provider") or "-"


def render_markdown(rows, cloud, args):
    local_rows = []
    for r in rows:
        local_rows.append([
            r["provider"], r["model"], node_label(r),
            r.get("context_window") or "-",
            r.get("connect_ms", "-"), r.get("models_rtt_ms", "-"),
            r.get("ttft_s", "-"), r.get("decode_tps", "-"),
            r.get("prefill_tps", "-"),
            r.get("speed_weight", "-"), r.get("prefill_weight", "-"),
            r.get("prompt_cap_tokens", "-"), r.get("output_cap_tokens", "-"),
            r.get("class", "-"),
            ("%s" % (round(r["energy_j_per_token"], 4)
                     if r.get("energy_j_per_token") else "-")),
            r.get("reachable"),
        ])
    parts = []
    parts.append("# Local LLM calibration (%s)" % time.strftime("%Y-%m-%d %H:%M %Z"))
    parts.append("")
    parts.append("Hosts measured over the configured endpoints (overlay or "
                 "loopback). Short task: 64-number greedy non-thinking answer "
                 "(%d runs, median); prefill: ~%d-token prompt (2 runs, median). "
                 "Budgets: prefill %ss, decode %ss, output cap %s tokens."
                 % (args.short_runs, args.prefill_tokens,
                    args.prefill_budget_s, args.decode_budget_s,
                    args.output_cap_max))
    parts.append("")
    parts.append(md_table([
        "Provider", "Model", "Node", "ctx", "connect ms", "RTT ms", "TTFT s",
        "decode tok/s", "prefill tok/s", "speed weight", "prefill weight",
        "prompt cap", "output cap", "class", "J/tok", "reachable",
    ], local_rows))
    if cloud:
        crows = [[c.get("provider"), c.get("model"), c.get("context-window") or "-",
                  c.get("max-tokens") or "-", c.get("input-cost") or "-",
                  c.get("output-cost") or "-", c.get("currency") or "-"]
                 for c in cloud]
        parts.append("")
        parts.append("## Cloud LLM from config (inventory, not probed)")
        parts.append("")
        parts.append(md_table(["Provider", "Model", "ctx", "max-tokens",
                               "in cost/1M", "out cost/1M", "currency"], crows))
    return "\n".join(parts) + "\n"


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--we", default="bin/we", help="we binary for `models list --json`")
    ap.add_argument("--models-json", default="", help="pre-read `we models list --json` output")
    ap.add_argument("--filter", default="", help="only refs containing this substring")
    ap.add_argument("--short-runs", type=int, default=3)
    ap.add_argument("--prefill-tokens", type=int, default=1200)
    ap.add_argument("--prefill-budget-s", type=float, default=5.0)
    ap.add_argument("--decode-budget-s", type=float, default=20.0)
    ap.add_argument("--output-cap-max", type=int, default=2048)
    ap.add_argument("--timeout-s", type=float, default=180.0)
    ap.add_argument("--md-out", default="")
    ap.add_argument("--json-out", default="")
    args = ap.parse_args(argv)

    try:
        models = load_models(args)
    except (OSError, RuntimeError, ValueError) as exc:
        print("local-llm-bench: %s" % exc, file=sys.stderr)
        return 1
    local = [m for m in models if is_local_model(m)
             and (not args.filter or args.filter in m.get("ref", ""))]
    cloud = [m for m in models if not is_local_model(m)]
    if not local:
        print("local-llm-bench: no local LLM entries in configuration", file=sys.stderr)
        return 1
    raw = {}
    for m in local:
        print("== %s (%s)" % (m["ref"], m.get("base-url")), file=sys.stderr, flush=True)
        raw[m["ref"]] = bench_host(m, args.short_runs, args.prefill_tokens,
                                   args.timeout_s)
        state = "ok" if raw[m["ref"]]["reachable"] else "down: %s" % raw[m["ref"]].get("error")
        print("   %s" % state, file=sys.stderr, flush=True)
    rows = summarize(local, raw, args)
    markdown = render_markdown(rows, cloud, args)
    if args.md_out:
        with open(args.md_out, "w", encoding="utf-8") as fh:
            fh.write(markdown)
    if args.json_out:
        with open(args.json_out, "w", encoding="utf-8") as fh:
            json.dump({"measured_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
                       "budgets": {"prefill_budget_s": args.prefill_budget_s,
                                   "decode_budget_s": args.decode_budget_s,
                                   "output_cap_max": args.output_cap_max,
                                   "short_runs": args.short_runs,
                                   "prefill_tokens": args.prefill_tokens},
                       "local": rows, "cloud": cloud, "raw": raw}, fh, indent=1)
    sys.stdout.write(markdown)
    return 0


if __name__ == "__main__":
    sys.exit(main())
