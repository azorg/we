#!/usr/bin/env python3
"""Compare coding agents on a small, reproducible HumanEval subset.

The harness runs the same prompt and starter files through we, pi and
opencode, measures wall time, tool calls, token usage and wire traffic via a
local CONNECT proxy, then checks each solution with the official HumanEval
hidden tests. Raw JSONL outputs and summary.json are written under --out.
"""

import argparse
import gzip
import json
import os
import select
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_MODEL = "opencode-go/deepseek-v4.1-flash"
DEFAULT_DATASET_URL = (
    "https://raw.githubusercontent.com/openai/human-eval/master/data/HumanEval.jsonl.gz"
)
DEFAULT_TASKS = ["HumanEval/0", "HumanEval/1", "HumanEval/2"]
EXAMPLE_TESTS = {
    "HumanEval/0": (
        "from solution import has_close_elements\n"
        "assert has_close_elements([1.0, 2.0, 3.0], 0.5) is False\n"
        "assert has_close_elements([1.0, 2.8, 3.0, 4.0, 5.0, 2.0], 0.3) is True\n"
        "print('examples: ok')\n"
    ),
    "HumanEval/1": (
        "from solution import separate_paren_groups\n"
        "assert separate_paren_groups('( ) (( )) (( )( ))') == ['()', '(())', '(()())']\n"
        "print('examples: ok')\n"
    ),
    "HumanEval/2": (
        "from solution import truncate_number\n"
        "assert truncate_number(3.5) == 0.5\n"
        "print('examples: ok')\n"
    ),
}
PROMPT = (
    "Implement the Python function in solution.py so that `python3 test_examples.py` passes. "
    "Edit solution.py, run the test, and when it passes reply with a short summary. "
    "Do not change test_examples.py."
)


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
        client.settimeout(15)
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
            upstream = socket.create_connection((host, int(port)), timeout=15)
            client.sendall(b"HTTP/1.1 200 Connection Established\r\n\r\n")
            self._add(hostport, "tx", len(data))
            if rest:
                upstream.sendall(rest)
                self._add(hostport, "tx", len(rest))
            client.setblocking(False)
            upstream.setblocking(False)
            sockets = [client, upstream]
            while True:
                readable, _, _ = select.select(sockets, [], [], 30)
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


def load_dataset(out_dir, url):
    path = out_dir / "HumanEval.jsonl.gz"
    out_dir.mkdir(parents=True, exist_ok=True)
    if not path.exists():
        urllib.request.urlretrieve(url, path)
    with gzip.open(path, "rt", encoding="utf-8") as fh:
        return {row["task_id"]: row for row in map(json.loads, fh)}


def make_workspace(task, row, dest):
    if dest.exists():
        shutil.rmtree(dest)
    dest.mkdir(parents=True)
    (dest / "solution.py").write_text(row["prompt"] + "    pass\n")
    (dest / "test_examples.py").write_text(EXAMPLE_TESTS[task])
    return row["entry_point"]


def eval_task(workdir, entry, test_code):
    workdir = workdir.resolve()
    code = (
        "import importlib.util\n"
        f"spec = importlib.util.spec_from_file_location('solution', {str(workdir / 'solution.py')!r})\n"
        "m = importlib.util.module_from_spec(spec); spec.loader.exec_module(m)\n"
        "ns = {}\n"
        f"exec({test_code!r}, ns)\n"
        f"ns['check'](getattr(m, {entry!r}))\n"
        "print('PASS')\n"
    )
    try:
        proc = subprocess.run(
            [sys.executable, "-c", code], cwd=workdir, capture_output=True, text=True, timeout=30
        )
        return proc.returncode == 0 and "PASS" in proc.stdout, (proc.stdout + proc.stderr)[-500:]
    except subprocess.TimeoutExpired:
        return False, "timeout"


def command_for(agent, prompt, model, we_bin):
    if agent == "we":
        return [
            we_bin, "run", "--model", model, "--mode", "json", "--no-session",
            "--no-mcp", "--no-extensions", "--no-skills", "--no-prompt-templates",
            "--no-context-files", "--thinking", "off", "--auto", prompt,
        ]
    if agent == "pi":
        return [
            "pi", "-p", "--mode", "json", "--no-session", "--no-mcp",
            "--no-extensions", "--no-skills", "--no-prompt-templates",
            "--no-context-files", "--thinking", "off", "--model", model, prompt,
        ]
    if agent == "opencode":
        return [
            "opencode", "run", "--standalone", "--model", model, "--format", "json",
            "--auto", "--archived", prompt,
        ]
    if agent == "codewhale":
        return [
            "codewhale", "exec", "--auto", "--output-format", "stream-json",
            "--model", model, prompt,
        ]
    raise ValueError(f"unknown agent: {agent}")


