#!/usr/bin/env python3
# File: "voice-ipc-probe.py"
"""Compare direct FFmpeg pipes and a private helper using synthetic input only."""

from contextlib import ExitStack
import argparse
import importlib.util
import math
import multiprocessing
import os
from pathlib import Path
import selectors
import socket
import signal
import statistics
import subprocess
import tempfile
import time
import wave

spec = importlib.util.spec_from_file_location("capture", Path(__file__).with_name("voice-capture-probe.py"))
capture = importlib.util.module_from_spec(spec)
spec.loader.exec_module(capture)
check = capture.check
WINDOW = 2 * capture.WINDOW
CLOCK = time.monotonic


class Recorder:
    def __init__(self, stack, amplitude, period=0.1):
        # Anonymous temporary storage, not a pathname shared with the caller.
        self.file = stack.enter_context(tempfile.TemporaryFile())
        self.wav = stack.enter_context(wave.open(self.file, "wb"))
        self.wav.setparams((1, 2, capture.RATE, 0, "NONE", "not compressed"))
        self.partial = bytearray()
        self.windows = 0
        self.total = 0
        self.level = None
        self.proc = stack.enter_context(subprocess.Popen([
            "ffmpeg", "-v", "error", "-stats_period", str(period), "-f", "lavfi", "-i",
            f"aevalsrc={amplitude}*sin(2*PI*500*t):s=16000:d=12:n=160",
            "-af", "arealtime", "-ar", "16000", "-ac", "1", "-flush_packets", "1",
            "-f", "s16le", "pipe:1",
        ], stdin=subprocess.PIPE, stdout=subprocess.PIPE, bufsize=0, start_new_session=True))
        stack.callback(self.abort)
        self.sel = stack.enter_context(selectors.DefaultSelector())
        self.sel.register(self.proc.stdout, selectors.EVENT_READ)

    def abort(self):
        if self.proc.poll() is None:
            os.killpg(self.proc.pid, signal.SIGKILL)
            self.proc.wait(timeout=2)

    def consume(self, data):
        self.total += len(data)
        check(self.total <= capture.LIMIT, "PCM budget exceeded")
        self.partial.extend(data)
        while len(self.partial) >= WINDOW:
            pcm = self.partial[:WINDOW]
            del self.partial[:WINDOW]
            self.wav.writeframesraw(pcm)
            self.level, _ = capture.level(pcm)
            self.windows += 1

    def read(self):
        data = os.read(self.proc.stdout.fileno(), 8192)
        check(data, "unexpected capture EOF")
        self.consume(data)

    def wait_until(self, deadline):
        while CLOCK() < deadline:
            if self.sel.select(max(0, deadline - CLOCK())):
                self.read()

    def stop(self):
        before = self.total
        self.proc.stdin.write(b"q\n")
        tail, _ = self.proc.communicate(timeout=2)
        check(self.proc.returncode == 0, "stop failed")
        self.consume(tail)
        check(self.total and self.total % 2 == 0, "invalid sample count")
        self.wav.writeframesraw(self.partial)
        self.wav.close()
        self.file.seek(0)
        with wave.open(self.file, "rb") as inp:
            check(inp.getnframes() * 2 == self.total, "missing WAV samples")
            check(len(inp.readframes(inp.getnframes())) == self.total, "short WAV")
        return self.total, self.total - before


def helper(control, amplitude, period):
    # The private socket pair accepts only fixed, bounded command bytes.
    with control, ExitStack() as stack:
        control.send(time.process_time())
        if not control.poll(5) or control.recv_bytes(1) != b"s":
            return
        idle = time.process_time()
        rec = Recorder(stack, amplitude, period)
        rec.sel.register(control, selectors.EVENT_READ)
        control.send((rec.proc.pid, idle))
        while True:
            for key, _ in rec.sel.select(3):
                if key.fileobj is not control:
                    rec.read()
                    continue
                try:
                    op = control.recv_bytes(1)
                except EOFError:
                    return
                if op == b"?":
                    control.send((rec.windows, rec.level, time.process_time()))
                elif op == b"q":
                    control.send(rec.stop())
                    return
                else:
                    raise RuntimeError("unknown operation")


def receive(channel):
    check(channel.poll(4), "helper timeout")
    return channel.recv()


