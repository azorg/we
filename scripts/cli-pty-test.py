#!/usr/bin/env python3
"""PTY test for the shared CLI UI layer: hidden secret input for
`we auth set`, the `we models` wizard, and the unified config tree.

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
        if not line_mode_interactive_check(args.bin, tmp):
            return 1
        if not models_interactive_pty_check(args.bin, tmp):
            return 1
        if not models_provider_tab_pty_check(args.bin, tmp):
            return 1
        if not models_scope_clean_check(args.bin, tmp):
            return 1
        if not config_option_accessibility_check(args.bin, tmp):
            return 1
        if not config_tree_tmux_check(args.bin, tmp):
            return 1
        print("cli-pty-check: ok (hidden secret prompt, saved credential, no echo; line TAB/history/cancel; config models --interactive TTY; provider TAB; config models add write scope; config tree/value TAB wrap; INV-CFG-002 option forms)")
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


def line_mode_interactive_check(bin_path, tmp):
    """Verify interactive line-mode TAB completion, history and Ctrl+C cancel."""
    agent = os.path.join(tmp, "line-agent")
    os.makedirs(agent, exist_ok=True)
    with open(os.path.join(agent, "models.yaml"), "w") as f:
        f.write(
            "default-model: local/m\n"
            "providers:\n"
            "  local:\n"
            "    api: openai-completions\n"
            "    base-url: http://127.0.0.1:1/v1\n"
            "    models:\n"
            "      m: {}\n"
        )
    m2, s2 = pty.openpty()
    env = os.environ.copy()
    env.update({"WE_AGENT_DIR": agent, "TERM": "xterm-256color"})
    p2 = None
    try:
        # stdin is a PTY while stdout is a pipe, so `we tui` uses line mode
        # with the interactive cliui line editor.
        p2 = subprocess.Popen(
            [os.path.abspath(bin_path), "tui", "--no-session", "--no-approve"],
            stdin=s2, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, env=env,
            close_fds=True, preexec_fn=os.setsid,
        )
        os.close(s2)
        s2 = -1
        # Wait for line-mode prompt before sending keys so the child has
        # already switched stdin to raw mode.
        pre = b""
        deadline = time.time() + 6
        while time.time() < deadline and b"type /help" not in pre:
            r, _, _ = select.select([p2.stdout], [], [], 0.2)
            if r:
                chunk = os.read(p2.stdout.fileno(), 4096)
                if not chunk:
                    break
                pre += chunk
        if b"type /help" not in pre:
            print(f"cli-pty-check: FAIL: line-mode prompt not shown: {pre[-500:]!r}")
            return False
        # TAB completes /thi -> "/thinking" via CompletionCycle; "/" + Up
        # recalls the command from the slash-command history (empty Up browses
        # prompts only); Ctrl+C cancels abc.
        os.write(m2, b"/thi\t\r/\x1b[A\rabc\x03/quit\r")
        try:
            rest, _ = p2.communicate(timeout=8)
        except subprocess.TimeoutExpired:
            p2.kill()
            print("cli-pty-check: FAIL: interactive line mode did not exit (TAB/cancel/history)")
            return False
        text = (pre + rest).decode("utf-8", "replace")
        if p2.returncode != 0:
            print(f"cli-pty-check: FAIL: interactive line mode exit code {p2.returncode}: {text[-1000:]}")
            return False
        if text.count("thinking: off") < 2:
            print(f"cli-pty-check: FAIL: TAB/history completion not executed twice: {text[-1500:]}")
            return False
        return True
    finally:
        try:
            if p2 is not None and p2.poll() is None:
                p2.kill()
        except Exception:
            pass
        try:
            os.close(m2)
        except OSError:
            pass
        if s2 != -1:
            try:
                os.close(s2)
            except OSError:
                pass


def models_interactive_pty_check(bin_path, tmp):
    """Verify `we models --interactive` runs on a TTY and hides the key."""
    agent = os.path.join(tmp, "models-interactive-agent")
    os.makedirs(agent, exist_ok=True)
    config_path = os.path.join(agent, "config.yaml")
    with open(config_path, "w") as f:
        f.write("theme: dark\n")
    config_before = open(config_path, "rb").read()
    master, slave = pty.openpty()
    env = os.environ.copy()
    env.update({"WE_AGENT_DIR": agent, "TERM": "xterm-256color"})
    secret = "pty-wizard-secret-456"
    proc = None
    try:
        proc = subprocess.Popen(
            [os.path.abspath(bin_path), "models", "--interactive"],
            stdin=slave, stdout=slave, stderr=slave, env=env,
            close_fds=True, preexec_fn=os.setsid,
        )
        os.close(slave)
        slave = -1
        total = ""

        def step(needle, send):
            nonlocal total
            chunk = read_until(master, needle, 6)
            total += chunk
            if needle not in total:
                print(f"cli-pty-check: FAIL: config models --interactive prompt {needle!r} not shown: {total[-1200:]!r}")
                return False
            os.write(master, (send + "\n").encode())
            return True

        steps = [
            ("Provider name [local]:", "local"),
            ("API (anthropic|openai|google|ollama) [ollama]:", "ollama"),
            ("Base URL [http://localhost:11434]:", "http://127.0.0.1:1"),
            ("Provider proxy (optional;", ""),
            ("Provider TLS insecure (true|false;", ""),
            ("Model id (e.g. llama3.1):", "m1"),
            ("Model proxy (optional;", ""),
            ("Model TLS insecure (true|false;", ""),
            ("Model name (optional):", ""),
            ("Context window tokens", ""),
            ("Max output tokens", ""),
            ("Thinking (true|false) [false]:", "true"),
            ("Tools (true|false) [false]:", "true"),
            ("API key (optional, hidden; empty=", secret),
            ("Pricing (1=cloud, 2=local, 3=skip) [3]:", "3"),
            ("Save and set default?", "Y"),
        ]
        for needle, send in steps:
            if not step(needle, send):
                return False
        tail = read_until(master, "config written:", 8)
        total += tail
        if "model saved: provider=local api=ollama model=m1" not in total:
            print(f"cli-pty-check: FAIL: config models --interactive did not save: {total[-1200:]!r}")
            return False
        if "auth: saved credentials for local" not in total:
            print(f"cli-pty-check: FAIL: config models --interactive did not save credentials: {total[-1200:]!r}")
            return False
        if secret in total:
            print("cli-pty-check: FAIL: config models --interactive echoed the API key")
            return False
        try:
            rc = proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            print("cli-pty-check: FAIL: config models --interactive did not exit")
            return False
        if rc != 0:
            print(f"cli-pty-check: FAIL: config models --interactive exit code {rc}")
            return False
        if not os.path.exists(os.path.join(agent, "models.yaml")):
            print("cli-pty-check: FAIL: config models --interactive did not create models.yaml")
            return False
        if open(config_path, "rb").read() != config_before:
            print("cli-pty-check: FAIL: config models --interactive modified existing config.yaml")
            return False
        return True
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
        if slave != -1:
            try:
                os.close(slave)
            except OSError:
                pass


def models_provider_tab_pty_check(bin_path, tmp):
    """Verify `we models --interactive` TAB-cycles configured providers on a TTY."""
    agent = os.path.join(tmp, "models-tab-agent")
    os.makedirs(agent, exist_ok=True)
    with open(os.path.join(agent, "models.yaml"), "w") as f:
        f.write(
            "default-model: zeta/m\n"
            "providers:\n"
            "  zeta:\n"
            "    api: ollama\n"
            "    base-url: http://127.0.0.1:1\n"
            "    models:\n"
            "      m: {}\n"
            "  alpha:\n"
            "    api: ollama\n"
            "    base-url: http://127.0.0.1:2\n"
            "    models:\n"
            "      m: {}\n"
        )
    master, slave = pty.openpty()
    env = os.environ.copy()
    env.update({"WE_AGENT_DIR": agent, "TERM": "xterm-256color"})
    proc = None
    try:
        proc = subprocess.Popen(
            [os.path.abspath(bin_path), "models", "--interactive"],
            stdin=slave, stdout=slave, stderr=slave, env=env,
            close_fds=True, preexec_fn=os.setsid,
        )
        os.close(slave)
        slave = -1
        total = read_until(master, "Provider name [zeta]:", 6)
        if "Provider name [zeta]:" not in total:
            print(f"cli-pty-check: FAIL: provider TAB prompt not shown: {total[-1200:]!r}")
            return False
        for key, marker in [(b"\t", "  alpha"), (b"\t", "  alpha"), (b"\x1b[B", "> alpha")]:
            os.write(master, key)
            chunk = read_until(master, "  zeta", 4)
            if (marker not in chunk or "  zeta" not in chunk or
                    "Provider name [zeta]:alpha" in chunk or "Provider name [zeta]:zeta" in chunk):
                print(f"cli-pty-check: FAIL: unexpected provider branch: {chunk[-1200:]!r}")
                return False
        os.write(master, b"\t")
        chunk = read_until(master, "Provider name [zeta]:alpha", 4)
        total += chunk
        if "Provider name [zeta]:alpha" not in total:
            print(f"cli-pty-check: FAIL: provider TAB did not offer alpha: {total[-1200:]!r}")
            return False
        os.write(master, b"\n")
        total += read_until(master, "API (anthropic|openai|google|ollama) [ollama]:", 4)
        if "API (anthropic|openai|google|ollama) [ollama]:" not in total:
            print(f"cli-pty-check: FAIL: provider TAB selection did not advance: {total[-1200:]!r}")
            return False
        os.write(master, b"cancel\n")
        total += read_until(master, "models cancelled", 4)
        if "models cancelled" not in total:
            print(f"cli-pty-check: FAIL: provider TAB models wizard did not cancel: {total[-1200:]!r}")
            return False
        try:
            rc = proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            print("cli-pty-check: FAIL: provider TAB models wizard did not exit")
            return False
        if rc != 0:
            print(f"cli-pty-check: FAIL: provider TAB models wizard exit code {rc}")
            return False
        return True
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
        if slave != -1:
            try:
                os.close(slave)
            except OSError:
                pass


def models_scope_clean_check(bin_path, tmp):
    """Verify `we models add` flags write only models.yaml when config.yaml is absent."""
    agent = os.path.join(tmp, "models-clean-agent")
    os.makedirs(agent, exist_ok=True)
    env = os.environ.copy()
    env.update({"WE_AGENT_DIR": agent, "TERM": "xterm-256color"})
    res = subprocess.run(
        [os.path.abspath(bin_path), "models", "add",
         "--provider", "local", "--api", "ollama",
         "--base-url", "http://127.0.0.1:1", "--model", "m1",
         "--default-model", "local/m1"],
        env=env, capture_output=True, text=True,
    )
    if res.returncode != 0:
        print(f"cli-pty-check: FAIL: config models add scope rc={res.returncode} out={res.stdout!r} err={res.stderr!r}")
        return False
    if os.path.exists(os.path.join(agent, "config.yaml")):
        print("cli-pty-check: FAIL: config models add created config.yaml in clean agent dir")
        return False
    models_path = os.path.join(agent, "models.yaml")
    if not os.path.exists(models_path):
        print("cli-pty-check: FAIL: config models add did not create models.yaml in clean agent dir")
        return False
    if "model saved: provider=local api=ollama model=m1 default=local/m1" not in res.stdout:
        print(f"cli-pty-check: FAIL: config models add output missing model saved line: {res.stdout!r}")
        return False
    if ("config written: " + models_path) not in res.stdout:
        print(f"cli-pty-check: FAIL: config models add output must name models.yaml: {res.stdout!r}")
        return False
    return True



def config_option_accessibility_check(bin_path, tmp):
    """Verify the canonical config option forms of INV-CFG-002 on the CLI."""
    base = os.path.join(tmp, "cfg-access")
    agent = os.path.join(base, "agent")
    ws = os.path.join(base, "ws")
    os.makedirs(agent, exist_ok=True)
    os.makedirs(os.path.join(ws, ".we"), exist_ok=True)
    with open(os.path.join(agent, "models.yaml"), "w") as f:
        f.write(
            "default-model: local/m\nproviders:\n  local:\n"
            "    api: ollama\n    base-url: http://127.0.0.1:1\n"
            "    models:\n      m: {}\n"
        )
    with open(os.path.join(ws, ".we", "config.yaml"), "w") as f:
        f.write("theme: dark\n")
    env = os.environ.copy()
    env.update({"WE_AGENT_DIR": agent, "TERM": "xterm-256color"})
    env.pop("WE_PROVIDER", None)
    env.pop("WE_MODEL", None)
    ws_canon = os.path.realpath(ws)
    bin_abs = os.path.abspath(bin_path)

    def run(*args):
        return subprocess.run([bin_abs, *args], cwd=ws, env=env, capture_output=True, text=True)

    # config:models stays a retired hint without execution or write (D-130 5.1).
    for args in (("config", "models"), ("config", "models", "local/m")):
        res = run(*args)
        if res.returncode != 2 or "use: we models" not in res.stderr:
            print(f"cli-pty-check: FAIL: we {' '.join(args)} = rc={res.returncode} err={res.stderr!r}")
            return False
    if os.path.exists(os.path.join(agent, "config.yaml")):
        print("cli-pty-check: FAIL: retired we config models wrote config.yaml")
        return False
    # --path addresses the project config file, never the user file (W-REQ-15).
    res = run("config", "--path", ".we/config.yaml", "theme", "gost")
    if res.returncode != 0 or "config:theme: gost" not in res.stdout:
        print(f"cli-pty-check: FAIL: we config --path theme = rc={res.returncode} out={res.stdout!r} err={res.stderr!r}")
        return False
    with open(os.path.join(ws, ".we", "config.yaml")) as f:
        if "theme: gost" not in f.read():
            print("cli-pty-check: FAIL: we config --path did not write .we/config.yaml")
            return False
    if os.path.exists(os.path.join(agent, "config.yaml")):
        print("cli-pty-check: FAIL: we config --path wrote the user config.yaml")
        return False
    # Nested config leaf round-trip (redaction.markers.prefix).
    res = run("config", "redaction.markers.prefix", "<")
    if res.returncode != 0 or "config:redaction.markers.prefix: <" not in res.stdout:
        print(f"cli-pty-check: FAIL: we config redaction.markers.prefix write = rc={res.returncode} out={res.stdout!r}")
        return False
    res = run("config", "redaction.markers.prefix")
    if res.returncode != 0 or res.stdout.strip() != "<":
        print(f"cli-pty-check: FAIL: we config redaction.markers.prefix read = rc={res.returncode} out={res.stdout!r}")
        return False
    res = run("config", "unset", "redaction.markers.prefix")
    if res.returncode != 0 or "reset: config:redaction.markers.prefix" not in res.stdout:
        print(f"cli-pty-check: FAIL: we config unset redaction.markers.prefix = rc={res.returncode} out={res.stdout!r}")
        return False
    # redaction markers stays a hint; redaction.yaml is addressed by path (D-130 5.2).
    res = run("redaction", "markers")
    if res.returncode != 2 or "use: we config redaction.markers.*" not in res.stderr:
        print(f"cli-pty-check: FAIL: we redaction markers = rc={res.returncode} err={res.stderr!r}")
        return False
    leaf = "projects." + ws_canon + ".policy"
    res = run("redaction", leaf, "send")
    if res.returncode != 0 or ("redaction:" + leaf + ": send") not in res.stdout:
        print(f"cli-pty-check: FAIL: we redaction {leaf} send = rc={res.returncode} out={res.stdout!r} err={res.stderr!r}")
        return False
    res = run("redaction", leaf)
    if res.returncode != 0 or res.stdout.strip() != "send":
        print(f"cli-pty-check: FAIL: we redaction {leaf} read = rc={res.returncode} out={res.stdout!r}")
        return False
    res = run("redaction", "unset", leaf)
    if res.returncode != 0 or ("reset: redaction:" + leaf) not in res.stdout:
        print(f"cli-pty-check: FAIL: we redaction unset {leaf} = rc={res.returncode} out={res.stdout!r}")
        return False
    if os.path.exists(os.path.join(agent, "redaction.yaml")):
        print("cli-pty-check: FAIL: redaction.yaml was not removed after unsetting the only policy")
        return False
    # mcp --scope project addresses the project mcp.yaml (W-REQ-15).
    res = run("mcp", "--scope", "project", "--project", ws_canon, "add", "projonly", "--command", "/bin/echo")
    if res.returncode != 0 or "mcp server added: projonly" not in res.stdout:
        print(f"cli-pty-check: FAIL: we mcp --scope project add = rc={res.returncode} out={res.stdout!r} err={res.stderr!r}")
        return False
    proj_mcp = os.path.join(ws, ".we", "mcp.yaml")
    if not os.path.exists(proj_mcp):
        print("cli-pty-check: FAIL: we mcp --scope project did not create .we/mcp.yaml")
        return False
    with open(proj_mcp) as f:
        if "projonly" not in f.read():
            print("cli-pty-check: FAIL: .we/mcp.yaml missing the added server")
            return False
    res = run("mcp", "--scope", "project", "--project", ws_canon, "servers.projonly.command")
    if res.returncode != 0 or res.stdout.strip() != "/bin/echo":
        print(f"cli-pty-check: FAIL: we mcp --scope project read = rc={res.returncode} out={res.stdout!r}")
        return False
    res = run("mcp", "servers.projonly.command")
    if res.returncode == 0:
        print("cli-pty-check: FAIL: the user mcp.yaml unexpectedly resolved the project server")
        return False
    return True

def config_tree_tmux_check(bin_path, tmp):
    """Verify interactive config tree/value TAB cycling, no flood and canonical paths in tmux."""
    if shutil.which("tmux") is None:
        print("cli-pty-check: SKIP config tree TAB wrap (tmux not installed)")
        return True
    tmux_dir = tempfile.mkdtemp(prefix="we-cli-tmux-", dir=tmp)
    sock = os.path.join(tmux_dir, "sock")
    agent = os.path.join(tmux_dir, "agent")
    os.makedirs(agent, exist_ok=True)
    conf = os.path.join(tmux_dir, "tmux.conf")
    with open(conf, "w") as f:
        f.write('set -g status off\nset -g default-terminal "xterm-256color"\nset -g escape-time 0\n')
    env = os.environ.copy()
    env.update({"TMUX_TMPDIR": tmux_dir, "TERM": "xterm-256color", "WE_AGENT_DIR": agent})

    def tmux(*args):
        return subprocess.run(
            ["tmux", "-S", sock, "-f", conf, *args],
            capture_output=True, text=True, env=env, timeout=10,
        )

    def capture(session, scrollback=False):
        args = ["capture-pane", "-p", "-J"]
        if scrollback:
            args += ["-S", "-500"]
        args += ["-t", session]
        return tmux(*args).stdout

    def wait_text(session, needle, timeout=6.0):
        deadline = time.time() + timeout
        last = ""
        while time.time() < deadline:
            out = capture(session)
            last = out
            if needle in out:
                return out
            time.sleep(0.08)
        print(f"cli-pty-check: FAIL: config tree wrap: missing {needle!r}: {last[-1200:]!r}")
        return ""

    try:
        r = tmux("new-session", "-d", "-s", "tree", "-x", "80", "-y", "24",
                 "-c", tmp, f"{os.path.abspath(bin_path)} config")
        if r.returncode != 0:
            print("cli-pty-check: FAIL: config tree tmux start: " + r.stderr.strip())
            return False
        text = wait_text("tree", "selected: (1/69)")
        if not text:
            return False
        if "hint: TAB/arrows cycle, Enter opens, Esc goes back" not in text:
            print(f"cli-pty-check: FAIL: config tree hint missing: {text[-1200:]!r}")
            return False
        full = capture("tree", scrollback=True)
        for expected in (
            "Configuration  [config]",
            "(1/69) Show configuration",
            "(4/69) Theme",
            "(69/69) Limits",
        ):
            if expected not in full:
                print(f"cli-pty-check: FAIL: implicit config branch tree missing {expected!r}: {full[-1600:]!r}")
                return False
        for old in ("root  [config]", "(1/7) Configuration", "(7/7) Auth"):
            if old in full:
                print(f"cli-pty-check: FAIL: deleted service root branch list still shown {old!r}: {full[-1600:]!r}")
                return False

        tmux("send-keys", "-t", "tree", "BTab")
        text = wait_text("tree", "selected: (69/69)")
        if not text:
            return False
        if "> (69/69) Limits" not in text:
            print(f"cli-pty-check: FAIL: config branch Shift+Tab wrap missing selected item: {text[-1200:]!r}")
            return False
        tmux("send-keys", "-t", "tree", "Tab")
        text = wait_text("tree", "selected: (1/69)")
        if not text:
            return False
        tmux("send-keys", "-t", "tree", "Tab")
        text = wait_text("tree", "selected: (2/69)")
        if not text:
            return False
        tmux("send-keys", "-t", "tree", "BTab")
        text = wait_text("tree", "selected: (1/69)")
        if not text:
            return False
        if text.count("selected:") != 1 or text.count("hint: TAB/arrows cycle") != 1:
            print(f"cli-pty-check: FAIL: config branch TAB flooded prompt blocks: {text[-1200:]!r}")
            return False
        if len(text.splitlines()) > 24:
            print(f"cli-pty-check: FAIL: config tree output exceeds tmux pane: {len(text.splitlines())} lines")
            return False
        tmux("send-keys", "-t", "tree", "Escape")
        deadline = time.time() + 5.0
        while time.time() < deadline:
            if tmux("has-session", "-t", "tree").returncode != 0:
                break
            probe = capture("tree")
            if any(old in probe for old in ("(7/7) Auth", "(1/7) Configuration")):
                print(f"cli-pty-check: FAIL: Esc at implicit branch root exposed service root: {probe[-1200:]!r}")
                return False
            time.sleep(0.08)
        else:
            print(f"cli-pty-check: FAIL: Esc at implicit config branch root did not close tree: {capture('tree')[-1200:]!r}")
            return False
        if os.path.exists(os.path.join(agent, "config.yaml")):
            print("cli-pty-check: FAIL: cancelled config tree wrote config.yaml")
            return False

        # ADR-0034: the value picker is reached through the tree (Enter on Theme).
        r = tmux("new-session", "-d", "-s", "value", "-x", "80", "-y", "24",
                 "-c", tmp, f"{os.path.abspath(bin_path)} config")
        if r.returncode != 0:
            print("cli-pty-check: FAIL: config value tmux start: " + r.stderr.strip())
            return False
        if not wait_text("value", "selected: (1/69)"):
            return False
        tmux("send-keys", "-t", "value", "-l", "theme")
        tmux("send-keys", "-t", "value", "Tab")
        tmux("send-keys", "-t", "value", "Enter")
        text = wait_text("value", "path: Configuration > Theme")
        if not text:
            return False
        if "Theme: dark" not in text:
            print(f"cli-pty-check: FAIL: config value prompt missing current theme: {text[-1200:]!r}")
            return False
        for expected_selected, expected_valid in (
            ("selected: (4/14)", "Theme: dracula"),
            ("selected: (5/14)", "Theme: gost"),
            ("selected: (6/14)", "Theme: green-unix"),
        ):
            tmux("send-keys", "-t", "value", "Tab")
            text = wait_text("value", expected_selected)
            if not text:
                return False
            if expected_valid not in text:
                print(f"cli-pty-check: FAIL: config value TAB cycle missing {expected_valid!r}: {text[-1200:]!r}")
                return False
        if text.count("path: Configuration > Theme") != 1:
            print(f"cli-pty-check: FAIL: config value TAB flooded path lines: {text[-1200:]!r}")
            return False
        if text.count("selected:") != 1 or text.count("Theme:") != 1:
            print(f"cli-pty-check: FAIL: config value TAB flooded prompt blocks: {text[-1200:]!r}")
            return False
        return True
    finally:
        tmux("kill-server")


if __name__ == "__main__":
    sys.exit(main())
