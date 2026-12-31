"""Track published TailRemote releases. Never check out upstream code in a writer job."""
import argparse
from hashlib import sha256
import json
import os
from pathlib import Path
import re
import subprocess as sp
import sys
import time

from windows_release import ARTIFACT, REPOSITORY, ROOT, WEB, api
sys.path.insert(0, str(ROOT / "integrations/tailremote"))
import package_console

UPSTREAM = "LewisOrton/tailremote"
FORK = "weaccess/tailremote"
PINS = ROOT / "integrations/tailremote"
CACHE = ROOT / ".build/tailremote-sync.git"
BUNDLE = ROOT / ".build/tailremote.bundle"
MODULES = ("codec.js", "input-sender.js", "display-switcher.js", "clipboard-data.js")
BOT = dict(GIT_AUTHOR_NAME="WeRemote", GIT_COMMITTER_NAME="WeRemote",
           GIT_AUTHOR_EMAIL="noreply@github.com", GIT_COMMITTER_EMAIL="noreply@github.com")


def git(*args, cwd=None, **kw):
    return sp.check_output(["git", *args], cwd=cwd or CACHE, **kw).decode().strip()


def url(repo):
    return f"https://github.com/{repo}.git"


def version(value):
    if not re.fullmatch(r"(?:0|[1-9][0-9]{0,4})(?:\.(?:0|[1-9][0-9]{0,4})){2}", value):
        raise ValueError("Invalid stable version")
    return tuple(map(int, value.split(".")))


def sha(value):
    if not re.fullmatch("[0-9a-f]{40}", value):
        raise ValueError("Invalid revision")
    return value


def release_tag(release):
    tag = release["tag_name"]
    if release["draft"] or release["prerelease"] or not tag.startswith("v"):
        raise ValueError("Expected a published stable release")
    version(tag[1:])
    return tag


def automatic(current, target, changed, custom):
    # Do not let a clean textual merge silently change the WeRemote interface,
    # credentials, protocol, dependencies or executable build instructions.
    if current[:2] != target[:2] or target <= current or changed & custom:
        return False
    return all(re.fullmatch(
        r"CHANGELOG\.md|README\.md|(?:docs|linux|macos)/.+|"
        r"(?:windows/(?:tests|host/media|panel)|tailrtc/(?:tests|src/bwe))/"
        r"[a-zA-Z0-9_./-]+\.(?:c|cpp|h|hpp)|tailrtc/src/(?:bwe|rtp_rtcp|tailrtc_media)\.c",
        path) for path in changed)


def paths(a, b):
    return set(git("diff", "--no-renames", "--name-only", "-z", a, b).split("\0")) - {""}


def module(revision, name):
    return sp.check_output(["git", "show", revision + ":web/" + name], cwd=CACHE)


def candidate(base, fork, tag, upstream):
    for tip in (fork, upstream):
        git("merge-base", "--is-ancestor", base, tip)
    if git("merge-base", fork, upstream) != base:
        raise ValueError("Unexpected common ancestor, review the fork")
    changelog = git("show", upstream + ":CHANGELOG.md")
    heading = re.search(r"^## (v[0-9.]+)\b", changelog, re.M)
    if not heading or heading[1] != tag:
        raise ValueError("Release tag differs from changelog")
    result = sp.run(["git", "merge-tree", "--write-tree", "--name-only", fork, upstream],
                    cwd=CACHE, stdout=sp.PIPE, text=True)
    if result.returncode:
        # Keep untrusted filenames out of the workflow command stream.
        conflicts = result.stdout.split("\n\n")[0].splitlines()[1:]
        raise ValueError(f"{tag} needs a manual merge: {conflicts!r}")
    tree = sha(result.stdout.strip())
    date = git("show", "-s", "--format=%ct", upstream) + " +0000"
    env = dict(os.environ, **BOT, GIT_AUTHOR_DATE=date, GIT_COMMITTER_DATE=date)
    return git("commit-tree", tree, "-p", fork, "-p", upstream, "-m",
               f"Merge TailRemote {tag} into WeRemote", env=env)