def parse_usage(agent, stdout):
    usage = {
        "input": 0, "output": 0, "cache_read": 0, "cache_write": 0,
        "reasoning": 0, "total": 0, "cost": 0.0, "req_bytes": 0,
        "resp_bytes": 0, "tool_calls": 0, "turns": 0, "types": {},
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
        usage["types"][kind] = usage["types"].get(kind, 0) + 1
        if agent == "we":
            if kind == "usage":
                usage["input"] += int(obj.get("input_tokens", 0))
                usage["output"] += int(obj.get("output_tokens", 0))
                usage["total"] += int(obj.get("total_tokens", 0))
                usage["req_bytes"] += int(obj.get("request_bytes", 0))
                usage["resp_bytes"] += int(obj.get("response_bytes", 0))
                usage["cost"] += float(obj.get("cost", 0) or 0)
            elif kind == "tool_call":
                usage["tool_calls"] += 1
            elif kind == "message" and obj.get("role") == "assistant":
                usage["turns"] += 1
        elif agent == "pi":
            if kind == "message_end":
                msg = obj.get("message") or {}
                u = msg.get("usage")
                if msg.get("role") == "assistant" and u:
                    usage["input"] += int(u.get("input", 0))
                    usage["output"] += int(u.get("output", 0))
                    usage["cache_read"] += int(u.get("cacheRead", 0))
                    usage["cache_write"] += int(u.get("cacheWrite", 0))
                    usage["reasoning"] += int(u.get("reasoning", 0))
                    usage["total"] += int(u.get("totalTokens", 0))
                    cost = u.get("cost") or {}
                    usage["cost"] += float(cost.get("total", 0) or 0)
                    usage["turns"] += 1
            elif kind in ("tool_execution_start", "tool_start", "tool_call"):
                usage["tool_calls"] += 1
        elif agent == "opencode":
            if kind == "step_finish":
                part = obj.get("part") or {}
                tok = part.get("tokens") or {}
                usage["input"] += int(tok.get("input", 0))
                usage["output"] += int(tok.get("output", 0))
                usage["reasoning"] += int(tok.get("reasoning", 0))
                cache = tok.get("cache") or {}
                usage["cache_read"] += int(cache.get("read", 0))
                usage["cache_write"] += int(cache.get("write", 0))
                usage["cost"] += float(part.get("cost", 0) or 0)
                usage["turns"] += 1
            elif kind in ("tool_use", "tool_call"):
                usage["tool_calls"] += 1
        elif agent == "codewhale":
            if kind == "turn_usage":
                usage["input"] += int(obj.get("input_tokens", 0))
                usage["output"] += int(obj.get("output_tokens", 0))
                usage["reasoning"] += int(obj.get("reasoning_tokens", 0))
                usage["cache_read"] += int(obj.get("prompt_cache_hit_tokens", 0))
                # prompt_cache_miss_tokens is informational; input_tokens already includes it.
                usage["turns"] += 1
            elif kind == "tool_use":
                usage["tool_calls"] += 1
    # Normalize input as total prompt tokens (including cache reads/writes) and
    # output as completion tokens (including separately reported reasoning).
    if agent == "pi":
        usage["input"] += usage["cache_read"] + usage["cache_write"]
    if agent == "opencode":
        usage["input"] += usage["cache_read"] + usage["cache_write"]
        usage["output"] += usage["reasoning"]
        usage["total"] = usage["input"] + usage["output"]
    if agent == "codewhale":
        usage["total"] = usage["input"] + usage["output"]
    return usage


def collect_meta(model, agents):
    def version(cmd):
        try:
            proc = subprocess.run(cmd, capture_output=True, text=True, timeout=10)
            return (proc.stdout or proc.stderr).strip().splitlines()[0]
        except Exception as exc:
            return f"unavailable: {exc}"

    git_rev = "unknown"
    try:
        git_rev = subprocess.check_output(
            ["git", "rev-parse", "--short", "HEAD"], cwd=ROOT, text=True, timeout=10
        ).strip()
    except Exception:
        pass
    return {
        "timestamp_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "model": model,
        "agents": agents,
        "git_rev": git_rev,
        "versions": {
            "we": version([str(ROOT / "bin" / "we"), "--version"]),
            "pi": version(["pi", "--version"]),
            "opencode": version(["opencode", "--version"]),
            "codewhale": version(["codewhale", "--version"]),
        },
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--agents", default="we,pi,opencode,codewhale",
        help="comma-separated agents: we, pi, opencode, codewhale",
    )
    parser.add_argument("--tasks", default=",".join(DEFAULT_TASKS), help="comma-separated HumanEval IDs")
    parser.add_argument("--runs", type=int, default=1, help="repetitions per task/agent")
    parser.add_argument("--model", default=DEFAULT_MODEL)
    parser.add_argument("--we-bin", default=str(ROOT / "bin" / "we"))
    parser.add_argument("--we-agent-dir", default="", help="optional WE_AGENT_DIR override for we")
    parser.add_argument("--label", default="", help="session label included in the default out directory")
    parser.add_argument("--out", default="", help="explicit output directory (default: build/bench-humaneval/<UTC>-<label>)")
    parser.add_argument("--timeout", type=int, default=180)
    parser.add_argument("--dataset-url", default=DEFAULT_DATASET_URL)
    args = parser.parse_args()

    if args.out:
        out_dir = Path(args.out).resolve()
    else:
        stamp = time.strftime("%Y%m%d-%H%M%S", time.gmtime())
        suffix = f"-{args.label}" if args.label else ""
        out_dir = ROOT / "build" / "bench-humaneval" / f"{stamp}{suffix}"
    rows = load_dataset(out_dir, args.dataset_url)
    agents = [a.strip() for a in args.agents.split(",") if a.strip()]
    tasks = [t.strip() for t in args.tasks.split(",") if t.strip()]
    out_dir.mkdir(parents=True, exist_ok=True)
    (out_dir / "meta.json").write_text(
        json.dumps(collect_meta(args.model, agents), indent=2, ensure_ascii=False)
    )
    results = []
    work_root = Path(tempfile.mkdtemp(prefix="we-agent-bench-"))
    try:
        for run_idx in range(1, max(1, args.runs) + 1):
            for task in tasks:
                if task not in rows:
                    raise SystemExit(f"unknown task: {task}")
                row = rows[task]
                for agent in agents:
                    run_suffix = "" if args.runs == 1 else f"_run{run_idx}"
                    workdir = work_root / agent / (task.replace("/", "_") + run_suffix)
                    entry = make_workspace(task, row, workdir)
                    cmd = command_for(agent, PROMPT, args.model, args.we_bin)
                    extra_env = {}
                    if agent == "we" and args.we_agent_dir:
                        extra_env["WE_AGENT_DIR"] = args.we_agent_dir
                    if agent == "codewhale":
                        extra_env["CODEWHALE_TELEMETRY"] = "0"
                    run = run_with_proxy(cmd, workdir, args.timeout, extra_env or None)
                    ok, detail = eval_task(workdir, entry, row["test"])
                    usage = parse_usage(agent, run["stdout"])
                    record = {
                        "run": run_idx,
                        "task": task,
                        "agent": agent,
                        "rc": run["rc"],
                        "wall_s": round(run["wall"], 3),
                        "correct": ok,
                        "eval_detail": "PASS" if ok else detail,
                        "wire_tx": run["wire_tx"],
                        "wire_rx": run["wire_rx"],
                        "hosts": run["hosts"],
                        "usage": usage,
                    }
                    results.append(record)
                    agent_dir = out_dir / "results" / agent
                    agent_dir.mkdir(parents=True, exist_ok=True)
                    stem = task.replace("/", "_") + run_suffix
                    (agent_dir / f"{stem}.jsonl").write_text(run["stdout"])
                    (agent_dir / f"{stem}.err").write_text(run["stderr"])
                    print(json.dumps(record, ensure_ascii=False), flush=True)
    finally:
        shutil.rmtree(work_root, ignore_errors=True)
    (out_dir / "results" / "summary.json").write_text(
        json.dumps(results, indent=2, ensure_ascii=False)
    )


if __name__ == "__main__":
    main()
