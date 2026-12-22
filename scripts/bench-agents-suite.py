#!/usr/bin/env python3
# File: "bench-agents-suite.py"
"""Run the agent benchmark suite (bench/tasks/*.task.json) across agents.

For every (agent, task, run) the harness creates an isolated workspace,
runs the agent CLI with the task prompt through a local counting proxy
(wire TX/RX), parses the agent's machine-readable output for token and
step metrics, then verifies the result with bench/hidden_tests.py.
Results are written as JSONL/JSON under --out (default build/bench-suite).

Usage:
  python3 scripts/bench-agents-suite.py --agents we,pi,opencode,codewhale \
      --tasks 01,02,03,04,05 --runs 3 --label session1
"""

import argparse
import json
import os
import shutil
import socket
import subprocess
import sys
import threading
import time
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
BENCH = ROOT / "bench"
FIXTURES = ROOT / "build" / "bench-fixtures"
sys.path.insert(0, str(BENCH))
import hidden_tests as hidden  # noqa: E402

DEFAULT_MODEL = "opencode-go/deepseek-v4.1-flash"
TASK_DIRS = {
    "01": "01_paren_groups",
    "03": "03_bugfix",
    "04": "04_feature",
    "05": "05_multifile",
}
TASK_PROMPTS = {}


def load_prompts():
    for path in sorted((BENCH / "tasks").glob("*.task.json")):
        data = json.loads(path.read_text())
        if "id" not in data:
            continue  # raw HumanEval dump (01) is handled below
        TASK_PROMPTS[data["id"][:2]] = data
    # task 01 prompt comes from the HumanEval dataset itself
    he = json.loads((BENCH / "humaneval_1.json").read_text())
    TASK_PROMPTS["01"] = {
        "id": "01_paren_groups",
        "level": "low",
        "title": "HumanEval/1 separate_paren_groups",
        "prompt": (
            "Implement the Python function in solution.py so that "
            "`python3 test_examples.py` passes. Edit solution.py, run the "
            "test, and when it passes reply with a short summary. Do not "
            "change test_examples.py."
        ),
        "hidden_tests": "bench/hidden_tests.py",
        "entry": he["entry_point"],
    }


class CountingProxy:
    """Minimal CONNECT proxy counting client<->provider wire bytes."""

    def __init__(self):
        self.sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        self.sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        self.sock.bind(("127.0.0.1", 0))
        self.sock.listen(64)
        self.port = self.sock.getsockname()[1]
        self.sent = 0
        self.recv = 0
        self.hosts = {}
        self.lock = threading.Lock()
        self.stop = False
        self.thread = threading.Thread(target=self._accept_loop, daemon=True)
        self.thread.start()

    def _add(self, host, direction, count):
        with self.lock:
            if direction == "tx":
                self.sent += count
            else:
                self.recv += count
            entry = self.hosts.setdefault(host, {"tx": 0, "rx": 0})
            entry[direction] += count

    def _accept_loop(self):
        while not self.stop:
            try:
                self.sock.settimeout(0.2)
                client, _ = self.sock.accept()
            except socket.timeout:
                continue
            except OSError:
                break
            threading.Thread(target=self._handle, args=(client,), daemon=True).start()

    def _handle(self, client):
        client.settimeout(30)
        upstream = None
        try:
            data = b""
            while b"\r\n\r\n" not in data:
                chunk = client.recv(4096)
                if not chunk:
                    return
                data += chunk
            head, rest = data.split(b"\r\n\r\n", 1)
            line = head.split(b"\r\n", 1)[0].decode("latin1")
            parts = line.split()
            if len(parts) < 2 or parts[0] != "CONNECT":
                client.sendall(b"HTTP/1.1 405 Method Not Allowed\r\n\r\n")
                return
            hostport = parts[1]
            host, port = hostport.rsplit(":", 1)
            upstream = socket.create_connection((host, int(port)), timeout=30)
            client.sendall(b"HTTP/1.1 200 Connection Established\r\n\r\n")
            self._add(hostport, "tx", len(data))
            if rest:
                upstream.sendall(rest)
                self._add(hostport, "tx", len(rest))
            client.setblocking(False)
            upstream.setblocking(False)
            sockets = [client, upstream]
            while True:
                import select

                readable, _, _ = select.select(sockets, [], [], 120)
                if not readable:
                    break
                done = False
                for sock in readable:
                    try:
                        chunk = sock.recv(65536)
                    except BlockingIOError:
                        continue
                    except OSError:
                        chunk = b""
                    if not chunk:
                        done = True
                        break
                    if sock is client:
                        upstream.sendall(chunk)
                        self._add(hostport, "tx", len(chunk))
                    else:
                        client.sendall(chunk)
                        self._add(hostport, "rx", len(chunk))
                if done:
                    break
        except Exception:
            pass
        finally:
            try:
                client.close()
            except Exception:
                pass
            if upstream:
                try:
                    upstream.close()
                except Exception:
                    pass

    def close(self):
        self.stop = True
        try:
            self.sock.close()
        except Exception:
            pass