def spawn(stack, amplitude, period=0.1, idle=0):
    ctx = multiprocessing.get_context("spawn")
    client, server = ctx.Pipe(duplex=True)
    proc = ctx.Process(target=helper, args=(server, amplitude, period))
    proc.start()
    server.close()

    pid = None

    def cleanup():
        client.close()
        proc.join(4)
        if proc.is_alive():
            proc.kill()
            proc.join(2)
            if pid is not None:
                try:
                    os.killpg(pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
        check(proc.exitcode == 0, "helper did not exit cleanly")
        if pid is not None:
            check(not Path(f"/proc/{pid}").exists(), "capture process not reaped")

    stack.callback(cleanup)
    # The handle, not a discoverable filesystem path, identifies the peer.
    with socket.fromfd(client.fileno(), socket.AF_UNIX, socket.SOCK_STREAM) as sock:
        check(not sock.getsockname(), "expected an unnamed socket pair")
    start_cpu = receive(client)
    if idle:
        time.sleep(idle)
    client.send_bytes(b"s")
    pid, end_cpu = receive(client)
    if idle:
        print(f"helper: CPU {(end_cpu - start_cpu)*1000:.2f}ms in {idle}s idle before capture")
    return client, proc, pid


def ready(wait, sample):
    deadline = CLOCK() + 3
    while CLOCK() < deadline:
        wait(CLOCK() + 0.02)
        value = sample()
        if value[0] >= 6:
            return value
    raise RuntimeError("meter did not become ready")


def process_ms(pid):
    # utime and stime of our FFmpeg child, excluding helper and client.
    fields = Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()
    return 1000 * (int(fields[11]) + int(fields[12])) / os.sysconf("SC_CLK_TCK")


def measure(hz, separate, period):
    with ExitStack() as stack:
        if separate:
            client, _, pid = spawn(stack, 0.25, period)

            def wait(end):
                time.sleep(max(0, end - CLOCK()))

            def sample():
                client.send_bytes(b"?")
                return receive(client)
        else:
            rec = Recorder(stack, 0.25, period)
            pid = rec.proc.pid
            wait = rec.wait_until

            def sample():
                return rec.windows, rec.level, 0

        previous, _, worker_cpu = ready(wait, sample)
        initial_cpu = process_ms(pid)
        startup = CLOCK()
        parent_cpu = time.process_time()
        query_ms, drift_ms = [], []
        changed = 0
        for tick in range(1, 3 * hz + 1):
            due = startup + tick / hz
            wait(due)
            start = CLOCK()
            count, level, cpu = sample()
            now = CLOCK()
            query_ms.append((now - start) * 1000)
            drift_ms.append((now - due) * 1000)
            check(count >= previous and abs(level + 15.05) < 0.1, "bad meter")
            changed += count > previous
            previous = count
        ffmpeg_ms = process_ms(pid) - initial_cpu
        cpu_ms = (time.process_time() - parent_cpu + cpu - worker_cpu) * 1000
        start = CLOCK()
        if separate:
            client.send_bytes(b"q")
            size, tail = receive(client)
        else:
            size, tail = rec.stop()
        stop_ms = (CLOCK() - start) * 1000
        check(size >= previous * WINDOW, "lost delivered samples")
        print(f"{'helper' if separate else 'direct'} {hz}Hz: fresh {changed}/{3*hz}, "
              f"query median {statistics.median(query_ms):.3f}ms, "
              f"p95 {sorted(query_ms)[math.ceil(0.95 * len(query_ms)) - 1]:.3f}ms, "
              f"max tick lag {max(drift_ms):.2f}ms, Python CPU {cpu_ms:.1f}ms, "
              f"FFmpeg CPU {ffmpeg_ms:.0f}ms, stop {stop_ms:.1f}ms, PCM {size} bytes, tail {tail} bytes")


def check_isolation():
    with ExitStack() as stack:
        a, owner, pid = spawn(stack, 0.25, idle=1)
        b, _, other = spawn(stack, 0.01)
        check(pid != other, "shared process")

        def poll(channel):
            channel.send_bytes(b"?")
            return receive(channel)

        def wait(end):
            time.sleep(max(0, end - CLOCK()))

        _, loud, _ = ready(wait, lambda: poll(a))
        n, quiet, _ = ready(wait, lambda: poll(b))
        check(loud - quiet > 25, "channels mixed")
        a.close()
        owner.join(3)
        check(owner.exitcode == 0 and not Path(f"/proc/{pid}").exists(), "orphan FFmpeg")
        time.sleep(0.25)
        b.send_bytes(b"?")
        current, level, _ = receive(b)
        check(current > n and abs(level - quiet) < 0.1, "other capture interrupted")
        b.send_bytes(b"q")
        check(receive(b)[0] >= current * WINDOW, "other capture lost PCM")
        print("isolation: separate sources, client EOF reaped first FFmpeg, second continued")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--period", type=float, choices=(0.1, 0.5), default=0.1,
                        help="FFmpeg status period in seconds")
    args = parser.parse_args()
    for order in ((False, True), (True, False)):
        for rate in (5, 10):
            for isolated in order:
                measure(rate, isolated, args.period)
    check_isolation()

# EOF: "voice-ipc-probe.py"
