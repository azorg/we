#!/usr/bin/env python3
# File: "voice-corpus-probe.py"
"""Opt-in private WAV evaluation. No recording, playback or network calls."""

import argparse
from collections import Counter, defaultdict
from contextlib import redirect_stdout
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import platform
import re
import resource
import shutil
import statistics
import subprocess
import tempfile
import time
import wave

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("pilot", ROOT / "scripts/voice-stt-probe.py")
pilot = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pilot)
check = pilot.check
GROUPS = ("ru", "en", "mixed", "silence", "noise")


def load_audio(path, group):
    check(not path.is_symlink() and path.is_file() and path.stat().st_size <= 10_000_000,
          "expected a bounded regular WAV")
    with wave.open(str(path), "rb") as audio:
        count = audio.getnframes()
        check(audio.getparams()[:3] == (1, 2, pilot.RATE) and 0 < count <= 300 * pilot.RATE,
              "expected mono PCM16 at 16000 Hz, at most 300 seconds")
        pcm = audio.readframes(count + 1)
        check(len(pcm) == 2 * count, "incomplete PCM")
    check((group == "silence") == (not any(pcm)), "digital silence label mismatch")
    return pcm


def preflight(manifest):
    check(not manifest.is_symlink() and manifest.is_file() and manifest.stat().st_size <= 1 << 20,
          "expected a local manifest up to 1 MiB")
    folder = manifest.resolve().parent
    check(not folder.is_relative_to(ROOT) and not any((p / ".git").exists() for p in (folder, *folder.parents)),
          "keep the corpus outside repositories")
    records = json.loads(manifest.read_text(encoding="utf-8"))
    check(isinstance(records, list) and 1 <= len(records) <= 500, "expected 1..500 records")
    speakers, hashes, groups = {}, set(), Counter()
    for record in records:
        check(isinstance(record, dict) and set(record) == {"file", "speaker", "split", "group", "reference", "term"}
              and all(isinstance(v, str) for v in record.values()), "invalid record fields")
        name, speaker, split = record["file"], record["speaker"], record["split"]
        group, text, term = record["group"], record["reference"], record["term"]
        check(re.fullmatch(r"[a-zA-Z0-9_-]{1,64}\.wav", name) and re.fullmatch(r"s[0-9]{2,4}", speaker),
              "invalid file or speaker identifier")
        check(split in ("dev", "test") and group in GROUPS, "unknown split or group")
        check(speakers.setdefault(speaker, split) == split, "speaker crosses splits")
        check(len(text) <= 4096 and len(term) <= 128 and (not term or pilot.literal(term, text)),
              "invalid reference or control term")
        check(bool(pilot.tokens(text)) if group in GROUPS[:3] else not text and not term,
              "reference does not match group")
        digest = hashlib.sha256(load_audio(folder / name, group)).digest()
        check(digest not in hashes, "duplicate PCM")
        hashes.add(digest)
        record["digest"] = digest
        groups[split, group] += 1
    check(all(groups[key, group] >= 3 for key in ("dev", "test") for group in GROUPS),
          "need three clips per split and group")
    return folder, records


def recognize(pcm, model, language, vad):
    # Send only a canonical WAV, never the source filename, metadata or reference.
    with io.BytesIO() as stream:
        with wave.open(stream, "wb") as wav:
            wav.setparams((1, 2, pilot.RATE, 0, "NONE", "not compressed"))
            wav.writeframes(pcm)
        result = subprocess.run(["whisper-cli", "-ng", "-m", str(model), "-t", "4", "-l", language,
                                 "-nf", "-nt", "-np", "-otxt", "-of", "-", *vad, "-f", "-"], input=stream.getvalue(),
                                stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=180, check=True)
    check(len(result.stdout) <= 16384, "oversized output")
    return result.stdout.decode().strip()


def evaluate(folder, records, split, model, vad, infer=recognize):
    stats = defaultdict(list)
    for row in records:
        if row["split"] != split:
            continue
        group = row["group"]
        pcm = load_audio(folder / row["file"], group)
        check(hashlib.sha256(pcm).digest() == row["digest"], "audio changed after preflight")
        ref, term = pilot.tokens(row["reference"]), row["term"]
        languages = ("en" if group == "en" else "ru", "auto") if ref else ("ru", "en", "auto")
        for language in languages:
            start = time.monotonic()
            text = infer(pcm, model, language, vad)
            elapsed = time.monotonic() - start
            hyp = pilot.tokens(text)
            stats[group, language].append((len(ref), pilot.distance(ref, hyp),
                bool(ref and hyp and ref[0] == hyp[0]), bool(ref and hyp and ref[-1] == hyp[-1]),
                bool(term), bool(term and pilot.literal(term, text)), bool(text), elapsed,
                elapsed * 2 * pilot.RATE / len(pcm)))
    return stats


