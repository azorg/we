#!/usr/bin/env python3
# File: "voice_helper.py"
"""Local Linux voice helper. Device audio and child output never enter logs."""

import argparse
import ctypes
import errno
import hashlib
import json
import math
import os
from pathlib import Path
import re
import selectors
import shutil
import signal
import stat
import struct
import subprocess
import sys
import tempfile
import time
import unicodedata
import wave
from collections.abc import Iterator
from typing import BinaryIO, Callable

RATE = 16000
BYTES_PER_SECOND = RATE * 2
WINDOW = BYTES_PER_SECOND // 10
LINE_MAX = 64 * 1024
TEXT_MAX = 12 * 1024
FILE_MAX = 64 * 1024
CHUNK_MAX = 240
VOICE_MAX = 64
MODEL_MAX = 512 * 1024 * 1024
WAV_MAX = 64 * 1024 * 1024
MAX_SECONDS = 1800
CAPTURE_GRACE = 3.0
POLL_INTERVAL = 0.03
OUT_FORMATS = ("wav", "mp3", "ogg")
OUT_MAX = 64 * 1024 * 1024
AUDIO_MAX = 128 * 1024 * 1024
TRANSCRIPT_MAX = 4 * 1024 * 1024
DISK_MARGIN = 1024 * 1024
DECODE_TIMEOUT = 180.0
TRANSCRIBE_TIMEOUT = 290.0

MODELS = {
    "base": "60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe",
    "small": "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b",
    "vad": "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987",
}
HALLUCINATIONS = (
    "thank you", "thanks for watching", "thank you for watching", "subscribe",
    "subtitle", "subtitles", "продолжение следует", "подписывайтесь на канал", "субтитры",
)


class Failure(Exception):
    """A fixed, payload-free error code."""


def json_line(value: dict) -> bytes:
    return (json.dumps(value, ensure_ascii=False, separators=(",", ":"), allow_nan=False) + "\n").encode("utf-8")


def unique_object(pairs: list[tuple[str, object]]) -> dict:
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate key")
        result[key] = value
    return result


def parse_command(line: bytes, mode: str) -> dict:
    try:
        cmd = json.loads(line.decode("utf-8"), object_pairs_hook=unique_object)
        if not isinstance(cmd, dict) or not isinstance(cmd.get("cmd"), str):
            raise ValueError("invalid object")
        name = cmd["cmd"]
        name.encode("utf-8")
        if name not in ({"start", "stop", "cancel", "quit"} if mode == "stt"
                        else {"transcribe", "cancel", "quit"} if mode == "transcribe"
                        else {"speak", "say", "stop", "quit"}):
            raise Failure("unknown_command")
        keys = set(cmd.keys())
        if name == "speak" and keys != {"cmd", "text"}:
            raise ValueError("invalid fields")
        if name == "say":
            if "text" in cmd and "file" in cmd:
                raise ValueError("invalid fields")
            if keys - {"cmd", "out"} not in ({"text"}, {"file"}):
                raise ValueError("invalid fields")
        if name == "transcribe" and keys != {"cmd", "file", "out"}:
            raise ValueError("invalid fields")
        if name not in ("speak", "say", "transcribe") and keys != {"cmd"}:
            raise ValueError("invalid fields")
        if "text" in cmd and not isinstance(cmd["text"], str):
            raise ValueError("invalid text type")
        if "file" in cmd and not isinstance(cmd["file"], str):
            raise ValueError("invalid file type")
        if "out" in cmd and not isinstance(cmd["out"], str):
            raise ValueError("invalid out type")
    except (ValueError, RecursionError):
        raise Failure("malformed_command") from None
    return cmd


def has_controls(text: str) -> bool:
    return any(c not in "\n\t" and unicodedata.category(c) in ("Cc", "Cf") for c in text)


def speech_bytes(text: str) -> bytes:
    try:
        payload = text.encode("utf-8")
    except UnicodeError:
        raise Failure("invalid_text") from None
    if (not text.strip() or len(payload) > TEXT_MAX or has_controls(text)
            or any(mark in text for mark in ("<", ">", "[[", "]]"))):
        raise Failure("invalid_text")
    return payload + b"\n"


def markdown_speech(text: str) -> str:
    """Remove common Markdown syntax for local speech without touching files."""
    lines = []
    fence = None
    in_comment = False
    for original in text.split("\n"):
        line = original
        stripped = line.lstrip()
        if fence is not None:
            if stripped.startswith(fence):
                fence = None
            continue
        if stripped.startswith("```") or stripped.startswith("~~~"):
            fence = stripped[:3]
            continue
        if in_comment:
            end = line.find("-->")
            if end < 0:
                continue
            line = line[end + 3:]
            in_comment = False
        while True:
            start = line.find("<!--")
            if start < 0:
                break
            end = line.find("-->", start + 4)
            if end < 0:
                line = line[:start]
                in_comment = True
                break
            line = line[:start] + " " + line[end + 3:]
        if re.fullmatch(r"\s*\|?(?:[-: ]+\|)+[-: ]*\|?\s*", line):
            continue
        line = re.sub(r"^\s{0,3}#{1,6}\s+", "", line)
        line = re.sub(r"^\s*>\s?", "", line)
        line = re.sub(r"^\s*(?:[-*+]|\d+[.)])\s+", "", line)
        line = re.sub(r"!\[([^\]]*)\]\([^)]*\)", r"\1", line)
        line = re.sub(r"\[([^\]]+)\]\([^)]*\)", r"\1", line)
        line = re.sub(r"`([^`]*)`", r"\1", line)
        line = re.sub(r"(\*\*|__)(.*?)\1", r"\2", line)
        line = re.sub(r"~~(.*?)~~", r"\1", line)
        line = re.sub(r"(?<!\w)([*_])(\S.*?\S)\1(?!\w)", r"\2", line)
        line = re.sub(r"<[^>]*>", " ", line)
        line = line.replace("|", " ")
        line = line.replace("[[", " ").replace("]]", " ")
        line = line.replace("<", " ").replace(">", " ")
        lines.append(line)
    return re.sub(r"\s+", " ", "\n".join(lines)).strip()


def split_chunks(text: str, limit: int = CHUNK_MAX) -> list[str]:
    """Split normalized speech into bounded sentence/word chunks for display."""
    text = re.sub(r"\s+", " ", text).strip()
    if not text:
        return []
    chunks = []
    current = ""
    for sentence in re.split(r"(?<=[.!?…])\s+", text):
        remaining = sentence.strip()
        while remaining:
            if len(remaining) <= limit:
                piece, remaining = remaining, ""
            else:
                cut = remaining.rfind(" ", 0, limit + 1)
                if cut <= 0:
                    cut = limit
                piece, remaining = remaining[:cut].strip(), remaining[cut:].strip()
            if not piece:
                continue
            if not current:
                current = piece
            elif len(current) + 1 + len(piece) <= limit:
                current += " " + piece
            else:
                chunks.append(current)
                current = piece
    if current:
        chunks.append(current)
    return chunks


LETTER_RE = re.compile(r"[A-Za-z]+|[\u0400-\u04ff]+")


def detect_language(text: str, fallback: str = "ru") -> str:
    """Pick one speech language from the dominant script in text."""
    if fallback == "auto" or fallback == "":
        fallback = "ru"
    cyrillic = sum(1 for ch in text if "\u0400" <= ch <= "\u04ff")
    latin = sum(1 for ch in text if ("a" <= ch <= "z") or ("A" <= ch <= "Z"))
    if cyrillic == 0 and latin == 0:
        return fallback
    return "ru" if cyrillic >= latin else "en"


def split_languages(text: str, default_lang: str) -> list[tuple[str, str]]:
    if default_lang == "auto" or default_lang == "":
        default_lang = detect_language(text, "ru")
    """Split normalized speech into Russian and English script runs."""
    matches = list(LETTER_RE.finditer(text))
    if not matches:
        stripped = text.strip()
        return [(default_lang, stripped)] if stripped else []
    runs: list[tuple[str, str]] = []
    current = default_lang
    start = 0
    for match in matches:
        word = match.group(0)
        latin = ("a" <= word[0].lower() <= "z")
        lang = "en" if latin else "ru"
        if match.start() == start:
            current = lang
        elif lang != current:
            piece = text[start:match.start()].strip()
            if piece:
                runs.append((current, piece))
            start = match.start()
            current = lang
    tail = text[start:].strip()
    if tail:
        runs.append((current, tail))
    merged: list[tuple[str, str]] = []
    for lang, piece in runs:
        if merged and merged[-1][0] == lang:
            merged[-1] = (lang, merged[-1][1] + " " + piece)
        else:
            merged.append((lang, piece))
    return merged


def prepare_say(text: str) -> list[str]:
    """Normalize arbitrary plain text or Markdown into bounded spoken chunks."""
    try:
        raw = text.replace("\r\n", "\n").replace("\r", "\n")
    except (AttributeError, TypeError):
        raise Failure("invalid_text") from None
    if raw.startswith("\ufeff"):
        raw = raw[1:]
    if len(raw.encode("utf-8", "surrogatepass")) > FILE_MAX or has_controls(raw):
        raise Failure("invalid_text")
    spoken = markdown_speech(raw)
    if not spoken or len(spoken.encode("utf-8")) > TEXT_MAX:
        raise Failure("invalid_text")
    chunks = split_chunks(spoken)
    if not chunks or any(len(chunk.encode("utf-8")) > TEXT_MAX for chunk in chunks):
        raise Failure("invalid_text")
    return chunks


def read_speech_file(raw: str) -> str:
    """Read a bounded, regular UTF-8 text/Markdown file without following links."""
    if not raw or "\x00" in raw or len(raw) > 4096:
        raise Failure("invalid_file")
    try:
        with regular_file(Path(raw)) as file:
            size = os.fstat(file.fileno()).st_size
            if size > FILE_MAX:
                raise Failure("invalid_file")
            data = file.read(FILE_MAX + 1)
    except OSError:
        raise Failure("invalid_file") from None
    except ValueError:
        raise Failure("invalid_file") from None
    if len(data) > FILE_MAX:
        raise Failure("invalid_file")
    try:
        return data.decode("utf-8")
    except UnicodeError:
        raise Failure("invalid_file") from None


def output_path(raw: str) -> tuple[Path, str]:
    """Validate a new regular output file path and its audio format."""
    if not raw or "\x00" in raw or len(raw) > 4096 or has_controls(raw):
        raise Failure("invalid_out")
    path = Path(os.path.abspath(raw))
    suffix = path.suffix.lower().lstrip(".")
    if suffix not in OUT_FORMATS:
        raise Failure("invalid_out")
    try:
        parent = path.parent.lstat()
    except OSError:
        raise Failure("invalid_out") from None
    if not stat.S_ISDIR(parent.st_mode):
        raise Failure("invalid_out")
    try:
        path.lstat()
    except FileNotFoundError:
        pass
    else:
        raise Failure("output_exists")
    return path, suffix


def write_output_wav(path: Path, pcm: bytes | bytearray, params: tuple[int, int, int]) -> None:
    """Write a complete private temp WAV atomically to a new target path."""
    try:
        fd, temp = tempfile.mkstemp(prefix=".we-voice-out-", suffix=".wav", dir=str(path.parent))
        os.close(fd)
    except OSError:
        raise Failure("output_failed") from None
    try:
        with wave.open(temp, "wb") as writer:
            writer.setparams((params[0], params[1], params[2], 0, "NONE", "not compressed"))
            writer.writeframes(bytes(pcm))
        os.chmod(temp, 0o600)
        os.replace(temp, path)
        temp = ""
    except (OSError, wave.Error, ValueError):
        raise Failure("output_failed") from None
    finally:
        if temp:
            try:
                os.unlink(temp)
            except OSError:
                pass


