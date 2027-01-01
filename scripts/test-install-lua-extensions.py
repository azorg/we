# File: "test-install-lua-extensions.py"

import hashlib
import json
import os
from pathlib import Path
import runpy
import subprocess
import tempfile
import unittest
from unittest.mock import Mock, patch


INSTALLER = runpy.run_path(str(Path(__file__).with_name("install-lua-extensions.py")))


class InstallerTest(unittest.TestCase):
    def test_checked_download_is_reused_and_bad_data_is_not_published(self):
        fetch = INSTALLER["fetch"]
        payload = b"test voice"
        digest = hashlib.sha256(payload).hexdigest()
        with tempfile.TemporaryDirectory() as directory:
            target = Path(directory) / "voice.onnx"

            def curl(*args, **_):
                Path(args[0][-2]).write_bytes(payload)

            with patch.object(subprocess, "run", side_effect=curl) as download:
                with self.assertRaises(ValueError):
                    fetch(target, "fixture", "0" * 64)
                self.assertEqual(list(target.parent.iterdir()), [])
                fetch(target, "fixture", digest)
                fetch(target, "fixture", digest)
                self.assertEqual(download.call_count, 2)
                self.assertEqual(target.read_bytes(), payload)
                with self.assertRaises(ValueError):
                    fetch(target, "fixture", "0" * 64)
                self.assertEqual(target.read_bytes(), payload)

    def test_extension_selection_stays_inside_source_and_keeps_other_runtimes(self):
        extensions = INSTALLER["extensions"]
        with tempfile.TemporaryDirectory() as directory:
            source = Path(directory)
            rows = [
                dict(path=str(source / "voice"), name="voice", runtime="lua", valid=True),
                dict(path=str(source / "mcp"), name="mcp", runtime="mcp", valid=True),
                dict(path=str(source.parent / "other"), name="other", runtime="lua", valid=True),
            ]
            we = Mock(return_value=json.dumps(rows))
            self.assertEqual(extensions(we, source), {"voice": source / "voice"})
            rows[0]["valid"] = False
            we.return_value = json.dumps(rows)
            with self.assertRaises(ValueError):
                extensions(we, source)

    def test_voice_configuration_preserves_user_choices(self):
        configure = INSTALLER["configure_voices"]
        with tempfile.TemporaryDirectory() as directory, patch.dict(os.environ, {"PATH": directory}):
            piper = Path(directory) / "piper"
            piper.touch(mode=0o700)
            existing = {
                "piper_model": "my voice.onnx", "piper_sha256": "my digest",
                "piper_model_en": "", "piper_sha256_en": "", "piper_command": "",
            }
            we = Mock(side_effect=lambda *args: json.dumps(existing[args[-1]]) if len(args) == 4
                      else 'tts_engine = "espeak" (user)' if len(args) == 3 else "")
            configure(we, Path(directory))
            writes = [call.args[3:] for call in we.call_args_list if len(call.args) == 5]
            self.assertEqual([key for key, _ in writes], ["piper_model_en", "piper_sha256_en", "piper_command"])
            self.assertEqual(writes[-1][1], str(piper))


if __name__ == "__main__":
    unittest.main()

# EOF: "test-install-lua-extensions.py"
