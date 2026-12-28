"""Publish only the Windows x64 pair already selected for the console."""
from pathlib import Path
from hashlib import sha256
from io import BytesIO
from zipfile import ZipFile
import json
import re
import subprocess
import tempfile
import time

from release_notes import ROOT, git, notes

REPOSITORY = "weaccess/weremote"
ARTIFACT = "tailremote-weremote-windows-x64-unsigned"
WEB = ROOT / "cmd/directory/web"


def api(path):
    return json.loads(subprocess.check_output(["gh", "api", f"repos/{REPOSITORY}/{path}"]))


def verify(data, manifest, run):
    if (run["conclusion"] != "success" or run["path"] != ".github/workflows/tailremote-windows.yml"
            or run["head_repository"]["full_name"] != REPOSITORY
            or run["head_branch"] not in ("main", "ci/tailremote-windows")
            or "sha256:" + sha256(data).hexdigest() != manifest["artifact"]):
        raise ValueError("Unexpected Windows CI artifact")
    with ZipFile(BytesIO(data)) as archive:
        build, = (n for n in archive.namelist() if Path(n).name == "build.json")
        info = json.loads(archive.read(build))
        pin = (ROOT / "integrations/tailremote/windows-revision").read_text().strip()
        if (info["repository"] != "https://github.com/weaccess/tailremote.git" or
                pin != manifest["revision"] or pin != info["revision"] or
                info["version"] != manifest["version"]):
            raise ValueError("Client source differs from the console manifest")
        folder = Path(build).parent
        msi = archive.read((folder / "WeRemote-x64.msi").as_posix())
        package = archive.read((folder / info["package"]).as_posix())
    if sha256(package).hexdigest() != info["sha256"]:
        raise ValueError("Unexpected ZIP")
    with ZipFile(BytesIO(package)) as portable:
        exe = portable.read("TailRemote/TailRemote.exe")
    # installer.ps1 uses the workflow run number for the third MSI component.
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", info["version"]):
        raise ValueError("Invalid upstream version")
    version = info["version"].rsplit(".", 1)[0] + "." + str(run["run_number"])
    if manifest["packageVersion"] != version or b"ProductVersion" + version.encode() + b"UpgradeCode" not in msi:
        raise ValueError("Unexpected MSI version")
    files = {"WeRemote.exe": exe, "WeRemote-x64.msi": msi}
    sums = ""
    for name, key in [("WeRemote.exe", "sha256"), ("WeRemote-x64.msi", "installerSha256")]:
        digest = sha256(files[name]).hexdigest()
        if digest != manifest[key] or files[name] != (WEB / name).read_bytes():
            raise ValueError("Refusing to publish files different from the console")
        sums += f"{digest}  {name}\n"
    files["WeRemote-SHA256SUMS"] = sums.encode()
    # Pre-rename synchronizers require these exact names and a two-line
    # manifest. The compatibility download must be the same verified bytes.
    files["TailRemote.exe"] = files["WeRemote.exe"]
    files["SHA256SUMS"] = sums.replace("WeRemote.exe", "TailRemote.exe").encode()
    return version, files


def publish():
    meta = json.loads((WEB / "windows.json").read_text())
    artifacts = api(f"actions/artifacts?name={ARTIFACT}&per_page=100")["artifacts"]
    artifact = next((a for a in artifacts if a["name"] == ARTIFACT and
                     not a["expired"] and a["digest"] == meta["artifact"]), None)
    if not artifact:
        raise ValueError("Verified Windows build missing or expired")
    run = api("actions/runs/" + str(artifact["workflow_run"]["id"]))
    # An automated PR can land just before its originating job exits.
    for _ in range(12):
        if run["status"] == "completed":
            break
        time.sleep(5)
        run = api("actions/runs/" + str(run["id"]))
    data = subprocess.check_output(["gh", "api", f"repos/{REPOSITORY}/actions/artifacts/{artifact['id']}/zip"])
    version, files = verify(data, meta, run)
    tag = "windows-v" + version
    with tempfile.TemporaryDirectory() as temp:
        dest = Path(temp)
        for name, blob in files.items():
            (dest / name).write_bytes(blob)
        (dest / "notes.md").write_text(notes(tag, run["id"], meta["revision"]), encoding="utf-8")
        cmd = ["gh", "release"]
        if subprocess.run(cmd + ["view", tag, "-R", REPOSITORY], stdout=subprocess.DEVNULL).returncode == 0:
            release = api("releases/tags/" + tag)
            if not release["prerelease"] or release["draft"]:
                raise ValueError("Unexpected Windows release state")
            subprocess.run(cmd + ["download", tag, "-R", REPOSITORY, "--dir", "existing"],
                           cwd=dest, check=True)
            if any((dest / "existing" / name).read_bytes() != blob for name, blob in files.items()):
                raise ValueError("Existing release differs, never overwrite a release")
            print("Already published", tag)
            return
        subprocess.run(cmd + ["create", tag, "-R", REPOSITORY, "--prerelease", "--latest=false",
                              "--title", f"WeRemote Windows x64 {version} · Préversion non signée",
                              "--target", git("rev-parse", "HEAD"), "--notes-file", "notes.md",
                              *files], cwd=dest, check=True)


if __name__ == "__main__":
    publish()