def write_output_encoded(path: Path, fmt: str, wav_path: Path, ffmpeg: str | None) -> None:
    """Convert a private WAV to mp3/ogg with ffmpeg and atomically publish it."""
    if not ffmpeg:
        raise Failure("ffmpeg_missing")
    try:
        fd, temp = tempfile.mkstemp(prefix=".we-voice-out-", suffix="." + fmt, dir=str(path.parent))
        os.close(fd)
    except OSError:
        raise Failure("output_failed") from None
    try:
        codec = ["-codec:a", "libmp3lame", "-q:a", "4"] if fmt == "mp3" else ["-codec:a", "libvorbis", "-q:a", "4"]
        command = [ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", str(wav_path), *codec, "-f", fmt, temp]
        result = subprocess.run(command, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                                stderr=subprocess.DEVNULL, timeout=120)
        if result.returncode != 0 or os.path.getsize(temp) == 0:
            raise Failure("encode_failed")
        os.chmod(temp, 0o600)
        os.replace(temp, path)
        temp = ""
    except Failure:
        raise
    except (OSError, ValueError, subprocess.TimeoutExpired):
        raise Failure("encode_failed") from None
    finally:
        if temp:
            try:
                os.unlink(temp)
            except OSError:
                pass


def audio_input(raw: str) -> tuple[Path, int]:
    """Validate a new transcription source as a regular non-link audio file."""
    if not raw or "\x00" in raw or len(raw) > 4096 or has_controls(raw):
        raise Failure("invalid_file")
    path = Path(os.path.abspath(raw))
    if path.suffix.lower() not in (".wav", ".flac"):
        raise Failure("invalid_file")
    try:
        with regular_file(path) as file:
            size = os.fstat(file.fileno()).st_size
    except (OSError, ValueError):
        raise Failure("invalid_file") from None
    if size < 1 or size > AUDIO_MAX:
        raise Failure("invalid_file")
    return path, size


def repaired_wav(path: Path, folder: Path) -> Path:
    """Decode a WAV with a stale data-chunk size from a private copy.

    Recorders interrupted by SIGINT (for example arecord through PipeWire)
    can leave the header claiming more samples than the file contains. FFmpeg
    rejects such input with -xerror, so the private copy carries the actual
    sizes; the source file is never touched and truly corrupt input still
    fails.
    """
    try:
        with regular_file(path) as file:
            size = os.fstat(file.fileno()).st_size
            if file.read(4) != b"RIFF":
                return path
            file.seek(8)
            if file.read(4) != b"WAVE":
                return path
            offset = 12
            while offset + 8 <= size:
                file.seek(offset)
                header = file.read(8)
                if len(header) != 8:
                    return path
                chunk = header[:4]
                declared = int.from_bytes(header[4:], "little")
                if chunk == b"data":
                    available = size - (offset + 8)
                    if declared <= available or available <= 0 or available % 2:
                        return path
                    copy = folder / "source.wav"
                    private_file(copy)
                    with regular_file(path) as source, open(copy, "wb") as target:
                        shutil.copyfileobj(source, target, 1024 * 1024)
                    with open(copy, "r+b") as target:
                        target.seek(4)
                        target.write((size - 8).to_bytes(4, "little"))
                        target.seek(offset + 4)
                        target.write(available.to_bytes(4, "little"))
                    return copy
                offset += 8 + declared + (declared & 1)
            return path
    except (OSError, ValueError):
        return path


def transcript_out(raw: str, source: Path, source_size: int) -> Path:
    """Validate a new regular transcript target and its free-space budget."""
    if not raw or "\x00" in raw or len(raw) > 4096 or has_controls(raw):
        raise Failure("invalid_out")
    path = Path(os.path.abspath(raw))
    try:
        parent = path.parent.lstat()
    except OSError:
        raise Failure("invalid_out") from None
    if not stat.S_ISDIR(parent.st_mode):
        raise Failure("invalid_out")
    if path == source:
        raise Failure("invalid_out")
    try:
        path.lstat()
    except FileNotFoundError:
        pass
    except OSError:
        raise Failure("invalid_out") from None
    else:
        raise Failure("output_exists")
    try:
        info = os.statvfs(str(path.parent))
    except OSError:
        raise Failure("invalid_out") from None
    if info.f_bavail * info.f_frsize < 2 * source_size + DISK_MARGIN:
        raise Failure("disk_space")
    return path


def validate_decoded_wav(path: Path, max_seconds: int) -> None:
    """Require the exact private transcription PCM format and bounded length."""
    try:
        with regular_file(path) as audio:
            size = os.fstat(audio.fileno()).st_size
            if size > WAV_MAX:
                raise Failure("audio_too_large")
            with wave.open(audio, "rb") as reader:
                if (reader.getnchannels(), reader.getsampwidth(), reader.getframerate()) != (1, 2, RATE):
                    raise Failure("decode_failed")
                frames = reader.getnframes()
                width = reader.getsampwidth() * reader.getnchannels()
                if not frames or frames * width > size:
                    raise Failure("decode_failed")
                reader.setpos(frames - 1)
                if len(reader.readframes(1)) != width or reader.readframes(1):
                    raise Failure("decode_failed")
                if frames / RATE > max_seconds:
                    raise Failure("audio_too_long")
    except Failure:
        raise
    except (OSError, ValueError, wave.Error, EOFError, struct.error):
        raise Failure("decode_failed") from None


def write_transcript(path: Path, payload: bytes) -> None:
    """Publish a private transcript without overwriting an existing target."""
    try:
        fd, temp = tempfile.mkstemp(prefix=".we-voice-tx-", suffix=".tmp", dir=str(path.parent))
    except OSError:
        raise Failure("output_failed") from None
    try:
        with os.fdopen(fd, "wb") as file:
            os.fchmod(file.fileno(), 0o600)
            file.write(payload)
        try:
            os.link(temp, path)
        except FileExistsError:
            raise Failure("output_exists") from None
        except OSError as error:
            if error.errno not in (errno.EPERM, errno.EOPNOTSUPP, errno.ENOSYS, errno.EXDEV):
                raise Failure("output_failed") from None
            try:
                path.lstat()
            except FileNotFoundError:
                pass
            except OSError:
                raise Failure("output_failed") from None
            else:
                raise Failure("output_exists") from None
            try:
                os.replace(temp, path)
            except OSError:
                raise Failure("output_failed") from None
    except Failure:
        raise
    except OSError:
        raise Failure("output_failed") from None
    finally:
        try:
            os.unlink(temp)
        except OSError:
            pass


def transcript(raw: bytes, limit: int = TEXT_MAX) -> tuple[str, str]:
    if len(raw) > limit:
        return "", "stt_error"
    try:
        text = raw.decode("utf-8").strip()
    except UnicodeError:
        return "", "silence"
    words = " ".join(re.findall(r"[^\W_]+", unicodedata.normalize("NFKC", text).casefold()))
    if not words:
        return "", "silence"
    fillers = "|".join(map(re.escape, HALLUCINATIONS))
    if re.fullmatch(rf"(?:{fillers})(?: (?:{fillers}))*", words):
        return "", "silence"
    if has_controls(text):
        return "", "stt_error"
    return text, "ok"


def level(pcm: bytes) -> tuple[float | None, bool]:
    """Measure the AC RMS level of one window; a constant DC offset is not signal."""
    values = [sample for (sample,) in struct.iter_unpack("<h", pcm)]
    if not values:
        return None, False
    mean = sum(values) / len(values)
    power = 0.0
    clipping = False
    for sample in values:
        delta = sample - mean
        power += delta * delta
        clipping |= sample in (-32768, 32767)
    db = 20 * math.log10(math.sqrt(power / len(values)) / 32768) if power > 0 else None
    return db, clipping


def private_file(path: Path) -> None:
    os.close(os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))


def write_wav(path: Path, pcm: bytes | bytearray) -> None:
    private_file(path)
    with wave.open(str(path), "wb") as writer:
        writer.setparams((1, 2, RATE, 0, "NONE", "not compressed"))
        writer.writeframes(pcm)


def regular_file(path: Path) -> BinaryIO:
    # Never wait on an accidental FIFO or device in a user-supplied file path.
    file = os.fdopen(os.open(path, os.O_RDONLY | os.O_NONBLOCK | getattr(os, "O_NOFOLLOW", 0)), "rb")
    try:
        if not stat.S_ISREG(os.fstat(file.fileno()).st_mode):
            raise OSError("not a regular file")
    except OSError:
        file.close()
        raise
    return file


def readable(path: Path | None) -> bool:
    if path is None:
        return False
    try:
        with regular_file(path) as file:
            return bool(file.read(1))
    except (OSError, ValueError):
        return False


def sha256_file(path: Path) -> str:
    with regular_file(path) as file:
        return hashlib.file_digest(file, "sha256").hexdigest()


def verified(path: Path | None, allowed: set[str]) -> bool:
    if path is None:
        return False
    try:
        return sha256_file(path) in allowed
    except (OSError, ValueError):
        return False


def is_socket(path: Path) -> bool:
    try:
        return stat.S_ISSOCK(path.stat().st_mode)
    except OSError:
        return False


def local_path(raw: str, home: str) -> Path | None:
    if not raw:
        return None
    if raw == "~" or raw.startswith("~/"):
        raw = home + raw[1:]
    return Path(os.path.abspath(raw))


def executable(name: str) -> str | None:
    path = shutil.which(name)
    return os.path.abspath(path) if path else None


def child_env(args: argparse.Namespace) -> tuple[dict[str, str], bool]:
    # Only inherit the variables useful to trusted local tools. In particular,
    # do not pass PULSE_SERVER, DISPLAY, PipeWire overrides or provider secrets.
    env = {"PATH": os.environ.get("PATH", os.defpath), "HOME": args.home, "LC_ALL": "C.UTF-8"}
    runtime = args.runtime_dir or os.environ.get("XDG_RUNTIME_DIR", "")
    if runtime:
        if not os.path.isabs(runtime):
            raise Failure("invalid_runtime_dir")
        env["XDG_RUNTIME_DIR"] = runtime
    default_socket = Path(runtime or f"/run/user/{os.getuid()}") / "pulse" / "native"
    # A capture setting can name the local socket even before it exists. For
    # paplay prefer the default local route unless the socket actually exists.
    socket_exists = is_socket(default_socket)
    server = args.pulse_server or (f"unix:{default_socket}" if socket_exists or (args.mode == "stt" and runtime) else "")
    if server:
        # libpulse accepts lists of servers; never allow separators or a remote address.
        if not server.startswith("unix:/") or re.search(r"[\s;{},\x00-\x1f\x7f]", server):
            raise Failure("invalid_pulse_server")
        env["PULSE_SERVER"] = server
    env["PULSE_CLIENTCONFIG"] = os.devnull
    env["PULSE_NO_AUTOSPAWN"] = "1"
    return env, bool(args.pulse_server or socket_exists)


def enable_cleanup() -> None:
    # Stay inside the host's process group (also for FFmpeg). Adopt any orphaned
    # descendants of a player/engine so an in-band stop can kill and reap them
    # without signalling the host's own group.
    if ctypes.CDLL(None, use_errno=True).prctl(36, 1, 0, 0, 0) != 0:  # PR_SET_CHILD_SUBREAPER
        raise Failure("process_cleanup_unavailable")
    try:
        child_ids()
    except OSError:
        raise Failure("process_cleanup_unavailable") from None
    # Do not leave a crash dump containing audio or text.
    import resource
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))


def child_ids() -> list[int]:
    pid = os.getpid()
    return [int(value) for value in Path(f"/proc/self/task/{pid}/children").read_text().split()]


