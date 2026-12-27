#!/usr/bin/env python3
# File: "wine-tui-smoke.py"
"""Exercise the offline Windows TUI in a private tmux server and Wine prefix."""

import base64
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path, PureWindowsPath
import shutil
import struct
import subprocess
import sys
import tempfile
import time
import zlib

ROOT = Path(__file__).resolve().parents[1]
EXE = ROOT / "bin/we.exe"
OUT = ROOT / "dist/wine-tui"


def png():
    def chunk(tag, data):
        return struct.pack('>I', len(data)) + tag + data + struct.pack('>I', zlib.crc32(tag + data))
    return (b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', 1, 1, 8, 2, 0, 0, 0))
            + chunk(b'IDAT', zlib.compress(bytes([0, 255, 0, 0]))) + chunk(b'IEND', b''))


class ImageProvider(BaseHTTPRequestHandler):
    timeout = 5

    def log_message(self, *args):
        pass

    def do_POST(self):
        size = int(self.headers.get('Content-Length', '0'))
        if not 0 < size <= 1024 * 1024:
            self.send_error(400, 'Invalid fixture request size')
            return
        request = json.loads(self.rfile.read(size))
        last = request['messages'][-1]
        parts = last['content']
        expected = 'data:image/png;base64,' + base64.b64encode(png()).decode('ascii')
        if (self.path != "/v1/chat/completions" or request['model'] != 'beta'
                or last['role'] != 'user' or not isinstance(parts, list)
                or [item['image_url']['url'] for item in parts if item['type'] == 'image_url'] != [expected]
                or self.server.filename in json.dumps(last, ensure_ascii=False)
                or not any(item['type'] == 'text' and 'check-png' in item['text'] for item in parts)):
            self.send_error(400, 'Expected one matching image and text')
            return
        stream = request.get('stream', False)
        message = {'role': 'assistant', 'content': 'PNG confirmed'}
        choice = {'index': 0, 'delta' if stream else 'message': message, 'finish_reason': 'stop'}
        body = json.dumps({'id': 'local', 'model': 'beta', 'choices': [choice]})
        if stream:
            body = f'data: {body}\n\ndata: [DONE]\n\n'
        self.send_response(200)
        self.send_header('Content-Type', 'text/event-stream' if stream else 'application/json')
        self.end_headers()
        self.wfile.write(body.encode())


