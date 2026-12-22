#!/usr/bin/env python3
"""PTY smoke test for the we TUI (start/help/keys/config tree/model picker/redaction/resize/quit).

Usage: scripts/tui-pty-test.py [--bin bin/we]
Exit codes: 0 PASS/SKIP, 1 FAIL, 2 usage. Requires Linux + python3 pty.
"""
import argparse
import fcntl
import os
import pty
import select
import shutil
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time


def read_until(fd, needle, timeout=8.0):
    buf = b""
    end = time.time() + timeout
    while time.time() < end:
        r, _, _ = select.select([fd], [], [], 0.2)
        if r:
            try:
                chunk = os.read(fd, 65536)
            except OSError:
                break
            if not chunk:
                break
            buf += chunk
            if needle.encode() in buf:
                return buf.decode("utf-8", "replace")
        elif needle.encode() in buf:
            return buf.decode("utf-8", "replace")
        # process might exit
    return buf.decode("utf-8", "replace")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", default="bin/we")
    args = ap.parse_args()
    if not os.path.exists(args.bin):
        print(f"tui-pty-check: FAIL: binary not found: {args.bin}")
        return 1
    if not shutil.which("bash"):
        print("tui-pty-check: SKIP (no bash)")
        return 0
    tmp = tempfile.mkdtemp(prefix="we-tui-pty-")
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
    env = os.environ.copy()
    env.update({
        "TERM": "xterm-256color",
        "WE_AGENT_DIR": os.path.join(tmp, "agent"),
        "WE_SESSION_DIR": os.path.join(tmp, "sessions"),
        "NO_COLOR": "1",
    })
    env.pop("WE_PROVIDER", None)
    env.pop("WE_MODEL", None)
    agent_dir = os.path.join(tmp, "agent")
    os.makedirs(agent_dir, exist_ok=True)
    with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
        f.write("default-model: local/m\nproviders:\n  local:\n    api: ollama\n    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n      m2: {}\n")
    proc = subprocess.Popen(
        [os.path.abspath(args.bin), "tui", "--no-approve"],
        stdin=slave, stdout=slave, stderr=slave,
        env=env, close_fds=True, preexec_fn=os.setsid,
    )
    os.close(slave)
    out = ""
    try:
        out += read_until(master, "Type /help", 8)
        if "Type /help" not in out:
            print("tui-pty-check: FAIL: startup banner not seen")
            print(out[-2000:])
            return 1
        os.write(master, b"/help\r")
        out += read_until(master, "Commands:", 5)
        if "Commands:" not in out:
            print("tui-pty-check: FAIL: /help not rendered")
            return 1
        if "pi-compatible" in out:
            print("tui-pty-check: FAIL: unexpected pi-compatible label in UI")
            return 1
        os.write(master, b"/keys list\r")
        out += read_until(master, "app.subagent.tab9", 5)
        if "app.subagent.tab9" not in out:
            print("tui-pty-check: FAIL: /keys list not rendered")
            print(out[-3000:])
            return 1
        os.write(master, b"/config\r")
        out += read_until(master, "[config] Configuration (config)", 5)
        if "[config] Configuration (config)" not in out:
            print("tui-pty-check: FAIL: /config tree root not opened")
            print(out[-3000:])
            return 1
        os.write(master, b"\t")
        out += read_until(master, "\u2192 1)", 5)
        if "\u2192 1)" not in out:
            print("tui-pty-check: FAIL: /config root TAB did not highlight first branch")
            print(out[-3000:])
            return 1
        os.write(master, b"\t")
        out += read_until(master, "(2/68)", 5)
        if "(2/68)" not in out:
            print("tui-pty-check: FAIL: /config root TAB did not cycle branches")
            print(out[-3000:])
            return 1
        os.write(master, b"\x1b")
        out += read_until(master, "config cancelled", 5)
        if "config cancelled" not in out:
            print("tui-pty-check: FAIL: /config tree Esc did not cancel")
            return 1
        os.write(master, b"/model\r")
        out += read_until(master, "model> ", 5)
        if "model> " not in out:
            print("tui-pty-check: FAIL: model picker not opened")
            return 1
        os.write(master, b"\t\t")
        out += read_until(master, "(2/2)", 5)
        if "(2/2)" not in out:
            print("tui-pty-check: FAIL: model picker TAB did not cycle")
            print(out[-2500:])
            return 1
        os.write(master, b"\x1b")
        out += read_until(master, "model selection cancelled", 5)
        if "model selection cancelled" not in out:
            print("tui-pty-check: FAIL: model picker Esc did not cancel")
            return 1
        os.write(master, b"/model\r")
        out += read_until(master, "model> ", 5)
        os.write(master, b"\t\t")
        out += read_until(master, "(2/2)", 5)
        os.write(master, b"\r")  # confirm selected model
        out += read_until(master, "model: local/m2", 5)
        if "model: local/m2" not in out:
            print("tui-pty-check: FAIL: model picker Enter did not select model")
            print(out[-2500:])
            return 1
        os.write(master, b"/config redaction.policy\r")
        out += read_until(master, "config:redaction.policy=", 5)
        if "config:redaction.policy=ask" not in out:
            print("tui-pty-check: FAIL: /config redaction.policy not rendered")
            print(out[-2500:])
            return 1
        os.write(master, b"/config redaction.markers.prefix >\r")
        out += read_until(master, "applied: config:redaction.markers.prefix=>", 5)
        if "applied: config:redaction.markers.prefix=>" not in out:
            print("tui-pty-check: FAIL: /config redaction.markers.prefix write not applied")
            return 1
        os.write(master, b"/models provider list\r")
        out += read_until(master, "local ollama", 5)
        if "local ollama" not in out:
            print("tui-pty-check: FAIL: /models provider list not routed in the TUI")
            return 1
        os.write(master, b"/config models\r")
        out += read_until(master, "use /models", 5)
        if "use /models" not in out:
            print("tui-pty-check: FAIL: /config models retired hint missing")
            return 1
        # Resize 80x24 -> 40x20 triggers SIGWINCH redraw.
        fcntl.ioctl(master, termios.TIOCSWINSZ, struct.pack("HHHH", 20, 40, 0, 0))
        os.killpg(os.getpgid(proc.pid), signal.SIGWINCH)
        time.sleep(0.4)
        out += read_until(master, "dir:", 3)
        if "dir:" not in out:
            print("tui-pty-check: FAIL: footer missing after resize")
            return 1
        os.write(master, b"/quit\r")
        try:
            rc = proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            print("tui-pty-check: FAIL: process did not exit on /quit")
            return 1
        if rc != 0:
            print(f"tui-pty-check: FAIL: exit code {rc}")
            return 1
        print("tui-pty-check: ok (start/help/keys/config tree/model picker/redaction/option forms/resize/quit)")
        return 0
    finally:
        try:
            if proc.poll() is None:
                proc.kill()
        except Exception:
            pass
        try:
            os.close(master)
        except OSError:
            pass
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