def run_with_proxy(cmd, cwd, timeout, extra_env=None):
    proxy = CountingProxy()
    env = os.environ.copy()
    url = f"http://127.0.0.1:{proxy.port}"
    env.update(
        {
            "HTTPS_PROXY": url,
            "HTTP_PROXY": url,
            "https_proxy": url,
            "http_proxy": url,
            "NO_PROXY": "127.0.0.1,localhost,::1",
            "no_proxy": "127.0.0.1,localhost,::1",
        }
    )
    if extra_env:
        env.update(extra_env)
    start = time.monotonic()
    try:
        proc = subprocess.run(
            cmd, cwd=cwd, env=env, capture_output=True, text=True, timeout=timeout
        )
        rc, out, err = proc.returncode, proc.stdout, proc.stderr
    except subprocess.TimeoutExpired as exc:
        rc = 124
        out = exc.stdout.decode("utf-8", "replace") if isinstance(exc.stdout, bytes) else (exc.stdout or "")
        err = exc.stderr.decode("utf-8", "replace") if isinstance(exc.stderr, bytes) else (exc.stderr or "")
    wall = time.monotonic() - start
    time.sleep(0.2)
    proxy.close()
    return {
        "rc": rc,
        "wall": wall,
        "wire_tx": proxy.sent,
        "wire_rx": proxy.recv,
        "hosts": proxy.hosts,
        "stdout": out,
        "stderr": err,
    }


def command_for(agent, prompt, model, we_bin, we_redaction_policy=""):
    if agent == "we":
        cmd = [
            we_bin, "run", "--model", model, "--mode", "json", "--no-session",
            "--no-mcp", "--no-extensions", "--no-skills", "--no-prompt-templates",
            "--no-context-files", "--thinking", "off", "--auto",
        ]
        if we_redaction_policy:
            cmd += ["--redaction-policy", we_redaction_policy]
        return cmd + [prompt]
    if agent == "pi":
        return [
            "pi", "-p", "--mode", "json", "--no-session", "--no-mcp",
            "--no-extensions", "--no-skills", "--no-prompt-templates",
            "--no-context-files", "--thinking", "off", "--model", model, prompt,
        ]
    if agent == "opencode":
        binary = os.environ.get("OPENCODE_BIN", "opencode")
        return [
            binary, "run", "--standalone", "--model", model, "--format", "json",
            "--auto", "--archived", prompt,
        ]
    if agent == "codewhale":
        return [
            "codewhale", "exec", "--auto", "--model", model,
            "--output-format", "stream-json", prompt,
        ]
    raise ValueError(f"unknown agent: {agent}")


