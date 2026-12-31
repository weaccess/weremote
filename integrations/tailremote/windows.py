"""Build either the pinned upstream host or the versioned WeRemote client."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent
REPO = "https://github.com/LewisOrton/tailremote.git"


def run(*args, cwd):
    subprocess.run(args, cwd=cwd, check=True)


def checkout(src, repo, pin, bundle=None):
    sha = (HERE / pin).read_text().strip()
    if not re.fullmatch("[0-9a-f]{40}", sha):
        raise ValueError("Invalid TailRemote revision")
    run("git", "init", "-q", cwd=src)
    if bundle:
        run("git", "fetch", "--no-tags", bundle.resolve(), "refs/heads/candidate", cwd=src)
        if subprocess.check_output(["git", "rev-parse", "FETCH_HEAD"], cwd=src).decode().strip() != sha:
            raise ValueError("Unexpected merge candidate")
    else:
        run("git", "fetch", "--depth=1", "--no-tags", repo, sha, cwd=src)
    run("git", "checkout", "--detach", sha, cwd=src)
    if subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=src).decode().strip() != sha:
        raise ValueError("Unexpected TailRemote checkout")
    changelog = (src / "CHANGELOG.md").read_text(encoding="utf-8")
    release = re.search(r"^## v(\d+\.\d+\.\d+)\b", changelog, re.M)
    if release is None:
        raise ValueError("Missing TailRemote version in CHANGELOG.md")
    version = release[1]
    print(f"TailRemote {version} ({sha})", flush=True)
    return sha, version


def client_version(upstream, number):
    # Match the MSI build field. The upstream tag remains in build.json for
    # release tracking, even when several WeRemote builds use the same tag.
    if not 1 <= number <= 65535:
        raise ValueError("Invalid Windows build number")
    return upstream.rsplit(".", 1)[0] + "." + str(number)


def build(root, src, version):
    cache = root / "cache"
    build_dir = cache / "build-x64"
    binaries = build_dir / "Release"
    args = ["-Architecture", "x64", "-Version", version, "-Cache", cache]
    shell = ["pwsh", "-NoProfile", "-NonInteractive", "-File"]
    run(*shell, "windows/build.ps1", *args, "-UnitTests", "-HttpTests", cwd=src)
    # Exercise both native entry points without starting a desktop session.
    for name in ("TailRemote.exe", "tailremote.com"):
        subprocess.run([binaries / name, "--help"], cwd=binaries, check=True, timeout=15)
    run("ctest", "--test-dir", build_dir, "-C", "Release", "--no-tests=error",
        "--output-on-failure", "--output-junit", root / "ctest.xml", cwd=src)
    run(sys.executable, "tests/windows/test_http_contract.py", "--host",
        binaries / "tailremote-http-test.exe", cwd=src)
    run(*shell, "windows/release.ps1", *args, "-SkipBuild", "-SignThumbprint", "",
        "-OutputDir", root, cwd=src)
    run("git", "diff", "--exit-code", "HEAD", cwd=src)
    return root / f"TailRemote-{version}-windows-x64.zip"


def verify(package, sha, version, repo):
    with zipfile.ZipFile(package) as archive:
        required = {"TailRemote/" + name for name in (
            "TailRemote.exe", "tailremote.com", "Web/index.html",
            "LICENSE", "THIRD_PARTY_LICENSES.md")}
        missing = required.difference(archive.namelist())
        if missing or archive.testzip():
            raise ValueError(f"Incomplete or corrupt Windows package: {missing}")
    report = dict(repository=repo, revision=sha, version=version, package=package.name,
                  sha256=hashlib.sha256(package.read_bytes()).hexdigest())
    data = json.dumps(report, indent=2)
    print(data)
    (package.parent / "build.json").write_text(data + "\n", encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source-only", action="store_true", help="check the pin on any OS")
    parser.add_argument("--weremote", action="store_true", help="build the WeAccess branch at its separate pin")
    parser.add_argument("--build-number", type=int, help="WeRemote MSI build number (defaults to GITHUB_RUN_NUMBER)")
    parser.add_argument("--bundle", type=Path, help="local WeRemote trial merge from release tracking")
    args = parser.parse_args()
    if args.bundle and not args.weremote:
        parser.error("--bundle requires --weremote")
    if args.build_number is not None and not args.weremote:
        parser.error("--build-number requires --weremote")
    if sys.platform != "win32" and not args.source_only:
        parser.error("Windows x64 with Visual Studio Build Tools required")
    base = HERE.parents[1] / ".build"
    base.mkdir(exist_ok=True)
    root = Path(tempfile.mkdtemp(prefix="win-", dir=base))
    print(f"Work directory: {root}", flush=True)
    src = root / "src"
    src.mkdir()
    repo = "https://github.com/weaccess/tailremote.git" if args.weremote else REPO
    sha, version = checkout(src, repo, "windows-revision" if args.weremote else "revision", args.bundle)
    if not args.source_only:
        file_version = version
        if args.weremote:
            number = args.build_number
            if number is None and "GITHUB_RUN_NUMBER" in os.environ:
                number = int(os.environ["GITHUB_RUN_NUMBER"])
            if number is not None:
                file_version = client_version(version, number)
        verify(build(root, src, file_version), sha, version, repo)


if __name__ == "__main__":
    main()