def smoke(tmp, clipboard):
    env = dict(PATH=os.environ["PATH"], HOME=str(tmp), LANG="C.UTF-8",
               TERM="xterm-256color", WINEPREFIX=str(tmp / "prefix"),
               WINEDEBUG="-all", WINEDLLOVERRIDES="mscoree,mshtml=")
    port = 1
    if clipboard:
        port = clipboard.server_port
        env.update(DISPLAY=os.environ['DISPLAY'], XAUTHORITY=os.environ['XAUTHORITY'])
    agent = tmp / "agent"
    agent.mkdir()
    env["WE_AGENT_DIR"] = "Z:" + str(agent)
    (agent / "models.yaml").write_text(
        "default-model: last\nlast-model: mock/alpha\nproviders:\n  mock:\n"
        f"    api: openai-completions\n    base-url: http://localhost:{port}/v1\n"
        "    models: {alpha: {}, beta: {input: [text, image]}}\n", encoding="utf-8")
    conf = tmp / "tmux.conf"
    conf.write_text("set -g status off\nsetw -g remain-on-exit on\n")

    def tmux(*args, check=True):
        return subprocess.run(["tmux", "-S", tmp / "sock", "-f", conf, *args],
                              env=env, cwd=tmp, encoding="utf-8", stdout=subprocess.PIPE,
                              check=check, timeout=10).stdout

    def wait(stage, width=80, height=24, text="", marker=""):
        deadline = time.monotonic() + (90 if stage == "start" else 10)
        while True:
            screen = tmux("capture-pane", "-p")
            (OUT / f"{stage}.txt").write_text(screen, encoding="utf-8")
            if "line mode" in screen or "построчный режим" in screen:
                raise SystemExit(f"{stage}: line mode detected")
            status = tmux("display-message", "-p", "#{pane_dead}:#{pane_dead_status}").strip()
            if status.startswith("1:"):
                if stage.startswith("exit") and status == "1:0":
                    return
                raise SystemExit(f"{stage}: unexpected pane exit ({status})")
            rows = screen.splitlines()
            rules = [i for i, row in enumerate(rows) if len(row) == width and row.endswith("─" * 32)]
            if not stage.startswith("exit") and len(rows) == height and len(rules) >= 2 and marker in screen:
                editor = "\n".join(rows[rules[-2] + 1:rules[-1]])
                if stage == "deleted" and editor == text:
                    return
                if stage != "deleted" and text in editor:
                    return editor
            if time.monotonic() >= deadline:
                raise SystemExit(f"{stage}: timed out; see {OUT}/{stage}.txt")
            time.sleep(0.1)

    try:
        if clipboard:
            binary = ROOT / "bin/windows-tests/internal/tui/tui.test.exe"
            names = ["TestWindowsClipboard" + suffix for suffix in
                     ("Text", "Decode", "PNG", "Canceled", "IsolatedRoundTrip")]
            result = subprocess.run(
                ["wine", binary, "-test.run=^(" + "|".join(names) + ")$", "-test.v"],
                env=dict(env, WE_TEST_ISOLATED_CLIPBOARD="1"), cwd=tmp, timeout=90,
                stdout=subprocess.PIPE, stderr=subprocess.STDOUT, encoding="utf-8")
            (OUT / "clipboard.txt").write_text(result.stdout, encoding="utf-8")
            if result.returncode or not all("--- PASS" + ": " + n + " " in result.stdout for n in names):
                raise SystemExit("Windows clipboard checks failed; see clipboard.txt")
        tmux("new-session", "-d", "-x", "80", "-y", "24", "python3", ROOT / "scripts/we-wine.py", "--offline", "tui")
        empty = wait("start", marker="mock/alpha")
        if empty.strip():
            raise SystemExit("Unexpected startup input")
        tmux("send-keys", "C-l")
        wait("model", marker="mock/alpha (current)")
        tmux("send-keys", "beta", "Enter")
        wait("selected", marker="model: mock/beta")
        tmux("send-keys", "C-l")
        wait("current", marker="mock/beta (current)")
        tmux("send-keys", "Escape")
        wait("cancelled", marker="model selection cancelled")
        tmux("send-keys", "-l", "wx")
        wait("typed", text="wx")
        tmux("send-keys", "BSpace", "BSpace")
        wait("deleted", text=empty)
        if clipboard:
            for kind, data, expected in [('UTF8_STRING', 'Буфер Wine'.encode(), 'Буфер Wine'),
                                         ('image/png', png(), 'we-clipboard-')]:
                subprocess.run(['xclip', '-selection', 'clipboard', '-t', kind, '-in'],
                               input=data, env=env, timeout=5, check=True)
                tmux('send-keys', 'C-v')
                stage = 'image' if kind == 'image/png' else 'text'
                editor = wait('paste-' + stage, text=expected)
                if stage == 'image':
                    path = PureWindowsPath(editor.strip().removeprefix('@'))
                    if not editor.startswith('@') or path.drive != 'C:' or path.suffix != '.png':
                        raise SystemExit('Missing PNG attachment')
                    file = (tmp / 'prefix' / 'drive_c').joinpath(*path.parts[1:]).resolve()
                    if not file.is_relative_to(tmp) or file.read_bytes() != data:
                        raise SystemExit('Pasted PNG differs from the clipboard fixture')
                    clipboard.filename = path.name
                    tmux('send-keys', ' check-png', 'Enter')
                    wait('image-redaction', marker='m=mask')
                    tmux('send-keys', 'm')
                    wait('image-scope', marker='1=once')
                    tmux('send-keys', '1')
                    clipboard.timeout = 12
                    clipboard.handle_request()
                    wait('image-reply', marker='PNG confirmed')
                tmux('send-keys', 'C-u')
                wait('deleted', text=empty)
        tmux("send-keys", "-l", "Привет")
        wait("unicode", text="Привет")
        tmux("resize-window", "-x", "100", "-y", "30")
        wait("resized", 100, 30, text="Привет")
        tmux("send-keys", "C-u")
        tmux("send-keys", "/quit", "Enter")
        wait("exit")
        tmux("respawn-pane", "python3", ROOT / "scripts/we-wine.py", "--offline", "tui")
        wait("reopened", 100, 30, marker="mock/beta")
        tmux("send-keys", "/quit", "Enter")
        wait("exit-reopened")
    finally:
        tmux("kill-server", check=False)
        subprocess.run(["wineserver", "-k"], env=env, cwd=tmp, timeout=10)


def run(clipboard=False):
    for tool in ("wine", "wineserver", "tmux"):
        if not shutil.which(tool):
            if clipboard:
                raise SystemExit(f"Missing required tool: {tool}")
            print(f"wine-tui: SKIP ({tool} not installed)")
            raise SystemExit(0)
    if not EXE.is_file():
        raise SystemExit("Missing bin/we.exe; run make build-windows first")
    OUT.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="we-wine-", dir="/tmp") as directory:
        if clipboard:
            with HTTPServer(('localhost', 0), ImageProvider) as server:
                smoke(Path(directory), server)
        else:
            smoke(Path(directory), None)
    print(f"wine-tui: ok ({OUT})")

if __name__ == "__main__":
    if sys.argv[1:] == ["--clipboard"]:
        # Never operate on the caller's desktop, even when DISPLAY is set.
        subprocess.run(["xvfb-run", "-a", sys.executable, "-c",
                        "import runpy,sys; runpy.run_path(sys.argv[1])['run'](True)",
                        str(Path(__file__).resolve())], check=True, timeout=180)
    else:
        run()

# EOF: "wine-tui-smoke.py"