def parse_metrics(agent, stdout):
    """Extract token/step metrics from the agent's JSONL output."""
    m = {
        "input": 0, "output": 0, "cache_read": 0, "reasoning": 0,
        "total": 0, "cost": 0.0, "steps": 0, "tool_calls": 0,
        "model_calls": 0,
    }
    for line in stdout.splitlines():
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            obj = json.loads(line)
        except Exception:
            continue
        kind = obj.get("type", "")
        if agent == "we":
            if kind == "usage":
                # we emits ONE cumulative usage event per run (last wins)
                m["input"] = int(obj.get("input_tokens", 0))
                m["output"] = int(obj.get("output_tokens", 0))
                m["total"] = int(obj.get("total_tokens", 0))
                m["cost"] = float(obj.get("cost", 0) or 0)
                m["model_calls"] = 1
            elif kind == "tool_call":
                m["tool_calls"] += 1
        elif agent == "pi":
            if kind == "message_end":
                msg = obj.get("message") or {}
                u = msg.get("usage") or {}
                if msg.get("role") == "assistant" and u:
                    m["model_calls"] += 1
                    m["input"] += int(u.get("input", 0) or 0)
                    m["output"] += int(u.get("output", 0) or 0)
                    m["cache_read"] += int(u.get("cacheRead", 0) or 0)
                    m["reasoning"] += int(u.get("reasoning", 0) or 0)
                    m["total"] += int(u.get("totalTokens", 0) or 0)
                    c = u.get("cost") or {}
                    m["cost"] += float(c.get("total", 0) or 0)
            elif kind == "message_end":
                msg = obj.get("message") or {}
                if msg.get("role") == "toolResult":
                    m["tool_calls"] += 1
            elif kind == "tool_execution_end" or kind == "toolcall_end":
                m["tool_calls"] += 1
        elif agent == "opencode":
            if kind == "step_finish":
                part = obj.get("part") or {}
                tok = part.get("tokens") or {}
                m["model_calls"] += 1
                m["input"] += int(tok.get("input", 0) or 0)
                m["output"] += int(tok.get("output", 0) or 0)
                m["reasoning"] += int(tok.get("reasoning", 0) or 0)
                cache = tok.get("cache") or {}
                m["cache_read"] += int(cache.get("read", 0) or 0)
                m["cost"] += float(part.get("cost", 0) or 0)
                if part.get("reason") == "tool-calls":
                    m["tool_calls"] += 1
        elif agent == "codewhale":
            if kind == "turn_usage":
                m["model_calls"] += 1
                m["input"] += int(obj.get("input_tokens", 0) or 0)
                m["output"] += int(obj.get("output_tokens", 0) or 0)
                m["cache_read"] += int(obj.get("prompt_cache_hit_tokens", 0) or 0)
                m["reasoning"] += int(obj.get("reasoning_tokens", 0) or 0)
            elif kind == "tool_use":
                m["tool_calls"] += 1
    if agent in ("we", "pi", "opencode", "codewhale") and m["total"] == 0:
        m["total"] = m["input"] + m["output"]
    # steps: we emits one cumulative usage event, so its model_calls is 1;
    # derive steps from tool calls for we (each tool call is preceded by a
    # model response; final answer adds one more step).
    if agent == "we":
        m["steps"] = m["tool_calls"] + 1
    else:
        m["steps"] = m["model_calls"]
    return m


