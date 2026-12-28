"""Exercise the actual signing and transfer path with throwaway credentials and no VPS."""
import base64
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
import setup_github_signing as github
from release import check_update, dex_hashes, manifest, sha256
from sign_release import signing_fingerprint, unsigned_apk, verify_contents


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
            permissions = aab.read("base/manifest/AndroidManifest.xml")
            self.assertIn(b"android.permission.INTERNET", permissions)
            self.assertNotIn(b"android.permission.REQUEST_IGNORE_BATTERY_OPTIMIZATIONS", permissions)
            if build["versionCode"] >= 17:
                self.assertIn(b"android.permission.RECORD_AUDIO", permissions)
                self.assertNotIn(b"android.permission.BIND_ACCESSIBILITY_SERVICE", permissions)
                self.assertIn("lib/arm64-v8a/libjingle_peerconnection_so.so", build["releaseDex"])
            self.assertEqual(dex_hashes(aab, "base/dex/", code=build["versionCode"]), build["releaseDex"])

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

    def test_environment_scope(self):
        env = github.ENV
        policy = {"deployment_branch_policy": {"protected_branches": False, "custom_branch_policies": True}}
        rule = {"type": "branch", "name": "main"}
        rules = {"total_count": 1, "branch_policies": [rule]}
        with patch.object(github, "api", side_effect=[
                {"total_count": 0, "environments": []}, {}, policy, {"total_count": 0}, {}, rules]) as api:
            github.restrict_environment()
            self.assertEqual(api.call_args_list[4].kwargs, rule)
        existing = {"environments": [{"name": env}], "total_count": 1}
        for result in ({"deployment_branch_policy": None}, policy):
            with patch.object(github, "api", side_effect=[
                    existing, result, {"total_count": 1, "branch_policies": [{"type": "tag", "name": "main"}]}]):
                with self.assertRaises(ValueError):
                    github.restrict_environment()

    def test_setup_secret_scope(self):
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work) / ".weremote-signing"
            folder.mkdir()
            (folder / "android.p12").write_bytes(b"test key")
            pin = sha256(b"test certificate")
            (folder / "weremote-android.json").write_text(json.dumps(
                dict(host="directory.remote.weaccess.pro", certificate=pin)))
            with (patch.dict(os.environ, {"GITHUB_ACTIONS": ""}),
                  patch.object(Path, "home", return_value=Path(work)),
                  patch.object(sys.stdin, "isatty", return_value=True),
                  patch.object(github, "restrict_environment") as restrict,
                  patch.object(github, "api", return_value={"total_count": 0, "variables": []}),
                  patch.object(github.getpass, "getpass", return_value="test password"),
                  patch("builtins.print"),
                  patch.object(subprocess, "check_output", return_value=b"test certificate"),
                  patch.object(github, "gh") as gh):
                github.setup()
                restrict.assert_called_once()
                calls = gh.call_args_list
                self.assertEqual(len(calls), 4)
                self.assertEqual([call.args[2] for call in calls], [
                    "ANDROID_CERT_SHA256", "ANDROID_KEYSTORE_B64", "ANDROID_KEYSTORE_PASSWORD",
                    "ANDROID_SIGNING_ENABLED"])
                for call in calls[:3]:
                    self.assertEqual(call.args[3:], ("--repo", github.REPO, "--env", github.ENV))
                self.assertEqual(calls[1].kwargs["data"], base64.b64encode(b"test key"))
                self.assertEqual(calls[2].kwargs["data"], b"test password")
                self.assertEqual(calls[3].kwargs["data"], b"true")

    def test_ci_and_import(self):
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work)
            secret = secrets.token_urlsafe(27)
            key = folder / "android.p12"
            subprocess.run(["keytool", "-genkeypair", "-keystore", key, "-alias", "weremote",
                            "-dname", "CN=CI test", "-keyalg", "RSA", "-keysize", "2048",
                            "-storetype", "PKCS12", "-storepass:env", "TEST_PWD", "-validity", "2"],
                           env=dict(os.environ, TEST_PWD=secret), check=True)
            cert = sha256(subprocess.check_output(
                ["keytool", "-exportcert", "-keystore", key, "-alias", "weremote"], input=(secret+"\n").encode()))
            build = manifest()
            unsigned = folder / "unsigned/app-release-unsigned.apk"
            unsigned.parent.mkdir()
            unsigned.write_bytes(unsigned_apk(build))
            output = folder / "signed"
            env = dict(os.environ, RUNNER_TEMP=work, ANDROID_CERT_SHA256=cert,
                       ANDROID_KEYSTORE_B64=base64.b64encode(key.read_bytes()).decode(),
                       ANDROID_KEYSTORE_PASSWORD=secret, UNSIGNED_SHA256=sha256(unsigned.read_bytes()))

            def runner(**override):
                result = subprocess.run([sys.executable, "-Es", TOOLS / "ci_sign.py"], capture_output=True,
                                        env={**env, **override}, timeout=30)
                self.assertNotIn(secret.encode(), result.stdout + result.stderr)
                self.assertNotIn(env["ANDROID_KEYSTORE_B64"].encode(), result.stdout + result.stderr)
                self.assertEqual(list(folder.rglob("*.p12")), [key])
                return result

            for override in (dict(UNSIGNED_SHA256="0"*64), dict(ANDROID_KEYSTORE_PASSWORD=""),
                             dict(ANDROID_CERT_SHA256="0"*64)):
                self.assertNotEqual(runner(**override).returncode, 0)
                self.assertFalse(output.exists() and list(output.iterdir()))
                if output.exists():
                    output.rmdir()
            run = runner()
            self.assertEqual(run.returncode, 0, run.stderr)
            apk = output / f"WeRemote-Assistance-{build['version']}.apk"
            self.assertEqual(set(output.iterdir()), {apk, output / "SHA256SUMS"})
            self.assertEqual((output / "SHA256SUMS").read_text(), f"{sha256(apk.read_bytes())}  {apk.name}\n")

            # A public, locally pinned certificate suffices for import. No private key.
            key.unlink()
            local = folder / "local"
            history = folder / "weremote-android.json"
            command = [sys.executable, TOOLS / "sign_release.py", key, "--output", local, "--signed-apk", apk]
            old = dict(certificate="0"*64, versionCode=build["versionCode"]-1, host=build["host"], sha256="1"*64)
            for previous in (None, old):
                if previous:
                    history.write_text(json.dumps(previous))
                self.assertNotEqual(subprocess.run(command, capture_output=True).returncode, 0)
                self.assertFalse((local / apk.name).exists())
            history.write_text(json.dumps(dict(old, certificate=cert)))
            subprocess.run(command, check=True)
            self.assertEqual((local / apk.name).read_bytes(), apk.read_bytes())
            self.assertEqual(json.loads(history.read_bytes())["sha256"], sha256(apk.read_bytes()))
            tampered = folder / "another.apk"
            tampered.write_bytes(apk.read_bytes())
            with zipfile.ZipFile(tampered, "a") as archive:
                archive.writestr("assets/another.txt", "modified")
            with self.assertRaises(ValueError):
                verify_contents(unsigned, tampered)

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
