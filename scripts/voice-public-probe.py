#!/usr/bin/env python3
# File: "voice-public-probe.py"
"""Offline development-only Common Voice Mini comparison. No private recordings."""

import argparse
from collections import defaultdict
import hashlib
import importlib.util
from pathlib import Path
import resource
import shutil
import subprocess
import time

import duckdb

spec = importlib.util.spec_from_file_location("corpus", Path(__file__).with_name("voice-corpus-probe.py"))
corpus = importlib.util.module_from_spec(spec)
spec.loader.exec_module(corpus)
pilot = corpus.pilot
check = pilot.check
# mteb/common_voice_21_0_mini @ 8aef059b329d70e590bb81454a8a85ecdae54b45, validation only.
DATA = {
    "ru": "379cc6bd7d4e21479470cc6cac35f57f3297e2f1292222fd887966c38940ad71",
    "en": "d3e43bb8a126a74d60203396ab4cd4c7aebecd9136670a59ffa9fd1176bafd2d",
}


def verify(path, digest):
    with path.open("rb") as src:
        check(hashlib.file_digest(src, "sha256").hexdigest() == digest, "checksum mismatch")


def select_clips(folder, count):
    speakers, phrases, clips = set(), set(), set()
    selected = []
    selection = hashlib.sha256()
    with duckdb.connect(config={"threads": 1, "autoload_known_extensions": False,
                                "autoinstall_known_extensions": False}) as db:
        for lang, expected in DATA.items():
            path = folder / f"{lang}-validation.parquet"
            verify(path, expected)
            cursor = db.execute("SELECT client_id, sentence, audio.bytes, file_row_number "
                                "FROM read_parquet(?, file_row_number=true) ORDER BY file_row_number",
                                [str(path)])
            taken = 0
            while taken < count:
                row = cursor.fetchone()
                check(row is not None, "insufficient distinct speakers")
                speaker, sentence, wav, index = row
                ref = pilot.tokens(sentence or "")
                if not speaker or speaker in speakers or not 4 <= len(ref) <= 14 or tuple(ref) in phrases:
                    continue
                if not wav or len(wav) > 2_000_000:
                    continue
                pcm = subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-protocol_whitelist", "pipe",
                                      "-f", "wav", "-i", "pipe:0", "-ac", "1", "-ar", "16000", "-f", "s16le",
                                      "pipe:1"], input=wav, capture_output=True, timeout=10, check=True).stdout
                digest = hashlib.sha256(pcm).digest()
                if not 2 <= len(pcm) / 32000 <= 8 or len(pcm) % 2 or not any(pcm) or digest in clips:
                    continue
                clips.add(digest)
                speakers.add(speaker)
                phrases.add(tuple(ref))
                selection.update(f"{lang}:{index}:".encode() + digest)
                selected.append((lang, pcm, ref))
                taken += 1
    print(f"validation: {len(selected)} clips, {len(speakers)} distinct IDs; selection={selection.hexdigest()}",
          flush=True)
    return selected


def benchmark(samples, model, auto, vad):
    stats = defaultdict(list)
    for lang, pcm, ref in samples:
        mode = "auto" if auto else lang
        start = time.monotonic()
        text = corpus.recognize(pcm, model, mode, vad)
        elapsed = time.monotonic() - start
        hyp = pilot.tokens(text)
        stats[lang, mode].append((len(ref), pilot.distance(ref, hyp), bool(hyp and hyp[0] == ref[0]),
                                 bool(hyp and hyp[-1] == ref[-1]), False, False, bool(text), elapsed,
                                 elapsed * 32000 / len(pcm)))
    for key, rows in stats.items():
        print(f"{key[0]}: words={sum(r[0] for r in rows)} edits={sum(r[1] for r in rows)} "
              f"empty={sum(not r[6] for r in rows)}")
    corpus.report(stats)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--folder", type=Path, required=True, help="external cache of verified files")
    parser.add_argument("--model", choices=pilot.MODELS, required=True)
    parser.add_argument("--count", type=int, choices=range(3, 31), default=8)
    parser.add_argument("--auto", action="store_true")
    parser.add_argument("--vad", action="store_true")
    args = parser.parse_args()
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    folder = args.folder.resolve()
    check(not any((p / ".git").exists() for p in (folder, *folder.parents)),
          "keep the public cache outside repositories")
    cli = shutil.which("whisper-cli")
    check(cli is not None, "missing whisper-cli")
    with open(cli, "rb") as binary:
        print("whisper-cli SHA-256:", hashlib.file_digest(binary, "sha256").hexdigest())
    version = subprocess.check_output(["ffmpeg", "-version"], text=True, timeout=5).splitlines()[0]
    print(f"DuckDB {duckdb.__version__}; {version}")
    model = folder / args.model
    verify(model, pilot.MODELS[args.model])
    samples = select_clips(folder, args.count)
    print(f"{args.model} auto={args.auto} vad={args.vad}", flush=True)
    benchmark(samples, model, args.auto, pilot.vad_options() if args.vad else [])


if __name__ == "__main__":
    main()

# EOF: "voice-public-probe.py"
