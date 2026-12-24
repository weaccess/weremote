"""Check the sync service matrix with Compose, without starting containers."""
from pathlib import Path
import json
import os
import subprocess
import unittest

ROOT = Path(__file__).resolve().parents[1]


def services(*platforms):
    args = ["docker", "compose", "--env-file", os.devnull, "-f", "compose.directory.yaml"]
    if platforms:
        args += ["-f", "compose.directory.sync.yaml"]
        for platform in platforms:
            args += ["-f", f"compose.directory.{platform}-sync.yaml"]
    env = dict(os.environ, DB_ROOT="unused", DB_APP="unused", DIRECTORY_HOST="agent.test",
               DIRECTORY_ORIGIN="https://console.test", DIRECTORY_ANDROID_AUTO_CERT="a"*64)
    config = subprocess.check_output(args + ["config", "--format", "json"], cwd=ROOT, env=env)
    return json.loads(config)["services"]


class ClientSync(unittest.TestCase):
    def test_offline(self):
        self.assertEqual(set(services()), {"db", "weremote"})

    def test_one_publisher(self):
        for platforms in [("android",), ("windows",), ("android", "windows")]:
            with self.subTest(platforms=platforms):
                stack = services(*platforms)
                self.assertEqual(set(stack), {"db", "weremote", "sync"})
                sync = stack["sync"]
                self.assertEqual(sync["command"], ["sync"])
                self.assertTrue(sync["read_only"])
                self.assertFalse(sync.get("ports"))
                self.assertEqual(set(sync["networks"]), {"sync-outbound"})
                self.assertEqual("healthcheck" in sync, "android" in platforms)
                self.assertEqual(sync["build"].get("target") == "sync-android", "android" in platforms)
                env = sync["environment"]
                self.assertEqual("ANDROID_CERT_SHA256" in env, "android" in platforms)
                self.assertEqual("DIRECTORY_WINDOWS_AUTO" in env, "windows" in platforms)
                self.assertFalse({"DIRECTORY_AUTH_KEY", "DIRECTORY_DATABASE", "DIRECTORY_SMTP_PASSWORD"} & env.keys())
                mounts = {v["target"]: v for v in sync["volumes"]}
                reader = {v["target"]: v for v in stack["weremote"]["volumes"]}
                self.assertEqual(len(mounts), len(platforms))
                for platform in platforms:
                    path = "/published" if platform == "android" else "/windows"
                    self.assertEqual(mounts[path]["source"], platform+"-publications")
                    self.assertFalse(mounts[path].get("read_only"))
                    self.assertEqual(reader[path]["source"], mounts[path]["source"])
                    self.assertTrue(reader[path]["read_only"])


if __name__ == "__main__":
    unittest.main()
