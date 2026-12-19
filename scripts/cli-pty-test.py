#!/usr/bin/env python3
"""PTY test for the shared CLI UI layer: hidden secret input for `we auth set`.

Usage: scripts/cli-pty-test.py [--bin bin/we]
Exit codes: 0 PASS/SKIP, 1 FAIL, 2 usage. Requires Linux + python3 pty.
"""
import argparse
import os
import pty
import select
import shutil
import subprocess
import sys
import tempfile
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
    return buf.decode("utf-8", "replace")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", default="bin/we")
    args = ap.parse_args()
    if not os.path.exists(args.bin):
        print(f"cli-pty-check: FAIL: binary not found: {args.bin}")
        return 1
    tmp = tempfile.mkdtemp(prefix="we-cli-pty-")
    master, slave = pty.openpty()
    env = os.environ.copy()
    env.update({"WE_AGENT_DIR": os.path.join(tmp, "agent"), "TERM": "xterm-256color"})
    secret = "pty-secret-value-123"
    proc = None
    try:
        proc = subprocess.Popen(
            [os.path.abspath(args.bin), "auth", "set", "--provider", "local"],
            stdin=slave, stdout=slave, stderr=slave, env=env,
            close_fds=True, preexec_fn=os.setsid,
        )
        os.close(slave)
        out = read_until(master, "API key for local", 6)
        if "API key for local" not in out:
            print("cli-pty-check: FAIL: hidden secret prompt not shown")
            print(out[-2000:])
            return 1
        os.write(master, (secret + "\n").encode())
        out += read_until(master, "auth: saved credentials for local", 6)
        if "auth: saved credentials for local" not in out:
            print("cli-pty-check: FAIL: auth set did not save credentials")
            print(out[-2000:])
            return 1
        if secret in out:
            print("cli-pty-check: FAIL: secret was echoed to the terminal")
            return 1
        try:
            rc = proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            print("cli-pty-check: FAIL: process did not exit")
            return 1
        if rc != 0:
            print(f"cli-pty-check: FAIL: exit code {rc}")
            return 1
        res = subprocess.run(
            [os.path.abspath(args.bin), "auth", "print-api-key", "--provider", "local"],
            env=env, capture_output=True, text=True,
        )
        if res.returncode != 0 or res.stdout.strip() != secret:
            print(f"cli-pty-check: FAIL: stored secret mismatch rc={res.returncode} out={res.stdout!r}")
            return 1
        print("cli-pty-check: ok (hidden secret prompt, saved credential, no echo)")
        return 0
    finally:
        try:
            if proc is not None and proc.poll() is None:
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