def plan():
    release = json.loads(sp.check_output(["gh", "api", f"repos/{UPSTREAM}/releases/latest"]))
    tag = release_tag(release)
    meta = json.loads((WEB / "windows.json").read_text())
    current, target = version(meta["version"]), version(tag[1:])
    base = sha((PINS / "revision").read_text().strip())
    fork = sha((PINS / "windows-revision").read_text().strip())
    if fork != meta["revision"] or target < current:
        raise ValueError("Inconsistent source pins or older upstream release")
    CACHE.mkdir(parents=True, exist_ok=True)
    git("init", "--bare", "-q")
    git("fetch", "-q", "--no-tags", url(UPSTREAM), "refs/tags/" + tag)
    upstream = sha(git("rev-parse", "FETCH_HEAD^{commit}"))
    target_sha = release["target_commitish"]
    if re.fullmatch("[0-9a-f]{40}", target_sha) and target_sha != upstream:
        raise ValueError("Release target differs from the tag")
    git("fetch", "-q", "--no-tags", url(UPSTREAM), "refs/heads/main")
    git("merge-base", "--is-ancestor", upstream, "FETCH_HEAD")
    git("fetch", "-q", "--no-tags", url(FORK), "refs/heads/weremote")
    head = sha(git("rev-parse", "FETCH_HEAD"))
    print(f"TailRemote {tag} {upstream} · WeRemote {meta['version']} {fork}", flush=True)
    if current == target:
        if upstream != base or head != fork:
            raise ValueError("Published tag or WeRemote fork moved, check both revisions")
        print("Already up to date")
        return
    merged = candidate(base, fork, tag, upstream)
    if head not in (fork, merged):
        raise ValueError("WeRemote branch moved, review before merging")
    # The console also vendors four files. Never silently overwrite a local adaptation.
    for name in MODULES:
        if (WEB / name).read_bytes() != module(base, name):
            raise ValueError(f"Local changes to {name} need manual review")
    changed = paths(base, upstream)
    eligible = (target_sha == upstream and release["author"]["login"] == "github-actions[bot]"
                and automatic(current, target, changed, paths(base, fork)))
    git("update-ref", "refs/heads/candidate", merged)
    git("bundle", "create", str(BUNDLE), "refs/heads/candidate")
    print(f"{len(changed)} files · candidate {merged} · automatic merge {eligible}")
    return dict(tag=tag, upstream=upstream, merged=merged, eligible=str(eligible).lower(),
                bundle=sha256(BUNDLE.read_bytes()).hexdigest())


def stage():
    # Rebuild the proposed merge on a fresh runner. Do not execute code or use
    # a Git directory supplied by a Windows build, even after successful tests.
    info = plan()
    if (not info or info["merged"] != sha(os.environ["EXPECTED_MERGE"]) or
            info["eligible"] != os.environ["EXPECTED_ELIGIBILITY"]):
        raise ValueError("Release or fork changed since the build")
    for name in MODULES:
        (WEB / name).write_bytes(module(info["upstream"], name))
    for pin, key in (("revision", "upstream"), ("windows-revision", "merged")):
        (PINS / pin).write_text(info[key] + "\n")
    run_id = int(os.environ["GITHUB_RUN_ID"])
    artifacts = api(f"actions/runs/{run_id}/artifacts")["artifacts"]
    artifact, = (a for a in artifacts if a["name"] == ARTIFACT and not a["expired"])
    data = sp.check_output(["gh", "api", f"repos/{REPOSITORY}/actions/artifacts/{artifact['id']}/zip"])
    package_console.extract(data, artifact["digest"])
    meta = json.loads((WEB / "windows.json").read_text())
    tag = info["tag"]
    package = tag[1:].rsplit(".", 1)[0] + "." + str(int(os.environ["GITHUB_RUN_NUMBER"]))
    if meta["version"] != tag[1:] or meta["packageVersion"] != package:
        raise ValueError("Unexpected candidate package version")
    changelog = ROOT / "CHANGELOG.md"
    content = changelog.read_text()
    pos = content.index("## windows-v")
    note = (f"## windows-v{package}\n\n"
            f"- Intégration de [TailRemote {tag}](https://github.com/{UPSTREAM}/releases/tag/{tag}) "
            "après les contrôles Windows et de connectivité WeRemote.\n\n")
    changelog.write_text(content[:pos] + note + content[pos:])
    git("add", "--", "integrations/tailremote/revision", "integrations/tailremote/windows-revision",
        "CHANGELOG.md", *["cmd/directory/web/" + name for name in
        (*MODULES, "windows.json", "WeRemote.exe", "WeRemote-x64.msi",
         "THIRD_PARTY_LICENSES.md")], cwd=ROOT)
    return dict(info, tree=git("write-tree", cwd=ROOT))


