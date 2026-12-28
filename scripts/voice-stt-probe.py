#!/usr/bin/env python3
# File: "voice-stt-probe.py"
"""Local synthetic STT pilot. No microphone, playback, network or agent calls."""

import argparse
from collections import defaultdict
import hashlib
import math
from pathlib import Path
import random
import re
import shutil
import statistics
import struct
import subprocess
import tempfile
import time
import wave

RATE = 16000
MODELS = {
    "ggml-tiny.bin": "be07e048e1e599ad46341c8d2a135645097a538221678b7acdd1b1919c6e1b21",
    "ggml-base.bin": "60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe",
    "ggml-small.bin": "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b",
    "ggml-small-q5_1.bin": "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb",
    "ggml-large-v3-turbo-q5_0.bin": "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2",
}
# Synthetic phrases are public fixtures, never dictated user content.
CASES = [
    ("ru", "ru", "Сегодня хорошая погода. Мы проверяем голосовой ввод.", ""),
    ("ru", "ru", "Не удаляй второй файл. Оставь его для Анны.", "не"),
    ("ru", "ru", "Поставь таймер на 7 минут.", "7"),
    ("en", "en-us", "The meeting starts tomorrow morning.", ""),
    ("en", "en-us", "Do not remove the second file. Keep it for Anna.", "not"),
    ("en", "en-us", "Set a timer for 7 minutes.", "7"),
    ("mixed", "ru", "Проверь статус Git и запусти тесты Python.", "Git"),
    ("mixed", "ru", "Открой файл main.go и покажи изменения.", "main.go"),
    ("silence", "ru", "", ""),
    ("noise", "en", "", ""),
]


