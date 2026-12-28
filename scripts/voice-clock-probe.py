#!/usr/bin/env python3
# File: "voice-clock-probe.py"
"""Offline stop-boundary experiment. Synthetic inputs only; no device or network."""

import json
import subprocess
from fractions import Fraction
from itertools import product
from math import ceil, floor

RATE = 16000
NS = 10**9
PPM = 10**6
MAX_DRIFT = 200
MAX_AGE = NS // 2
MAX_FRAMES = 300 * RATE


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def cutoff(stop, anchors, drift=MAX_DRIFT):
    """Bound completed frames at a monotonic stop, not at packet arrival.

    Each anchor (frame, earliest_ns, latest_ns) brackets the instant at
    which that many frames have completed. Clocks must be monotone, with a
    bounded instantaneous rate; no extrapolation across device resets.
    """
    if not anchors or not 0 <= drift < PPM:
        return None
    fast = Fraction(RATE * (PPM + drift), NS * PPM)
    slow = Fraction(RATE * (PPM - drift), NS * PPM)
    previous = -1
    for frame, earliest, latest in anchors:
        if frame < 0 or frame <= previous or earliest > latest or latest > stop:
            return None
        if previous >= 0:
            # Intersect this observation with all earlier feasible times.
            earliest = max(earliest, left + (frame - previous) / fast)
            latest = min(latest, right + (frame - previous) / slow)
            if earliest > latest:
                return None
        previous, left, right = frame, earliest, latest
    if stop - left > MAX_AGE:
        return None
    lo = previous + floor((stop - right) * slow)
    hi = previous + floor((stop - left) * fast)
    if hi > MAX_FRAMES:
        return None
    return lo, hi


def clock(origin, ppm1, ppm2, switch):
    """Independent virtual device: time of a frame boundary under two rates."""
    def instant(frame):
        before = min(frame, switch)
        return (origin + Fraction(before * NS * PPM, RATE * (PPM + ppm1))
                + Fraction((frame - before) * NS * PPM, RATE * (PPM + ppm2)))
    return instant


def oracle(stop, instant):
    low, high = 0, MAX_FRAMES + RATE
    while high - low > 1:
        middle = (low + high) // 2
        if instant(middle) <= stop:
            low = middle
        else:
            high = middle
    return low


