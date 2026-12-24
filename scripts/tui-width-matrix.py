#!/usr/bin/env python3
"""Measure emoji width behavior in installed terminal emulators."""

import argparse
import json
import os
import pathlib
import re
import select
import shutil
import subprocess
import sys
import tempfile
import termios
import tty

SAMPLES = [
    "A", "界", "e\u0301", "⚠", "⚠\ufe0f", "🖥", "🖥\ufe0f", "✅",
    "👩", "💻", "👩\u200d💻", "👍", "🏽", "👍🏽", "🏳", "🌈", "🏳\ufe0f\u200d🌈", "🇯🇵",
]
TERMINALS = [
    ("gnome-terminal", ["--wait", "--"]),
    ("xfce4-terminal", ["--disable-server", "-x"]),
    ("terminator", ["-u", "-x"]),
    ("alacritty", ["-e"]),
    ("kitty", ["--config", "NONE"]),
    ("cterm", ["--wait", "-e"]),
    ("zutty", ["-e"]),
]


def probe(path):
    old = termios.tcgetattr(0)
    tty.setraw(0)
    try:
        widths = []
        for sample in SAMPLES:
            os.write(1, ("\r\n" + sample + "\033[6n").encode())
            data = b""
            width = None
            while select.select([0], [], [], 2.0)[0]:
                data += os.read(0, 256)
                match = re.search(rb"\[(\d+);(\d+)R", data)
                if match:
                    width = int(match.group(2)) - 1
                    break
            if width is None:
                raise RuntimeError("terminal did not answer CSI 6n")
            widths.append(width)
        pathlib.Path(path).write_text(json.dumps(widths), encoding="utf-8")
    finally:
        termios.tcsetattr(0, termios.TCSANOW, old)


def profile_label(widths):
    checks = [(0, 1), (1, 2), (2, 1), (3, 1), (5, 1), (7, 2), (8, 2), (9, 2), (11, 2), (14, 1), (15, 2), (17, 2)]
    for index, want in checks:
        if widths[index] != want:
            return None, f"control sample {SAMPLES[index]!r} was {widths[index]}, want {want}"
    if widths[4] == 1 and widths[6] == 1:
        ignore_vs = True
    elif widths[4] == 2 and widths[6] == 2:
        ignore_vs = False
    else:
        return None, "inconsistent variation selector widths"
    if widths[10] == 2:
        additive_zwj = False
    elif widths[10] == widths[8] + widths[9]:
        additive_zwj = True
    else:
        return None, "unsupported ZWJ width"
    if widths[13] == 2:
        additive_mod = False
    elif widths[12] > 0 and widths[13] == widths[11] + widths[12]:
        additive_mod = True
    else:
        return None, "unsupported modifier width"
    if additive_zwj:
        flag_base = 1 if ignore_vs else 2
        if widths[16] != flag_base + widths[15]:
            return None, "inconsistent flag ZWJ width"
    label = f"ignore-vs16={ignore_vs} additive-zwj={additive_zwj} additive-modifiers={additive_mod}"
    return label, None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--probe", metavar="FILE")
    args = parser.parse_args()
    if args.probe:
        probe(args.probe)
        return 0
    if not os.environ.get("DISPLAY"):
        print("tui-width-check: SKIP (no DISPLAY; run under Xvfb)")
        return 0
    found = [(name, flags) for name, flags in TERMINALS if shutil.which(name)]
    if not found:
        print("tui-width-check: SKIP (no supported terminal emulator installed)")
        return 0
    script = str(pathlib.Path(__file__).resolve())
    failed = 0

    def measure(name, flags):
        last_error = "emulator launch failed or timed out"
        for attempt in range(3):
            with tempfile.TemporaryDirectory(prefix="we-width-") as tmp:
                root = pathlib.Path(tmp)
                runtime = root / "run"
                runtime.mkdir(mode=0o700)
                result = root / "widths.json"
                env = dict(
                    os.environ,
                    HOME=str(root),
                    XDG_CONFIG_HOME=str(root / "config"),
                    XDG_CACHE_HOME=str(root / "cache"),
                    XDG_RUNTIME_DIR=str(runtime),
                    LANG="C.UTF-8",
                    LC_ALL="C.UTF-8",
                    LIBGL_ALWAYS_SOFTWARE="1",
                    GDK_BACKEND="x11",
                )
                cmd = [name, *flags, sys.executable, script, "--probe", str(result)]
                try:
                    subprocess.run(cmd, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=15, check=False)
                except subprocess.TimeoutExpired:
                    last_error = "emulator timed out"
                    continue
                if not result.exists():
                    last_error = "no measurement (emulator launch failed or timed out)"
                    continue
                widths = json.loads(result.read_text(encoding="utf-8"))
                label, error = profile_label(widths)
                if error is None:
                    return label, None
                last_error = f"{error}; widths={widths}"
        return None, last_error

    for name, flags in found:
        label, error = measure(name, flags)
        if error:
            print(f"tui-width-check: FAIL {name}: {error}")
            failed += 1
        else:
            print(f"tui-width-check: PASS {name}: {label}")
    if failed:
        return 1
    print(f"tui-width-check: ok ({len(found)} terminal emulator(s))")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
