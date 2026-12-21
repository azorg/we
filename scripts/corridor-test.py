#!/usr/bin/env python3
"""Automated full corridor test for we 0.0.1 (ADR-0022 unified config tree).

Drives a clean agent directory through the full corridor:
  - clean start/help (CLI + TUI)
  - 3 cloud + 4 local models (part via CLI, part via TUI wizard)
  - default model selectors (CLI + TUI /model)
  - light/dark themes (TUI/CLI)
  - project permissions read-all + write/edit (CLI/TUI)
  - local energy calibration (CLI/TUI)
  - final validation, JSON summaries, permissions and secret-leak scan

Secrets are read only from --auth-source and passed to `config auth set
--api-key-stdin`; they are never written to artifacts or argv. The agent
directory must be absent or empty before the run (cleanup is explicit).
"""
import argparse
import hashlib
import json
import os
import re
import shlex
import shutil
import stat
import subprocess
import sys
import tempfile
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


class CorridorFail(Exception):
    pass


def norm(s):
    return re.sub(r"\s+", " ", s).strip()


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
    return h.hexdigest()


def parse_auth_yaml(path):
    """Parse the simple two-level auth.yaml shape without third-party YAML."""
    text = open(path, encoding="utf-8").read()
    entries = {}
    cur = None
    for line in text.splitlines():
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        if not line.startswith((" ", "\t")):
            m = re.match(r"^([A-Za-z0-9_.-]+):\s*$", line)
            if m:
                cur = m.group(1)
                entries[cur] = {}
            continue
        m = re.match(r"^\s+([A-Za-z0-9_.-]+):\s*(.*)$", line)
        if m and cur is not None:
            key, val = m.group(1), m.group(2).strip()
            if len(val) >= 2 and val[0] == val[-1] and val[0] in "\"'":
                val = val[1:-1]
            entries[cur][key] = val
    return entries


class Tui:
    def __init__(self, corridor, name="we"):
        self.c = corridor
        self.name = name
        self.tmp = tempfile.mkdtemp(prefix="we-corridor-tui-")
        self.sock = os.path.join(self.tmp, "sock")
        self.conf = os.path.join(self.tmp, "tmux.conf")
        with open(self.conf, "w") as f:
            f.write(
                "set -g status off\n"
                'set -g default-terminal "xterm-256color"\n'
                "set -g escape-time 0\n"
                "set -g history-limit 4000\n"
            )
        self.env = os.environ.copy()
        self.env["TMUX_TMPDIR"] = self.tmp
        self.env["TERM"] = "xterm-256color"

    def cmd(self, *args, timeout=20):
        return subprocess.run(
            ["tmux", "-S", self.sock, "-f", self.conf, *args],
            capture_output=True, text=True, env=self.env, timeout=timeout,
        )

    def alive(self):
        return self.cmd("has-session", "-t", self.name).returncode == 0

    def start(self):
        if self.alive():
            self.cmd("kill-session", "-t", self.name)
        envs = {
            "HOME": self.c.home,
            "WE_AGENT_DIR": self.c.agent_dir,
            "TERM": "xterm-256color",
            "NO_COLOR": "",
            "LANG": "C.UTF-8",
            "LC_ALL": "C.UTF-8",
        }
        env_prefix = " ".join(f"{k}={shlex.quote(v)}" for k, v in envs.items())
        command = (
            f"env {env_prefix} {shlex.quote(self.c.bin)} tui "
            "--no-approve --no-session"
        )
        r = self.cmd(
            "new-session", "-d", "-s", self.name, "-x", "80", "-y", "24",
            "-c", self.c.workdir, command,
        )
        if r.returncode != 0:
            raise CorridorFail("tmux new-session failed: " + r.stderr.strip())
        self.wait_text("dir:", 10)
        self.wait_text("sess:", 10)
        size = self.cmd("display-message", "-p", "-t", self.name, "#{pane_width} #{pane_height}").stdout.strip()
        if size != "80 24":
            raise CorridorFail(f"TUI size {size!r}, want 80x24")

    def stop(self):
        if not self.alive():
            return
        try:
            self.send_text("/quit")
            self.send_key("Enter")
            deadline = time.monotonic() + 4
            while time.monotonic() < deadline:
                if not self.alive():
                    return
                time.sleep(0.05)
        finally:
            if self.alive():
                self.cmd("kill-session", "-t", self.name)

    def cleanup(self):
        self.stop()
        self.cmd("kill-server")
        shutil.rmtree(self.tmp, ignore_errors=True)

    def capture(self, ansi=False, history=False):
        args = ["capture-pane", "-p", "-t", self.name]
        if ansi:
            args.insert(2, "-e")
        if history:
            args += ["-S", "-"]
        r = self.cmd(*args)
        if r.returncode != 0:
            return []
        return r.stdout.rstrip("\n").splitlines()

    def wait_text(self, needle, timeout=12.0, history=False):
        want = norm(needle)
        deadline = time.monotonic() + timeout
        text = ""
        while time.monotonic() < deadline:
            lines = self.capture(history=history)
            text = "\n".join(lines)
            if want in norm(text):
                return text
            if not self.alive():
                raise CorridorFail(f"TUI exited while waiting for {needle!r}:\n{text}")
            time.sleep(0.05)
        raise CorridorFail(f"TUI timeout waiting for {needle!r}; screen:\n{text}")

    def wait_gone(self, needle, timeout=8.0):
        want = norm(needle)
        deadline = time.monotonic() + timeout
        text = ""
        while time.monotonic() < deadline:
            lines = self.capture()
            text = "\n".join(lines)
            if want not in norm(text):
                return text
            time.sleep(0.05)
        raise CorridorFail(f"TUI timeout waiting for {needle!r} to disappear; screen:\n{text}")

    def send_text(self, text):
        r = self.cmd("send-keys", "-t", self.name, "-l", text)
        if r.returncode != 0:
            raise CorridorFail("tmux send-text failed: " + r.stderr.strip())

    def send_key(self, key):
        r = self.cmd("send-keys", "-t", self.name, key)
        if r.returncode != 0:
            raise CorridorFail("tmux send-key failed: " + r.stderr.strip())

    def send_line(self, text):
        if text:
            self.send_text(text)
        self.send_key("Enter")

    def footer(self):
        lines = self.capture()
        for i in range(len(lines) - 1, max(-1, len(lines) - 4), -1):
            if "dir:" in lines[i]:
                return lines[i]
        return ""

    def wizard(self, steps, artifact_note, timeout=120):
        self.send_line("/config models add")
        self.wait_text("Provider name", 10)
        for needle, answer in steps:
            self.wait_text(needle, 15)
            if answer:
                self.send_text(answer)
            self.send_key("Enter")
        self.wait_text("wizard saved:", timeout)
        self.wait_text("reloaded:", 15)
        self.c.append_artifact(artifact_note)
        self.c.append_artifact(self.capture_full())

    def capture_full(self):
        lines = self.capture(history=True)
        return "\n".join(lines) + "\n--- visible ---\n" + "\n".join(self.capture()) + "\n"


