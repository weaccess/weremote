"""Rehearse release tracking against local Git repositories, without credentials."""
from hashlib import sha256
from io import BytesIO
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "infrastructure"))
import tailremote_sync as sync
import windows


class Tracking(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.repo = self.root / "source"
        self.repo.mkdir()
        self.web = self.root / "web"
        self.web.mkdir()
        self.cache = self.root / "mirror.git"
        self.bundle = self.root / "merge.bundle"
        self.enterContext(patch.multiple(sync, CACHE=self.cache, BUNDLE=self.bundle,
                                         PINS=self.root, WEB=self.web, url=lambda _: str(self.repo)))
        self.enterContext(patch.dict(os.environ, sync.BOT))
        self.git("init", "-q", "-b", "main")
        (self.repo / "web").mkdir()
        for name in sync.MODULES:
            (self.repo / "web" / name).write_text("// original")
            (self.web / name).write_text("// original")
        self.git("add", "web")
        self.base = self.commit("CHANGELOG.md", "## v2.5.1\n")
        self.git("tag", "v2.5.1")
        self.git("switch", "-q", "-c", "weremote")
        self.fork = self.commit("windows/panel/client.cpp", "private edits")
        self.git("switch", "-q", "main")
        (self.root / "revision").write_text(self.base)
        (self.root / "windows-revision").write_text(self.fork)
        (self.web / "windows.json").write_text(json.dumps(dict(version="2.5.1", revision=self.fork)))

    def git(self, *args):
        return sync.git(*args, cwd=self.repo)

    def commit(self, path, text):
        target = self.repo / path
        target.parent.mkdir(exist_ok=True, parents=True)
        target.write_text(text)
        self.git("add", path)
        self.git("commit", "-qm", "test")
        return self.git("rev-parse", "HEAD")

    def plan(self, tag, author="github-actions[bot]", target=None):
        # Only the release API is stubbed. All Git operations are real.
        check = sp.check_output
        def respond(args, **kw):
            if args[0] == "gh":
                return json.dumps(dict(tag_name=tag, prerelease=False, draft=False,
                                       target_commitish=target or self.git("rev-parse", tag+"^{}"),
                                       author=dict(login=author)))
            return check(args, **kw)
        with patch.object(sp, "check_output", side_effect=respond):
            return sync.plan()

    def test_patch_and_bundle(self):
        self.assertIsNone(self.plan("v2.5.1"))
        self.commit("windows/host/media/stream.cpp", "new media")
        release = self.commit("CHANGELOG.md", "## v2.5.2\n")
        self.git("tag", "-a", "v2.5.2", "-m", "annotated")
        self.commit("untagged", "ignore")
        info = self.plan("v2.5.2")
        self.assertEqual(info["upstream"], release)
        self.assertEqual(info["eligible"], "true")
        self.assertEqual(sync.git("show", "-s", "--format=%P", info["merged"]), self.fork+" "+release)
        self.assertEqual(self.plan("v2.5.2")["merged"], info["merged"])
        self.assertEqual(self.plan("v2.5.2", author="other")["eligible"], "false")
        with self.assertRaisesRegex(ValueError, "target differs"):
            self.plan("v2.5.2", target=self.base)
        self.assertEqual(self.git("rev-parse", "weremote"), self.fork)
        (self.web / "codec.js").write_text("// custom module")
        with self.assertRaisesRegex(ValueError, "Local changes to codec.js"):
            self.plan("v2.5.2")
        src = self.root / "client"
        src.mkdir()
        (self.root / "windows-revision").write_text(info["merged"])
        with patch.object(windows, "HERE", self.root):
            result = windows.checkout(src, "", "windows-revision", self.bundle)
        self.assertEqual(result, (info["merged"], "2.5.2"))
        self.assertFalse((src / "untagged").exists())
        self.assertEqual((src / "windows/panel/client.cpp").read_text(), "private edits")

    def test_reject_retag_or_drift(self):
        self.commit("updates", "moved")
        self.git("tag", "-f", "v2.5.1")
        with self.assertRaisesRegex(ValueError, "moved"):
            self.plan("v2.5.1")
        self.git("tag", "-f", "v2.5.1", self.base)
        self.git("switch", "-q", "weremote")
        self.commit("client", "concurrent work")
        with self.assertRaisesRegex(ValueError, "moved"):
            self.plan("v2.5.1")

    def test_conflicts_stop_before_writing(self):
        self.commit("windows/panel/client.cpp", "incompatible")
        self.commit("CHANGELOG.md", "## v2.5.2\n")
        self.git("tag", "v2.5.2")
        with self.assertRaisesRegex(ValueError, "windows/panel/client.cpp"):
            self.plan("v2.5.2")
        self.assertFalse(self.bundle.exists())

    def test_promotion_uses_exact_tested_tree_and_protected_pr(self):
        # Push only to temporary bare repositories. No network or CI token.
        self.commit("CHANGELOG.md", "## v2.5.2\n")
        self.git("tag", "v2.5.2")
        info = self.plan("v2.5.2")
        work = self.root / "console"
        work.mkdir()
        def local(*args):
            return sync.git(*args, cwd=work)
        local("init", "-q", "-b", "main")
        local("commit", "-q", "--allow-empty", "-m", "base")
        base = local("rev-parse", "HEAD")
        for remote in ("client.git", "controller.git"):
            local("init", "--bare", "-q", str(self.root / remote))
        client = self.root / "client.git"
        controller = self.root / "controller.git"
        self.git("push", "-q", str(client), "weremote")
        local("push", "-q", str(controller), "main")
        (work / "windows-revision").write_text(info["merged"])
        local("add", "windows-revision")
        tree = local("write-tree")
        self.enterContext(patch.multiple(sync, ROOT=work, PINS=work,
            url=lambda repo: str(client if repo == sync.FORK else controller),
            api=lambda path: {"sha": base} if path == "commits/main" else []))
        self.enterContext(patch.dict(os.environ, GH_TOKEN="test", GITHUB_RUN_ID="42",
            GITHUB_REPOSITORY=sync.REPOSITORY, GITHUB_REF="refs/heads/main", TAG="v2.5.2",
            TESTED_TREE="1"*40, EXPECTED_MERGE=info["merged"]))
        with self.assertRaisesRegex(ValueError, "differ"):
            sync.promote()
        os.environ["TESTED_TREE"] = tree
        commands = []
        run = sp.run
        def cli(args, **kw):
            if args[0] != "gh":
                return run(args, **kw)
            commands.append(args)
            return sp.CompletedProcess(args, 0, stdout="https://example.test/pr")
        with patch.object(sp, "run", side_effect=cli), patch.object(sync, "ready_to_merge") as ready:
            sync.promote()
            ready.assert_called_once_with("https://example.test/pr", local("rev-parse", "HEAD"), base)
        self.assertEqual(sync.git("rev-parse", "weremote", cwd=client), info["merged"])
        self.assertEqual(sync.git("rev-parse", "main", cwd=controller), base)
        self.assertEqual(sync.git("rev-parse", "sync/tailremote-v2.5.2-42^{tree}", cwd=controller), tree)
        self.assertEqual([cmd[2] for cmd in commands], ["create", "merge"])
        self.assertEqual(commands[1][-2:], ["--match-head-commit", local("rev-parse", "HEAD")])
        self.assertNotIn("--admin", commands[1])

    def test_wait_for_exact_pr_and_respect_protection(self):
        link = "https://github.com/weaccess/weremote/pull/42"
        def ready():
            return sync.ready_to_merge(link, self.fork, self.base)
        run = dict(head_sha=self.fork, pull_requests=[dict(number=42, base=dict(sha=self.base))],
                   status="completed", conclusion="success")
        state = dict(state="open", head=dict(sha=self.fork), base=dict(sha=self.base),
                     mergeable_state="clean")
        self.enterContext(patch.object(sync, "api", return_value=state))
        pause = self.enterContext(patch.object(sync.time, "sleep"))
        runs = self.enterContext(patch.object(sync, "pr_runs"))
        runs.side_effect = [[], [dict(run, head_sha=self.base)], [dict(run, status="in_progress")], [run]]
        self.assertTrue(ready())
        self.assertEqual(pause.call_count, 3)
        runs.side_effect = None
        runs.return_value = [dict(run, conclusion="failure")]
        with self.assertRaisesRegex(ValueError, "checks failed"):
            ready()
        runs.return_value = [run]
        state["mergeable_state"] = "blocked"
        with patch("builtins.print"):
            self.assertFalse(ready())
        state["base"]["sha"] = self.fork
        with self.assertRaisesRegex(ValueError, "changed"):
            ready()

    def test_trial_console_reproduces_the_same_tree(self):
        for name in sync.MODULES:
            self.commit("web/" + name, f"// original {name}\n")
        self.commit("CHANGELOG.md", "## v2.5.2\n")
        self.git("tag", "v2.5.2")
        info = self.plan("v2.5.2")
        self.assertEqual(info["eligible"], "false")
        merged = info["merged"]

        def archive(entries):
            result = BytesIO()
            with ZipFile(result, "w") as out:
                for key, value in entries.items():
                    out.writestr(key, value)
            return result.getvalue()

        client = b"MZ" + f"X-WeRemote-Revision: {merged}\r\n".encode("utf-16le")
        msi = bytes.fromhex("d0cf11e0a1b11ae1") + b"ProductVersion2.5.62UpgradeCode"
        package = archive({"TailRemote/TailRemote.exe": client,
                           "TailRemote/THIRD_PARTY_LICENSES.md": b"notices",
                           "TailRemote/LICENSE": b"license"})
        build = dict(revision=merged, repository="https://github.com/weaccess/tailremote.git",
                     package="client.zip", version="2.5.2", sha256=sha256(package).hexdigest())
        artifact = archive({"ci/build.json": json.dumps(build), "ci/client.zip": package,
                            "ci/WeRemote-x64.msi": msi})
        digest = "sha256:" + sha256(artifact).hexdigest()
        listing = dict(artifacts=[dict(name=sync.ARTIFACT, expired=False, digest=digest, id=1)])
        check = sp.check_output
        def respond(args, **kw):
            if args[0] == "gh":
                self.assertEqual(args[-1], "repos/weaccess/weremote/actions/artifacts/1/zip")
                return artifact
            return check(args, **kw)

        self.enterContext(patch.multiple(sync, plan=lambda: info, api=lambda _: listing))
        self.enterContext(patch.object(sp, "check_output", side_effect=respond))
        self.enterContext(patch.dict(os.environ, GITHUB_RUN_ID="42", GITHUB_RUN_NUMBER="62",
                                     EXPECTED_MERGE=merged, EXPECTED_ELIGIBILITY="false"))
        trees = []
        for attempt in ("validate", "promote"):
            root = self.root / attempt
            web, pins = root / "cmd/directory/web", root / "integrations/tailremote"
            web.mkdir(parents=True)
            pins.mkdir(parents=True)
            sync.git("init", "-q", cwd=root)
            (root / "CHANGELOG.md").write_text("## windows-v2.5.60\n")
            (web / "LICENSE").write_text("license")
            with patch.multiple(sync, ROOT=root, PINS=pins, WEB=web), \
                 patch.multiple(sync.package_console, HERE=pins, WEB=web):
                trees.append(sync.stage()["tree"])
            self.assertEqual((web / "WeRemote.exe").read_bytes(), client)
            self.assertEqual((pins / "windows-revision").read_text().strip(), merged)
            self.assertIn("windows-v2.5.62", (root / "CHANGELOG.md").read_text())
        self.assertEqual(trees[0], trees[1])

    def test_manual_review(self):
        for path in ("windows/host/rtc/Session.cpp", ".github/workflows/release.yml",
                     "windows/host/weremote/Main.cpp", "windows/CMakeLists.txt",
                     "windows/host/Service.cpp", "web/codec.js", "LICENSE", "tailrtc/src/dtls.c"):
            self.assertFalse(sync.automatic((2,5,1), (2,5,2), {path}, set()))
        changed = {"windows/panel/Panel.cpp"}
        self.assertFalse(sync.automatic((2,5,1), (2,5,2), changed, changed))
        for target in [(2,5,1), (2,5,0), (2,6,0), (3,0,0)]:
            self.assertFalse(sync.automatic((2,5,1), target, changed, set()))

    def test_ignore_unstable_and_malformed_releases(self):
        for tag, draft, prerelease in [("v2.5.2", True, False), ("v2.5.2", False, True),
                                        ("v2.5.2-rc", False, False), ("main", False, False)]:
            with self.assertRaises(ValueError):
                sync.release_tag(dict(tag_name=tag, draft=draft, prerelease=prerelease))


if __name__ == "__main__":
    unittest.main()
