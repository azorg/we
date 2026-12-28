#!/usr/bin/env python3
# File: "voice-capture-probe.py"
"""Linux capture research fixture. No microphone, playback, STT or network."""

import math
import os
from pathlib import Path
import re
import selectors
import shutil
import signal
import struct
import subprocess
import tempfile
import time
import wave

RATE = 16000
WINDOW = RATE // 10
LIMIT = 300 * RATE * 2


def check(condition, reason):
    if not condition:
        raise RuntimeError(reason)


def level(pcm):
    if not pcm:
        return "no frames", False
    samples = [v for (v,) in struct.iter_unpack("<h", pcm)]
    rms = math.sqrt(sum(v * v for v in samples) / len(samples))
    clipped = min(samples) == -32768 or max(samples) == 32767
    return (20 * math.log10(rms / 32768) if rms else "digital silence"), clipped


def capture(blocks, stop, generation, *, grace=100, cancel=None):
    """Virtual clock: (generation, arrival ms, first sample, PCM) tuples."""
    if stop * 2 > LIMIT:
        return "limit", b""
    data = bytearray()
    deadline = stop * 1000 / RATE + grace
    for owner, arrival, first, pcm in blocks:
        if owner != generation:
            continue
        if cancel is not None and cancel <= min(arrival, deadline):
            return "cancelled", b""
        if arrival > deadline or 2 * first != len(data) or len(pcm) % 2:
            return "incomplete", b""
        data.extend(pcm[: 2 * (stop - first)])
        if len(data) == stop * 2:
            return "complete", bytes(data)
    if cancel is not None and cancel <= deadline:
        return "cancelled", b""
    return "incomplete", b""


def check_boundaries():
    first = (1, 950, 0, bytes(15200 * 2))
    tail = struct.pack("<1600h", *([123] * 800 + [456] * 800))
    last = (1, 1080, 15200, tail)
    expected = first[3] + tail[:1600]
    check(capture([first, last], RATE, 1) == ("complete", expected), "tail mismatch")
    for blocks in ([first], [first, (1, 1101, 15200, tail)],
                   [first, (1, 1080, 15201, tail)], [first, (1, 1080, 15200, tail[:-1])]):
        check(capture(blocks, RATE, 1) == ("incomplete", b""), "missing tail accepted")
    for at in (100, 1000, 1079):
        check(capture([first, last], RATE, 1, cancel=at) == ("cancelled", b""), "late delivery")
    check(capture([last, (2, 1, 0, b"ok")], 1, 2) == ("complete", b"ok"), "stale audio")
    check(capture([], RATE * 300 + 1, 1)[0] == "limit", "duration overrun")
    print("virtual: delayed tail, gap, EOF, deadline, odd bytes, cancel and restart OK")


def source(expr, duration, rate=RATE):
    return subprocess.run([
        "ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
        f"aevalsrc={expr}:s={rate}:d={duration}", "-ar", str(RATE), "-ac", "1",
        "-f", "s16le", "pipe:1",
    ], capture_output=True, check=True, timeout=15).stdout


def check_wav(folder):
    check(level(b"")[0] == "no frames", "empty input")
    check(level(source("0", 1))[0] == "digital silence", "zero PCM")
    quiet, _ = level(source("0.0001*sin(2*PI*500*t)", 1))
    check(-87 < quiet < -80, "quiet input misclassified")
    loud, clipped = level(source("sin(2*PI*500*t)", 1))
    check(abs(loud + 3.01) < 0.02 and clipped, "full-scale RMS or clipping")
    pcm = source("0.25*sin(2*PI*500*t)", 300, 48000)
    check(len(pcm) == LIMIT, "resampled length")
    path = folder / "test.wav"
    with wave.open(str(path), "wb") as out:
        out.setparams((1, 2, RATE, 0, "NONE", "not compressed"))
        for i in range(0, LIMIT, WINDOW * 2):
            out.writeframesraw(pcm[i:i + WINDOW * 2])
    with wave.open(str(path), "rb") as inp:
        check(inp.getparams()[:4] == (1, 2, RATE, 300 * RATE), "WAV metadata")
        check(inp.readframes(300 * RATE) == pcm, "WAV payload")
    levels = [level(pcm[i:i + WINDOW * 2])[0] for i in range(0, LIMIT, WINDOW * 2)]
    check(len(levels) == 3000 and len(levels[::2]) == 1500, "offline window count")
    print(f"WAV: {path.stat().st_size} bytes; 10/5 Hz: 3000/1500 offline windows; "
          f"quiet={quiet:.2f} dBFS, full={loud:.2f} dBFS")


