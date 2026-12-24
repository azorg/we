#!/usr/bin/env python3
"""PTY smoke test for the we TUI (start/help/keys/config tree/model picker/redaction/resize/quit).

Usage: scripts/tui-pty-test.py [--bin bin/we]
Exit codes: 0 PASS/SKIP, 1 FAIL, 2 usage. Requires Linux + python3 pty.
"""
import argparse
import base64
import fcntl
import os
import pty
import re
import select
import shutil
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time


ESTIMATE = re.compile(rb"~(?!0\.0%)\d+\.\d%/128K")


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
    ws = os.path.join(tmp, "ws")
    os.makedirs(ws, exist_ok=True)
    with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
        f.write("default-model: local/m\nproviders:\n  local:\n    api: ollama\n    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n      m2: {}\n")
    proc = subprocess.Popen(
        [os.path.abspath(args.bin), "tui", "--no-approve"],
        stdin=slave, stdout=slave, stderr=slave,
        env=env, cwd=ws, close_fds=True, preexec_fn=os.setsid,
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
        out += read_until(master, "%/128K", 3)
        if not ESTIMATE.search(out.encode()):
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
        slow = slow_reader_check(os.path.abspath(args.bin), tmp)
        if slow is not None:
            print(f"tui-pty-check: FAIL: {slow}")
            return 1
        images = image_escape_check(os.path.abspath(args.bin), tmp)
        if images is not None:
            print(f"tui-pty-check: FAIL: {images}")
            return 1
        keys = keyboard_protocol_check(os.path.abspath(args.bin), tmp)
        if keys is not None:
            print(f"tui-pty-check: FAIL: {keys}")
            return 1
        sigs = signal_restore_check(os.path.abspath(args.bin), tmp)
        if sigs is not None:
            print(f"tui-pty-check: FAIL: {sigs}")
            return 1
        print("tui-pty-check: ok (start/help/keys/config tree/model picker/redaction/option forms/resize/slow-reader/inline-images/keyboard-protocol/signals/quit)")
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


def slow_reader_check(bin_path, tmp):
    """TD-027: throttled terminal reader (slow SSH line).

    The PTY master is drained in small chunks with a delay, so the TUI blocks
    on a full pty buffer between chunks. The session must start, render
    several frames, stay interruptible and exit cleanly (double Ctrl+C), and
    the byte stream must keep every frame intact: each frame is one DEC 2026
    synchronized-output block, so the 2026h/2026l markers must alternate and
    the stream must close with the alt-screen teardown. Returns None on PASS
    or a failure message.
    """
    import re

    agent_dir = os.path.join(tmp, "agent-slow")
    sessions_dir = os.path.join(tmp, "sessions-slow")
    ws = os.path.join(tmp, "ws-slow")
    for d in (agent_dir, sessions_dir, ws):
        os.makedirs(d, exist_ok=True)
    with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
        f.write("default-model: local/m\nproviders:\n  local:\n    api: ollama\n"
                "    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n")
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
    env = os.environ.copy()
    env.update({
        "TERM": "xterm-256color",
        "WE_AGENT_DIR": agent_dir,
        "WE_SESSION_DIR": sessions_dir,
        "NO_COLOR": "",
    })
    env.pop("WE_PROVIDER", None)
    env.pop("WE_MODEL", None)
    proc = subprocess.Popen(
        [bin_path, "tui", "--no-approve"],
        stdin=slave, stdout=slave, stderr=slave, cwd=ws,
        env=env, close_fds=True, preexec_fn=os.setsid,
    )
    os.close(slave)
    buf = bytearray()

    def pump(needle=None, timeout=25.0, chunk=512, delay=0.004):
        """Drain the pty slowly until needle, EOF or timeout."""
        end = time.time() + timeout
        while time.time() < end:
            r, _, _ = select.select([master], [], [], 0.05)
            if not r:
                if needle is not None and needle in buf:
                    return True
                if proc.poll() is not None:
                    return needle is None or needle in buf
                continue
            try:
                data = os.read(master, chunk)
            except OSError:
                return needle is None or needle in buf
            if not data:
                return needle is None or needle in buf
            buf.extend(data)
            if needle is not None and needle in buf:
                return True
            time.sleep(delay)
        return needle is None or (needle in buf)

    try:
        # With colors on, SGR styling splits "Type /help"; the footer label
        # stays contiguous, so it is the reliable startup needle here.
        if not pump(b"%/128K", 30) or not ESTIMATE.search(buf):
            return "slow reader: startup banner/footer not seen"
        os.write(master, b"/help\r")
        if not pump(b"Commands:", 30):
            return "slow reader: /help not rendered"
        for _ in range(3):
            os.write(master, b"/help\r")
        if not pump(b"Commands:", 30):
            return "slow reader: repeated /help not rendered"
        os.write(master, b"hello\r")
        if not pump(b"\x1b]133;A", 30):
            return "slow reader: OSC 133 prompt marker not emitted in color mode"
        if not pump(timeout=1.0):
            return "slow reader: frame stream stopped"
        os.write(master, b"\x03")
        time.sleep(0.1)
        os.write(master, b"\x03")
        pump(timeout=20)
        try:
            rc = proc.wait(timeout=15)
        except subprocess.TimeoutExpired:
            proc.kill()
            return "slow reader: process did not exit on double Ctrl+C"
        if rc != 0:
            return f"slow reader: exit code {rc}"
        data = bytes(buf)
        frames = len(re.findall(rb"\x1b\[\?2026h", data))
        if frames < 3:
            return f"slow reader: only {frames} frames rendered, want >=3"
        state = 0
        for m in re.finditer(rb"\x1b\[\?2026([hl])", data):
            if m.group(1) == b"h":
                if state != 0:
                    return "slow reader: nested DEC 2026 frame start"
                state = 1
            else:
                if state != 1:
                    return "slow reader: DEC 2026 frame end without start"
                state = 0
        if state != 0:
            return "slow reader: truncated frame (DEC 2026 start without end)"
        if b"\x1b[?1049h" not in data or b"\x1b[?1049l" not in data:
            return "slow reader: alt-screen enter/leave missing in the stream"
        if not ESTIMATE.search(data):
            return "slow reader: footer never rendered"
        if len(data) < 8192:
            return f"slow reader: only {len(data)} bytes drained"
        return None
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



def image_escape_check(bin_path, tmp):
    """D-148: inline image capability detection and graphics output.

    Without TMUX, TERM_PROGRAM=kitty selects the Kitty graphics protocol: the
    TUI asks for the cell geometry (CSI 16 t) and, once a prompt carries an
    @path image attachment, emits one Kitty graphics escape (a=T, f=100, q=2,
    C=1, c/r, i, base64 payload) instead of the text label. Inside tmux
    (TMUX set) the same prompt keeps the [image image/png] fallback label and
    no graphics escape reaches the terminal. Returns None on PASS or a failure
    message.
    """
    png = base64.b64decode(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
    )
    esc = chr(27)
    kitty_prefix = esc + "_G"
    cases = [
        ("kitty", {"TERM_PROGRAM": "kitty"}, True),
        ("tmux", {"TMUX": "/tmp/tmux-1000/default,1,0", "TERM_PROGRAM": "kitty"}, False),
    ]
    for name, extra_env, want_kitty in cases:
        agent_dir = os.path.join(tmp, "agent-img-" + name)
        sessions_dir = os.path.join(tmp, "sessions-img-" + name)
        ws = os.path.join(tmp, "ws-img-" + name)
        for d in (agent_dir, sessions_dir, ws):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(ws, "pic.png"), "wb") as f:
            f.write(png)
        with open(os.path.join(agent_dir, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\nquiet-startup: true\n"
                    "terminal:\n  showImages: true\n  imageWidthCells: 20\n  images: auto\n")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write("default-model: local/m\nproviders:\n  local:\n    api: ollama\n"
                    "    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n")
        master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
        env = os.environ.copy()
        env.update({
            "TERM": "xterm-256color",
            "WE_AGENT_DIR": agent_dir,
            "WE_SESSION_DIR": sessions_dir,
            "NO_COLOR": "1",
        })
        env.pop("WE_PROVIDER", None)
        env.pop("WE_MODEL", None)
        env.pop("TMUX", None)
        env.update(extra_env)
        proc = subprocess.Popen(
            [bin_path, "tui", "--no-approve"],
            stdin=slave, stdout=slave, stderr=slave, cwd=ws,
            env=env, close_fds=True, preexec_fn=os.setsid,
        )
        os.close(slave)
        buf = bytearray()

        def pump(needle=None, timeout=8.0):
            """Drain the pty until needle, EOF or timeout."""
            end = time.time() + timeout
            while time.time() < end:
                r, _, _ = select.select([master], [], [], 0.05)
                if not r:
                    if needle is not None and needle in buf:
                        return True
                    if proc.poll() is not None:
                        return needle is None or needle in buf
                    continue
                try:
                    data = os.read(master, 65536)
                except OSError:
                    return needle is None or needle in buf
                if not data:
                    return needle is None or needle in buf
                buf.extend(data)
                if needle is not None and needle in buf:
                    return True
            return needle is None or (needle in buf)

        try:
            if not pump(b"%/128K", 20) or not ESTIMATE.search(buf):
                return f"inline images ({name}): startup footer not rendered"
            if want_kitty and b"\x1b[16t" not in buf:
                return "inline images (kitty): cell size query CSI 16 t not sent"
            os.write(master, b"look @pic.png\r")
            if want_kitty:
                # The kitty case renders graphics and must not add the label.
                pump(kitty_prefix.encode(), 8)
            else:
                pump(b"[image image/png]", 8)
            pump(timeout=1.5)
            data = bytes(buf)
            if want_kitty:
                if kitty_prefix.encode() not in data:
                    return "inline images (kitty): no Kitty graphics escape emitted"
                for want in (b"a=T,f=100,q=2,C=1", b"c=1", b"r=1", b"i=",
                             b"iVBORw0KGgo"):
                    if want not in data:
                        return f"inline images (kitty): escape missing {want.decode()}"
                if b"[image image/png]" in data:
                    return "inline images (kitty): text label rendered next to the graphics"
                if b"]1337;" in data:
                    return "inline images (kitty): iTerm2 escape emitted"
            else:
                if kitty_prefix.encode() in data or b"]1337;" in data:
                    return "inline images (tmux): graphics escape emitted under tmux"
                if b"[image image/png]" not in data:
                    return "inline images (tmux): fallback label missing"
            os.write(master, b"/quit\r")
            try:
                rc = proc.wait(timeout=8)
            except subprocess.TimeoutExpired:
                proc.kill()
                return f"inline images ({name}): process did not exit on /quit"
            if rc != 0:
                return f"inline images ({name}): exit code {rc}"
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
    return None


def keyboard_protocol_check(bin_path, tmp):
    """Keyboard protocol cleanup on a slow terminal link.

    The capability replies (Kitty flags and DA1) are delivered 200 ms late, as
    on a slow SSH line, so the Kitty reply arrives after the startup window and
    the TUI switches from the modifyOtherKeys fallback to the Kitty protocol at
    runtime. On exit every enabled keyboard protocol must be reset and the tty
    termios restored; otherwise the shell keeps the modified keyboard mode and
    Ctrl+L (clear screen) stops working until `reset`. Returns None on PASS or
    a failure message.
    """
    agent_dir = os.path.join(tmp, "agent-keys")
    sessions_dir = os.path.join(tmp, "sessions-keys")
    ws = os.path.join(tmp, "ws-keys")
    for d in (agent_dir, sessions_dir, ws):
        os.makedirs(d, exist_ok=True)
    with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
        f.write("default-model: local/m\nproviders:\n  local:\n    api: ollama\n"
                "    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n")
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
    before = termios.tcgetattr(slave)
    env = os.environ.copy()
    env.update({
        "TERM": "xterm-256color",
        "WE_AGENT_DIR": agent_dir,
        "WE_SESSION_DIR": sessions_dir,
        "NO_COLOR": "1",
    })
    env.pop("WE_PROVIDER", None)
    env.pop("WE_MODEL", None)
    env.pop("TMUX", None)
    proc = subprocess.Popen(
        [bin_path, "tui", "--no-approve"],
        stdin=slave, stdout=slave, stderr=slave, cwd=ws,
        env=env, close_fds=True, preexec_fn=os.setsid,
    )
    os.close(slave)
    buf = bytearray()
    pending = []
    replied = set()

    def pump(needle=None, timeout=8.0):
        """Drain the pty, delivering delayed capability replies."""
        end = time.time() + timeout
        while time.time() < end:
            while pending and pending[0][0] <= time.time():
                os.write(master, pending.pop(0)[1])
            r, _, _ = select.select([master], [], [], 0.05)
            if r:
                try:
                    data = os.read(master, 65536)
                except OSError:
                    data = b""
                if data:
                    buf.extend(data)
                    if b"\x1b[?u" in data and "kitty" not in replied:
                        replied.add("kitty")
                        pending.append((time.time() + 0.2, b"\x1b[?0u"))
                    if b"\x1b[c" in data and "da1" not in replied:
                        replied.add("da1")
                        pending.append((time.time() + 0.2, b"\x1b[?62;22c"))
            if needle is not None and needle in buf:
                return True
            if proc.poll() is not None and not pending and not r:
                return needle is None or needle in buf
        return needle is None or (needle is not None and needle in buf)

    try:
        if not pump(b"%/128K", 20) or not ESTIMATE.search(buf):
            return "keyboard protocol: startup footer not rendered"
        # Let the delayed replies reach the TUI and switch the protocol.
        pump(timeout=1.0)
        data = bytes(buf)
        if b"\x1b[>4;2m" not in data:
            return "keyboard protocol: modifyOtherKeys fallback was not enabled at startup"
        if b"\x1b[>7u" not in data:
            return "keyboard protocol: late Kitty reply did not enable the Kitty protocol"
        os.write(master, b"/quit\r")
        pump(timeout=2.0)
        try:
            rc = proc.wait(timeout=8)
        except subprocess.TimeoutExpired:
            proc.kill()
            return "keyboard protocol: process did not exit on /quit"
        if rc != 0:
            return f"keyboard protocol: exit code {rc}"
        data = bytes(buf)
        if data.count(b"\x1b[>7u") != data.count(b"\x1b[<u"):
            return "keyboard protocol: Kitty protocol push/pop unbalanced in the stream"
        if data.rfind(b"\x1b[>4;0m") < data.rfind(b"\x1b[>4;2m"):
            return "keyboard protocol: modifyOtherKeys left enabled after the late Kitty reply"
        if termios.tcgetattr(master) != before:
            return "keyboard protocol: tty termios not restored after exit"
        return None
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


def signal_restore_check(bin_path, tmp):
    """Terminal restore on external termination signals.

    In raw mode Ctrl+C is a byte, so SIGINT/SIGQUIT reach the process only from
    an external kill or the process group; the TUI must still run its teardown
    (termios, alt-screen, keyboard protocols) instead of dying with the
    terminal left raw. Returns None on PASS or a failure message.
    """
    agent_dir = os.path.join(tmp, "agent-sig")
    sessions_dir = os.path.join(tmp, "sessions-sig")
    ws = os.path.join(tmp, "ws-sig")
    for d in (agent_dir, sessions_dir, ws):
        os.makedirs(d, exist_ok=True)
    with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
        f.write("default-model: local/m\nproviders:\n  local:\n    api: ollama\n"
                "    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n")
    for sig in (signal.SIGINT, signal.SIGQUIT, signal.SIGTERM, signal.SIGHUP):
        master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
        before = termios.tcgetattr(slave)
        env = os.environ.copy()
        env.update({
            "TERM": "xterm-256color",
            "WE_AGENT_DIR": agent_dir,
            "WE_SESSION_DIR": sessions_dir,
            "NO_COLOR": "1",
        })
        env.pop("WE_PROVIDER", None)
        env.pop("WE_MODEL", None)
        env.pop("TMUX", None)
        proc = subprocess.Popen(
            [bin_path, "tui", "--no-approve"],
            stdin=slave, stdout=slave, stderr=slave, cwd=ws,
            env=env, close_fds=True, preexec_fn=os.setsid,
        )
        os.close(slave)
        buf = bytearray()
        try:
            end = time.time() + 8.0
            while time.time() < end and not ESTIMATE.search(buf):
                r, _, _ = select.select([master], [], [], 0.1)
                if r:
                    try:
                        buf.extend(os.read(master, 65536))
                    except OSError:
                        break
            if not ESTIMATE.search(buf):
                return f"signals ({sig.name}): startup footer not rendered"
            os.killpg(os.getpgid(proc.pid), sig)
            end = time.time() + 6.0
            while time.time() < end:
                r, _, _ = select.select([master], [], [], 0.1)
                if r:
                    try:
                        data = os.read(master, 65536)
                    except OSError:
                        break
                    if not data:
                        break
                    buf.extend(data)
                if proc.poll() is not None and not r:
                    break
            try:
                rc = proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()
                return f"signals ({sig.name}): process did not exit"
            if rc != 0:
                return f"signals ({sig.name}): exit code {rc}"
            if b"\x1b[?1049l" not in bytes(buf):
                return f"signals ({sig.name}): alt-screen was not left on teardown"
            if b"\x1b[>4;0m" not in bytes(buf) and b"\x1b[<u" not in bytes(buf):
                return f"signals ({sig.name}): keyboard protocol was not reset"
            if termios.tcgetattr(master) != before:
                return f"signals ({sig.name}): tty termios not restored"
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
    return None


if __name__ == "__main__":
    sys.exit(main())