def pr_runs(commit):
    # The built-in token has actions:read. The cross-repository token needs
    # only contents and pull requests, even if the repository becomes private.
    path = (f"repos/{REPOSITORY}/actions/workflows/tailremote-windows.yml/runs"
            f"?event=pull_request&head_sha={sha(commit)}")
    return json.loads(sp.check_output(["gh", "api", path],
        env=dict(os.environ, GH_TOKEN=os.environ["GITHUB_TOKEN"])))["workflow_runs"]


def ready_to_merge(link, commit, base):
    match = re.fullmatch(rf"https://github.com/{REPOSITORY}/pull/([0-9]+)", link)
    if not match:
        raise ValueError("Unexpected pull request URL")
    number = int(match[1])
    # The PR workflow may not have been created yet. Empty checks are never
    # success. Allow the full validation timeout plus queueing on GitHub.
    for _ in range(100):
        runs = pr_runs(commit)
        run = next((r for r in runs if r["head_sha"] == commit and any(
            pr["number"] == number and pr["base"]["sha"] == base
            for pr in r["pull_requests"])), None)
        if run and run["status"] == "completed":
            if run["conclusion"] != "success":
                raise ValueError("PR checks failed, manual review required")
            state = api(f"pulls/{number}")
            if (state["state"] != "open" or state["head"]["sha"] != commit or
                    state["base"]["sha"] != base):
                raise ValueError("PR changed during validation")
            if state["mergeable_state"] == "clean":
                return True
            if state["mergeable_state"] != "unknown":
                break
        time.sleep(15)
    # A reviewer may have opened a discussion, or GitHub may require another
    # approval. Leave the tested artifact usable after a manual PR merge.
    print(f"::warning::Automatic merge deferred. Check the PR and its protections at {link}")
    return False


def promote():
    if not os.environ.get("GH_TOKEN"):
        raise ValueError("Configure TAILREMOTE_SYNC_TOKEN to write to both repositories")
    if os.environ.get("GITHUB_REF") != "refs/heads/main" or os.environ.get("GITHUB_REPOSITORY") != REPOSITORY:
        raise ValueError("Only the protected main workflow can promote a build")
    if git("write-tree", cwd=ROOT) != sha(os.environ["TESTED_TREE"]):
        raise ValueError("Files differ from the tested integration")
    merged = sha(os.environ["EXPECTED_MERGE"])
    tag = os.environ["TAG"]
    version(tag[1:])
    base = git("rev-parse", "HEAD", cwd=ROOT)
    if (tag[0] != "v" or git("rev-parse", "refs/heads/candidate") != merged or
            (PINS / "windows-revision").read_text().strip() != merged or
            api("commits/main")["sha"] != base):
        raise ValueError("Stale candidate or main has advanced")
    if any(pr["head"]["ref"].startswith("sync/tailremote-") and
           (pr["head"]["repo"] or {}).get("full_name") == REPOSITORY
           for pr in api("pulls?state=open&base=main&per_page=100")):
        raise ValueError("A TailRemote integration PR is already awaiting review")
    branch = f"sync/tailremote-{tag}-{int(os.environ['GITHUB_RUN_ID'])}"
    title = f"Intègre TailRemote {tag} dans WeRemote"
    git("commit", "-m", title, env=dict(os.environ, **BOT), cwd=ROOT)
    commit = git("rev-parse", "HEAD", cwd=ROOT)
    git("push", url(REPOSITORY), "HEAD:refs/heads/" + branch, cwd=ROOT)
    link = sp.check_output(["gh", "pr", "create", "-R", REPOSITORY, "--head", branch,
                           "--base", "main", "--title", title, "--body",
                           f"Tests Windows et TailRTC réussis. Fusion du fork prévue sur {merged}. "
                           f"https://github.com/{REPOSITORY}/actions/runs/{os.environ['GITHUB_RUN_ID']}"],
                           text=True).strip()
    print(link, flush=True)
    # No force push, no admin override. A failed PR can be recovered on the
    # next run because the native merge ID is deterministic.
    git("push", url(FORK), merged + ":refs/heads/weremote")
    if ready_to_merge(link, commit, base):
        sp.run(["gh", "pr", "merge", link, "--squash", "--match-head-commit", commit], check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["plan", "stage", "promote"])
    args = parser.parse_args()
    outputs = {"plan": plan, "stage": stage, "promote": promote}[args.command]()
    if outputs and os.getenv("GITHUB_OUTPUT"):
        with open(os.environ["GITHUB_OUTPUT"], "a") as out:
            for key, value in outputs.items():
                print(f"{key}={value}", file=out)