def check_sample_clock():
    # Two constant levels make a misplaced stop boundary visible byte-for-byte.
    # This synthetic clock has a known origin; live input needs separate anchoring.
    for size in (160, 1024, 1600):
        expr = rf"aevalsrc=if(lt(n\,16000)\,0.125\,0.25):s=16000:d=1.2:n={size}"
        proc = subprocess.run([
            "ffmpeg", "-nostdin", "-hide_banner", "-nostats", "-loglevel", "info",
            "-f", "lavfi", "-i", expr, "-af", "aformat=sample_fmts=s16,ashowinfo",
            "-f", "s16le", "pipe:1",
        ], capture_output=True, check=True, timeout=5)
        frames = re.findall(rb"pts:(-?\d+) .*?nb_samples:(\d+)", proc.stderr)
        blocks = []
        cursor = 0
        for start, count in frames:
            first, length = int(start), int(count)
            check(first == cursor and length > 0, "discontinuous sample clock")
            cursor += length
            # Deliver the boundary frame late, including its post-stop suffix.
            blocks.append((1, 1080 if cursor >= RATE else 900, first,
                           proc.stdout[first * 2:cursor * 2]))
        check(cursor == 19200 and len(proc.stdout) == cursor * 2, "frame metadata mismatch")
        status, captured = capture(blocks, RATE, 1)
        check(status == "complete" and captured == struct.pack("<h", 4096) * RATE,
              "lost or retained the wrong samples at stop")
        check(proc.stdout[len(captured):] == struct.pack("<h", 8192) * 3200,
              "fixture missing post-stop samples")
        print(f"sample clock: block={size} frames={len(frames)} kept={RATE} discarded=3200")


def check_stop(folder, abort, chunk=1024):
    # A synthetic real-time source, never a physical device.
    partial = folder / "pending.wav"
    with subprocess.Popen([
        "ffmpeg", "-v", "error", "-re", "-f", "lavfi", "-i",
        f"sine=frequency=500:sample_rate=16000:duration=15:samples_per_frame={chunk}",
        "-stats_period", "0.1", "-c:a", "pcm_s16le",
        "-progress", "pipe:1", "-f", "wav", str(partial),
    ], stdin=subprocess.PIPE, stdout=subprocess.PIPE, start_new_session=True, bufsize=0) as proc:
        try:
            with selectors.DefaultSelector() as sel:
                sel.register(proc.stdout, selectors.EVENT_READ)
                until = time.monotonic() + 5
                while True:
                    check(sel.select(max(0, until - time.monotonic())), "no FFmpeg progress")
                    line = proc.stdout.readline()
                    check(line and time.monotonic() < until, "FFmpeg startup failed")
                    if line.startswith(b"out_time_us="):
                        progress = int(line.split(b"=")[1])
                        if progress >= 250000:
                            break
            start = time.monotonic()
            if abort:
                os.killpg(proc.pid, signal.SIGKILL)
            else:
                proc.stdin.write(b"q\n")
            proc.communicate(timeout=3)
            elapsed = (time.monotonic() - start) * 1000
            if abort:
                check(proc.returncode == -signal.SIGKILL, "process not cancelled")
            else:
                check(proc.returncode == 0, "graceful stop failed")
                with wave.open(str(partial), "rb") as inp:
                    frames = inp.getnframes()
                    check(progress * RATE // 1000000 <= frames < RATE * 15
                          and len(inp.readframes(frames)) == 2 * frames,
                          "incomplete WAV after graceful stop")
                    print(f"progress={progress} us, final={frames} frames")
            print(f"{'cancel' if abort else 'stop'}: chunk={chunk}, reaped in {elapsed:.1f} ms")
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait(timeout=3)
            partial.unlink(missing_ok=True)
    check(not partial.exists(), "temporary file retained")


if __name__ == "__main__":
    check_boundaries()
    if not shutil.which("ffmpeg"):
        raise SystemExit("BLOCKED: ffmpeg not installed")
    check_sample_clock()
    with tempfile.TemporaryDirectory(prefix="we-audio-") as tmp:
        check_wav(Path(tmp))
        check_stop(Path(tmp), False)
        check_stop(Path(tmp), False, 160)
        check_stop(Path(tmp), True)

# EOF: "voice-capture-probe.py"
