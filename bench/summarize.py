#!/usr/bin/env python3
# File: "summarize.py"
"""Summarize a bench-suite session into mean±sd tables (report helper)."""

import json
import statistics as st
import sys
from collections import defaultdict
from pathlib import Path


def fmt(v):
    return f"{v:.1f}" if abs(v) >= 10 else f"{v:.2f}"


def main():
    path = Path(sys.argv[1] if len(sys.argv) > 1 else
                "build/bench-suite/20261221T154311Z-main/results.jsonl")
    rows = [json.loads(line) for line in path.read_text().splitlines() if line.strip()]
    print("total:", len(rows), "correct:", sum(r["correct"] for r in rows))
    agg = defaultdict(list)
    for r in rows:
        agg[(r["task"], r["agent"])].append(r)

    def ms(rs, k):
        vals = [r[k] for r in rs]
        return st.mean(vals), (st.stdev(vals) if len(vals) > 1 else 0.0)

    print(f"{'task':4} {'agent':10} {'pass':4} {'wall':12} {'steps':10} {'tools':6} "
          f"{'tokens':14} {'input':13} {'cache':8} {'output':8} {'tx/rx':14} {'cost':10}")
    for (t, a), rs in sorted(agg.items()):
        w = ms(rs, "wall")
        s = ms(rs, "steps")
        tk = ms(rs, "total")
        inp = ms(rs, "input")
        tc = st.mean([r["tool_calls"] for r in rs])
        cr = st.mean([r["cache_read"] for r in rs])
        o = st.mean([r["output"] for r in rs])
        tx = st.mean([r["wire_tx_kib"] for r in rs])
        rx = st.mean([r["wire_rx_kib"] for r in rs])
        c = st.mean([r["cost"] for r in rs])
        p = sum(r["correct"] for r in rs)
        print(f"{t:4} {a:10} {p}/3  {fmt(w[0])}±{fmt(w[1]):<7} {fmt(s[0])}±{fmt(s[1]):<5} "
              f"{fmt(tc):<6} {fmt(tk[0])}±{fmt(tk[1]):<8} {fmt(inp[0])}±{fmt(inp[1]):<7} "
              f"{fmt(cr):<8} {fmt(o):<8} {fmt(tx)}/{fmt(rx):<8} {c:.6f}")

    # per-level aggregate
    print()
    lvl = defaultdict(list)
    for r in rows:
        lvl[r["level"]].append(r)
    print("by level:")
    for name in sorted(lvl):
        rs = lvl[name]
        print(f"  {name}: n={len(rs)} pass={sum(r['correct'] for r in rs)}/{len(rs)} "
              f"wall={fmt(st.mean([r['wall'] for r in rs]))} "
              f"tokens={fmt(st.mean([r['total'] for r in rs]))}")


if __name__ == "__main__":
    main()
# EOF: "summarize.py"