class Corridor:
    def __init__(self, args):
        self.bin = os.path.abspath(args.bin)
        self.agent_dir = os.path.abspath(os.path.expanduser(args.agent_dir))
        self.home = os.path.abspath(os.path.expanduser(args.home))
        self.workdir = os.path.abspath(args.workdir)
        self.out = os.path.abspath(os.path.expanduser(args.out))
        self.auth_source = os.path.abspath(os.path.expanduser(args.auth_source)) if args.auth_source else ""
        self.secrets = []
        self.stage_no = 0
        self.stage_path = None
        self.started = time.monotonic()
        self.observations = []
        self.env = os.environ.copy()
        for k in (
            "WE_AGENT_DIR", "WE_PROVIDER", "WE_MODEL", "WE_BASE_URL",
            "WE_PERMISSION_MODE", "WE_MAX_TOKENS", "WE_MAX_STEPS",
            "WE_SESSION_DIR", "WE_LOG_LEVEL", "WE_OFFLINE", "WE_VERBOSE",
            "WE_THEME", "WE_QUIET_STARTUP",
        ):
            self.env.pop(k, None)
        self.env.update({
            "HOME": self.home,
            "WE_AGENT_DIR": self.agent_dir,
            "NO_COLOR": "1",
            "LANG": "C.UTF-8",
            "LC_ALL": "C.UTF-8",
        })

    def begin(self, slug):
        self.stage_no += 1
        self.stage_path = os.path.join(self.out, f"{self.stage_no:02d}-{slug}.txt")
        self.write(f"=== Stage {self.stage_no}: {slug} ===\n")
        self.line(f"date: {time.strftime('%Y-%m-%dT%H:%M:%S%z')}")

    def write(self, text):
        os.makedirs(self.out, exist_ok=True)
        with open(self.stage_path, "a", encoding="utf-8") as f:
            f.write(text)

    def line(self, text=""):
        self.write(text + "\n")

    def append_artifact(self, text):
        self.line(text.rstrip("\n"))

    def run_cli(self, args, expect_rc=0, input_text=None, secret_input=False, timeout=300):
        cmd_display = "we " + " ".join(shlex.quote(a) for a in args)
        t0 = time.monotonic()
        cp = subprocess.run(
            [self.bin] + args,
            input=(input_text if input_text is not None else None),
            cwd=self.workdir, env=self.env, text=True,
            capture_output=True, timeout=timeout,
        )
        dur = time.monotonic() - t0
        shown_out = cp.stdout
        shown_err = cp.stderr
        if secret_input:
            for s in self.secrets:
                if s and (s in shown_out or s in shown_err or s in cmd_display):
                    raise CorridorFail("secret leaked in CLI output/argv")
        self.line(f"$ {cmd_display}" + ("  # input via stdin (hidden)" if secret_input else ""))
        self.line(f"rc={cp.returncode} duration={dur:.2f}s")
        if shown_out:
            self.line("--- stdout ---")
            self.write(shown_out if shown_out.endswith("\n") else shown_out + "\n")
        if shown_err:
            self.line("--- stderr ---")
            self.write(shown_err if shown_err.endswith("\n") else shown_err + "\n")
        if expect_rc is not None and cp.returncode != expect_rc:
            raise CorridorFail(f"command failed (rc={cp.returncode}, want {expect_rc}): {cmd_display}\n{cp.stderr}{cp.stdout}")
        return cp

    def validate(self):
        cp = self.run_cli(["config", "validate"])
        if "config: ok" not in cp.stdout:
            raise CorridorFail("config validate output missing config: ok: " + cp.stdout)
        return cp

    def get_value(self, path):
        cp = self.run_cli(["config", "get", path])
        return cp.stdout.strip().splitlines()[-1] if cp.stdout.strip() else ""

    def models_json(self):
        cp = self.run_cli(["config", "models", "list", "--json"])
        return json.loads(cp.stdout)

    def permissions_json(self):
        cp = self.run_cli(["config", "permissions", "list", "--json"])
        return json.loads(cp.stdout)

    def check_clean_start(self):
        if os.path.exists(self.agent_dir):
            leftovers = []
            for root, dirs, files in os.walk(self.agent_dir):
                leftovers.extend(os.path.join(root, f) for f in files)
            if leftovers:
                raise CorridorFail(f"agent dir is not clean: {self.agent_dir} has {len(leftovers)} files")
        if not os.path.isdir(self.workdir):
            raise CorridorFail(f"workdir missing: {self.workdir}")

    def load_auth_source(self):
        if not self.auth_source:
            return {}
        entries = parse_auth_yaml(self.auth_source)
        for provider in ("opencode-go", "deepseek"):
            key = entries.get(provider, {}).get("key", "")
            if not key:
                raise CorridorFail(f"auth source missing key for provider {provider}")
            self.secrets.append(key)
        return entries

    def seed_auth(self, entries):
        for provider in ("opencode-go", "deepseek"):
            self.run_cli(
                ["config", "auth", "set", "--provider", provider, "--api-key-stdin"],
                input_text=entries[provider]["key"] + "\n", secret_input=True,
            )

    def tui_help_stage(self):
        self.begin("clean-start-and-help")
        self.run_cli(["--version"])
        self.run_cli(["--help"])
        self.run_cli(["config", "--help"])
        self.run_cli(["config", "models", "--help"])
        self.line("--- clean state check before TUI ---")
        self.line("agent dir absent or empty; auth/config models not yet written")
        t = Tui(self)
        try:
            t.start()
            self.append_artifact("TUI startup:\n" + "\n".join(t.capture()))
            t.send_line("/help")
            t.wait_text("Commands:")
            t.wait_text("/config")
            t.send_line("/help /config")
            t.wait_text("Arguments:")
            self.append_artifact("TUI /help /config:\n" + "\n".join(t.capture()))
            t.send_line("/config")
            t.wait_text("[config] Configuration (config)")
            t.send_key("Tab")
            t.wait_text("→ 1)")
            self.append_artifact("TUI /config root after TAB:\n" + "\n".join(t.capture()))
            t.send_key("Escape")
            t.wait_text("config cancelled")
            self.append_artifact("TUI config cancelled:\n" + "\n".join(t.footer()))
        finally:
            t.cleanup()
        self.line("Stage PASS")

    def stage_cloud_models(self, entries):
        self.begin("cloud-models")
        # Seed credentials via stdin so the TUI wizard can leave API key empty.
        self.seed_auth(entries)
        self.run_cli(["config", "auth", "status", "--provider", "opencode-go"])
        self.run_cli(["config", "auth", "status", "--provider", "deepseek"])
        # 1. OpenCode Go Flash via TUI wizard.
        t = Tui(self)
        try:
            t.start()
            steps = [
                ("Provider name", "opencode-go"),
                ("API (anthropic", "anthropic-messages"),
                ("Base URL", "https://opencode.ai/inference/go/anthropic"),
                ("Provider proxy", ""),
                ("Model id", "deepseek-v4.1-flash"),
                ("Model proxy", ""),
                ("Model name", "DeepSeek V4.1 Flash (opencode.ai)"),
                ("Context window tokens", "1M"),
                ("Max output tokens", "32768"),
                ("Thinking (true", "true"),
                ("Tools (true", "true"),
                ("API key (optional", ""),
                ("Pricing", "1"),
                ("Input price per 1M tokens", "0.30"),
                ("Output price per 1M tokens", "1.20"),
                ("Cache read price per 1M tokens", "0.006"),
                ("Cache write price per 1M tokens", ""),
                ("Currency", "USD"),
                ("Save and set default", "Y"),
            ]
            t.wizard(steps, "TUI wizard 1 (opencode-go/deepseek-v4.1-flash) saved:")
            t.wait_text("model:opencode-go/deepseek-v4.1-flash", 8)
            if "model:opencode-go/deepseek-v4.1-flash" not in t.footer():
                raise CorridorFail("footer missing opencode-go Flash after TUI wizard: " + t.footer())
            self.append_artifact("TUI footer after wizard 1: " + t.footer())
        finally:
            t.cleanup()
        self.validate()
        # 2. OpenCode Go Pro via CLI.
        self.run_cli([
            "config", "models", "add",
            "--provider", "opencode-go", "--model", "deepseek-v4-pro",
            "--name", "DeepSeek V4 Pro (opencode.ai)",
            "--context-window", "1M", "--max-tokens", "32768",
            "--thinking", "--tools",
            "--input-cost", "1.32", "--output-cost", "3.96",
            "--cache-read-cost", "0.044", "--currency", "USD",
            "--no-default",
        ])
        self.validate()
        if self.get_value("models:default-model") != "opencode-go/deepseek-v4.1-flash":
            raise CorridorFail("default-model changed by Pro CLI add")
        # 3. DeepSeek direct API Flash via CLI.
        self.run_cli([
            "config", "models", "add",
            "--provider", "deepseek", "--api", "openai-completions",
            "--base-url", "https://api.deepseek.com",
            "--auth-ref", "deepseek", "--api-key-env", "DEEPSEEK_API_KEY",
            "--model", "deepseek-flash",
            "--name", "DeepSeek V4.1 Flash (deepseek.com)",
            "--context-window", "1M", "--max-tokens", "32768",
            "--thinking", "--tools",
            "--input-cost", "0.30", "--output-cost", "1.20",
            "--cache-read-cost", "0.006", "--currency", "USD",
            "--no-default",
        ])
        self.validate()
        if self.get_value("models:default-model") != "opencode-go/deepseek-v4.1-flash":
            raise CorridorFail("default-model changed by deepseek CLI add")
        models = self.models_json()
        refs = {m["ref"] for m in models}
        want = {
            "opencode-go/deepseek-v4.1-flash",
            "opencode-go/deepseek-v4-pro",
            "deepseek/deepseek-flash",
        }
        if refs != want:
            raise CorridorFail(f"cloud models mismatch: got {sorted(refs)}, want {sorted(want)}")
        default = [m["ref"] for m in models if m.get("default")]
        if default != ["opencode-go/deepseek-v4.1-flash"]:
            raise CorridorFail(f"default model mismatch: {default}")
        # Basic field assertions.
        byref = {m["ref"]: m for m in models}
        for ref, price in {
            "opencode-go/deepseek-v4.1-flash": (0.30, 1.20, 0.006),
            "opencode-go/deepseek-v4-pro": (1.32, 3.96, 0.044),
            "deepseek/deepseek-flash": (0.30, 1.20, 0.006),
        }.items():
            m = byref[ref]
            for key, val in zip(("input-cost", "output-cost", "cache-read-cost"), price):
                if abs(float(m.get(key, 0)) - val) > 1e-9:
                    raise CorridorFail(f"{ref} {key}={m.get(key)} want {val}")
            if m.get("context-window") != 1000000 or m.get("max-tokens") != 32768:
                raise CorridorFail(f"{ref} limits wrong: {m}")
            if not m.get("thinking") or not m.get("tools"):
                raise CorridorFail(f"{ref} capabilities missing")
            if m.get("currency") != "USD":
                raise CorridorFail(f"{ref} currency wrong")
        self.line("Stage PASS: 3 cloud models configured (1 TUI + 2 CLI)")

    def stage_local_models(self):
        self.begin("local-models")
        # 4. bigpc-q4 via TUI wizard.
        t = Tui(self)
        try:
            t.start()
            steps = [
                ("Provider name", "bigpc-q4"),
                ("API (anthropic", "openai-completions"),
                ("Base URL", "http://[fd00:8d00:7bc:6ce:292:6ae4:cdb6:77a5]:18020/v1"),
                ("Provider proxy", ""),
                ("Model id", "qwen4-35b-a3b"),
                ("Model proxy", ""),
                ("Model name", "Qwen4-35B-A3B (bigpc, IPv6)"),
                ("Context window tokens", "262144"),
                ("Max output tokens", "32768"),
                ("Thinking (true", "true"),
                ("Tools (true", "true"),
                ("API key (optional", ""),
                ("Pricing", "2"),
                ("Power draw watts", "350"),
                ("Electricity price per kWh", "10"),
                ("Currency", "RUB"),
                ("Energy J/token", ""),
                ("Save and set default", "n"),
            ]
            t.wizard(steps, "TUI wizard 2 (bigpc-q4/qwen4-35b-a3b) saved:")
            if "model:opencode-go/deepseek-v4.1-flash" not in t.footer():
                raise CorridorFail("footer/default changed after bigpc wizard: " + t.footer())
            self.append_artifact("TUI footer after bigpc wizard: " + t.footer())
        finally:
            t.cleanup()
        self.validate()
        # 5. barepc-q4 via TUI wizard.
        t = Tui(self)
        try:
            t.start()
            steps = [
                ("Provider name", "barepc-q4"),
                ("API (anthropic", "openai-completions"),
                ("Base URL", "http://[fd00:bea2:3552:3732:aac8:30fd:9d07:ef55]:18030/v1"),
                ("Provider proxy", ""),
                ("Model id", "qwen4-35b-a3b"),
                ("Model proxy", ""),
                ("Model name", "Qwen4-35B-A3B (barepc, IPv6)"),
                ("Context window tokens", "131072"),
                ("Max output tokens", "32768"),
                ("Thinking (true", "true"),
                ("Tools (true", "true"),
                ("API key (optional", ""),
                ("Pricing", "2"),
                ("Power draw watts", "220"),
                ("Electricity price per kWh", "10"),
                ("Currency", "RUB"),
                ("Energy J/token", ""),
                ("Save and set default", "n"),
            ]
            t.wizard(steps, "TUI wizard 3 (barepc-q4/qwen4-35b-a3b) saved:")
            if "model:opencode-go/deepseek-v4.1-flash" not in t.footer():
                raise CorridorFail("footer/default changed after barepc wizard: " + t.footer())
            self.append_artifact("TUI footer after barepc wizard: " + t.footer())
        finally:
            t.cleanup()
        self.validate()
        # 6. backpc-q4 via CLI.
        self.run_cli([
            "config", "models", "add",
            "--provider", "backpc-q4", "--api", "openai-completions",
            "--base-url", "http://127.0.0.1:18030/v1",
            "--model", "qwen4-35b-a3b",
            "--name", "Qwen4-35B-A3B (backpc, local)",
            "--context-window", "131072", "--max-tokens", "32768",
            "--thinking", "--tools",
            "--power-watts", "220", "--energy-price-kwh", "10",
            "--currency", "RUB", "--no-default",
        ])
        self.validate()
        # 7. midipc-q4 via CLI.
        self.run_cli([
            "config", "models", "add",
            "--provider", "midipc-q4", "--api", "openai-completions",
            "--base-url", "http://[fd00:3c34:9203:967f:9ffe:3e4e:8750:d529]:8080/v1",
            "--model", "qwen4-35b-a3b",
            "--name", "Qwen4-35B-A3B (midipc, IPv6)",
            "--context-window", "131072", "--max-tokens", "32768",
            "--thinking", "--tools",
            "--power-watts", "220", "--energy-price-kwh", "10",
            "--currency", "RUB", "--no-default",
        ])
        self.validate()
        models = self.models_json()
        refs = {m["ref"] for m in models}
        want = {
            "opencode-go/deepseek-v4.1-flash",
            "opencode-go/deepseek-v4-pro",
            "deepseek/deepseek-flash",
            "bigpc-q4/qwen4-35b-a3b",
            "barepc-q4/qwen4-35b-a3b",
            "backpc-q4/qwen4-35b-a3b",
            "midipc-q4/qwen4-35b-a3b",
        }
        if refs != want:
            raise CorridorFail(f"model set mismatch: got {sorted(refs)}, want {sorted(want)}")
        byref = {m["ref"]: m for m in models}
        for ref, ctx, watts in [
            ("bigpc-q4/qwen4-35b-a3b", 262144, 350),
            ("barepc-q4/qwen4-35b-a3b", 131072, 220),
            ("backpc-q4/qwen4-35b-a3b", 131072, 220),
            ("midipc-q4/qwen4-35b-a3b", 131072, 220),
        ]:
            m = byref[ref]
            if m.get("context-window") != ctx or m.get("max-tokens") != 32768:
                raise CorridorFail(f"{ref} limits: {m}")
            if not m.get("thinking") or not m.get("tools"):
                raise CorridorFail(f"{ref} capabilities missing")
            if float(m.get("power-watts", 0)) != watts:
                raise CorridorFail(f"{ref} power-watts {m.get('power-watts')} want {watts}")
            if float(m.get("energy-price-kwh", 0)) != 10 or m.get("currency") != "RUB":
                raise CorridorFail(f"{ref} tariff wrong: {m}")
            if m.get("input-cost") or m.get("output-cost") or m.get("cache-read-cost"):
                raise CorridorFail(f"{ref} local model has cloud token costs: {m}")
        if self.get_value("models:default-model") != "opencode-go/deepseek-v4.1-flash":
            raise CorridorFail("default-model changed after local additions")
        self.line("Stage PASS: 4 local models configured (2 TUI + 2 CLI); total 7 models / 6 providers")

    def stage_selectors(self):
        self.begin("default-selectors")
        self.run_cli(["config", "models", "model", "default", "opencode-go/deepseek-v4.1-flash"])
        if self.get_value("models:default-model") != "opencode-go/deepseek-v4.1-flash":
            raise CorridorFail("explicit default failed")
        for selector, fallback in (("last", "opencode-go/deepseek-v4.1-flash"),
                                   ("auto", "opencode-go/deepseek-v4.1-flash"),
                                   ("default", "opencode-go/deepseek-v4.1-flash")):
            self.run_cli(["config", "set", "models:default-model", selector])
            if self.get_value("models:default-model") != selector:
                raise CorridorFail(f"default selector {selector} not saved")
            if self.get_value("models:default-ref") != fallback:
                raise CorridorFail(f"default-ref mismatch for selector {selector}")
            self.validate()
        # Explicit reference clears default-ref.
        self.run_cli(["config", "set", "models:default-model", "opencode-go/deepseek-v4.1-flash"])
        if self.get_value("models:default-ref") != "":
            raise CorridorFail("default-ref not cleared for explicit default")
        before = sha256_file(os.path.join(self.agent_dir, "models.yaml"))
        cp = self.run_cli(["config", "set", "models:default-model", "bogus"], expect_rc=1)
        if "invalid model reference" not in cp.stderr:
            raise CorridorFail("bogus default error not explanatory: " + cp.stderr)
        after = sha256_file(os.path.join(self.agent_dir, "models.yaml"))
        if before != after:
            raise CorridorFail("models.yaml changed on rejected default")
        # TUI /model picker: switch runtime/model last only, default stays explicit.
        t = Tui(self)
        try:
            t.start()
            t.send_line("/model")
            t.wait_text("model> Select model")
            t.send_text("deepseek-v4-pro")
            t.wait_text("filter: deepseek-v4-pro")
            t.send_key("Tab")
            t.wait_text("→ 1)")
            t.send_key("Enter")
            t.wait_text("model: opencode-go/deepseek-v4-pro")
            if "model:opencode-go/deepseek-v4-pro" not in t.footer():
                raise CorridorFail("TUI footer missing selected Pro model: " + t.footer())
            self.append_artifact("TUI /model selected Pro:\n" + "\n".join(t.capture()))
            t.send_line("/model")
            t.wait_text("model> Select model")
            t.send_text("deepseek-v4.1-flash")
            t.wait_text("filter: deepseek-v4.1-flash")
            t.send_key("Tab")
            t.wait_text("→ 1)")
            t.send_key("Enter")
            t.wait_text("model: opencode-go/deepseek-v4.1-flash")
            if "model:opencode-go/deepseek-v4.1-flash" not in t.footer():
                raise CorridorFail("TUI footer missing restored Flash model: " + t.footer())
            self.append_artifact("TUI /model restored Flash:\n" + "\n".join(t.capture()))
        finally:
            t.cleanup()
        if self.get_value("models:default-model") != "opencode-go/deepseek-v4.1-flash":
            raise CorridorFail("TUI /model changed default-model")
        if self.get_value("models:last-model") != "opencode-go/deepseek-v4.1-flash":
            raise CorridorFail("TUI /model did not restore last-model: " + self.get_value("models:last-model"))
        # TUI config leaf selector path.
        t = Tui(self)
        try:
            t.start()
            t.send_line("/config set models:default-model last")
            t.wait_text("applied: models:default-model=last")
            self.append_artifact("TUI set selector last:\n" + "\n".join(t.capture()))
        finally:
            t.cleanup()
        if self.get_value("models:default-model") != "last":
            raise CorridorFail("TUI config set default-model failed")
        self.run_cli(["config", "set", "models:default-model", "opencode-go/deepseek-v4.1-flash"])
        self.validate()
        self.line("Stage PASS: default/last/auto/default selectors and TUI /model picker")

    def stage_themes(self):
        self.begin("themes")
        t = Tui(self)
        try:
            t.start()
            t.send_line("/config set config:theme light")
            t.wait_text("applied: config:theme=light")
            time.sleep(0.3)
            ansi = "\n".join(t.capture(ansi=True))
            if "\x1b[" not in ansi:
                raise CorridorFail("TUI light theme has no ANSI SGR styling")
            if "48;5;255" not in ansi and "38;5;235" not in ansi:
                raise CorridorFail("TUI light theme SGR codes not applied")
            self.append_artifact("TUI light theme screen:\n" + "\n".join(t.capture()))
            self.append_artifact("TUI light theme ANSI:\n" + ansi)
        finally:
            t.cleanup()
        if self.get_value("config:theme") != "light":
            raise CorridorFail("TUI did not set theme light")
        self.validate()
        self.run_cli(["config", "set", "config:theme", "dark"])
        if self.get_value("config:theme") != "dark":
            raise CorridorFail("CLI did not set theme dark")
        before = sha256_file(os.path.join(self.agent_dir, "config.yaml"))
        cp = self.run_cli(["config", "set", "config:theme", "nope"], expect_rc=1)
        if "unknown theme" not in cp.stderr:
            raise CorridorFail("unknown theme error not explanatory: " + cp.stderr)
        if sha256_file(os.path.join(self.agent_dir, "config.yaml")) != before:
            raise CorridorFail("config.yaml changed on rejected theme")
        self.validate()
        self.line("Stage PASS: light via TUI, dark via CLI, negative rejected")

    def stage_permissions(self):
        self.begin("permissions")
        self.run_cli(["config", "permissions", "reset", "--scope", "project"])
        self.run_cli(["config", "permissions", "read-all", "--scope", "project"])
        perms = self.permissions_json()
        self.line("after CLI read-all: " + json.dumps(perms, ensure_ascii=False))
        if perms.get("workspace") != self.workdir:
            raise CorridorFail(f"permissions workspace {perms.get('workspace')!r} != {self.workdir!r}")
        if perms.get("mode") != "chat":
            raise CorridorFail(f"permission mode {perms.get('mode')!r} != chat")
        expected = {
            ("read", "allow", "**", "project"),
            ("grep", "allow", "**", "project"),
            ("find", "allow", "**", "project"),
            ("ls", "allow", "**", "project"),
        }
        got = {(r.get("tool"), r.get("effect"), r.get("resource"), r.get("scope")) for r in perms.get("rules", [])}
        if got != expected:
            raise CorridorFail(f"after read-all rules mismatch: {got}")
        # TUI adds write/edit for **.
        t = Tui(self)
        try:
            t.start()
            t.send_line("/config permissions allow write '**' --scope project")
            t.wait_text('rule added: [project] allow write "**"')
            t.send_line("/config permissions allow edit '**' --scope project")
            t.wait_text('rule added: [project] allow edit "**"')
            self.append_artifact("TUI permissions:\n" + "\n".join(t.capture(history=True)))
        finally:
            t.cleanup()
        perms = self.permissions_json()
        self.line("final permissions: " + json.dumps(perms, ensure_ascii=False))
        expected |= {
            ("write", "allow", "**", "project"),
            ("edit", "allow", "**", "project"),
        }
        got = {(r.get("tool"), r.get("effect"), r.get("resource"), r.get("scope")) for r in perms.get("rules", [])}
        if got != expected:
            raise CorridorFail(f"final rules mismatch: {got}")
        # Session-scope rule must not persist.
        pfile = os.path.join(self.agent_dir, "permissions.yaml")
        before = sha256_file(pfile) if os.path.exists(pfile) else ""
        self.run_cli(["config", "permissions", "allow", "read", "*", "--scope", "session"])
        after = sha256_file(pfile) if os.path.exists(pfile) else ""
        if before != after:
            raise CorridorFail("session permission was persisted to permissions.yaml")
        self.validate()
        self.line("Stage PASS: 6 project rules on **; session negative not persisted")

    def stage_energy(self):
        self.begin("energy")
        # Initial show (power-duration, no energy-j yet).
        self.run_cli(["config", "models", "energy", "backpc-q4/qwen4-35b-a3b"])
        # 1) backpc via CLI, 4096 x 3 (old validated parameters).
        self.run_cli([
            "config", "models", "calibrate", "backpc-q4/qwen4-35b-a3b",
            "--benchmark", "needle", "--context-tokens", "4096", "--runs", "3",
            "--power-watts", "220", "--energy-price-kwh", "10", "--currency", "RUB",
        ], timeout=300)
        # 2) bigpc via TUI, 1024 x 1.
        t = Tui(self)
        try:
            t.start()
            t.send_line("/config models calibrate bigpc-q4/qwen4-35b-a3b --power-watts 350 --energy-price-kwh 10 --currency RUB --runs 1 --context-tokens 1024")
            t.wait_text("calibrated: bigpc-q4/qwen4-35b-a3b", 180)
            t.wait_text("energy-j-per-token:", 10)
            self.append_artifact("TUI bigpc calibration:\n" + "\n".join(t.capture(history=True)))
            t.send_line("/config models energy show bigpc-q4/qwen4-35b-a3b")
            t.wait_text("method: j-per-token", 10)
            self.append_artifact("TUI bigpc energy show:\n" + "\n".join(t.capture()))
        finally:
            t.cleanup()
        # 3) barepc via CLI, 2048 x 1.
        self.run_cli([
            "config", "models", "calibrate", "barepc-q4/qwen4-35b-a3b",
            "--benchmark", "needle", "--context-tokens", "2048", "--runs", "1",
            "--power-watts", "220", "--energy-price-kwh", "10", "--currency", "RUB",
        ], timeout=300)
        # 4) midipc via CLI, 2048 x 1.
        self.run_cli([
            "config", "models", "calibrate", "midipc-q4/qwen4-35b-a3b",
            "--benchmark", "needle", "--context-tokens", "2048", "--runs", "1",
            "--power-watts", "220", "--energy-price-kwh", "10", "--currency", "RUB",
        ], timeout=300)
        models = self.models_json()
        byref = {m["ref"]: m for m in models}
        for ref in (
            "backpc-q4/qwen4-35b-a3b",
            "bigpc-q4/qwen4-35b-a3b",
            "barepc-q4/qwen4-35b-a3b",
            "midipc-q4/qwen4-35b-a3b",
        ):
            m = byref[ref]
            if float(m.get("energy-j-per-token", 0)) <= 0:
                raise CorridorFail(f"{ref} energy-j-per-token not calibrated: {m}")
            self.line(f"{ref} energy-j-per-token={m.get('energy-j-per-token')}")
        self.run_cli(["config", "models", "energy", "backpc-q4/qwen4-35b-a3b", "--json"])
        self.validate()
        self.line("Stage PASS: 4 local models calibrated (1 TUI + 3 CLI)")

    def stage_live_smoke(self):
        self.begin("live-smoke")
        results = []
        def smoke(ref, cloud=False, allow_402=False):
            args = ["run", "--no-session", "--no-tools", "--max-steps", "1", "--model", ref]
            if cloud:
                args += ["--thinking", "off", "--max-tokens", "128"]
            else:
                args += ["--max-tokens", "1024"]
            args += ["Reply with OK."]
            cp = self.run_cli(args, expect_rc=None, timeout=180)
            out = cp.stdout + cp.stderr
            if cp.returncode == 0 and "OK" in cp.stdout:
                results.append((ref, "OK"))
                return
            if allow_402 and "402" in out and "Insufficient Balance" in out:
                self.observations.append(f"{ref}: HTTP 402 Insufficient Balance (external account balance; config/auth/endpoint valid)")
                results.append((ref, "OBSERVED HTTP 402 Insufficient Balance"))
                return
            raise CorridorFail(f"live smoke failed for {ref}: rc={cp.returncode}\n{out}")
        # End with opencode-go Flash so last-model is restored to the final default model.
        smoke("deepseek/deepseek-flash", cloud=True, allow_402=True)
        for ref in (
            "backpc-q4/qwen4-35b-a3b",
            "bigpc-q4/qwen4-35b-a3b",
            "barepc-q4/qwen4-35b-a3b",
            "midipc-q4/qwen4-35b-a3b",
        ):
            smoke(ref)
        smoke("opencode-go/deepseek-v4-pro", cloud=True)
        smoke("opencode-go/deepseek-v4.1-flash", cloud=True)
        for ref, status in results:
            self.line(f"live smoke {ref}: {status}")
        if self.get_value("models:last-model") != "opencode-go/deepseek-v4.1-flash":
            raise CorridorFail("last-model not restored to Flash after live smoke: " + self.get_value("models:last-model"))
        if self.get_value("models:default-model") != "opencode-go/deepseek-v4.1-flash":
            raise CorridorFail("default-model changed by live smoke")
        self.validate()
        self.line("Stage PASS: live smoke 7 models (2 cloud + 4 local OK; DeepSeek direct observed 402 if reported)")

    def stage_final(self):
        self.begin("final-acceptance")
        self.run_cli(["config", "validate"])
        self.run_cli(["config", "show"])
        self.run_cli(["config", "config", "redaction", "status"])
        self.run_cli(["config", "config", "redaction", "preview", "mail alice@example.com path /home/alice/project"])
        models = self.models_json()
        self.line("models: " + json.dumps([m["ref"] for m in models], ensure_ascii=False))
        if len(models) != 7:
            raise CorridorFail(f"final models count {len(models)} != 7")
        providers = sorted({m["provider"] for m in models})
        self.line("providers: " + ", ".join(providers))
        if len(providers) != 6:
            raise CorridorFail(f"final providers count {len(providers)} != 6: {providers}")
        perms = self.permissions_json()
        if len(perms.get("rules", [])) != 6:
            raise CorridorFail(f"final permissions count {len(perms.get('rules', []))} != 6")
        if perms.get("workspace") != self.workdir:
            raise CorridorFail("final workspace mismatch")
        self.run_cli(["config", "auth", "status", "--provider", "opencode-go"])
        self.run_cli(["config", "auth", "status", "--provider", "deepseek"])
        self.run_cli(["config", "auth", "status", "--provider", "bigpc-q4"])
        self.run_cli(["config", "auth", "check", "--json"])
        self.run_cli(["config", "trust", "status", "--json"])
        # File permissions.
        def mode(path):
            return stat.S_IMODE(os.stat(path).st_mode)
        checks = {
            self.agent_dir: 0o700,
            os.path.join(self.agent_dir, "auth.yaml"): 0o600,
            os.path.join(self.agent_dir, "permissions.yaml"): 0o600,
            os.path.join(self.agent_dir, "config.yaml"): 0o640,
            os.path.join(self.agent_dir, "models.yaml"): 0o640,
        }
        for path, want in checks.items():
            got = mode(path)
            self.line(f"mode {oct(got)} {path} (want {oct(want)})")
            if got != want:
                raise CorridorFail(f"mode {path} = {oct(got)}, want {oct(want)}")
        # Safe auth metadata (no values).
        auth_path = os.path.join(self.agent_dir, "auth.yaml")
        entries = parse_auth_yaml(auth_path)
        safe_auth = {
            p: {"type": e.get("type", ""), "has_key": bool(e.get("key", ""))}
            for p, e in sorted(entries.items())
        }
        self.line("auth providers (metadata only): " + json.dumps(safe_auth, ensure_ascii=False))
        if sorted(entries) != ["deepseek", "opencode-go"]:
            raise CorridorFail(f"auth providers unexpected: {sorted(entries)}")
        # Copy final config files (no secrets) to artifact dir.
        final_dir = os.path.join(self.out, "final")
        os.makedirs(final_dir, exist_ok=True)
        for name in ("config.yaml", "models.yaml", "permissions.yaml", "trust.yaml", "keybindings.yaml"):
            src = os.path.join(self.agent_dir, name)
            if os.path.exists(src):
                shutil.copy2(src, os.path.join(final_dir, name))
        # Secret-leak scan over artifact files and agent files (except auth.yaml).
        leaks = []
        for root, dirs, files in os.walk(self.out):
            for name in files:
                p = os.path.join(root, name)
                data = open(p, "rb").read()
                for s in self.secrets:
                    if s and s.encode() in data:
                        leaks.append(p)
        for root, dirs, files in os.walk(self.agent_dir):
            for name in files:
                p = os.path.join(root, name)
                if os.path.abspath(p) == os.path.abspath(auth_path):
                    continue
                try:
                    data = open(p, "rb").read()
                except OSError:
                    continue
                for s in self.secrets:
                    if s and s.encode() in data:
                        leaks.append(p)
        self.line("secret_leaks: " + json.dumps(sorted(set(leaks)), ensure_ascii=False))
        if leaks:
            raise CorridorFail(f"secret leak into: {sorted(set(leaks))}")
        # Local live-smoke calls via agent (calibration already exercised each local endpoint).
        # TUI final state check.
        t = Tui(self)
        try:
            t.start()
            t.send_line("/config get config:theme")
            t.wait_text("config:theme=dark")
            t.send_line("/config models list")
            t.wait_text("opencode-go/deepseek-v4.1-flash")
            t.wait_text("midipc-q4/qwen4-35b-a3b")
            self.append_artifact("TUI final screen:\n" + "\n".join(t.capture()))
            self.append_artifact("TUI final footer: " + t.footer())
        finally:
            t.cleanup()
        self.line("Stage PASS: 7 models / 6 providers, 6 permission rules, auth/secret/permission checks, TUI final")

    def run(self):
        os.makedirs(self.out, exist_ok=True)
        entries = self.load_auth_source()
        self.begin("preconditions")
        self.line(f"bin: {self.bin}")
        cp = self.run_cli(["--version"])
        self.line(f"agent_dir: {self.agent_dir}")
        self.line(f"workdir: {self.workdir}")
        self.line(f"auth_source: {self.auth_source or '(none)'}")
        self.check_clean_start()
        self.tui_help_stage()
        self.stage_cloud_models(entries)
        self.stage_local_models()
        self.stage_selectors()
        self.stage_themes()
        self.stage_permissions()
        self.stage_energy()
        self.stage_live_smoke()
        self.stage_final()
        self.begin("result")
        self.line(f"CORRIDOR: PASS ({time.monotonic() - self.started:.1f}s)")
        if self.observations:
            for obs in self.observations:
                self.line(f"observation: {obs}")
        self.line(f"artifacts: {self.out}")
        print("corridor-test: PASS")
        for obs in self.observations:
            print("observation:", obs)
        print("artifacts:", self.out)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", default=os.path.join(ROOT, "bin", "we"))
    ap.add_argument("--agent-dir", default=os.path.expanduser("~/.we"))
    ap.add_argument("--home", default=os.environ.get("HOME", "/home/user"))
    ap.add_argument("--workdir", default=ROOT)
    ap.add_argument("--out", default="")
    ap.add_argument("--auth-source", default="")
    args = ap.parse_args()
    if not args.out:
        args.out = os.path.join(
            ROOT, "build", "corridor", time.strftime("%Y%m%d-%H%M%S") + "-auto"
        )
    c = Corridor(args)
    try:
        c.run()
        return 0
    except CorridorFail as e:
        if c.stage_path:
            c.line("CORRIDOR: FAIL")
            c.line(str(e))
        print(f"corridor-test: FAIL: {e}", file=sys.stderr)
        return 1
    except Exception as e:
        if c.stage_path:
            c.line("CORRIDOR: ERROR")
            c.line(repr(e))
        print(f"corridor-test: ERROR: {e!r}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