def check_clocks():
    total = exact = worst = naive_error = rejected = 0
    for origin, (ppm1, ppm2), seconds, age, jitter, delta in product(
            (0, 9876543210123), ((-200, -200), (0, 0), (200, 200), (-200, 200), (200, -200)),
            (1, 30, 299), (1, 160, 1600, 6400), (0, 1000, 500000, 5000000), (-1, 0, 1, 31250)):
        target = seconds * RATE
        instant = clock(origin, ppm1, ppm2, target - 80)
        stop = ceil(instant(target)) + delta
        anchors = []
        for n in (0, target - age):
            t = instant(n)
            anchors.append((n, floor(t) - jitter, ceil(t) + jitter // 2))
        if anchors[-1][2] > stop:
            rejected += 1
            check(cutoff(stop, anchors) is None, "straddling anchor admitted")
            continue
        bounds = cutoff(stop, anchors)
        check(bounds is not None, "valid device clock rejected")
        lo, hi = bounds
        truth = oracle(stop, instant)
        check(lo <= truth <= hi, "cutoff excludes physical boundary")
        exact += lo == hi
        total += 1
        worst = max(worst, hi - lo)
        naive_error = max(naive_error, abs((stop - origin) * RATE // NS - truth))
    check(0 < exact < total, "expected both exact and uncertain cases")
    print(f"clock: {total + rejected} cases, rejected={rejected}, exact={exact}, uncertain={total-exact}, "
          f"max span={worst} frames, worst nominal clock error={naive_error} frames")
    for bad in ([], [(0, 0, 0)], [(50, 4, 3)], [(0, 0, 0), (600, 1, 1)],
                [(100, 0, 0), (0, NS, NS)], [(10, NS, NS + 1)], [(MAX_FRAMES, NS - 100000, NS)]):
        check(cutoff(NS, bad) is None, "bad clock or duration accepted")
    check(cutoff(NS, [(0, 0, 0), (8000, NS // 2, NS // 2)], 0) == (RATE, RATE),
          "exact clock at age boundary")
    print("clock: missing, stale, reversed, inconsistent, reset, future and over-limit rejected")


def check_anchor_age():
    # Sweep a complete sample period, not just the difficult boundary cases.
    for age in (160, 1600, 6400):
        anchor = RATE - age
        center = anchor * NS // RATE
        observations = [(anchor, center - 1000, center + 1000)]
        widths = []
        for phase in range(0, NS // RATE, 100):
            bounds = cutoff(NS + phase, observations)
            check(bounds is not None and bounds[0] <= RATE <= bounds[1], "invalid phase interval")
            widths.append(bounds[1] - bounds[0])
        print(f"anchor age {age * 1000 // RATE} ms +/-1us: exact {widths.count(0)}/{len(widths)}, "
              f"worst span {max(widths)} frames")


def trim(stop, anchors, blocks, grace, cancel=None):
    bounds = cutoff(stop, anchors)
    if bounds is None or bounds[0] != bounds[1]:
        return "uncertain", b""
    end = bounds[0]
    if not end:
        return "incomplete", b""
    pcm = bytearray()
    previous = -1
    for first, arrival, data in blocks:
        if arrival < previous:
            return "incomplete", b""
        previous = arrival
        if cancel is not None and cancel <= min(arrival, stop + grace):
            return "cancelled", b""
        if first * 2 != len(pcm) or arrival > stop + grace or len(data) % 2:
            return "incomplete", b""
        pcm.extend(data[:2 * (end - first)])
        if len(pcm) == end * 2:
            if cancel is not None and cancel <= max(stop, arrival):
                return "cancelled", b""
            return "complete", bytes(pcm)
    return "incomplete", b""


def check_tail():
    instant = clock(0, 0, 0, 0)
    stop = NS + 31250
    anchors = [(0, 0, 0), (15999, NS - 62500, NS - 62500)]
    source = b"".join(i.to_bytes(2, "little") for i in range(19200))
    for size, extra in product((160, 1024, 1600), (0, 10, 100, 300, 500)):
        blocks = [(i, int(instant(i + size)), source[2*i:2*(i+size)])
                  for i in range(0, RATE, size)]
        first, arrival, data = blocks[-1]
        blocks[-1] = first, arrival + extra * 1000000, data
        check(trim(stop, anchors, blocks, 600000000) == ("complete", source[:2*RATE]),
              "wrong PCM prefix")
        if extra >= 100:
            check(trim(stop, anchors, blocks, 50000000) == ("incomplete", b""), "late tail")
            check(trim(stop, anchors, blocks, 600000000, stop + 1) == ("cancelled", b""), "late cancel")
        check(trim(stop, anchors, blocks[1:], NS)[0] == "incomplete", "gap not detected")
        check(trim(stop, [(15999, NS-125000, NS)], blocks, NS) == ("uncertain", b""),
              "ambiguous audio published")
    complete = [(0, NS, source[:2 * RATE])]
    for at in (NS + 1, stop):
        check(trim(stop, anchors, complete, NS, at) == ("cancelled", b""), "cancel before publication")
    backwards = [(0, NS, source[:2]), (1, NS - 1, source[2:2 * RATE])]
    check(trim(stop, anchors, backwards, NS) == ("incomplete", b""), "arrival reversal")
    print("tail: 15 block/delay combinations, exact prefix, gap, deadline, cancellation and uncertainty OK")


def check_transport():
    # A 100 ms hole after frame 8000 and a two-second nonzero origin.
    for fmt in ("nut", "s16le"):
        encoded = subprocess.run([
            "ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
            "sine=sample_rate=16000:duration=1.2:samples_per_frame=1600",
            "-af", r"asetpts=PTS+32000+if(gte(N\,8000)\,1600\,0)",
            "-c:a", "pcm_s16le", "-copyts", "-f", fmt, "pipe:1",
        ], stdout=subprocess.PIPE, check=True, timeout=5).stdout
        options = [] if fmt == "nut" else ["-f", fmt, "-sample_rate", "16000", "-ch_layout", "mono"]
        probe = json.loads(subprocess.run([
            "ffprobe", "-v", "error", *options, "-show_packets", "-show_streams",
            "-show_entries", "stream=time_base:packet=pts,duration,size", "-of", "json", "pipe:0",
        ], input=encoded, stdout=subprocess.PIPE, check=True, timeout=5).stdout)
        packets = probe["packets"]
        check(probe["streams"][0]["time_base"] == "1/16000", "unexpected time base")
        check(sum(int(p["size"]) for p in packets) == 38400, "lost PCM")
        gaps = [b["pts"] - a["pts"] - a["duration"] for a, b in zip(packets, packets[1:])]
        gaps = [gap for gap in gaps if gap]
        expected = (32000, [1600]) if fmt == "nut" else (0, [])
        check((packets[0]["pts"], gaps) == expected, "unexpected timestamp behavior")
        print(f"{fmt}: bytes={len(encoded)}, origin={packets[0]['pts']}, gaps={gaps}")


if __name__ == "__main__":
    check_clocks()
    check_anchor_age()
    check_tail()
    check_transport()

# EOF: "voice-clock-probe.py"
