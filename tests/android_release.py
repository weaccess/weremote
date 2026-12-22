"""Exercise the actual signing and transfer path with throwaway credentials and no VPS."""
import io
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile
import unittest
import zipfile
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
TOOLS = ROOT / "integrations/android"
sys.path.insert(0, str(TOOLS))
import receive_release
from release import check_update, dex_hashes, manifest, sha256
from sign_release import signing_fingerprint


class AndroidRelease(unittest.TestCase):
    def test_play_bundle(self):
        src = ROOT / "android/distribution"
        build = manifest()
        meta = json.loads((src / "unsigned.json").read_text())
        self.assertEqual((meta["run"], meta["revision"]), (build["run"], build["revision"]))
        data = (src / "play.zip").read_bytes()
        self.assertEqual("sha256:" + sha256(data), meta["play"])
        with zipfile.ZipFile(io.BytesIO(data)) as archive:
            bundle = archive.read("app-release.aab")
        self.assertEqual(sha256(bundle), meta["bundleSha256"])
        with zipfile.ZipFile(io.BytesIO(bundle)) as aab:
            self.assertIn("base/manifest/AndroidManifest.xml", aab.namelist())
            self.assertEqual(dex_hashes(aab, "base/dex/"), build["releaseDex"])

    def test_apksigner_formats(self):
        header = "Verified using v2 scheme (APK Signature Scheme v2): true\nNumber of signers: 1\n"
        fingerprint = " certificate SHA-256 digest: " + "a"*64 + "\n"
        self.assertEqual(signing_fingerprint(header + "Signer #1" + fingerprint), "a"*64)
        current = header + "V2 Signer:" + fingerprint + "V3 Signer:" + fingerprint
        self.assertEqual(signing_fingerprint(current), "a"*64)
        with self.assertRaises(ValueError):
            signing_fingerprint(current.replace("a"*64, "b"*64, 1))
        with self.assertRaises(ValueError):
            signing_fingerprint(current.replace("signers: 1", "signers: 2"))
        with self.assertRaises(ValueError):
            signing_fingerprint(current.replace("true", "false"))

    def test_update_policy(self):
        old = dict(certificate="a"*64, host="directory.example.org", versionCode=5, sha256="b"*64)
        check_update(old, old)
        new = dict(old, versionCode=6, sha256="c"*64)
        check_update(old, new)
        for change in (dict(versionCode=5), dict(versionCode=4), dict(host="other.example.org"),
                       dict(certificate="d"*64)):
            with self.subTest(change=change), self.assertRaises(ValueError):
                check_update(old, dict(new, **change))

    def test_offline_signature_and_installation(self):
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work)
            secret = secrets.token_urlsafe(27)
            out = folder / "output"
            key = folder / "test.p12"
            other = folder / "other.p12"
            for path in (key, other):
                subprocess.run(["keytool", "-genkeypair", "-keystore", path, "-alias", "weremote",
                                "-dname", "CN=WeRemote Integration Test", "-keyalg", "RSA", "-keysize", "2048",
                                "-storepass:env", "TEST_PWD", "-validity", "2"],
                               env=dict(os.environ, TEST_PWD=secret), check=True)
            def sign(path, *args):
                return subprocess.run([sys.executable, TOOLS / "sign_release.py", path, "--output", out, *args],
                                      input=(secret+"\n").encode(), capture_output=True, timeout=30)
            self.assertNotEqual(sign(key, "--init").returncode, 0)
            for _ in range(2):
                run = sign(key)
                self.assertEqual(run.returncode, 0, run.stderr)
            history = folder / "weremote-android.json"
            meta = json.loads(history.read_bytes())
            apk = next(out.glob("*.apk")).read_bytes()
            self.assertEqual(meta["sha256"], sha256(apk))
            self.assertIn("certificat différent", sign(other).stderr.decode())
            self.assertEqual(meta, json.loads(history.read_bytes()))
            self.assertEqual(apk, next(out.glob("*.apk")).read_bytes())
            self.assertEqual(meta["versionCode"], manifest()["versionCode"])

            def deliver(data, payload):
                receive_release.receive(io.BytesIO(json.dumps(data).encode()+b"\n"+payload))
            env = folder / ".env.directory"
            env.write_text("OTHER=test\n# DIRECTORY_ANDROID_SHA256=\n")
            with patch.object(receive_release, "ROOT", folder):
                deliver(meta, apk)
                receive_release.check_installed()
                expected = env.read_bytes()
                self.assertIn(b"OTHER=test\n", expected)
                self.assertIn(b"DIRECTORY_ANDROID_SHA256="+meta["sha256"].encode(), expected)
                self.assertIn(meta["certificate"].encode(), expected)
                deliver(meta, apk)
                for data, payload in ((meta, apk[:-1]), (dict(meta, certificate="0"*64), apk),
                                      (dict(meta, versionCode=meta["versionCode"]-1), apk)):
                    with self.assertRaises(ValueError):
                        deliver(data, payload)
                self.assertEqual(env.read_bytes(), expected)
                target = next((folder/".android-release").glob("*.apk"))
                self.assertEqual(target.read_bytes(), apk)
                target.write_bytes(apk[:-1])
                with self.assertRaises(ValueError):
                    receive_release.check_installed()


if __name__ == "__main__":
    unittest.main()
