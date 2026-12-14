import os
import subprocess
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("vox-env.sh")


def load(content: str, mode: int = 0o600, env: dict | None = None) -> tuple[dict, str]:
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "env"
        path.write_text(content)
        path.chmod(mode)
        result = subprocess.run(
            ["bash", "-c", f'source "{SCRIPT}"; load_vox_env "$1"; env', "bash", str(path)],
            capture_output=True, text=True, check=True,
            env={"PATH": os.environ["PATH"], "HOME": tmp, **(env or {})},
        )
    values = dict(line.split("=", 1) for line in result.stdout.splitlines() if line.startswith("VOX_"))
    return values, result.stderr


class LoadVoxEnvTest(unittest.TestCase):
    def test_applies_vox_lines_only(self):
        values, stderr = load(
            "# comment\n\nVOX_LANGUAGE=auto\nexport VOX_PROMPT_LANGUAGE=pt\n"
            "PATH=/evil\nVOX_X=$(touch /tmp/vox-env-pwned)\n"
        )
        self.assertEqual(values["VOX_LANGUAGE"], "auto")
        self.assertEqual(values["VOX_PROMPT_LANGUAGE"], "pt")
        self.assertEqual(values["VOX_X"], "$(touch /tmp/vox-env-pwned)")  # stored, never run
        self.assertFalse(Path("/tmp/vox-env-pwned").exists())
        self.assertIn("ignoring line", stderr)

    def test_existing_environment_wins(self):
        values, _ = load("VOX_LANGUAGE=auto\n", env={"VOX_LANGUAGE": "en"})
        self.assertEqual(values["VOX_LANGUAGE"], "en")

    def test_rejects_file_writable_by_others(self):
        values, stderr = load("VOX_LANGUAGE=auto\n", mode=0o666)
        self.assertNotIn("VOX_LANGUAGE", values)
        self.assertIn("not writable by others", stderr)

    def test_missing_file_is_fine(self):
        result = subprocess.run(["bash", "-c", f'source "{SCRIPT}"; load_vox_env /nonexistent/env; echo ok'],
                                capture_output=True, text=True, check=True)
        self.assertEqual(result.stdout.strip(), "ok")


if __name__ == "__main__":
    unittest.main()
