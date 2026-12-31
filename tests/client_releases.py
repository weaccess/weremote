"""Release notes and packaged client validation, without GitHub or signing credentials."""
from hashlib import sha256
from io import BytesIO
from pathlib import Path
from unittest.mock import patch
from zipfile import ZipFile
import json
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "infrastructure"))
import release_notes as notes
import windows_release as windows
sys.path.insert(0, str(notes.ROOT / "integrations" / "tailremote"))
import windows as native


class Releases(unittest.TestCase):
    def test_windows_version(self):
        self.assertEqual(native.client_version("2.6.1", 62), "2.6.62")
        self.assertEqual(native.client_version("2.6.1", 63), "2.6.63")
        self.assertEqual(native.client_version("3.10.5", 65535), "3.10.65535")
        for invalid in (-1, 0, 65536):
            with self.assertRaises(ValueError):
                native.client_version("2.6.1", invalid)

    def test_curated(self):
        android = notes.notes("android-v0.9.0", "100")
        self.assertIn("Firebase", android)
        self.assertNotIn("EXE", android)
        pilot = notes.notes("windows-v2.4.45", "101", "b"*40)
        for word in ("non signée", "WeRemote.exe", "WeRemote-x64.msi", "WeRemote-SHA256SUMS", "interrupteur"):
            self.assertIn(word, pilot)
        self.assertNotIn("Firebase", pilot)
        with self.assertRaises(ValueError):
            notes.changes("android-v0.9.0\n## windows-v2.4.37")
        with self.assertRaises(ValueError):
            notes.changes("android-v0.9.0", "## android-v0.9.0\nA\n## android-v0.9.0\nB")

    def test_fallback(self):
        with patch.object(notes, "git", side_effect=["android-v1.0.0\nandroid-v0.9.0", "A\nB"]) as git:
            self.assertEqual(notes.changes("android-v0.9.1", ""), "- A\n- B")
            self.assertIn("android-v0.9.0..HEAD", git.call_args.args)
            self.assertNotIn("integrations/tailremote", git.call_args.args)

    def test_unsigned_pair(self):
        def archive(entries):
            result = BytesIO()
            with ZipFile(result, "w") as z:
                for name, blob in entries.items():
                    z.writestr(name, blob)
            return result.getvalue()

        web = windows.WEB
        meta = json.loads((web / "windows.json").read_text())
        exe = (web / "WeRemote.exe").read_bytes()
        msi = (web / "WeRemote-x64.msi").read_bytes()
        package = archive({"TailRemote/TailRemote.exe": exe})
        info = dict(repository="https://github.com/weaccess/tailremote.git", revision=meta["revision"],
                    package="client.zip", version=meta["version"], sha256=sha256(package).hexdigest())
        data = archive({"ci/build.json":json.dumps(info), "ci/client.zip":package,"ci/WeRemote-x64.msi":msi})
        meta["artifact"] = "sha256:" + sha256(data).hexdigest()
        version = meta["packageVersion"].rsplit(".", 1)[1]
        run = dict(run_number=int(version), conclusion="success", head_branch="main",
                   head_repository=dict(full_name=windows.REPOSITORY), path=".github/workflows/tailremote-windows.yml")
        version, files = windows.verify(data, meta, run)
        self.assertEqual(set(files), {"TailRemote.exe", "WeRemote.exe", "WeRemote-x64.msi", "SHA256SUMS", "WeRemote-SHA256SUMS"})
        self.assertIn(version.encode(), msi)
        self.assertEqual(files["TailRemote.exe"], files["WeRemote.exe"])
        for name, sums in (("TailRemote.exe", "SHA256SUMS"), ("WeRemote.exe", "WeRemote-SHA256SUMS")):
            expected = f"{meta['sha256']}  {name}\n{meta['installerSha256']}  WeRemote-x64.msi\n"
            self.assertEqual(expected, files[sums].decode())
        for bad in (dict(conclusion="failure"),dict(head_branch="dev"),dict(run_number=9876543)):
            with self.assertRaises(ValueError):
                windows.verify(data, meta, dict(run, **bad))
        with self.assertRaises(ValueError):
            windows.verify(data, dict(meta, installerSha256="a"*64), run)
        with self.assertRaises(ValueError):
            windows.verify(data, dict(meta, packageVersion="2.4.0"), run)
        with self.assertRaises(ValueError):
            windows.verify(data + b"x", meta, run)


if __name__ == "__main__":
    unittest.main()