def reap_tree(proc: subprocess.Popen) -> None:
    if proc.poll() is None:
        proc.kill()
    proc.wait(timeout=2)
    deadline = time.monotonic() + 2
    while True:
        # With the root reaped, every remaining branch is either already
        # adopted by us or below an adopted child. Kill one generation at a time.
        for pid in child_ids():
            try:
                os.kill(pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
        try:
            pid, _ = os.waitpid(-1, os.WNOHANG)
        except ChildProcessError:
            break
        if time.monotonic() >= deadline:
            raise Failure("cleanup_failed")
        if pid == 0:
            time.sleep(0.005)


def close_pipes(proc: subprocess.Popen) -> None:
    for pipe in (proc.stdin, proc.stdout, proc.stderr):
        if pipe is not None:
            pipe.close()


class Capture:
    """Bound PCM storage and track clean completion independently of commands."""

    def __init__(self, args: argparse.Namespace, env: dict[str, str], ffmpeg: str | None, backend: str,
                 emit: Callable[..., None]) -> None:
        self.emit = emit
        self.limit = args.max_seconds * BYTES_PER_SECOND
        self.probe = args.probe
        self.pcm = bytearray()
        self.window = bytearray()
        self.total = 0
        self.samples_reported = 0
        self.parity = 0
        self.proc = None
        self.file = None
        self.reader = None
        self.eof = False
        self.stderr_eof = False
        self.file_end = False
        self.stopping = False
        self.limited = False
        self.complete = False
        self.stop_deadline = 0.0
        self.clock = time.monotonic()
        self.last_data = self.clock
        self.wall_deadline = self.clock + args.max_seconds
        if args.input_file:
            try:
                self.file = regular_file(local_path(args.input_file, args.home))
                self.reader = wave.open(self.file, "rb")
                if (self.reader.getnchannels(), self.reader.getsampwidth(), self.reader.getframerate()) != (1, 2, RATE):
                    raise Failure("capture_failed")
            except (Failure, OSError, ValueError, wave.Error, EOFError, struct.error):
                self.close()
                raise Failure("capture_failed") from None
        else:
            try:
                self.proc = subprocess.Popen([
                    ffmpeg, "-hide_banner", "-loglevel", "error", "-nostats", "-xerror", "-stdin",
                    "-f", backend, "-i", args.input_device, "-vn", "-ar", str(RATE), "-ac", "1",
                    "-c:a", "pcm_s16le", "-flush_packets", "1", "-f", "s16le", "pipe:1",
                ], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env, bufsize=0)
                os.set_blocking(self.proc.stdout.fileno(), False)
                os.set_blocking(self.proc.stderr.fileno(), False)
            except OSError:
                self.close()
                raise Failure("capture_failed") from None

    def consume(self, data: bytes) -> None:
        self.parity ^= len(data) & 1
        data = data[:self.limit - self.total]
        self.total += len(data)
        if not self.probe:
            self.pcm.extend(data)
        self.window.extend(data)
        while len(self.window) >= WINDOW:
            db, clipping = level(self.window[:WINDOW])
            del self.window[:WINDOW]
            self.samples_reported += WINDOW // 2
            self.emit("level", seconds=self.samples_reported / RATE, db=db, clipping=clipping)
        if self.total == self.limit:
            self.limited = True
            if not self.stopping:
                self.stop()

    def stop(self) -> None:
        self.stopping = True
        self.stop_deadline = time.monotonic() + CAPTURE_GRACE
        if self.proc is not None:
            try:
                if self.proc.poll() is not None or self.proc.stdin.write(b"q\n") != 2:
                    raise Failure("capture_failed")
            except OSError:
                raise Failure("capture_failed") from None
            finally:
                self.proc.stdin.close()

    def tick(self, now: float) -> bool:
        """Return true only after a clean stop; unexpected EOF is a failure."""
        if self.reader is not None:
            if not self.stopping and not self.file_end:
                self.read_fixture(now)
            self.complete = self.stopping and self.total > 0 and not self.parity
            return self.stopping
        if not self.eof:
            try:
                data = os.read(self.proc.stdout.fileno(), 8192)
            except BlockingIOError:
                data = None
            if data:
                self.last_data = now
                self.consume(data)
            elif data == b"":
                self.eof = True
        if not self.stderr_eof:
            try:
                diagnostic = os.read(self.proc.stderr.fileno(), 8192)
            except BlockingIOError:
                diagnostic = None
            if diagnostic is not None:
                # FFmpeg error logging includes Pulse buffer overruns, which
                # need not cause a nonzero exit. Never recognize across a gap.
                if diagnostic.strip():
                    raise Failure("capture_failed")
                self.stderr_eof = not diagnostic
        rc = self.proc.poll()
        if self.stopping:
            if rc not in (None, 0) or now >= self.stop_deadline:
                raise Failure("capture_failed")
            if rc == 0 and self.eof and self.stderr_eof:
                self.complete = self.total > 0 and not self.parity
                return True
        elif self.eof or rc is not None or now - self.last_data >= (3 if self.total else 5):
            raise Failure("capture_failed")
        elif self.total and now >= self.wall_deadline:
            self.limited = True
            self.stop()
        return False

    def read_fixture(self, now: float) -> None:
        frames_left = self.reader.getnframes() - self.total // 2
        count = min(WINDOW // 2, frames_left, (self.limit - self.total) // 2)
        if now < self.clock + (self.total + 2 * count) / BYTES_PER_SECOND:
            return
        data = self.reader.readframes(count)
        if len(data) != 2 * count:
            raise Failure("capture_failed")
        if frames_left == count:
            if self.reader.readframes(1):  # Includes a corrupt odd byte in the data chunk.
                raise Failure("capture_failed")
            self.file_end = True
        if data:
            self.consume(data)

    def close(self) -> None:
        if self.proc is not None:
            try:
                reap_tree(self.proc)
            finally:
                close_pipes(self.proc)
                self.proc = None
        if self.reader is not None:
            self.reader.close()
            self.reader = None
        if self.file is not None:
            self.file.close()
            self.file = None


class Job:
    """A single recognition or synthesis/playback job, polled without blocking."""

    def __init__(self, args: argparse.Namespace, env: dict[str, str]) -> None:
        self.args = args
        self.env = env
        self.folder = Path(tempfile.mkdtemp(prefix="we-voice-"))
        self.proc = None
        self.deadline = 0.0
        self.pending = b""
        self.diagnostic = b""
        self.vad_segments = None
        self.vad_failed = False
        self.stage = "stt" if args.mode == "stt" else "synthesis"
        self.wav = self.folder / "audio.wav"
        self.base = self.folder / "result"
        self.output = self.base.with_suffix(".txt")
        self.units: list[tuple[str, str, int]] = []
        self.display: list[str] = []
        self.unit = 0
        self.emit_chunks = False
        self.engine: str | None = None
        self.model: Path | None = None
        self.en_model: Path | None = None
        self.ready_chunks: list[str] = []
        self.out_path: Path | None = None
        self.out_format = ""
        self.out_pcm = bytearray()
        self.out_params: tuple[int, int, int] | None = None
        self.out_ffmpeg: str | None = None

    def spawn(self, command: list[str], seconds: float, *, payload: bytes = b"",
              audio: BinaryIO | None = None, diagnostic: bool = False) -> None:
        self.pending = payload
        self.proc = subprocess.Popen(
            command, env={**self.env, "TMPDIR": str(self.folder)}, bufsize=0, stdout=subprocess.DEVNULL,
            stderr=subprocess.PIPE if diagnostic else subprocess.DEVNULL,
            stdin=subprocess.PIPE if payload else (audio if audio is not None else subprocess.DEVNULL),
        )
        self.deadline = time.monotonic() + seconds
        for pipe in (self.proc.stdin, self.proc.stderr):
            if pipe is not None:
                os.set_blocking(pipe.fileno(), False)

    def recognize(self, whisper: str, model: Path, vad: Path, pcm: bytearray) -> None:
        write_wav(self.wav, pcm)
        private_file(self.output)
        self.spawn([
            whisper, "--vad", "-vm", str(vad), "-vt", "0.5", "-m", str(model),
            "-l", self.args.lang, "-t", "4", "-ng", "-nf", "-nt", "-otxt",
            "-of", str(self.base), "-f", str(self.wav),
        ], 120, diagnostic=True)

    def synthesize(self, engine: str, model: Path | None, payload: bytes) -> None:
        text = payload[:-1].decode("utf-8") if payload.endswith(b"\n") else payload.decode("utf-8")
        self.display = []
        self.units = []
        for lang, piece in self._runs(text):
            self.units.extend(self._units([(lang, piece)], 0))
        self.unit = 0
        self.emit_chunks = False
        self.engine, self.model = engine, model
        if not self.units:
            raise Failure("invalid_text")
        self._start_unit()

    def say(self, engine: str, model: Path | None, chunks: list[str], out: str | None = None) -> None:
        if out is not None:
            self.out_path, self.out_format = output_path(out)
            self.out_ffmpeg = executable("ffmpeg") if self.out_format != "wav" else None
        self.display = list(chunks)
        units: list[tuple[str, str, int]] = []
        for index, chunk in enumerate(chunks):
            for lang, piece in self._runs(chunk):
                units.extend(self._units([(lang, piece)], index))
        self.units = units
        self.unit = 0
        self.emit_chunks = True
        self.engine, self.model = engine, model
        if not self.units:
            raise Failure("invalid_text")
        self._start_unit()

    def _runs(self, text: str) -> list[tuple[str, str]]:
        """Return language runs; auto picks one script or splits a mixed tandem."""
        default = self.args.lang
        if default == "auto" and not getattr(self.args, "lang_switch", False):
            return [(detect_language(text, "ru"), text)]
        if not getattr(self.args, "lang_switch", False):
            return [(default, text)]
        return split_languages(text, default)

    def _units(self, runs: list[tuple[str, str]], chunk: int = 0) -> list[tuple[str, str, int]]:
        units: list[tuple[str, str, int]] = []
        for lang, piece in runs:
            speech_bytes(piece)
            units.append((piece, lang, chunk))
        return units

    def _start_unit(self) -> None:
        self.stage = "synthesis"
        text, lang, chunk = self.units[self.unit]
        if self.emit_chunks and (self.unit == 0 or chunk != self.units[self.unit - 1][2]):
            self.ready_chunks.append(self.display[chunk])
        self._synthesize(speech_bytes(text), lang)

    def _synthesize(self, payload: bytes, lang: str) -> None:
        try:
            self.wav.unlink()
        except FileNotFoundError:
            pass
        private_file(self.wav)
        if self.args.engine == "espeak":
            if self.args.voice and (self.args.lang == "auto" or lang == self.args.lang):
                voice = self.args.voice
            else:
                voice = "ru" if lang == "ru" else "en-us"
            command = [self.engine, "-b", "1", "-v", voice, "-s", "150", "-w", str(self.wav), "--stdin"]
        else:
            model = self.model
            if lang == "en" and self.en_model is not None:
                model = self.en_model
            command = [self.engine, "-m", str(model), "-f", str(self.wav)]
        self.spawn(command, 60, payload=payload)

    def read_diagnostic(self) -> bool:
        """Recognize only VAD status markers from whisper.cpp; do not log bytes."""
        try:
            data = os.read(self.proc.stderr.fileno(), 8192)
        except BlockingIOError:
            return True
        if not data:
            return False
        *lines, self.diagnostic = (self.diagnostic + data).split(b"\n")
        if len(self.diagnostic) > 8192:
            raise Failure("stt_error")
        for line in lines:
            match = re.fullmatch(rb"whisper_vad_segments_from_probs: Final speech segments after filtering: (\d{1,6})\r?", line)
            if match:
                self.vad_segments = int(match[1])
            if re.match(rb"whisper_(?:vad\w*|full\w*): .*failed.*(?:VAD|speech|segments)|whisper_vad\w*: failed", line):
                self.vad_failed = True
        return True

    def finish_stt(self, rc: int) -> tuple[str, dict]:
        if self.vad_failed:
            text, reason = "", "vad_error"
        elif rc != 0:
            text, reason = "", "stt_error"
        elif self.vad_segments is None:
            text, reason = "", "vad_error"
        elif self.vad_segments == 0:
            text, reason = "", "silence"
        else:
            with regular_file(self.output) as file:
                text, reason = transcript(file.read(TEXT_MAX + 1))
        return "result", dict(text=text, speech=bool(text), reason=reason)

    def tick(self, player: str | None) -> tuple[str, dict] | None:
        if self.proc.stdin is not None and not self.proc.stdin.closed:
            try:
                self.pending = self.pending[os.write(self.proc.stdin.fileno(), self.pending):]
            except BlockingIOError:
                pass
            except BrokenPipeError:
                raise Failure("synthesis_failed") from None
            if not self.pending:
                self.proc.stdin.close()
        if self.stage == "synthesis" and self.wav.stat().st_size > WAV_MAX:
            raise Failure("synthesis_failed")
        more = False
        if self.stage == "stt" and not self.proc.stderr.closed:
            more = self.read_diagnostic()
            if not more:
                self.proc.stderr.close()
        rc = self.proc.poll()
        if time.monotonic() >= self.deadline:
            raise Failure({"stt": "stt_error", "synthesis": "synthesis_timeout", "playback": "playback_timeout"}[self.stage])
        if rc is None:
            return None
        if self.stage == "stt":
            # The pipe may still contain final status lines. Drain it over
            # bounded ticks, and never accept a result without EOF.
            return None if more else self.finish_stt(rc)
        if self.stage == "synthesis":
            if rc or self.pending:
                raise Failure("synthesis_failed")
            self.close_process()
            with regular_file(self.wav) as audio:
                duration = wav_duration(audio)
                if self.out_path is not None:
                    self.append_audio(audio)
                else:
                    self.stage = "playback"
                    device = self.args.output_device
                    if self.args.player == "paplay":
                        command = ["--file-format=wav"]
                        if device:
                            command.append("--device=" + device)
                    elif self.args.player == "aplay":
                        command = ["-N", "-q", "-D", device or "default", "-t", "wav"]
                    else:
                        command = (["--target=" + device] if device else []) + ["-"]
                    self.spawn([player, *command], min(1800, duration + 10), audio=audio)
                    return None
            self.close_process()
            if self.unit + 1 < len(self.units):
                self.unit += 1
                self._start_unit()
                return None
            self.write_output()
            return "done", {}
        if rc:
            raise Failure("playback_failed")
        self.close_process()
        if self.unit + 1 < len(self.units):
            self.unit += 1
            self._start_unit()
            return None
        return "done", {}

    def append_audio(self, audio: BinaryIO) -> None:
        try:
            audio.seek(0)
            with wave.open(audio, "rb") as reader:
                params = (reader.getnchannels(), reader.getsampwidth(), reader.getframerate())
                if self.out_params is None:
                    self.out_params = params
                elif self.out_params != params:
                    raise Failure("synthesis_failed")
                frames = reader.readframes(reader.getnframes())
        except (OSError, wave.Error, ValueError):
            raise Failure("synthesis_failed") from None
        if not frames or len(self.out_pcm) + len(frames) > OUT_MAX:
            raise Failure("synthesis_failed")
        self.out_pcm.extend(frames)

    def write_output(self) -> None:
        if self.out_path is None or self.out_params is None or not self.out_pcm:
            raise Failure("output_failed")
        if self.out_format == "wav":
            write_output_wav(self.out_path, self.out_pcm, self.out_params)
            return
        temp_wav = self.folder / "encode.wav"
        try:
            temp_wav.unlink()
        except FileNotFoundError:
            pass
        private_file(temp_wav)
        try:
            with wave.open(str(temp_wav), "wb") as writer:
                writer.setparams((self.out_params[0], self.out_params[1], self.out_params[2], 0, "NONE", "not compressed"))
                writer.writeframes(bytes(self.out_pcm))
        except (OSError, wave.Error, ValueError):
            raise Failure("output_failed") from None
        write_output_encoded(self.out_path, self.out_format, temp_wav, self.out_ffmpeg)

    def take_chunks(self) -> list[str]:
        chunks, self.ready_chunks = self.ready_chunks, []
        return chunks

    def close_process(self) -> None:
        if self.proc is not None:
            try:
                reap_tree(self.proc)
            finally:
                close_pipes(self.proc)
                self.proc = None

    def close(self) -> None:
        try:
            self.close_process()
        finally:
            shutil.rmtree(self.folder)


class TranscribeJob:
    """A single audio-file transcription job, polled without blocking."""

    def __init__(self, args: argparse.Namespace, env: dict[str, str], ffmpeg: str, whisper: str,
                 model: Path, vad: Path, emit: Callable[..., None]) -> None:
        self.args = args
        self.env = env
        self.ffmpeg = ffmpeg
        self.whisper = whisper
        self.model = model
        self.vad = vad
        self.emit_event = emit
        self.folder = Path(tempfile.mkdtemp(prefix="we-voice-"))
        self.proc = None
        self.deadline = 0.0
        self.diagnostic = b""
        self.vad_segments = None
        self.vad_failed = False
        self.last_progress = 0
        self.stage = "decode"
        self.wav = self.folder / "audio.wav"
        self.base = self.folder / "result"
        self.output = self.base.with_suffix(".txt")
        self.out_path: Path | None = None

    def spawn(self, command: list[str], seconds: float, *, diagnostic: bool = False) -> None:
        try:
            self.proc = subprocess.Popen(
                command, env={**self.env, "TMPDIR": str(self.folder)}, bufsize=0,
                stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                stderr=subprocess.PIPE if diagnostic else subprocess.DEVNULL,
            )
        except OSError:
            self.proc = None
            raise Failure("stt_error" if diagnostic else "decode_failed") from None
        self.deadline = time.monotonic() + seconds
        if diagnostic:
            os.set_blocking(self.proc.stderr.fileno(), False)

    def start(self, source: str, out: str) -> None:
        input_path, input_size = audio_input(source)
        self.out_path = transcript_out(out, input_path, input_size)
        decode_path = repaired_wav(input_path, self.folder) if input_path.suffix.lower() == ".wav" else input_path
        self.stage = "decode"
        self.spawn([
            self.ffmpeg, "-hide_banner", "-loglevel", "error", "-nostats", "-xerror",
            "-i", str(decode_path), "-vn", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le",
            "-f", "wav", str(self.wav),
        ], DECODE_TIMEOUT)
        self.emit_event("progress", stage="decode", percent=0)

    def start_whisper(self) -> None:
        try:
            private_file(self.output)
        except OSError:
            raise Failure("stt_error") from None
        self.stage = "transcribe"
        self.spawn([
            self.whisper, "--vad", "-vm", str(self.vad), "-vt", "0.5", "-m", str(self.model),
            "-l", self.args.lang, "-t", "4", "-ng", "-nf", "-nt", "-otxt",
            "-of", str(self.base), "-f", str(self.wav), "-pp",
        ], TRANSCRIBE_TIMEOUT, diagnostic=True)

    def read_diagnostic(self) -> bool:
        """Recognize only VAD and progress markers from whisper.cpp stderr."""
        try:
            data = os.read(self.proc.stderr.fileno(), 8192)
        except BlockingIOError:
            return True
        if not data:
            return False
        *lines, self.diagnostic = (self.diagnostic + data).split(b"\n")
        if len(self.diagnostic) > 8192:
            raise Failure("stt_error")
        for line in lines:
            match = re.fullmatch(rb"whisper_vad_segments_from_probs: Final speech segments after filtering: (\d{1,6})\r?", line)
            if match:
                self.vad_segments = int(match[1])
            if re.match(rb"whisper_(?:vad\w*|full\w*): .*failed.*(?:VAD|speech|segments)|whisper_vad\w*: failed", line):
                self.vad_failed = True
            progress = re.search(rb"progress\s*=\s*(\d{1,3})%", line)
            if progress:
                percent = int(progress[1])
                if 0 <= percent <= 100 and percent != self.last_progress:
                    self.last_progress = percent
                    self.emit_event("progress", stage="transcribe", percent=percent)
        return True

    def finish_transcribe(self, rc: int) -> tuple[str, dict]:
        if self.vad_failed:
            raise Failure("vad_error")
        if rc != 0:
            raise Failure("stt_error")
        if self.vad_segments is None:
            raise Failure("vad_error")
        if self.vad_segments == 0:
            raise Failure("silence")
        try:
            with regular_file(self.output) as file:
                raw = file.read(TRANSCRIPT_MAX + 1)
        except (OSError, ValueError):
            raise Failure("stt_error") from None
        try:
            raw.decode("utf-8")
        except UnicodeError:
            raise Failure("stt_error") from None
        text, reason = transcript(raw, TRANSCRIPT_MAX)
        if reason != "ok":
            raise Failure(reason)
        if self.out_path is None:
            raise Failure("output_failed")
        payload = (text + "\n").encode("utf-8")
        write_transcript(self.out_path, payload)
        return "done", dict(path=str(self.out_path), bytes=len(payload), chars=len(text))

    def tick(self, player: str | None = None) -> tuple[str, dict] | None:
        if self.stage == "decode":
            rc = self.proc.poll()
            if time.monotonic() >= self.deadline:
                raise Failure("decode_failed")
            if rc is None:
                return None
            self.close_process()
            if rc != 0:
                raise Failure("decode_failed")
            validate_decoded_wav(self.wav, self.args.max_seconds)
            self.emit_event("progress", stage="decode", percent=100)
            self.emit_event("progress", stage="transcribe", percent=0)
            self.last_progress = 0
            self.start_whisper()
            return None
        more = False
        if self.proc.stderr is not None and not self.proc.stderr.closed:
            more = self.read_diagnostic()
            if not more:
                self.proc.stderr.close()
        rc = self.proc.poll()
        if time.monotonic() >= self.deadline:
            raise Failure("stt_error")
        if rc is None:
            return None
        if more:
            return None
        return self.finish_transcribe(rc)

    def take_chunks(self) -> list[str]:
        return []

    def close_process(self) -> None:
        if self.proc is not None:
            try:
                reap_tree(self.proc)
            finally:
                close_pipes(self.proc)
                self.proc = None

    def close(self) -> None:
        try:
            self.close_process()
        finally:
            shutil.rmtree(self.folder)


def wav_duration(audio: BinaryIO) -> float:
    size = os.fstat(audio.fileno()).st_size
    with wave.open(audio, "rb") as reader:
        frames = reader.getnframes()
        width = reader.getsampwidth() * reader.getnchannels()
        rate = reader.getframerate()
        if size > WAV_MAX or not frames or not rate or frames * width > size:
            raise Failure("synthesis_failed")
        reader.setpos(frames - 1)
        if len(reader.readframes(1)) != width or reader.readframes(1):
            raise Failure("synthesis_failed")
    audio.seek(0)
    return frames / rate


class Protocol:
    """A single JSONL writer with bounded buffers and cheap, interruptible polls."""

    def __init__(self) -> None:
        self.in_fd = sys.stdin.fileno()
        self.out_fd = sys.stdout.fileno()
        self.pending = bytearray()
        self.deadline = 0.0
        self.line = bytearray()
        # poll supports pipes, terminals and redirected regular files on Linux.
        self.selector = selectors.PollSelector()
        self.selector.register(self.in_fd, selectors.EVENT_READ)
        os.set_blocking(self.out_fd, False)

    def flush(self) -> None:
        if self.pending:
            try:
                del self.pending[:os.write(self.out_fd, self.pending)]
            except BlockingIOError:
                pass
            if self.pending and time.monotonic() >= self.deadline:
                raise Failure("output_blocked")

    def emit(self, event: str, **fields: object) -> None:
        data = json_line({"event": event, **fields})
        if len(data) + len(self.pending) > LINE_MAX:
            raise Failure("output_overflow")
        if not self.pending:
            self.deadline = time.monotonic() + 2
        self.pending.extend(data)
        self.flush()

    def drain(self) -> None:
        while self.pending:
            self.flush()
            if self.pending:
                time.sleep(POLL_INTERVAL)

    def commands(self, mode: str, timeout: float | None) -> Iterator[dict | None]:
        if not self.selector.select(timeout):
            return
        data = os.read(self.in_fd, 4096)
        if not data:
            if self.line:
                raise Failure("malformed_command")
            yield None
            return
        *lines, tail = data.split(b"\n")
        for part in lines:
            if len(self.line) + len(part) >= LINE_MAX:
                raise Failure("line_too_long")
            self.line.extend(part)
            command = parse_command(self.line, mode)
            self.line.clear()
            yield command
        if len(self.line) + len(tail) >= LINE_MAX:
            raise Failure("line_too_long")
        self.line.extend(tail)


class Helper:
    def __init__(self, args: argparse.Namespace, wire: Protocol) -> None:
        self.args = args
        self.wire = wire
        self.capture = None
        self.job = None
        self.state = "idle"
        self.quit = False
        self.en_model: Path | None = None

    def prepare(self) -> None:
        if not sys.platform.startswith("linux"):
            raise Failure("unsupported_platform")
        enable_cleanup()
        self.env, pulse_available = child_env(self.args)
        if self.args.mode in ("stt", "transcribe"):
            self.backend = "auto"
            if self.args.mode == "stt":
                self.ffmpeg = executable("ffmpeg") if not self.args.input_file else None
                if not self.args.input_file and not self.ffmpeg:
                    raise Failure("ffmpeg_missing")
                self.backend = self.args.backend
                if self.backend == "auto":
                    self.backend = "pulse" if pulse_available else "alsa"
            else:
                self.ffmpeg = executable("ffmpeg")
                if not self.ffmpeg:
                    raise Failure("ffmpeg_missing")
            if self.args.mode == "transcribe" or not self.args.probe:
                self.whisper = executable("whisper-cli")
                self.model = local_path(self.args.model_path, self.args.home)
                self.vad = local_path(self.args.vad_model, self.args.home)
                if not self.whisper:
                    raise Failure("whisper_missing")
                if not readable(self.model):
                    raise Failure("model_missing")
                if not readable(self.vad):
                    raise Failure("vad_model_missing")
                if not getattr(self.args, "fixture_mode", False):
                    if not verified(self.model, {MODELS["base"], MODELS["small"]}):
                        raise Failure("model_unverified")
                    if not verified(self.vad, {MODELS["vad"]}):
                        raise Failure("vad_model_unverified")
        else:
            self.player = executable(self.args.player)
            self.model = None
            if not self.player:
                raise Failure("player_missing")
            if self.args.engine == "piper":
                path = local_path(self.args.piper_command, self.args.home)
                self.engine = executable(str(path)) if path else None
                self.model = local_path(self.args.piper_model, self.args.home)
                if not self.engine:
                    raise Failure("piper_missing")
                if not readable(self.model):
                    raise Failure("piper_model_missing")
                digest = getattr(self.args, "piper_sha256", "")
                if not re.fullmatch(r"[0-9a-f]{64}", digest) or sha256_file(self.model) != digest:
                    raise Failure("piper_model_unverified")
                en_raw = getattr(self.args, "piper_model_en", "")
                if en_raw:
                    en_model = local_path(en_raw, self.args.home)
                    if not readable(en_model):
                        raise Failure("piper_model_missing")
                    en_digest = getattr(self.args, "piper_sha256_en", "")
                    if not re.fullmatch(r"[0-9a-f]{64}", en_digest) or sha256_file(en_model) != en_digest:
                        raise Failure("piper_model_unverified")
                    self.en_model = en_model
            else:
                self.engine = executable("espeak-ng")
                if not self.engine:
                    raise Failure("espeak_missing")

    def clear_capture(self) -> None:
        if self.capture is not None:
            self.capture.close()
            self.capture = None

    def clear_job(self) -> None:
        if self.job is not None:
            job, self.job = self.job, None
            try:
                job.close()
            finally:
                if self.state == "transcribing":
                    self.state = "idle"

    def reset(self) -> None:
        self.clear_capture()
        self.clear_job()
        self.state = "idle"

    def result(self, reason: str) -> None:
        self.wire.emit("result", text="", speech=False, reason=reason)

    def recognize(self) -> None:
        pcm = self.capture.pcm if self.capture.complete else None
        self.reset()
        if self.args.probe:
            self.wire.emit("stopped")
        elif pcm is None:
            self.result("capture_incomplete")
        elif not any(pcm):
            self.result("silence")
        elif not readable(self.vad):
            self.result("vad_error")
        elif not readable(self.model):
            self.result("stt_error")
        else:
            self.wire.emit("recognizing")
            try:
                self.job = Job(self.args, self.env)
                self.job.recognize(self.whisper, self.model, self.vad, pcm)
            except (OSError, ValueError, wave.Error):
                self.clear_job()
                self.result("stt_error")

    def handle(self, command: dict) -> None:
        cmd = command["cmd"]
        if cmd == "cancel" or (cmd == "stop" and self.args.mode == "tts"):
            self.reset()
            self.wire.emit("cancelled" if cmd == "cancel" else "stopped")
            self.quit = True
        elif cmd == "start":
            if self.state != "idle" or self.job is not None:
                self.wire.emit("error", code="busy")
                return
            try:
                self.capture = Capture(self.args, self.env, self.ffmpeg, self.backend, self.wire.emit)
            except Failure as error:
                self.wire.emit("error", code=str(error))
                return
            self.state = "recording"
            self.wire.emit("capture_started")
        elif cmd == "stop":
            if self.state == "limited":
                self.recognize()
            elif self.state == "recording":
                self.state = "stopping"
                if not self.capture.stopping:
                    try:
                        self.capture.stop()
                    except Failure:
                        self.capture_failed()
            else:
                self.wire.emit("error", code="invalid_state")
        elif cmd == "transcribe":
            if self.job is not None or self.state != "idle":
                self.wire.emit("error", code="busy")
                return
            job = None
            try:
                job = TranscribeJob(self.args, self.env, self.ffmpeg, self.whisper, self.model,
                                    self.vad, self.wire.emit)
                job.start(command["file"], command["out"])
            except Failure as error:
                if job is not None:
                    job.close()
                self.wire.emit("error", code=str(error))
            except (OSError, ValueError):
                if job is not None:
                    job.close()
                self.wire.emit("error", code="decode_failed")
            else:
                self.job = job
                self.state = "transcribing"
        elif cmd == "speak" or cmd == "say":
            if self.job is not None:
                self.wire.emit("error", code="busy")
                return
            try:
                if cmd == "speak":
                    payload = speech_bytes(command["text"])
                    self.job = Job(self.args, self.env)
                    self.job.en_model = self.en_model
                    self.job.synthesize(self.engine, self.model, payload)
                else:
                    raw = command["text"] if "text" in command else read_speech_file(command["file"])
                    chunks = prepare_say(raw)
                    self.job = Job(self.args, self.env)
                    self.job.en_model = self.en_model
                    self.job.say(self.engine, self.model, chunks, command.get("out"))
            except Failure as error:
                self.clear_job()
                self.wire.emit("error", code=str(error))
            except (OSError, ValueError):
                self.clear_job()
                self.wire.emit("error", code="synthesis_failed")

    def capture_failed(self) -> None:
        confirmed = self.state == "stopping"
        self.reset()
        if confirmed and not self.args.probe:
            self.result("capture_incomplete")
        else:
            self.wire.emit("error", code="capture_failed")

    def tick(self) -> None:
        if self.capture is not None and self.state != "limited":
            try:
                finished = self.capture.tick(time.monotonic())
            except (OSError, ValueError, wave.Error, EOFError, struct.error):
                self.capture_failed()
                return
            except Failure as error:
                if str(error) != "capture_failed":
                    raise
                self.capture_failed()
                return
            if finished:
                self.capture.close()
                if self.capture.limited:
                    if not self.capture.complete:
                        self.capture_failed()
                        return
                    self.state = "limited"
                    self.wire.emit("limit", seconds=self.capture.total / BYTES_PER_SECOND, bytes=self.capture.total)
                else:
                    self.recognize()
        if self.job is not None:
            try:
                outcome = self.job.tick(getattr(self, "player", None))
                chunks = self.job.take_chunks() if self.job is not None else []
            except (OSError, ValueError, wave.Error, EOFError, struct.error, Failure) as error:
                transcribing = isinstance(self.job, TranscribeJob)
                stage = self.job.stage
                self.clear_job()
                if isinstance(error, Failure) and str(error) == "cleanup_failed":
                    raise
                if stage == "stt":
                    self.result("stt_error")
                elif transcribing:
                    code = str(error) if isinstance(error, Failure) else (
                        "decode_failed" if stage == "decode" else "stt_error")
                    self.wire.emit("error", code=code)
                else:
                    code = str(error) if isinstance(error, Failure) else f"{stage}_failed"
                    self.wire.emit("error", code=code)
            else:
                for text in chunks:
                    self.wire.emit("chunk", text=text)
                if outcome is not None:
                    self.clear_job()
                    event, fields = outcome
                    self.wire.emit(event, **fields)

    def run(self, interrupted: Callable[[], bool]) -> int:
        self.wire.emit("ready", protocol=1)
        try:
            self.prepare()
            while not interrupted():
                busy = self.job or self.state in ("recording", "stopping") or self.wire.pending
                for command in self.wire.commands(self.args.mode, POLL_INTERVAL if busy else 0.25):
                    if interrupted():
                        return 1
                    if command is None or command["cmd"] == "quit":
                        return 0
                    self.handle(command)
                    if self.quit:
                        return 0
                if not interrupted():
                    self.tick()
                    self.wire.flush()
            return 1
        except Failure as error:
            self.reset()
            self.wire.emit("error", code=str(error))
            return 1
        finally:
            self.reset()


class Parser(argparse.ArgumentParser):
    def error(self, message: str) -> None:
        raise Failure("invalid_args")


def arguments(argv: list[str]) -> argparse.Namespace:
    parser = Parser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--self-test", action="store_true")
    sub = parser.add_subparsers(dest="mode")
    stt = sub.add_parser("stt", allow_abbrev=False)
    tts = sub.add_parser("tts", allow_abbrev=False)
    transcribe = sub.add_parser("transcribe", allow_abbrev=False)
    doctor_parser = sub.add_parser("doctor", allow_abbrev=False)
    voices_parser = sub.add_parser("voices", allow_abbrev=False)
    home = os.path.expanduser("~")
    voices_parser.add_argument("--home", default=home)
    voices_parser.add_argument("--dir", default="")
    voices_parser.add_argument("--name", default="")
    for p in (stt, tts, transcribe, doctor_parser):
        p.add_argument("--home", default=home)
        p.add_argument("--runtime-dir", default="")
        p.add_argument("--pulse-server", default="")
    for p in (stt, tts, transcribe):
        p.add_argument("--lang", choices=("auto", "ru", "en"), required=True)
    for p in (stt, transcribe, doctor_parser):
        p.add_argument("--model-path", default="")
        p.add_argument("--vad-model", default="")
    for p in (tts, doctor_parser):
        p.add_argument("--player", choices=("paplay", "aplay", "pw-play"), default="paplay")
    stt.add_argument("--max-seconds", type=int, default=300)
    transcribe.add_argument("--max-seconds", type=int, default=MAX_SECONDS)
    transcribe.add_argument("--fixture-mode", action="store_true")
    stt.add_argument("--backend", choices=("auto", "pulse", "alsa"), default="auto")
    stt.add_argument("--input-file", default="")
    stt.add_argument("--fixture-mode", action="store_true")
    stt.add_argument("--probe", action="store_true")
    stt.add_argument("--input-device", default="default")
    tts.add_argument("--engine", choices=("espeak", "piper"), default="espeak")
    tts.add_argument("--output-device", default="")
    tts.add_argument("--voice", default="")
    doctor_parser.add_argument("--input-device", default="default")
    tts.add_argument("--piper-command", default="")
    tts.add_argument("--piper-model", default="")
    tts.add_argument("--piper-sha256", default="")
    tts.add_argument("--piper-model-en", default="")
    tts.add_argument("--piper-sha256-en", default="")
    tts.add_argument("--lang-switch", action="store_true")
    tts.add_argument("--fixture-mode", action="store_true")
    doctor_parser.add_argument("--output-device", default="")
    doctor_parser.add_argument("--voice", default="")
    doctor_parser.add_argument("--piper-model", default="")
    doctor_parser.add_argument("--piper-sha256", default="")
    args = parser.parse_args(argv)
    voice = getattr(args, "voice", "")
    if voice and not re.fullmatch(r"[A-Za-z0-9_+.-]{1,32}", voice):
        raise Failure("invalid_args")
    for name in ("input_device", "output_device"):
        value = getattr(args, name, "")
        if len(value) > 128 or any(ord(c) < 32 or ord(c) == 127 for c in value) or value.startswith("-"):
            raise Failure("invalid_args")
    if args.self_test == bool(args.mode) or (
            args.mode in ("stt", "transcribe") and not 1 <= args.max_seconds <= MAX_SECONDS):
        raise Failure("invalid_args")
    args.home = os.path.abspath(getattr(args, "home", "") or home)
    return args


def model_check(path: Path, expected: tuple[str, ...]) -> dict:
    digest = None
    exists = False
    try:
        with regular_file(path) as file:
            exists = True
            if os.fstat(file.fileno()).st_size <= 512 * 1024 * 1024:
                hasher = hashlib.sha256()
                total = 0
                while chunk := file.read(1024 * 1024):
                    total += len(chunk)
                    if total > 512 * 1024 * 1024:
                        break
                    hasher.update(chunk)
                else:
                    digest = hasher.hexdigest()
    except (OSError, ValueError):
        pass
    return dict(exists=exists, sha256=digest, verified=digest in expected)


def tool_output(command: list[str], env: dict[str, str]) -> tuple[int, bytes]:
    """Read a bounded diagnostic without forwarding tool paths or raw output."""
    deadline = time.monotonic() + 3
    with subprocess.Popen(command, env=env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                          stderr=subprocess.STDOUT, bufsize=0) as proc:
        try:
            data = bytearray()
            with selectors.PollSelector() as sel:
                sel.register(proc.stdout, selectors.EVENT_READ)
                while remaining := max(0, deadline - time.monotonic()):
                    if not sel.select(remaining):
                        break
                    chunk = os.read(proc.stdout.fileno(), 8192)
                    if not chunk:
                        return proc.wait(timeout=max(0, deadline - time.monotonic())), bytes(data)
                    data.extend(chunk)
                    if len(data) > LINE_MAX:
                        break
            return 1, b""
        finally:
            reap_tree(proc)


VERSION_LINES = {
    "ffmpeg": rb"^ffmpeg version ([0-9][\w.+~-]*)",
    "whisper-cli": rb"^(?:whisper(?:\.cpp|-cli)?(?: version)?[: ]+|version[: ]+|v?)([0-9]+\.[0-9]+(?:\.[0-9]+)?[\w.+~-]*)\s*$",
    "espeak-ng": rb"^eSpeak NG text-to-speech: ([0-9][\w.+~-]*)",
    "paplay": rb"^(?:paplay|pacat) ([0-9][\w.+~-]*)",
    "aplay": rb"^aplay: version ([0-9][\w.+~-]*)",
    "pw-play": rb"^Linked with libpipewire ([0-9][\w.+~-]*)",
}


def voice_entry(path: Path, lang_only: bool = True) -> dict | None:
    """Validate one regular Piper model pair and optionally return metadata."""
    try:
        info = path.lstat()
    except OSError:
        return None
    if not stat.S_ISREG(info.st_mode) or info.st_size <= 0 or info.st_size > MODEL_MAX:
        return None
    sidecar = path.with_name(path.name + ".json")
    try:
        side_info = sidecar.lstat()
    except OSError:
        return None
    if not stat.S_ISREG(side_info.st_mode) or side_info.st_size <= 0 or side_info.st_size > FILE_MAX:
        return None
    lang = ""
    try:
        with regular_file(sidecar) as file:
            meta = json.loads(file.read(FILE_MAX))
        language = meta.get("language") if isinstance(meta, dict) else None
        code = language.get("code") if isinstance(language, dict) else None
        if isinstance(code, str) and len(code) >= 2:
            lang = code[:2].lower()
    except (OSError, ValueError, TypeError, UnicodeError):
        lang = ""
    if lang not in ("ru", "en"):
        name = path.stem.lower()
        if name.startswith("ru_"):
            lang = "ru"
        elif name.startswith("en_"):
            lang = "en"
    if lang_only and lang not in ("ru", "en"):
        return None
    return {"name": path.stem, "lang": lang, "size": info.st_size}


def voice_directory(args: argparse.Namespace) -> Path:
    raw = args.dir or str(Path(args.home) / ".local" / "share" / "we-voice" / "voices")
    directory = local_path(raw, args.home)
    if directory is None:
        raise Failure("invalid_args")
    try:
        info = directory.lstat()
    except OSError:
        raise Failure("voice_dir_missing") from None
    if not stat.S_ISDIR(info.st_mode) or stat.S_ISLNK(info.st_mode):
        raise Failure("voice_dir_missing")
    return directory


def voices(args: argparse.Namespace) -> int:
    try:
        directory = voice_directory(args)
        name = args.name
        if name:
            if not re.fullmatch(r"[A-Za-z0-9_.+-]{1,128}", name):
                raise Failure("invalid_args")
            path = directory / (name + ".onnx")
            entry = voice_entry(path)
            if entry is None or entry["name"] != name:
                raise Failure("voice_missing")
            result = {"ok": True, **entry, "path": str(path), "sha256": sha256_file(path)}
        else:
            entries = []
            with os.scandir(directory) as scan:
                paths = [Path(item.path) for item in scan if item.name.endswith(".onnx")][:VOICE_MAX]
            for path in sorted(paths, key=lambda p: p.name):
                entry = voice_entry(path)
                if entry is not None:
                    entries.append(entry)
            result = {"ok": True, "dir": str(directory), "voices": entries}
        print(json.dumps(result, ensure_ascii=False, separators=(",", ":")), flush=True)
    except Failure as error:
        print(json.dumps({"ok": False, "issues": [str(error)]}, separators=(",", ":")), flush=True)
    return 0


def doctor(args: argparse.Namespace) -> int:
    issues = []
    device = {"input": getattr(args, "input_device", "default") or "default",
              "output": getattr(args, "output_device", "") or "default",
              "voice": getattr(args, "voice", "") or "default"}
    checks = {"linux": sys.platform.startswith("linux")}
    if checks["linux"]:
        try:
            enable_cleanup()
            env, _ = child_env(args)
        except Failure as error:
            issues.append(str(error))
            env = None
    else:
        issues.append("unsupported_platform")
        env = None
    for name in ("ffmpeg", "whisper-cli", "espeak-ng", args.player):
        path = executable(name)
        info = dict(present=bool(path), version=None)
        checks[name] = info
        if not path:
            issues.append(f"{name}_missing")
        elif env is not None:
            try:
                ret, data = tool_output([path, "-version" if name == "ffmpeg" else "--version"], env)
                if ret == 0:
                    match = re.search(VERSION_LINES[name], data, re.MULTILINE)
                    if match:
                        info["version"] = match[1].decode("ascii")
                if name == "whisper-cli":
                    _, help_data = tool_output([path, "--help"], env)
                    info["vad"] = b"--vad-model" in help_data and b"--vad-threshold" in help_data
                    if not info["vad"]:
                        issues.append("whisper_vad_unsupported")
                elif ret != 0 or info["version"] is None:
                    issues.append(f"{name}_version_unavailable")
            except (OSError, subprocess.TimeoutExpired):
                issues.append(f"{name}_check_failed")
    cache = Path(args.home) / ".cache" / "we-voice"
    for label, path, expected in (
        ("model", local_path(args.model_path, args.home) or cache / "ggml-base.bin", (MODELS["base"], MODELS["small"])),
        ("vad", local_path(args.vad_model, args.home) or cache / "ggml-silero-v6.2.0.bin", (MODELS["vad"],)),
    ):
        check = model_check(path, expected)
        checks[label] = check
        if not check["verified"]:
            issues.append(f"{label}_unverified" if check["exists"] else f"{label}_missing")
    device_status = dict(device)
    pulse = executable("pactl")
    if env is not None and pulse:
        try:
            ret, data = tool_output([pulse, "list", "short", "sources"], env)
            sources = [line.split(b"\t")[1].decode("utf-8", "replace")
                       for line in data.splitlines() if len(line.split(b"\t")) > 1]
            ret2, data2 = tool_output([pulse, "list", "short", "sinks"], env)
            sinks = [line.split(b"\t")[1].decode("utf-8", "replace")
                     for line in data2.splitlines() if len(line.split(b"\t")) > 1]
            device_status["pulse_sources"] = len(sources) if ret == 0 else 0
            device_status["pulse_sinks"] = len(sinks) if ret2 == 0 else 0
            if device["input"] != "default" and device["input"] not in sources:
                issues.append("input_device_missing")
            if device["output"] != "default" and device["output"] not in sinks:
                issues.append("output_device_missing")
        except (OSError, subprocess.TimeoutExpired):
            issues.append("device_check_failed")
    else:
        device_status["pulse_sources"] = None
        device_status["pulse_sinks"] = None
    checks["devices"] = device_status
    sys.stdout.buffer.write(json_line(dict(ok=not issues, checks=checks, issues=issues)))
    sys.stdout.buffer.flush()
    return 0


class TestPeer:
    """Drive the real helper over pipes without trusting a blocking readline."""

    def __init__(self, args: list[str], env: dict[str, str]) -> None:
        self.proc = subprocess.Popen([sys.executable, "-B", __file__, *args], env=env,
                                     stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                     stderr=subprocess.PIPE, bufsize=0)
        self.sel = selectors.PollSelector()
        self.sel.register(self.proc.stdout, selectors.EVENT_READ)
        self.buffer = bytearray()

    def __enter__(self) -> "TestPeer":
        return self

    def __exit__(self, *exc: object) -> None:
        try:
            self.proc.stdin.close()
            try:
                self.proc.wait(timeout=6)
            except subprocess.TimeoutExpired:
                reap_tree(self.proc)
        finally:
            close_pipes(self.proc)
            self.sel.close()

    def send(self, cmd: str, **fields: object) -> None:
        self.proc.stdin.write(json_line(dict(cmd=cmd, **fields)))

    def expect(self, event: str, **fields: object) -> dict:
        deadline = time.monotonic() + 4
        while time.monotonic() < deadline:
            if b"\n" in self.buffer:
                line, _, self.buffer = self.buffer.partition(b"\n")
                value = json.loads(line)
                if value.get("event") in ("level", "progress") and value.get("event") != event:
                    continue
                check(value.get("event") == event and all(value.get(k) == v for k, v in fields.items()))
                return value
            if self.sel.select(max(0, deadline - time.monotonic())):
                data = os.read(self.proc.stdout.fileno(), 4096)
                check(bool(data))
                self.buffer.extend(data)
        raise AssertionError("protocol timeout")

    def exit(self, status: int) -> None:
        check(self.proc.wait(timeout=4) == status and not self.proc.stderr.read(1))
        check(not self.buffer and not self.proc.stdout.read(1))


def check(condition: bool) -> None:
    if not condition:
        raise AssertionError("self-test check failed")


def fixture_command(path: Path, source: str) -> None:
    path.write_text(f"#!{sys.executable}\n" + source, encoding="utf-8")
    path.chmod(0o700)


def stt_test(folder: Path, env: dict[str, str], wav: Path) -> None:
    model = folder / "model"
    model.write_bytes(b"fixture")
    args = ["stt", "--lang", "en", "--max-seconds", "1", "--model-path", str(model),
            "--vad-model", str(model), "--input-file", str(wav), "--fixture-mode"]
    whisper = folder / "whisper-cli"
    fixture_command(whisper, """import os, sys, time, wave
from pathlib import Path
args = sys.argv
wav = Path(args[args.index('-f') + 1])
txt = Path(args[args.index('-of') + 1] + '.txt')
assert wav.parent.stat().st_mode & 0o777 == 0o700
assert wav.stat().st_mode & 0o777 == txt.stat().st_mode & 0o777 == 0o600
with wave.open(str(wav)) as f:
    assert f.getnframes() == 16000 and args[args.index('-vt') + 1] == '0.5' and '--vad' in args
mode = Path(args[args.index('-m') + 1]).read_bytes()
if mode == b'long':
    time.sleep(90)
if mode != b'no-vad':
    print('whisper_vad_segments_from_probs: Final speech segments after filtering: 1', file=sys.stderr)
txt.write_bytes(b'Offline fixture.' if mode != b'invalid' else bytes([255]))
""")
    with TestPeer(args, env) as peer:
        peer.expect("ready", protocol=1)
        peer.send("start")
        peer.expect("capture_started")
        peer.expect("level", seconds=0.1, clipping=True)
        peer.send("cancel")
        peer.expect("cancelled")
        peer.exit(0)
        check(not list(folder.glob("we-voice-*")))
    for mode, reason, text in ((b"fixture", "ok", "Offline fixture."), (b"invalid", "silence", ""),
                               (b"no-vad", "vad_error", ""), (b"long", None, "")):
        model.write_bytes(mode)
        with TestPeer(args, env) as peer:
            peer.expect("ready", protocol=1)
            peer.send("start")
            peer.expect("capture_started")
            peer.expect("limit", seconds=1.0, bytes=BYTES_PER_SECOND)
            check(not peer.buffer and not peer.sel.select(0.03))
            peer.send("stop")
            peer.expect("recognizing")
            if reason:
                peer.expect("result", reason=reason, text=text, speech=bool(text))
                peer.send("quit")
                peer.exit(0)
            else:
                peer.send("cancel")
                peer.expect("cancelled")
                peer.exit(0)
            check(not list(folder.glob("we-voice-*")))
    with TestPeer(args, env) as peer:
        peer.expect("ready", protocol=1)
        peer.send("start")
        peer.expect("capture_started")
        peer.send("stop")
        peer.expect("result", reason="capture_incomplete", text="", speech=False)
        peer.send("quit")
        peer.exit(0)
    with TestPeer([*args, "--probe"], env) as peer:
        peer.expect("ready")
        peer.send("start")
        peer.expect("capture_started")
        peer.expect("level")
        peer.send("stop")
        peer.expect("stopped")
        peer.send("start")
        peer.expect("capture_started")
        peer.proc.stdin.write(b"{\"cmd\":\"cancel\",\"cmd\":\"quit\"}\n")
        peer.expect("error", code="malformed_command")
        peer.exit(1)
    with TestPeer([*args, "--probe"], env) as peer:
        peer.expect("ready")
        peer.proc.stdin.write(b" " * LINE_MAX)
        peer.expect("error", code="line_too_long")
        peer.exit(1)
    with TestPeer([*args, "--probe"], env) as peer:
        peer.expect("ready")
        peer.send("unknown")
        peer.expect("error", code="unknown_command")
        peer.exit(1)

    # Exercise stdin q, the final drain, early EOF and odd PCM through the
    # actual device-capture code path, using no audio device.
    fixture_command(folder / "ffmpeg", r"""import os, sys
from pathlib import Path
assert ['-f', 'alsa', '-i', 'default'] == sys.argv[sys.argv.index('-f'):][:4]
assert not os.environ.get('PULSE_SERVER', '').startswith('tcp:')
mode = Path(os.environ['HOME'], 'model').read_bytes()
if mode == b'early':
    sys.exit(0)
sys.stdout.buffer.write(bytes(3200))
sys.stdout.buffer.flush()
assert sys.stdin.buffer.readline() == bytes((113, 10))
if mode == b'loss':
    print('synthetic input overrun', file=sys.stderr)
sys.stdout.buffer.write(b'\x00' if mode == b'odd' else b'\x00\x00')
""")
    for mode in (b"early", b"odd", b"loss", b"clean"):
        model.write_bytes(mode)
        extra = ["--probe"] if mode == b"clean" else []
        with TestPeer([*args[:-3], "--fixture-mode", "--max-seconds", "5", "--backend", "alsa", *extra],
                      {**env, "PULSE_SERVER": "tcp:invalid.example"}) as peer:
            peer.expect("ready")
            peer.send("start")
            peer.expect("capture_started")
            if mode != b"early":
                peer.expect("level", seconds=0.1, db=None)
                peer.send("stop")
            if mode == b"early":
                peer.expect("error", code="capture_failed")
            elif mode in (b"odd", b"loss"):
                peer.expect("result", reason="capture_incomplete", text="", speech=False)
            else:
                peer.expect("stopped")
            peer.send("quit")
            peer.exit(0)


def tts_test(folder: Path, env: dict[str, str], wav: Path) -> None:
    marker = folder / "descendant"
    fixture_command(folder / "espeak-ng", f"""import os, shutil, sys, time
from pathlib import Path
text = sys.stdin.buffer.read().strip()
assert text not in b' '.join(os.fsencode(arg) for arg in sys.argv)
assert sys.argv[1:7] == ['-b', '1', '-v', 'en-us', '-s', '150'] and sys.argv[-1] == '--stdin'
def mark(path, value):
    temp = path.with_name(path.name + '.tmp')
    temp.write_text(value)
    os.replace(temp, path)
if text == b'wait here':
    if os.fork() == 0:
        mark(Path({str(marker)!r}), str(os.getpid()) + ' ' + str(os.getpgrp()))
    time.sleep(90)
shutil.copyfile({str(wav)!r}, sys.argv[sys.argv.index('-w') + 1])
""")
    fixture_command(folder / "paplay", """import os, sys, time, wave
from pathlib import Path
assert sys.argv[1:] == ['--file-format=wav']
with wave.open(sys.stdin.buffer) as f:
    assert f.getnframes() and f.readframes(1)
mode = Path(os.environ['HOME'], 'player-mode').read_bytes()
if mode == b'fail':
    sys.exit(1)
if mode == b'wait':
    target = Path(os.environ['HOME'], 'playing')
    temp = target.with_name(target.name + '.tmp')
    temp.write_text(str(os.getpid()))
    os.replace(temp, target)
    time.sleep(90)
""")
    player_mode = folder / "player-mode"
    player_mode.write_bytes(b"ok")
    args = ["tts", "--lang", "en", "--fixture-mode"]
    with TestPeer(args, env) as peer:
        peer.expect("ready")
        peer.send("speak", text="[[unsafe]]")
        peer.expect("error", code="invalid_text")
        peer.send("speak", text="Offline fixture")
        peer.expect("done")
        peer.send("speak", text="wait here")
        deadline = time.monotonic() + 4
        while not marker.exists() and time.monotonic() < deadline:
            time.sleep(0.01)
        pid, group = map(int, marker.read_text().split())
        check(os.getpgid(peer.proc.pid) == group)
        peer.send("speak", text="Too soon")
        peer.expect("error", code="busy")
        peer.send("stop")
        peer.expect("stopped")
        try:
            os.kill(pid, 0)
        except ProcessLookupError:
            pass
        else:
            raise AssertionError("orphan child")
        peer.exit(0)
        check(not list(folder.glob("we-voice-*")))
    with TestPeer(args, env) as peer:
        peer.expect("ready")
        peer.send("speak", text="Offline fixture")
        peer.expect("done")
        player_mode.write_bytes(b"fail")
        peer.send("speak", text="Offline fixture")
        peer.expect("error", code="playback_failed")
        check(not peer.buffer and not peer.sel.select(0.03))
        player_mode.write_bytes(b"wait")
        peer.send("speak", text="Offline fixture")
        playing = folder / "playing"
        deadline = time.monotonic() + 4
        while not playing.exists() and time.monotonic() < deadline:
            time.sleep(0.01)
        check(playing.exists())
        peer.send("stop")
        peer.expect("stopped")
        peer.exit(0)
        check(not list(folder.glob("we-voice-*")))
    player_mode.write_bytes(b"ok")
    with TestPeer(args, env) as peer:
        peer.expect("ready")
        text = "First " + ("word " * 25) + "end. Second " + ("word " * 25) + "end."
        peer.send("say", text=text)
        got = [peer.expect("chunk")["text"], peer.expect("chunk")["text"]]
        peer.expect("done")
        check(len(got) == 2 and len(" ".join(got).encode()) <= TEXT_MAX)
        peer.send("say", text="   ")
        peer.expect("error", code="invalid_text")
        source = folder / "source.md"
        source.write_text("# Heading\n\n**bold** and [link](https://example.invalid)\n", encoding="utf-8")
        source.chmod(0o600)
        peer.send("say", file=str(source))
        peer.expect("chunk", text="Heading bold and link")
        peer.expect("done")
        peer.send("quit")
        peer.exit(0)
        check(not list(folder.glob("we-voice-*")))
    target = folder / "out.wav"
    with TestPeer(args, env) as peer:
        peer.expect("ready")
        peer.send("say", text="Saved audio.", out=str(target))
        peer.expect("chunk", text="Saved audio.")
        peer.expect("done")
        with wave.open(str(target), "rb") as reader:
            check(reader.getnframes() > 0 and reader.getnchannels() == 1)
        peer.send("say", text="Again.", out=str(target))
        peer.expect("error", code="output_exists")
        peer.send("say", text="Wrong suffix.", out=str(folder / "bad.txt"))
        peer.expect("error", code="invalid_out")
        peer.send("quit")
        peer.exit(0)
        check(not list(folder.glob("we-voice-*")))


def transcribe_test(folder: Path, env: dict[str, str], wav: Path) -> None:
    model = folder / "model"
    model.write_bytes(b"fixture")
    mode_file = folder / "tx-mode"
    mode_file.write_bytes(b"tx-ok")
    args = ["transcribe", "--lang", "en", "--model-path", str(model),
            "--vad-model", str(model), "--fixture-mode"]
    fixture_command(folder / "ffmpeg", r"""import os, sys, wave
from pathlib import Path
args = sys.argv
assert args[1:6] == ['-hide_banner', '-loglevel', 'error', '-nostats', '-xerror']
source = Path(args[args.index('-i') + 1])
assert source.is_file() and not source.is_symlink()
raw = source.read_bytes()
assert raw[:4] == b'RIFF' and raw[8:12] == b'WAVE' and raw[36:40] == b'data'
assert int.from_bytes(raw[40:44], 'little') == len(raw) - 44
assert args[args.index('-vn') + 1] == '-ar'
assert args[args.index('-ar') + 1] == '16000'
assert args[args.index('-ac') + 1] == '1'
assert args[args.index('-c:a') + 1] == 'pcm_s16le'
assert args[args.index('-f') + 1] == 'wav'
target = Path(args[-1])
assert target.name == 'audio.wav' and target.parent.stat().st_mode & 0o777 == 0o700
mode = Path(os.environ['HOME'], 'tx-mode').read_bytes()
if mode == b'decode-fail':
    sys.exit(1)
if mode == b'malformed':
    target.write_bytes(b'not a wave file')
    sys.exit(0)
frames = 16000 * (5 if mode == b'audio-long' else 1)
with wave.open(str(target), 'wb') as writer:
    writer.setparams((1, 2, 16000, 0, 'NONE', 'not compressed'))
    writer.writeframes(b'\x01\x00' * frames)
""")
    fixture_command(folder / "whisper-cli", r"""import os, sys, time, wave
from pathlib import Path
args = sys.argv
home = Path(os.environ['HOME'])
assert '--vad' in args and Path(args[args.index('-vm') + 1]) == home / 'model'
assert Path(args[args.index('-m') + 1]) == home / 'model'
assert args[args.index('-vt') + 1] == '0.5'
assert args[args.index('-t') + 1] == '4'
assert args[args.index('-l') + 1] == 'en'
assert all(flag in args for flag in ('-ng', '-nf', '-nt', '-otxt', '-pp'))
source = Path(args[args.index('-f') + 1])
text = Path(args[args.index('-of') + 1] + '.txt')
assert source.parent.stat().st_mode & 0o777 == 0o700
assert source.stat().st_mode & 0o777 == text.stat().st_mode & 0o777 == 0o600
with wave.open(str(source), 'rb') as reader:
    assert (reader.getnchannels(), reader.getsampwidth(), reader.getframerate()) == (1, 2, 16000)
mode = Path(os.environ['HOME'], 'tx-mode').read_bytes()
def mark(path, value):
    temp = path.with_name(path.name + '.tmp')
    temp.write_text(value)
    os.replace(temp, path)
if mode == b'whisper-long':
    if os.fork() == 0:
        mark(home / 'whisper-child', str(os.getpid()))
        time.sleep(90)
        os._exit(0)
    mark(home / 'whisper-started', str(os.getpid()))
    time.sleep(90)
if mode == b'tx-silence':
    print('whisper_vad_segments_from_probs: Final speech segments after filtering: 0', file=sys.stderr)
    sys.exit(0)
print('whisper_vad_segments_from_probs: Final speech segments after filtering: 1', file=sys.stderr)
print('whisper_print_progress_callback: progress =   0%', file=sys.stderr)
print('whisper_print_progress_callback: progress =  50%', file=sys.stderr)
print('whisper_print_progress_callback: progress =  50%', file=sys.stderr)
print('whisper_print_progress_callback: progress = 100%', file=sys.stderr)
text.write_bytes('Offline transcription тест.'.encode('utf-8'))
""")
    expected = "Offline transcription тест."
    payload = (expected + "\n").encode("utf-8")
    target = folder / "transcript.txt"
    with TestPeer(args, env) as peer:
        peer.expect("ready", protocol=1)
        peer.send("transcribe", file=str(wav), out=str(target))
        peer.expect("progress", stage="decode", percent=0)
        peer.expect("progress", stage="decode", percent=100)
        peer.expect("progress", stage="transcribe", percent=0)
        peer.expect("progress", stage="transcribe", percent=50)
        peer.expect("progress", stage="transcribe", percent=100)
        peer.expect("done", path=str(target), bytes=len(payload), chars=len(expected))
        check(target.stat().st_mode & 0o777 == 0o600 and target.read_bytes() == payload)
        check(not list(folder.glob("we-voice-*")))
        stale = folder / "stale.wav"
        raw = bytearray(wav.read_bytes())
        raw[4:8] = (len(raw) - 8 + 32000).to_bytes(4, "little")
        raw[40:44] = (len(raw) - 44 + 32000).to_bytes(4, "little")
        stale_bytes = bytes(raw)
        stale.write_bytes(stale_bytes)
        stale.chmod(0o600)
        stale_target = folder / "stale.txt"
        peer.send("transcribe", file=str(stale), out=str(stale_target))
        peer.expect("progress", stage="decode", percent=0)
        peer.expect("progress", stage="decode", percent=100)
        peer.expect("progress", stage="transcribe", percent=0)
        peer.expect("progress", stage="transcribe", percent=50)
        peer.expect("progress", stage="transcribe", percent=100)
        peer.expect("done", path=str(stale_target), bytes=len(payload), chars=len(expected))
        check(stale.read_bytes() == stale_bytes and stale_target.stat().st_mode & 0o777 == 0o600)
        check(not list(folder.glob("we-voice-*")))
        peer.send("transcribe", file=str(wav), out=str(target))
        peer.expect("error", code="output_exists")
        check(target.read_bytes() == payload and not list(folder.glob("we-voice-*")))
        link_out = folder / "linked.txt"
        link_out.symlink_to(target)
        peer.send("transcribe", file=str(wav), out=str(link_out))
        peer.expect("error", code="output_exists")
        link_in = folder / "linked.wav"
        link_in.symlink_to(wav)
        linked_target = folder / "linked-output.txt"
        peer.send("transcribe", file=str(link_in), out=str(linked_target))
        peer.expect("error", code="invalid_file")
        check(not linked_target.exists() and not list(folder.glob("we-voice-*")))
        mode_file.write_bytes(b"decode-fail")
        decode_target = folder / "decode-fail.txt"
        peer.send("transcribe", file=str(wav), out=str(decode_target))
        peer.expect("error", code="decode_failed")
        check(not decode_target.exists() and not list(folder.glob("we-voice-*")))
        mode_file.write_bytes(b"malformed")
        malformed_target = folder / "malformed.txt"
        peer.send("transcribe", file=str(wav), out=str(malformed_target))
        peer.expect("error", code="decode_failed")
        check(not malformed_target.exists() and not list(folder.glob("we-voice-*")))
        mode_file.write_bytes(b"tx-silence")
        silent_target = folder / "silent.txt"
        peer.send("transcribe", file=str(wav), out=str(silent_target))
        peer.expect("error", code="silence")
        check(not silent_target.exists() and not list(folder.glob("we-voice-*")))
        mode_file.write_bytes(b"whisper-long")
        for name in ("whisper-started", "whisper-child"):
            try:
                (folder / name).unlink()
            except FileNotFoundError:
                pass
        long_target = folder / "long.txt"
        peer.send("transcribe", file=str(wav), out=str(long_target))
        peer.expect("progress", stage="decode", percent=0)
        peer.expect("progress", stage="decode", percent=100)
        peer.expect("progress", stage="transcribe", percent=0)
        deadline = time.monotonic() + 4
        while ((not (folder / "whisper-started").exists()
                or not (folder / "whisper-child").exists()) and time.monotonic() < deadline):
            time.sleep(0.01)
        check((folder / "whisper-started").exists() and (folder / "whisper-child").exists())
        peer.send("transcribe", file=str(wav), out=str(folder / "busy.txt"))
        peer.expect("error", code="busy")
        peer.send("cancel")
        peer.expect("cancelled")
        for name in ("whisper-started", "whisper-child"):
            try:
                os.kill(int((folder / name).read_text()), 0)
            except ProcessLookupError:
                pass
            else:
                raise AssertionError("orphan child")
        check(not long_target.exists() and not (folder / "busy.txt").exists())
        check(not list(folder.glob("we-voice-*")))
        peer.exit(0)
    mode_file.write_bytes(b"audio-long")
    too_long = folder / "too-long.txt"
    with TestPeer([*args, "--max-seconds", "1"], env) as peer:
        peer.expect("ready", protocol=1)
        peer.send("transcribe", file=str(wav), out=str(too_long))
        peer.expect("error", code="audio_too_long")
        check(not too_long.exists() and not list(folder.glob("we-voice-*")))
        peer.send("quit")
        peer.exit(0)


def self_test() -> int:
    """Run installed-script smoke tests with no model or live audio device."""
    stage = "platform"
    try:
        check(sys.platform.startswith("linux"))
        enable_cleanup()
        real_espeak = executable("espeak-ng")
        with tempfile.TemporaryDirectory(prefix="we-voice-self-test-") as tmp:
            folder = Path(tmp)
            env = {"PATH": tmp + os.pathsep + os.environ.get("PATH", os.defpath), "HOME": tmp, "TMPDIR": tmp}
            stage = "WAV and RMS"
            pcm = struct.pack("<h", -32768) * RATE * 2
            wav = folder / "fixture.wav"
            write_wav(wav, pcm)
            with regular_file(wav) as audio:
                check(wav_duration(audio) == 2 and wav.stat().st_mode & 0o777 == 0o600)
                with wave.open(audio) as reader:
                    check(reader.readframes(2 * RATE) == pcm)
            check(level(bytes(WINDOW)) == (None, False))
            check(level(pcm[:WINDOW]) == (None, True))
            db, clip = level(struct.pack("<hh", 16384, -16384) * (WINDOW // 4))
            check(abs(db + 6.0206) < 0.001 and not clip)
            check(level(struct.pack("<h", 32767))[1] and not level(struct.pack("<h", -32767))[1])
            # Live DC offset regression: a constant 7000 offset with quiet AC
            # silence must read as silence instead of a false -13 dBFS signal.
            dc = struct.pack("<h", 7000) * (WINDOW // 2)
            check(level(dc) == (None, False))
            mixed = struct.pack("<hh", 7032, 6968) * (WINDOW // 4)
            quiet, quiet_clip = level(mixed)
            check(quiet is not None and abs(quiet + 60.2) < 0.5 and not quiet_clip)
            stage = "text validation"
            for raw in (b"", b"   ", b" ...!?", b"THANK YOU! Thank you...", b"\xff", "Субтитры!".encode()):
                check(transcript(raw) == ("", "silence"))
            check(transcript(b"Please subscribe to updates.")[1] == "ok")
            check(transcript(b"x" * (TEXT_MAX + 1))[1] == "stt_error")
            check(speech_bytes("Ж" * (TEXT_MAX // 2) + "")[-1:] == b"\n")
            for text in (" ", "nul\x00", "cr\r", "<ssml>", "[[pronounce]]", "\ud800", "Ж" * (TEXT_MAX // 2 + 1)):
                try:
                    speech_bytes(text)
                except Failure as error:
                    check(str(error) == "invalid_text")
                else:
                    raise AssertionError("unsafe text accepted")
            stage = "say preparation"
            check(prepare_say("# Heading\n\n**bold** [link](https://example.invalid)") == ["Heading bold link"])
            runs = split_languages("Привет, это Denis. Hello, this is English.", "ru")
            check(runs[0][0] == "ru" and runs[-1][0] == "en" and "Denis" in runs[-1][1])
            single_args = arguments(["tts", "--lang", "ru", "--fixture-mode"])
            single = Job(single_args, env)
            try:
                check(single._runs("Привет, это Denis. Hello, this is English.") ==
                      [("ru", "Привет, это Denis. Hello, this is English.")])
                check(detect_language("Hello, world") == "en")
                check(detect_language("Привет, мир") == "ru")
            finally:
                single.close()
            auto_args = arguments(["tts", "--lang", "auto", "--fixture-mode"])
            auto = Job(auto_args, env)
            try:
                check(auto._runs("Hello, world") == [("en", "Hello, world")])
            finally:
                auto.close()
            tandem_args = arguments(["tts", "--lang", "ru", "--lang-switch", "--fixture-mode"])
            tandem = Job(tandem_args, env)
            try:
                runs = tandem._runs("Привет, это Denis. Hello, this is English.")
                check(len(runs) >= 2 and runs[-1][0] == "en")
            finally:
                tandem.close()
            voice_dir = folder / "voices"
            voice_dir.mkdir()
            model = voice_dir / "ru_RU-test.onnx"
            model.write_bytes(b"model")
            (voice_dir / "ru_RU-test.onnx.json").write_text('{"language":{"code":"ru_RU"}}', encoding="utf-8")
            entry = voice_entry(model)
            check(entry is not None and entry["name"] == "ru_RU-test" and entry["lang"] == "ru")
            link = voice_dir / "en_US-link.onnx"
            try:
                link.symlink_to(model)
            except OSError:
                pass
            else:
                check(voice_entry(link) is None)
            try:
                prepare_say(" ")
            except Failure as error:
                check(str(error) == "invalid_text")
            else:
                raise AssertionError("empty say accepted")
            stage = "STT protocol"
            stt_test(folder, env, wav)
            stage = "TTS protocol and process tree"
            tts_test(folder, env, wav)
            stage = "transcribe protocol and cleanup"
            transcribe_test(folder, env, wav)
            if real_espeak:
                stage = "eSpeak synthesis"
                output = folder / "espeak.wav"
                private_file(output)
                rc = subprocess.run([real_espeak, "-b", "1", "-v", "en-us", "-s", "150", "-w",
                                     str(output), "--stdin"], input=b"Offline synthesis test.\n", env=env,
                                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=10).returncode
                with regular_file(output) as audio:
                    check(rc == 0 and wav_duration(audio) > 0)
        print("self-test: OK (WAV/RMS, text, STT/TTS/transcribe protocol, cancellation, cleanup; eSpeak: "
              + ("OK" if real_espeak else "SKIP (not installed)") + ")", flush=True)
        return 0
    except (AssertionError, Failure, OSError, ValueError, subprocess.TimeoutExpired, wave.Error):
        print(f"self-test: FAIL ({stage})", flush=True)
        return 1


def main(argv: list[str]) -> int:
    stopped = False

    def interrupt(signum: int, frame: object) -> None:
        # Do not interrupt Popen or temporary-file creation between ownership
        # and registration for cleanup.
        nonlocal stopped
        stopped = True

    args = None
    wire = None
    try:
        args = arguments(argv)
        os.umask(0o077)
        signal.signal(signal.SIGTERM, interrupt)
        signal.signal(signal.SIGINT, interrupt)
        if args.self_test:
            return self_test()
        if args.mode == "doctor":
            return doctor(args)
        if args.mode == "voices":
            if not sys.platform.startswith("linux"):
                print(json.dumps({"ok": False, "issues": ["unsupported_platform"]}, separators=(",", ":")), flush=True)
                return 0
            return voices(args)
        if not sys.platform.startswith("linux"):
            for event in ({"event": "ready", "protocol": 1}, {"event": "error", "code": "unsupported_platform"}):
                sys.stdout.buffer.write(json_line(event))
                sys.stdout.buffer.flush()
            return 1
        wire = Protocol()
        status = Helper(args, wire).run(lambda: stopped)
        if not stopped:
            wire.drain()
        return status
    except BrokenPipeError:
        return 1
    except (Failure, OSError, ValueError, subprocess.TimeoutExpired) as error:
        code = str(error) if isinstance(error, Failure) else "helper_failed"
        try:
            if wire is None:
                if args is not None and args.mode == "doctor":
                    event = dict(ok=False, checks={}, issues=[code])
                else:
                    event = dict(event="error", code=code)
                sys.stdout.buffer.write(json_line(event))
                sys.stdout.buffer.flush()
            elif code not in ("output_blocked", "output_overflow"):
                wire.emit("error", code=code)
                wire.drain()
        except (OSError, Failure):
            pass  # The protocol peer may already have closed its pipe.
        return 1
    finally:
        if wire is not None:
            wire.selector.close()


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))

# EOF: "voice_helper.py"
