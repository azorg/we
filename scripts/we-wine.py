#!/usr/bin/env python3
# File: "we-wine.py"
"""Run the Windows TUI with the Linux terminal's raw UTF-8 byte streams."""

import os
from pathlib import Path
import select
import shutil
import signal
import subprocess
import sys
import tempfile
import termios
import tty


def main():
    exe = Path(__file__).resolve().parents[1] / 'bin/we.exe'
    if not exe.is_file() or not shutil.which('wine'):
        sys.exit('Install Wine and run make build-windows first.')
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        sys.exit('The Wine TUI launcher requires an interactive terminal.')
    args = sys.argv[1:] or ['tui']
    env = dict(os.environ, LC_ALL='C.UTF-8', WINEDEBUG='-all')
    with tempfile.TemporaryDirectory(prefix='we-vt-', dir='/tmp') as tmp:
        size = Path(tmp) / 'size'
        env['WE_WINE_TERMINAL'] = 'Z:' + str(size)

        def terminate(*_):
            raise SystemExit(143)

        def resize(*_):
            cols, rows = os.get_terminal_size()
            staging = size.with_suffix('.tmp')
            staging.write_text(f'{cols} {rows}', encoding='ascii')
            staging.replace(size)

        resize()
        old_handler = signal.signal(signal.SIGWINCH, resize)
        signal.signal(signal.SIGTERM, terminate)
        signal.signal(signal.SIGHUP, terminate)
        old_tty = termios.tcgetattr(0)
        try:
            tty.setraw(0)
            # Pipes bypass Wine's console translation of escape sequences.
            child = subprocess.Popen(['wine', exe, *args], stdin=subprocess.PIPE,
                                     stdout=subprocess.PIPE, env=env, bufsize=0)
            try:
                readers = [0, child.stdout]
                while True:
                    ready, _, _ = select.select(readers, [], [], 0.1)
                    if child.stdout in ready:
                        data = os.read(child.stdout.fileno(), 65536)
                        if not data:
                            break
                        sys.stdout.buffer.write(data)
                        sys.stdout.buffer.flush()
                    elif child.poll() is not None:
                        break
                    if 0 in ready:
                        data = os.read(0, 4096)
                        if not data:
                            child.stdin.close()
                            readers.remove(0)
                        else:
                            child.stdin.write(data)
                return child.wait(timeout=5)
            finally:
                if child.poll() is None:
                    child.kill()
                    child.wait()
        finally:
            termios.tcsetattr(0, termios.TCSADRAIN, old_tty)
            signal.signal(signal.SIGWINCH, old_handler)


if __name__ == '__main__':
    sys.exit(main())

# EOF: "we-wine.py"
