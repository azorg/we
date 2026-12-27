#!/usr/bin/env python3
# File: "wine-cli-acceptance.py"
"""Run the Windows CLI against an isolated loopback OpenAI fixture under Wine."""

from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import threading

EXE = Path(__file__).resolve().parents[1] / "bin/we.exe"
REPLIES = {"print probe": "print confirmed", "json probe": "json confirmed"}


class Stub(BaseHTTPRequestHandler):
    timeout = 5

    def log_message(self, *args):
        pass

    def do_POST(self):
        req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        last = req["messages"][-1]
        prompt = last["content"]
        if (self.path != "/v1/chat/completions" or req["model"] != "fixture"
                or last["role"] != "user" or prompt not in REPLIES):
            self.send_error(400, "Unexpected completion request")
            return
        self.server.calls.append(prompt)
        message = {"role": "assistant", "content": REPLIES[prompt]}
        stream = req.get("stream", False)
        choice = {"index": 0, "delta" if stream else "message": message, "finish_reason": "stop"}
        body = json.dumps({"id": "local", "model": "fixture", "choices": [choice]})
        if stream:
            body = f"data: {body}\n\ndata: [DONE]\n\n"
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream" if stream else "application/json")
        self.end_headers()
        self.wfile.write(body.encode())


def exercise(tmp, server):
    agent = tmp / "agent"
    agent.mkdir()
    work = tmp / "workspace"
    work.mkdir()
    host, port = server.server_address
    (agent / "models.yaml").write_text(
        "default-model: mock/fixture\nproviders:\n  mock:\n    api: openai-completions\n"
        f"    base-url: http://{host}:{port}/v1\n    models: {{fixture: {{}}}}\n",
        encoding="utf-8")
    env = dict(PATH=os.environ["PATH"], HOME=str(tmp), LANG="C.UTF-8",
               WINEPREFIX=str(tmp / "prefix"), WINEDEBUG="-all",
               WINEDLLOVERRIDES="mscoree,mshtml=", WE_AGENT_DIR="Z:" + str(agent))

    def run(command, *args, stdin=""):
        proc = subprocess.run(["wine", EXE, command, "--no-tools", "--no-session", *args],
                              cwd=work, env=env, input=stdin, encoding="utf-8",
                              capture_output=True, timeout=90)
        if proc.returncode:
            raise SystemExit(f"{args}: exit {proc.returncode}: {proc.stderr} {proc.stdout}")
        return proc.stdout

    try:
        # A process job controls lifetime, not isolation. Never treat it as a sandbox.
        policy = tmp / "managed.yaml"
        policy.write_text("version: 1\nrequire-sandbox: true\n", encoding="utf-8")
        restricted = dict(env, WE_MANAGED_POLICY="Z:" + str(policy))
        for command, args in [("run", ["print probe"]), ("tui", [])]:
            result = subprocess.run(["wine", EXE, command, *args], cwd=work, env=restricted,
                                    input="", capture_output=True, encoding="utf-8", timeout=90)
            reason = f"we {command}: managed policy requires an OS sandbox, but none is available"
            if result.returncode != 1 or reason not in result.stderr or server.calls:
                raise SystemExit(f"{command}: missing sandbox did not block startup as expected: "
                                 f"exit {result.returncode}, requests {server.calls}, stderr {result.stderr}")
        print("wine-policy: required sandbox blocked run and tui before provider access")
        text = run("-p", "print probe")
        if text.strip() != REPLIES["print probe"] or server.calls != ["print probe"]:
            raise SystemExit(f"Unexpected print output: {text!r}, requests: {server.calls}")
        events = [json.loads(s) for s in run("run", "--mode", "json", "json probe").splitlines()]
        if (not events or events[-1]["type"] != "done"
                or events[-1]["text"] != REPLIES["json probe"]
                or any(e["type"] == "error" for e in events)):
            raise SystemExit(f"Unexpected JSON events: {events}")
        commands = '{"id":1,"method":"initialize"}\n{"id":2,"method":"shutdown"}\n'
        replies = [json.loads(s) for s in run("run", "--mode", "rpc", stdin=commands).splitlines()]
        if ([r["id"] for r in replies] != [1, 2]
                or not all(r["type"] == "response" and r["ok"] is True for r in replies)
                or replies[0]["result"]["protocol"] != "jsonl/v1"
                or replies[1]["result"]["shutdown"] is not True):
            raise SystemExit(f"Unexpected RPC responses: {replies}")
        if server.calls != list(REPLIES):
            raise SystemExit(f"Unexpected completion requests: {server.calls}")
    finally:
        subprocess.run(["wineserver", "-k"], cwd=work, env=env, timeout=10)
        subprocess.run(["wineserver", "-w"], cwd=work, env=env, timeout=10, check=True)


def main():
    for tool in ("wine", "wineserver"):
        if not shutil.which(tool):
            raise SystemExit(f"Missing required tool: {tool}")
    if not EXE.is_file():
        raise SystemExit("Missing bin/we.exe; run make build-windows first")
    with tempfile.TemporaryDirectory(dir="/tmp") as tmp, HTTPServer(("127.0.0.1", 0), Stub) as server:
        server.calls = []
        thread = threading.Thread(target=server.serve_forever)
        thread.start()
        try:
            exercise(Path(tmp), server)
        finally:
            server.shutdown()
            thread.join()
    print("wine-cli: PASS (-p, JSON, RPC initialize/shutdown)")


if __name__ == "__main__":
    main()

# EOF: "wine-cli-acceptance.py"
