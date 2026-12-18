import fcntl
import json
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

SCRIPTS = Path(__file__).parent


@unittest.skipUnless(shutil.which("jq") and shutil.which("flock"), "needs jq and flock")
class FlowBarHandoverTest(unittest.TestCase):
    """Which overlay the controller starts. Without ./vox it publishes an error
    and launches the overlay, which needs no X11, recorder or model."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        scripts = self.root / "checkout" / "scripts"
        scripts.mkdir(parents=True)
        for name in ("vox-desktop-toggle.sh", "vox-env.sh"):
            shutil.copy2(SCRIPTS / name, scripts / name)
        # The fake Flow Bar only records that it was started.
        (scripts / "vox-overlay.py").write_text(
            "import pathlib, sys\n"
            "pathlib.Path(sys.argv[2], 'flow-bar-started').touch()\n"
        )
        # Run the detached launch in the foreground so the test need not wait.
        bin_dir = self.root / "bin"
        bin_dir.mkdir()
        (bin_dir / "setsid").write_text('#!/bin/sh\nshift\nexec "$@"\n')
        (bin_dir / "setsid").chmod(0o700)
        self.controller = scripts / "vox-desktop-toggle.sh"
        self.runtime = self.root / "vox"
        self.env = {
            "PATH": f"{bin_dir}:{os.environ['PATH']}",
            "HOME": str(self.root),
            "XDG_RUNTIME_DIR": str(self.root),
        }

    def press(self, **env: str) -> bool:
        result = subprocess.run(
            [str(self.controller)], env={**self.env, **env}, capture_output=True, text=True
        )
        self.assertEqual(result.returncode, 1, result.stderr)
        status = json.loads((self.runtime / "desktop-status.json").read_text())
        self.assertEqual(status["state"], "error")
        marker = self.runtime / "flow-bar-started"
        started = marker.exists()
        marker.unlink(missing_ok=True)
        return started

    def hold_app_lock(self):
        self.runtime.mkdir(mode=0o700, exist_ok=True)
        lock = open(self.runtime / "desktop-app.lock", "w")
        self.addCleanup(lock.close)
        fcntl.flock(lock, fcntl.LOCK_EX)
        return lock

    def test_flow_bar_is_the_default(self) -> None:
        self.hold_app_lock()
        self.assertTrue(self.press())

    def test_app_overlay_replaces_flow_bar_while_app_runs(self) -> None:
        lock = self.hold_app_lock()
        self.assertFalse(self.press(VOX_UI="app"))
        lock.close()  # the app quit or crashed
        self.assertTrue(self.press(VOX_UI="app"))

    def test_falls_back_without_app(self) -> None:
        self.assertTrue(self.press(VOX_UI="app"))
        (self.runtime / "desktop-app.lock").touch()  # left by an app that exited
        self.assertTrue(self.press(VOX_UI="app"))

    def test_reads_vox_ui_from_env_file(self) -> None:
        self.hold_app_lock()
        config = self.root / ".config" / "vox"
        config.mkdir(parents=True)
        (config / "env").write_text("VOX_UI=app\n")
        (config / "env").chmod(0o600)
        self.assertFalse(self.press())


if __name__ == "__main__":
    unittest.main()
