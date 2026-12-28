#!/usr/bin/env python3
# File: "voice-batch-probe.py"
"""Measure process reuse on fixed public validation clips, not a live service."""

import argparse
import importlib.util
from pathlib import Path
import re
import resource
import statistics
import subprocess
import tempfile
import time
import wave

spec = importlib.util.spec_from_file_location("public", Path(__file__).with_name("voice-public-probe.py"))
public = importlib.util.module_from_spec(spec)
spec.loader.exec_module(public)
check = public.check


def execute(folder, model, lang, items, vad):
    cmd = ["whisper-cli", "-ng", "-m", str(model), "-t", "4", "-l", lang, "-nf", "-nt", "-otxt", *vad]
    outputs = []
    for i, path in enumerate(items):
        base = folder / f"out-{i}"
        output = base.with_suffix(".txt")
        output.unlink(missing_ok=True)
        outputs.append(output)
        cmd.extend(["-f", str(path), "-of", str(base)])
    start = time.monotonic()
    peak = 0
    with tempfile.TemporaryFile(dir=folder) as log:
        with subprocess.Popen(cmd, cwd=folder, stdout=subprocess.DEVNULL, stderr=log) as proc:
            try:
                while proc.poll() is None:
                    if time.monotonic() - start > 150:
                        raise TimeoutError("batch timeout")
                    try:
                        status = Path(f"/proc/{proc.pid}/status").read_text()
                    except (FileNotFoundError, ProcessLookupError):
                        break
                    match = re.search(r"VmHWM:\s+(\d+)", status)
                    if match:
                        peak = max(peak, int(match[1]))
                    time.sleep(0.01)
                check(proc.wait(timeout=2) == 0, "whisper-cli failed")
            finally:
                if proc.poll() is None:
                    proc.kill()
                    proc.wait(timeout=2)
        elapsed = time.monotonic() - start
        log.seek(0)
        match = re.search(rb"load time\s*=\s*([\d.]+)\s*ms", log.read())
        check(match is not None and peak > 0, "missing load or memory measurement")
        load = float(match[1]) / 1000
    check(all(p.is_file() and p.stat().st_size <= 16384 for p in outputs), "missing or oversized result")
    return [public.pilot.tokens(p.read_text(encoding="utf-8")) for p in outputs], elapsed, load, peak / 1024


def compare(folder, model, language, samples, vad):
    paths = []
    refs = []
    for lang, pcm, ref in samples:
        if lang != language:
            continue
        path = folder / f"{lang}-{len(paths)}.wav"
        with wave.open(str(path), "wb") as f:
            f.setparams((1, 2, 16000, 0, "NONE", "not compressed"))
            f.writeframes(pcm)
        paths.append(path)
        refs.append(ref)
    single = [execute(folder, model, language, [path], vad) for path in paths]
    merged, duration, load, peak = execute(folder, model, language, paths, vad)
    independent = [item[0][0] for item in single]
    changes = sum(a != b for a, b in zip(independent, merged, strict=True))
    errors = [sum(public.pilot.distance(r, h) for r, h in zip(refs, group, strict=True))
              for group in (independent, merged)]
    total = sum(item[1] for item in single)
    print(f"{language} n={len(paths)} single_total={total:.3f}s batch_total={duration:.3f}s "
          f"single_load_median={statistics.median(x[2] for x in single):.3f}s batch_load={load:.3f}s "
          f"single_peak={max(x[3] for x in single):.1f}MiB batch_peak={peak:.1f}MiB "
          f"changes={changes} edits={errors} words={sum(map(len, refs))}", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--folder", type=Path, required=True)
    parser.add_argument("--model", choices=public.pilot.MODELS, required=True)
    args = parser.parse_args()
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    cache = args.folder.resolve()
    check(not any((p / ".git").exists() for p in (cache, *cache.parents)), "external cache required")
    weights = cache / args.model
    public.verify(weights, public.pilot.MODELS[args.model])
    clips = public.select_clips(cache, 4)
    options = public.pilot.vad_options()
    print(f"model={args.model} CPU, threads=4, VAD enabled")
    with tempfile.TemporaryDirectory(dir=cache) as tmp:
        for language in ("ru", "en"):
            compare(Path(tmp), weights, language, clips, options)

# EOF: "voice-batch-probe.py"