def prepare_workspace(task_id, dest):
    if dest.exists():
        shutil.rmtree(dest)
    dest.mkdir(parents=True)
    if task_id in TASK_DIRS:
        shutil.copytree(FIXTURES / TASK_DIRS[task_id], dest, dirs_exist_ok=True)
    return dest


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--agents", default="we,pi,opencode,codewhale")
    ap.add_argument("--tasks", default="01,02,03,04,05")
    ap.add_argument("--runs", type=int, default=3)
    ap.add_argument("--model", default=DEFAULT_MODEL)
    ap.add_argument("--label", default="session")
    ap.add_argument("--timeout", type=int, default=900)
    ap.add_argument("--we-bin", default=str(ROOT / "bin" / "we"))
    ap.add_argument("--we-agent-dir", default="",
                    help="isolated WE_AGENT_DIR for we runs (redaction session)")
    ap.add_argument("--we-redaction-policy", default="",
                    help="pass --redaction-policy ask|mask|send to we run")
    ap.add_argument("--out", default=None)
    args = ap.parse_args()

    load_prompts()
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    out_dir = Path(args.out) if args.out else ROOT / "build" / "bench-suite" / f"{stamp}-{args.label}"
    out_dir.mkdir(parents=True, exist_ok=True)
    results_path = out_dir / "results.jsonl"

    meta = {
        "session": args.label,
        "started_utc": stamp,
        "model": args.model,
        "git_rev": subprocess.run(
            ["git", "rev-parse", "--short", "HEAD"], cwd=ROOT,
            capture_output=True, text=True,
        ).stdout.strip(),
        "agents": {},
        "we_agent_dir": args.we_agent_dir,
        "we_redaction_policy": args.we_redaction_policy,
    }
    for agent in args.agents.split(","):
        try:
            if agent == "we":
                v = subprocess.run([args.we_bin, "--version"], capture_output=True, text=True).stdout
            elif agent == "opencode":
                v = subprocess.run(
                    [os.environ.get("OPENCODE_BIN", "opencode"), "--version"],
                    capture_output=True, text=True,
                ).stdout
            else:
                v = subprocess.run([agent, "--version"], capture_output=True, text=True).stdout
            meta["agents"][agent] = v.strip().splitlines()[0] if v.strip() else "?"
        except Exception as exc:  # noqa: BLE001
            meta["agents"][agent] = f"error: {exc}"
    (out_dir / "meta.json").write_text(json.dumps(meta, indent=1))

    work_root = out_dir / "work"
    work_root.mkdir(exist_ok=True)

    agents = [a.strip() for a in args.agents.split(",") if a.strip()]
    tasks = [t.strip() for t in args.tasks.split(",") if t.strip()]
    total = len(agents) * len(tasks) * args.runs
    done = 0
    with results_path.open("a", encoding="utf-8") as fh:
        for task_id in tasks:
            task = TASK_PROMPTS[task_id]
            for agent in agents:
                for run in range(1, args.runs + 1):
                    done += 1
                    ws = prepare_workspace(task_id, work_root / f"{task_id}-{agent}-r{run}")
                    cmd = command_for(
                        agent, task["prompt"], args.model, args.we_bin,
                        args.we_redaction_policy,
                    )
                    extra_env = {"CODEWHALE_TELEMETRY": "0"} if agent == "codewhale" else None
                    if agent == "we" and args.we_agent_dir:
                        extra_env = dict(extra_env or {}, WE_AGENT_DIR=args.we_agent_dir)
                    print(f"[{done}/{total}] {task_id} {agent} run{run} ...", flush=True)
                    res = run_with_proxy(cmd, ws, args.timeout, extra_env)
                    metrics = parse_metrics(agent, res["stdout"])
                    ok, details = hidden.verify(task_id, ws)
                    record = {
                        "session": args.label,
                        "task": task_id,
                        "level": task.get("level", "?"),
                        "agent": agent,
                        "run": run,
                        "rc": res["rc"],
                        "wall": round(res["wall"], 2),
                        "wire_tx_kib": round(res["wire_tx"] / 1024, 1),
                        "wire_rx_kib": round(res["wire_rx"] / 1024, 1),
                        "correct": ok,
                        "details": details[:500],
                        **metrics,
                    }
                    fh.write(json.dumps(record, ensure_ascii=False) + "\n")
                    fh.flush()
                    # keep agent output for post-mortem
                    (out_dir / f"{task_id}-{agent}-r{run}.out.jsonl").write_text(res["stdout"])
                    if res["stderr"]:
                        (out_dir / f"{task_id}-{agent}-r{run}.err").write_text(res["stderr"][-4000:])
                    print(
                        f"    rc={res['rc']} wall={res['wall']:.1f}s "
                        f"correct={ok} steps={metrics['steps']} "
                        f"tokens={metrics['total']} tx/rx="
                        f"{record['wire_tx_kib']}/{record['wire_rx_kib']}KiB",
                        flush=True,
                    )
    # summary
    summary = {}
    for line in results_path.read_text().splitlines():
        r = json.loads(line)
        key = (r["task"], r["agent"])
        summary.setdefault(key, []).append(r)
    agg = []
    for (task_id, agent), rows in sorted(summary.items()):
        def mean(k):
            vals = [r[k] for r in rows if isinstance(r.get(k), (int, float))]
            return sum(vals) / len(vals) if vals else 0.0

        def sd(k):
            vals = [r[k] for r in rows if isinstance(r.get(k), (int, float))]
            if len(vals) < 2:
                return 0.0
            mu = sum(vals) / len(vals)
            return (sum((v - mu) ** 2 for v in vals) / (len(vals) - 1)) ** 0.5

        agg.append({
            "task": task_id,
            "agent": agent,
            "level": rows[0]["level"],
            "runs": len(rows),
            "correct": sum(1 for r in rows if r["correct"]),
            "wall_mean": round(mean("wall"), 2),
            "wall_sd": round(sd("wall"), 2),
            "steps_mean": round(mean("steps"), 2),
            "steps_sd": round(sd("steps"), 2),
            "tool_calls_mean": round(mean("tool_calls"), 2),
            "tokens_mean": round(mean("total"), 1),
            "tokens_sd": round(sd("total"), 1),
            "input_mean": round(mean("input"), 1),
            "cache_read_mean": round(mean("cache_read"), 1),
            "output_mean": round(mean("output"), 1),
            "tx_kib_mean": round(mean("wire_tx_kib"), 1),
            "rx_kib_mean": round(mean("wire_rx_kib"), 1),
            "cost_mean": round(mean("cost"), 6),
        })
    (out_dir / "summary.json").write_text(json.dumps(agg, indent=1, ensure_ascii=False))
    print(f"\nresults: {results_path}\nsummary: {out_dir / 'summary.json'}")


if __name__ == "__main__":
    main()
# EOF: "bench-agents-suite.py"