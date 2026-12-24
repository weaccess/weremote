"""Public Android feed, rollback protection and last-known-good state."""
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "integrations/android"))
import sync_release as sync
from release import sha256


class AndroidSync(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.pin = "1" * 64
        self.baseline = dict(version="0.7.0", versionCode=8, releaseDex={"classes.dex": "hash"})
        self.entries, self.files = [], {}

        def fetch(url, limit):
            if url == sync.API:
                return json.dumps(self.entries).encode()
            return self.files[url]

        def inspect(path, pin, version):
            return dict(versionCode=int(path.read_text().split("-")[0]), version=version,
                        certificate=pin, sha256=sha256(path.read_bytes()), releaseDex=self.baseline["releaseDex"])

        for function, effect in (("fetch", fetch), ("inspect", inspect)):
            mock = patch.object(sync, function, side_effect=effect)
            mock.start()
            self.addCleanup(mock.stop)

    def publish(self, version, code, **flags):
        tag = "android-v" + version
        entry = dict(tag_name=tag, prerelease=False, draft=False, assets=[])
        entry.update(flags)
        name = f"WeRemote-Assistance-{version}.apk"
        content = f"{code}-test APK".encode()
        checksum = f"{sha256(content)}  {name}\n".encode()
        for filename, data in ((name, content), ("SHA256SUMS", checksum)):
            url = f"https://github.com/{sync.REPO}/releases/download/{tag}/{filename}"
            self.files[url] = data
            entry["assets"].append(dict(name=filename, browser_download_url=url,
                                        size=len(data), digest="sha256:" + sha256(data)))
        self.entries.insert(0, entry)
        return entry

    def update(self):
        return sync.sync(self.folder, self.pin, self.baseline)

    def test_rollout(self):
        self.publish("0.7.0", 8)
        self.publish("1.0.0", 40, draft=True)
        self.publish("2.0.0", 41, prerelease=True)
        self.entries.append({"tag_name": "windows-v9.0.0"})
        first = self.update()
        self.assertEqual(first["versionCode"], 8)
        self.assertEqual(self.update(), first)
        self.publish("0.10.0", 11)
        self.publish("0.9.0", 10)
        self.assertEqual(self.update()["versionCode"], 11)
        self.publish("0.11.0", 12)
        self.assertEqual(self.update()["versionCode"], 12)
        self.assertEqual(len(list(self.folder.glob("*.apk"))), 2)

    def test_keep_previous(self):
        self.publish("0.7.0", 8)
        expected = self.update()
        for version, code in (("0.7.0", 9), ("0.8.0", 8), ("0.9.0", 7)):
            self.publish(version, code)
            with self.assertRaises(ValueError):
                self.update()
        asset = self.publish("1.0.0", 12)["assets"][0]
        with patch.object(sync, "inspect", side_effect=ValueError("wrong certificate")):
            with self.assertRaises(ValueError):
                self.update()
        self.files[asset["browser_download_url"]] = b"corrupt"
        with self.assertRaises(ValueError):
            self.update()
        asset["browser_download_url"] = "https://example.org/other.apk"
        with self.assertRaises(ValueError):
            self.update()
        with patch.object(sync, "fetch", side_effect=TimeoutError):
            with self.assertRaises(TimeoutError):
                self.update()
        self.assertEqual(sync.cached(self.folder, self.pin), expected)
        with self.assertRaises(ValueError):
            sync.cached(self.folder, "2"*64)

    def test_migration(self):
        self.publish("0.7.0", 8)
        with patch.dict(sync.os.environ, ANDROID_MIN_CODE="8", ANDROID_MIN_SHA256="0"*64):
            with self.assertRaises(ValueError):
                self.update()
        self.assertFalse((self.folder/"current.json").exists())

    def test_shared_service_rechecks_cache_before_ready(self):
        self.publish("0.8.0", 9)
        self.update()
        marker = self.folder/"verified.json"
        (self.folder/"android.json").write_text(json.dumps(self.baseline))
        with patch.object(sync, "FEED", self.folder), patch.object(sync, "VERIFIED", marker), \
                patch.object(sync, "__file__", str(self.folder/"sync_release.py")), \
                patch.dict(sync.os.environ, ANDROID_CERT_SHA256=self.pin):
            with patch.object(sys, "argv", ["sync", "--health"]), self.assertRaises(SystemExit):
                sync.main()
            with patch.object(sync, "inspect", side_effect=ValueError("untrusted")), self.assertRaises(ValueError):
                sync.main()
            self.assertFalse(marker.exists())
            with patch.object(sync, "fetch", side_effect=TimeoutError), self.assertRaises(TimeoutError):
                sync.main()
            with patch.object(sys, "argv", ["sync", "--health"]):
                sync.main()  # A verified cached APK survives a GitHub outage.
                self.publish("0.9.0", 10)
                self.update()
                with self.assertRaises(SystemExit):
                    sync.main()

    def test_custom_directory_rejects_old_cache(self):
        self.publish("0.7.0", 8)
        cached = self.update()
        for config in ({"ANDROID_DIRECTORY_HOST": "directory.client.test"},
                       {"ANDROID_WEB_ORIGIN": "https://console.client.test:8443"}):
            with patch.dict(sync.os.environ, config):
                with self.assertRaises(ValueError):
                    sync.check_manual_floor(cached)
                with self.assertRaises(ValueError):
                    self.update()
        self.publish("0.8.0", 9)
        with patch.dict(sync.os.environ, ANDROID_DIRECTORY_HOST="directory.client.test"):
            self.assertEqual(self.update()["versionCode"], 9)

    def test_return_from_manual_publication(self):
        self.publish("0.7.0", 8)
        self.update()
        with patch.dict(sync.os.environ, ANDROID_MIN_CODE="10"):
            with self.assertRaises(ValueError):
                self.update()
            self.publish("0.8.0", 9)
            with self.assertRaises(ValueError):
                self.update()
            self.publish("0.10.0", 11)
            self.assertEqual(self.update()["versionCode"], 11)


if __name__ == "__main__":
    unittest.main()