def report(stats):
    for (group, language), values in sorted(stats.items()):
        n = len(values)
        if n < 3:
            print(group, language, "suppressed: fewer than three clips")
            continue
        words, edits, first, last, terms, hits, nonempty, seconds, rtf = zip(*values)
        if sum(words):
            score = (f"WER={sum(edits)/sum(words):.1%} first={sum(first)}/{n} last={sum(last)}/{n}")
            if sum(terms) >= 3:
                score += f" literal={sum(hits)}/{sum(terms)}"
        else:
            score = f"nonempty={sum(nonempty)}/{n} with_words={sum(e > 0 for e in edits)}/{n}"
        print(group, language, score, f"median={statistics.median(seconds):.3f}s RTF={statistics.median(rtf):.3f}")


def self_test():
    with tempfile.TemporaryDirectory(prefix="we-corpus-") as tmp:
        folder = Path(tmp)
        manifest = folder / "manifest.json"
        rows = []
        for i, group in enumerate(GROUPS * 6):
            name = f"test-{i}.wav"
            with wave.open(str(folder / name), "wb") as f:
                f.setparams((1, 2, pilot.RATE, 0, "NONE", "not compressed"))
                f.writeframes((b"\0\0" if group == "silence" else b"\1\0") * (16000 + i))
            rows.append(dict(file=name, speaker=f"s0{i // 15}", split="dev" if i < 15 else "test",
                             group=group, reference="test" if group in GROUPS[:3] else "", term=""))
        manifest.write_text(json.dumps(rows))
        root, checked = preflight(manifest)
        stats = evaluate(root, checked, "dev", None, [], lambda *_: "test")
        check(len(stats) == 12 and all(len(v) == 3 for v in stats.values()), "split isolation")
        output = io.StringIO()
        with redirect_stdout(output):
            report(stats)
            report({("ru", "ru"): stats["ru", "ru"][:2]})
        summary = output.getvalue()
        check("WER=0.0%" in summary and "last=3/3" in summary and "with_words=3/3" in summary
              and "suppressed" in summary and "test" not in summary, "aggregate output")
        manifest.write_text(json.dumps(rows[:-1]))
        try:
            preflight(manifest)
        except RuntimeError:
            pass
        else:
            raise RuntimeError("undersized split accepted")
        for key, value in (("file", "../other.wav"), ("file", "test-1.wav"), ("speaker", "s01"),
                           ("reference", ""), ("term", "unknown"), ("group", "silence")):
            manifest.write_text(json.dumps([dict(rows[0], **{key: value}), *rows[1:]]))
            try:
                preflight(manifest)
            except RuntimeError:
                continue
            raise RuntimeError("invalid fixture accepted")
        print("corpus checks: OK")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--corpus", type=Path, help="explicitly authorized external JSON manifest")
    parser.add_argument("--model", type=Path)
    parser.add_argument("--smoke", action="store_true", help="check stdin/stdout with synthetic controls")
    parser.add_argument("--split", choices=("dev", "test"), default="dev")
    parser.add_argument("--vad", action="store_true")
    args = parser.parse_args()
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    if args.smoke:
        check(args.corpus is None and args.model is not None, "smoke requires only a local model")
    elif args.corpus is None:
        check(not args.model, "provide a corpus before selecting a model")
        self_test()
        return
    else:
        folder, records = preflight(args.corpus)
        print("corpus preflight: OK")
    if args.model:
        cli = shutil.which("whisper-cli")
        check(cli is not None, "missing whisper-cli")
        with open(cli, "rb") as binary:
            print(f"platform={platform.system()}/{platform.machine()} threads=4 CPU-only "
                  f"cli_sha256={hashlib.file_digest(binary, 'sha256').hexdigest()}")
        check(args.model.name in pilot.MODELS, "unknown model")
        with args.model.open("rb") as f:
            check(hashlib.file_digest(f, "sha256").hexdigest() == pilot.MODELS[args.model.name], "model mismatch")
        if args.smoke:
            with tempfile.TemporaryDirectory(prefix="we-stt-") as tmp:
                samples = pilot.fixtures(Path(tmp))
                for path, group, language, phrase, _, _ in (samples[3], samples[8], samples[9]):
                    result = recognize(load_audio(path, group), args.model, language,
                                       pilot.vad_options() if args.vad else [])
                    if phrase:
                        check(pilot.tokens(result), "no words on speech control")
                    print(f"{group}: nonempty={bool(result)} words={len(pilot.tokens(result))}")
            return
        print(f"split={args.split} clips={sum(r['split'] == args.split for r in records)} "
              f"model={args.model.name} vad={args.vad}")
        report(evaluate(folder, records, args.split, args.model, pilot.vad_options() if args.vad else []))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, EOFError, wave.Error, subprocess.SubprocessError):
        raise SystemExit("BLOCKED: invalid corpus or failed local inference") from None
    except RuntimeError as exc:
        raise SystemExit(f"BLOCKED: {exc}") from None

# EOF: "voice-corpus-probe.py"
