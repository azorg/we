# File: "install-lua-extensions.py"

import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile


# Upstream model cards and artifacts are pinned to the same Piper voices revision.
BASE = "https://huggingface.co/rhasspy/piper-voices/resolve/8d2c956a41f53fda9e69322732b123196795ab29"
VOICES = (
    ("", "ru/ru_RU/denis/medium/ru_RU-denis-medium.onnx",
     "879bc365cb14d1380e3f5ed6044162ccf54c99f6161871569b7f830aec3ce841",
     "5891b94580ae739a8cdc5d17591db6800333f85164d13599aca893883d99b9eb"),
    ("_en", "en/en_US/ljspeech/medium/en_US-ljspeech-medium.onnx",
     "6f52a751e2349abe7a76735eb09dc1875298c77ea2342ffd2fef79ff81b87f22",
     "141d612cc0a95ed7efc1ca936b845c2364967f2e9217c5dbfcf69fc4d6c65860"),
)


def matches(path, expected):
    if path.is_symlink() or not path.is_file():
        return False
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest() == expected


def fetch(target, remote_path, expected):
    if matches(target, expected):
        return
    print(f"Downloading {target.name}", flush=True)
    with tempfile.NamedTemporaryFile(dir=target.parent, delete=False) as stream:
        temporary = Path(stream.name)
    try:
        subprocess.run([
            "curl", "-q", "--fail", "--silent", "--show-error", "--location",
            "--proto", "=https", "--proto-redir", "=https", "--connect-timeout", "20",
            "--max-time", "300", "--max-filesize", "70000000", "--output", str(temporary),
            f"{BASE}/{remote_path}",
        ], check=True)
        if not matches(temporary, expected):
            raise ValueError(f"SHA-256 mismatch for {target.name}")
        temporary.replace(target)
    finally:
        temporary.unlink(missing_ok=True)


def extensions(we, source):
    result = {}
    for row in json.loads(we("ext", "list", "--dir", str(source), "--json") or "null") or []:
        path = Path(row["path"])
        if path.parent != source or row["runtime"] != "lua":
            continue
        name = row["name"]
        if not row["valid"] or not name or name in result or path.is_symlink():
            raise ValueError(f"invalid or duplicate Lua package: {path}")
        result[name] = path
    if "voice" not in result:
        raise ValueError("Lua package voice was not found")
    return result


def configure_voices(we, directory):
    def get(key):
        return json.loads(we("ext", "config", "voice", key))

    def set_value(key, value):
        we("ext", "config", "voice", key, str(value))

    for suffix, remote_path, digest, _ in VOICES:
        model, sha = f"piper_model{suffix}", f"piper_sha256{suffix}"
        if not get(model) and not get(sha):
            set_value(model, directory / Path(remote_path).name)
            set_value(sha, digest)
    command = get("piper_command")
    if not command and (piper := shutil.which("piper")):
        command = os.path.abspath(piper)
        set_value("piper_command", command)
    if command and os.access(Path(command).expanduser(), os.X_OK):
        settings = we("ext", "config", "voice").splitlines()
        if 'tts_engine = "espeak" (default)' in settings:
            set_value("tts_engine", "piper")
    else:
        print("Piper is not configured; install Piper 1.5+ and set voice piper_command to enable it.")


def install(we, root):
    packages = extensions(we, root / "extensions")
    with tempfile.TemporaryDirectory(prefix="we-lua-install-") as directory:
        stage = Path(directory)
        reviews = []
        for number, (name, path) in enumerate(packages.items()):
            source = stage / f"source-{number}"
            for item in path.rglob("*"):
                if item.is_symlink() or not (item.is_file() or item.is_dir()):
                    raise ValueError(f"unsupported file in Lua package {name}: {item}")
            shutil.copytree(path, source, symlinks=True, ignore=shutil.ignore_patterns("__pycache__"))
            if name == "voice":
                helper_source = source / "voice_helper.py"
            pack = str(stage / f"{number}.we-pack")
            report = we("ext", "pack", str(source), pack)
            token = next(line.removeprefix("review-hash: ") for line in report.splitlines()
                         if line.startswith("review-hash: sha256:"))
            reviews.append((pack, token))

        voices = Path.home() / ".local/share/we-voice/voices"
        voices.mkdir(mode=0o700, parents=True, exist_ok=True)
        for _, remote_path, digest, config_digest in VOICES:
            name = Path(remote_path).name
            fetch(voices / f"{name}.json", f"{remote_path}.json", config_digest)
            fetch(voices / name, remote_path, digest)

        for pack, token in reviews:
            print(we("ext", "install", pack, "--yes", "--overwrite", "--review-token", token).strip())
        helper = Path.home() / ".local/bin/we-voice-helper"
        helper.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.NamedTemporaryFile(dir=helper.parent, delete=False) as stream:
            temporary = Path(stream.name)
            try:
                stream.write(helper_source.read_bytes())
                stream.close()
                temporary.chmod(0o755)
                temporary.replace(helper)
            finally:
                temporary.unlink(missing_ok=True)
        configure_voices(we, voices)
    print(f"Installed or updated {len(packages)} Lua extensions and two Piper voices.")
    if not shutil.which("we-voice-helper"):
        print("Add ~/.local/bin to PATH to use we-voice-helper.")


def main():
    if os.geteuid() == 0:
        raise ValueError("run as the target user, without sudo")
    executable = Path(sys.argv[1]).resolve()

    def we(*args):
        return subprocess.check_output([str(executable), *args], text=True)

    install(we, Path(__file__).resolve().parents[1])


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, StopIteration, subprocess.CalledProcessError) as error:
        sys.exit(f"install-lua-extensions: {error}")

# EOF: "install-lua-extensions.py"
