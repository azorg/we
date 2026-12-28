#!/usr/bin/env python3
# File: "voice-meter-tmux.py"
"""Test live Lua meter cadence with two isolated synthetic FFmpeg sources."""

from contextlib import ExitStack
import importlib.util
import os
from pathlib import Path
import re
import shlex
import statistics
import subprocess
import tempfile
import time


def load(name, script):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(script))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


ipc = load("ipc", "voice-ipc-probe.py")
tui = load("tui", "tui-tmux-test.py")
WE = str(Path(__file__).resolve().parents[1] / "bin" / "we")

# The test file carries only the current meter value, never PCM or commands.
LUA = """
local delay = DELAY
local timer
local function refresh()
  local value = we.fs.read("level.txt")
  we.ui.setWidget("above", "METER " .. value)
  timer = assert(we.session.timer.after(delay, refresh))
end
registerCommand("meter", {handler=function()
  refresh()
  return "meter started"
end})
registerShortcut("ctrl+q", {handler=function()
  if timer then we.session.timer.cancel(timer) end
  timer = nil
  we.ui.clearWidget("above")
end})
"""


def launch(tmux, root, rate):
    name = f"meter{rate}"
    folder = root / name
    home = folder / "agent"
    ext = home / "ext" / "meter"
    ext.mkdir(parents=True, mode=0o700)
    (ext / "manifest.yaml").write_text("""name: meter
version: 1.0.0
api-version: '1'
runtime: lua
entry: main.lua
description: Synthetic meter fixture
permissions:
  session-timers: true
  fs: {read: [level.txt]}
""")
    (ext / "main.lua").write_text(LUA.replace("DELAY", str(1000 // rate)))
    (home / "models.yaml").write_text("""default-model: local/m
providers:
  local:
    api: ollama
    base-url: http://localhost:1
    models: {m: {}}
""")
    cmd = ["env", f"HOME={folder}", f"WE_AGENT_DIR={home}", f"WE_SESSION_DIR={folder}/sessions",
           f"PWD={folder}", "LANG=C.UTF-8", WE]
    for args in (["trust", "allow", str(folder)],
                 ["permissions", "allow", "session-timers", "--scope", "project", "--resource", str(ext)]):
        subprocess.run(cmd + args, cwd=folder, check=True, stdout=subprocess.PIPE, timeout=5)
    tmux.new_session(name, shlex.join(cmd + ["tui", "--session-id", name, "--no-mcp"]), str(folder))
    tmux.wait_text(name, "sess:", 8)
    return name, folder


def publish(folder, rate, count, level):
    temp = folder / "level.tmp"
    temp.write_text(f"{rate} {count} {level:.1f} dBFS")
    temp.replace(folder / "level.txt")


def run():
    with ExitStack() as stack:
        root = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="we-meter-")))
        tmux = tui.Tmux()
        stack.callback(tmux.kill_server)
        rates = (5, 10)
        clients = {r: launch(tmux, root, r) for r in rates}
        sources = {r: ipc.Recorder(stack, amp) for r, amp in zip(rates, (0.25, 0.01))}
        seen = {r: [] for r in rates}
        published = {r: 0 for r in rates}
        start = time.monotonic()
        sent = False
        while time.monotonic() - start < 5:
            for rate in rates:
                name, folder = clients[rate]
                src = sources[rate]
                src.wait_until(time.monotonic() + 0.005)
                if not src.windows:
                    continue
                if src.windows != published[rate]:
                    publish(folder, rate, src.windows, src.level)
                    if not published[rate]:
                        tmux.send(name, text="/meter")
                        tmux.send(name, key="Enter")
                    published[rate] = src.windows
                text = "\n".join(tmux.capture(name))
                match = re.search(r"METER (\d+) (\d+) (-?[\d.]+) dBFS", text)
                if match:
                    tag, count, db = match.groups()
                    ipc.check(int(tag) == rate and abs(float(db) - src.level) < 0.2, "mixed readings")
                    if not seen[rate] or int(count) != seen[rate][-1][1]:
                        seen[rate].append((time.monotonic(), int(count)))
            if not sent and all(seen.values()):
                for name, _ in clients.values():
                    tmux.send(name, text="draft-Пример")
                sent = True
        for rate in rates:
            name, _ = clients[rate]
            readings = seen[rate]
            ipc.check(len(readings) >= rate * 2, "too few visible updates")
            gaps = [(b[0] - a[0]) * 1000 for a, b in zip(readings, readings[1:])]
            ipc.check(all(a[1] < b[1] for a, b in zip(readings, readings[1:])), "stale level")
            tmux.send(name, key="C-q")
            tmux.wait_until(name, lambda lines: not any("METER " in line for line in lines)
                            and any("draft-Пример" in line for line in lines), 2, "meter stop and draft")
            print(f"{rate} Hz: {len(readings)} visible values, median gap {statistics.median(gaps):.1f} ms, "
                  f"max gap {max(gaps):.1f} ms, draft intact")
        time.sleep(0.4)
        for name, _ in clients.values():
            ipc.check("METER " not in "\n".join(tmux.capture(name)), "late timer repainted meter")


if __name__ == "__main__":
    run()

# EOF: "voice-meter-tmux.py"
