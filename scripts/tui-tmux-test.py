#!/usr/bin/env python3
"""Automated TUI checks for we in isolated tmux (80x24) with optional pi parity.

Checks registry: doc/ai/qa/TUI-CHECKS.tsv.
Usage:
  scripts/tui-tmux-test.py [--bin bin/we] [--out build/tui-tmux] [--compare-pi|--no-compare-pi]
"""
import argparse
import base64
import json
import http.server
import os
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
import threading
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REGISTRY = os.path.join(ROOT, "doc", "ai", "qa", "TUI-CHECKS.tsv")
ANSI_RE = re.compile(r"\x1b\[[0-9;?]*[A-Za-z]")


# UI_PROBE_LUA is the Lua extension fixture of UI-080: the command renders
# notify/status/widgets/header/footer, the tool opens a blocking select dialog.
UI_PROBE_LUA = """-- we Lua extension fixture (UI-080/UI-081): extension UI host probe.
local hits = 0
registerShortcut("Control+Q", {description="shortcut probe", handler=function(args)
  if we.ui.getEditorText() == "" then
    local id = assert(we.exec.start("cat", {}, {stdin="run the probe tool"}))
    assert(we.task.deliver(id, "insert"))
    return
  end
  assert(we.ui.getEditorText() == "run the probe tool")
  assert(not pcall(we.session.submitText, "ungranted"))
  we.ui.insertEditorText("!")
  hits = hits + 1
  we.ui.setWidget("above", "shortcut " .. args.key .. " hit " .. hits)
end})
function register()
  return {
    tools = {
      {
        name = "uiprobe_ask",
        description = "Open a select dialog from a Lua extension",
        schema = {type = "object", properties = {}},
      },
    },
    commands = {
      {
        name = "uiprobe",
        description = "extension UI probe (notify/status/widgets)",
      },
      {
        name = "uiprobe-idle",
        description = "update a widget after the command returns",
      },
      {
        name = "uiprobe-overlay",
        description = "show an extension overlay",
      },
      {
        name = "uiprobe-overlay-off",
        description = "remove the extension overlay",
      },
    },
    hooks = {},
  }
end

function invoke(name, args)
  if name == "command:uiprobe" then
    we.ui.notify("probe: notify line")
    we.ui.setStatus("probe-status")
    we.ui.setWidget("above", "probe widget above")
    we.ui.setWidget("below", "probe widget below")
    we.ui.setFooter("probe footer")
    return "probe: command done"
  end
  if name == "command:uiprobe-idle" then
    local id, err = we.session.timer.after(500, function()
      we.ui.setWidget("above", "idle widget ready")
      local clear, failure = we.session.timer.after(1200, function()
        we.ui.clearWidget("above")
      end)
      if not clear then we.ui.setWidget("below", failure.code) end
    end)
    return id and "idle timer armed" or err.code
  end
  if name == "command:uiprobe-overlay" then
    we.ui.custom({id = "probe", anchor = "center", width = 40, height = 3, text = "probe overlay line"})
    return "probe: overlay set"
  end
  if name == "command:uiprobe-overlay-off" then
    we.ui.removeCustom("probe")
    return "probe: overlay removed"
  end
  if name == "uiprobe_ask" then
    local ok, res = pcall(function()
      return we.ui.select("probe dialog title", {"alpha", "beta"})
    end)
    if ok then
      return "probe: selected " .. tostring(res)
    end
    return "probe: select failed: " .. tostring(res)
  end
  return {tool = name}
end

registerMessageRenderer("assistant_markdown", {handler=function(args)
  return "**Rendered** " .. args.input.text
end})
local presentations = 0
function event(name, payload)
  if name == "response_presented" and payload.text == "FINAL-AFTER-DIALOG"
      and payload.display_text == "**Rendered** FINAL-AFTER-DIALOG" then
    presentations = presentations + 1
    we.ui.setWidget("above", "presented " .. presentations)
  end
end
function shutdown() end
"""



def strip_ansi(s):
    return ANSI_RE.sub("", s)


def visible_len(s):
    return len(strip_ansi(s))


class CheckFail(Exception):
    pass


class Tmux:
    def __init__(self, width=80, height=24, extended=True):
        self.tmp = tempfile.mkdtemp(prefix="we-tui-tmux-")
        self.sock = os.path.join(self.tmp, "sock")
        self.conf = os.path.join(self.tmp, "tmux.conf")
        lines = [
            "set -g status off",
            'set -g default-terminal "xterm-256color"',
            "set -g escape-time 0",
            "set -g history-limit 2000",
        ]
        if extended:
            lines += ["set -g extended-keys on", "set -g extended-keys-format csi-u"]
        with open(self.conf, "w") as f:
            f.write("\n".join(lines) + "\n")
        self.env = os.environ.copy()
        self.env["TMUX_TMPDIR"] = self.tmp
        self.env["TERM"] = "xterm-256color"
        # Keep the TUI sessions hermetic: no zero-config local LLM fallback.
        self.env["WE_LOCAL_LLM"] = "off"
        self.width = width
        self.height = height

    def cmd(self, *args, timeout=10):
        return subprocess.run(
            ["tmux", "-S", self.sock, "-f", self.conf, *args],
            capture_output=True, text=True, env=self.env, timeout=timeout,
        )

    def new_session(self, name, command, cwd, width=80, height=24):
        if self.has_session(name):
            self.kill_session(name)
        r = self.cmd("new-session", "-d", "-s", name, "-x", str(width), "-y", str(height), "-c", cwd, command)
        if r.returncode != 0:
            raise CheckFail("tmux new-session failed: " + r.stderr.strip())

    def has_session(self, name):
        return self.cmd("has-session", "-t", name).returncode == 0

    def kill_session(self, name):
        self.cmd("kill-session", "-t", name)

    def kill_server(self):
        self.cmd("kill-server")
        shutil.rmtree(self.tmp, ignore_errors=True)

    def send(self, name, text=None, key=None):
        args = ["send-keys", "-t", name]
        if text is not None:
            args += ["-l", text]
        if key is not None:
            args += [key]
        r = self.cmd(*args)
        if r.returncode != 0:
            raise CheckFail("tmux send-keys failed: " + r.stderr.strip())

    def send_key(self, name, key, literal=None):
        if literal is not None:
            self.send(name, text=literal)
        if key is not None:
            self.send(name, key=key)

    def capture(self, name, ansi=False):
        args = ["capture-pane", "-p", "-t", name]
        if ansi:
            args.insert(2, "-e")
        out = self.cmd(*args).stdout
        lines = out.splitlines()
        return lines

    def capture_scrollback(self, name, start=300):
        out = self.cmd("capture-pane", "-p", "-S", f"-{start}", "-t", name).stdout
        return out.splitlines()

    def cursor(self, name):
        out = self.cmd("display-message", "-p", "-t", name, "#{cursor_x} #{cursor_y}").stdout.strip()
        parts = out.split()
        if len(parts) != 2:
            raise CheckFail("cannot read cursor: " + out)
        return int(parts[0]), int(parts[1])

    def size(self, name):
        out = self.cmd("display-message", "-p", "-t", name, "#{pane_width} #{pane_height}").stdout.strip()
        w, h = out.split()
        return int(w), int(h)

    def resize(self, name, width, height):
        r = self.cmd("resize-window", "-t", name, "-x", str(width), "-y", str(height))
        if r.returncode != 0:
            raise CheckFail("resize failed: " + r.stderr.strip())

    def wait_until(self, name, predicate, timeout=6.0, desc="condition"):
        deadline = time.monotonic() + timeout
        last = None
        while time.monotonic() < deadline:
            try:
                lines = self.capture(name)
                if predicate(lines):
                    return lines
            except CheckFail:
                pass
            time.sleep(0.05)
        raise CheckFail(f"timeout waiting for {desc}; last screen:\n" + "\n".join(self.capture(name)))

    def wait_text(self, name, needle, timeout=6.0):
        def has(lines):
            return needle in "\n".join(lines)
        self.wait_until(name, has, timeout, f"text {needle!r}")

    def wait_gone(self, name, needle, timeout=6.0):
        def gone(lines):
            return needle not in "\n".join(lines)
        self.wait_until(name, gone, timeout, f"text {needle!r} to disappear")


def rule_rows(lines, width):
    """Return rows of full-width rules, plain or labeled (editor/prompt panel)."""
    rows = []
    for i, l in enumerate(lines):
        if is_rule_line(strip_ansi(l), width):
            rows.append(i)
    return rows


FG_SGR_RE = re.compile(r"(?:38;5;\d+|38;2;\d+;\d+;\d+|3[0-7]|9[0-7])")


def rule_fg_codes(line):
    """Return foreground SGR codes found on a rendered rule line."""
    return set(FG_SGR_RE.findall(line))


def is_rule_line(line, width):
    """Return True for a full-width rule, plain or labeled.

    Labeled rules: the prompt panel title `─ prompt ─…` and the expand/hide
    toggle rules carrying the Alt+Down hotkey hint (REQ-TUI-035/042).
    """
    if visible_len(line) != width:
        return False
    if line == "─" * width:
        return True
    for label in ("prompt", "expand", "hide", "expand Alt+Down", "hide Alt+Down"):
        prefix = f"─ {label} "
        if line.startswith(prefix) and set(line[len(prefix):]) <= {"─"}:
            return True
    return False


def subagent_rule_rows(lines, width):
    """Return rows of full-width rules including labeled prompt panel rules."""
    return rule_rows(lines, width)


def dock_separator_row(lines, width):
    """Return the row of the bottom-docked subagent separator rule, or -1.

    A subagent observation tab separates the subagent transcript from the
    bottom-docked block (tab bar + observation footer) with a full-width rule
    placed directly above the tab bar (REQ-TUI-034). The lower rule carries an
    `expand` or `hide` label toggling the task prompt panel (REQ-TUI-035).
    The main tab has no such rule: the tab bar is docked at the same row
    there, but the line above it is the editor rule / transcript.
    """
    plain = [strip_ansi(l) for l in lines]
    for i, l in enumerate(plain):
        if not is_rule_line(l, width):
            continue
        if i + 1 < len(plain) and plain[i + 1].lstrip().startswith("1 main |"):
            return i
    return -1


def subagent_tab_row(lines):
    """Return the row of the subagent tab bar (``1 main | ...``), or -1."""
    for i, l in enumerate(lines):
        if strip_ansi(l).lstrip().startswith("1 main |"):
            return i
    return -1


def editor_rules_only(lines, width):
    """Return True when the screen shows only the two editor rules.

    Main mode without subagents: the editor is bracketed by the top and the
    bottom rule and there is no bottom-docked subagent separator (REQ-TUI-034).
    """
    rules = rule_rows(lines, width)
    return len(rules) == 2 and rules[1] == rules[0] + 2 and dock_separator_row(lines, width) == -1


def check(cond, msg):
    if not cond:
        raise CheckFail(msg)


def run_checks(tmux, bin_path, out_dir, pi_path):
    results = []

    def record(cid, fn):
        try:
            detail = fn()
            results.append({"id": cid, "status": "PASS", "detail": detail or ""})
            print(f"tui-tmux-check: PASS {cid} {detail or ''}")
        except CheckFail as e:
            results.append({"id": cid, "status": "FAIL", "detail": str(e)})
            print(f"tui-tmux-check: FAIL {cid}: {e}")
        except Exception as e:  # harness bug should be visible as FAIL
            results.append({"id": cid, "status": "FAIL", "detail": "harness error: " + repr(e)})
            print(f"tui-tmux-check: FAIL {cid}: harness error: {e!r}")

    work = tempfile.mkdtemp(prefix="we-tui-work-")
    home = os.path.join(work, "home")
    agent = os.path.join(work, "agent")
    ws = os.path.join(work, "ws")
    os.makedirs(home)
    os.makedirs(agent)
    # Preconfigure a keyless local provider so existing UI checks start without
    # the zero-config setup wizard; dedicated UI checks cover the wizard.
    with open(os.path.join(agent, "models.yaml"), "w") as f:
        f.write("default-model: local/m\nproviders:\n  local:\n    api: ollama\n    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n")
    os.makedirs(os.path.join(ws, "subdir"))
    # Short home-relative workspace ("~/w") for footer checks that assert
    # fit-or-drop fields (cost, redaction indicator) at 80 columns.
    short_ws = os.path.join(home, "w")
    os.makedirs(short_ws, exist_ok=True)
    with open(os.path.join(ws, "alpha.txt"), "w") as f:
        f.write("alpha\n")
    with open(os.path.join(ws, "beta.md"), "w") as f:
        f.write("beta\n")
    with open(os.path.join(ws, "subdir", "file.txt"), "w") as f:
        f.write("nested\n")
    shared_artifacts = os.path.join(out_dir, "artifacts")
    os.makedirs(shared_artifacts, exist_ok=True)

    def save_artifact(cid, tmux_name):
        plain = tmux.capture(tmux_name)
        ansi = tmux.capture(tmux_name, ansi=True)
        with open(os.path.join(out_dir, f"{cid}.txt"), "w") as f:
            f.write("\n".join(plain) + "\n")
        with open(os.path.join(out_dir, f"{cid}.ansi"), "w") as f:
            f.write("\n".join(ansi) + "\n")

    def start_we():
        if tmux.has_session("we"):
            tmux.kill_session("we")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session("we", cmd, ws, 80, 24)
        tmux.wait_text("we", "sess:", 8)
        tmux.wait_text("we", "sess:", 8)
        tmux.wait_until("we", lambda lines: tmux.size("we") == (80, 24), 3, "80x24 size")

    def clear_editor(name="we"):
        if name == "we":
            # Clear input line-by-line without simulating Escape (mapped to
            # doubleEscapeAction). Completion menus are closed by submit/Tab.
            for _ in range(4):
                tmux.send("we", key="C-u")
                tmux.send("we", key="C-k")
                tmux.send("we", key="BSpace")
            time.sleep(0.03)
        else:
            # pi clears the multiline editor on C-c (first press, no exit).
            tmux.send(name, key="C-c")
            time.sleep(0.05)

    estimated_context = re.compile(r"~(?!0\.0%)\d+\.\d%/128K")

    def initial(name="we"):
        lines = tmux.capture(name)
        check(len(lines) == 24, f"expected 24 rows, got {len(lines)}")
        rules = rule_rows(lines, 80)
        check(len(rules) == 2, f"expected 2 rules of width 80, got rows {rules}")
        check(rules == [19, 21], f"rules at rows {rules}, want [19, 21]")
        check(lines[22].startswith(ws + " "), f"footer line 1 path = {lines[22]!r}")
        check(estimated_context.search(lines[22]) and "dir:" not in lines[22] and "model:" not in lines[22] and "ctx:" not in lines[22], f"footer line 1 not compact: {lines[22]!r}")
        check("sess:" in lines[23] and "cost:" not in lines[23] and "mode:" not in lines[23], f"footer = {lines[22]!r} / {lines[23]!r}")
        return lines

    # UI-001 startup layout
    def ui001():
        start_we()
        lines = initial()
        text = "\n".join(lines)
        check("We Extend the commons" in text, "welcome banner motto missing")
        check(any("██╗" in l for l in lines[:8]), "welcome ASCII banner missing")
        verline = next((l.strip() for l in lines[:14] if re.match(r"^v[0-9]+\.[0-9]+\.[0-9]+\+[0-9a-f]{7,}$", l.strip())), "")
        check(verline != "", "version line missing")
        check("Type /help" in text, "startup help text missing")
        cur = tmux.cursor("we")
        check(cur == (0, 20), f"startup cursor {cur}, want (0, 20) on editor row")
        check(not any(("┃" in l or "│" in l) for l in lines), "scrollbar should be hidden when content fits")
        save_artifact("UI-001", "we")
        return "80x24 rules 20/22, banner/version/help, cursor editor row"

    # UI-002 /help wrap and footer integrity
    def ui002():
        start_we()
        tmux.send("we", text="/help")
        tmux.send("we", key="Enter")
        tmux.wait_text("we", "Editor keys:")
        lines = tmux.capture("we")
        text = "\n".join(lines)
        for token in ["/model", "/thinking", "/scoped-models", "/config", "/preview-request", "/web", "/new", "/compact", "/tree", "/reload", "/help", "/search"]:
            check(token in text, f"help token split or missing: {token}\n{text}")
        for old in ("/perm", "/hotkeys", "/full-access"):
            # /permissions is a live command now; only the exact removed token matters.
            listed = any(tok == old for tok in text.replace("(", " ").replace(")", " ").replace(",", " ").split())
            check(not listed, f"removed command still listed in /help: {old}")
        for i, l in enumerate(lines):
            check(visible_len(l) <= 80, f"line {i+1} wider than 80: {l!r}")
        foot = lines[-2:]
        check(foot[0].startswith(ws + " ") and estimated_context.search(foot[0]) and "dir:" not in foot[0], f"footer line 1 split/bad: {foot[0]!r}")
        check(foot[1].startswith("sess:") and "cost:" not in foot[1], f"footer line 2 split/bad: {foot[1]!r}")
        check(not any(l.startswith(":chat") or l.strip() == "gs" for l in lines), "footer/help broke mid-token")
        check(any(("┃" in l or "│" in l) for l in lines[:19]), "scrollbar missing for overflowing /help transcript")
        save_artifact("UI-002", "we")
        return "words/fields intact, scrollbar visible"

    # UI-003 editor cursor, multiline, soft-wrap
    def ui003():
        start_we()
        tmux.send("we", text="abc")
        tmux.wait_until("we", lambda l: tmux.cursor("we") == (3, 20), 2, "cursor after abc")
        tmux.send("we", key="Left")
        tmux.wait_until("we", lambda l: tmux.cursor("we") == (2, 20), 2, "cursor after Left")
        clear_editor()
        tmux.send("we", text="hello")
        tmux.send("we", key="C-j")
        tmux.send("we", text="world")
        lines = tmux.wait_until("we", lambda ls: any("world" in x for x in ls), 2, "multiline world")
        r1 = next(i for i, l in enumerate(lines) if "hello" in l)
        r2 = next(i for i, l in enumerate(lines) if "world" in l)
        check(r2 == r1 + 1, f"multiline rows r1={r1} r2={r2}")
        check(tmux.cursor("we") == (5, r2), f"multiline cursor {tmux.cursor('we')}, want (5,{r2})")
        clear_editor()
        long = "x" * 100
        tmux.send("we", text=long)
        lines = tmux.wait_until("we", lambda ls: sum(l.count("x") for l in ls) >= 100, 2, "long input")
        xrows = [i for i, l in enumerate(lines) if l.strip() and set(l.strip()) == {"x"}]
        check(len(xrows) == 2, f"expected 2 visual rows for 100 chars, got {xrows}")
        check(lines[xrows[0]].rstrip().count("x") == 79, f"first row x count = {lines[xrows[0]].rstrip().count('x')}")
        check(lines[xrows[1]].rstrip().count("x") == 21, f"second row x count = {lines[xrows[1]].rstrip().count('x')}")
        check(tmux.cursor("we") == (21, xrows[1]), f"soft-wrap cursor {tmux.cursor('we')}, want (21,{xrows[1]})")
        save_artifact("UI-003", "we")
        return "multiline and 100-char soft-wrap cursor exact"

    # UI-110: click a soft-wrapped prompt, including a different row after resize.
    def ui110():
        start_we()
        tmux.send("we", text="x" * 100)
        tmux.wait_until("we", lambda ls: ls[19:21] == ["x" * 79, "x" * 21], 2, "wrapped prompt")
        tmux.send("we", text="\x1b[<0;3;21M\x1b[<0;3;21mZ")
        tmux.wait_until("we", lambda ls: ls[19:21] == ["x" * 79, "xxZ" + "x" * 19]
                        and tmux.cursor("we") == (3, 20), 1, "insertion after the 81st x")
        save_artifact("UI-110", "we")
        tmux.resize("we", 60, 24)
        # The compact footer frees one more row above it.
        tail = "x" * 22 + "Z" + "x" * 19
        tmux.wait_until("we", lambda ls: ls[20:22] == ["x" * 59, tail]
                        and tmux.cursor("we") == (23, 21), 2, "reflow after resize")
        tmux.send("we", text="\x1b[<0;3;21M\x1b[<0;3;21mY")
        tmux.wait_until("we", lambda ls: ls[20:22] == ["xxY" + "x" * 56, "x" + tail]
                        and tmux.cursor("we") == (3, 20), 1, "click on the other visual row")
        save_artifact("UI-110-resize", "we")
        return "wrapped editor accepts clicks and typing before and after resize"

    record("UI-110", ui110)

    # UI-111: @ path directory completion matches /cd despite sibling/nested matches.
    def ui111():
        tree = os.path.join(ws, "cdparity")
        shutil.rmtree(tree, ignore_errors=True)
        for rel in ("tree/unit/adr", "tree/unit/audit", "tree/unit/debt", "tree/unit/quality"):
            os.makedirs(os.path.join(tree, rel))
        for rel in ("tree/unit/DOC-IDS.tsv", "tree/unit/AGENT-REVIEW.md",
                    "tree/unit/quality/AUDIT-WAIVERS.txt", "tree/unit/quality/DECISIONS.md"):
            with open(os.path.join(tree, rel), "w") as f:
                f.write("x\n")
        try:
            start_we()
            tmux.send("we", text="@cdparity/tree/unit/aud")
            tmux.wait_until("we", lambda ls: any("@audit/" in l for l in ls) and any("(1/" in l for l in ls),
                            2, "@cdparity/tree/unit/aud menu")
            tmux.send("we", key="Tab")
            lines = tmux.wait_until("we", lambda ls: any(l.strip() == "@cdparity/tree/unit/audit/" for l in ls),
                                    2, "@ directory Tab despite nested AUDIT-WAIVERS")
            check(all(visible_len(l) <= 80 for l in lines), "UI-111 row wider than 80")
            clear_editor()
            tmux.send("we", text="@cdparity/tree/unit/d")
            tmux.wait_until("we", lambda ls: any("@debt/" in l for l in ls), 2, "@cdparity/tree/unit/d menu")
            tmux.send("we", key="Tab")
            lines = tmux.wait_until("we", lambda ls: any(l.strip() == "@cdparity/tree/unit/debt/" for l in ls),
                                    2, "@ directory Tab despite sibling DOC-IDS.tsv")
            check(all(visible_len(l) <= 80 for l in lines), "UI-111 row wider than 80")
            save_artifact("UI-111", "we")
            clear_editor()
            tmux.send("we", text="@cdparity/tree/unit/a")
            tmux.wait_until("we", lambda ls: any("@adr/" in l for l in ls) and any("@audit/" in l for l in ls),
                            2, "@cdparity/tree/unit/a menu")
            tmux.send("we", key="Tab")
            lines = tmux.wait_until("we", lambda ls: ls[20].strip() == "@cdparity/tree/unit/a",
                                    2, "ambiguous @ directory stays at common prefix")
            check(all(visible_len(l) <= 80 for l in lines), "UI-111 row wider than 80")
            return "@path completes direct directories like /cd; sibling/nested matches do not block; ambiguity stays at common prefix"
        finally:
            shutil.rmtree(tree, ignore_errors=True)

    record("UI-111", ui111)

    # UI-112: @ completion through a symlinked ~/ directory completes like /cd.
    def ui112():
        real = os.path.join(home, "tilde-real")
        os.makedirs(os.path.join(real, "work", "linux"), exist_ok=True)
        os.makedirs(os.path.join(real, "work", "nested"), exist_ok=True)
        for rel in ("work/linux/README.md", "work/license.txt", "work/nested/light.txt"):
            with open(os.path.join(real, rel), "w") as f:
                f.write("x\n")
        link = os.path.join(home, "tilde-work")
        shutil.rmtree(link, ignore_errors=True)
        if os.path.islink(link) or os.path.exists(link):
            os.unlink(link)
        try:
            os.symlink(os.path.join(real, "work"), link)
        except (OSError, NotImplementedError):
            return "SKIP (symlinks unsupported)"
        try:
            start_we()
            tmux.send("we", text="@~/tilde-work/li")
            tmux.wait_until("we", lambda ls: any("@linux/" in l for l in ls),
                            2, "@~/tilde-work/li menu")
            tmux.send("we", key="Tab")
            lines = tmux.wait_until("we", lambda ls: any(l.strip() == "@~/tilde-work/linux/" for l in ls),
                                    2, "@ ~/ symlinked directory Tab")
            check(all(visible_len(l) <= 80 for l in lines), "UI-112 row wider than 80")
            save_artifact("UI-112", "we")
            clear_editor()
            tmux.send("we", text="/cd ~/tilde-work/li")
            tmux.send("we", key="Tab")
            lines = tmux.wait_until("we", lambda ls: any(l.strip() == "/cd ~/tilde-work/linux/" for l in ls),
                                    2, "/cd ~/ symlinked directory Tab")
            check(all(visible_len(l) <= 80 for l in lines), "UI-112 row wider than 80")
            return "~/ path through a symlink completes like /cd and ignores competing license.txt/nested matches"
        finally:
            shutil.rmtree(real, ignore_errors=True)
            if os.path.islink(link):
                os.unlink(link)

    record("UI-112", ui112)

    def check_branch(text, first, second, count):
        def selected(lines, index, label):
            x, y = tmux.cursor("we")
            return (x == len(text) and lines[y].strip() == text.rstrip()
                    and any(f"({index}/{count})" in l for l in lines)
                    and any(l.strip().startswith("→ " + label) for l in lines))

        for key in ("Tab", "Tab", "BTab"):
            tmux.send("we", key=key)
            # A no-op must not pass on the frame preceding the keystroke.
            time.sleep(0.1)
            lines = tmux.capture("we")
            check(selected(lines, 1, first), f"{key} changed ambiguous {text!r}: {lines[10:22]}")
        for key, index, label in (("Down", 2, second), ("Up", 1, first)):
            tmux.send("we", key=key)
            tmux.wait_until("we", lambda ls: selected(ls, index, label), 2, f"{key} selects {label} only")

    def accept_choice(text, label):
        tmux.send("we", key="Tab")
        lines = tmux.wait_until(
            "we", lambda ls: any(l.strip() == text for l in ls)
            and any(l.strip().startswith("→ " + label) for l in ls)
            and any("(1/1)" in l for l in ls), 2, f"Tab accepts {text}",
        )
        row = next(i for i, l in enumerate(lines) if l.strip() == text)
        check(tmux.cursor("we") == (len(text), row), f"wrong cursor after accepting {text}")

    # UI-004 slash autocomplete
    def ui004():
        start_we()
        tmux.send("we", text="/th")
        lines = tmux.wait_until(
            "we",
            lambda ls: any("thinking" in l for l in ls) and any("(1/1)" in l for l in ls),
            2,
            "/th suggestion",
        )
        check(any(l.strip().startswith("→ thinking") for l in lines), f"selected suggestion not thinking: {lines[15:22]}")
        tmux.send("we", key="Tab")
        lines = tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/thinking" for l in ls)
            and tmux.cursor("we")[0] == len("/thinking")
            and any("(1/" in l for l in ls),
            2,
            "Tab accepts /thinking without space",
        )
        erow = next(i for i, l in enumerate(lines) if l.strip() == "/thinking")
        check(tmux.cursor("we") == (len("/thinking"), erow),
              f"accepted command cursor {tmux.cursor('we')}, want ({len('/thinking')},{erow})")
        check(any(l.strip().startswith("→ thinking") for l in lines), "completion menu closed after Tab")
        tmux.send("we", key="Escape")
        lines = tmux.wait_until("we", lambda ls: not any("(1/" in l for l in ls), 2, "Esc dismiss /th menu")
        check(any(l.strip() == "/thinking" for l in lines), "Esc cleared editor instead of dismissing menu")

        clear_editor()
        tmux.send("we", text="/tr")
        lines = tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/tr" for l in ls)
            and any(l.strip().startswith("→ trust") for l in ls)
            and any("tree" in l for l in ls),
            2,
            "/tr suggestions",
        )
        check(any(l.strip().startswith("→ trust") for l in lines), f"/tr initial selection missing: {lines[13:22]}")
        check_branch("/tr", "trust", "tree", 2)
        accept_choice("/trust", "trust")
        clear_editor()
        tmux.send("we", text="/tr")
        tmux.wait_text("we", "(1/2)")
        tmux.send("we", key="Down")
        tmux.wait_text("we", "(2/2)")
        accept_choice("/tree", "tree")
        tmux.send("we", text="h")
        lines = tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/treeh" for l in ls)
            and not any("(1/1)" in l or "(1/2)" in l or "(2/2)" in l for l in ls),
            2,
            "typing resets completion selection",
        )
        check(any(l.strip() == "/treeh" for l in lines), "typing after completion lost the token")

        clear_editor()
        tmux.send("we", text="/he")
        tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/he" for l in ls)
            and any(l.strip().startswith("→ help") for l in ls),
            2,
            "/he suggestion",
        )
        tmux.send("we", key="Enter")
        lines = tmux.wait_until(
            "we",
            lambda ls: any('unknown command "/he"' in l for l in ls),
            2,
            "Enter submits /he without applying completion",
        )
        check(not any("Commands:" in l for l in lines), "Enter applied /help completion to /he")
        clear_editor()
        tmux.send("we", text="/he")
        tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/he" for l in ls)
            and any(l.strip().startswith("→ help") for l in ls),
            2,
            "/he suggestion for explicit selection",
        )
        tmux.send("we", key="Down")
        tmux.send("we", key="Enter")
        tmux.wait_text("we", "Commands:")
        clear_editor()
        tmux.send("we", text="/he")
        tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/he" for l in ls)
            and any(l.strip().startswith("→ help") for l in ls),
            2,
            "/he suggestion for Tab",
        )
        tmux.send("we", key="Tab")
        tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/help" for l in ls),
            2,
            "Tab accepts /help",
        )
        tmux.send("we", key="Enter")
        tmux.wait_text("we", "Commands:")
        clear_editor()
        tmux.send("we", text="/t")
        tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/t" for l in ls)
            and any(l.strip().startswith("→ thinking") for l in ls),
            2,
            "/t suggestions",
        )
        tmux.send("we", key="Escape")
        lines = tmux.wait_until(
            "we",
            lambda ls: not any("(1/" in l for l in ls) and not any("(8/8)" in l for l in ls),
            2,
            "Esc dismiss",
        )
        check(any(l.strip() == "/t" for l in lines), "Esc cleared editor instead of dismissing menu")
        check(all(visible_len(l) <= 80 for l in tmux.capture("we")), "UI-004 row wider than 80")
        save_artifact("UI-004", "we")
        return "Tab common prefix or explicit choice, no cycling, typing reset, Esc dismiss, Enter submits actual input unless a suggestion was explicitly selected"

    # UI-005 @ file autocomplete
    def ui005():
        start_we()
        tmux.send("we", text="@al")
        tmux.wait_until("we", lambda ls: any("@alpha.txt" in l for l in ls) and any("(1/1)" in l for l in ls), 2, "@al suggestion")
        tmux.send("we", key="Tab")
        lines = tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "@alpha.txt" for l in ls)
            and tmux.cursor("we")[0] == len("@alpha.txt")
            and any("(1/1)" in l for l in ls),
            2,
            "@file Tab",
        )
        erow = next(i for i, l in enumerate(lines) if l.strip() == "@alpha.txt")
        check(tmux.cursor("we") == (len("@alpha.txt"), erow),
              f"@file cursor {tmux.cursor('we')}, want ({len('@alpha.txt')},{erow})")
        check(any(l.strip().startswith("→ @alpha.txt") for l in lines), "@file menu closed after Tab")

        clear_editor()
        tmux.send("we", text="@")
        lines = tmux.wait_until(
            "we",
            lambda ls: all(name in "\n".join(ls) for name in ("@alpha.txt", "@beta.md", "@subdir/"))
            and any("(1/4)" in l for l in ls),
            2,
            "@ root suggestions",
        )
        check_branch("@", "@alpha.txt", "@beta.md", 4)
        tmux.send("we", key="Down")
        tmux.wait_text("we", "(2/4)")
        accept_choice("@beta.md", "@beta.md")

        clear_editor()
        tmux.send("we", text="@sub")
        tmux.wait_until("we", lambda ls: any("@subdir/" in l for l in ls), 2, "@sub suggestion")
        tmux.send("we", key="Tab")
        lines = tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "@subdir/" for l in ls) and tmux.cursor("we")[0] == len("@subdir/"),
            2,
            "@dir accept",
        )
        check(any(l.strip() == "@subdir/" for l in lines), "directory completion added trailing space or closed editor")
        check(all(visible_len(l) <= 80 for l in lines), "UI-005 row wider than 80")
        save_artifact("UI-005", "we")
        return "@file/@root/@dir: arrows select, Tab accepts without space, (i/N), menu stays open"

    # UI-102: panels stay separated from the transcript without moving the fullscreen editor.
    def ui102():
        start_we()
        anchor = tmux.cursor("we")[1]

        def check_gap(lines, headers, row):
            panel = next((i for i in range(row - 1, -1, -1) if lines[i].lstrip().startswith(headers)), -1)
            check(panel > 0 and not lines[panel - 1].strip(), f"UI-102 missing blank row above {headers!r}: {lines[:row]!r}")

        def state(text, candidate=None, absent=None, x=None):
            lines = tmux.wait_until(
                "we", lambda ls: any(l.strip() == text for l in ls)
                and (candidate is None or any(candidate in l for l in ls))
                and (absent is None or not any(absent in l for l in ls)),
                4, f"UI-102 {text} / {candidate}",
            )
            row = next(i for i, line in enumerate(lines) if line.strip() == text)
            cursor = tmux.cursor("we")
            check(row == anchor and cursor[1] == anchor,
                  f"UI-102 input {text!r}: row={row}, cursor={cursor}, baseline={anchor}")
            if x is not None:
                check(cursor[0] == x, f"UI-102 input {text!r}: cursor={cursor}, expected x={x}")
            if candidate is not None:
                check(any(candidate in l for l in lines[:row]), f"UI-102 {candidate!r} not above input")
                headers = "→ " if candidate.startswith("(") else candidate
                check_gap(lines, headers, row)

        tmux.send("we", text="@")
        state("@", "(1/4)", x=1)
        save_artifact("UI-102-files-many", "we")
        tmux.send("we", text="al")
        state("@al", "(1/1)", absent="@beta.md", x=3)
        tmux.send("we", key="Tab")
        state("@alpha.txt", "(1/1)", x=len("@alpha.txt"))
        save_artifact("UI-102-files-one", "we")
        clear_editor()
        tmux.send("we", text="@alzzz")
        state("@alzzz", absent="(1/1)", x=6)
        save_artifact("UI-102-files-none", "we")
        for _ in range(3):
            tmux.send("we", key="BSpace")
        state("@al", "(1/1)", x=3)
        tmux.send("we", key="Escape")
        state("@al", absent="(1/1)", x=3)
        clear_editor()

        tmux.send("we", text="/model")
        tmux.send("we", key="Enter")
        state("filter:", "model>")
        tmux.send("we", text="zzz")
        state("filter: zzz", "model>", absent="1) local/m")
        save_artifact("UI-102-model", "we")
        tmux.send("we", key="Escape")
        tmux.wait_gone("we", "filter: zzz")
        check(tmux.cursor("we")[1] == anchor, "UI-102 editor moved after closing model picker")

        tmux.send("we", text="/config")
        tmux.send("we", key="Enter")
        state("filter:", "[config]")
        tmux.send("we", text="zzzz")
        state("filter: zzzz", "[config]", absent="1) theme")
        save_artifact("UI-102-config", "we")
        tmux.send("we", key="Escape")
        tmux.wait_gone("we", "filter: zzzz")
        check(tmux.cursor("we")[1] == anchor, "UI-102 editor moved after closing config picker")

        name = "we-panels-regular"
        command = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
            f"TERM=xterm-256color LANG=C.UTF-8 {shlex.quote(bin_path)} tui --tui-mode regular"
        )
        tmux.new_session(name, command, ws, 80, 24)
        try:
            tmux.wait_text(name, "regular mode (native scrollback)")
            tmux.send(name, text="@al")
            lines = tmux.wait_until(name, lambda ls: any("(1/1)" in line for line in ls), 4, "regular completion")
            row = next(i for i, line in enumerate(lines) if line.strip() == "@al")
            check(any("@alpha.txt" in line for line in lines[:row]), "UI-102 regular completion not above input")
            check_gap(lines, "→ @alpha.txt", row)
            check(tmux.cursor(name) == (3, row), "UI-102 regular cursor not on input")
            save_artifact("UI-102-regular", name)
            tmux.send(name, key="Escape")
            tmux.wait_gone(name, "(1/1)")
            history = "\n".join(tmux.capture_scrollback(name))
            check(history.count("regular mode (native scrollback)") == 1, "UI-102 regular history duplicated or erased")
        finally:
            tmux.kill_session(name)
        return "blank row above file/model/config panels; fullscreen input stays fixed; regular scrollback is preserved"

    record("UI-102", ui102)

    def ui103():
        def submit(name, command):
            tmux.send(name, text=command)
            tmux.send(name, key="Enter")

        def session_line(name):
            lines = tmux.wait_until(name, lambda ls: any("session: " in line for line in ls), 3, "session ID")
            return next(line.split("session: ", 1)[1].split()[0] for line in lines if "session: " in line)

        marker = "permission-mode="
        start_we()
        submit("we", "/name clr-test")
        tmux.wait_text("we", "name: clr-test")
        submit("we", "/session")
        before = session_line("we")
        submit("we", "/config permission-mode")
        tmux.wait_text("we", marker)
        submit("we", "/clr")
        tmux.wait_gone("we", "session: ")
        tmux.wait_gone("we", marker)
        submit("we", "/session")
        after = session_line("we")
        check(after == before, f"UI-103 /clr changed the session ID: {before!r} -> {after!r}")
        submit("we", "/name")
        tmux.wait_text("we", "name: clr-test")
        submit("we", "/help clr")
        tmux.wait_text("we", "Clear the main transcript display")
        save_artifact("UI-103", "we")

        name = "we-clr-regular"
        command = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
            f"TERM=xterm-256color LANG=C.UTF-8 {shlex.quote(bin_path)} tui --tui-mode regular"
        )
        tmux.new_session(name, command, ws, 80, 24)
        try:
            tmux.wait_text(name, "regular mode (native scrollback)")
            submit(name, "/config permission-mode")
            tmux.wait_text(name, marker)
            # Push the first line into native scrollback before clearing the page.
            for _ in range(28):
                submit(name, "/config permission-mode")
            tmux.wait_until(name, lambda _: sum(marker in row for row in tmux.capture_scrollback(name)) >= 29,
                            6, "regular scrollback fixture")
            submit(name, "/clr")
            tmux.wait_gone(name, marker)
            check(any(marker in row for row in tmux.capture_scrollback(name)), "UI-103 erased terminal scrollback")
            submit(name, "/help clr")
            tmux.wait_text(name, "Clear the main transcript display")
            save_artifact("UI-103-regular", name)
        finally:
            tmux.kill_session(name)
        return "visible transcript cleared in both modes; session and regular scrollback preserved"

    record("UI-103", ui103)

    def ui104():
        dst = os.path.join(agent, "ext", "todo")
        shutil.copytree(os.path.join(ROOT, "extensions", "todo"), dst)
        try:
            start_we()
            tmux.send("we", text="/todo add completion-probe")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "[ ] completion-probe")
            tmux.send("we", text="/todo cle")
            tmux.wait_text("we", "Clear all session tasks")
            tmux.send("we", key="Tab")
            lines = tmux.wait_until("we", lambda ls: any(l.strip() == "/todo clear" for l in ls), 3,
                                    "inserted todo subcommand")
            check(any("[ ] completion-probe" in l for l in lines), "UI-104 Tab cleared the task")
            check(not any("Cleared todos." in l for l in lines), "UI-104 Tab executed Lua")
            save_artifact("UI-104-tab", "we")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "Cleared todos.")
            tmux.send("we", text="/todo list")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "No todos.")
            tmux.send("we", text="/help todo")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "clear — Clear all session")
            save_artifact("UI-104", "we")
        finally:
            if tmux.has_session("we"):
                tmux.kill_session("we")
            shutil.rmtree(dst)
        return "Lua todo subcommands complete without execution; Enter runs clear; help matches"

    record("UI-104", ui104)

    def ui105():
        entered, release = threading.Event(), threading.Event()

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                pass

            def do_POST(self):
                self.rfile.read(int(self.headers.get("Content-Length", "0")))
                gate = release
                entered.set()
                gate.wait()
                body = json.dumps({"choices": [{"message": {"content": "Mock summary"}}]}).encode()
                try:
                    self.send_response(200)
                    self.send_header("Content-Type", "application/json")
                    self.send_header("Content-Length", str(len(body)))
                    self.end_headers()
                    self.wfile.write(body)
                except OSError:
                    pass

        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            for mode in ("fullscreen", "regular"):
                name = "compact-" + mode
                entered, release = threading.Event(), threading.Event()
                isolated = os.path.join(work, name)
                sessions = os.path.join(isolated, "sessions")
                os.makedirs(sessions)
                with open(os.path.join(isolated, "models.yaml"), "w") as f:
                    f.write("default-model: mock/m\nproviders:\n  mock:\n    api: openai-completions\n"
                            f"    base-url: http://127.0.0.1:{server.server_port}/v1\n"
                            "    api-key-env: MOCK_KEY\n    models:\n      m: {}\n")
                with open(os.path.join(isolated, "config.yaml"), "w") as f:
                    f.write("language: en\ncompaction:\n  keep-recent-tokens: 10\n")
                sid = "compact-fixture"
                path = os.path.join(sessions, sid + ".jsonl")
                messages = [{"role": "user", "content": f"Original message {i} with enough text"} for i in range(8)]
                with open(path, "w") as f:
                    f.write(json.dumps({"type": "header", "id": sid, "version": 1, "cwd": ws, "model": "mock/m"}) + "\n")
                    for msg in messages:
                        f.write(json.dumps(msg) + "\n")
                command = (f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(isolated)} "
                           f"TERM=xterm-256color LANG=C.UTF-8 MOCK_KEY=test-key {shlex.quote(bin_path)} "
                           f"tui --tui-mode {mode} --session-dir {shlex.quote(sessions)} --session {sid}")
                tmux.new_session(name, command, ws, 80, 24)
                try:
                    tmux.wait_text(name, "sess:", 8)
                    tmux.send(name, text="/compact")
                    tmux.send(name, key="Enter")
                    check(entered.wait(4), f"UI-105 {mode}: summary request did not reach provider")
                    status = "Compacting context… [Esc cancel]"
                    lines = tmux.wait_until(name, lambda ls: any(status in line for line in ls), 3, status)
                    first = next(line for line in lines if status in line)
                    tmux.wait_until(name, lambda ls: any(status in line and line != first for line in ls),
                                    3, "compaction spinner advances")
                    tmux.send(name, text="@al")
                    tmux.wait_text(name, "@alpha.txt", 3)
                    save_artifact("UI-105-" + mode + "-busy", name)
                    tmux.send(name, key="Escape")
                    tmux.wait_text(name, "Compaction cancelled", 3)
                    tmux.wait_gone(name, status)
                    check(any(line.strip() == "@al" for line in tmux.capture(name)), "UI-105 draft lost on Esc")
                    with open(path) as f:
                        check([json.loads(line) for line in f][1:] == messages, "UI-105 cancelled compaction changed history")
                    save_artifact("UI-105-" + mode + "-cancelled", name)
                    tmux.send(name, key="C-u")
                    release.set()
                    entered, release = threading.Event(), threading.Event()
                    tmux.send(name, text="/compact")
                    tmux.send(name, key="Enter")
                    check(entered.wait(4), f"UI-105 {mode}: retry did not reach provider")
                    release.set()
                    tmux.wait_text(name, "compacted: removed=", 4)
                    archives = [entry for entry in os.listdir(sessions) if ".archive-" in entry]
                    check(len(archives) == 1, f"UI-105 unexpected archives: {archives}")
                    with open(os.path.join(sessions, archives[0])) as f:
                        check([json.loads(line) for line in f][1:] == messages, "UI-105 archive lost original history")
                    with open(path) as f:
                        check("Mock summary" in f.read(), "UI-105 successful summary not persisted")
                finally:
                    tmux.kill_session(name)
        finally:
            release.set()
            server.shutdown()
            server.server_close()
        return "fullscreen and regular: spinner, one Esc with completion open, original history, successful retry"

    record("UI-105", ui105)

    def ui106():
        start_we()
        for command, output, count in (
            ("/priv-guard", "priv-guard: ON", 1),
            ("/priv-guard status", "priv-guard: ON", 1),
            ("/priv-guard off", "warning: priv-guard is OFF", 1),
            ("/priv-guard", "priv-guard: OFF", 1),
            ("/priv-guard on", "priv-guard: ON", 2),
        ):
            tmux.send("we", text=command)
            tmux.send("we", key="Enter")
            tmux.wait_until("we", lambda lines: sum(output in line for line in lines) >= count, 4, command)
        save_artifact("UI-106", "we")
        return "local slash commands report ON, warn on disable, report OFF and restore ON"

    record("UI-106", ui106)

    def ui107():
        cases = (
            ("fullscreen", "we-init-fullscreen", "AGENTS.md", "/init", "AGENTS.md"),
            ("regular", "we-init-regular", "CLAUDE.md", "/init CLAUDE.md", "CLAUDE.md"),
        )
        for mode, name, target, first_command, requested in cases:
            workdir = os.path.join(work, "init-" + mode)
            agentdir = os.path.join(work, "init-agent-" + mode)
            os.makedirs(workdir, exist_ok=True)
            os.makedirs(agentdir, exist_ok=True)
            with open(os.path.join(agentdir, "models.yaml"), "w") as f:
                f.write("default-model: local/m\nproviders:\n  local:\n"
                        "    api: ollama\n    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n")
            target_path = os.path.join(workdir, target)
            command = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agentdir)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui "
                f"--tui-mode {mode} --approve --no-tools --no-extensions --no-session --no-mcp"
            )
            tmux.new_session(name, command, workdir, 80, 24)
            try:
                tmux.wait_text(name, "sess:", 8)
                # Cancel first, then confirm the requested creation.
                tmux.send(name, text="/init")
                tmux.send(name, key="Enter")
                tmux.wait_text(name, "confirm: create", 4)
                check(not os.path.exists(target_path), f"UI-107 {mode}: {target} created before confirmation")
                tmux.send(name, key="n")
                tmux.wait_text(name, "init: cancelled", 4)
                check(not os.path.exists(target_path), f"UI-107 {mode}: {target} created after cancel")
                tmux.send(name, text=first_command)
                tmux.send(name, key="Enter")
                tmux.wait_text(name, "confirm: create", 4)
                tmux.send(name, key="y")
                tmux.wait_text(name, "created: ", 4)
                tmux.wait_text(name, "[Context] project " + requested, 4)
                with open(target_path) as f:
                    check("# Project instructions" in f.read(), f"UI-107 {mode}: {target} template missing")
                if mode == "fullscreen":
                    check(not os.path.exists(os.path.join(workdir, "CLAUDE.md")),
                          "UI-107 fullscreen: CLAUDE.md created without request")
                    tmux.send(name, text="/init")
                    tmux.send(name, key="Enter")
                    tmux.wait_text(name, "error: init: AGENTS.md already exists", 4)
                save_artifact("UI-107" if mode == "fullscreen" else "UI-107-regular", name)
            finally:
                tmux.kill_session(name)
        return "fullscreen /init AGENTS.md and regular /init CLAUDE.md: cancel, confirm, template, [Context], no overwrite"

    record("UI-107", ui107)

    def ui108():
        workdir = os.path.join(work, "exit-banner")
        agentdir = os.path.join(work, "exit-banner-agent")
        os.makedirs(workdir, exist_ok=True)
        os.makedirs(agentdir, exist_ok=True)
        name = "we108"
        command = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agentdir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui; sleep 5"
        )
        tmux.new_session(name, command, workdir, 80, 24)
        try:
            tmux.wait_text(name, "warning: LLM is not configured.", 8)
            tmux.send(name, key="C-c")
            tmux.wait_text(name, "Press Ctrl+C again or Ctrl+D to exit.", 3)
            tmux.send(name, key="C-c")
            lines = tmux.wait_until(
                name,
                lambda ls: any("resume: we tui --resume" in l for l in ls),
                4,
                "fullscreen exit output",
            )
            text = "\n".join(lines)
            check("██╗    ██╗ ███████╗" in text, f"exit banner is clipped at the top:\n{text}")
            check("╚══╝╚══╝  ╚══════╝" in text, f"exit banner is clipped at the bottom:\n{text}")
            check("We Extend the commons" in text and "warning: LLM is not configured." in text,
                  f"exit banner/version or setup warning missing:\n{text}")
            check("Type /help for commands" not in text, f"startup help leaked into exit output:\n{text}")
            save_artifact("UI-108", name)
        finally:
            tmux.kill_session(name)
        return "fullscreen exit without models keeps the complete banner/version and setup warning, resume hint present"

    record("UI-108", ui108)

    def ui109():
        workdir = os.path.join(work, "migrate-config")
        agentdir = os.path.join(work, "migrate-config-agent")
        os.makedirs(workdir, exist_ok=True)
        os.makedirs(os.path.join(agentdir, "themes"), exist_ok=True)
        os.makedirs(os.path.join(agentdir, "ext", "demo"), exist_ok=True)
        cfg_path = os.path.join(agentdir, "config.yaml")
        with open(cfg_path, "w") as f:
            f.write("# migration comment\n"
                    "theme: dark\n"
                    "defaultProvider: local\n"
                    "branchSummary:\n"
                    "  reserveTokens: 8000\n"
                    "  skipPrompt: true\n"
                    "tools:\n"
                    "  defaultTools: [read]\n")
        theme_path = os.path.join(agentdir, "themes", "custom.yaml")
        with open(theme_path, "w") as f:
            f.write("# custom theme\nheader: \"38;5;39;1\"\nuserMessageText: \"38;5;39;1\"\n")
        lib_path = os.path.join(agentdir, "redaction-templates.yaml")
        with open(lib_path, "w") as f:
            f.write("# user library\nversion: 1\nname: user\ntemplates:\n  - id: email\n    kind: EMAIL\n    pattern: \"[a-z]+@[a-z]+\"\n    validate_full: true\n")
        manifest_path = os.path.join(agentdir, "ext", "demo", "manifest.yaml")
        with open(manifest_path, "w") as f:
            f.write("# demo manifest\nname: demo\nversion: 0.1.0\napi_version: \"1\"\nruntime: prompt\ndescription: demo\nentry: prompt.md\n")
        name = "we109"
        command = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agentdir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} config migrate; sleep 5"
        )
        tmux.new_session(name, command, workdir, 80, 24)
        try:
            tmux.wait_text(name, "config updated:", 8)
            cfg_text = open(cfg_path).read()
            for old in ("defaultProvider", "reserveTokens", "skipPrompt", "defaultTools"):
                check(old not in cfg_text, f"UI-109 config.yaml still has legacy key {old!r}:\n{cfg_text}")
            for canonical in ("# migration comment", "default-provider: local", "branch-summary:", "reserve-tokens: 8000", "skip-prompt: true", "default-tools: [read]"):
                check(canonical in cfg_text, f"UI-109 config.yaml missing {canonical!r}:\n{cfg_text}")
            theme_text = open(theme_path).read()
            check("userMessageText" not in theme_text and "user-message-text:" in theme_text and "# custom theme" in theme_text,
                  f"UI-109 theme not migrated: {theme_text!r}")
            lib_text = open(lib_path).read()
            check("validate_full" not in lib_text and "validate-full: true" in lib_text and "# user library" in lib_text,
                  f"UI-109 redaction library not migrated: {lib_text!r}")
            manifest_text = open(manifest_path).read()
            check("api_version" not in manifest_text and 'api-version: "1"' in manifest_text and "# demo manifest" in manifest_text,
                  f"UI-109 manifest not migrated: {manifest_text!r}")
            save_artifact("UI-109", name)
        finally:
            tmux.kill_session(name)
        return "config migrate rewrites legacy camelCase/snake_case keys in config, theme, redaction library and extension manifest while preserving comments and values"

    record("UI-109", ui109)

    # UI-006 interactivity
    def ui006():
        start_we()
        cfg_path = os.path.join(agent, "config.yaml")
        cfg_existed = os.path.exists(cfg_path)
        try:
            tmux.send("we", text="/config redaction.policy")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "config:redaction.policy=")
            clear_editor()
            tmux.send("we", text="/thinking low")
            tmux.send("we", key="Enter")
            tmux.wait_until("we", lambda ls: any("think:low" in l for l in ls), 2, "footer think:low")
            clear_editor()
            tmux.send("we", text="/config permission-mode ask")
            tmux.send("we", key="Enter")
            tmux.wait_until("we", lambda ls: any(" ask " in l for l in ls), 2, "footer mode ask")
            clear_editor()
            tmux.send("we", text="/model")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "model> ")
            lines = tmux.capture("we")
            check(any("model> " in l for l in lines), "model picker header missing")
            check(any("local/m" in l and "%/128K" in l for l in lines[22:24]), "model picker changed footer model")
            tmux.send("we", key="Escape")
            tmux.wait_gone("we", "model> ")
            tmux.wait_text("we", "model selection cancelled", 3)
            clear_editor()
            tmux.send("we", text="/keys list")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "app.subagent.tab9")
            check(all(visible_len(l) <= 80 for l in tmux.capture("we")), "UI-006 row wider than 80")
            save_artifact("UI-006", "we")
            return "canonical /config commands, footer state, /model picker open/cancel, keys list"
        finally:
            if not cfg_existed:
                try:
                    os.remove(cfg_path)
                except OSError:
                    pass

    # UI-007 scrollbar
    def ui007():
        start_we()
        for _ in range(3):
            tmux.send("we", text="/help")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "Editor keys:")
            clear_editor()
        time.sleep(0.1)
        lines = tmux.capture("we")
        first = "\n".join(lines)
        check(any("┃" in l for l in lines[:19]), "scrollbar thumb missing after overflow")
        check(any("│" in l for l in lines[:19]), "scrollbar track missing after overflow")
        check(all((l.rstrip().endswith("│") or l.rstrip().endswith("┃")) for l in lines[:19]), "scrollbar not on right edge of transcript rows")
        thumb_before = [i for i, l in enumerate(lines[:19]) if "┃" in l]
        tmux.send("we", key="PageUp")
        lines2 = tmux.wait_until("we", lambda ls: "\n".join(ls) != first, 2, "PageUp scroll")
        check(any("↓ Jump to latest message · Ctrl+End" in l for l in lines2[:19]), "jump-to-latest indicator missing")
        check(all(("│" in l or "┃" in l) for l in lines2[:19]), "scrollbar missing on scrolled rows")
        thumb_after = [i for i, l in enumerate(lines2[:18]) if "┃" in l]
        check(thumb_before != thumb_after, f"scrollbar thumb did not move: {thumb_before} -> {thumb_after}")
        tmux.send("we", key="C-End")
        lines3 = tmux.wait_until("we", lambda ls: "\n".join(ls) == first, 2, "Ctrl+End returns to bottom")
        tmux.send("we", key="PageUp")
        tmux.wait_until("we", lambda ls: any("↓ Jump to latest message" in l for l in ls), 2, "PageUp again")
        tmux.send("we", key="PageDown")
        tmux.wait_until("we", lambda ls: "\n".join(ls) == first, 2, "PageDown returns to bottom")
        # Fresh session: no scrollbar when content fits.
        start_we()
        lines = initial()
        check(not any(("┃" in l or "│" in l) for l in lines), "scrollbar present without overflow")
        save_artifact("UI-007", "we")
        return "track/thumb, thumb moves, hides when fits"

    # UI-008 resize
    def ui008():
        start_we()
        tmux.resize("we", 100, 30)
        tmux.wait_until("we", lambda l: tmux.size("we") == (100, 30), 3, "100x30 size")
        lines = tmux.wait_until("we", lambda ls: len(ls) == 30 and rule_rows(ls, 100) == [25, 27], 3, "100x30 layout")
        check(lines[28].startswith(ws + " ") and estimated_context.search(lines[28]) and "sess:" in lines[29], "100x30 footer rows wrong")
        check(tmux.cursor("we") == (0, 26), f"100x30 cursor {tmux.cursor('we')}, want (0, 26)")
        tmux.send("we", text="abc")
        tmux.wait_until("we", lambda l: tmux.cursor("we") == (3, 26), 2, "cursor after resize typing")
        tmux.resize("we", 80, 24)
        tmux.wait_until("we", lambda l: tmux.size("we") == (80, 24), 3, "80x24 size")
        lines = tmux.wait_until("we", lambda ls: len(ls) == 24 and rule_rows(ls, 80) == [19, 21], 3, "back to 80x24 layout")
        check(tmux.cursor("we") == (3, 20), f"back to 80x24 cursor {tmux.cursor('we')}, want (3, 20)")
        save_artifact("UI-008", "we")
        return "layout/rules/footer/cursor adapt to resize"

    # UI-011 home abbreviation in footer (~ vs absolute)
    def ui011():
        proj = os.path.join(home, "proj")
        os.makedirs(proj, exist_ok=True)
        if tmux.has_session("wehome"):
            tmux.kill_session("wehome")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session("wehome", cmd, proj, 80, 24)
        lines = tmux.wait_until("wehome", lambda ls: any(l.startswith("~/proj") for l in ls), 6, "home footer")
        foot = next(l for l in lines if l.startswith("~/proj"))
        check(foot.startswith("~/proj ") and estimated_context.search(foot) and "dir:" not in foot, f"home project footer = {foot!r}")
        tmux.kill_session("wehome")
        return "home cwd shown as ~/proj; outside stays absolute"

    # UI-012 pi theme colors/backgrounds
    def ui012():
        if tmux.has_session("wepi"):
            tmux.kill_session("wepi")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} WE_THEME=pi "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session("wepi", cmd, ws, 80, 24)
        tmux.wait_text("wepi", "sess:", 6)
        ansi = tmux.capture("wepi", ansi=True)
        joined = "\n".join(ansi)
        check("48;5;" in joined, "pi theme background SGR missing")
        for code in ("38;5;75", "48;5;236", "38;5;213", "48;5;235"):
            check(code in joined, f"pi theme SGR {code} missing")
        plain = tmux.capture("wepi")
        check(all(visible_len(l) <= 80 for l in plain), "pi theme plain content exceeds 80")
        tmux.kill_session("wepi")
        return "pi theme colors/background SGR applied"

    # UI-013 regular mode (no alt-screen, native scrollback)
    def ui013():
        if tmux.has_session("wereg"):
            tmux.kill_session("wereg")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui --tui-mode regular"
        )
        tmux.new_session("wereg", cmd, ws, 80, 24)
        lines = tmux.wait_until("wereg", lambda ls: any("regular mode (native scrollback)" in l for l in ls), 6, "regular banner")
        check(not any(l.strip() == "─" * 80 for l in lines), "regular mode should not draw fullscreen rules")
        tmux.send("wereg", text="/config redaction.policy")
        tmux.send("wereg", key="Enter")
        tmux.wait_text("wereg", "config:redaction.policy=", 4)
        tmux.send("wereg", text="/quit")
        tmux.send("wereg", key="Enter")
        deadline = time.monotonic() + 4
        while time.monotonic() < deadline and tmux.has_session("wereg"):
            time.sleep(0.05)
        check(not tmux.has_session("wereg"), "regular mode did not exit on /quit")
        return "regular mode native scrollback/commands/quit"

    # UI-014 editor undo/redo keys
    def ui014():
        start_we()
        tmux.send("we", text="abc")
        tmux.wait_until("we", lambda ls: tmux.cursor("we")[0] == 3, 2, "typed abc")
        tmux.send("we", key="C-z")
        tmux.wait_until("we", lambda ls: any("ab" in l and "abc" not in l for l in ls[18:22]) and tmux.cursor("we")[0] == 2, 2, "undo abc")
        tmux.send("we", key="C-z")
        tmux.wait_until("we", lambda ls: any(l.strip() == "a" for l in ls[18:22]) and tmux.cursor("we")[0] == 1, 2, "undo ab")
        return "Ctrl+Z undo restores editor/cursor"

    # UI-015 streaming + steering queue with mock LLM
    def ui015():
        mock = MockLLM()
        try:
            stream_agent = os.path.join(work, "agent_stream")
            os.makedirs(stream_agent, exist_ok=True)
            with open(os.path.join(stream_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: chat\ntheme: dark\n")
            with open(os.path.join(stream_agent, "models.yaml"), "w") as f:
                f.write(f"default-model: mock/m1\nproviders:\n  mock:\n    api: openai-completions\n    base-url: http://127.0.0.1:{mock.port}/v1\n    models:\n      m1: {{}}\n")
            if tmux.has_session("westream"):
                tmux.kill_session("westream")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(stream_agent)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("westream", cmd, ws, 80, 24)
            tmux.wait_text("westream", "sess:", 6)
            tmux.send("westream", text="first")
            tmux.send("westream", key="Enter")
            tmux.wait_until("westream", lambda ls: "Working" in "\n".join(ls) or "part1" in "\n".join(ls), 4, "streaming started")
            tmux.wait_text("westream", "part1", 4)
            tmux.send("westream", text="second")
            tmux.send("westream", key="Enter")
            tmux.wait_text("westream", "queued steering:", 3)
            tmux.wait_until("westream", lambda ls: mock.count >= 2 and "-part2" in "\n".join(ls), 8, "steered response completed")
            lines = tmux.capture("westream")
            text = "\n".join(lines)
            check("steering: second" in text, "queued steering message not started after first stream")
            check(mock.count >= 2, f"mock LLM requests={mock.count}, want >=2")
            tmux.send("westream", key="Escape")
            tmux.kill_session("westream")
            return f"stream partial/working + steering queue ({mock.count} requests)"
        finally:
            mock.close()

    # Provider auto-resume uses the same cancellable status in both layouts.
    def provider_resume_layout(mode):
        mock = MockUsageLimitLLM(failures=100, provider_unavailable=True)
        name = "resume-" + mode
        try:
            resume_agent = os.path.join(work, "agent_" + name)
            os.makedirs(resume_agent, exist_ok=True)
            with open(os.path.join(resume_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: chat\nretry: {max-retries: 0}\n"
                        "provider-auto-resume: {delay: 30s}\n")
            with open(os.path.join(resume_agent, "models.yaml"), "w") as f:
                f.write(f"default-model: mock/m1\nproviders:\n  mock:\n    api: anthropic-messages\n"
                        f"    base-url: http://localhost:{mock.port}\n"
                        "    api-key-env: MOCK_KEY\n    models: {m1: {}}\n")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(resume_agent)} "
                f"MOCK_KEY=test-key TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 "
                f"{shlex.quote(bin_path)} tui --tui-mode {mode}"
            )
            tmux.new_session(name, cmd, ws, 80, 24)
            tmux.wait_text(name, "sess:", 8)
            tmux.send(name, text="provider wait")
            tmux.send(name, key="Enter")
            tmux.wait_text(name, "Provider unavailable; retry in", 6)
            lines = tmux.capture(name)
            check(any("Esc: abort" in line for line in lines), "provider wait lacks abort hint")
            save_artifact("provider-auto-resume-" + mode, name)
            tmux.send(name, text="draft")
            tmux.wait_text(name, "draft", 3)
            tmux.send(name, key="Escape")
            tmux.wait_until(name, lambda ls: not any("Provider unavailable" in l for l in ls)
                           and any("sess:" in l for l in ls), 5, "provider wait cancelled")
            check(mock.count == 1, f"cancelled provider wait sent {mock.count} requests")
        finally:
            if tmux.has_session(name):
                tmux.kill_session(name)
            mock.close()

    def ui015_with_provider_resume():
        result = ui015()
        for mode in ("fullscreen", "regular"):
            provider_resume_layout(mode)
        return result + "; provider auto-resume stays responsive and cancels in both layouts"

    # UI-026 step checkpoint auto-continues productive work, preserves session/outcome and continuation
    def ui026():
        mock = MockStepLimitLLM()
        try:
            step_agent = os.path.join(work, "agent_steplimit")
            os.makedirs(step_agent, exist_ok=True)
            sessions_dir = os.path.join(work, "sessions_steplimit")
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(step_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 2\n")
            with open(os.path.join(step_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("westeplimit"):
                tmux.kill_session("westeplimit")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(step_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("westeplimit", cmd, ws, 80, 24)
            tmux.wait_text("westeplimit", "sess:", 8)
            tmux.send("westeplimit", text="start task")
            tmux.send("westeplimit", key="Enter")
            tmux.wait_text("westeplimit", "continued-after-limit", 10)
            lines = tmux.capture("westeplimit")
            text = "\n".join(lines)
            check("error:" not in text, "step checkpoint must continue without an error")
            check("Step checkpoint (2 steps)" in text, "TUI missing step checkpoint status")
            check("sess:memory" not in text, "session not persisted after step checkpoint")
            files = [name for name in os.listdir(sessions_dir) if name.endswith(".jsonl")]
            check(len(files) == 1, f"expected 1 saved session, got {files}")
            with open(os.path.join(sessions_dir, files[0])) as f:
                saved = f.read()
            check("start task" in saved and '"tool_result"' in saved, "saved session missing partial tool history")
            check('"custom-type":"run-outcome"' in saved and '"reason":"completed"' in saved, "saved session missing run outcome")
            reqs = mock.request_bodies()
            check(len(reqs) == 3, f"tool-loop + checkpoint continuation requests={len(reqs)}, want 3")
            check('"tools"' in reqs[2], "continued window request must expose tools")
            check("budget is exhausted" not in reqs[2], "continued window request must not use finalization instruction")
            save_artifact("UI-026", "westeplimit")
            tmux.send("westeplimit", text="continue")
            tmux.send("westeplimit", key="Enter")
            tmux.wait_text("westeplimit", "continued-again", 10)
            reqs = mock.request_bodies()
            check(len(reqs) >= 4, f"continuation request missing: {len(reqs)}")
            check("tool_result" in reqs[3] and "start task" in reqs[3], "continuation did not include partial tool history")
            lines = tmux.capture("westeplimit")
            check(all(visible_len(l) <= 80 for l in lines), "UI-026 row wider than 80")
            tmux.kill_session("westeplimit")
            return "step checkpoint auto-continues productive work, preserves session/outcome and next message continues"
        finally:
            mock.close()

    # UI-027 max-tokens truncation while thinking-only reports limit and keeps clean session
    def ui027():
        mock = MockTruncatedThinkingLLM()
        try:
            trunc_agent = os.path.join(work, "agent_trunc")
            os.makedirs(trunc_agent, exist_ok=True)
            sessions_dir = os.path.join(work, "sessions_trunc")
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(trunc_agent, "config.yaml"), "w") as f:
                f.write("theme: dark\nmax-tokens: 2048\n")
            with open(os.path.join(trunc_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("wetrunc"):
                tmux.kill_session("wetrunc")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(trunc_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("wetrunc", cmd, ws, 80, 24)
            tmux.wait_text("wetrunc", "sess:", 8)
            tmux.send("wetrunc", text="close TD-001")
            tmux.send("wetrunc", key="Enter")
            tmux.wait_text("wetrunc", "error: core: model response truncated by max-tokens limit (2048)", 10)
            lines = tmux.capture("wetrunc")
            text = "\n".join(lines)
            check("no text content" not in text, "misleading empty-response error shown for max-tokens truncation")
            check("sess:memory" not in text, "session not persisted after max-tokens error")
            files = [name for name in os.listdir(sessions_dir) if name.endswith(".jsonl")]
            check(len(files) == 1, f"expected 1 saved partial session, got {files}")
            with open(os.path.join(sessions_dir, files[0])) as f:
                saved = f.read()
            check("close TD-001" in saved, "saved session missing user prompt")
            check("partial reasoning truncated" not in saved, "truncated thinking-only turn was saved in history")
            save_artifact("UI-027", "wetrunc")
            tmux.send("wetrunc", text="continue")
            tmux.send("wetrunc", key="Enter")
            tmux.wait_text("wetrunc", "continued-after-truncation", 10)
            reqs = mock.request_bodies()
            check(len(reqs) >= 2, f"continuation request missing: {len(reqs)}")
            check("partial reasoning truncated" not in reqs[1], "continuation replayed truncated thinking turn")
            lines = tmux.capture("wetrunc")
            check(all(visible_len(l) <= 80 for l in lines), "UI-027 row wider than 80")
            tmux.kill_session("wetrunc")
            return "max-tokens truncation is explicit, drops incomplete turn and next message continues"
        finally:
            mock.close()

    # UI-028 external editor (Ctrl+G) redraws the full TUI layout after exit
    def ui028():
        editor = os.path.join(work, "editor-028.sh")
        with open(editor, "w") as f:
            f.write("#!/bin/sh\nprintf 'external buffer line\\n' > \"$1\"\n")
        os.chmod(editor, 0o700)
        if tmux.has_session("we028"):
            tmux.kill_session("we028")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
            f"VISUAL= EDITOR={shlex.quote(editor)} TERM=xterm-256color NO_COLOR= "
            f"LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session("we028", cmd, ws, 80, 24)
        try:
            tmux.wait_text("we028", "sess:", 8)
            tmux.wait_text("we028", "sess:", 8)
            tmux.send("we028", text="old buffer")
            tmux.wait_text("we028", "old buffer", 6)
            tmux.send("we028", key="C-g")
            tmux.wait_until(
                "we028",
                lambda ls: "external buffer line" in "\n".join(ls),
                6,
                "edited buffer after external editor",
            )
            lines = tmux.capture("we028")
            text = "\n".join(lines)
            check(len(lines) == 24, f"expected 24 rows after external editor, got {len(lines)}")
            rules = rule_rows(lines, 80)
            # The external editor file ends with a newline, which pi-style
            # multiline editing shows as a second (empty) visual row.
            check(rules == [18, 21], f"rules after external editor at rows {rules}, want [18, 21]")
            check("external buffer line" in lines[19], f"editor buffer after external editor = {lines[19]!r}")
            check(lines[20] == "", f"trailing newline row after external editor = {lines[20]!r}")
            check(lines[22].startswith(ws + " ") and estimated_context.search(lines[22]), f"footer line 1 after external editor = {lines[22]!r}")
            check("sess:" in lines[23] and "ctx:" not in lines[22],
                  f"footer line 2 after external editor = {lines[23]!r}")
            check("We Extend the commons" in text, "welcome/transcript layout missing after external editor")
            check(all(visible_len(l) <= 80 for l in lines), "UI-028 row wider than 80")
            cursor = tmux.cursor("we028")
            check(cursor == (0, 20), f"cursor after external editor = {cursor}, want (0, 20)")
            save_artifact("UI-028", "we028")
            return "full TUI layout and edited buffer restored after Ctrl+G external editor"
        finally:
            tmux.kill_session("we028")

    # UI-029 service/status message blocks separated by blank lines
    def ui029():
        start_we()
        tmux.send("we", text="/config redaction.policy")
        tmux.send("we", key="Enter")
        tmux.wait_text("we", "config:redaction.policy=")
        clear_editor()
        tmux.send("we", text="/config theme dark")
        tmux.send("we", key="Enter")
        tmux.wait_text("we", "applied: config:theme=dark")
        clear_editor()
        lines = tmux.capture("we")
        plain = [strip_ansi(l).rstrip(" │┃").rstrip() for l in lines]
        i_red = next((i for i, l in enumerate(plain) if l.strip().endswith("config:redaction.policy=ask")), None)
        check(i_red is not None, f"redaction config output missing:\n{lines}")
        nxt = next((i for i in range(i_red + 1, len(plain)) if plain[i].strip()), None)
        check(nxt == i_red + 2 and plain[i_red + 1] == "",
              f"expected one blank line between service messages, rows {i_red}..{nxt}: {plain[i_red:i_red+3]}")
        check("applied: config:theme=dark" in plain[nxt], f"unexpected output after redaction config: {plain[nxt]!r}")
        clear_editor()
        tmux.send("we", text="/keys list")
        tmux.send("we", key="Enter")
        tmux.wait_text("we", "app.subagent.tab9")
        clear_editor()
        tmux.send("we", text="/keys --defaults")
        tmux.send("we", key="Enter")
        tmux.wait_text("we", "keybindings defaults written:")
        clear_editor()
        lines = tmux.capture("we")
        plain = [strip_ansi(l).rstrip(" │┃").rstrip() for l in lines]
        idx = next((i for i, l in enumerate(plain) if "keybindings defaults written:" in l), None)
        check(idx is not None and idx > 0, f"keybindings defaults output missing:\n{lines}")
        check(plain[idx - 1] == "", f"expected blank line before service output, rows {plain[max(0, idx-2):idx+1]}")
        for l in lines:
            check(visible_len(l) <= 80, f"UI-029 row wider than 80: {l!r}")
        save_artifact("UI-029", "we")
        return "service outputs separated by blank lines (/config redaction.policy, /config theme, /keys list/--defaults)"

    # UI-030 startup trust question is asked inline at the input, log only decision
    def ui030():
        trust_ws = os.path.join(work, "ws-trust")
        os.makedirs(trust_ws, exist_ok=True)
        with open(os.path.join(trust_ws, "AGENTS.md"), "w") as f:
            f.write("project rules\n")
        if tmux.has_session("we030"):
            tmux.kill_session("we030")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session("we030", cmd, trust_ws, 80, 24)
        try:
            lines = tmux.wait_until(
                "we030",
                lambda ls: any("Trust project · type y or n" in l for l in ls),
                6,
                "trust prompt indicator",
            )
            plain = [strip_ansi(l).rstrip() for l in lines]
            i_rule = next(i for i, l in enumerate(plain) if "Trust project · type y or n" in l)
            i_end = next(
                (j for j in range(i_rule + 1, len(plain)) if plain[j].strip() and set(plain[j].strip()) <= {"─", " "}),
                None,
            )
            check(i_end is not None, f"editor bottom rule missing after trust prompt:\n" + "\n".join(plain))
            editor = re.sub(r"\s+", " ", " ".join(plain[i_rule + 1:i_end])).strip()
            transcript = "\n".join(plain[:i_rule])
            check("Project resources found in " + trust_ws + ":" in editor,
                  f"trust question missing from input editor: {editor!r}")
            check("Trust this project? Type y to allow, or n to deny." in editor,
                  f"trust question missing from input editor: {editor!r}")
            check("Trust this project?" not in transcript and "Project resources found" not in transcript,
                  f"trust question leaked into transcript:\n{transcript}")
            tmux.send("we030", text="y")
            tmux.send("we030", key="Enter")
            lines = tmux.wait_until(
                "we030",
                lambda ls: any("trust: trusted " in l for l in ls),
                6,
                "trust decision log",
            )
            text = "\n".join(lines)
            check("trust: trusted " + trust_ws in text, f"trust decision log missing:\n{text}")
            check("Trust this project?" not in "\n".join(strip_ansi(l) for l in lines),
                  f"trust question still visible after decision:\n{text}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-030 row wider than 80")
            save_artifact("UI-030", "we030")
            return "trust question inline at input; transcript logs only the decision"
        finally:
            tmux.kill_session("we030")

    # UI-009 pi parity
    def ui009():
        if not pi_path:
            return "SKIP (pi not found in PATH)"
        # Start pi isolated.
        pihome = os.path.join(work, "pi-home")
        piagent = os.path.join(pihome, ".pi", "agent")
        os.makedirs(piagent, exist_ok=True)
        if tmux.has_session("pi"):
            tmux.kill_session("pi")
        xdg_data = os.environ.get("XDG_DATA_HOME") or os.path.join(os.path.expanduser("~"), ".local", "share")
        cmd = (
            f"env HOME={shlex.quote(pihome)} PI_CODING_AGENT_DIR={shlex.quote(piagent)} "
            f"XDG_DATA_HOME={shlex.quote(xdg_data)} "
            f"PI_OFFLINE=1 PI_SKIP_VERSION_CHECK=1 TERM=xterm-256color LANG=C.UTF-8 {shlex.quote(pi_path)}"
        )
        tmux.new_session("pi", cmd, ws, 80, 24)
        tmux.wait_until("pi", lambda ls: len(rule_rows(ls, 80)) >= 2, 10, "pi startup rules")
        pi_lines = tmux.capture("pi")
        pi_rules = rule_rows(pi_lines, 80)
        check(len(pi_rules) >= 2, f"pi rules missing: {pi_rules}")
        # Startup geometry (pi has two border rules around editor, 2 footer lines).
        # We already validated our geometry in UI-001; require the same key rows.
        start_we()
        we_lines = initial()
        we_rules = rule_rows(we_lines, 80)
        check(we_rules == pi_rules[-2:] or we_rules == pi_rules[:2],
              f"rule geometry mismatch we={we_rules} pi={pi_rules}")
        check(tmux.cursor("pi")[1] == 20 and tmux.cursor("we")[1] == 20,
              f"startup editor row mismatch pi={tmux.cursor('pi')} we={tmux.cursor('we')}")
        # Both show the live suggestion; we accepts a unique match without
        # trailing space and keeps the popup open with an (i/N) counter.
        tmux.send("pi", text="/think")
        tmux.wait_until("pi", lambda ls: any("thinking" in l for l in ls), 3, "pi /think suggestion")
        tmux.send("pi", key="Tab")
        pi_ac = tmux.wait_until("pi", lambda ls: any("/thinking" in l for l in ls), 3, "pi Tab accept")
        tmux.send("we", text="/think")
        tmux.wait_until("we", lambda ls: any("thinking" in l for l in ls), 2, "we /think suggestion")
        tmux.send("we", key="Tab")
        we_ac = tmux.wait_until(
            "we",
            lambda ls: any(l.strip() == "/thinking" for l in ls)
            and tmux.cursor("we")[0] == len("/thinking")
            and any("(1/1)" in l for l in ls),
            2,
            "we Tab accept",
        )
        pi_row = next((i for i, l in enumerate(pi_ac) if "/thinking" in l), -1)
        we_row = next((i for i, l in enumerate(we_ac) if l.strip() == "/thinking"), -1)
        check(pi_row >= 0 and we_row >= 0, f"autocomplete row missing pi={pi_row} we={we_row}")
        check(tmux.cursor("we") == (len("/thinking"), we_row),
              f"we autocomplete cursor {tmux.cursor('we')}, want ({len('/thinking')},{we_row})")
        check(not any(l.strip() == "/thinking " for l in we_ac), "we Tab added trailing space")
        check(any("(1/1)" in l for l in we_ac), "we completion menu closed after Tab")
        # Multiline cursor behavior.
        clear_editor("pi")
        tmux.send("pi", text="hello")
        tmux.send("pi", key="C-j")
        tmux.send("pi", text="world")
        pi_ml = tmux.wait_until("pi", lambda ls: any("world" in l for l in ls), 3, "pi multiline")
        pr1 = next(i for i, l in enumerate(pi_ml) if "hello" in l)
        pr2 = next(i for i, l in enumerate(pi_ml) if "world" in l)
        clear_editor()
        tmux.send("we", text="hello")
        tmux.send("we", key="C-j")
        tmux.send("we", text="world")
        we_ml = tmux.wait_until("we", lambda ls: any("world" in l for l in ls), 2, "we multiline")
        wr1 = next(i for i, l in enumerate(we_ml) if "hello" in l)
        wr2 = next(i for i, l in enumerate(we_ml) if "world" in l)
        check((pr2 - pr1) == (wr2 - wr1) == 1, "multiline row delta differs from pi")
        check(tmux.cursor("pi")[0] == tmux.cursor("we")[0], f"multiline cursor col mismatch pi={tmux.cursor('pi')} we={tmux.cursor('we')}")
        # Scrollbar on pi via Ctrl+O + PageUp; we via repeated /help.
        tmux.send("pi", key="C-o")
        tmux.send("pi", key="PageUp")
        pi_scroll = tmux.wait_until("pi", lambda ls: any(("│" in l or "┃" in l) for l in ls), 4, "pi scrollbar")
        we_scroll = tmux.capture("we")
        # We currently had multiline; clear then overflow with help.
        clear_editor()
        for _ in range(3):
            tmux.send("we", text="/help")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "Editor keys:")
            clear_editor()
        we_scroll = tmux.capture("we")
        check(any(("│" in l or "┃" in l) for l in pi_scroll), "pi scrollbar missing")
        check(any(("│" in l or "┃" in l) for l in we_scroll), "we scrollbar missing in parity check")
        save_artifact("UI-009-pi", "pi")
        save_artifact("UI-009-we", "we")
        return "geometry, live popup, we unique Tab completion, multiline cursor and scrollbar match pi"

    # UI-010 ANSI
    def ui010():
        start_we()
        # A redraw after typing avoids tmux capture-pane -e dropping SGR on
        # the line following a blank row in the first frame.
        tmux.send("we", text="x")
        tmux.wait_until("we", lambda ls: tmux.cursor("we")[0] == 1, 2, "typed x")
        ansi = tmux.capture("we", ansi=True)
        joined = "\n".join(ansi)
        check("\x1b[" in joined, "no ANSI SGR sequences in colored TUI output")
        lines = tmux.capture("we")
        # Plain capture must remain readable and within 80.
        check(all(visible_len(l) <= 80 for l in lines), "plain lines exceed 80 columns")
        # Rules should be styled (ANSI) with the theme rule color and the
        # footer should use multiple semantic colors.
        rule_idx = rule_rows(ansi, 80)
        check(len(rule_idx) >= 2, f"editor rules missing: {rule_idx}")
        rules = [ansi[i] for i in rule_idx]
        check(all("\x1b[" in l for l in rules), "editor rules are not ANSI-styled")
        for l in rules:
            check("38;5;214" in l and ("\x1b[1m" in l or "214;1" in l), f"editor rule is not dark-theme accent/bold: {l!r}")
        footer_ansi = "\n".join(ansi[-2:])
        codes = set(re.findall(r"38;5;[0-9]+", footer_ansi))
        check(len(codes) >= 3, f"footer is not semantically multi-colored: {sorted(codes)}")
        save_artifact("UI-010", "we")
        return "SGR styling present, multi-color footer + contrast rules, plain readable"

    # UI-016 scrollbar hidden mode via config
    def ui016():
        cfg_path = os.path.join(agent, "config.yaml")
        with open(cfg_path, "w") as f:
            f.write("fullscreen-scrollbar: hidden\n")
        try:
            start_we()
            for _ in range(3):
                tmux.send("we", text="/help")
                tmux.send("we", key="Enter")
                tmux.wait_text("we", "Editor keys:")
                clear_editor()
            lines = tmux.capture("we")
            check(not any(("┃" in l or "│" in l) for l in lines[:19]), "hidden scrollbar mode renders track or thumb")
            check(all(visible_len(l) <= 80 for l in lines), "hidden scrollbar mode exceeds 80 columns")
            save_artifact("UI-016", "we")
            return "hidden scrollbar mode hides track/thumb on overflow"
        finally:
            os.remove(cfg_path)

    # UI-017 double Escape action tree
    def ui017():
        start_we()
        tmux.send("we", key="Escape")
        tmux.send("we", key="Escape")
        tmux.wait_text("we", "tree: empty session")
        lines = tmux.capture("we")
        check(any("tree: empty session" in l for l in lines), "double Escape tree action missing")
        save_artifact("UI-017", "we")
        return "double Escape triggers configured action"

    # UI-018 Working status + per-iteration RX/TX counters
    def ui018():
        mock = MockLLM()
        try:
            status_agent = os.path.join(work, "agent_status")
            os.makedirs(status_agent, exist_ok=True)
            with open(os.path.join(status_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: chat\ntheme: dark\n")
            with open(os.path.join(status_agent, "models.yaml"), "w") as f:
                f.write(f"default-model: mock/m1\nproviders:\n  mock:\n    api: openai-completions\n    base-url: http://127.0.0.1:{mock.port}/v1\n    models:\n      m1: {{}}\n")
            if tmux.has_session("westatus"):
                tmux.kill_session("westatus")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(status_agent)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("westatus", cmd, ws, 80, 24)
            tmux.wait_text("westatus", "sess:", 6)
            tmux.send("westatus", text="status check")
            tmux.send("westatus", key="Enter")
            lines = tmux.wait_until("westatus", lambda ls: any("Working" in l for l in ls), 4, "Working status")
            text = "\n".join(lines)
            for token in ["Working", "↑", "↓", "tx:", "rx:"]:
                check(token in text, f"Working status missing {token!r}:\n{text}")
            check("working " not in text, "lowercase working status must not be rendered")
            tmux.send("westatus", key="Escape")
            tmux.kill_session("westatus")
            save_artifact("UI-018", "westatus")
            return "spinner + Working and RX/TX tokens/bytes shown"
        finally:
            mock.close()

    # UI-019 colored ASCII welcome banner + version + brief help
    def ui019():
        start_we()
        lines = initial()
        text = "\n".join(lines)
        check("We Extend the commons" in text, "welcome banner motto missing")
        check(any("██╗" in l for l in lines[:8]), "welcome ASCII banner missing")
        verline = next((l.strip() for l in lines[:14] if re.match(r"^v[0-9]+\.[0-9]+\.[0-9]+\+[0-9a-f]{7,}$", l.strip())), "")
        check(verline != "", "welcome version line missing")
        check("(build " not in text, "welcome must not include build time")
        check("Type /help for commands, /config for settings" in text, "welcome brief help missing")
        ansi = "\n".join(tmux.capture("we", ansi=True))
        for code in ("38;5;71", "38;5;160", "38;5;230"):
            check(code in ansi, f"welcome banner SGR {code} missing")
        save_artifact("UI-019", "we")
        return "colored ASCII banner + version + brief help"

    # UI-020 compact adaptive layout at 40x10
    def ui020():
        start_we()
        tmux.resize("we", 40, 10)
        tmux.wait_until("we", lambda l: tmux.size("we") == (40, 10), 3, "40x10 size")
        lines = tmux.wait_until("we", lambda ls: len(ls) == 10 and estimated_context.search("\n".join(ls)), 3, "40x10 compact redraw")
        check(len(lines) <= 10, f"40x10 rendered {len(lines)} rows")
        for i, l in enumerate(lines):
            check(visible_len(l) <= 40, f"40x10 row {i+1} wider than 40: {l!r}")
        text = "\n".join(lines)
        check(estimated_context.search(text) and "dir:" not in text and "model:" not in text and "ctx:" not in text, "40x10 compact footer must show bare path/model/ctx")
        check("sess:" not in text and "cost:" not in text and "RXtok:" not in text and "TXtok:" not in text and "↑" not in text and "↓" not in text, "40x10 footer did not reduce extra fields")
        check(tmux.cursor("we")[1] <= 9, f"40x10 cursor row out of bounds: {tmux.cursor('we')}")
        tmux.resize("we", 80, 24)
        lines2 = tmux.wait_until("we", lambda ls: len(ls) == 24 and "sess:" in "\n".join(ls), 3, "back to full footer 80x24")
        full_text = "\n".join(lines2)
        check(len(lines2) == 24 and "↑0 ↓0" in full_text and "chat" in full_text and "RXtok:" not in full_text and "TXtok:" not in full_text and "mode:" not in full_text, "80x24 full footer not restored")
        save_artifact("UI-020", "we")
        return "40x10 compact layout and full 80x24 restore"

    # UI-021 resource sections in startup welcome
    def ui021():
        start_we()
        lines = initial()
        text = "\n".join(lines)
        for header in ("[Context]", "[Extensions]", "[Skill]"):
            check(header in text, f"startup resource section {header} missing:\n{text}")
        i_ctx = next(i for i, l in enumerate(lines) if "[Context]" in l)
        i_ext = next(i for i, l in enumerate(lines) if "[Extensions]" in l)
        i_skill = next(i for i, l in enumerate(lines) if "[Skill]" in l)
        i_ver = next((i for i, l in enumerate(lines) if re.match(r"^\s*v[0-9]+\.[0-9]+\.[0-9]+", l)), -1)
        i_help = next((i for i, l in enumerate(lines) if "Type /help" in l), -1)
        check(0 <= i_ver < i_help < i_ctx < i_ext < i_skill, f"startup block order wrong: ver={i_ver} help={i_help} ctx={i_ctx} ext={i_ext} skill={i_skill}\n{text}")
        for empty in ("[Context] none", "[Extensions] none", "[Skill] none"):
            check(empty in text, f"empty resource section {empty!r} missing:\n{text}")
        # Each section block is preceded by a blank line.
        for header in ("[Context]", "[Extensions]", "[Skill]"):
            idx = next(i for i, l in enumerate(lines) if l.strip().startswith(header))
            check(idx > 0 and lines[idx-1].strip() == "", f"{header} block is not separated by a blank line")
        for l in lines:
            check(visible_len(l) <= 80, f"UI-021 row wider than 80: {l!r}")
        save_artifact("UI-021", "we")
        return "startup banner+version, brief help, then blank-separated [Context]/[Extensions]/[Skill]"

    # UI-022 command registry help and argument completion
    def ui022():
        skill_dir = os.path.join(agent, "skills", "review")
        os.makedirs(skill_dir, exist_ok=True)
        with open(os.path.join(skill_dir, "SKILL.md"), "w") as f:
            f.write("---\nname: review\ndescription: code review\n---\nReview the code.\n")
        try:
            start_we()
            tmux.send("we", text="/thinking ")
            lines = tmux.wait_until("we", lambda ls: any("minimal" in l for l in ls), 3, "argument completion /thinking")
            check(any("high" in l for l in lines), "argument completion missing high")
            tmux.send("we", key="Escape")
            clear_editor()
            tmux.send("we", text="/help /model")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "Command: /model")
            lines = tmux.capture("we")
            text = "\n".join(lines)
            for token in ("Usage: /model", "Description:", "Arguments:", "Examples:"):
                check(token in text, f"/help /model missing {token!r}:\n{text}")
            clear_editor()
            tmux.send("we", text="/thinking --help")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "Command: /thinking")
            text = "\n".join(tmux.capture("we"))
            check("Usage: /thinking" in text, "/thinking --help missing usage")
            check("think:off" in text, "/thinking --help changed state or footer missing think:off")
            clear_editor()
            tmux.send("we", text="/skill:r")
            tmux.wait_until("we", lambda ls: any("skill:review" in l for l in ls), 3, "dynamic command completion")
            clear_editor()
            tmux.send("we", text="/skill:review --help")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "Command: /skill:review")
            check("code review" in "\n".join(tmux.capture("we")), "dynamic command help missing description")
            clear_editor()
            tmux.send("we", text="/tehme")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "unknown command")
            text = "\n".join(tmux.capture("we"))
            check("Did you mean" in text and ("/tree" in text or "/name" in text),
                  f"unknown command suggestion missing:\n{text}")
            clear_editor()
            tmux.send("we", text="/theme dark")
            tmux.send("we", key="Enter")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("use /config theme" in l for l in ls),
                3,
                "removed /theme canonical hint",
            )
            text = "\n".join(lines)
            check("unknown command" in text and "/config theme" in text,
                  f"removed /theme hint missing:\n{text}")
            clear_editor()
            tmux.send("we", text="/debug")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "debug:")
            text = "\n".join(tmux.capture("we"))
            check("theme: dark" in text, f"removed /theme changed theme state:\n{text}")
            for l in tmux.capture("we"):
                check(visible_len(l) <= 80, f"UI-022 row wider than 80: {l!r}")
            save_artifact("UI-022", "we")
            return "help/arg completion/dynamic commands/unknown suggestions/canonical removed hints"
        finally:
            shutil.rmtree(os.path.join(agent, "skills"), ignore_errors=True)

    # UI-024 @ mention completion and expansion/error handling
    def ui024():
        spaced = os.path.join(ws, "my file.txt")
        with open(spaced, "w") as f:
            f.write("spaced\n")
        try:
            start_we()
            tmux.send("we", text="(@al")
            tmux.wait_until("we", lambda ls: any("@alpha.txt" in l for l in ls), 3, "@ boundary completion")
            tmux.send("we", key="Tab")
            lines = tmux.wait_until(
                "we",
                lambda ls: any(l.strip() == "(@alpha.txt" for l in ls)
                and tmux.cursor("we")[0] == len("(@alpha.txt")
                and any("(1/1)" in l for l in ls),
                2,
                "@ file Tab accept",
            )
            erow = next(i for i, l in enumerate(lines) if l.strip() == "(@alpha.txt")
            check(tmux.cursor("we") == (len("(@alpha.txt"), erow),
                  f"@ boundary cursor {tmux.cursor('we')}, want ({len('(@alpha.txt')},{erow})")
            check(any(l.strip().startswith("→ @alpha.txt") for l in lines),
                  "@ boundary completion menu closed after Tab")
            tmux.send("we", key="Escape")
            clear_editor()
            tmux.send("we", text='@"my')
            tmux.wait_until("we", lambda ls: any('@"my file.txt"' in l for l in ls), 3, "quoted @ completion")
            tmux.send("we", key="Escape")
            clear_editor()
            with tempfile.TemporaryDirectory(prefix=".at-early-", dir=home) as early:
                for i in range(4000):
                    with open(os.path.join(early, f"item-{i:04d}"), "w"):
                        pass
                target = os.path.join(home, "zz-at-home-target.txt")
                try:
                    with open(target, "w") as f:
                        f.write("home fixture\n")
                    tmux.send("we", text="@~/zz-at-home")
                    tmux.wait_text("we", "@zz-at-home-target.txt")
                    tmux.send("we", key="Tab")
                    accepted = "@~/zz-at-home-target.txt"
                    tmux.wait_until(
                        "we",
                        lambda ls: any(l.strip() == accepted for l in ls)
                        and tmux.cursor("we")[0] == len(accepted),
                        3,
                        "home @ file Tab accept",
                    )
                    save_artifact("UI-024-home", "we")
                finally:
                    os.remove(target)
            tmux.send("we", key="Escape")
            clear_editor()
            tmux.send("we", text="@missing.txt")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "file not found")
            text = "\n".join(tmux.capture("we"))
            check("@missing.txt: file not found" in text, f"missing @ error not shown:\n{text}")
            for l in tmux.capture("we"):
                check(visible_len(l) <= 80, f"UI-024 row wider than 80: {l!r}")
            save_artifact("UI-024", "we")
            return "@ boundary/quoted completion, Tab accept without space/menu close, missing path error"
        finally:
            try:
                os.remove(spaced)
            except OSError:
                pass

    # UI-025 input modes, setup hint, and footer model state
    def ui025():
        # Configured workspace: /models add must visibly switch the editor frame.
        start_we()
        tmux.send("we", text="/models add")
        tmux.send("we", key="Enter")
        lines = tmux.wait_until("we", lambda ls: any("Provider name [local]:" in l for l in ls), 3, "inline wizard prompt")
        rule = next((l for l in lines[18:22] if "Setup wizard 1/16 · provider · Enter=ok, Esc=cancel" in l), "")
        check(rule != "", f"wizard mode indicator missing from top rule:\n" + "\n".join(lines[17:22]))
        editor = next((l for l in lines[18:22] if "Provider name [local]:" in l), "")
        check(editor.strip().startswith("Provider name [local]:"), f"wizard prompt not in editor line: {editor!r}")
        tmux.send("we", text="opencode-go")
        lines = tmux.wait_until("we", lambda ls: any("Provider name [local]: opencode-go" in l for l in ls), 2, "inline wizard input")
        for l in lines:
            check(visible_len(l) <= 80, f"UI-025 wizard row wider than 80: {l!r}")
        tmux.send("we", key="Enter")
        lines = tmux.wait_until("we", lambda ls: any("Provider name [local]: opencode-go" in l for l in ls[:20]), 2, "answered value echoed above")
        lines = tmux.wait_until("we", lambda ls: any("API (anthropic|openai|google|ollama) [ollama]:" in l for l in ls[18:22]), 2, "inline API prompt")
        rule = next((l for l in lines[18:22] if "Setup wizard 2/16 · api · Enter=ok, Esc=cancel, Tab=complete" in l), "")
        check(rule != "", f"API Tab hint missing from top rule:\n" + "\n".join(lines[17:22]))
        tmux.send("we", text="anthropic")
        tmux.send("we", key="Tab")
        tmux.wait_until("we", lambda ls: any("API (anthropic|openai|google|ollama) [ollama]: anthropic-messages" in l for l in ls[18:22]), 2, "Tab completion anthropic")
        tmux.send("we", key="Escape")
        tmux.wait_text("we", "wizard cancelled")
        tmux.wait_gone("we", "Setup wizard")
        save_artifact("UI-025", "we")

        # Unconfigured agent dir: warn + hints only, no auto-start, footer model.
        # Project resources exist, but trust must not be mixed into LLM setup.
        empty_agent = os.path.join(work, "agent_empty")
        os.makedirs(empty_agent, exist_ok=True)
        agents_md = os.path.join(ws, "AGENTS.md")
        with open(agents_md, "w") as f:
            f.write("project rules\n")
        if tmux.has_session("we"):
            tmux.kill_session("we")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(empty_agent)} "
            f"ANTHROPIC_API_KEY= TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session("we", cmd, ws, 80, 24)
        try:
            tmux.wait_text("we", "warning: LLM is not configured.", 8)
            lines = tmux.wait_until(
                "we",
                lambda ls: any("Type /models to start, or /help" in l for l in ls),
                3,
                "setup hint",
            )
            text = "\n".join(lines)
            check("TUI: /models" in text and "CLI: we models add" in text,
                  f"setup hint incomplete:\n{text}")
            check("Type /models to start, or /help" in text, f"setup hint start line missing:\n{text}")
            check("Provider name [local]:" not in text, "missing setup auto-started the wizard")
            check("Trust this project?" not in text and "Project resources found" not in text,
                  f"trust prompt mixed into LLM setup:\n{text}")
            footer_text = "\n".join(lines[-2:])
            check("not configured" in footer_text and "model:" not in footer_text, f"footer must not show a model before setup:\n{footer_text}")
            check("opencode/" not in footer_text and "deepseek/" not in footer_text,
                  f"footer leaked built-in model:\n{footer_text}")
            tmux.send("we", text="/models add")
            tmux.send("we", key="Enter")
            lines = tmux.wait_until("we", lambda ls: any("Provider name [local]:" in l for l in ls), 3, "manual inline wizard prompt")
            rule = next((l for l in lines[18:22] if "Setup wizard 1/16 · provider · Enter=ok, Esc=cancel" in l), "")
            check(rule != "", f"manual /models add indicator missing:\n" + "\n".join(lines[17:22]))
            tmux.send("we", key="Escape")
            tmux.wait_text("we", "wizard cancelled")
            return "LLM setup first without trust mixing, no auto-start, not configured, inline /models add wizard"
        finally:
            try:
                os.remove(agents_md)
            except OSError:
                pass

    # UI-031 input echo and spinner stay live during a sustained stream burst
    def ui031():
        mock = MockBurstStreamLLM()
        try:
            busy_agent = os.path.join(work, "agent_busy")
            os.makedirs(busy_agent, exist_ok=True)
            with open(os.path.join(busy_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: chat\ntheme: dark\n")
            with open(os.path.join(busy_agent, "models.yaml"), "w") as f:
                f.write(f"default-model: mock/m1\nproviders:\n  mock:\n    api: openai-completions\n    base-url: http://127.0.0.1:{mock.port()}/v1\n    models:\n      m1: {{}}\n")
            if tmux.has_session("webusy"):
                tmux.kill_session("webusy")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(busy_agent)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("webusy", cmd, ws, 80, 24)
            tmux.wait_text("webusy", "sess:", 6)
            tmux.send("webusy", text="stream load")
            tmux.send("webusy", key="Enter")
            tmux.wait_until("webusy", lambda ls: any("Working" in l for l in ls), 4, "Working during burst stream")
            t0 = time.time()
            tmux.send("webusy", text="TYPED")
            glyphs = {}
            echo_at = None
            screen = ""
            deadline = t0 + 1.0
            while time.time() < deadline:
                lines = tmux.capture("webusy")
                screen = "\n".join(lines)
                wl = next((l for l in lines if "Working" in l), "")
                if wl:
                    glyph = wl.strip().split(" ")[0]
                    glyphs.setdefault(glyph, round(time.time() - t0, 2))
                if echo_at is None and "TYPED" in screen:
                    echo_at = time.time() - t0
                if echo_at is not None and len(glyphs) >= 3 and time.time() - t0 >= 0.5:
                    break
                time.sleep(0.02)
            check(echo_at is not None, f"input echo during stream delayed >1s; screen:\n{screen}")
            check(echo_at <= 0.5, f"input echo during stream took {echo_at:.2f}s (>0.5s)")
            check(len(glyphs) >= 3, f"Working spinner froze during continuous stream: glyphs={glyphs}")
            check(all(visible_len(l) <= 80 for l in tmux.capture("webusy")), "UI-031 row wider than 80")
            save_artifact("UI-031", "webusy")
            tmux.send("webusy", key="Escape")
            tmux.kill_session("webusy")
            return f"echo {echo_at*1000:.0f}ms during burst stream; spinner frames={len(glyphs)}"
        finally:
            mock.close()
            if tmux.has_session("webusy"):
                tmux.kill_session("webusy")

    # UI-032 usage-limit auto-continue waits for reset and retries with status
    def ui032():
        mock = MockUsageLimitLLM()
        try:
            limit_agent = os.path.join(work, "agent_usage_limit")
            os.makedirs(limit_agent, exist_ok=True)
            sessions_dir = os.path.join(work, "sessions_usage_limit")
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(limit_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: chat\ntheme: dark\nauto-continue-at-usage-limit: true\n")
            with open(os.path.join(limit_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("weusage"):
                tmux.kill_session("weusage")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(limit_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("weusage", cmd, ws, 80, 24)
            tmux.wait_text("weusage", "sess:", 8)
            tmux.send("weusage", text="long task")
            tmux.send("weusage", key="Enter")
            retrying = tmux.wait_until(
                "weusage",
                lambda ls: any("Retrying (" in l for l in ls),
                4,
                "retry status during usage-limit recovery",
            )
            check(any("Retrying (" in l for l in retrying), "retry status missing during usage-limit wait")
            tmux.wait_text("weusage", "resumed-after-usage-limit", 12)
            lines = tmux.capture("weusage")
            text = "\n".join(lines)
            check("error:" not in text, "auto-continue must not show an error")
            check(mock.count >= 4, f"usage-limit requests={mock.count}, want >=4 (transient retries + reset retry)")
            check(all(visible_len(l) <= 80 for l in lines), "UI-032 row wider than 80")
            save_artifact("UI-032", "weusage")
            tmux.kill_session("weusage")
            return f"usage-limit waited and resumed after {mock.count} requests with Retrying status"
        finally:
            mock.close()
            if tmux.has_session("weusage"):
                tmux.kill_session("weusage")

    # UI-033 themed hotkey highlighting in trust prompt and approval menu
    def ui033():
        mock = MockToolFinalLLM(tool="read", resource="README.md")
        try:
            hot_ws = os.path.join(work, "ws-hotkeys")
            os.makedirs(hot_ws, exist_ok=True)
            with open(os.path.join(hot_ws, "AGENTS.md"), "w") as f:
                f.write("project rules\n")
            with open(os.path.join(hot_ws, "README.md"), "w") as f:
                f.write("readme\n")
            hot_agent = os.path.join(work, "agent_hotkeys")
            os.makedirs(hot_agent, exist_ok=True)
            with open(os.path.join(hot_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: chat\ntheme: dark\n")
            with open(os.path.join(hot_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("wehotkeys"):
                tmux.kill_session("wehotkeys")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(hot_agent)} "
                f"MOCK_KEY=test-key TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("wehotkeys", cmd, hot_ws, 80, 24)
            try:
                tmux.wait_until(
                    "wehotkeys",
                    lambda ls: any("Trust project · type y or n" in l for l in ls),
                    6,
                    "trust prompt for hotkey highlight",
                )
                prompt_ansi = "\n".join(tmux.capture("wehotkeys", ansi=True))
                check("38;5;78" in prompt_ansi and "38;5;203" in prompt_ansi,
                      f"trust prompt y/n not highlighted with theme colors: {prompt_ansi!r}")
                tmux.send("wehotkeys", text="y")
                tmux.send("wehotkeys", key="Enter")
                tmux.wait_text("wehotkeys", "trust: trusted ")
                tmux.send("wehotkeys", text="Hi")
                tmux.send("wehotkeys", key="Enter")
                lines = tmux.wait_until(
                    "wehotkeys",
                    lambda ls: any("access: r=read-only" in l for l in ls),
                    6,
                    "approval access menu",
                )
                access_ansi = tmux.capture("wehotkeys", ansi=True)
                access_line = next((l for l in access_ansi if "access: r=read-only" in strip_ansi(l)), "")
                for key in ("r", "w"):
                    check(f"\x1b[38;5;214m{key}\x1b[0m" in access_line,
                          f"approval access key {key!r} not highlighted with theme accent: {access_line!r}")
                keys_line = next((l for l in access_ansi if "keys: d=deny" in strip_ansi(l)), "")
                for key in ("d", "?"):
                    check(f"\x1b[38;5;214m{key}\x1b[0m" in keys_line,
                          f"approval access key {key!r} not highlighted with theme accent: {keys_line!r}")
                tmux.send("wehotkeys", text="w")
                lines = tmux.wait_until(
                    "wehotkeys",
                    lambda ls: any("scope: 1=once" in l for l in ls),
                    6,
                    "approval scope menu",
                )
                scope_ansi = tmux.capture("wehotkeys", ansi=True)
                scope_line = next((l for l in scope_ansi if "scope: 1=once" in strip_ansi(l)), "")
                for key in ("1", "2", "3", "4"):
                    check(f"\x1b[38;5;214m{key}\x1b[0m" in scope_line,
                          f"approval scope key {key!r} not highlighted with theme accent: {scope_line!r}")
                keys_line = next((l for l in scope_ansi if "keys: Esc=" in strip_ansi(l)), "")
                for key in ("Esc", "d", "?"):
                    check(f"\x1b[38;5;214m{key}\x1b[0m" in keys_line,
                          f"approval scope key {key!r} not highlighted with theme accent: {keys_line!r}")
                check(all(visible_len(l) <= 80 for l in lines), "UI-033 row wider than 80")
                save_artifact("UI-033", "wehotkeys")
                tmux.send("wehotkeys", text="d")
                tmux.wait_text("wehotkeys", "denied: read")
                return "hotkeys highlighted in trust prompt and approval menu (r/w/1..4/d/Esc/?) with theme colors"
            finally:
                tmux.kill_session("wehotkeys")
        finally:
            mock.close()

    # UI-034 Working status shows output tokens/sec sliding-window rate
    def ui034():
        mock = MockBurstStreamLLM(duration=2.0)
        try:
            tps_agent = os.path.join(work, "agent_tps")
            os.makedirs(tps_agent, exist_ok=True)
            with open(os.path.join(tps_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: chat\ntheme: dark\ntps-window-seconds: 5\n")
            with open(os.path.join(tps_agent, "models.yaml"), "w") as f:
                f.write(f"default-model: mock/m1\nproviders:\n  mock:\n    api: openai-completions\n    base-url: http://127.0.0.1:{mock.port()}/v1\n    models:\n      m1: {{}}\n")
            if tmux.has_session("wetps"):
                tmux.kill_session("wetps")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(tps_agent)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("wetps", cmd, ws, 80, 24)
            tmux.wait_text("wetps", "sess:", 6)
            tmux.send("wetps", text="rate check")
            tmux.send("wetps", key="Enter")

            def has_rate(lines):
                status = "\n".join(l for l in lines if "Working" in l)
                return bool(re.search(r"[0-9]+\.[0-9]tok/s", status))

            lines = tmux.wait_until("wetps", has_rate, 5, "Working tok/s indicator")
            status = "\n".join(l for l in lines if "Working" in l)
            m = re.search(r"[0-9]+\.[0-9]tok/s", status)
            check(m is not None, f"tok/s missing from Working status: {status!r}")
            check(status.find("Working") < status.find("tok/s") < status.find("↑"),
                  f"tok/s not between Working and ↑ tokens: {status!r}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-034 row wider than 80")
            save_artifact("UI-034", "wetps")
            return f"Working status shows {m.group(0)} between Working and ↑ tokens"
        finally:
            mock.close()
            if tmux.has_session("wetps"):
                tmux.kill_session("wetps")

    # UI-035 tool entries stay before the final assistant answer
    def ui035():
        mock = MockToolFinalLLM()
        try:
            order_agent = os.path.join(work, "agent_order")
            os.makedirs(order_agent, exist_ok=True)
            sessions_dir = os.path.join(work, "sessions_order")
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(order_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\n")
            with open(os.path.join(order_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("weorder"):
                tmux.kill_session("weorder")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(order_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("weorder", cmd, ws, 80, 24)
            tmux.wait_text("weorder", "sess:", 8)
            tmux.send("weorder", text="Hi")
            tmux.send("weorder", key="Enter")
            tmux.wait_text("weorder", "FINAL-AFTER-TOOLS", 10)
            lines = tmux.capture("weorder")
            text = "\n".join(lines)
            markers = ["You:", "Hi", "Intermediate:", "[tool] bash", "Assistant:", "FINAL-AFTER-TOOLS"]
            idx = []
            for marker in markers:
                pos = text.find(marker)
                check(pos >= 0, f"UI-035 transcript missing {marker!r}:\n{text}")
                idx.append(pos)
            check(idx == sorted(idx) and len(set(idx)) == len(idx),
                  f"UI-035 markers out of order {list(zip(markers, idx))}:\n{text}")
            reqs = mock.request_bodies()
            check(len(reqs) == 2, f"UI-035 mock requests={len(reqs)}, want 2")
            check(all(visible_len(l) <= 80 for l in lines), "UI-035 row wider than 80")
            save_artifact("UI-035", "weorder")
            return "transcript order You -> Intermediate tool -> Assistant final"
        finally:
            mock.close()
            if tmux.has_session("weorder"):
                tmux.kill_session("weorder")

    # UI-036 /models add provider step: explicit selection and unique prefix
    def ui036():
        prov_agent = os.path.join(work, "agent_wizard_providers")
        os.makedirs(prov_agent, exist_ok=True)
        with open(os.path.join(prov_agent, "models.yaml"), "w") as f:
            f.write(
                "default-model: opencode-go/deepseek-v4.1-flash\n"
                "providers:\n"
                "  opencode-go:\n"
                "    api: anthropic-messages\n"
                "    base-url: https://opencode.ai/inference/go/anthropic\n"
                "    models:\n"
                "      deepseek-v4.1-flash: {}\n"
                "  bigpc-q4:\n"
                "    api: openai-completions\n"
                "    base-url: http://127.0.0.1:18020/v1\n"
                "    models:\n"
                "      qwen4-35b-a3b: {}\n"
                "  backpc-q4:\n"
                "    api: openai-completions\n"
                "    base-url: http://127.0.0.1:18030/v1\n"
                "    models:\n"
                "      qwen4-35b-a3b: {}\n"
            )
        if tmux.has_session("weprov"):
            tmux.kill_session("weprov")
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(prov_agent)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("weprov", cmd, ws, 80, 24)
            tmux.wait_text("weprov", "sess:", 8)
            tmux.send("weprov", text="/models add")
            tmux.send("weprov", key="Enter")
            lines = tmux.wait_until(
                "weprov", lambda ls: any("Provider name [opencode-go]:" in l for l in ls), 3,
                "provider wizard prompt")
            rule = next((l for l in lines[18:22] if
                         "Setup wizard 1/16 · provider · Enter=ok, Esc=cancel, Tab=complete" in l), "")
            check(rule != "", "UI-036 provider Tab hint missing from top rule:\n" + "\n".join(lines[17:22]))
            prompt = "Provider name [opencode-go]:"
            for key in ("Tab", "Tab", "BTab"):
                tmux.send("weprov", key=key)
                time.sleep(0.1)
                lines = tmux.capture("weprov")
                check(any(l.strip() == prompt for l in lines), f"{key} chose a provider: {lines[17:22]}")
                check(all(visible_len(l) <= 80 for l in lines), "UI-036 row wider than 80")
            tmux.send("weprov", key="Down")
            tmux.send("weprov", key="Tab")
            tmux.wait_text("weprov", prompt + " bigpc-q4")
            tmux.send("weprov", key="C-u")
            tmux.send("weprov", text="ba")
            tmux.send("weprov", key="Tab")
            lines = tmux.wait_until("weprov", lambda ls: any(l.strip() == prompt + " backpc-q4" for l in ls),
                                    2, "unique provider prefix")
            check(all(visible_len(l) <= 80 for l in lines), "UI-036 row wider than 80")
            save_artifact("UI-036", "weprov")
            tmux.send("weprov", key="Escape")
            tmux.wait_text("weprov", "wizard cancelled")
            return "provider Tab leaves ambiguous input alone and accepts arrow selection (/models add)"
        finally:
            if tmux.has_session("weprov"):
                tmux.kill_session("weprov")

    # UI-037 speaker labels and answer background span the full row
    def ui037():
        mock = MockToolFinalLLM()
        try:
            style_agent = os.path.join(work, "agent_style")
            os.makedirs(style_agent, exist_ok=True)
            sessions_dir = os.path.join(work, "sessions_style")
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(style_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\n")
            with open(os.path.join(style_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("westyle"):
                tmux.kill_session("westyle")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(style_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("westyle", cmd, ws, 80, 24)
            tmux.wait_text("westyle", "sess:", 8)
            tmux.send("westyle", text="Hi")
            tmux.send("westyle", key="Enter")
            tmux.wait_text("westyle", "FINAL-AFTER-TOOLS", 10)
            plain = tmux.capture("westyle")
            ansi = tmux.capture("westyle", ansi=True)

            def find_line(needle):
                for raw in ansi:
                    if needle in strip_ansi(raw):
                        return raw
                raise CheckFail(f"UI-037 line with {needle!r} missing:\n" + "\n".join(strip_ansi(x) for x in ansi))

            you_line = find_line("You:")
            check("38;5;45" in you_line and "48;5;236" in you_line and "\x1b[1m" in you_line,
                  f"UI-037 You label is not bright cyan on background: {you_line!r}")
            check(re.search(r"You: +\x1b\[0m", you_line) is not None and you_line.rstrip().endswith(("┃", "│")),
                  f"UI-037 You label background does not cover the full row: {you_line!r}")
            you_tail = you_line.split("You:", 1)[1]
            check("48;5;236" in you_tail and any(g in you_tail for g in ("┃", "│")),
                  f"UI-037 You scrollbar cell lost row background: {you_line!r}")
            intermediate_line = find_line("Intermediate:")
            check("38;5;244" in intermediate_line and "\x1b[1m" not in intermediate_line and "48;5;" not in intermediate_line,
                  f"UI-037 Intermediate line is not muted/low-contrast: {intermediate_line!r}")
            assistant_line = find_line("Assistant:")
            check("38;5;45" in assistant_line and "48;5;235" in assistant_line and "\x1b[1m" in assistant_line,
                  f"UI-037 Assistant label does not match bright speaker style: {assistant_line!r}")
            check(re.search(r"Assistant: +\x1b\[0m", assistant_line) is not None,
                  f"UI-037 Assistant label background does not extend past label: {assistant_line!r}")
            assistant_tail = assistant_line.split("Assistant:", 1)[1]
            check("48;5;235" in assistant_tail and any(g in assistant_tail for g in ("┃", "│")),
                  f"UI-037 Assistant scrollbar cell lost row background: {assistant_line!r}")
            answer_line = find_line("FINAL-AFTER-TOOLS")
            check("38;5;252" in answer_line and "48;5;235" in answer_line and "\x1b[1m" not in answer_line,
                  f"UI-037 answer text must be normal contrast, not bold: {answer_line!r}")
            answer_tail = answer_line.split("FINAL-AFTER-TOOLS", 1)[1]
            check(" " * 10 in answer_tail and any(g in answer_tail for g in ("┃", "│")) and re.search(r"\x1b\[(?:0|49)m", answer_tail) is None,
                  f"UI-037 answer background does not cover trailing spaces to the row end: {answer_line!r}")
            check(all(visible_len(l) <= 80 for l in plain), "UI-037 row wider than 80")
            save_artifact("UI-037", "westyle")
            return "speaker labels bright; intermediate muted; answer normal; background covers full row"
        finally:
            mock.close()
            if tmux.has_session("westyle"):
                tmux.kill_session("westyle")

    # UI-038 library slog diagnostics do not flash over the TUI layout
    def ui038():
        wiz_agent = os.path.join(work, "agent_wiz_log")
        os.makedirs(wiz_agent, exist_ok=True)
        with open(os.path.join(wiz_agent, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\n"
                "providers:\n"
                "  local:\n"
                "    api: ollama\n"
                "    base-url: http://127.0.0.1:1\n"
                "    models:\n"
                "      m: {}\n"
            )
        if tmux.has_session("wewizlog"):
            tmux.kill_session("wewizlog")
        try:
            # yconf emits the migration diagnostic at debug level.
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(wiz_agent)} "
                f"WE_LOG_LEVEL=debug TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("wewizlog", cmd, ws, 80, 24)
            tmux.wait_text("wewizlog", "sess:", 8)
            tmux.send("wewizlog", text="/models add")
            tmux.send("wewizlog", key="Enter")
            tmux.wait_text("wewizlog", "Provider name [local]:", 3)
            steps = [
                ("newp", "API ("),
                ("", "Base URL ["),
                ("http://127.0.0.1:1", "Provider proxy"),
                ("", "Provider TLS insecure"),
                ("", "Model id"),
                ("m1", "Model proxy"),
                ("", "Model TLS insecure"),
                ("", "Model name"),
                ("", "Context window"),
                ("", "Max output tokens"),
                ("", "Thinking ("),
                ("", "Tools ("),
                ("", "API key"),
                ("", "Pricing ("),
                ("", "Save and set default"),
            ]
            for text, needle in steps:
                if text:
                    tmux.send("wewizlog", text=text)
                tmux.send("wewizlog", key="Enter")
                tmux.wait_text("wewizlog", needle, 4)
            tmux.send("wewizlog", key="Enter")
            lines = tmux.wait_until(
                "wewizlog",
                lambda ls: any("wizard saved: provider=newp api=ollama model=m1" in l for l in ls),
                5, "wizard saved transcript line")
            text = "\n".join(lines)
            check("config file updated" in "\n".join(lines[:19]),
                  f"UI-038 library diagnostic missing from transcript:\n{text}")
            for marker in ("config file updated", "fileName=", "changed=", "level=INFO"):
                check(marker not in "\n".join(lines[19:]),
                      f"UI-038 library log leaked outside transcript ({marker}):\n{text}")
            check("wizard saved: provider=newp api=ollama model=m1" in text,
                  f"UI-038 wizard result missing from transcript:\n{text}")
            rules = rule_rows(lines, 80)
            check(rules == [19, 21], f"UI-038 layout rules at rows {rules}, want [19, 21]")
            check(lines[22].startswith(ws + " ") and "newp/m1" in lines[22] and "model:" not in lines[22], f"UI-038 footer line 1 = {lines[22]!r}")
            check(lines[23].startswith("sess:"), f"UI-038 footer line 2 = {lines[23]!r}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-038 row wider than 80")
            time.sleep(0.3)
            lines2 = tmux.capture("wewizlog")
            check(any("wizard saved: provider=newp api=ollama model=m1" in l for l in lines2),
                  "UI-038 wizard result disappeared from transcript")
            save_artifact("UI-038", "wewizlog")
            return "no library log flash; /models add wizard result persists; layout rules/footer intact"
        finally:
            if tmux.has_session("wewizlog"):
                tmux.kill_session("wewizlog")

    # UI-039 light theme paints a light background so input text stays readable
    def ui039():
        light_agent = os.path.join(work, "agent_light")
        os.makedirs(light_agent, exist_ok=True)
        with open(os.path.join(light_agent, "config.yaml"), "w") as f:
            f.write("permission-mode: chat\ntheme: light\n")
        with open(os.path.join(light_agent, "models.yaml"), "w") as f:
            f.write("default-model: local/m\nproviders:\n  local:\n    api: ollama\n    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n")
        if tmux.has_session("welight"):
            tmux.kill_session("welight")
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(light_agent)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("welight", cmd, ws, 80, 24)
            tmux.wait_text("welight", "sess:", 8)
            tmux.send("welight", text="VisibleInput")
            tmux.wait_text("welight", "VisibleInput", 3)
            ansi = tmux.capture("welight", ansi=True)
            plain = tmux.capture("welight")
            line = next((l for l in ansi if "VisibleInput" in strip_ansi(l)), "")
            check("38;5;235" in line and "48;5;255" in line,
                  f"UI-039 light input lacks dark-on-light SGR: {line!r}")
            check(any("48;5;255" in l for l in ansi if "VisibleInput" not in strip_ansi(l)),
                  "UI-039 light background not applied to other rows")
            check(any("38;5;235" in l and "VisibleInput" in strip_ansi(l) for l in ansi),
                  "UI-039 input text foreground missing")
            check(all(visible_len(l) <= 80 for l in plain), "UI-039 row wider than 80")
            save_artifact("UI-039", "welight")
            return "light theme paints full-row background; input text visible (dark on light)"
        finally:
            if tmux.has_session("welight"):
                tmux.kill_session("welight")

    # UI-040 busy footer keeps the cumulative session cost on the second line
    def ui040():
        mock = MockBurstStreamLLM(duration=2.0)
        try:
            cost_agent = os.path.join(work, "agent_cost")
            os.makedirs(cost_agent, exist_ok=True)
            with open(os.path.join(cost_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: chat\ntheme: dark\n")
            with open(os.path.join(cost_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: openai-completions\n"
                    f"    base-url: http://127.0.0.1:{mock.port()}/v1\n"
                    f"    models:\n      m1:\n"
                    f"        input-cost: 0.30\n"
                    f"        output-cost: 1.20\n"
                    f"        currency: USD\n"
                )
            if tmux.has_session("wecost"):
                tmux.kill_session("wecost")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(cost_agent)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("wecost", cmd, short_ws, 80, 24)
            tmux.wait_text("wecost", "sess:", 6)
            tmux.send("wecost", text="cost check")
            tmux.send("wecost", key="Enter")
            lines = tmux.wait_until(
                "wecost",
                lambda ls: any("Working" in l for l in ls)
                and any("Working" in l and re.search(r"\$[0-9]+\.[0-9]{4}", l) for l in ls),
                5,
                "Working status with session cost on footer line 2",
            )
            status_line = next(l for l in lines if "Working" in l)
            model_line = next(l for l in lines if "mock/m1" in l)
            check(model_line.startswith("~/w "), f"UI-040 model line is not footer line 1: {model_line!r}")
            check("$" not in model_line and "cost:" not in model_line, f"UI-040 line 1 must not carry the cost: {model_line!r}")
            m = re.search(r"\$[0-9]+\.[0-9]{4}", status_line)
            check(m is not None, f"UI-040 Working line has no cost value: {status_line!r}")
            check(status_line.find("$") < status_line.find("[Esc abort]") if "[Esc abort]" in status_line else True,
                  f"UI-040 cost must precede [Esc abort]: {status_line!r}")
            check("cost:" not in status_line, f"UI-040 Working line still uses the cost: label: {status_line!r}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-040 row wider than 80")
            save_artifact("UI-040", "wecost")
            tmux.send("wecost", key="Escape")
            return "Working footer line 2 shows the live cumulative session cost"
        finally:
            mock.close()
            if tmux.has_session("wecost"):
                tmux.kill_session("wecost")

    # UI-041 editor Up/Down moves across soft-wrapped visual rows (pi parity)
    def ui041():
        if not pi_path:
            return "SKIP (pi not found in PATH)"
        pihome = os.path.join(work, "pi041-home")
        piagent = os.path.join(pihome, ".pi", "agent")
        os.makedirs(piagent, exist_ok=True)
        if tmux.has_session("pi041"):
            tmux.kill_session("pi041")
        xdg_data = os.environ.get("XDG_DATA_HOME") or os.path.join(os.path.expanduser("~"), ".local", "share")
        cmd = (
            f"env HOME={shlex.quote(pihome)} PI_CODING_AGENT_DIR={shlex.quote(piagent)} "
            f"XDG_DATA_HOME={shlex.quote(xdg_data)} "
            f"PI_OFFLINE=1 PI_SKIP_VERSION_CHECK=1 TERM=xterm-256color LANG=C.UTF-8 {shlex.quote(pi_path)}"
        )
        tmux.new_session("pi041", cmd, ws, 80, 24)
        tmux.wait_until("pi041", lambda ls: len(rule_rows(ls, 80)) >= 2, 10, "pi041 startup rules")
        start_we()

        def run_sequence(name):
            tmux.send(name, text="A" * 100)
            tmux.wait_until(
                name,
                lambda ls: len(ls) > 20
                and tmux.cursor(name)[1] == 20
                and tmux.cursor(name)[0] > 0
                and ls[19].strip().startswith("A")
                and ls[20].strip().startswith("A")
                and ls[19].strip().count("A") + ls[20].strip().count("A") == 100,
                4,
                f"{name} soft-wrap cursor on second editor row",
            )
            lines = tmux.capture(name)
            check(lines[19].strip().startswith("A") and lines[20].strip().startswith("A"),
                  f"{name} 100 chars did not soft-wrap into two editor rows: {lines[19]!r}/{lines[20]!r}")
            steps = [("typed", tmux.cursor(name))]
            for key in ("Up", "Up", "Up", "Down", "Down", "Down"):
                tmux.send(name, key=key)
                time.sleep(0.25)
                steps.append((key, tmux.cursor(name)))
            return steps

        def shape(steps, x0):
            return [(key, (y, "zero" if x == 0 else ("x0" if x == x0 else x))) for key, (x, y) in steps]

        pi_steps = run_sequence("pi041")
        we_steps = run_sequence("we")
        x0_pi = pi_steps[0][1][0]
        x0_we = we_steps[0][1][0]
        want = [
            ("typed", (20, "x0")),
            ("Up", (19, "x0")),
            ("Up", (19, "zero")),
            ("Up", (19, "zero")),
            ("Down", (20, "zero")),
            ("Down", (20, "x0")),
            ("Down", (20, "x0")),
        ]
        check(shape(pi_steps, x0_pi) == want, f"pi soft-wrap Up/Down shape = {shape(pi_steps, x0_pi)}")
        check(shape(we_steps, x0_we) == want, f"we soft-wrap Up/Down shape = {shape(we_steps, x0_we)}")
        check(shape(we_steps, x0_we) == shape(pi_steps, x0_pi),
              f"we soft-wrap Up/Down differs from pi: we={we_steps} pi={pi_steps}")
        save_artifact("UI-041", "we")
        tmux.kill_session("pi041")
        return "Up/Down move across soft-wrapped visual rows like pi (line start/end at edges, history untouched)"

    # UI-042 Ctrl+J inserts a visible newline row (pi parity)
    def ui042():
        if not pi_path:
            return "SKIP (pi not found in PATH)"
        pihome = os.path.join(work, "pi042-home")
        piagent = os.path.join(pihome, ".pi", "agent")
        os.makedirs(piagent, exist_ok=True)
        if tmux.has_session("pi042"):
            tmux.kill_session("pi042")
        xdg_data = os.environ.get("XDG_DATA_HOME") or os.path.join(os.path.expanduser("~"), ".local", "share")
        cmd = (
            f"env HOME={shlex.quote(pihome)} PI_CODING_AGENT_DIR={shlex.quote(piagent)} "
            f"XDG_DATA_HOME={shlex.quote(xdg_data)} "
            f"PI_OFFLINE=1 PI_SKIP_VERSION_CHECK=1 TERM=xterm-256color LANG=C.UTF-8 {shlex.quote(pi_path)}"
        )
        tmux.new_session("pi042", cmd, ws, 80, 24)
        tmux.wait_until("pi042", lambda ls: len(rule_rows(ls, 80)) >= 2, 10, "pi042 startup rules")
        start_we()

        def run_newline(name):
            tmux.send(name, text="hello")
            tmux.send(name, key="C-j")
            tmux.wait_until(name, lambda ls: ls[20].strip() == "" and ls[19].strip() == "hello", 3,
                            f"{name} Ctrl+J empty second editor row")
            lines = tmux.capture(name)
            rules = rule_rows(lines, 80)
            check(rules == [18, 21], f"{name} Ctrl+J editor rules = {rules}, want [18, 21]")
            cursor_after_newline = tmux.cursor(name)
            check(cursor_after_newline == (0, 20),
                  f"{name} cursor after Ctrl+J = {cursor_after_newline}, want (0, 20)")
            tmux.send(name, text="world")
            tmux.wait_until(name, lambda ls: ls[20].strip() == "world", 3, f"{name} typing on second row")
            lines = tmux.capture(name)
            check(lines[19].strip() == "hello" and lines[20].strip() == "world",
                  f"{name} second row text = {lines[19]!r}/{lines[20]!r}")
            cursor_after_world = tmux.cursor(name)
            check(cursor_after_world == (5, 20),
                  f"{name} cursor after second row text = {cursor_after_world}, want (5, 20)")
            return cursor_after_newline, cursor_after_world

        pi_res = run_newline("pi042")
        we_res = run_newline("we")
        check(pi_res == we_res, f"Ctrl+J newline differs from pi: we={we_res} pi={pi_res}")
        save_artifact("UI-042", "we")
        tmux.kill_session("pi042")
        return "Ctrl+J inserts a visible empty visual row and cursor moves to it (row 20), like pi"

    # UI-043 unified /config tree navigation (implicit config branch), value
    # TAB cycle, removed config token hint, and config-branch redaction status/preview
    def ui043():
        tree_agent = os.path.join(work, "agent_cfg_tree")
        os.makedirs(tree_agent, exist_ok=True)
        with open(os.path.join(tree_agent, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\n"
                "providers:\n"
                "  local:\n"
                "    api: ollama\n"
                "    base-url: http://127.0.0.1:1\n"
                "    models:\n"
                "      m: {}\n"
            )
        cfg_path = os.path.join(tree_agent, "config.yaml")
        if tmux.has_session("we"):
            tmux.kill_session("we")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(tree_agent)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session("we", cmd, ws, 80, 24)
        tmux.wait_text("we", "sess:", 8)
        tmux.wait_text("we", "sess:", 8)
        try:
            tmux.send("we", text="/config")
            tmux.send("we", key="Enter")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration (config) (1/67)" in l for l in ls),
                3,
                "bare /config opens the implicit config branch tree",
            )
            text = "\n".join(lines)
            for item in ("1) config:show", "2) config:validate", "3) config:reload",
                         "4) config:theme", "10) config:tps-window-seconds"):
                check(item in text, f"config branch tree missing {item!r}:\n{text}")
            for old in ("1) config ", "2) models", "7) auth"):
                check(old not in text, f"removed config root branch list still shown {old!r}:\n{text}")
            check("TAB/Shift+Tab cycle, Enter open, Esc back" in text,
                  "config tree navigation hint missing")

            tmux.send("we", key="Tab")
            tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration (config) (1/67)" in l for l in ls)
                and any(l.strip().startswith("→ 1) config:show") for l in ls),
                2,
                "config branch TAB selects first child",
            )
            tmux.send("we", key="Tab")
            tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration (config) (2/67)" in l for l in ls)
                and any(l.strip().startswith("→ 2) config:validate") for l in ls),
                2,
                "config branch TAB selects second child",
            )
            tmux.send("we", key="BTab")
            tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration (config) (1/67)" in l for l in ls)
                and any(l.strip().startswith("→ 1) config:show") for l in ls),
                2,
                "config branch Shift+Tab selects first child",
            )
            tmux.send("we", key="BTab")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration (config) (67/67)" in l for l in ls)
                and any(l.strip().startswith("→ 67) config:limits") for l in ls),
                2,
                "config branch Shift+Tab wraps to limits",
            )
            tmux.send("we", key="Tab")
            tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration (config) (1/67)" in l for l in ls)
                and any(l.strip().startswith("→ 1) config:show") for l in ls),
                2,
                "config branch TAB wraps to first child",
            )

            for _ in range(3):
                tmux.send("we", key="Tab")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration (config) (4/67)" in l for l in ls)
                and any(l.strip().startswith("→ 4) config:theme") for l in ls),
                2,
                "config branch TAB to theme",
            )
            tmux.send("we", key="Enter")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration / Theme (config:theme)" in l for l in ls)
                and any("value> dark" in l for l in ls),
                2,
                "theme edit view",
            )
            check(any("TUI color theme" in l for l in lines), "theme description missing")
            check(any(l.strip().startswith("→ 3) dark") for l in lines), "current theme marker missing")

            tmux.send("we", key="Tab")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration / Theme (config:theme) (4/14)" in l for l in ls)
                and any("value> dracula" in l for l in ls),
                2,
                "theme TAB cycles value",
            )
            tmux.send("we", key="BTab")
            tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration / Theme (config:theme) (3/14)" in l for l in ls)
                and any("value> dark" in l for l in ls),
                2,
                "theme Shift+Tab cycles back",
            )
            tmux.send("we", key="Escape")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("[config] Configuration (config)" in l for l in ls)
                and not any("value>" in l for l in ls),
                2,
                "Esc returns to config branch",
            )
            check(not any("applied:" in l for l in lines), "Esc edit wrote/applied theme:\n" + "\n".join(lines))
            check(not os.path.exists(cfg_path), "Esc tree navigation unexpectedly wrote config.yaml")
            tmux.send("we", key="Escape")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("config cancelled" in l for l in ls),
                2,
                "Esc at implicit config branch root closes tree",
            )
            check(not os.path.exists(cfg_path), "cancelled config tree wrote config.yaml")

            # The removed config branch token fails closed with the canonical hint.
            clear_editor()
            tmux.send("we", text="/config config redaction status")
            tmux.send("we", key="Enter")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("the config branch was removed" in l for l in ls)
                and any("ADR-0034" in l for l in ls),
                3,
                "/config config removed-token hint",
            )
            text = "\n".join(lines)
            check("redaction: enabled" not in text, f"/config config executed redaction status:\n{text}")

            # Implicit config-branch redaction operations require no config token.
            clear_editor()
            tmux.send("we", text="/redaction status")
            tmux.send("we", key="Enter")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("redaction: enabled" in l for l in ls)
                and any("style: surrogate" in l for l in ls)
                and any("markers: enabled" in l for l in ls),
                3,
                "/redaction status",
            )
            check(not os.path.exists(cfg_path), "/redaction status wrote config.yaml")
            clear_editor()
            tmux.send("we", text="/redaction preview contact user@example.com")
            tmux.send("we", key="Enter")
            lines = tmux.wait_until(
                "we",
                lambda ls: any(".invalid" in l for l in ls),
                3,
                "/redaction preview",
            )
            text = "\n".join(lines)
            check("user@example.com" not in text, f"/redaction preview leaked raw email:\n{text}")
            check("redaction: enabled" in text, "redaction status block replaced unexpectedly")
            check(not os.path.exists(cfg_path), "/redaction preview wrote config.yaml")
            check(all(visible_len(l) <= 80 for l in lines), "UI-043 row wider than 80")
            save_artifact("UI-043", "we")
            return "bare /config opens config.yaml branch (1/67); TAB/Shift+Tab cycles children and wraps; Enter theme/TAB values; Esc cancels no-write; /config config hint fails closed; /redaction status|preview mask without write"
        finally:
            if tmux.has_session("we"):
                tmux.kill_session("we")

    # UI-044 /config value completion without space/menu close and /models branch
    def ui044():
        branch_agent = os.path.join(work, "agent_cfg_branch")
        os.makedirs(branch_agent, exist_ok=True)
        with open(os.path.join(branch_agent, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\n"
                "providers:\n"
                "  local:\n"
                "    api: ollama\n"
                "    base-url: http://127.0.0.1:1\n"
                "    models:\n"
                "      m: {}\n"
            )
        cfg_path = os.path.join(branch_agent, "config.yaml")
        if tmux.has_session("we"):
            tmux.kill_session("we")
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(branch_agent)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session("we", cmd, ws, 80, 24)
        tmux.wait_text("we", "sess:", 8)
        tmux.wait_text("we", "sess:", 8)
        try:
            tmux.send("we", text="/config theme ")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("(1/14)" in l for l in ls)
                and any(l.strip().startswith("→ catppuccin") for l in ls)
                and any("/config theme" in l for l in ls),
                3,
                "/config theme value completions",
            )
            text = "\n".join(lines)
            for value in ("catppuccin", "cyberpunk", "dark"):
                check(value in text, f"theme completion value {value!r} missing:\n{text}")
            prefix = "/config theme "
            check_branch(prefix, "catppuccin", "cyberpunk", 14)
            accept_choice(prefix + "catppuccin", "catppuccin")
            tmux.send("we", key="Escape")
            lines = tmux.wait_until(
                "we",
                lambda ls: not any("(1/1)" in l for l in ls)
                and any(l.strip() == prefix + "catppuccin" for l in ls),
                2,
                "Esc dismiss value menu without clearing editor",
            )
            check(not os.path.exists(cfg_path), "Esc after value TAB wrote config.yaml")
            check(not any("applied:" in l for l in lines), "Esc after value TAB applied config")
            clear_editor()

            tmux.send("we", text="/models")
            tmux.send("we", key="Enter")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("[config] Models (models) (1/10)" in l for l in ls),
                3,
                "/models branch",
            )
            text = "\n".join(lines)
            for op in ("models:list", "models:add", "models:edit", "models:remove",
                       "models:energy", "models:calibrate", "models:default-model", "models:providers"):
                check(op in text, f"/models branch missing {op!r}:\n{text}")
            tmux.send("we", key="Tab")
            tmux.wait_until(
                "we",
                lambda ls: any("[config] Models (models) (1/10)" in l for l in ls)
                and any(l.strip().startswith("→ 1) models:list") for l in ls),
                2,
                "models branch TAB selects list",
            )
            tmux.send("we", key="Tab")
            tmux.wait_until(
                "we",
                lambda ls: any("[config] Models (models) (2/10)" in l for l in ls)
                and any(l.strip().startswith("→ 2) models:add") for l in ls),
                2,
                "models branch TAB selects add",
            )
            tmux.send("we", key="Enter")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("Setup wizard 1/16" in l for l in ls)
                and any("Provider name [local]:" in l for l in ls),
                3,
                "models:add starts wizard from branch",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-044 row wider than 80")
            save_artifact("UI-044", "we")
            tmux.send("we", key="Escape")
            tmux.wait_text("we", "wizard cancelled")
            check(not os.path.exists(cfg_path), "cancelled /models branch wrote config.yaml")

            tmux.send("we", text="/config theme")
            tmux.send("we", key="Tab")
            tmux.wait_text("we", "Enter apply, Esc cancel")
            tmux.send("we", key="Down")
            tmux.wait_text("we", "value> dracula")
            tmux.send("we", key="Escape")
            tmux.wait_until(
                "we", lambda ls: any(l.strip() == "/config theme" for l in ls)
                and not any("Enter apply, Esc cancel" in l for l in ls),
                3, "Esc restores theme draft",
            )
            check(not os.path.exists(cfg_path), "cancelled theme picker wrote config.yaml")
            tmux.send("we", key="Tab")
            tmux.send("we", key="Down")
            tmux.send("we", key="Down")
            tmux.send("we", key="Up")
            tmux.wait_text("we", "value> dracula")
            save_artifact("UI-044-theme-picker", "we")
            tmux.send("we", key="Enter")
            tmux.wait_text("we", "applied: config:theme=dracula")
            with open(cfg_path, encoding="utf-8") as f:
                check("theme: dracula" in f.read(), "selected theme was not persisted")
            save_artifact("UI-044-theme-applied", "we")
            return "theme picker Tab/arrows/Enter applies; Esc restores draft without writing; inline completion and /models unchanged"
        finally:
            if tmux.has_session("we"):
                tmux.kill_session("we")

    # UI-045 max-tokens recovery: text continuation, truncated tool_use retry, budget 8
    def ui045():
        def run_scenario(mode, prompt, wait_needle, timeout=20):
            mock = MockMaxTokensRecoveryLLM(mode)
            session = "wetrunc45_" + mode
            agent_dir = os.path.join(work, "agent_trunc45_" + mode)
            sessions_dir = os.path.join(work, "sessions_trunc45_" + mode)
            os.makedirs(agent_dir, exist_ok=True)
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(agent_dir, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\nmax-tokens: 2048\n")
            with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session(session):
                tmux.kill_session(session)
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            try:
                tmux.wait_text(session, "sess:", 8)
                tmux.send(session, text=prompt)
                tmux.send(session, key="Enter")
                tmux.wait_text(session, wait_needle, timeout)
                lines = tmux.capture(session)
                check(all(visible_len(l) <= 80 for l in lines), f"UI-045 {mode} row wider than 80")
                save_artifact("UI-045-" + mode, session)
                return mock, "\n".join(lines)
            finally:
                if tmux.has_session(session):
                    tmux.kill_session(session)
                mock.close()

        for path in ("ui045_bad.txt", "ui045_good.txt"):
            p = os.path.join(ws, path)
            if os.path.exists(p):
                os.remove(p)

        # 1. Truncated text continues in the same turn without an error.
        mock = MockMaxTokensRecoveryLLM("text")
        session = "wetrunc45_text"
        agent_dir = os.path.join(work, "agent_trunc45_text")
        sessions_dir = os.path.join(work, "sessions_trunc45_text")
        os.makedirs(agent_dir, exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(agent_dir, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-tokens: 2048\n")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="long answer")
            tmux.send(session, key="Enter")
            tmux.wait_text(session, "trunc-text-part2", 15)
            lines = tmux.capture(session)
            text = "\n".join(lines)
            check("trunc-text-part1" in text and "trunc-text-part2" in text,
                  "text continuation parts missing in transcript")
            check("error:" not in text, "text continuation must not report an error")
            reqs = mock.request_bodies()
            check(len(reqs) == 2, f"text continuation requests={len(reqs)}, want 2")
            check("trunc-text-part1" in reqs[1], "continuation request missing partial assistant text")
            check('"tools"' not in reqs[1], "text continuation request exposed tools")
            check(all(visible_len(l) <= 80 for l in lines), "UI-045 text row wider than 80")
            save_artifact("UI-045-text", session)
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()

        # 2. Truncated tool_use is not executed; model gets an error tool_result
        # and re-issues a complete tool call, then finishes.
        mock = MockMaxTokensRecoveryLLM("tool")
        session = "wetrunc45_tool"
        agent_dir = os.path.join(work, "agent_trunc45_tool")
        sessions_dir = os.path.join(work, "sessions_trunc45_tool")
        os.makedirs(agent_dir, exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(agent_dir, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-tokens: 2048\n")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="write file")
            tmux.send(session, key="Enter")
            tmux.wait_text(session, "trunc-tool-done", 20)
            lines = tmux.capture(session)
            check(not os.path.exists(os.path.join(ws, "ui045_bad.txt")),
                  "truncated tool_use was executed (ui045_bad.txt exists)")
            with open(os.path.join(ws, "ui045_good.txt")) as f:
                good = f.read()
            check(good == "ok", f"re-issued tool content = {good!r}, want ok")
            reqs = mock.request_bodies()
            check(len(reqs) >= 3, f"tool recovery requests={len(reqs)}, want >=3")
            check("output token limit" in reqs[1] and "Re-issue" in reqs[1] and '"is_error"' in reqs[1],
                  "retry request missing error tool_result for truncated tool_use")
            check('"tools"' in reqs[1], "tool retry request exposed no tools")
            check(all(visible_len(l) <= 80 for l in lines), "UI-045 tool row wider than 80")
            save_artifact("UI-045-tool", session)
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()

        # 3. Repeated truncation is bounded by the continuation limit and reported.
        mock = MockMaxTokensRecoveryLLM("budget")
        session = "wetrunc45_budget"
        agent_dir = os.path.join(work, "agent_trunc45_budget")
        sessions_dir = os.path.join(work, "sessions_trunc45_budget")
        os.makedirs(agent_dir, exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(agent_dir, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-tokens: 2048\n")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="loop")
            tmux.send(session, key="Enter")
            def norm_screen(ls):
                return " ".join(" ".join(ls).replace("┃", " ").replace("│", " ").split())
            tmux.wait_until(session, lambda ls: "continuation limit" in norm_screen(ls), 20, "continuation budget error")
            lines = tmux.capture(session)
            norm = norm_screen(lines)
            check("error:" in norm and "max-tokens limit (2048)" in norm and "continuation limit (8) reached" in norm,
                  "bounded continuation error missing actionable limit message")
            reqs = mock.request_bodies()
            check(len(reqs) == 9, f"bounded continuation requests={len(reqs)}, want 9")
            check(all(visible_len(l) <= 80 for l in lines), "UI-045 budget row wider than 80")
            save_artifact("UI-045-budget", session)
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()
        return "max-tokens: text continues without error, truncated tool_use not executed and re-issued, budget 8 bounded error"

    # UI-046 textual <tool_calls> envelope is recovered into a real tool call
    def ui046():
        mock = MockTextualToolCallLLM()
        session = "we046"
        agent_dir = os.path.join(work, "agent_textual")
        os.makedirs(agent_dir, exist_ok=True)
        with open(os.path.join(agent_dir, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\n")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: openai-completions\n"
                f"    base-url: http://127.0.0.1:{mock.port}/v1\n"
                f"    models:\n      m1: {{}}\n"
            )
        try:
            if tmux.has_session(session):
                tmux.kill_session(session)
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="recover textual tool call")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("RECOVERED-OK" in l for l in ls) and any("[tool] write" in l for l in ls),
                10,
                "recovered textual tool call",
            )
            text = "\n".join(lines)
            for leaked in ("<tool_calls", "<tool_invoke", "<parameter"):
                check(leaked not in text, f"UI-046 raw textual tool envelope leaked into transcript ({leaked}):\n{text}")
            check("[tool] write" in text, f"UI-046 recovered write tool entry missing:\n{text}")
            check("RECOVERED-OK" in text, f"UI-046 final answer after recovery missing:\n{text}")
            out_file = os.path.join(ws, "recovered.txt")
            with open(out_file, encoding="utf-8") as f:
                content = f.read()
            check(content == "recovered-by-textual-toolcall",
                  f"UI-046 recovered file content = {content!r}")
            check(mock.requests >= 2, f"UI-046 provider requests={mock.requests}, want >=2")
            check(all(visible_len(l) <= 80 for l in lines), "UI-046 row wider than 80")
            save_artifact("UI-046", session)
            return "textual tool_call recovered, executed, raw envelope not committed"
        finally:
            if tmux.has_session("we046"):
                tmux.kill_session("we046")
            mock.close()

    record("UI-001", ui001)
    record("UI-002", ui002)
    record("UI-003", ui003)
    record("UI-004", ui004)
    record("UI-005", ui005)
    record("UI-006", ui006)
    record("UI-007", ui007)
    record("UI-008", ui008)
    record("UI-009", ui009)
    record("UI-010", ui010)
    record("UI-011", ui011)
    record("UI-012", ui012)
    record("UI-013", ui013)
    record("UI-014", ui014)
    record("UI-015", ui015_with_provider_resume)
    record("UI-016", ui016)
    record("UI-017", ui017)
    record("UI-018", ui018)
    record("UI-019", ui019)
    record("UI-020", ui020)
    record("UI-021", ui021)
    record("UI-022", ui022)
    record("UI-024", ui024)
    record("UI-025", ui025)
    record("UI-026", ui026)
    record("UI-027", ui027)
    record("UI-028", ui028)
    record("UI-029", ui029)
    record("UI-030", ui030)
    record("UI-031", ui031)
    record("UI-032", ui032)
    record("UI-033", ui033)
    record("UI-034", ui034)
    record("UI-035", ui035)
    record("UI-036", ui036)
    record("UI-037", ui037)
    record("UI-038", ui038)
    record("UI-039", ui039)
    record("UI-040", ui040)
    record("UI-041", ui041)
    record("UI-042", ui042)
    record("UI-043", ui043)
    record("UI-044", ui044)
    record("UI-045", ui045)
    record("UI-046", ui046)

    # UI-047 subagent observation: badge, picker, read-only tab, Esc back
    def ui047():
        mock = MockSubagentLLM()
        session = "wesub47"
        sub_agent = os.path.join(work, "agent_sub47")
        sessions_dir = os.path.join(work, "sessions_sub47")
        os.makedirs(os.path.join(sub_agent, "agents"), exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(sub_agent, "agents", "helper.md"), "w") as f:
            f.write("---\nname: helper\ndescription: helper role\n---\nBe brief.\n")
        with open(os.path.join(sub_agent, "agents", "reviewer.md"), "w") as f:
            f.write("---\nname: reviewer\ndescription: reviewer role\n---\nReview.\n")
        with open(os.path.join(sub_agent, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 5\n")
        with open(os.path.join(sub_agent, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(sub_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="delegate work")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("sub:2/2" in l for l in ls)
                and any("1 main | 2 s1 helper ● | 3 s2 reviewer ●" in l for l in ls),
                10,
                "two parallel subagents running in badge and tab bar",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-047 parallel subagent layout wider than 80")
            mock.release_first.set()
            lines = tmux.wait_until(
                session,
                lambda ls: any("sub:1/2" in l for l in ls)
                and any("1 main | 2 s1 helper ✓ | 3 s2 reviewer ●" in l for l in ls),
                10,
                "subagent badge and tab bar after first parallel subagent finishes",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-047 main subagent layout wider than 80")
            ansi_lines = tmux.capture(session, ansi=True)
            main_rules = rule_rows(ansi_lines, 80)
            main_rule_fg = set()
            for row in main_rules:
                main_rule_fg |= rule_fg_codes(ansi_lines[row])
            check(len(main_rules) == 2 and main_rule_fg != set(),
                  f"UI-047 main editor rules must be painted with the rule color: rows={main_rules}, fg={main_rule_fg!r}")
            tmux.send(session, key="M-a")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("subagents>") for l in ls)
                and any("s1 helper" in l for l in ls)
                and any("s2 reviewer" in l for l in ls)
                and any("select subagent (type number or 0 cancel):" in l for l in ls),
                5,
                "subagent picker with live items",
            )
            picker_text = "\n".join(lines)
            for want in ("step:", "↑", "↓"):
                check(want in picker_text, f"picker missing {want}: {picker_text}")
            tmux.send(session, key="Down")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("sub:s2 role:reviewer" in l for l in ls)
                and any("status:running" in l for l in ls)
                and any("read-only Esc:back Tab:next Alt+W:close" in l for l in ls),
                5,
                "read-only subagent tab footer",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-047 observation layout wider than 80")
            rules = subagent_rule_rows(lines, 80)
            sep = dock_separator_row(lines, 80)
            tab_row = subagent_tab_row(lines)
            check(sep >= 0, f"UI-047 observation view missing the REQ-TUI-034 separator above the tab bar: rules={rules}")
            check(rules == [sep],
                  f"UI-047 observation view must show only the REQ-TUI-034 footer rule, no editor rules: {rules}")
            check(strip_ansi(lines[sep]).startswith("─ expand "),
                  f"UI-047 collapsed prompt rule must be labeled expand: {strip_ansi(lines[sep])!r}")
            ansi_lines = tmux.capture(session, ansi=True)
            obs_sep_fg = rule_fg_codes(ansi_lines[sep]) if sep < len(ansi_lines) else set()
            check(obs_sep_fg == main_rule_fg,
                  f"UI-047 observation separator color must match the main editor rule: sep={obs_sep_fg!r}, main={main_rule_fg!r}")
            check(tab_row == sep + 1,
                  f"UI-047 observation separator must sit directly above the tab bar: sep={sep}, tab={tab_row}")
            check(tab_row == len(lines) - 3,
                  f"UI-047 observation tab bar must be the third row from the bottom: tab={tab_row}, rows={len(lines)}")
            check("sub:s2 role:reviewer" in strip_ansi(lines[tab_row + 1]),
                  f"UI-047 observation footer line 1 must directly follow the tab bar: {strip_ansi(lines[tab_row + 1])!r}")
            obs1 = strip_ansi(lines[tab_row + 1])
            check(" mock/m1 " in obs1 and re.search(r"mock/m1 [0-9]+\.[0-9]%/128K", obs1),
                  f"UI-047 observation footer line 1 must show bare model and context: {obs1!r}")
            check("read-only Esc:back Tab:next Alt+W:close" in strip_ansi(lines[tab_row + 2]),
                  f"UI-047 observation footer line 2 must be the last row: {strip_ansi(lines[tab_row + 2])!r}")
            obs_tab_row = tab_row
            tmux.send(session, text="READONLY-INPUT")
            time.sleep(0.4)
            lines = tmux.capture(session)
            screen = "\n".join(lines)
            check("READONLY-INPUT" not in screen, "observation view accepted typed input")
            check(any("sub:s2 role:reviewer" in l for l in lines)
                  and any("read-only Esc:back Tab:next Alt+W:close" in l for l in lines),
                  "observation footer missing while typing")
            tmux.send(session, key="Escape")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.startswith(ws + " ") for l in ls)
                and rule_rows(ls, 80) == [18, 20]
                and any("1 main | 2 s1 helper ✓ | 3 s2 reviewer ●" in l for l in ls),
                5,
                "Esc returns to main tab with editor restored",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-047 main layout wider than 80")
            check(rule_rows(lines, 80) == [18, 20],
                  f"UI-047 main with subagent tabs must show only the two editor rules, no dock separator: rules={rule_rows(lines, 80)}")
            main_tab_row = subagent_tab_row(lines)
            check(main_tab_row == obs_tab_row,
                  f"UI-047 tab bar must stay at the same row on every tab: main={main_tab_row}, observation={obs_tab_row}")
            check(main_tab_row == len(lines) - 3,
                  f"UI-047 main tab bar must be the third row from the bottom: tab={main_tab_row}, rows={len(lines)}")
            mock.release_second.set()
            lines = tmux.wait_until(
                session,
                lambda ls: any("ALL-DONE" in l for l in ls)
                and not any("sub:1/2" in l for l in ls)
                and not any("1 main |" in l for l in ls)
                and editor_rules_only(ls, 80),
                10,
                "main answer and cleared subagent badge/tabs",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-047 final layout wider than 80")
            check(editor_rules_only(lines, 80),
                  f"UI-047 main without subagents must show only the editor rules, no REQ-TUI-034 separator: rules={rule_rows(lines, 80)}")
            save_artifact("UI-047", session)
            return "parallel badge sub:2/2 -> sub:1/2 -> picker -> read-only s2 tab (REQ-TUI-034 separator directly above the tab bar, tab bar 3rd row from bottom, no editor rules, input blocked) -> Esc main (tab bar on the same row, editor rules only) -> tabs cleared (editor rules only)"
        finally:
            mock.release_first.set()
            mock.release_second.set()
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()
    record("UI-047", ui047)

    # UI-071 subagent picker interaction: typed number, 0 cancel, Ctrl+C and
    # a narrow (60x20) layout without wrapped panel rows (REQ-TUI-031/015).
    def ui071():
        def start(session_name, sub_agent, sessions_dir, cols, rows):
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(sub_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session_name, cmd, ws, cols, rows)
            tmux.wait_until(session_name, lambda ls: tmux.size(session_name) == (cols, rows), 3, f"{cols}x{rows} size")
            tmux.wait_until(session_name, lambda ls: any(estimated_context.search(line) for line in ls), 8, "estimated context")
            tmux.send(session_name, text="delegate work")
            tmux.send(session_name, key="Enter")
            tmux.wait_until(
                session_name,
                lambda ls: any("1 main | 2 s1 helper" in l and "3 s2 reviewer" in l for l in ls),
                10,
                "both subagent tabs visible before opening the picker",
            )

        def picker_rows(lines, hint):
            """Returns the picker block rows: header, hint, items, bottom rule."""
            start = -1
            for i, l in enumerate(lines):
                if strip_ansi(l).strip().startswith("subagents>"):
                    start = i
                    break
            if start < 0:
                raise CheckFail("subagent picker header missing: " + "\n".join(lines))
            block = [strip_ansi(l) for l in lines[start:]]
            if len(block) < 3 or not block[1].startswith(hint):
                raise CheckFail(f"subagent picker hint row wrong: {block[:3]!r}")
            return block

        def write_agent(sub_agent):
            os.makedirs(os.path.join(sub_agent, "agents"), exist_ok=True)
            with open(os.path.join(sub_agent, "agents", "helper.md"), "w") as f:
                f.write("---\nname: helper\ndescription: helper role\n---\nBe brief.\n")
            with open(os.path.join(sub_agent, "agents", "reviewer.md"), "w") as f:
                f.write("---\nname: reviewer\ndescription: reviewer role\n---\nReview.\n")
            with open(os.path.join(sub_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 5\n")

        def write_models(sub_agent, port):
            with open(os.path.join(sub_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )

        hint = "select subagent (type number or 0 cancel):"
        # 1) 80x24: number keys, 0 cancel, Ctrl+C, Enter opens the tab.
        mock = MockSubagentLLM()
        session = "wesub71"
        sub_agent = os.path.join(work, "agent_sub71")
        sessions_dir = os.path.join(work, "sessions_sub71")
        os.makedirs(sessions_dir, exist_ok=True)
        write_agent(sub_agent)
        write_models(sub_agent, mock.port)
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            start(session, sub_agent, sessions_dir, 80, 24)
            tmux.send(session, key="M-a")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("subagents>") for l in ls)
                and any("s2 reviewer" in l for l in ls),
                5,
                "subagent picker opened",
            )
            block = picker_rows(lines, hint)
            check(block[0].strip() == "subagents> 1/2",
                  f"UI-071 picker header must show the position counter: {block[0]!r}")
            check(block[2].startswith("→ s1 helper"), f"UI-071 first row must be selected: {block[2]!r}")
            check(block[3].startswith("  s2 reviewer"), f"UI-071 second row wrong: {block[3]!r}")
            check(block[4].startswith("─"), f"UI-071 picker block must end with the bottom rule: {block[4]!r}")
            # Typed number selects the item ("type number or 0 cancel" hint).
            tmux.send(session, text="2")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.strip() == "subagents> 2/2" for l in ls)
                and any(strip_ansi(l).startswith("→ s2 reviewer") for l in ls),
                5,
                "typed number 2 selects the second subagent",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-071 picker layout wider than 80")
            # "0" cancels the picker and returns the editor.
            tmux.send(session, text="0")
            lines = tmux.wait_until(
                session,
                lambda ls: not any("subagents>" in l for l in ls)
                and any(l.startswith(ws + " ") for l in ls)
                and rule_rows(ls, 80) == [18, 20],
                5,
                "0 cancels the subagent picker",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-071 main layout wider than 80")
            # Ctrl+C closes the picker without leaving the TUI.
            tmux.send(session, key="M-a")
            tmux.wait_until(session,
                           lambda ls: any(l.strip().startswith("subagents>") for l in ls),
                           5, "picker reopened for Ctrl+C")
            tmux.send(session, key="C-c")
            lines = tmux.wait_until(
                session,
                lambda ls: not any("subagents>" in l for l in ls)
                and any(l.startswith(ws + " ") for l in ls),
                5,
                "Ctrl+C closes the subagent picker",
            )
            check(any("sub:2/2" in l for l in lines),
                  "UI-071 Ctrl+C must not abort the running turn: " + "\n".join(lines))
            # Digit + Enter opens the read-only tab of that subagent.
            tmux.send(session, key="M-a")
            tmux.wait_until(session,
                           lambda ls: any(l.strip().startswith("subagents>") for l in ls),
                           5, "picker reopened for number select")
            tmux.send(session, text="2")
            tmux.wait_until(session,
                           lambda ls: any(l.strip() == "subagents> 2/2" for l in ls),
                           5, "number 2 selects s2")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("sub:s2 role:reviewer" in l for l in ls),
                5,
                "number + Enter opens the s2 observation tab",
            )
            check(not any("subagents>" in l for l in lines), "UI-071 Enter left the picker open")
            tmux.send(session, key="Escape")
            tmux.wait_until(
                session,
                lambda ls: any(l.startswith(ws + " ") for l in ls)
                and not any("sub:s2" in l for l in ls),
                5,
                "Esc returns to the main tab",
            )
            save_artifact("UI-071", session)
        finally:
            mock.release_first.set()
            mock.release_second.set()
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()

        # 2) 60x20: the dock list must stay one row per item (no wrapped rows).
        mock2 = MockSubagentLLM()
        session2 = "wesub71n"
        sub_agent2 = os.path.join(work, "agent_sub71n")
        sessions_dir2 = os.path.join(work, "sessions_sub71n")
        os.makedirs(sessions_dir2, exist_ok=True)
        write_agent(sub_agent2)
        write_models(sub_agent2, mock2.port)
        if tmux.has_session(session2):
            tmux.kill_session(session2)
        try:
            start(session2, sub_agent2, sessions_dir2, 60, 20)
            tmux.send(session2, key="M-a")
            lines = tmux.wait_until(
                session2,
                lambda ls: any(l.strip().startswith("subagents>") for l in ls)
                and any("s2 reviewer" in l for l in ls),
                5,
                "narrow subagent picker opened",
            )
            check(all(visible_len(l) <= 60 for l in lines), "UI-071 narrow picker layout wider than 60")
            block = picker_rows(lines, hint)
            check(block[2].startswith("→ s1 helper"), f"UI-071 narrow first item row wrong: {block[2]!r}")
            check(block[3].startswith("  s2 reviewer"), f"UI-071 narrow second item row wrong: {block[3]!r}")
            check(block[2].rstrip().endswith("…") or "depth:1" in block[2],
                  f"UI-071 narrow item row must fit or end with …: {block[2]!r}")
            check(block[4].startswith("─"),
                  f"UI-071 narrow picker rows wrapped (orphan row after the items): {block[:6]!r}")
            tmux.send(session2, key="Escape")
            tmux.wait_until(
                session2,
                lambda ls: not any("subagents>" in l for l in ls)
                and len(rule_rows(ls, 60)) == 2,
                5,
                "Esc closes the narrow picker",
            )
            save_artifact("UI-071", session2)
        finally:
            mock2.release_first.set()
            mock2.release_second.set()
            if tmux.has_session(session2):
                tmux.kill_session(session2)
            mock2.close()
        return ("picker header subagents> 1/2, typed 2 selects s2, 0 cancels, Ctrl+C closes without aborting, "
                "2+Enter opens the s2 tab; 60x20 keeps one row per item (fits or … truncation, no orphan row)")
    record("UI-071", ui071)

    def collapsed_plain_rules(ls):
        rules = rule_rows(ls, 80)
        return (len(rules) == 2 and strip_ansi(ls[rules[1]]) == "─" * 80
                and strip_ansi(ls[rules[0]]) == "─" * 80)

    def prompt_content_rows(ls, width):
        """Return the frame rows of the prompt panel content (between rules)."""
        top = -1
        for i, l in enumerate(ls):
            if strip_ansi(l).startswith("─ prompt "):
                top = i
                break
        if top < 0:
            raise CheckFail(f"prompt panel top rule missing: {ls!r}")
        bottom = -1
        for i in range(top + 1, len(ls)):
            p = strip_ansi(ls[i])
            if p.startswith("─ hide") or p.startswith("─ expand"):
                bottom = i
                break
        if bottom < 0:
            raise CheckFail(f"prompt panel bottom rule missing: {ls!r}")
        return ls[top + 1:bottom]

    def prompt_scrollbar_thumbs(ls, width):
        """Validate the panel scrollbar on content rows and return thumb rows."""
        rows = prompt_content_rows(ls, width)
        thumbs = []
        for i, r in enumerate(rows):
            plain = strip_ansi(r)
            if visible_len(r) != width:
                raise CheckFail(f"prompt content row {i} width {visible_len(r)} != {width}: {plain!r}")
            if not plain or plain[-1] not in ("│", "┃"):
                raise CheckFail(f"prompt content row {i} has no scrollbar glyph: {plain!r}")
            if plain[-1] == "┃":
                thumbs.append(i)
        if not thumbs:
            raise CheckFail(f"prompt panel has no scrollbar thumb: {rows!r}")
        for i in range(1, len(thumbs)):
            if thumbs[i] != thumbs[i - 1] + 1:
                raise CheckFail(f"prompt scrollbar thumb rows are not contiguous: {thumbs}")
        return thumbs

    # UI-072 main prompt history panel: working-only Alt+Down hint, easter egg
    # expand in idle mode, numbering, scrolling through the whole history
    def ui072():
        mock = MockLLM()
        session = "wemain72"
        agent = os.path.join(work, "agent_main72")
        sessions_dir = os.path.join(work, "sessions_main72")
        os.makedirs(agent, exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(agent, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\nfullscreen-copy-on-select: false\n")
        with open(os.path.join(agent, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: openai-completions\n"
                f"    base-url: http://127.0.0.1:{mock.port}/v1\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            lines = tmux.capture(session)
            rules = rule_rows(lines, 80)
            check(rules == [19, 21], f"UI-072 idle main editor rules = {rules}, want [19, 21]")
            check(strip_ansi(lines[21]) == "─" * 80,
                  f"UI-072 idle main bottom rule must stay plain: {strip_ansi(lines[21])!r}")
            check("expand" not in "\n".join(lines) and "Alt+Down" not in "\n".join(lines),
                  f"UI-072 idle main tab leaks the prompt panel hint: {lines!r}")

            # Easter egg: Alt+Down expands in idle mode; the hide rule carries
            # the assigned Alt+Down hint so the way back is visible.
            tmux.send(session, text="\x1b[1;3B")
            lines = tmux.wait_until(
                session,
                lambda ls: any(strip_ansi(l).startswith("─ prompt ") for l in ls)
                and any(strip_ansi(l).startswith("─ hide ") for l in ls)
                and any("(no prompts)" in l for l in ls),
                5,
                "expanded empty main prompt panel",
            )
            rules = rule_rows(lines, 80)
            check(len(rules) == 2, f"UI-072 expanded main panel rules = {rules}, want 2")
            check(strip_ansi(lines[rules[0]]).startswith("─ prompt "),
                  f"UI-072 prompt title wrong: {strip_ansi(lines[rules[0]])!r}")
            check(strip_ansi(lines[rules[1]]).startswith("─ hide Alt+Down "),
                  f"UI-072 idle expanded hide rule must carry the assigned Alt+Down hint: {strip_ansi(lines[rules[1]])!r}")
            check(rules[1] == 21 and lines[22].startswith(ws + " ") and estimated_context.search(lines[22]),
                  f"UI-072 expanded panel shifted footer: hide={rules[1]} footer={lines[22]!r}")
            check("(no prompts)" in "\n".join(lines[rules[0] + 1:rules[1]]),
                  "UI-072 empty placeholder not between rules")
            check(all(visible_len(l) <= 80 for l in lines), "UI-072 expanded layout wider than 80")
            tmux.send(session, text="\x1b[1;3B")
            lines = tmux.wait_until(
                session,
                lambda ls: rule_rows(ls, 80) == [19, 21]
                and strip_ansi(ls[21]) == "─" * 80
                and not any(strip_ansi(l).startswith("─ prompt ") for l in ls),
                5,
                "collapsed idle main prompt panel",
            )

            # While the agent is working the bottom rule carries expand Alt+Down.
            tmux.send(session, text="first prompt alpha")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("Working" in l for l in ls)
                and any(strip_ansi(l).startswith("─ expand Alt+Down ") for l in ls),
                6,
                "working main prompt hint",
            )
            rules = rule_rows(lines, 80)
            check(len(rules) == 2 and strip_ansi(lines[rules[1]]).startswith("─ expand Alt+Down "),
                  f"UI-072 working bottom rule = {strip_ansi(lines[rules[1]])!r}, want expand Alt+Down")
            tmux.wait_until(
                session,
                lambda ls: mock.count >= 1 and not any("Working" in l for l in ls)
                and sum(1 for l in ls if "part1-part2" in l) >= 1,
                8,
                "first prompt done",
            )
            lines = tmux.wait_until(
                session,
                lambda ls: collapsed_plain_rules(ls)
                and not any("Working" in l for l in ls),
                5,
                "idle rule restored after first prompt",
            )

            # Two prompts: expand shows the chronology with --- N --- numbers.
            tmux.send(session, text="second prompt beta")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: mock.count >= 2 and not any("Working" in l for l in ls)
                and sum(1 for l in ls if "part1-part2" in l) >= 2,
                8,
                "second prompt done",
            )
            tmux.send(session, text="\x1b[1;3B")
            lines = tmux.wait_until(
                session,
                lambda ls: any(strip_ansi(l).startswith("─ prompt ") for l in ls)
                and any("--- 1 ---" in l for l in ls)
                and any("> first prompt alpha" in l for l in ls)
                and any("--- 2 ---" in l for l in ls)
                and any("> second prompt beta" in l for l in ls),
                5,
                "expanded numbered main prompt history",
            )
            rules = rule_rows(lines, 80)
            check(len(rules) == 2, f"UI-072 expanded prompt history rules = {rules}, want 2")
            between = "\n".join(strip_ansi(l) for l in lines[rules[0] + 1:rules[1]])
            check(between.index("--- 1 ---") < between.index("--- 2 ---")
                  and between.index("first prompt alpha") < between.index("second prompt beta"),
                  f"UI-072 prompt history is not chronological: {between!r}")
            check(rules[1] + 1 < len(lines) and lines[rules[1] + 1].startswith(ws + " ") and estimated_context.search(lines[rules[1] + 1])
                  and any("sess:" in l for l in lines[rules[1] + 1:]),
                  f"UI-072 expanded history shifted footer: hide={rules[1]} tail={lines[rules[1] + 1:]!r}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-072 expanded history wider than 80")
            for row in prompt_content_rows(lines, 80):
                check(not any(ch in strip_ansi(row) for ch in ("│", "┃")),
                      f"UI-072 scrollbar shown although both prompts fit: {strip_ansi(row)!r}")

            y = next(i + 1 for i in range(rules[0] + 1, rules[1]) if "> first prompt alpha" in lines[i])
            tmux.send(session, text=f"\x1b[<0;3;{y}M\x1b[<32;7;{y}M\x1b[<0;7;{y}m")
            tmux.wait_until(
                session,
                lambda _: re.search(r"\x1b\[(?:\d+;)*7(?:;\d+)*mfirst\x1b", tmux.capture(session, ansi=True)[y - 1]),
                4,
                "UI-072 mouse drag highlights first in prompt history",
            )
            save_artifact("UI-072-selection", session)

            # Typed input is ignored while the panel is open.
            tmux.send(session, text="ignored draft")
            time.sleep(0.2)
            lines = tmux.capture(session)
            check("ignored draft" not in "\n".join(lines), "UI-072 typed text reached the expanded panel")
            tmux.send(session, text="\x1b[1;3B")
            tmux.wait_until(
                session,
                lambda ls: collapsed_plain_rules(ls)
                and not any(strip_ansi(l).startswith("─ prompt ") for l in ls),
                5,
                "collapsed main prompt panel after typing",
            )
            lines = tmux.capture(session)
            rules = rule_rows(lines, 80)
            check(len(rules) == 2 and lines[rules[0] + 1].strip() == "",
                  f"UI-072 hidden editor draft changed: rules={rules} frame={lines!r}")

            # A third, long prompt overflows the panel: the default view starts
            # at the beginning of the chat, PageDown/Down scroll to the end,
            # PageUp/Ctrl+Home return to the start.
            long_prompt = " ".join(f"word{i:03d}" for i in range(1, 221))
            tmux.send(session, text=long_prompt)
            tmux.send(session, key="Enter")
            # Expand while the third prompt is still streaming: the hide rule
            # must carry the Alt+Down hint while working.
            tmux.wait_until(
                session,
                lambda ls: mock.count >= 3 and any("Working" in l for l in ls),
                6,
                "third prompt working",
            )
            tmux.send(session, text="\x1b[1;3B")
            lines = tmux.wait_until(
                session,
                lambda ls: any(strip_ansi(l).startswith("─ prompt ") for l in ls)
                and any(strip_ansi(l).startswith("─ hide Alt+Down ") for l in ls),
                4,
                "working expanded hide Alt+Down rule",
            )
            check(any("--- 1 ---" in l for l in lines),
                  f"UI-072 working expanded panel must start at the chat beginning: {lines!r}")
            tmux.wait_until(
                session,
                lambda ls: mock.count >= 3 and not any("Working" in l for l in ls),
                8,
                "third prompt done",
            )
            lines = tmux.wait_until(
                session,
                lambda ls: not any("Working" in l for l in ls)
                and any(strip_ansi(l).startswith("─ hide Alt+Down ") for l in ls),
                5,
                "idle expanded hide rule restored",
            )
            rules = rule_rows(lines, 80)
            check(len(rules) == 2, f"UI-072 long history rules = {rules}, want 2")
            between = "\n".join(strip_ansi(l) for l in lines[rules[0] + 1:rules[1]])
            check("--- 1 ---" in between and "> first prompt alpha" in between,
                  f"UI-072 default view must start at the chat beginning: {between!r}")
            check("> prompt-absent" not in between, "UI-072 unexpected marker")
            check("word220" not in between,
                  f"UI-072 default view must not show the end of the chat: {between!r}")
            top_thumbs = prompt_scrollbar_thumbs(lines, 80)
            check(top_thumbs[0] == 0,
                  f"UI-072 scrollbar thumb at the chat beginning must start at the first content row: {top_thumbs}")
            # Ctrl+Down scrolls one line (content shifts, thumb stays in the
            # first rows); Ctrl+Home returns to the beginning.
            tmux.send(session, text="\x1b[1;5B")
            lines = tmux.wait_until(
                session,
                lambda ls: not any("--- 1 ---" in l for l in ls)
                and any("> first prompt alpha" in l for l in ls),
                4,
                "Ctrl+Down line scroll",
            )
            prompt_scrollbar_thumbs(lines, 80)
            tmux.send(session, text="\x1b[1;5H")
            lines = tmux.wait_until(
                session,
                lambda ls: any("--- 1 ---" in l for l in ls)
                and any("> first prompt alpha" in l for l in ls)
                and prompt_scrollbar_thumbs(ls, 80)[0] == 0,
                4,
                "Ctrl+Home after Ctrl+Down",
            )
            # Mouse wheel down scrolls two lines (scroll-lines default);
            # wheel up returns to the beginning.
            tmux.send(session, text="\x1b[<65;10;10M")
            lines = tmux.wait_until(
                session,
                lambda ls: not any("--- 1 ---" in l for l in ls)
                and not any("> first prompt alpha" in l for l in ls),
                4,
                "wheel down scroll",
            )
            prompt_scrollbar_thumbs(lines, 80)
            tmux.send(session, text="\x1b[<64;10;10M")
            lines = tmux.wait_until(
                session,
                lambda ls: any("--- 1 ---" in l for l in ls)
                and any("> first prompt alpha" in l for l in ls)
                and prompt_scrollbar_thumbs(ls, 80)[0] == 0,
                4,
                "wheel up back to the beginning",
            )
            # Down scrolls one line: the "--- 1 ---" marker leaves the window.
            tmux.send(session, key="Down")
            lines = tmux.wait_until(
                session,
                lambda ls: not any("--- 1 ---" in l for l in ls)
                and any("> first prompt alpha" in l for l in ls),
                4,
                "line scroll past the first marker",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-072 scrolled layout wider than 80")
            # PageUp returns to the chat beginning.
            tmux.send(session, key="PageUp")
            lines = tmux.wait_until(
                session,
                lambda ls: any("--- 1 ---" in l for l in ls)
                and any("> first prompt alpha" in l for l in ls),
                4,
                "scroll back to the chat beginning",
            )
            # PageDown jumps to the end of the history; Ctrl+Home returns to
            # the beginning and Ctrl+End jumps to the end again.
            tmux.send(session, key="PageDown")
            lines = tmux.wait_until(
                session,
                lambda ls: any("word220" in l for l in ls)
                and not any("--- 1 ---" in l for l in ls),
                4,
                "page scroll to the end of the history",
            )
            rules = rule_rows(lines, 80)
            check(len(rules) == 2 and rules[0] + 1 < len(lines),
                  f"UI-072 end scroll lost the panel rules: {rules}")
            between = "\n".join(strip_ansi(l) for l in lines[rules[0] + 1:rules[1]])
            check("> first prompt alpha" not in between,
                  f"UI-072 end scroll still shows the chat beginning: {between!r}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-072 end scroll wider than 80")
            end_thumbs = prompt_scrollbar_thumbs(lines, 80)
            end_rows = len(prompt_content_rows(lines, 80))
            check(end_thumbs[-1] == end_rows - 1 and end_thumbs[0] > top_thumbs[0],
                  f"UI-072 scrollbar thumb at the end must reach the last content row: "
                  f"thumbs={end_thumbs} rows={end_rows} top={top_thumbs}")
            tmux.send(session, text="\x1b[1;5H")  # Ctrl+Home
            lines = tmux.wait_until(
                session,
                lambda ls: any("--- 1 ---" in l for l in ls)
                and any("> first prompt alpha" in l for l in ls),
                4,
                "Ctrl+Home back to the beginning",
            )
            tmux.send(session, text="\x1b[1;5F")  # Ctrl+End
            lines = tmux.wait_until(
                session,
                lambda ls: any("word220" in l for l in ls)
                and not any("--- 1 ---" in l for l in ls),
                4,
                "Ctrl+End to the end of the history",
            )
            tmux.send(session, text="\x1b[1;5H")  # Ctrl+Home
            lines = tmux.wait_until(
                session,
                lambda ls: any("--- 1 ---" in l for l in ls)
                and any("> first prompt alpha" in l for l in ls),
                4,
                "Ctrl+Home back to the beginning before collapsing",
            )
            tmux.send(session, text="\x1b[1;3B")
            lines = tmux.wait_until(
                session,
                lambda ls: collapsed_plain_rules(ls)
                and not any(strip_ansi(l).startswith("─ prompt ") for l in ls),
                5,
                "collapsed main prompt panel after scrolling",
            )
            rules = rule_rows(lines, 80)
            check(len(rules) == 2 and lines[rules[0] + 1].strip() == "",
                  f"UI-072 editor draft changed after scrolling: rules={rules} frame={lines!r}")
            save_artifact("UI-072", session)
            return ("main prompt panel: idle plain rules with hidden Alt+Down easter egg, expand Alt+Down hint only "
                    "while working, hide Alt+Down hint idle and working, numbered chronology --- N ---, default chat start, "
                    "Down/PageUp/PageDown/Ctrl+End/Ctrl+Home scroll the whole history, footer fixed")
        finally:
            mock.close()
            if tmux.has_session(session):
                tmux.kill_session(session)
    record("UI-072", ui072)

    # UI-057 subagent task prompt panel: expand/collapse above the tab bar
    def ui057():
        mock = MockSubagentLLM()
        session = "wesub57"
        sub_agent = os.path.join(work, "agent_sub57")
        sessions_dir = os.path.join(work, "sessions_sub57")
        os.makedirs(os.path.join(sub_agent, "agents"), exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(sub_agent, "agents", "helper.md"), "w") as f:
            f.write("---\nname: helper\ndescription: helper role\n---\nBe brief.\n")
        with open(os.path.join(sub_agent, "agents", "reviewer.md"), "w") as f:
            f.write("---\nname: reviewer\ndescription: reviewer role\n---\nReview.\n")
        with open(os.path.join(sub_agent, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 5\n")
        with open(os.path.join(sub_agent, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(sub_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="delegate work")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("sub:2/2" in l for l in ls)
                and any("1 main | 2 s1 helper ● | 3 s2 reviewer ●" in l for l in ls),
                10,
                "subagents start for prompt check",
            )
            tmux.send(session, key="M-a")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("subagents>") for l in ls)
                and any("s2 reviewer" in l for l in ls),
                5,
                "subagent picker for prompt check",
            )
            tmux.send(session, key="Down")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("sub:s2 role:reviewer" in l for l in ls)
                and any("─ expand " in l for l in ls),
                5,
                "collapsed subagent prompt rule",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-057 collapsed layout wider than 80")
            sep = dock_separator_row(lines, 80)
            tab_row = subagent_tab_row(lines)
            check(sep >= 0 and tab_row == sep + 1, f"UI-057 collapsed separator/tab rows wrong: sep={sep} tab={tab_row}")
            check(strip_ansi(lines[sep]).startswith("─ expand Alt+Down "),
                  f"UI-057 collapsed rule must carry the Alt+Down hint: {strip_ansi(lines[sep])!r}")
            check(tab_row == len(lines) - 3, f"UI-057 tab bar must stay third from bottom: {tab_row}/{len(lines)}")
            check("second task" not in "\n".join(lines), "UI-057 collapsed prompt leaked task text")
            tmux.send(session, text="\x1b[1;3B")
            lines = tmux.wait_until(
                session,
                lambda ls: any("─ prompt " in l for l in ls)
                and any("─ hide " in l for l in ls)
                and any("second task" in l for l in ls),
                5,
                "expanded subagent prompt panel",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-057 expanded layout wider than 80")
            rules = subagent_rule_rows(lines, 80)
            check(len(rules) == 2, f"UI-057 expanded prompt must show two rules, got {rules}")
            check(strip_ansi(lines[rules[0]]).startswith("─ prompt "), f"UI-057 top rule label wrong: {strip_ansi(lines[rules[0]])!r}")
            check("Alt+Down" not in strip_ansi(lines[rules[0]]), f"UI-057 prompt title rule must not carry the hint: {strip_ansi(lines[rules[0]])!r}")
            check(strip_ansi(lines[rules[1]]).startswith("─ hide Alt+Down "), f"UI-057 bottom rule label wrong: {strip_ansi(lines[rules[1]])!r}")
            tab_row2 = subagent_tab_row(lines)
            check(tab_row2 == rules[1] + 1, f"UI-057 bottom rule must sit directly above tab bar: rule={rules[1]} tab={tab_row2}")
            check(tab_row2 == tab_row, f"UI-057 expanded prompt moved tab bar: {tab_row} -> {tab_row2}")
            between = "\n".join(strip_ansi(l) for l in lines[rules[0] + 1:rules[1]])
            check("second task" in between, f"UI-057 prompt text is not between the two rules: {between!r}")
            tmux.send(session, text="\x1b[1;3B")
            lines = tmux.wait_until(
                session,
                lambda ls: any("─ expand " in l for l in ls)
                and not any("─ prompt " in l for l in ls)
                and not any("second task" in l for l in ls),
                5,
                "collapsed subagent prompt panel",
            )
            check(subagent_tab_row(lines) == tab_row, "UI-057 tab bar moved after collapse")
            save_artifact("UI-057", session)
            return "subagent task prompt: collapsed expand rule -> Alt+Down expanded two rules (prompt between) -> collapsed, tab bar fixed third from bottom"
        finally:
            mock.release_first.set()
            mock.release_second.set()
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()
    record("UI-057", ui057)

    # UI-058 close finished subagent tabs; running tabs stay
    def ui058():
        mock = MockSubagentLLM()
        session = "wesub58"
        sub_agent = os.path.join(work, "agent_sub58")
        sessions_dir = os.path.join(work, "sessions_sub58")
        os.makedirs(os.path.join(sub_agent, "agents"), exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(sub_agent, "agents", "helper.md"), "w") as f:
            f.write("---\nname: helper\ndescription: helper role\n---\nBe brief.\n")
        with open(os.path.join(sub_agent, "agents", "reviewer.md"), "w") as f:
            f.write("---\nname: reviewer\ndescription: reviewer role\n---\nReview.\n")
        with open(os.path.join(sub_agent, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 5\n")
        with open(os.path.join(sub_agent, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(sub_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="delegate work")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("sub:2/2" in l for l in ls)
                and any("1 main | 2 s1 helper ● | 3 s2 reviewer ●" in l for l in ls),
                10,
                "subagents start for close check",
            )
            mock.release_first.set()
            tmux.wait_until(
                session,
                lambda ls: any("sub:1/2" in l for l in ls)
                and any("1 main | 2 s1 helper ✓ | 3 s2 reviewer ●" in l for l in ls),
                10,
                "first subagent finished for close check",
            )
            tmux.send(session, key="M-a")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("subagents>") for l in ls)
                and any("s1 helper" in l for l in ls),
                5,
                "picker for close check",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("sub:s1 role:helper" in l for l in ls),
                5,
                "observed finished subagent s1",
            )
            tmux.send(session, key="M-a")
            lines = tmux.wait_until(
                session, lambda ls: any("subagents>" in l for l in ls),
                5, "picker on finished s1",
            )
            check(not any("expand Alt+Down" in l or "hide Alt+Down" in l for l in lines),
                  "UI-058 picker retained the prompt rule")
            tmux.send(session, key="M-w")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.startswith(ws + " ") for l in ls)
                and not any("s1 helper" in l for l in ls)
                and any("1 main | 2 s2 reviewer ●" in l for l in ls),
                5,
                "finished s1 tab closed and main restored",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-058 closed layout wider than 80")
            # A running tab must not close: the picker also lists the closed
            # s1 history entry now (REQ-TUI-036).
            tmux.send(session, key="M-a")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("subagents> 1/2") for l in ls)
                and any("s1 helper closed" in strip_ansi(l) for l in ls)
                and any("s2 reviewer" in strip_ansi(l) for l in ls),
                5,
                "picker with closed s1 history and running s2",
            )
            tmux.send(session, text="2")
            tmux.wait_until(
                session,
                lambda ls: any("subagents> 2/2" in l for l in ls),
                5,
                "select running subagent s2 in the picker",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("sub:s2 role:reviewer" in l for l in ls),
                5,
                "observed running subagent s2",
            )
            tmux.send(session, key="M-w")
            time.sleep(0.3)
            lines = tmux.capture(session)
            check(any("sub:s2 role:reviewer" in l for l in lines)
                  and any("1 main | 2 s2 reviewer ●" in l for l in lines),
                  "UI-058 running subagent tab was closed")
            save_artifact("UI-058", session)
            return "finished s1 tab closed via Alt+W (returns main, s2 stays); running s2 tab refused"
        finally:
            mock.release_first.set()
            mock.release_second.set()
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()
    record("UI-058", ui058)

    # UI-059 redaction ASK menu, sendAll session scope and footer indicator
    def ui059():
        mock = MockRedactionLLM()
        session = "weredact59"
        agent_dir = os.path.join(work, "agent_redact59")
        sessions_dir = os.path.join(work, "sessions_redact59")
        os.makedirs(agent_dir, exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(agent_dir, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\n")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, short_ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="mail alice@example.com")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("[redaction] found 1 candidate(s):" in l for l in ls)
                and any("EMAIL:" in l and " -> " in l for l in ls)
                and any("m=mask — send with the values replaced as shown above" in l for l in ls),
                5,
                "redaction ASK action prompt",
            )
            check(len(mock.request_bodies()) == 0, "provider called before redaction decision")
            check(all(visible_len(l) <= 80 for l in lines), "UI-059 action prompt wider than 80")
            check(not any("***" in l for l in lines), "UI-059 redaction prompt contains masked asterisk preview")
            check(any("alice@example.com" in l and " -> " in l for l in lines),
                  "UI-059 redaction prompt does not show value -> replacement")
            tmux.send(session, text="a")
            lines = tmux.wait_until(
                session,
                lambda ls: any("scope: 1=once 2=session 3=project 4=global" in l for l in ls),
                3,
                "redaction scope prompt after send action",
            )
            tmux.send(session, text="2")
            tmux.wait_until(
                session,
                lambda ls: any("redaction: sent as is (session)" in l for l in ls),
                5,
                "redaction sendAll session decision line",
            )
            tmux.wait_until(
                session,
                lambda ls: any("send/session" in l for l in ls),
                5,
                "redaction send policy footer indicator",
            )
            tmux.wait_until(
                session,
                lambda ls: len(mock.request_bodies()) >= 1,
                5,
                "provider request after send decision",
            )
            check("alice@example.com" in mock.request_bodies()[0], "send decision did not send raw candidate")
            clear_editor(session)
            tmux.send(session, text="mail bob@example.com")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: len(mock.request_bodies()) >= 2
                and "bob@example.com" in mock.request_bodies()[1]
                and not any("[redaction]" in l for l in ls),
                5,
                "sendAll session suppresses later redaction prompt",
            )
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-059 layout wider than 80")
            save_artifact("UI-059", session)
            return "ASK prompt m/a/d and 1..4 scope; sendAll session sends raw and suppresses later prompts; footer indicator send/session"
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()

    record("UI-059", ui059)

    # UI-060 manual scroll pauses follow-end and end scroll resumes it
    def ui060():
        mock = MockFollowStreamLLM()
        try:
            follow_agent = os.path.join(work, "agent_follow")
            os.makedirs(follow_agent, exist_ok=True)
            with open(os.path.join(follow_agent, "config.yaml"), "w") as fhd:
                fhd.write("permission-mode: chat\ntheme: dark\n")
            with open(os.path.join(follow_agent, "models.yaml"), "w") as fhd:
                fhd.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: openai-completions\n    base-url: http://127.0.0.1:{mock.port}/v1\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("wefollow"):
                tmux.kill_session("wefollow")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(follow_agent)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("wefollow", cmd, ws, 80, 24)
            tmux.wait_text("wefollow", "sess:", 8)
            tmux.send("wefollow", text="follow-start")
            tmux.send("wefollow", key="Enter")
            tmux.wait_until(
                "wefollow",
                lambda ls: any("Working" in l for l in ls) and any("┃" in l for l in ls[:19]),
                6,
                "overflowing stream",
            )
            tmux.wait_text("wefollow", "stream-line-030", 6)
            tmux.send("wefollow", key="PageUp")
            scrolled = tmux.wait_until(
                "wefollow",
                lambda ls: any("↓ Jump to latest message" in l for l in ls[:19]),
                3,
                "PageUp pauses follow-end",
            )

            def transcript_rows(ls):
                return [re.sub(r"[┃│]\s*$", "", l) for l in ls[:18]]

            pinned = transcript_rows(scrolled)[:4]
            time.sleep(0.4)
            mid = tmux.capture("wefollow")
            check(transcript_rows(mid)[:4] == pinned, "new streamed lines moved the manually scrolled viewport")
            check(any("Working" in l for l in mid), "stream finished before mid-stream check")
            check(any("↓ Jump to latest message" in l for l in mid[:19]), "jump-to-latest marker vanished mid-stream")
            tmux.wait_until("wefollow", lambda ls: not any("Working" in l for l in ls), 10, "first turn finished")
            done = tmux.capture("wefollow")
            check(transcript_rows(done)[:4] == pinned, "turn completion moved the manually scrolled viewport")
            check(any("↓ Jump to latest message" in l for l in done[:19]),
                  "turn completion snapped back to bottom while manually scrolled")
            tmux.send("wefollow", key="C-End")
            tmux.wait_until("wefollow", lambda ls: not any("↓ Jump to latest message" in l for l in ls[:19]),
                            3, "Ctrl+End resumes follow-end")
            tmux.send("wefollow", text="resume-follow")
            tmux.send("wefollow", key="Enter")
            lines = tmux.wait_until("wefollow", lambda ls: any("FOLLOW-RESUMED-DONE" in l for l in ls), 8,
                                    "follow-up tail visible after Ctrl+End")
            check(not any("↓ Jump to latest message" in l for l in lines[:19]),
                  "follow-up did not keep auto-follow after Ctrl+End")
            check(all(visible_len(l) <= 80 for l in lines), "UI-060 row wider than 80")
            save_artifact("UI-060", "wefollow")
            tmux.kill_session("wefollow")
            return "PageUp pins viewport through stream/completion; Ctrl+End restores follow-end for next turn"
        finally:
            mock.close()
            if tmux.has_session("wefollow"):
                tmux.kill_session("wefollow")

    record("UI-060", ui060)

    # UI-061 discoverable /redaction policy grammar (BUG 0067): bare policy
    # prints, a value opens the scope picker (TAB/arrows), verbs are rejected.
    def ui061():
        session = "wediscover"
        agent_dir = os.path.join(work, "agent_discover")
        os.makedirs(agent_dir, exist_ok=True)
        cfg_path = os.path.join(agent_dir, "config.yaml")
        with open(cfg_path, "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\n")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, short_ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/redaction policy set mask")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("/redaction policy set: the set verb is not supported" in l for l in ls)
                and any("/redaction policy [ask|mask|send] [session|project|global]" in l for l in ls),
                5,
                "redaction policy set verb rejected with canonical hint",
            )
            lines = tmux.capture(session)
            check(not any("redaction policy mask set" in l for l in lines),
                  "rejected /redaction policy set verb executed")
            tmux.send(session, text="/redaction policy")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("policy: ask" in l for l in ls)
                and any("effective-policy: ask" in l for l in ls),
                5,
                "bare /redaction policy prints the effective policy",
            )
            tmux.send(session, text="/redaction policy mask")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("config:redaction.scope" in l for l in ls)
                and any("value> global" in l for l in ls)
                and any("1) session" in l for l in ls)
                and any("2) project" in l for l in ls)
                and any("3) global" in l for l in ls),
                5,
                "interactive redaction policy scope picker",
            )
            check(not any("value is required" in l for l in lines),
                  "policy value without scope returned error instead of scope picker")
            tmux.send(session, key="Tab")
            tmux.wait_until(
                session,
                lambda ls: any("value> session" in l for l in ls),
                3,
                "TAB selects session scope",
            )
            tmux.send(session, key="Up")
            tmux.wait_until(
                session,
                lambda ls: any("value> global" in l for l in ls),
                3,
                "Up selects global scope",
            )
            tmux.send(session, key="Down")
            tmux.wait_until(
                session,
                lambda ls: any("value> session" in l for l in ls),
                3,
                "Down selects session scope",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("redaction policy mask set (session)" in l for l in ls),
                5,
                "redaction policy mask session applied",
            )
            tmux.wait_until(
                session,
                lambda ls: any("mask/session" in l for l in ls),
                4,
                "redaction mask session footer indicator",
            )
            with open(cfg_path) as f:
                cfg_text = f.read()
            check("policy:" not in cfg_text, "session redaction picker wrote config.yaml")
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-061 layout wider than 80")
            save_artifact("UI-061", session)
            return "canonical /redaction policy grammar: bare policy prints the policy, /redaction policy mask opens the scope picker (TAB/Up/Down, default global, TAB to session) and applies session without config write; /redaction policy set mask rejected with canonical hint"
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-061", ui061)

    # UI-068 interactive pickers for bare value-taking operations
    # (REQ-TUI-037, DISC-14..17): /config unset, /auth set, /mcp add|remove,
    # /permissions allow|revoke open a picker/prompt; Esc cancels without
    # writing.
    def ui068():
        session = "wepick"
        agent_dir = os.path.join(work, "agent_pick")
        os.makedirs(agent_dir, exist_ok=True)
        cfg_path = os.path.join(agent_dir, "config.yaml")
        auth_path = os.path.join(agent_dir, "auth.yaml")
        with open(cfg_path, "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nscroll-lines: 4\n")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            # DISC-14: bare /config unset opens the unsettable-leaf picker.
            tmux.send(session, text="/config unset")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("[config] Configuration (config)" in l for l in ls)
                and any("Enter unset" in l for l in ls)
                and any("config:theme" in l for l in ls),
                5,
                "bare /config unset opens the unsettable leaf picker",
            )
            check(not any("usage: /config unset" in l for l in lines),
                  "bare /config unset returned a usage error")
            tmux.send(session, key="Escape")
            tmux.wait_until(
                session,
                lambda ls: any("/config unset cancelled" in l for l in ls),
                5,
                "Esc cancels /config unset",
            )
            with open(cfg_path) as f:
                check("scroll-lines: 4" in f.read(), "Esc /config unset wrote config.yaml")
            tmux.send(session, text="/config unset")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("Enter unset" in l for l in ls),
                5,
                "unset picker reopened",
            )
            tmux.send(session, text="scroll-lines")
            tmux.wait_until(
                session,
                lambda ls: any("1) config:scroll-lines" in l for l in ls),
                5,
                "unset picker filter",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("unset: config:scroll-lines" in l for l in ls),
                5,
                "Enter unsets the filtered leaf",
            )
            with open(cfg_path) as f:
                check("scroll-lines: 4" not in f.read(), "unset picker did not reset scroll-lines")
            # DISC-15: bare /auth set opens the provider picker; Esc cancels;
            # an explicit provider keeps the hidden secret input.
            tmux.send(session, text="/auth set")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("[auth] Auth / Provider" in l for l in ls)
                and any("1) local" in l for l in ls),
                5,
                "bare /auth set opens the provider picker",
            )
            tmux.send(session, key="Escape")
            tmux.wait_until(
                session,
                lambda ls: any("/auth set cancelled" in l for l in ls),
                5,
                "Esc cancels /auth set",
            )
            check(not os.path.exists(auth_path), "Esc /auth set wrote auth.yaml")
            tmux.send(session, text="/auth set local")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("value> ******** (hidden)" in l for l in ls),
                5,
                "explicit /auth set keeps the hidden secret input",
            )
            tmux.send(session, text="sk-tmux-pick-secret")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("applied: auth:entries.local.key" in l for l in ls),
                5,
                "hidden secret input completes",
            )
            lines = tmux.capture_scrollback(session)
            check(not any("sk-tmux-pick-secret" in l for l in lines),
                  "auth hidden input echoed the secret")
            # DISC-17: bare /permissions allow opens the tool picker; bare
            # /permissions revoke opens the existing-rule picker.
            tmux.send(session, text="/permissions allow")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("[permissions] Permissions / Allow tool" in l for l in ls)
                and any("(1/10)" in l for l in ls),
                5,
                "bare /permissions allow opens the tool picker",
            )
            tmux.send(session, key="Tab")
            tmux.wait_until(
                session,
                lambda ls: any("value> read" in l for l in ls),
                5,
                "TAB selects the read tool",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("rule added:" in l and "read" in l for l in ls),
                5,
                "tool picker grants the rule",
            )
            tmux.send(session, text="/permissions revoke")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("[permissions] Permissions / Revoke rule" in l for l in ls)
                and any("id=r-" in l for l in ls),
                5,
                "bare /permissions revoke opens the rule picker",
            )
            tmux.send(session, key="Tab")
            tmux.wait_until(
                session,
                lambda ls: any("value> r-" in l for l in ls),
                5,
                "TAB selects the existing rule",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("rules removed: 1" in l for l in ls),
                5,
                "rule picker revokes the rule",
            )
            # DISC-16: bare /mcp add prompts for name and endpoint; bare
            # /mcp remove opens the existing-server picker.
            tmux.send(session, text="/mcp add")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("New server name" in l for l in ls),
                5,
                "bare /mcp add asks for the server name",
            )
            tmux.send(session, text="demo")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("Server endpoint" in l for l in ls),
                5,
                "mcp add asks for the endpoint",
            )
            tmux.send(session, text="https://example.com/mcp")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("mcp server added: demo" in l for l in ls),
                5,
                "mcp add prompt adds the server",
            )
            tmux.send(session, text="/mcp remove")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("[mcp] MCP / Server" in l for l in ls)
                and any("1) demo" in l for l in ls),
                5,
                "bare /mcp remove opens the server picker",
            )
            tmux.send(session, key="Tab")
            tmux.wait_until(
                session,
                lambda ls: any("value> demo" in l for l in ls),
                5,
                "TAB selects the MCP server",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("mcp server removed: demo" in l for l in ls),
                5,
                "server picker removes the server",
            )
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-068 layout wider than 80")
            save_artifact("UI-068", session)
            return (
                "interactive pickers for bare value-taking operations: /config unset lists the "
                "unsettable leaves and unsets the filtered leaf, /auth set opens the provider picker "
                "and Esc cancels without writing, /permissions allow|revoke pick the tool and the "
                "existing rule, /mcp add prompts for name and endpoint, /mcp remove picks the server"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-068", ui068)

    # UI-056 /pwd, /ls with ls arguments and recursive @ completion
    def ui056():
        extra_file = os.path.join(ws, "lscheck.dat")
        deep_file = os.path.join(ws, "subdir", "deep.txt")
        with open(extra_file, "wb") as f:
            f.write(b"x" * 10240)
        with open(deep_file, "w") as f:
            f.write("deep\n")
        try:
            start_we()
            tmux.send("we", text="/pwd")
            tmux.send("we", key="Enter")
            tmux.wait_until(
                "we",
                lambda ls: any(l.strip().rstrip("┃│ ").strip() == ws for l in ls),
                3,
                "/pwd output",
            )
            clear_editor()
            tmux.send("we", text="ls -1a")
            tmux.send("we", key="Home")
            tmux.send("we", text="/")
            tmux.send("we", key="Enter")
            tmux.wait_until(
                "we",
                lambda ls: any(l.strip().rstrip("┃│ ").strip() == "lscheck.dat" for l in ls),
                3,
                "/ls output after inserting slash at Home",
            )
            clear_editor()
            tmux.send("we", text="/ls -lh lscheck.dat")
            tmux.send("we", key="Enter")
            tmux.wait_until(
                "we",
                lambda ls: any("lscheck.dat" in l and "10K" in l for l in ls),
                3,
                "/ls -lh output",
            )
            clear_editor()
            tmux.send("we", text="/ls -d subdir")
            tmux.send("we", key="Enter")
            tmux.wait_until(
                "we",
                lambda ls: any(l.strip().rstrip("┃│ ").strip() in ("subdir", "subdir/") for l in ls),
                3,
                "/ls -d output",
            )
            clear_editor()
            tmux.send("we", text="@dee")
            lines = tmux.wait_until(
                "we",
                lambda ls: any("subdir/deep.txt" in l for l in ls) and any("(1/" in l for l in ls),
                3,
                "recursive @ completion",
            )
            check(any("@deep.txt" in l for l in lines), "recursive @ label missing")
            tmux.send("we", key="Tab")
            tmux.wait_until(
                "we",
                lambda ls: any(l.strip().rstrip("┃│ ").strip() == "@subdir/deep.txt" for l in ls),
                2,
                "recursive @ accept",
            )
            for l in tmux.capture("we"):
                check(visible_len(l) <= 80, f"UI-056 row wider than 80: {l!r}")
            save_artifact("UI-056", "we")
            return "/pwd, /ls -lh/-d ls arguments, recursive @ search"
        finally:
            for path in (extra_file, deep_file):
                try:
                    os.remove(path)
                except OSError:
                    pass

    record("UI-056", ui056)

    # UI-062 output.* policy and per-tool renderer (fullscreen)
    def ui062():
        mock = MockToolFinalLLM(tool="bash", resource="seq 12")
        try:
            pol_agent = os.path.join(work, "agent_out62")
            sessions_dir = os.path.join(work, "sessions_out62")
            os.makedirs(pol_agent, exist_ok=True)
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(pol_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\noutput:\n  level: normal\n")
            with open(os.path.join(pol_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("weout62"):
                tmux.kill_session("weout62")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(pol_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("weout62", cmd, ws, 80, 24)
            tmux.wait_text("weout62", "sess:", 8)
            tmux.send("weout62", text="run seq")
            tmux.send("weout62", key="Enter")
            tmux.wait_text("weout62", "FINAL-AFTER-TOOLS", 10)
            lines = tmux.capture("weout62")
            text = "\n".join(lines)
            for want in ("Intermediate:", "[tool] bash (ok)", "seq 12", "Assistant:", "FINAL-AFTER-TOOLS"):
                check(want in text, f"UI-062 output missing {want!r}:\n{text}")
            check('{"command"' not in text, "UI-062 raw JSON leaked into tool header")
            check("more lines (Ctrl+O to expand)" in text, f"UI-062 tool preview hint missing:\n{text}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-062 row wider than 80")
            tmux.send("weout62", key="C-o")
            lines = tmux.wait_until("weout62", lambda ls: any(" 12" in l for l in ls), 3, "Ctrl+O expanded tool output")
            text = "\n".join(lines)
            check("more lines (Ctrl+O to expand)" not in text, "UI-062 expansion did not clear hint")
            save_artifact("UI-062", "weout62")
            return "normal preview 8 + Ctrl+O expand, per-tool summary, markers, no raw JSON"
        finally:
            mock.close()
            if tmux.has_session("weout62"):
                tmux.kill_session("weout62")

    record("UI-062", ui062)

    # UI-063 regular mode append-only full scrollback
    def ui063():
        mock = MockToolFinalLLM(tool="bash", resource="seq 30")
        try:
            reg_agent = os.path.join(work, "agent_reg63")
            sessions_dir = os.path.join(work, "sessions_reg63")
            os.makedirs(reg_agent, exist_ok=True)
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(reg_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\n")
            with open(os.path.join(reg_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("wereg63"):
                tmux.kill_session("wereg63")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(reg_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui --tui-mode regular"
            )
            tmux.new_session("wereg63", cmd, ws, 80, 24)
            tmux.wait_text("wereg63", "regular mode", 8)
            tmux.wait_text("wereg63", "sess:", 8)
            tmux.send("wereg63", text="full history")
            tmux.send("wereg63", key="Enter")
            tmux.wait_text("wereg63", "FINAL-AFTER-TOOLS", 12)
            scroll = tmux.capture_scrollback("wereg63", 300)
            plain = [strip_ansi(l) for l in scroll]
            with open(os.path.join(out_dir, "UI-063.scrollback.txt"), "w") as f:
                f.write("\n".join(plain) + "\n")
            history = "\n".join(l for l in plain if l.strip())
            for want in ("You:", "full history", "Intermediate:", "[tool] bash (ok)", "Assistant:", "FINAL-AFTER-TOOLS"):
                check(want in history, f"UI-063 scrollback missing {want!r}:\n{history}")
            check(all(any(l.strip() == str(i) for l in plain) for i in range(1, 31)), "UI-063 regular full tool body not in scrollback")
            check(sum(1 for l in plain if l.strip()) > 24, "UI-063 scrollback has fewer than 24 non-empty lines")
            check(not any(l.strip() == "─" * 80 for l in plain), "UI-063 regular mode drew fullscreen rules")
            with open(os.path.join(out_dir, "UI-063.scrollback.txt"), "w") as f:
                f.write("\n".join(plain) + "\n")
            tmux.send("wereg63", text="/quit")
            tmux.send("wereg63", key="Enter")
            deadline = time.monotonic() + 4
            while time.monotonic() < deadline and tmux.has_session("wereg63"):
                time.sleep(0.05)
            check(not tmux.has_session("wereg63"), "UI-063 regular mode did not exit on /quit")
            return "regular append-only native scrollback keeps full history (>24 lines) and /quit exits"
        finally:
            mock.close()
            if tmux.has_session("wereg63"):
                tmux.kill_session("wereg63")

    record("UI-063", ui063)

    # UI-064 editor input history split into prompt and slash-command streams
    def ui064():
        mock = MockLLM()
        try:
            hist_agent = os.path.join(work, "agent_hist64")
            sessions_dir = os.path.join(work, "sessions_hist64")
            os.makedirs(hist_agent, exist_ok=True)
            os.makedirs(sessions_dir, exist_ok=True)
            with open(os.path.join(hist_agent, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\n")
            with open(os.path.join(hist_agent, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: openai-completions\n"
                    f"    base-url: http://127.0.0.1:{mock.port}/v1\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session("wehist64"):
                tmux.kill_session("wehist64")
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(hist_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session("wehist64", cmd, ws, 80, 24)
            tmux.wait_text("wehist64", "sess:", 8)
            tmux.send("wehist64", text="first prompt")
            tmux.send("wehist64", key="Enter")
            tmux.wait_until("wehist64", lambda ls: mock.count >= 1 and not any("Working" in l for l in ls), 8, "first prompt done")
            tmux.send("wehist64", text="/pwd")
            tmux.send("wehist64", key="Enter")
            tmux.wait_until("wehist64", lambda ls: any(l.strip().rstrip("┃│ ").strip() == ws for l in ls), 4, "pwd output")
            tmux.send("wehist64", text="second prompt")
            tmux.send("wehist64", key="Enter")
            tmux.wait_until("wehist64", lambda ls: mock.count >= 2 and not any("Working" in l for l in ls), 8, "second prompt done")
            tmux.send("wehist64", key="Up")
            lines = tmux.wait_until("wehist64", lambda ls: any(l.strip() == "second prompt" for l in ls), 3, "prompt history recall")
            tmux.send("wehist64", key="Up")
            tmux.wait_until("wehist64", lambda ls: any(l.strip() == "first prompt" for l in ls), 3, "second prompt history recall")
            tmux.send("wehist64", key="C-u")
            tmux.send("wehist64", key="C-k")
            tmux.send("wehist64", text="/")
            tmux.wait_until(
                "wehist64",
                lambda ls: any("(1/" in l for l in ls),
                3,
                "slash command menu before history recall",
            )
            # The command-name menu is open; one Up on its first item recalls
            # the newest command directly (no Esc, no cursor-start step).
            tmux.send("wehist64", key="Up")
            lines = tmux.wait_until(
                "wehist64",
                lambda ls: any(l.strip() == "/pwd" for l in ls),
                3,
                "command history direct recall",
            )
            check(not any("(1/" in l for l in lines),
                  "command history recall must close the completion menu")
            check(all(visible_len(l) <= 80 for l in lines), "UI-064 layout wider than 80")
            tmux.send("wehist64", key="Down")
            tmux.wait_until(
                "wehist64",
                lambda ls: any(l.strip() == "/" for l in ls)
                and not any(l.strip() == "/pwd" for l in ls),
                3,
                "command history draft restored",
            )
            tmux.send("wehist64", key="Up")
            lines = tmux.wait_until(
                "wehist64",
                lambda ls: any(l.strip() == "/pwd" for l in ls),
                3,
                "command history recall again",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-064 layout wider than 80")
            save_artifact("UI-064", "wehist64")
            return ("Up recalls prompt history only; one Up on a slash command line recalls /pwd directly "
                    "from command history even with the command menu open, Down restores the slash draft "
                    "without mixing prompt history; layout <=80")
        finally:
            mock.close()
            if tmux.has_session("wehist64"):
                tmux.kill_session("wehist64")

    record("UI-064", ui064)

    # UI-065 editor scroll window keeps the trailing newline row and cursor visible
    def ui065():
        start_we()
        try:
            for n in range(1, 26):
                tmux.send("we", text=f"line{n}")
                tmux.send("we", key="C-j")

            def scrolled(ls):
                rules = rule_rows(ls, 80)
                if len(rules) != 2 or rules[1] - rules[0] - 1 != 19:
                    return False
                return ls[rules[1] - 2].strip() == "line25" and ls[rules[1] - 1].strip() == ""

            lines = tmux.wait_until("we", scrolled, 5, "editor scroll window with trailing newline")
            rules = rule_rows(lines, 80)
            top, bottom = rules[0], rules[1]
            editor_rows = lines[top + 1:bottom]
            check(len(editor_rows) == 19, f"UI-065 editor window rows = {len(editor_rows)}, want 19")
            check(editor_rows[-1].strip() == "", f"UI-065 trailing newline row not empty: {editor_rows[-1]!r}")
            check(editor_rows[-2].strip() == "line25", f"UI-065 last text row = {editor_rows[-2]!r}")
            check(editor_rows[0].strip() == "line8", f"UI-065 window starts at {editor_rows[0]!r}, want line8")
            check("line1" not in [r.strip() for r in editor_rows], "UI-065 editor window did not scroll to the cursor")
            cur = tmux.cursor("we")
            check(cur == (0, bottom - 1), f"UI-065 cursor {cur}, want (0, {bottom - 1}) on trailing empty row")
            check(all(visible_len(l) <= 80 for l in lines), "UI-065 row wider than 80")
            save_artifact("UI-065", "we")
            return "editor window scrolls to 19 rows, trailing empty newline row and cursor visible"
        finally:
            if tmux.has_session("we"):
                tmux.kill_session("we")

    record("UI-065", ui065)

    # UI-066 modal wizard answers are not recorded in editor history
    def ui066():
        start_we()
        try:
            tmux.send("we", text="/models add")
            tmux.send("we", key="Enter")
            tmux.wait_until("we", lambda ls: any("Provider name [local]:" in l for l in ls), 3, "wizard prompt")
            tmux.send("we", text="wizard-answer")
            tmux.wait_until("we", lambda ls: any("Provider name [local]: wizard-answer" in l for l in ls), 2, "wizard input")
            tmux.send("we", key="Enter")
            tmux.wait_until("we", lambda ls: any("API (anthropic|openai|google|ollama) [ollama]:" in l for l in ls), 3, "wizard step 2")
            tmux.send("we", key="Escape")
            tmux.wait_text("we", "wizard cancelled", 4)
            tmux.wait_gone("we", "Setup wizard", 3)
            lines = tmux.capture("we")
            rules = rule_rows(lines, 80)
            check(len(rules) == 2, f"UI-066 expected 2 editor rules, got {rules}")
            editor_row = rules[-1] - 1
            check(lines[editor_row].strip() == "", f"UI-066 editor not empty after wizard cancel: {lines[editor_row]!r}")
            tmux.send("we", key="Up")
            time.sleep(0.2)
            lines = tmux.capture("we")
            rules = rule_rows(lines, 80)
            check(len(rules) == 2, f"UI-066 expected 2 editor rules after Up, got {rules}")
            editor_row = rules[-1] - 1
            check(lines[editor_row].strip() == "", f"UI-066 wizard answer recalled into editor: {lines[editor_row]!r}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-066 row wider than 80")
            save_artifact("UI-066", "we")
            return "wizard answer not recorded in editor history; Up keeps editor empty"
        finally:
            if tmux.has_session("we"):
                tmux.kill_session("we")

    record("UI-066", ui066)

    # UI-067 editor word-aware wrap and reserved cursor column (pi parity)
    def ui067():
        start_we()
        try:
            words = ["a" * 10] * 9
            tmux.send("we", text=" ".join(words))

            def wrapped(ls):
                rules = rule_rows(ls, 80)
                if len(rules) != 2 or rules[1] - rules[0] - 1 != 2:
                    return False
                editor = [ls[i].strip() for i in range(rules[0] + 1, rules[1])]
                return editor == [" ".join(words[:7]), words[7] + " " + words[8]]

            lines = tmux.wait_until("we", wrapped, 3, "word-aware wrap rows")
            rules = rule_rows(lines, 80)
            editor = [lines[i].strip() for i in range(rules[0] + 1, rules[1])]
            check(editor == [" ".join(words[:7]), words[7] + " " + words[8]],
                  f"UI-067 word-wrap rows = {editor!r}, want break after word 7")
            check(tmux.cursor("we") == (21, rules[1] - 1),
                  f"UI-067 cursor {tmux.cursor('we')}, want (21,{rules[1] - 1})")
            check(all(visible_len(l) <= 80 for l in lines), "UI-067 row wider than 80")
            save_artifact("UI-067", "we")
            return "word-aware wrap breaks after word boundary and wraps at 79 columns"
        finally:
            if tmux.has_session("we"):
                tmux.kill_session("we")

    record("UI-067", ui067)

    def plain_row(line):
        """Return one captured row without the scrollbar column."""
        return strip_ansi(line).strip().rstrip("┃│").strip()

    # UI-073 /config completion chain for nested leaves (INV-CFG-002,
    # W-REQ-13, D-130 5.2): /config redaction with arrows and Tab reaches markers.prefix and
    # the accepted form writes, reads and resets the leaf; the segment form
    # normalizes to the same dotted path.
    def ui073():
        session = "wecfg73"
        agent_dir = os.path.join(work, "agent_cfg73")
        os.makedirs(agent_dir, exist_ok=True)
        cfg_path = os.path.join(agent_dir, "config.yaml")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/config redaction ")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("→ policy") for l in ls)
                and any("(1/11)" in l for l in ls),
                5,
                "/config redaction offers the 11 leaves",
            )
            for i in range(2, 9):
                tmux.send(session, key="Down")
                tmux.wait_text(session, f"({i}/11)")
            lines = tmux.capture(session)
            check(any(plain_row(l) == "/config redaction" for l in lines)
                  and any(l.strip().startswith("→ markers.prefix") for l in lines),
                  "Down should select markers.prefix without replacing the input")
            tmux.send(session, key="Tab")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "/config redaction markers.prefix" for l in ls)
                and any(l.strip().startswith("→ markers.prefix") for l in ls)
                and any("(1/1)" in l for l in ls),
                5,
                "Tab accepts markers.prefix",
            )
            tmux.send(session, text=" <")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("applied: config:redaction.markers.prefix=<" in l for l in ls),
                5,
                "markers.prefix write applies",
            )
            with open(cfg_path) as f:
                written = f.read()
            check("prefix: <" in written, f"UI-073 config.yaml missing the redaction markers prefix: {written[-400:]!r}")
            tmux.send(session, text="/config redaction.markers.prefix")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "config:redaction.markers.prefix=<" for l in ls),
                5,
                "markers.prefix read returns the written value",
            )
            tmux.send(session, text="/config redaction markers ")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("→ enabled") for l in ls)
                and any("(1/5)" in l for l in ls),
                5,
                "/config redaction markers offers its 5 leaves",
            )
            tmux.send(session, text="prefix >")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("applied: config:redaction.markers.prefix=>" in l for l in ls),
                5,
                "segment form applies markers.prefix",
            )
            tmux.send(session, text="/config unset redaction.markers.prefix")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("unset: config:redaction.markers.prefix" in l for l in ls),
                5,
                "markers.prefix unset applies",
            )
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-073 layout wider than 80")
            save_artifact("UI-073", session)
            return (
                "/config redaction offers 11 leaves; Down and Tab accept markers.prefix (8/11); the "
                "accepted form applies, reads and unsets config:redaction.markers.prefix; the "
                "segment spelling redaction markers prefix normalizes to the same dotted leaf"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-073", ui073)

    # UI-074 template completion and /models provider|model routing
    # (INV-CFG-002, W-REQ-13, D-130 5.5): template hints expand to concrete
    # instances and the CLI applet sub-operation groups run in the TUI.
    def ui074():
        session = "wemod74"
        agent_dir = os.path.join(work, "agent_mod74")
        os.makedirs(agent_dir, exist_ok=True)
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/models providers ")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("→ local.api") for l in ls)
                and any("(1/31)" in l for l in ls),
                5,
                "/models providers expands the template to the concrete provider",
            )
            text = "\n".join(lines)
            check("<name>" not in text and "<id>" not in text, "UI-074 literal template token offered by completion")
            tmux.send(session, key="Tab")
            tmux.wait_until(session, lambda ls: any(plain_row(l) == "/models providers local" for l in ls)
                            and any("(1/31)" in l for l in ls), 5, "provider common prefix")
            tmux.send(session, key="Down")
            tmux.wait_text(session, "(2/31)")
            tmux.send(session, key="Up")
            tmux.wait_text(session, "(1/31)")
            tmux.send(session, key="Tab")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "/models providers local.api" for l in ls),
                5,
                "TAB accepts the concrete template instance",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "models:providers.local.api=ollama" for l in ls),
                5,
                "concrete provider leaf reads",
            )
            # The root completion documents the CLI applet sub-operation groups.
            tmux.send(session, text="/models prov")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("→ provider") for l in ls),
                5,
                "/models completion offers the provider group",
            )
            for _ in range(3):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
            time.sleep(0.05)
            tmux.send(session, text="/models provider ")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("→ list") for l in ls)
                and any("(1/4)" in l for l in ls),
                5,
                "/models provider completes its sub-commands",
            )
            tmux.send(session, text="list")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("local ollama http://127.0.0.1:1 models=m" in l for l in ls),
                5,
                "/models provider list runs in the TUI",
            )
            tmux.send(session, text="/models model ")
            lines = tmux.wait_until(
                session,
                lambda ls: any("(1/5)" in l for l in ls) and any("default" in l for l in ls),
                5,
                "/models model completes its sub-commands",
            )
            check(any(l.strip().startswith("→ list") for l in lines), "/models model first item is not list")
            tmux.send(session, text="list")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("local/m ollama * http://127.0.0.1:1" in l for l in ls),
                5,
                "/models model list runs in the TUI",
            )
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-074 layout wider than 80")
            save_artifact("UI-074", session)
            return (
                "/models providers TAB inserts local, arrows and TAB accept local.api (no literal <name>) and the "
                "accepted leaf reads models:providers.local.api=ollama; /models provider list and "
                "/models model list run through the shared CLI models applet"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-074", ui074)

    # UI-075 redaction.yaml path leaf and tree (INV-CFG-002, W-REQ-13, D-130
    # 5.2): /redaction offers projects.<ws>.policy, writes/reads/unsets it and
    # the bare command opens the redaction.yaml tree (W-REQ-02).
    def ui075():
        session = "wered75"
        agent_dir = os.path.join(work, "agent_red75")
        os.makedirs(agent_dir, exist_ok=True)
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        redaction_file = os.path.join(agent_dir, "redaction.yaml")
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/redaction ")
            lines = tmux.wait_until(
                session,
                lambda ls: any("(1/7)" in l for l in ls)
                and any("projects." in l and ".policy" in l for l in ls),
                5,
                "/redaction completion offers the concrete projects.<ws>.policy leaf",
            )
            row = next(l for l in lines if "projects." in l and ".policy" in l)
            leaf = row.replace("→", " ").split()[0]
            check(leaf.endswith(".policy") and "<workspace>" not in leaf, f"UI-075 /redaction completion leaf = {leaf!r}")
            for _ in range(3):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
            time.sleep(0.05)
            tmux.send(session, text="/redaction " + leaf + " send")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(("applied: redaction:" + leaf + "=send") in l for l in ls),
                5,
                "redaction.yaml leaf write applies",
            )
            with open(redaction_file) as f:
                data = f.read()
            check("policy: send" in data, f"UI-075 redaction.yaml missing the written policy: {data!r}")
            tmux.send(session, text="/redaction " + leaf)
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "redaction:" + leaf + "=send" for l in ls),
                5,
                "redaction.yaml leaf read returns the written policy",
            )
            tmux.send(session, text="/redaction unset " + leaf)
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(("unset: redaction:" + leaf) in l for l in ls),
                5,
                "redaction.yaml leaf unset applies",
            )
            tmux.send(session, text="/redaction")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("[config] Redaction (redaction) (1/6)" in l for l in ls)
                and any("6) redaction:projects" in l for l in ls),
                5,
                "bare /redaction opens the redaction.yaml tree",
            )
            tmux.send(session, key="Escape")
            tmux.wait_until(
                session,
                lambda ls: any("config cancelled" in l for l in ls),
                5,
                "Esc closes the redaction tree",
            )
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-075 layout wider than 80")
            save_artifact("UI-075", session)
            return (
                "/redaction offers projects.<ws>.policy, applies send, reads it back and unsets it; "
                "bare /redaction opens the redaction.yaml tree with redaction:projects and Esc cancels"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-075", ui075)

    # UI-076 retired config:models hint without a file write (D-130 5.1,
    # W-REQ-13): /config models stays a hint, never a leaf or a write.
    def ui076():
        session = "wemod76"
        agent_dir = os.path.join(work, "agent_mod76")
        os.makedirs(agent_dir, exist_ok=True)
        cfg_path = os.path.join(agent_dir, "config.yaml")
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/config models")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("/config models: the config branch was removed (ADR-0034); use /models" in l for l in ls),
                5,
                "/config models prints the retired branch hint",
            )
            tmux.send(session, text="/config models local/m")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: sum(1 for x in tmux.capture_scrollback(session)
                               if "/config models: the config branch was removed (ADR-0034); use /models" in x) >= 2,
                5,
                "/config models <value> stays a retired hint",
            )
            tmux.send(session, text="/config unset models")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any('error: config: unknown configuration option "models"' in l for l in ls),
                5,
                "/config unset models is rejected (alias removed)",
            )
            check(not os.path.exists(cfg_path), "UI-076 retired /config models wrote config.yaml")
            # The removed alias is not offered by completion.
            tmux.send(session, text="/config mo")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("→ mouse") for l in ls),
                5,
                "/config mo completion",
            )
            tokens = []
            for l in lines:
                m = re.match(r"^(?:→| ) ([\w.\-\[\]<>]+)\s{2}", l)
                if m:
                    tokens.append(m.group(1))
            check("models" not in tokens, f"UI-076 /config completion still offers the removed models alias: {tokens}")
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-076 layout wider than 80")
            save_artifact("UI-076", session)
            return (
                "/config models and /config models local/m print the retired branch hint with the "
                "/models canonical form, /config unset models is rejected, nothing is written and "
                "completion does not offer the removed alias"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-076", ui076)

    # UI-077 project state files in the TUI (INV-CFG-002, W-REQ-15, D-130 5.3):
    # --path FILE for config/models and --scope project for mcp address the
    # project .we/* files and never the user files.
    def ui077():
        session = "weprj77"
        agent_dir = os.path.join(work, "agent_prj77")
        proj_ws = os.path.join(work, "projws")
        os.makedirs(agent_dir, exist_ok=True)
        os.makedirs(os.path.join(proj_ws, ".we"), exist_ok=True)
        canon = os.path.realpath(proj_ws)
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        with open(os.path.join(agent_dir, "trust.yaml"), "w") as f:
            f.write(
                "version: 1\ndecisions:\n"
                f"  {canon}:\n    path: {canon}\n    decision: trusted\n"
                "    updated: \"2026-12-22T00:00:00Z\"\n"
            )
        with open(os.path.join(proj_ws, ".we", "config.yaml"), "w") as f:
            f.write("theme: dark\n")
        with open(os.path.join(proj_ws, ".we", "models.yaml"), "w") as f:
            f.write(
                "default-model: proj/m2\nproviders:\n  proj:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:2\n"
                "    models:\n      m2: {}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, proj_ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/config --path .we/config.yaml theme gost")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("applied: config:theme=gost" in l for l in ls),
                5,
                "/config --path writes the project config.yaml",
            )
            with open(os.path.join(proj_ws, ".we", "config.yaml")) as f:
                proj_cfg = f.read()
            check("theme: gost" in proj_cfg, f"UI-077 project config.yaml not written: {proj_cfg[:200]!r}")
            check(not os.path.exists(os.path.join(agent_dir, "config.yaml")),
                  "UI-077 /config --path wrote the user config.yaml")
            tmux.send(session, text="/config --path .we/config.yaml theme")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "config:theme=gost" for l in ls),
                5,
                "/config --path reads the project value",
            )
            tmux.send(session, text="/config theme")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "config:theme=dark" for l in ls),
                5,
                "/config reads the user value",
            )
            tmux.send(session, text="/models --path .we/models.yaml provider list")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("proj ollama http://127.0.0.1:2 models=m2" in l for l in ls),
                5,
                "/models --path provider list reads the project models.yaml",
            )
            tmux.send(session, text="/mcp --scope project add projonly --command /bin/echo")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("mcp server added: projonly" in l for l in ls),
                5,
                "/mcp --scope project add writes the project mcp.yaml",
            )
            proj_mcp = os.path.join(proj_ws, ".we", "mcp.yaml")
            check(os.path.exists(proj_mcp), "UI-077 /mcp --scope project did not create .we/mcp.yaml")
            with open(proj_mcp) as f:
                check("projonly" in f.read(), "UI-077 project mcp.yaml missing the server")
            tmux.send(session, text="/mcp --scope project servers.projonly.command")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "mcp:servers.projonly.command=/bin/echo" for l in ls),
                5,
                "/mcp --scope project reads the project server leaf",
            )
            tmux.send(session, text="/mcp servers.projonly.command")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any('error: config: unknown mcp server "projonly"' in l for l in ls),
                5,
                "the user mcp.yaml does not contain the project server",
            )
            tmux.send(session, text="/mcp --scope project servers ")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("→ projonly.command") for l in ls),
                5,
                "/mcp --scope project expands the project server leaves",
            )
            check("<name>" not in "\n".join(lines), "UI-077 literal <name> offered for the project mcp servers")
            for _ in range(3):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
            time.sleep(0.05)
            tmux.send(session, text="/config --path .we/config.yaml ")
            lines = tmux.wait_until(
                session,
                lambda ls: any("(1/136)" in l for l in ls) and any(l.strip().startswith("→ show") for l in ls),
                5,
                "/config --path completes the addressed file leaves",
            )
            check("<name>" not in "\n".join(lines), "UI-077 literal template token offered by /config completion")
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-077 layout wider than 80")
            save_artifact("UI-077", session)
            return (
                "/config --path .we/config.yaml writes and reads the project file while /config keeps "
                "the user value; /models --path lists the project provider; /mcp --scope project adds, "
                "reads and completes the project server while the user mcp.yaml stays untouched"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-077", ui077)

    # UI-078 shared CLI applet operations in the TUI (INV-CFG-002, W-REQ-13,
    # D-130 5.5): /mcp enable|disable|expose and /permissions mode run the
    # same applet as the CLI and fail closed on unknown targets.
    def ui078():
        session = "weapp78"
        agent_dir = os.path.join(work, "agent_app78")
        os.makedirs(agent_dir, exist_ok=True)
        with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        with open(os.path.join(agent_dir, "mcp.yaml"), "w") as f:
            f.write("servers:\n  srv1:\n    url: https://example.com/mcp\n")
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent_dir)} "
            f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
        )
        tmux.new_session(session, cmd, ws, 80, 24)
        try:
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/mcp enable srv1")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("mcp server srv1: enabled" in l for l in ls),
                5,
                "/mcp enable runs the shared applet",
            )
            tmux.send(session, text="/mcp disable srv1")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("mcp server srv1: disabled" in l for l in ls),
                5,
                "/mcp disable runs the shared applet",
            )
            tmux.send(session, text="/mcp expose srv1 codemode")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("mcp server srv1 exposure: codemode" in l for l in ls),
                5,
                "/mcp expose runs the shared applet",
            )
            with open(os.path.join(agent_dir, "mcp.yaml")) as f:
                mcp_data = f.read()
            check("enabled: false" in mcp_data and "codemode" in mcp_data,
                  f"UI-078 mcp.yaml missing the applet writes: {mcp_data!r}")
            tmux.send(session, text="/mcp enable missing")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any('error: we mcp enable: unknown server "missing"' in l for l in ls),
                5,
                "/mcp enable fails closed on an unknown server",
            )
            tmux.send(session, text="/permissions mode")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "permission-mode: chat" for l in ls),
                5,
                "/permissions mode reads the current mode",
            )
            tmux.send(session, text="/permissions mode ask")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(plain_row(l) == "permission-mode: ask" for l in ls)
                and any(" ask " in l for l in ls),
                5,
                "/permissions mode ask applies the mode",
            )
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-078 layout wider than 80")
            save_artifact("UI-078", session)
            return (
                "/mcp enable, disable and expose run the shared CLI applet and write mcp.yaml, an "
                "unknown server fails closed, /permissions mode reads chat and /permissions mode ask "
                "applies the mode with the footer indicator"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-078", ui078)

    # UI-079 rich render fallback (TD-027): LaTeX and Mermaid fences fall back
    # to labelled source text, an @image stays a filename label, and no
    # terminal graphics protocol output (Kitty/iTerm2) is emitted even when
    # terminal.show-images is on; OSC 133 prompt markers stay in color mode
    def ui079():
        mock = MockRichMarkdownLLM()
        session = "werich79"
        agent79 = os.path.join(work, "agent_rich79")
        sessions79 = os.path.join(work, "sessions_rich79")
        ws79 = os.path.join(work, "ws_rich79")
        for d in (agent79, sessions79, ws79):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(ws79, "pic.png"), "wb") as f:
            f.write(base64.b64decode(
                "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
            ))
        with open(os.path.join(agent79, "config.yaml"), "w") as f:
            f.write(
                "permission-mode: full-access\ntheme: dark\nquiet-startup: true\n"
                "terminal:\n  showImages: true\n  images: auto\n"
                "markdown:\n  mermaid: off\n"
            )
        with open(os.path.join(agent79, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent79)} "
                f"WE_SESSION_DIR={shlex.quote(sessions79)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws79, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="render @pic.png please")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("RICH-MARKDOWN-DONE" in l for l in ls),
                10,
                "rich markdown answer",
            )
            text = "\n".join(strip_ansi(l) for l in lines)
            check("render @pic.png please" in text, f"UI-079 image mention label missing:\n{text}")
            check("[latex text fallback]" in text, f"UI-079 LaTeX fallback marker missing:\n{text}")
            check("x^2 + y^2 = r^2" in text, f"UI-079 LaTeX source text missing:\n{text}")
            check("[mermaid text fallback]" in text, f"UI-079 Mermaid fallback marker missing:\n{text}")
            check("graph TD" in text and "A-->B" in text, f"UI-079 Mermaid source text missing:\n{text}")
            check("inline code and bold and RICH-MARKDOWN-DONE" in text,
                  f"UI-079 inline markdown rendered wrong:\n{text}")
            check("1 (https://example.org/reference)" in text,
                  f"UI-079 named link has no visible URL under tmux:\n{text}")
            check("Copy link (Alt+L)" in text, "UI-079 link copy unavailable in fallback")
            ansi = "\n".join(tmux.capture(session, ansi=True))
            check("\x1b]8;" not in ansi, "UI-079 unexpected OSC 8 under tmux auto")
            check("\x1b[" in ansi, "UI-079 color capture has no SGR sequences")
            check("\\x1b_G" not in ansi and "]1337;" not in ansi,
                  "UI-079 terminal graphics escape emitted for an inline image")
            check(all(visible_len(l) <= 80 for l in lines), "UI-079 layout wider than 80")
            save_artifact("UI-079", session)
            return (
                "LaTeX/Mermaid fences render as labelled text fallback with their source, "
                "@pic.png stays a filename label, Markdown URL visible without OSC 8, no Kitty/iTerm2 "
                "graphics escapes, layout <=80"
            )
        finally:
            mock.close()
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-079", ui079)

    # UI-080 extension UI live (TD-027): Lua extension widgets/status/notify
    # from a command, blocking select dialog from an extension tool with the
    # focus restored after the answer
    def ui080():
        mock = MockExtensionDialogLLM()
        session = "weext80"
        agent80 = os.path.join(work, "agent_extui80")
        sessions80 = os.path.join(work, "sessions_extui80")
        ext80 = os.path.join(agent80, "ext", "uiprobe")
        for d in (agent80, sessions80, ext80):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(ext80, "manifest.yaml"), "w") as f:
            f.write(
                "name: uiprobe\nversion: 0.1.0\napi-version: \"1\"\nruntime: lua\n"
                "description:\n  en: uiprobe extension\n  ru: расширение uiprobe\n"
                "entry: main.lua\npermissions: {session-timers: true, session-tasks: true, exec: [cat], editor-read: true, editor-write: true, editor-submit: true}\nprovides: {hooks: [response_presented]}\n"
            )
        with open(os.path.join(ext80, "main.lua"), "w") as f:
            f.write(UI_PROBE_LUA)
        with open(os.path.join(agent80, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\n")
        with open(os.path.join(agent80, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        probe_env = dict(os.environ, HOME=home, WE_AGENT_DIR=agent80, PWD=ws)
        subprocess.run([bin_path, "trust", "allow", ws], cwd=ws, env=probe_env, check=True, stdout=subprocess.PIPE)
        for capability in ("session-timers", "session-tasks", "editor-read", "editor-write"):
            subprocess.run(
                [bin_path, "permissions", "allow", capability, "--scope", "project", "--resource", ext80],
                cwd=ws, env=probe_env, check=True, stdout=subprocess.PIPE,
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent80)} "
                f"WE_SESSION_DIR={shlex.quote(sessions80)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd + " --session-id ui-widget", ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/uiprobe")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("probe: command done" in l for l in ls)
                and any("probe widget below" in l for l in ls),
                6,
                "extension command widgets",
            )
            text = "\n".join(strip_ansi(l) for l in lines)
            check("probe: notify line" in text, f"UI-080 extension notify missing:\n{text}")
            check("probe widget above" in text and "probe widget below" in text,
                  f"UI-080 extension widgets missing:\n{text}")
            check("probe footer" in text and "probe-status" in text,
                  f"UI-080 extension footer/status missing:\n{text}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-080 command layout wider than 80")
            tmux.send(session, text="/uiprobe-idle")
            tmux.send(session, key="Enter")
            tmux.wait_text(session, "idle timer armed")
            tmux.wait_text(session, "idle widget ready")
            save_artifact("UI-080-idle-widget", session)
            tmux.wait_until(
                session,
                lambda ls: not any("idle widget ready" in l for l in ls)
                and any("probe widget below" in l for l in ls),
                6, "idle widget cleared without input",
            )
            tmux.send(session, key="C-q")
            tmux.wait_text(session, "run the probe tool")
            save_artifact("UI-080-delivery", session)
            for hit in (1, 2):
                tmux.send(session, key="C-q")
                tmux.wait_text(session, f"shortcut ctrl+q hit {hit}")
                tmux.wait_text(session, "run the probe tool!")
                save_artifact("UI-080-shortcut", session)
                tmux.send(session, key="C-z")
                tmux.wait_until(session, lambda ls: any("run the probe tool" in l for l in ls)
                                and not any("run the probe tool!" in l for l in ls), 4, "shortcut undo")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("probe dialog title" in l for l in ls)
                and any("alpha" in l for l in ls)
                and any("beta" in l for l in ls),
                10,
                "extension select dialog",
            )
            text = "\n".join(strip_ansi(l) for l in lines)
            check("→ alpha" in text, f"UI-080 dialog highlight missing:\n{text}")
            check("  beta" in text, f"UI-080 dialog option row missing:\n{text}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-080 dialog layout wider than 80")
            save_artifact("UI-080-dialog", session)
            tmux.send(session, text="2")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("probe: selected beta" in l for l in ls)
                and any("FINAL-AFTER-DIALOG" in l for l in ls),
                10,
                "extension dialog answer",
            )
            text = "\n".join(strip_ansi(l) for l in lines)
            check("probe dialog title" not in text, f"UI-080 dialog did not close:\n{text}")
            check("probe: selected beta" in text, f"UI-080 dialog answer missing:\n{text}")
            check("FINAL-AFTER-DIALOG" in text, f"UI-080 final answer missing:\n{text}")
            tmux.wait_text(session, "presented 1")
            check("Rendered" in text, f"UI-080 Markdown transform missing: {text}")
            # The editor regains focus after the dialog: typing lands there.
            tmux.send(session, text="after-dialog")
            lines = tmux.wait_until(
                session,
                lambda ls: any(strip_ansi(l).strip() == "after-dialog" for l in ls),
                5,
                "editor focus after the extension dialog",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-080 final layout wider than 80")
            check(any("presented 1" in l for l in lines), "UI-080 duplicate presentation on redraw")
            save_artifact("UI-080", session)
            return (
                "extension command renders notify/status/widgets/footer, the extension tool opens a "
                "blocking select dialog (→ alpha/  beta), '2'+Enter answers 'probe: selected beta', "
                "focus returns to the editor, layout <=80"
            )
        finally:
            mock.close()
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-080", ui080)

    # UI-081 extension overlay live (TD-027): a Lua extension draws a
    # non-blocking bordered overlay over the transcript and removes it
    def ui081():
        session = "weext81"
        agent81 = os.path.join(work, "agent_extov81")
        sessions81 = os.path.join(work, "sessions_extov81")
        ext81 = os.path.join(agent81, "ext", "uiprobe")
        for d in (agent81, sessions81, ext81):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(ext81, "manifest.yaml"), "w") as f:
            f.write(
                "name: uiprobe\nversion: 0.1.0\napi-version: \"1\"\nruntime: lua\n"
                "description:\n  en: uiprobe extension\n  ru: расширение uiprobe\n"
                "entry: main.lua\npermissions: {}\nprovides: {}\n"
            )
        with open(os.path.join(ext81, "main.lua"), "w") as f:
            f.write(UI_PROBE_LUA)
        with open(os.path.join(agent81, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent81)} "
                f"WE_SESSION_DIR={shlex.quote(sessions81)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/uiprobe-overlay")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("probe overlay line" in l for l in ls)
                and any("probe: overlay set" in l for l in ls),
                6,
                "extension overlay drawn",
            )
            rows = [strip_ansi(l) for l in lines]
            ov = next(i for i, l in enumerate(rows) if "probe overlay line" in l)
            check(rows[ov].count("│") >= 2, f"UI-081 overlay side borders missing: {rows[ov]!r}")
            check(ov > 0 and rows[ov - 1].count("┌") == 1 and rows[ov - 1].count("┐") == 1,
                  f"UI-081 overlay top border missing: {rows[ov - 1]!r}")
            check(ov + 1 < len(rows) and rows[ov + 1].count("└") == 1 and rows[ov + 1].count("┘") == 1,
                  f"UI-081 overlay bottom border missing: {rows[ov + 1]!r}")
            check(len(lines) == 24, f"UI-081 overlay changed the frame height: {len(lines)}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-081 overlay layout wider than 80")
            # A non-blocking overlay keeps the editor usable.
            tmux.send(session, text="still-typable")
            lines = tmux.wait_until(
                session,
                lambda ls: any(strip_ansi(l).strip() == "still-typable" for l in ls)
                and any("probe overlay line" in l for l in ls),
                5,
                "editor typing under a non-blocking overlay",
            )
            save_artifact("UI-081", session)
            tmux.send(session, key="C-c")
            tmux.send(session, text="/uiprobe-overlay-off")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("probe: overlay removed" in l for l in ls),
                6,
                "extension overlay removed",
            )
            rows = [strip_ansi(l) for l in lines]
            check(not any("probe overlay line" in l for l in rows),
                  "UI-081 overlay still visible after removeCustom")
            check(not any("┌" in l and "┐" in l and "─" * 5 in l for l in rows),
                  "UI-081 overlay box left behind after removeCustom")
            save_artifact("UI-081-off", session)
            return (
                "we.ui.custom draws a bordered centered overlay (top/side/bottom borders) without "
                "changing the 24-row frame, typing still reaches the editor (non-blocking), "
                "we.ui.removeCustom removes the overlay, layout <=80"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-081", ui081)

    # UI-082 clipboard paste (BUG 0081, D-144): Ctrl+V resolves the clipboard
    # like pi (files -> image -> text): text from the system utility, an image
    # saved as a temp file, and the terminal-paste hint when no clipboard
    # source is available
    def ui082():
        mock = MockLLM()
        session = "weclip82"
        session2 = "weclip82b"
        session3 = "weclip82c"
        agent82 = os.path.join(work, "agent_clip82")
        sessions82 = os.path.join(work, "sessions_clip82")
        agent82b = os.path.join(work, "agent_clip82b")
        sessions82b = os.path.join(work, "sessions_clip82b")
        agent82c = os.path.join(work, "agent_clip82c")
        sessions82c = os.path.join(work, "sessions_clip82c")
        stub_dir = os.path.join(work, "clip82_bin")
        img_stub_dir = os.path.join(work, "clip82_img_bin")
        empty_dir = os.path.join(work, "clip82_empty")
        for d in (agent82, sessions82, agent82b, sessions82b, agent82c, sessions82c,
                  stub_dir, img_stub_dir, empty_dir):
            os.makedirs(d, exist_ok=True)
        models_yaml = (
            f"default-model: mock/m1\nproviders:\n  mock:\n"
            f"    api: openai-completions\n"
            f"    base-url: http://127.0.0.1:{mock.port}/v1\n"
            f"    models:\n      m1: {{}}\n"
        )
        for agent_dir in (agent82, agent82c):
            with open(os.path.join(agent_dir, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\n")
            with open(os.path.join(agent_dir, "models.yaml"), "w") as f:
                f.write(models_yaml)
        with open(os.path.join(agent82b, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\n")
        with open(os.path.join(agent82b, "models.yaml"), "w") as f:
            f.write(
                "default-model: local/m\nproviders:\n  local:\n"
                "    api: ollama\n    base-url: http://127.0.0.1:1\n"
                "    models:\n      m: {}\n"
            )
        xclip = os.path.join(stub_dir, "xclip")
        with open(xclip, "w") as f:
            f.write("#!/bin/sh\nprintf 'UI082-CLIPBOARD'\n")
        os.chmod(xclip, 0o755)
        # Image stub: TARGETS offers image/png and the image read returns a
        # 1x1 PNG, mirroring `xclip -t image/png -o`.
        png_path = os.path.join(work, "clip82.png")
        with open(png_path, "wb") as f:
            f.write(base64.b64decode(
                "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8AAAwAB/AF+7l0AAAAASUVORK5CYII="
            ))
        img_xclip = os.path.join(img_stub_dir, "xclip")
        with open(img_xclip, "w") as f:
            f.write(
                "#!/bin/sh\n"
                'case "$*" in\n'
                "  *TARGETS*) printf 'TARGETS\\nimage/png\\n' ;;\n"
                f"  *image/png*) cat {shlex.quote(png_path)} ;;\n"
                "  *) exit 1 ;;\n"
                "esac\n"
            )
        os.chmod(img_xclip, 0o755)
        for s in (session, session2, session3):
            if tmux.has_session(s):
                tmux.kill_session(s)
        base_path = os.environ.get("PATH", "")
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent82)} "
                f"WE_SESSION_DIR={shlex.quote(sessions82)} DISPLAY=stub:0 WAYLAND_DISPLAY= XDG_SESSION_TYPE= "
                f"PATH={shlex.quote(stub_dir + ':' + base_path)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, key="C-v")
            lines = tmux.wait_until(
                session,
                lambda ls: any(strip_ansi(l).strip() == "UI082-CLIPBOARD" for l in ls),
                5,
                "clipboard text inserted into the editor",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-082 paste layout wider than 80")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: mock.count >= 1 and any(strip_ansi(l).strip().startswith("UI082-CLIPBOARD") for l in ls),
                10,
                "clipboard prompt submitted",
            )
            lines = tmux.wait_until(
                session,
                lambda ls: any("part1-part2" in strip_ansi(l) for l in ls),
                10,
                "mock answer after clipboard paste",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-082 submitted layout wider than 80")
            save_artifact("UI-082", session)

            cmd3 = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent82c)} "
                f"WE_SESSION_DIR={shlex.quote(sessions82c)} DISPLAY=stub:0 WAYLAND_DISPLAY= XDG_SESSION_TYPE= "
                f"PATH={shlex.quote(img_stub_dir + ':' + base_path)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session3, cmd3, ws, 80, 24)
            tmux.wait_text(session3, "sess:", 8)
            tmux.send(session3, key="C-v")
            lines = tmux.wait_until(
                session3,
                lambda ls: any(
                    re.match(r"^@/tmp/we-clipboard-[0-9A-Za-z]+\.png$", strip_ansi(l).strip())
                    for l in ls
                ),
                5,
                "clipboard image inserted as @temp-file",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-082 image paste layout wider than 80")
            tmux.send(session3, key="Enter")
            lines = tmux.wait_until(
                session3,
                lambda ls: any(
                    strip_ansi(l).strip().startswith("@/tmp/we-clipboard-") and ".png" in strip_ansi(l)
                    for l in ls
                ),
                10,
                "clipboard image prompt submitted with @path",
            )
            lines = tmux.wait_until(
                session3,
                lambda ls: any("part1-part2" in strip_ansi(l) for l in ls),
                10,
                "mock answer after clipboard image paste",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-082 image submit layout wider than 80")
            save_artifact("UI-082-image", session3)

            cmd2 = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent82b)} "
                f"WE_SESSION_DIR={shlex.quote(sessions82b)} DISPLAY= WAYLAND_DISPLAY= XDG_SESSION_TYPE= "
                f"PATH={shlex.quote(empty_dir)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session2, cmd2, ws, 80, 24)
            tmux.wait_text(session2, "sess:", 8)
            tmux.send(session2, key="C-v")
            lines = tmux.wait_until(
                session2,
                lambda ls: "clipboard unavailable: use terminal paste (Ctrl+Shift+V)" in "\n".join(strip_ansi(l) for l in ls),
                5,
                "clipboard unavailable hint",
            )
            tmux.send(session2, text="still-typable")
            lines = tmux.wait_until(
                session2,
                lambda ls: any(strip_ansi(l).strip() == "still-typable" for l in ls),
                5,
                "editor usable after clipboard hint",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-082 unavailable layout wider than 80")
            save_artifact("UI-082-unavailable", session2)
            return (
                "Ctrl+V pastes clipboard text from the system utility into the editor and Enter "
                "submits it; a clipboard image is saved as /tmp/we-clipboard-*.png and inserted as "
                "@path, so the submitted prompt carries the attachment (mock answer received); "
                "without a clipboard source the TUI shows 'clipboard unavailable: use terminal "
                "paste (Ctrl+Shift+V)' and typing still works; layout <=80"
            )
        finally:
            mock.close()
            for s in (session, session2, session3):
                if tmux.has_session(s):
                    tmux.kill_session(s)

    record("UI-082", ui082)

    # UI-083 inline image capability detection under tmux (D-148): tmux does
    # not forward inline images, so the attachment stays the [image <mime>]
    # text label and no Kitty (ESC _G) or iTerm2 (]1337;) graphics escape
    # reaches the frame even with terminal.showImages on
    def ui083():
        mock = MockLLM()
        session = "weimg83"
        agent83 = os.path.join(work, "agent_img83")
        sessions83 = os.path.join(work, "sessions_img83")
        ws83 = os.path.join(work, "ws_img83")
        for d in (agent83, sessions83, ws83):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(ws83, "pic.png"), "wb") as f:
            f.write(base64.b64decode(
                "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
            ))
        with open(os.path.join(agent83, "config.yaml"), "w") as f:
            f.write(
                "permission-mode: full-access\ntheme: dark\nquiet-startup: true\n"
                "terminal:\n  showImages: true\n  imageWidthCells: 20\n  images: auto\n"
            )
        with open(os.path.join(agent83, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: openai-completions\n"
                f"    base-url: http://127.0.0.1:{mock.port}/v1\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent83)} "
                f"WE_SESSION_DIR={shlex.quote(sessions83)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws83, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="look @pic.png")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("part1-part2" in l for l in ls),
                10,
                "answer after the image prompt",
            )
            text = "\n".join(strip_ansi(l) for l in lines)
            check("look @pic.png" in text, f"UI-083 image mention label missing:\n{text}")
            check("[image image/png]" in text, f"UI-083 inline image fallback label missing:\n{text}")
            ansi = "\n".join(tmux.capture(session, ansi=True))
            kitty = chr(27) + "_G"
            check(kitty not in ansi and "]1337;" not in ansi,
                  "UI-083 terminal graphics escape emitted inside tmux")
            check(all(visible_len(l) <= 80 for l in lines), "UI-083 layout wider than 80")
            save_artifact("UI-083", session)
            return (
                "under tmux inline images stay off: the attachment renders as the "
                "[image image/png] fallback label next to the @pic.png mention, no Kitty "
                "(ESC _G) or iTerm2 (]1337;) graphics escape is emitted, layout <=80"
            )
        finally:
            mock.close()
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-083", ui083)

    # UI-084 LaTeX Unicode rendering (D-148, plan 0099 S2): inline $...$ and
    # display $$...$$ in user/assistant text render as Unicode, not raw source
    def ui084():
        mock = MockLatexMathLLM()
        session = "wemath84"
        agent84 = os.path.join(work, "agent_math84")
        sessions84 = os.path.join(work, "sessions_math84")
        ws84 = os.path.join(work, "ws_math84")
        for d in (agent84, sessions84, ws84):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(agent84, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\n")
        with open(os.path.join(agent84, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent84)} "
                f"WE_SESSION_DIR={shlex.quote(sessions84)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws84, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="solve $E = mc^2$")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("MATH-UNICODE-DONE" in l for l in ls),
                10,
                "math answer",
            )
            text = "\n".join(strip_ansi(l) for l in lines)
            check("solve E = mc²" in text, f"UI-084 user inline math missing:\n{text}")
            check("Inline E = mc² solved." in text, f"UI-084 assistant inline math missing:\n{text}")
            check("─" in text, f"UI-084 display fraction bar missing:\n{text}")
            check("$E = mc^2$" not in text, f"UI-084 raw inline math leaked:\n{text}")
            check("\\frac" not in text, f"UI-084 raw display math leaked:\n{text}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-084 layout wider than 80")
            save_artifact("UI-084", session)
            return (
                "inline $...$ and display $$...$$ render as Unicode in user and "
                "assistant text (E = mc², stacked fraction), raw LaTeX absent, layout <=80"
            )
        finally:
            mock.close()
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-084", ui084)

    # UI-085 Mermaid Unicode rendering (D-148, plan 0099 S3): a fenced
    # mermaid flowchart in assistant text renders as Unicode art at <=80
    # columns, and markdown.mermaid off keeps the labelled text fallback.
    def ui085():
        mock = MockMermaidDiagramLLM()
        out_info = []
        for label, mermaid_cfg, want_art in (
            ("on", "", True),
            ("off", "markdown:\n  mermaid: off\n", False),
        ):
            session = "wemerm85" + label
            agent85 = os.path.join(work, "agent_merm85_" + label)
            sessions85 = os.path.join(work, "sessions_merm85_" + label)
            ws85 = os.path.join(work, "ws_merm85_" + label)
            for d in (agent85, sessions85, ws85):
                os.makedirs(d, exist_ok=True)
            with open(os.path.join(agent85, "config.yaml"), "w") as f:
                f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\n" + mermaid_cfg)
            with open(os.path.join(agent85, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{mock.port}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session(session):
                tmux.kill_session(session)
            try:
                cmd = (
                    f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent85)} "
                    f"WE_SESSION_DIR={shlex.quote(sessions85)} MOCK_KEY=test-key "
                    f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
                )
                tmux.new_session(session, cmd, ws85, 80, 24)
                tmux.wait_text(session, "sess:", 8)
                tmux.send(session, text="draw diagram")
                tmux.send(session, key="Enter")
                lines = tmux.wait_until(
                    session,
                    lambda ls: any("MERMAID-ART-DONE" in l for l in ls),
                    10,
                    "mermaid answer",
                )
                text = "\n".join(strip_ansi(l) for l in lines)
                check("draw diagram" in text, f"UI-085 user prompt missing:\n{text}")
                if want_art:
                    check("Start" in text and "Finish" in text,
                          f"UI-085 mermaid node labels missing:\n{text}")
                    check("┌" in text and "─" in text and "▶" in text,
                          f"UI-085 mermaid Unicode art missing:\n{text}")
                    check("graph LR" not in text and "[mermaid text fallback]" not in text,
                          f"UI-085 raw mermaid source leaked:\n{text}")
                    check("mermaid" not in text,
                          f"UI-085 mermaid fence leaked:\n{text}")
                else:
                    check("[mermaid text fallback]" in text,
                          f"UI-085 markdown.mermaid off fallback missing:\n{text}")
                    check("graph LR" in text and "A[Start] --> B[Finish]" in text,
                          f"UI-085 markdown.mermaid off source missing:\n{text}")
                    check("▶" not in text,
                          f"UI-085 markdown.mermaid off rendered art:\n{text}")
                check(all(visible_len(l) <= 80 for l in lines), "UI-085 layout wider than 80")
                save_artifact("UI-085" + ("" if want_art else "-off"), session)
                out_info.append(label)
            finally:
                if tmux.has_session(session):
                    tmux.kill_session(session)
        mock.close()
        return (
            "assistant mermaid flowchart renders Unicode art (Start/Finish, box "
            "and arrow, raw graph LR and mermaid fence absent, layout <=80); "
            "markdown.mermaid off keeps [mermaid text fallback] with raw source"
        )

    record("UI-085", ui085)

    # UI-086 /web on during Working applies to the current Run (TD-014, D-157):
    # the mock answers the first request slowly with a read tool_use, /web on is
    # typed while that request is in flight, and the second request must offer
    # web_search/web_fetch while the transcript states the immediate effect.
    def ui086():
        mock = MockWebToggleLLM()
        session = "webb86"
        agent86 = os.path.join(work, "agent_web86")
        sessions86 = os.path.join(work, "sessions_web86")
        ws86 = os.path.join(work, "ws_web86")
        for d in (agent86, sessions86, ws86):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(agent86, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\n")
        with open(os.path.join(agent86, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent86)} "
                f"WE_SESSION_DIR={shlex.quote(sessions86)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws86, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="start web run")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("Working" in l for l in ls),
                6,
                "Working during the first provider request",
            )
            tmux.send(session, text="/web on")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: "next model step" in " ".join(" ".join(ls).split()),
                6,
                "/web on immediate-effect message",
            )
            lines = tmux.wait_until(
                session,
                lambda ls: any("WEBTOGGLE-DONE" in l for l in ls),
                20,
                "web toggle answer",
            )
            text = " ".join("\n".join(strip_ansi(l) for l in lines).split())
            check("web tools ON" in text, f"UI-086 /web on confirmation missing:\n{text}")
            check("next model step" in text, f"UI-086 immediate-effect message missing:\n{text}")
            reqs = mock.request_bodies()
            check(len(reqs) >= 2, f"UI-086 requests={len(reqs)}, want >=2")
            tools1 = mock.tool_names(0)
            tools2 = mock.tool_names(1)
            check("web_search" not in tools1 and "web_fetch" not in tools1,
                  f"UI-086 request 1 offered web tools: {tools1}")
            check("web_search" in tools2 and "web_fetch" in tools2,
                  f"UI-086 request 2 missing web tools after /web on: {tools2}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-086 layout wider than 80")
            save_artifact("UI-086", session)
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()
        return (
            "first provider request offers no web_search/web_fetch; /web on sent "
            "while Working prints the immediate-effect confirmation and the next "
            "request of the same run offers web_search and web_fetch"
        )

    record("UI-086", ui086)

    def ui087():
        session = "filter87"
        root = os.path.join(work, "agent87")
        ext_dir = os.path.join(root, "ext", "review")
        os.makedirs(ext_dir)
        with open(os.path.join(ext_dir, "manifest.yaml"), "w") as f:
            f.write('name: review\nversion: 0.1.0\napi-version: "1"\nruntime: lua\n'
                    'entry: main.lua\ndescription: Review\nprovides:\n  hooks: [tool_call_before]\n')
        with open(os.path.join(ext_dir, "main.lua"), "w") as f:
            f.write('function tool_call_before(call) return {action="ask"} end\n')
        mock = MockToolFinalLLM(tool="read", resource="note.txt")
        try:
            with open(os.path.join(root, "models.yaml"), "w") as f:
                f.write(f'default-model: mock/m1\nproviders:\n  mock:\n    api: anthropic-messages\n'
                        f'    base-url: http://127.0.0.1:{mock.port}\n    api-key-env: MOCK_KEY\n'
                        '    models:\n      m1: {}\n')
            wd = os.path.join(work, "ws87")
            os.makedirs(wd)
            with open(os.path.join(wd, "note.txt"), "w") as f:
                f.write("READ-ONCE-OK")
            cmd = (f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(root)} "
                   f"MOCK_KEY=test-key TERM=xterm-256color {shlex.quote(bin_path)} tui --auto")
            tmux.new_session(session, cmd, wd, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="read note")
            tmux.send(session, key="Enter")
            tmux.wait_text(session, "1=once", 8)
            save_artifact("UI-087", session)
            tmux.send(session, text="31")
            tmux.wait_text(session, "FINAL-AFTER-TOOLS", 8)
            check("READ-ONCE-OK" in mock.request_bodies()[1], "missing approved read")
            check(not os.path.exists(os.path.join(root, "permissions.yaml")), "unexpected persistent grant")
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()
        return "Lua ask offers only a single approval under full-access"

    record("UI-087", ui087)

    def ui088():
        session = "table88"
        root = os.path.join(work, "agent88")
        os.makedirs(root)
        mock = MockMermaidDiagramLLM()
        mock.ANSWER = "| ID | Notes |\n| --- | --- |\n| 1 | " + "слово " * 18 + "|\n| 2 | ✅ |\n| 3 | 🖥 |"
        try:
            with open(os.path.join(root, "models.yaml"), "w") as f:
                f.write(f'default-model: mock/m1\nproviders:\n  mock:\n    api: anthropic-messages\n'
                        f'    base-url: http://127.0.0.1:{mock.port}\n    api-key-env: MOCK_KEY\n'
                        '    models:\n      m1: {}\n')
            cmd = (f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(root)} "
                   f"MOCK_KEY=test-key TERM=xterm-256color LANG=C.UTF-8 {shlex.quote(bin_path)} tui")
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="show table")
            tmux.send(session, key="Enter")
            for index, width in enumerate((80, 160, 80)):
                if index:
                    tmux.resize(session, width, 24)

                def fits(lines):
                    rows = [strip_ansi(line) for line in lines if "слово" in line]
                    # Compare actual frame columns against the ASCII header.
                    # The fixture has exactly one wide sign and one narrow sign;
                    # never infer their widths from the renderer under test.
                    def edge(label, extra):
                        for line in lines:
                            plain = strip_ansi(line)
                            if label in plain:
                                cells = plain.split("│")
                                if len(cells) >= 4:
                                    return len(cells[2]) + extra
                        return -1

                    header = edge("│ ID ", 0)
                    return (len(rows) == (1 if width == 160 else 2)
                            and sum(row.count("слово") for row in rows) == 18
                            and header > 0 and edge("│ 2  │ ✅", 1) == header
                            and edge("│ 3  │ 🖥", 0) == header
                            and all(row.count("│") >= 3 for row in rows)
                            and len({row.rfind("│") for row in rows}) == 1
                            and any("┌" in line and "┐" in line for line in lines)
                            and any("└" in line and "┘" in line for line in lines))

                tmux.wait_until(session, fits, 10, f"intact table at {width}")
                save_artifact(f"UI-088-{index}", session)
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()
        return "Markdown cells wrap and reflow at 80/160/80 without losing words"

    record("UI-088", ui088)

    def ui089():
        session = "settings89"
        root = os.path.join(work, "agent89")
        os.makedirs(os.path.join(root, "ext"))
        shutil.copyfile(os.path.join(agent, "models.yaml"), os.path.join(root, "models.yaml"))
        shutil.copytree(os.path.join(ROOT, "extensions", "beep"), os.path.join(root, "ext", "beep"))
        cmd = (f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(root)} "
               f"TERM=xterm-256color {shlex.quote(bin_path)} tui --no-extensions --no-mcp")
        try:
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/ext config beep vol")
            tmux.send(session, key="Tab")
            tmux.wait_text(session, "/ext config beep volume", 5)
            tmux.send(session, text=" 32768")
            tmux.send(session, key="Enter")
            tmux.send(session, text="/ext config beep")
            tmux.send(session, key="Enter")
            tmux.wait_text(session, "volume = 32768 (user)", 5)
            tmux.send(session, text="/ext config beep --unset volume")
            tmux.send(session, key="Enter")
            tmux.send(session, text="/ext config beep")
            tmux.send(session, key="Enter")
            tmux.wait_text(session, "volume = 65536 (default)", 5)
            save_artifact("UI-089", session)
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
        return "Lua settings complete, save and reset without loading extensions"

    record("UI-089", ui089)

    # UI-090 TD-020: Alt+C copies the masked subagent task prompt; a closed
    # finished tab stays as bounded in-session history (hidden from the tab
    # bar and badge, listed in the picker with status closed, readable
    # read-only, dropped by Alt+W) (REQ-TUI-036, REQ-TUI-043).
    def ui090():
        mock = MockSubagentLLM()
        session = "wesub90"
        sub_agent = os.path.join(work, "agent_sub90")
        sessions_dir = os.path.join(work, "sessions_sub90")
        stub_dir = os.path.join(work, "sub90_bin")
        clip_out = os.path.join(work, "sub90_clip.txt")
        for d in (stub_dir, os.path.join(sub_agent, "agents"), sessions_dir):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(sub_agent, "agents", "helper.md"), "w") as f:
            f.write("---\nname: helper\ndescription: helper role\n---\nBe brief.\n")
        with open(os.path.join(sub_agent, "agents", "reviewer.md"), "w") as f:
            f.write("---\nname: reviewer\ndescription: reviewer role\n---\nReview.\n")
        with open(os.path.join(sub_agent, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 5\n")
        with open(os.path.join(sub_agent, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        xclip = os.path.join(stub_dir, "xclip")
        with open(xclip, "w") as f:
            f.write("#!/bin/sh\ncat > " + shlex.quote(clip_out) + "\n")
        os.chmod(xclip, 0o755)
        base_path = os.environ.get("PATH", "")
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(sub_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"DISPLAY=stub:0 WAYLAND_DISPLAY= XDG_SESSION_TYPE= "
                f"PATH={shlex.quote(stub_dir + ':' + base_path)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="delegate work")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("sub:2/2" in l for l in ls)
                and any("1 main | 2 s1 helper ● | 3 s2 reviewer ●" in l for l in ls),
                10,
                "subagents start for TD-020 check",
            )
            mock.release_first.set()
            tmux.wait_until(
                session,
                lambda ls: any("sub:1/2" in l for l in ls)
                and any("1 main | 2 s1 helper ✓ | 3 s2 reviewer ●" in l for l in ls),
                10,
                "first subagent finished for TD-020 check",
            )
            # Open the finished subagent tab and copy its task prompt (Alt+C).
            tmux.send(session, key="M-a")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("subagents>") for l in ls)
                and any("s1 helper" in l for l in ls),
                5,
                "picker for TD-020 check",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("sub:s1 role:helper" in l for l in ls),
                5,
                "observed finished subagent s1",
            )
            tmux.send(session, key="M-c")

            def copied_prompt(ls):
                if not os.path.exists(clip_out):
                    return False
                with open(clip_out) as f:
                    return "first task" in f.read()

            tmux.wait_until(
                session,
                copied_prompt,
                5,
                "Alt+C copies the subagent task prompt to the clipboard",
            )
            # Back to main and close the finished tab: it becomes closed
            # history, hidden from the tab bar and the badge counter.
            tmux.send(session, key="Escape")
            tmux.wait_until(
                session,
                lambda ls: any(l.startswith(ws + " ") for l in ls),
                5,
                "back to main before closing the finished tab",
            )
            tmux.send(session, key="M-w")
            lines = tmux.wait_until(
                session,
                lambda ls: any("sub:1/1" in l for l in ls)
                and any("1 main | 2 s2 reviewer ●" in l for l in ls)
                and not any("s1 helper" in l for l in ls),
                5,
                "closed finished s1 tab hidden from the tab bar and badge",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-090 closed layout wider than 80")
            # The closed entry is still listed in the picker with status closed.
            tmux.send(session, key="M-a")
            lines = tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("subagents>") for l in ls)
                and any("s1 helper closed" in strip_ansi(l) for l in ls),
                5,
                "picker lists the closed entry with status closed",
            )
            check(any("s2 reviewer running" in strip_ansi(l) for l in lines),
                  "UI-090 picker lost the running subagent")
            check(all(visible_len(l) <= 80 for l in lines), "UI-090 picker layout wider than 80")
            # Enter opens the closed entry read-only with its kept transcript.
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("sub:s1 role:helper" in l for l in ls)
                and any("status:closed" in l for l in ls),
                5,
                "closed history entry opens read-only with status closed",
            )
            check(any("SUB1-DONE" in strip_ansi(l) for l in lines),
                  "UI-090 closed entry lost its retained transcript")
            # Alt+W on the open closed entry drops it from the history.
            tmux.send(session, key="M-w")
            tmux.wait_until(
                session,
                lambda ls: any(l.startswith(ws + " ") for l in ls)
                and any("1 main | 2 s2 reviewer ●" in l for l in ls),
                5,
                "Alt+W drops the closed history entry and returns to main",
            )
            tmux.send(session, key="M-a")
            lines = tmux.wait_until(
                session,
                lambda ls: any("subagents> 1/1" in strip_ansi(l) for l in ls),
                5,
                "picker counter shows only the active subagent after the drop",
            )
            check(not any("s1 helper" in strip_ansi(l) for l in lines),
                  "UI-090 dropped closed entry still listed in the picker")
            save_artifact("UI-090", session)
            return ("Alt+C copies the subagent prompt; a closed tab stays as closed history "
                    "(hidden from tabs/badge, picker closed, read-only, dropped by Alt+W)")
        finally:
            mock.release_first.set()
            mock.release_second.set()
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()

    record("UI-090", ui090)

    # UI-091 TD-026: the beep Lua extension plays through the TUI path:
    # agent_settled -> two-tone beep.wav, subagent_end -> one-tone pip.wav,
    # via a stub paplay that records argv (no real audio device); the
    # extension volume setting is passed as --volume.
    def ui091():
        mock = MockSubagentLLM()
        session = "wesound91"
        agent91 = os.path.join(work, "agent_sound91")
        sessions91 = os.path.join(work, "sessions_sound91")
        # The shipped beep manifest allows fs read/write under /run/user only,
        # so the runtime dir must live in the real user runtime root.
        run_root = os.environ.get("XDG_RUNTIME_DIR") or ("/run/user/%d" % os.getuid())
        runtime91 = os.path.join(run_root, "we-tui91-%d" % os.getpid())
        stub91 = os.path.join(work, "sound91_bin")
        log91 = os.path.join(work, "paplay91.log")
        for d in (agent91, sessions91, stub91, os.path.join(agent91, "agents")):
            os.makedirs(d, exist_ok=True)
        try:
            os.makedirs(runtime91, mode=0o700, exist_ok=True)
        except OSError as exc:
            raise CheckFail(f"UI-091 cannot create a runtime dir under {run_root}: {exc}")
        shutil.copytree(os.path.join(ROOT, "extensions", "beep"),
                        os.path.join(agent91, "ext", "beep"))
        with open(os.path.join(agent91, "agents", "helper.md"), "w") as f:
            f.write("---\nname: helper\ndescription: helper role\n---\nBe brief.\n")
        with open(os.path.join(agent91, "agents", "reviewer.md"), "w") as f:
            f.write("---\nname: reviewer\ndescription: reviewer role\n---\nReview.\n")
        with open(os.path.join(agent91, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 5\n")
        with open(os.path.join(agent91, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        paplay = os.path.join(stub91, "paplay")
        qlog = shlex.quote(log91)
        with open(paplay, "w") as f:
            f.write(
                "#!/bin/sh\n"
                f"printf 'ARGS:' >> {qlog}\n"
                f"for a in \"$@\"; do printf ' [%s]' \"$a\" >> {qlog}; done\n"
                f"printf '\\n' >> {qlog}\n"
                "exit 0\n"
            )
        os.chmod(paplay, 0o755)
        base_path = os.environ.get("PATH", "")
        env = dict(os.environ)
        env.update({
            "HOME": home,
            "WE_AGENT_DIR": agent91,
            "WE_SESSION_DIR": sessions91,
            "MOCK_KEY": "test-key",
            "XDG_RUNTIME_DIR": runtime91,
            "PULSE_SERVER": "",
            "PATH": stub91 + ":" + base_path,
            "TERM": "xterm-256color",
            "NO_COLOR": "",
            "LANG": "C.UTF-8",
        })
        # Set the extension volume parameter without loading Lua (we.settings).
        setvol = subprocess.run(
            [bin_path, "ext", "config", "beep", "volume", "32768"],
            env=env, cwd=ws, capture_output=True, text=True, timeout=20,
        )
        if setvol.returncode != 0:
            raise CheckFail("UI-091 ext config beep volume failed: " +
                            setvol.stdout + setvol.stderr)

        def paplay_log():
            if not os.path.exists(log91):
                return ""
            with open(log91) as f:
                return f.read()

        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent91)} "
                f"WE_SESSION_DIR={shlex.quote(sessions91)} MOCK_KEY=test-key "
                f"XDG_RUNTIME_DIR={shlex.quote(runtime91)} PULSE_SERVER= "
                f"PATH={shlex.quote(stub91 + ':' + base_path)} "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            check(paplay_log() == "", "UI-091 beep played before any agent event")
            tmux.send(session, text="delegate work")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("sub:2/2" in l for l in ls)
                and any("1 main | 2 s1 helper ● | 3 s2 reviewer ●" in l for l in ls),
                10,
                "subagents started for the sound check",
            )
            mock.release_first.set()
            tmux.wait_until(
                session,
                lambda ls: "pip.wav" in paplay_log(),
                10,
                "subagent_end plays one short pip (pip.wav) via paplay",
            )
            check(paplay_log().count("ARGS:") == 1,
                  f"UI-091 paplay calls before agent_settled: {paplay_log()!r}")
            mock.release_second.set()
            lines = tmux.wait_until(
                session,
                lambda ls: "ALL-DONE" in strip_ansi("\n".join(ls))
                and "beep.wav" in paplay_log(),
                10,
                "agent_settled plays the two-tone beep.wav after the turn settles",
            )
            log = paplay_log()
            check(log.count("ARGS:") == 3,
                  f"UI-091 paplay call count = {log.count('ARGS:')}, want 3 (2 pips + 1 beep): {log!r}")
            pip = os.path.join(runtime91, "pip.wav")
            beep = os.path.join(runtime91, "beep.wav")
            check(log.count("[" + pip + "]") == 2,
                  f"UI-091 expected one pip per finished subagent: {log!r}")
            check(log.count("[" + beep + "]") == 1,
                  f"UI-091 expected exactly one completion beep: {log!r}")
            for want in (f"--server=unix:{os.path.join(runtime91, 'pulse', 'native')}",
                         "--client-name=we-beep", "--volume=32768"):
                check(want in log, f"UI-091 paplay args missing {want}: {log!r}")
            for path in (beep, pip):
                if not os.path.exists(path):
                    raise CheckFail(f"UI-091 generated WAV missing: {path}")
                with open(path, "rb") as f:
                    head = f.read(12)
                check(head[:4] == b"RIFF" and head[8:12] == b"WAVE" and os.path.getsize(path) > 44,
                      f"UI-091 generated {os.path.basename(path)} is not a WAV file")
            check(all(visible_len(l) <= 80 for l in lines), "UI-091 layout wider than 80")
            save_artifact("UI-091", session)
            return ("agent_settled beeps beep.wav and subagent_end pips pip.wav via paplay "
                    "(stub; WAV generated in the runtime dir; --volume=32768 from the "
                    "extension setting, --server unix socket); layout <=80")
        finally:
            mock.release_first.set()
            mock.release_second.set()
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()
            shutil.rmtree(runtime91, ignore_errors=True)

    record("UI-091", ui091)

    # UI-092 plan-mode: /plan on shows the widget above the editor and blocks
    # write tools; /plan off restores write and clears the widget.
    def ui092():
        session = "weplan92"
        agent92 = os.path.join(work, "agent_plan92")
        sessions92 = os.path.join(work, "sessions_plan92")
        ws92 = os.path.join(work, "ws_plan92")
        for d in (agent92, sessions92, ws92):
            os.makedirs(d, exist_ok=True)
        shutil.copytree(os.path.join(ROOT, "extensions", "plan-mode"),
                        os.path.join(agent92, "ext", "plan-mode"))
        with open(os.path.join(agent92, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 5\n")
        calls92 = []
        lock92 = threading.Lock()

        class PlanHandler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                self.rfile.read(n)
                with lock92:
                    calls92.append(1)
                    num = len(calls92)
                if num in (1, 3):
                    body = "x" if num == 1 else "good"
                    content = [{"type": "tool_use", "id": f"call_w{num}", "name": "write",
                                "input": {"path": "note.txt", "content": body}}]
                    stop = "tool_use"
                else:
                    text = "PLAN-BLOCKED" if num == 2 else "WRITE-DONE"
                    content = [{"type": "text", "text": text}]
                    stop = "end_turn"
                payload = json.dumps({
                    "id": f"msg_plan_{num}", "type": "message", "role": "assistant",
                    "model": "m1", "content": content, "stop_reason": stop,
                    "usage": {"input_tokens": 5, "output_tokens": 2},
                })
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload.encode())

        srv92 = http.server.ThreadingHTTPServer(("127.0.0.1", 0), PlanHandler)
        th92 = threading.Thread(target=srv92.serve_forever, daemon=True)
        th92.start()
        try:
            with open(os.path.join(agent92, "models.yaml"), "w") as f:
                f.write(
                    f"default-model: mock/m1\nproviders:\n  mock:\n"
                    f"    api: anthropic-messages\n"
                    f"    base-url: http://127.0.0.1:{srv92.server_address[1]}\n"
                    f"    api-key-env: MOCK_KEY\n"
                    f"    models:\n      m1: {{}}\n"
                )
            if tmux.has_session(session):
                tmux.kill_session(session)
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent92)} "
                f"WE_SESSION_DIR={shlex.quote(sessions92)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws92, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="/plan on")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("Plan mode: planning (no steps yet)" in strip_ansi(l) for l in ls),
                6,
                "plan mode widget above the editor",
            )
            widget_rows = [i for i, l in enumerate(lines)
                           if "Plan mode: planning (no steps yet)" in strip_ansi(l)]
            check(widget_rows and widget_rows[0] < 19,
                  f"UI-092 plan widget not above the editor: rows={widget_rows}")
            check(all(visible_len(l) <= 80 for l in lines), "UI-092 layout wider than 80")
            tmux.send(session, text="change it")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: len(calls92) >= 2 and any("PLAN-BLOCKED" in strip_ansi(l) for l in ls)
                and not any("Working" in l for l in ls),
                8,
                "plan mode turn finished",
            )
            check(not os.path.exists(os.path.join(ws92, "note.txt")),
                  "UI-092 plan mode allowed write tool to create note.txt")
            check(len(calls92) == 2, f"UI-092 model calls in plan turn = {len(calls92)}, want 2")
            tmux.send(session, text="/plan off")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("Plan mode off. Full tool access restored." in strip_ansi(l) for l in ls)
                and not any("Plan mode: planning" in strip_ansi(l) for l in ls),
                6,
                "plan mode off clears the widget",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-092 layout wider than 80 after off")
            tmux.send(session, text="write it")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: len(calls92) >= 4 and any("WRITE-DONE" in strip_ansi(l) for l in ls)
                and not any("Working" in l for l in ls),
                8,
                "normal mode write turn finished",
            )
            note = os.path.join(ws92, "note.txt")
            if not os.path.exists(note):
                raise CheckFail("UI-092 write after /plan off did not create note.txt")
            with open(note) as f:
                data = f.read()
            check(data == "good", f"UI-092 note.txt = {data!r}, want 'good'")
            check(all(visible_len(l) <= 80 for l in tmux.capture(session)),
                  "UI-092 final layout wider than 80")
            save_artifact("UI-092", session)
            return ("/plan on shows the plan widget above the editor and blocks write "
                    "in the TUI (note.txt absent); /plan off clears the widget and the "
                    "next write succeeds; layout <=80")
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            srv92.shutdown()
            srv92.server_close()

    record("UI-092", ui092)

    # UI-093: /cd changes the session workspace for tools, config and footer;
    # TAB completes directories and ~ expands to the home directory.
    def ui093():
        def clear_cd_editor():
            for _ in range(4):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
                tmux.send(session, key="BSpace")
            time.sleep(0.03)
        mock = MockToolFinalLLM(tool="bash", resource="pwd > where.txt")
        cd_ws = os.path.join(work, "ws-cd")
        proj = os.path.join(cd_ws, "proj")
        home_proj = os.path.join(home, "cdhome")
        os.makedirs(proj, exist_ok=True)
        os.makedirs(home_proj, exist_ok=True)
        alias = os.path.join(home, "cdalias")
        os.symlink(proj, alias)
        alias_display = "~/" + os.path.basename(alias)
        with open(os.path.join(proj, "marker.txt"), "w") as f:
            f.write("marker\n")
        cd_agent = os.path.join(work, "agent_cd")
        os.makedirs(cd_agent, exist_ok=True)
        with open(os.path.join(cd_agent, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nquiet-startup: true\n")
        with open(os.path.join(cd_agent, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        session = "wecd"
        if tmux.has_session(session):
            tmux.kill_session(session)
        cmd = (
            f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(cd_agent)} "
            f"MOCK_KEY=test-key TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 "
            f"{shlex.quote(bin_path)} tui"
        )
        try:
            # Compare shell startup and both CLI workdir forms with an in-TUI switch.
            for startup, start_dir in (
                (f"cd {shlex.quote(alias)} && {cmd}", cd_ws),
                (cmd.removesuffix(" tui") + f" -C {shlex.quote(alias)}", cd_ws),
                (cmd.removesuffix(" tui") + f" --workdir={shlex.quote(alias)} tui", cd_ws),
            ):
                tmux.new_session(session, startup, start_dir, 80, 24)
                tmux.wait_until(session, lambda ls: any(l.startswith(alias_display + " ") for l in ls),
                                3, "logical footer at startup")
                tmux.kill_session(session)
            tmux.new_session(session, cmd, cd_ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            # TAB completes directories only under the current workspace.
            tmux.send(session, text="/cd pr")
            lines = tmux.wait_until(
                session,
                lambda ls: any("proj/" in l for l in ls) and any("(1/1)" in l for l in ls),
                3,
                "/cd TAB completion menu",
            )
            check(any("proj/" in l for l in lines), "UI-093 /cd completion missing proj/")
            tmux.send(session, key="Tab")
            tmux.wait_until(
                session,
                lambda ls: any("/cd proj/" in l for l in ls),
                2,
                "/cd TAB accept",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().rstrip("┃│ ").strip() == "cwd: " + proj for l in ls),
                3,
                "/cd proj output",
            )
            tmux.wait_until(
                session,
                lambda ls: any(l.startswith(proj + " ") for l in ls),
                3,
                "/cd footer directory",
            )
            clear_cd_editor()
            tmux.send(session, text="/cd " + alias_display)
            tmux.send(session, key="Enter")
            tmux.wait_until(session, lambda ls: any(l.startswith(alias_display + " ") for l in ls),
                            3, "logical footer after /cd to the same workspace")
            clear_cd_editor()
            tmux.send(session, text="/pwd")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().rstrip("┃│ ").strip() == proj for l in ls),
                3,
                "/pwd after /cd",
            )
            clear_cd_editor()
            tmux.send(session, text="/ls")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("marker.txt" in l for l in ls),
                3,
                "/ls in switched directory",
            )
            clear_cd_editor()
            tmux.send(session, text="run bash")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("FINAL-AFTER-TOOLS" in l for l in ls),
                8,
                "mock turn after /cd",
            )
            deadline = time.time() + 5
            where = os.path.join(proj, "where.txt")
            while time.time() < deadline and not os.path.exists(where):
                time.sleep(0.05)
            check(os.path.exists(where), "UI-093 bash tool did not run in /cd directory")
            check(not os.path.exists(os.path.join(cd_ws, "where.txt")),
                  "UI-093 bash tool wrote into the old directory")
            with open(where) as f:
                got = f.read().strip()
            check(got == proj, f"UI-093 bash pwd = {got!r}, want {proj!r}")
            # TAB completes ~/ homes, and bare /cd returns to the home directory.
            clear_cd_editor()
            tmux.send(session, text="/cd ~/cdhome")
            tmux.wait_until(
                session,
                lambda ls: any("~/cdhome/" in l for l in ls) and any("(1/1)" in l for l in ls),
                3,
                "/cd tilde TAB completion menu",
            )
            tmux.send(session, key="Tab")
            tmux.wait_until(
                session,
                lambda ls: any("/cd ~/cdhome/" in l for l in ls),
                2,
                "/cd tilde TAB accept",
            )
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().rstrip("┃│ ").strip() == "cwd: " + home_proj for l in ls),
                3,
                "/cd tilde output",
            )
            clear_cd_editor()
            tmux.send(session, text="/cd")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().rstrip("┃│ ").strip() == "cwd: " + home for l in ls),
                3,
                "/cd bare home output",
            )
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-093 layout wider than 80")
            save_artifact("UI-093", session)
            return ("/cd TAB completes directories and ~/; startup and /cd preserve the logical footer; "
                    "/pwd, /ls and bash use the physical directory; bare /cd returns home")
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()

    record("UI-093", ui093)

    # UI-094: /ext mirrors we ext management commands (BUG 0101, REQ-TUI-045):
    # list, disable/enable, uninstall confirmation and removal share the CLI
    # applet and persist the same state.
    def ui094():
        session = "weext94"
        root = os.path.join(work, "agent_ext94")
        os.makedirs(os.path.join(root, "ext", "demo"), exist_ok=True)
        shutil.copyfile(os.path.join(agent, "models.yaml"), os.path.join(root, "models.yaml"))
        with open(os.path.join(root, "ext", "demo", "manifest.yaml"), "w") as f:
            f.write(
                "name: demo\nversion: 1.0.0\napi-version: \"1\"\nruntime: lua\n"
                "entry: main.lua\ndescription: Parity test\npermissions: {}\n"
            )
        with open(os.path.join(root, "ext", "demo", "main.lua"), "w") as f:
            f.write("function register() return {} end\n")
        cmd = (f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(root)} "
               f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 "
               f"{shlex.quote(bin_path)} tui --no-extensions --no-mcp")
        try:
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            clear94 = lambda: [tmux.send(session, key="C-u"), tmux.send(session, key="C-k"),
                               tmux.send(session, key="BSpace"), time.sleep(0.03)]
            for _ in range(4):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
                tmux.send(session, key="BSpace")
            tmux.send(session, text="/help /ext")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("Command: /ext" in l for l in ls)
                and any("list|enable|disable|uninstall" in l for l in ls),
                5,
                "/help /ext usage",
            )
            clear94()
            tmux.send(session, text="/ext list")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("demo" in l and "lua" in l and "ok" in l for l in ls),
                5,
                "/ext list output",
            )
            clear94()
            tmux.send(session, text="/ext disable demo")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("extension disabled: demo" in l for l in ls),
                5,
                "/ext disable output",
            )
            state_path = os.path.join(root, "extensions.yaml")
            deadline = time.time() + 3
            state = ""
            while time.time() < deadline:
                if os.path.exists(state_path):
                    with open(state_path) as f:
                        state = f.read()
                    if "demo: false" in state:
                        break
                time.sleep(0.05)
            check("demo: false" in state, f"UI-094 disable state not persisted: {state!r}")
            clear94()
            tmux.send(session, text="/ext enable demo")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("extension enabled: demo" in l for l in ls),
                5,
                "/ext enable output",
            )
            clear94()
            tmux.send(session, text="/ext uninstall demo")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("confirm: run" in l and "/ext uninstall demo --yes" in l for l in ls),
                5,
                "/ext uninstall confirmation",
            )
            check(os.path.exists(os.path.join(root, "ext", "demo")),
                  "UI-094 uninstall without --yes removed extension")
            clear94()
            tmux.send(session, text="/ext uninstall demo --yes")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("extension uninstalled: demo" in l for l in ls),
                5,
                "/ext uninstall output",
            )
            deadline = time.time() + 3
            while time.time() < deadline and os.path.exists(os.path.join(root, "ext", "demo")):
                time.sleep(0.05)
            check(not os.path.exists(os.path.join(root, "ext", "demo")),
                  "UI-094 uninstall --yes did not remove extension")
            clear94()
            tmux.send(session, text="/ext enable")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("usage: /ext enable <name>" in l for l in ls),
                5,
                "/ext enable usage",
            )
            lines = tmux.capture(session)
            check(all(visible_len(l) <= 80 for l in lines), "UI-094 layout wider than 80")
            save_artifact("UI-094", session)
            return "/ext list/disable/enable/uninstall (confirm + --yes) mirror we ext and persist state"
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-094", ui094)

    # UI-095 redaction footer indicator source and compact form (BUG 0099):
    # project policy overrides user policy, the footer marker matches
    # /redaction status source, and the compact footer keeps the marker
    # without dropping the context suffix.
    def ui095():
        session = "wered95"
        root = os.path.join(work, "agent_red95")
        os.makedirs(root, exist_ok=True)
        shutil.copyfile(os.path.join(agent, "models.yaml"), os.path.join(root, "models.yaml"))
        with open(os.path.join(root, "config.yaml"), "w") as f:
            f.write("redaction:\n  policy: send\n")
        canonical_ws = os.path.realpath(short_ws)
        with open(os.path.join(root, "redaction.yaml"), "w") as f:
            f.write("projects:\n  " + shlex.quote(canonical_ws) + ":\n    policy: mask\n")
        cmd = (f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(root)} "
               f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 "
               f"{shlex.quote(bin_path)} tui --no-extensions --no-mcp")
        try:
            tmux.new_session(session, cmd, short_ws, 80, 24)
            lines = tmux.wait_until(
                session,
                lambda ls: any("mask/project" in l for l in ls),
                8,
                "project redaction marker in full footer",
            )
            check(not any("mask/global" in l or "send/global" in l for l in lines),
                  "UI-095 footer marker kept the stale global scope")
            for _ in range(4):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
                tmux.send(session, key="BSpace")
            tmux.send(session, text="/redaction status")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("effective-policy: mask" in l for l in ls)
                and any("effective-source: project" in l for l in ls),
                5,
                "/redaction status project source",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-095 full layout wider than 80")
            tmux.resize(session, 60, 24)
            lines = tmux.wait_until(
                session,
                lambda ls: any("mask/project" in l and estimated_context.search(l) for l in ls),
                5,
                "compact footer marker and context",
            )
            check(all(visible_len(l) <= 60 for l in lines), "UI-095 compact layout wider than 60")
            for _ in range(4):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
                tmux.send(session, key="BSpace")
            tmux.send(session, text="/redaction reset project")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("send/user" in l for l in ls),
                5,
                "user redaction marker after project reset",
            )
            for _ in range(4):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
                tmux.send(session, key="BSpace")
            tmux.send(session, text="/redaction status")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("effective-policy: send" in l for l in ls)
                and any("effective-source: user" in l for l in ls)
                and any("send/user" in l for l in ls),
                5,
                "user redaction status and footer marker",
            )
            check(all(visible_len(l) <= 60 for l in lines), "UI-095 compact user layout wider than 60")
            save_artifact("UI-095", session)
            return (
                "project policy shows mask/project matching /redaction status "
                "at 80x24 and in the 60-column compact footer with context; resetting "
                "the project policy falls back to send/user"
            )
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-095", ui095)

    def ui096():
        session = "wehb96"
        root = os.path.join(work, "agent_hb96")
        os.makedirs(root, exist_ok=True)
        shutil.copyfile(os.path.join(agent, "models.yaml"), os.path.join(root, "models.yaml"))
        with open(os.path.join(root, "config.yaml"), "w") as f:
            f.write("theme: dark\nquiet-startup: true\n")
        cmd = (f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(root)} "
               f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 "
               f"{shlex.quote(bin_path)} tui --no-extensions --no-mcp")
        try:
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            for _ in range(4):
                tmux.send(session, key="C-u")
                tmux.send(session, key="C-k")
                tmux.send(session, key="BSpace")
            time.sleep(0.03)
            tmux.send(session, text="/handbook redaction")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("handbook:" in l for l in ls)
                and any("Sensitive data masking" in l for l in ls),
                6,
                "handbook pager content and status",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-096 pager layout wider than 80")
            tmux.send(session, text="/")
            tmux.send(session, text="surrogate")
            tmux.send(session, key="Enter")
            lines = tmux.wait_until(
                session,
                lambda ls: any("handbook:" in l and "surrogate (" in l for l in ls),
                5,
                "handbook pager search status",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-096 search layout wider than 80")
            check(len(lines) == 24 and lines[22].startswith("handbook:") and lines[23].endswith("q close"),
                  "UI-096 status and shortcuts must occupy separate rows")
            ansi = tmux.capture(session, ansi=True)
            for key in ("/", "n", "N", "g", "G", "q"):
                check(f"\x1b[1m{key}\x1b[0m" in ansi[23], f"UI-096 shortcut {key} is not bold")
            check(any(re.search(r"\x1b\[(?:\d+;)*7(?:;\d+)*msurrogate", line, re.I) for line in ansi[:22]),
                  "UI-096 match does not start with reverse video")
            save_artifact("UI-096-search", session)
            tmux.send(session, text="n")
            tmux.send(session, text="N")
            tmux.send(session, key="PageDown")
            tmux.send(session, key="PageUp")
            tmux.send(session, text="g")
            tmux.send(session, text="G")
            time.sleep(0.1)
            lines = tmux.wait_until(
                session,
                lambda ls: any("handbook:" in l for l in ls),
                3,
                "handbook pager navigation status",
            )
            tmux.send(session, text="q")
            lines = tmux.wait_until(
                session,
                lambda ls: any("sess:" in l for l in ls) and not any("handbook:" in l for l in ls),
                5,
                "handbook pager close",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-096 layout wider than 80 after close")
            save_artifact("UI-096", session)
            return "handbook pager opens in transcript with less-style search/navigation and closes"
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-096", ui096)

    def ui097():
        session = "wectx97"
        prompt = os.path.join(work, "system97.txt")
        with open(prompt, "w") as f:
            f.write("x" * 16384)
        cmd = (f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(agent)} "
               f"TERM=xterm-256color LANG=C.UTF-8 {shlex.quote(bin_path)} tui "
               f"--offline --no-tools --no-extensions --no-mcp --system-prompt {shlex.quote(prompt)}")
        try:
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            lines = tmux.capture(session)
            match = estimated_context.search(lines[22])
            check(match and float(match.group()[1:-6]) >= 3.2, f"missing system context: {lines[22]}")
            check("↑0 ↓0" in lines[23] and "tx:" not in lines[23] and "rx:" not in lines[23], lines[23])
            save_artifact("UI-097", session)
            return "system prompt counted without usage"
        finally:
            if tmux.has_session(session):
                tmux.kill_session(session)

    record("UI-097", ui097)

    # UI-100 main-tab Alt+W closes every finished subagent tab in one action
    # (REQ-TUI-036).
    def ui100():
        mock = MockSubagentThreeLLM()
        session = "wesub100"
        sub_agent = os.path.join(work, "agent_sub100")
        sessions_dir = os.path.join(work, "sessions_sub100")
        os.makedirs(os.path.join(sub_agent, "agents"), exist_ok=True)
        os.makedirs(sessions_dir, exist_ok=True)
        with open(os.path.join(sub_agent, "agents", "helper.md"), "w") as f:
            f.write("---\nname: helper\ndescription: helper role\n---\nBe brief.\n")
        with open(os.path.join(sub_agent, "agents", "reviewer.md"), "w") as f:
            f.write("---\nname: reviewer\ndescription: reviewer role\n---\nReview.\n")
        with open(os.path.join(sub_agent, "agents", "worker.md"), "w") as f:
            f.write("---\nname: worker\ndescription: worker role\n---\nWork.\n")
        with open(os.path.join(sub_agent, "config.yaml"), "w") as f:
            f.write("permission-mode: full-access\ntheme: dark\nmax-steps: 5\n")
        with open(os.path.join(sub_agent, "models.yaml"), "w") as f:
            f.write(
                f"default-model: mock/m1\nproviders:\n  mock:\n"
                f"    api: anthropic-messages\n"
                f"    base-url: http://127.0.0.1:{mock.port}\n"
                f"    api-key-env: MOCK_KEY\n"
                f"    models:\n      m1: {{}}\n"
            )
        if tmux.has_session(session):
            tmux.kill_session(session)
        try:
            cmd = (
                f"env HOME={shlex.quote(home)} WE_AGENT_DIR={shlex.quote(sub_agent)} "
                f"WE_SESSION_DIR={shlex.quote(sessions_dir)} MOCK_KEY=test-key "
                f"TERM=xterm-256color NO_COLOR= LANG=C.UTF-8 {shlex.quote(bin_path)} tui"
            )
            tmux.new_session(session, cmd, ws, 80, 24)
            tmux.wait_text(session, "sess:", 8)
            tmux.send(session, text="delegate work")
            tmux.send(session, key="Enter")
            tmux.wait_until(
                session,
                lambda ls: any("sub:3/3" in l for l in ls)
                and any("1 main | 2 s1 helper ● | 3 s2 reviewer ● | 4 s3 worker ●" in l for l in ls),
                10,
                "three subagents start for main close check",
            )
            mock.release_first.set()
            mock.release_second.set()
            tmux.wait_until(
                session,
                lambda ls: any("sub:1/3" in l for l in ls)
                and any("1 main | 2 s1 helper ✓ | 3 s2 reviewer ✓ | 4 s3 worker ●" in l for l in ls),
                10,
                "two finished subagents in the tab bar while s3 runs",
            )
            tmux.send(session, key="M-w")
            lines = tmux.wait_until(
                session,
                lambda ls: any("sub:1/1" in l for l in ls)
                and any("1 main | 2 s3 worker ●" in l for l in ls)
                and not any("s1 helper" in l for l in ls)
                and not any("s2 reviewer" in l for l in ls),
                5,
                "main Alt+W closed both finished tabs and kept running s3",
            )
            check(all(visible_len(l) <= 80 for l in lines), "UI-100 closed layout wider than 80")
            tmux.send(session, key="M-a")
            tmux.wait_until(
                session,
                lambda ls: any(l.strip().startswith("subagents> 1/3") for l in ls)
                and any("s1 helper closed" in strip_ansi(l) for l in ls)
                and any("s2 reviewer closed" in strip_ansi(l) for l in ls)
                and any("s3 worker running" in strip_ansi(l) for l in ls),
                5,
                "picker shows both closed history entries and running s3",
            )
            save_artifact("UI-100", session)
            return "main Alt+W closed both finished tabs at once, kept running s3, s1/s2 visible as closed in picker"
        finally:
            mock.release_first.set()
            mock.release_second.set()
            mock.release_third.set()
            if tmux.has_session(session):
                tmux.kill_session(session)
            mock.close()

    record("UI-100", ui100)

    shutil.rmtree(work, ignore_errors=True)
    return results


class MockBurstStreamLLM:
    """OpenAI-compatible SSE server streaming deltas at a sustained burst rate."""

    def __init__(self, duration=1.5, interval=0.005, per_flush=20):
        self.requests = 0
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                if n:
                    self.rfile.read(n)
                with outer.lock:
                    outer.requests += 1
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Connection", "close")
                self.end_headers()
                deadline = time.monotonic() + duration
                i = 0
                try:
                    while time.monotonic() < deadline:
                        for _ in range(per_flush):
                            chunk = 'data: {"id":"c%d","model":"m1","choices":[{"delta":{"content":"tok%d "}}]}\n\n' % (i, i)
                            self.wfile.write(chunk.encode())
                            i += 1
                        self.wfile.flush()
                        time.sleep(interval)
                    self.wfile.write(b'data: {"choices":[{"delta":{},"finish_reason":"stop"}]}\n\n')
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
                except OSError:
                    pass

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.port_value = self.server.server_address[1]
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def port(self):
        return self.port_value

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockRedactionLLM:
    """Anthropic JSON mock capturing request bodies (no delta streaming)."""

    def __init__(self):
        self.requests = []
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                with outer.lock:
                    outer.requests.append(body)
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                payload = (
                    '{"id":"msg_r","type":"message","role":"assistant","model":"m1",'
                    '"content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn"}'
                )
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def request_bodies(self):
        with self.lock:
            return list(self.requests)

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockLLM:
    """Minimal OpenAI-compatible SSE server with slow streaming for TUI tests."""

    def __init__(self):
        self.count = 0
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                self.rfile.read(n)
                with outer.lock:
                    outer.count += 1
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.end_headers()
                chunks = [
                    'data: {"id":"c1","model":"m1","choices":[{"delta":{"content":"part1"}}]}\n\n',
                    'data: {"id":"c2","model":"m1","choices":[{"delta":{"content":"-part2"}}]}\n\n',
                ]
                try:
                    self.wfile.write(chunks[0].encode())
                    self.wfile.flush()
                    time.sleep(0.8)
                    self.wfile.write(chunks[1].encode())
                    self.wfile.write(b'data: {"choices":[{"delta":{},"finish_reason":"stop"}]}\n\n')
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
                except OSError:
                    pass

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockFollowStreamLLM:
    """OpenAI-compatible SSE mock: slow multi-line turn, then a follow-up turn."""

    def __init__(self):
        self.requests = 0
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                if n:
                    self.rfile.read(n)
                with outer.lock:
                    outer.requests += 1
                    request_no = outer.requests
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Connection", "close")
                self.end_headers()
                try:
                    if request_no == 1:
                        for i in range(48):
                            payload = {
                                "id": f"c{i}", "model": "m1",
                                "choices": [{"delta": {"content": f"stream-line-{i:03d}\n"}}],
                            }
                            self.wfile.write(("data: " + json.dumps(payload) + "\n\n").encode())
                            self.wfile.flush()
                            time.sleep(0.04)
                    else:
                        for i in range(30):
                            payload = {
                                "id": f"f{i}", "model": "m1",
                                "choices": [{"delta": {"content": f"follow-line-{i:03d}\n"}}],
                            }
                            self.wfile.write(("data: " + json.dumps(payload) + "\n\n").encode())
                            self.wfile.flush()
                            time.sleep(0.015)
                        payload = {
                            "id": "f-done", "model": "m1",
                            "choices": [{"delta": {"content": "FOLLOW-RESUMED-DONE\n"}}],
                        }
                        self.wfile.write(("data: " + json.dumps(payload) + "\n\n").encode())
                    self.wfile.write(b'data: {"choices":[{"delta":{},"finish_reason":"stop"}]}\n\n')
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
                except OSError:
                    pass

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.port_value = self.server.server_address[1]
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    @property
    def port(self):
        return self.port_value

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockStepLimitLLM:
    """Anthropic JSON mock: two tool_use turns, then a final text answer."""

    def __init__(self):
        self.requests = []
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                with outer.lock:
                    outer.requests.append(body)
                    count = len(outer.requests)
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                if count <= 2:
                    payload = (
                        '{"id":"msg_%d","type":"message","role":"assistant","model":"m1",'
                        '"content":[{"type":"tool_use","id":"tool_%d","name":"ls","input":{"path":"."}}],'
                        '"stop_reason":"tool_use"}' % (count, count)
                    )
                elif count == 3:
                    payload = (
                        '{"id":"msg_%d","type":"message","role":"assistant","model":"m1",'
                        '"content":[{"type":"text","text":"continued-after-limit"}],'
                        '"stop_reason":"end_turn"}' % count
                    )
                else:
                    payload = (
                        '{"id":"msg_%d","type":"message","role":"assistant","model":"m1",'
                        '"content":[{"type":"text","text":"continued-again"}],'
                        '"stop_reason":"end_turn"}' % count
                    )
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def request_bodies(self):
        with self.lock:
            return list(self.requests)

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockTruncatedThinkingLLM:
    """Anthropic JSON mock: first turn truncated max_tokens thinking-only, then text."""

    def __init__(self):
        self.requests = []
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                with outer.lock:
                    outer.requests.append(body)
                    count = len(outer.requests)
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                if count == 1:
                    payload = (
                        '{"id":"msg_t1","type":"message","role":"assistant","model":"m1",'
                        '"content":[{"type":"thinking","thinking":"partial reasoning truncated"}],'
                        '"stop_reason":"max_tokens"}'
                    )
                else:
                    payload = (
                        '{"id":"msg_t2","type":"message","role":"assistant","model":"m1",'
                        '"content":[{"type":"text","text":"continued-after-truncation"}],'
                        '"stop_reason":"end_turn"}'
                    )
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def request_bodies(self):
        with self.lock:
            return list(self.requests)

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockUsageLimitLLM:
    """Anthropic JSON mock: HTTP 429 usage-limit for transient retries, then text."""

    def __init__(self, failures=3, provider_unavailable=False):
        self.requests = []
        self.lock = threading.Lock()
        self.failures = failures
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                with outer.lock:
                    outer.requests.append(body)
                    count = len(outer.requests)
                if count <= outer.failures:
                    payload = (
                        '{"type":"error","error":{"type":"rate_limit_error",'
                        '"message":"You have reached your usage limit; try again in 1 second"}}'
                    ).encode()
                    if provider_unavailable:
                        payload = b"temporary service unavailable"
                    self.send_response(503 if provider_unavailable else 429)
                    self.send_header("Content-Type", "application/json")
                    self.send_header("retry-after-ms", "10")
                    self.send_header("Content-Length", str(len(payload)))
                    self.end_headers()
                    self.wfile.write(payload)
                    return
                payload = (
                    '{"id":"msg_u","type":"message","role":"assistant","model":"m1",'
                    '"content":[{"type":"text","text":"resumed-after-usage-limit"}],'
                    '"stop_reason":"end_turn"}'
                )
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    @property
    def count(self):
        with self.lock:
            return len(self.requests)

    def request_bodies(self):
        with self.lock:
            return list(self.requests)

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockToolFinalLLM:
    """Anthropic JSON mock: one tool_use turn followed by a final text answer."""

    def __init__(self, tool="bash", resource="echo TOOL-OUT"):
        self.requests = []
        self.tool = tool
        self.resource = resource
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                with outer.lock:
                    outer.requests.append(body)
                    count = len(outer.requests)
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                if count == 1:
                    if outer.tool == "read":
                        tool_input = json.dumps({"path": outer.resource})
                    else:
                        tool_input = json.dumps({"command": outer.resource})
                    payload = json.dumps({
                        "id": "msg_1", "type": "message", "role": "assistant", "model": "m1",
                        "content": [{
                            "type": "tool_use", "id": "tool_1", "name": outer.tool,
                            "input": json.loads(tool_input),
                        }],
                        "stop_reason": "tool_use",
                    })
                else:
                    payload = json.dumps({
                        "id": "msg_2", "type": "message", "role": "assistant", "model": "m1",
                        "content": [{"type": "text", "text": "FINAL-AFTER-TOOLS"}],
                        "stop_reason": "end_turn",
                    })
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def request_bodies(self):
        with self.lock:
            return list(self.requests)

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockMaxTokensRecoveryLLM:
    """Anthropic JSON mock for max-tokens continuation scenarios (text/tool/budget)."""

    def __init__(self, mode):
        self.mode = mode
        self.requests = []
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                with outer.lock:
                    outer.requests.append(body)
                    count = len(outer.requests)
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                if outer.mode == "text":
                    if count == 1:
                        content = [{"type": "text", "text": "trunc-text-part1 "}]
                        stop = "max_tokens"
                    else:
                        content = [{"type": "text", "text": "trunc-text-part2"}]
                        stop = "end_turn"
                elif outer.mode == "tool":
                    if count == 1:
                        content = [{
                            "type": "tool_use", "id": "call_partial", "name": "write",
                            "input": {"path": "ui045_bad.txt", "content": "truncated"},
                        }]
                        stop = "max_tokens"
                    elif count == 2:
                        content = [{
                            "type": "tool_use", "id": "call_ok", "name": "write",
                            "input": {"path": "ui045_good.txt", "content": "ok"},
                        }]
                        stop = "tool_use"
                    else:
                        content = [{"type": "text", "text": "trunc-tool-done"}]
                        stop = "end_turn"
                else:
                    content = [{"type": "text", "text": f"trunc-chunk{count} "}]
                    stop = "max_tokens"
                payload = json.dumps({
                    "id": f"msg_rt_{count}", "type": "message", "role": "assistant",
                    "model": "m1", "content": content, "stop_reason": stop,
                })
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def request_bodies(self):
        with self.lock:
            return list(self.requests)

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockTextualToolCallLLM:
    """OpenAI-compatible SSE mock: textual <tool_calls> envelope, then final answer."""

    def __init__(self):
        self.requests = 0
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                if n:
                    self.rfile.read(n)
                with outer.lock:
                    outer.requests += 1
                    num = outer.requests
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Connection", "close")
                self.end_headers()
                if num == 1:
                    envelope = (
                        "\n\n<tool_calls>\n"
                        '<tool_invoke name="write">\n'
                        '<parameter name="path">recovered.txt</parameter>\n'
                        '<parameter name="content">recovered-by-textual-toolcall</parameter>\n'
                        "</tool_invoke>\n"
                        "</tool_calls>\n"
                    )
                    mid = len(envelope) // 2
                    chunks = [envelope[:mid], envelope[mid:]]
                else:
                    chunks = ["RECOVERED-OK"]
                try:
                    for i, chunk in enumerate(chunks):
                        payload = {
                            "id": "c%d" % (i + 1),
                            "model": "m1",
                            "choices": [{"delta": {"content": chunk}}],
                        }
                        self.wfile.write(("data: " + json.dumps(payload) + "\n\n").encode())
                    self.wfile.write(b'data: {"choices":[{"delta":{},"finish_reason":"stop"}]}\n\n')
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
                except OSError:
                    pass

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.port_value = self.server.server_address[1]
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    @property
    def port(self):
        return self.port_value

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockSubagentLLM:
    """Anthropic JSON mock: main delegates to two parallel subagents.

    Both subagents block until the test releases them so the TUI observation
    UI can exercise live parallel monitoring.
    """

    def __init__(self):
        self.requests = []
        self.lock = threading.Lock()
        self.main_count = 0
        self.sub_count = 0
        self.release_first = threading.Event()
        self.release_second = threading.Event()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                try:
                    data = json.loads(body)
                except Exception:
                    data = {}
                tool_names = [t.get("name") for t in data.get("tools", []) if isinstance(t, dict)]
                is_main = "agent" in tool_names
                with outer.lock:
                    outer.requests.append(body)
                    if is_main:
                        outer.main_count += 1
                        main_n = outer.main_count
                        sub_n = 0
                    else:
                        outer.sub_count += 1
                        sub_n = outer.sub_count
                        main_n = 0
                if is_main and main_n == 1:
                    content = [
                        {
                            "type": "tool_use", "id": "call_s1", "name": "agent",
                            "input": {"prompt": "first task", "role": "helper"},
                        },
                        {
                            "type": "tool_use", "id": "call_s2", "name": "agent",
                            "input": {"prompt": "second task", "role": "reviewer"},
                        },
                    ]
                    stop = "tool_use"
                elif is_main:
                    content = [{"type": "text", "text": "ALL-DONE"}]
                    stop = "end_turn"
                elif "second task" not in body:
                    outer.release_first.wait(timeout=15)
                    content = [{"type": "text", "text": "SUB1-DONE"}]
                    stop = "end_turn"
                else:
                    outer.release_second.wait(timeout=15)
                    content = [{"type": "text", "text": "SUB2-DONE"}]
                    stop = "end_turn"
                payload = json.dumps({
                    "id": f"msg_sub_{main_n}_{sub_n}", "type": "message", "role": "assistant",
                    "model": "m1", "content": content, "stop_reason": stop,
                    "usage": {"input_tokens": 12, "output_tokens": 5},
                })
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockSubagentThreeLLM:
    """Anthropic JSON mock: main delegates to three parallel subagents.

    The first two subagents can be released independently; the third stays
    running so a main-tab Alt+W batch close happens while the turn is busy.
    """

    def __init__(self):
        self.requests = []
        self.lock = threading.Lock()
        self.main_count = 0
        self.sub_count = 0
        self.release_first = threading.Event()
        self.release_second = threading.Event()
        self.release_third = threading.Event()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                try:
                    data = json.loads(body)
                except Exception:
                    data = {}
                tool_names = [t.get("name") for t in data.get("tools", []) if isinstance(t, dict)]
                is_main = "agent" in tool_names
                with outer.lock:
                    outer.requests.append(body)
                    if is_main:
                        outer.main_count += 1
                        main_n = outer.main_count
                        sub_n = 0
                    else:
                        outer.sub_count += 1
                        sub_n = outer.sub_count
                        main_n = 0
                if is_main and main_n == 1:
                    content = [
                        {
                            "type": "tool_use", "id": "call_s1", "name": "agent",
                            "input": {"prompt": "first task", "role": "helper"},
                        },
                        {
                            "type": "tool_use", "id": "call_s2", "name": "agent",
                            "input": {"prompt": "second task", "role": "reviewer"},
                        },
                        {
                            "type": "tool_use", "id": "call_s3", "name": "agent",
                            "input": {"prompt": "third task", "role": "worker"},
                        },
                    ]
                    stop = "tool_use"
                elif is_main:
                    content = [{"type": "text", "text": "ALL-DONE"}]
                    stop = "end_turn"
                elif "first task" in body:
                    outer.release_first.wait(timeout=15)
                    content = [{"type": "text", "text": "SUB1-DONE"}]
                    stop = "end_turn"
                elif "second task" in body:
                    outer.release_second.wait(timeout=15)
                    content = [{"type": "text", "text": "SUB2-DONE"}]
                    stop = "end_turn"
                else:
                    outer.release_third.wait(timeout=15)
                    content = [{"type": "text", "text": "SUB3-DONE"}]
                    stop = "end_turn"
                payload = json.dumps({
                    "id": f"msg_sub_{main_n}_{sub_n}", "type": "message", "role": "assistant",
                    "model": "m1", "content": content, "stop_reason": stop,
                    "usage": {"input_tokens": 12, "output_tokens": 5},
                })
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockRichMarkdownLLM:
    """Anthropic JSON mock: one answer with LaTeX/Mermaid fences and inline text."""

    ANSWER = (
        "before math\n\n"
        "```latex\nx^2 + y^2 = r^2\n```\n\n"
        "```mermaid\ngraph TD\nA-->B\n```\n\n"
        "[1](https://example.org/reference)\n\n"
        "inline `code` and **bold** and RICH-MARKDOWN-DONE"
    )

    def __init__(self):
        self.requests = 0
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                self.rfile.read(n)
                with outer.lock:
                    outer.requests += 1
                payload = json.dumps({
                    "id": "msg_rich_1", "type": "message", "role": "assistant", "model": "m1",
                    "content": [{"type": "text", "text": outer.ANSWER}],
                    "stop_reason": "end_turn",
                })
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockLatexMathLLM:
    """Anthropic JSON mock: one answer with inline and display LaTeX math."""

    ANSWER = (
        "Inline $E = mc^2$ solved.\n\n"
        "$$\n"
        "\\frac{a}{b}\n"
        "$$\n\n"
        "MATH-UNICODE-DONE"
    )

    def __init__(self):
        self.requests = 0
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                self.rfile.read(n)
                with outer.lock:
                    outer.requests += 1
                payload = json.dumps({
                    "id": "msg_math_1", "type": "message", "role": "assistant", "model": "m1",
                    "content": [{"type": "text", "text": outer.ANSWER}],
                    "stop_reason": "end_turn",
                })
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockWebToggleLLM:
    """Anthropic JSON mock: slow first turn with a read tool_use, then a final answer.

    The delay keeps the run Working long enough to type /web on between the two
    model steps; every request body is recorded so the tool list of each step
    can be compared (UI-086, TD-014).
    """

    delay = 2.5

    def __init__(self):
        self.requests = []
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                with outer.lock:
                    outer.requests.append(body)
                    count = len(outer.requests)
                if count == 1:
                    time.sleep(outer.delay)
                    content = [{
                        "type": "tool_use", "id": "tool_web_1", "name": "read",
                        "input": {"path": "web86_missing.txt"},
                    }]
                    stop = "tool_use"
                else:
                    content = [{"type": "text", "text": "WEBTOGGLE-DONE"}]
                    stop = "end_turn"
                payload = json.dumps({
                    "id": f"msg_web_{count}", "type": "message", "role": "assistant",
                    "model": "m1", "content": content, "stop_reason": stop,
                })
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def request_bodies(self):
        with self.lock:
            return list(self.requests)

    def tool_names(self, index):
        """Return the offered tool names of the request at index (empty when absent)."""
        bodies = self.request_bodies()
        if index >= len(bodies):
            return []
        try:
            payload = json.loads(bodies[index])
        except ValueError:
            return []
        names = []
        for tool in payload.get("tools") or []:
            if isinstance(tool, dict) and tool.get("name"):
                names.append(tool["name"])
        return names

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockMermaidDiagramLLM:
    """Anthropic JSON mock: one answer with a mermaid flowchart fence."""

    ANSWER = (
        "Diagram below:\n\n"
        "```mermaid\n"
        "graph LR\n"
        "A[Start] --> B[Finish]\n"
        "```\n\n"
        "MERMAID-ART-DONE"
    )

    def __init__(self):
        self.requests = 0
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                self.rfile.read(n)
                with outer.lock:
                    outer.requests += 1
                payload = json.dumps({
                    "id": "msg_mermaid_1", "type": "message", "role": "assistant", "model": "m1",
                    "content": [{"type": "text", "text": outer.ANSWER}],
                    "stop_reason": "end_turn",
                })
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class MockExtensionDialogLLM:
    """Anthropic JSON mock: one extension tool_use turn, then a final answer."""

    def __init__(self, tool="uiprobe_ask"):
        self.tool = tool
        self.requests = []
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, fmt, *args):
                return

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                body = self.rfile.read(n).decode("utf-8", "replace")
                with outer.lock:
                    outer.requests.append(body)
                    count = len(outer.requests)
                if count == 1:
                    content = [{
                        "type": "tool_use", "id": "tool_ext_1", "name": outer.tool, "input": {},
                    }]
                    stop = "tool_use"
                else:
                    content = [{"type": "text", "text": "FINAL-AFTER-DIALOG"}]
                    stop = "end_turn"
                payload = json.dumps({
                    "id": f"msg_ext_{count}", "type": "message", "role": "assistant",
                    "model": "m1", "content": content, "stop_reason": stop,
                })
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload.encode())

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def port(self):
        return self.server.server_address[1]

    def request_bodies(self):
        with self.lock:
            return list(self.requests)

    def close(self):
        self.server.shutdown()
        self.server.server_close()


def load_registry():
    if not os.path.exists(REGISTRY):
        raise SystemExit(f"tui-tmux-check: registry missing: {REGISTRY}")
    checks = {}
    with open(REGISTRY) as f:
        header = f.readline().rstrip("\n").split("\t")
        for line in f:
            line = line.rstrip("\n")
            if not line or line.startswith("#"):
                continue
            parts = line.split("\t")
            if len(parts) < 6:
                raise SystemExit(f"tui-tmux-check: bad registry row: {line}")
            checks[parts[0]] = {"status": parts[5]}
    return checks


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", default=os.path.join(ROOT, "bin", "we"))
    ap.add_argument("--out", default=os.path.join(ROOT, "build", "tui-tmux"))
    ap.add_argument("--compare-pi", dest="compare_pi", action="store_true", default=True)
    ap.add_argument("--no-compare-pi", dest="compare_pi", action="store_false")
    ap.add_argument("--pi", default=None)
    ap.add_argument("--list-checks", action="store_true")
    args = ap.parse_args()

    registry = load_registry()
    if args.list_checks:
        for cid in sorted(registry):
            print(f"{cid}\t{registry[cid]['status']}")
        return 0
    if not shutil.which("tmux"):
        print("tui-tmux-check: SKIP (tmux not found)")
        return 0
    args.bin = os.path.abspath(args.bin)
    if not os.path.exists(args.bin):
        print(f"tui-tmux-check: FAIL: binary not found: {args.bin}")
        return 1
    os.makedirs(args.out, exist_ok=True)
    pi_path = None
    if args.compare_pi:
        pi_path = args.pi or shutil.which("pi")
    tmux = Tmux()
    try:
        results = run_checks(tmux, args.bin, args.out, pi_path)
    finally:
        tmux.kill_server()
    result_ids = {r["id"] for r in results}
    auto_ids = {cid for cid, meta in registry.items() if meta["status"] == "auto"}
    drift = auto_ids.symmetric_difference(result_ids)
    if drift:
        print("tui-tmux-check: FAIL registry drift: " + ", ".join(sorted(drift)))
        results.append({"id": "REGISTRY", "status": "FAIL", "detail": "drift: " + ", ".join(sorted(drift))})
    failed = [r for r in results if r["status"] == "FAIL"]
    passed = [r for r in results if r["status"] == "PASS"]
    report = {
        "bin": os.path.abspath(args.bin),
        "pi": pi_path or "",
        "checks": results,
        "passed": len(passed),
        "failed": len(failed),
    }
    with open(os.path.join(args.out, "report.json"), "w") as f:
        json.dump(report, f, indent=2)
    if failed:
        print(f"tui-tmux-check: FAIL ({len(passed)} passed, {len(failed)} failed); artifacts: {args.out}")
        return 1
    print(f"tui-tmux-check: ok ({len(passed)} checks, artifacts: {args.out})")
    return 0


if __name__ == "__main__":
    sys.exit(main())