def check(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def tokens(text):
    return re.findall(r"[^\W_]+", text.casefold())


def distance(reference, hypothesis):
    previous = list(range(len(hypothesis) + 1))
    for i, word in enumerate(reference, 1):
        row = [i]
        for j, candidate in enumerate(hypothesis, 1):
            row.append(min(previous[j] + 1, row[-1] + 1, previous[j - 1] + (word != candidate)))
        previous = row
    return previous[-1]


def literal(term, text):
    return bool(re.search(r"(?<!\w)" + re.escape(term) + r"(?!\w)", text, re.IGNORECASE))


def self_test():
    for src, dst, errors in [("Привет, мир!", "привет мир", 0), ("one two", "one", 1),
                             ("a b", "a c", 1), ("a", "a b", 1), ("", "noise", 1),
                             ("не меняй имя", "поменяй имя", 2)]:
        check(distance(tokens(src), tokens(dst)) == errors, "word distance")
    check(literal("main.go", "main.go!") and not literal("main.go", "main go"), "literal path")
    check(not literal("7", "17") and not literal("not", "nothing"), "token boundaries")
    print("metric checks: OK")


def fixtures(folder):
    result = []
    digest = hashlib.sha256()
    for index, (group, voice, phrase, term) in enumerate(CASES):
        path = folder / f"sample-{index}.wav"
        if phrase:
            audio = subprocess.run(["espeak-ng", "-v", voice, "-s", "140", "--stdin", "--stdout"],
                                   input=phrase.encode(), capture_output=True, timeout=10, check=True).stdout
            pcm = subprocess.run(["ffmpeg", "-loglevel", "error", "-i", "pipe:0", "-ac", "1", "-ar",
                                  str(RATE), "-f", "s16le", "pipe:1"], input=audio, capture_output=True,
                                 timeout=10, check=True).stdout
            pcm = bytes(RATE // 2) + pcm + bytes(RATE)
        elif group == "noise":
            rng = random.Random(42)
            pcm = b"".join(struct.pack("<h", rng.randint(-400, 400)) for _ in range(3 * RATE))
        else:
            pcm = bytes(3 * RATE * 2)
        check(len(pcm) % 2 == 0 and len(pcm) >= RATE * 2, "invalid PCM length")
        with wave.open(str(path), "wb") as f:
            f.setparams((1, 2, RATE, 0, "NONE", "not compressed"))
            f.writeframes(pcm)
        with wave.open(str(path), "rb") as f:
            check(f.getparams()[:3] == (1, 2, RATE) and f.readframes(f.getnframes()) == pcm, "bad WAV")
        digest.update(path.read_bytes())
        result.append((path, group, voice.split("-")[0], phrase, term, len(pcm) / (2 * RATE)))
    print(f"WAV files: {len(result)}, concatenated SHA-256: {digest.hexdigest()}")
    return result


def vad_options():
    for parent in Path(shutil.which("whisper-cli")).resolve().parents[:3]:
        model = parent / "models" / "ggml-silero-v6.2.0.bin"
        if model.is_file():
            with model.open("rb") as inp:
                digest = hashlib.file_digest(inp, "sha256").hexdigest()
            check(digest == "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987",
                  "unverified VAD model")
            return ["--vad", "-vm", str(model), "-vt", "0.5"]
    raise SystemExit("BLOCKED: no local Silero VAD model next to whisper-cli")


def compare(model, samples, repeats, vad):
    with model.open("rb") as inp:
        check(hashlib.file_digest(inp, "sha256").hexdigest() == MODELS.get(model.name), "unverified model")
    print(f"model={model.name}, threads=4, CPU only, passes={repeats}, vad={bool(vad)}", flush=True)
    rows = defaultdict(list)
    for run in range(repeats):
        for path, group, lang, phrase, term, duration in samples:
            modes = (lang, "auto") if phrase else ("ru", "en", "auto")
            for mode in modes:
                base = path.with_suffix("")
                output = base.with_suffix(".txt")
                output.unlink(missing_ok=True)
                start = time.monotonic()
                subprocess.run(["whisper-cli", "-ng", "-m", str(model), "-t", "4", "-l", mode,
                                "-nf", "-nt", "-otxt", "-of", str(base), "-f", str(path), *vad],
                               capture_output=True, timeout=90, check=True)
                elapsed = time.monotonic() - start
                check(output.is_file(), "no transcript produced")
                text = output.read_text(encoding="utf-8").strip()
                check(len(text) <= 4096, "unexpected transcript length")
                ref, hyp = tokens(phrase), tokens(text)
                label = mode if not phrase or mode == "auto" else "fixed"
                rows[group, label].append((len(ref), distance(ref, hyp),
                                           bool(ref and hyp and ref[-1] == hyp[-1]),
                                           bool(term), bool(term and literal(term, text)),
                                           bool(text), elapsed, elapsed / duration))
                if run == 0:
                    print(f"  {path.stem} {mode}: words={len(hyp)} edits={distance(ref, hyp)} "
                          f"nonempty={bool(text)} ({elapsed:.3f}s)", flush=True)
    for (group, mode), values in rows.items():
        words, errors, last, terms, correct, nonempty, elapsed, rtf = zip(*values)
        n = len(values)
        if sum(words):
            score = (f"WER={sum(errors)}/{sum(words)}={sum(errors)/sum(words):.1%}, "
                     f"last={sum(last)}/{n}, literal={sum(correct)}/{sum(terms)}")
        else:
            score = f"nonempty={sum(nonempty)}/{n}, with_words={sum(e > 0 for e in errors)}/{n}"
        print(f"{group} {mode}: {score}; median={statistics.median(elapsed):.3f}s, "
              f"p95={sorted(elapsed)[math.ceil(n*0.95)-1]:.3f}s, median RTF={statistics.median(rtf):.3f}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("models", nargs="*", type=Path, help="local verified whisper.cpp model files")
    parser.add_argument("--repeats", type=int, choices=range(1, 5), default=1)
    parser.add_argument("--vad", action="store_true", help="use verified local Silero VAD")
    parser.add_argument("--groups", default="ru,en,mixed,silence,noise", help="comma-separated case groups")
    args = parser.parse_args()
    self_test()
    if not shutil.which("espeak-ng") or not shutil.which("ffmpeg"):
        raise SystemExit("BLOCKED: install eSpeak NG and FFmpeg to build fixtures")
    if args.models and not shutil.which("whisper-cli"):
        raise SystemExit("BLOCKED: whisper-cli not installed")
    with tempfile.TemporaryDirectory(prefix="we-stt-") as tmp:
        samples = fixtures(Path(tmp))
        groups = set(args.groups.split(","))
        check(groups <= {row[1] for row in samples}, "unknown case group")
        samples = [row for row in samples if row[1] in groups]
        if not args.models:
            print("SKIP: STT requires a local model")
        for model in args.models:
            compare(model, samples, args.repeats, vad_options() if args.vad else [])

# EOF: "voice-stt-probe.py"
