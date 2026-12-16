import os
import unittest
import io
import tempfile
from pathlib import Path
from unittest.mock import patch
from zipfile import ZipFile
from subprocess import check_output
import install

DIST = Path(__file__).resolve().parent / "dist"
ZIP = f"knowledge-base-{install.VERSION}.zip"


class InstallTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(dir=".")
        self.addCleanup(tmp.cleanup)
        home = self.home = Path(tmp.name).absolute()
        self.cli = home / ".local/bin" / ("kb.exe" if os.name == "nt" else "kb")
        self.target = home / ".agents/skills/knowledge-base"
        self.manifest = home / ".local/share/kb/install.json"
        assets = self.assets = {name: (DIST / name).read_bytes() for name in (ZIP, install.asset())}
        self.sums()
        mock = patch.object(install, "fetch", side_effect=assets.__getitem__)
        mock.start()
        self.addCleanup(mock.stop)

    def sums(self):
        self.assets["SHA256SUMS"] = "".join(
            f"{install.digest(self.assets[name])}  {name}\n" for name in (ZIP, install.asset())
        ).encode()

    def test_platforms(self):
        for system in ("Windows", "Darwin", "Linux"):
            for machine in ("AMD64", "x86_64", "aarch64", "arm64"):
                with patch("platform.system", return_value=system), patch("platform.machine", return_value=machine):
                    self.assertTrue((DIST / install.asset()).is_file())
        with patch("platform.machine", return_value="i386"), self.assertRaises(ValueError):
            install.asset()

    def test_repeat_and_update(self):
        install.install(self.home)
        install.install(self.home)
        self.assertTrue(self.manifest.is_file())
        self.assertEqual(check_output([str(self.cli), "version"]).strip(), f"kb {install.VERSION}".encode())
        for name in install.SKILL_FILES:
            with ZipFile(DIST / ZIP) as z:
                self.assertEqual((self.target / name).read_bytes(), z.read(f"knowledge-base/{name}"))
        with patch.object(install, "release_files", return_value=(self.cli.read_bytes(), {"SKILL.md": b"new"})):
            install.install(self.home)
            self.assertEqual((self.target / "SKILL.md").read_bytes(), b"new")

    def test_unmanaged(self):
        self.target.mkdir(parents=True)
        existing = self.target / "SKILL.md"
        existing.write_bytes(b"my copy")
        with self.assertRaisesRegex(ValueError, "Unmanaged skill"):
            install.install(self.home)
        self.assertEqual(existing.read_bytes(), b"my copy")
        self.assertFalse(self.cli.exists())
        self.assertFalse(self.manifest.exists())

    def test_conflict(self):
        install.install(self.home)
        md = self.target / "SKILL.md"
        md.write_bytes(b"edited")
        with self.assertRaisesRegex(ValueError, "Local changes"):
            install.install(self.home)
        self.assertEqual(md.read_bytes(), b"edited")

    def test_checksum(self):
        for name in (ZIP, install.asset()):
            with patch.dict(self.assets, {name: b"bad"}), self.assertRaisesRegex(ValueError, "SHA256"):
                install.install(self.home)
            self.assertFalse(self.cli.exists())
            self.assertFalse(self.target.exists())

    def test_wrong_version(self):
        with patch("subprocess.check_output", return_value=b"other version"), self.assertRaisesRegex(ValueError, "version"):
            install.install(self.home)
        self.assertFalse(self.cli.exists())
        self.assertFalse(self.target.exists())

    def test_no_traversal(self):
        buf = io.BytesIO(self.assets[ZIP])
        with ZipFile(buf, "a") as z:
            z.writestr("knowledge-base/../rogue", b"no")
        self.assets[ZIP] = buf.getvalue()
        self.sums()
        install.install(self.home)
        self.assertFalse((self.target.parent / "rogue").exists())

    def test_link(self):
        self.target.parent.mkdir(parents=True)
        self.target.symlink_to(self.home, target_is_directory=True)
        with self.assertRaisesRegex(ValueError, "linked skill"):
            install.install(self.home)
        self.assertFalse(self.cli.exists())


if __name__ == "__main__":
    unittest.main()
