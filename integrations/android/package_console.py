"""Install the verified pilot artifact from the Android assistance workflow."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import re
import zipfile

parser = argparse.ArgumentParser()
parser.add_argument("archive", type=Path)
parser.add_argument("digest", help="sha256:… supplied by the GitHub Actions artifact API")
parser.add_argument("revision", help="commit built by the workflow")
parser.add_argument("run", type=int)
parser.add_argument("--unsigned", type=Path, required=True)
parser.add_argument("--unsigned-digest", required=True)
parser.add_argument("--host", default="directory.remote.weaccess.pro")
args = parser.parse_args()
root = Path(__file__).resolve().parents[2]
gradle = (root / "android/app/build.gradle").read_text()
version = re.search(r"versionName '([0-9.]+)'", gradle).group(1)
version_code = int(re.search(r"versionCode ([0-9]+)", gradle).group(1))
min_sdk = int(re.search(r"minSdk ([0-9]+)", gradle).group(1))
archive = args.archive.read_bytes()
if args.digest != "sha256:" + hashlib.sha256(archive).hexdigest() or not re.fullmatch("[0-9a-f]{40}", args.revision):
    parser.error("unexpected artifact digest or revision")
name = "WeRemote-Assistance.apk"
with zipfile.ZipFile(io.BytesIO(archive)) as package:
    if package.namelist() != [name] or package.getinfo(name).file_size > 16_000_000:
        parser.error("unexpected artifact contents")
    apk = package.read(name)
with zipfile.ZipFile(io.BytesIO(apk)) as app:
    if not {"AndroidManifest.xml", "classes.dex"} <= set(app.namelist()):
        parser.error("unexpected APK contents")
    url = f"wss://{args.host}/v1/android/assist".encode("ascii")
    dex = app.read("classes.dex")
    expected = (version.encode("ascii"), b"pro.weaccess.assist.pilot", b"WeRemote Android v2 ")
    if not all(value + bytes(1) in dex for value in expected):
        parser.error("unexpected pilot version, package or protocol")
    if url not in dex:
        parser.error("unexpected Android directory endpoint")
release = args.unsigned.read_bytes()
if args.unsigned_digest != "sha256:" + hashlib.sha256(release).hexdigest():
    parser.error("unexpected release digest")
with zipfile.ZipFile(io.BytesIO(release)) as package:
    unsigned = package.read("app-release-unsigned.apk")
with zipfile.ZipFile(io.BytesIO(unsigned)) as app:
    dex = app.read("classes.dex")
    expected = (version.encode("ascii"), b"pro.weaccess.assist", url)
    if not all(value + bytes(1) in dex for value in expected):
        parser.error("unexpected release version, package or host")
web = root / "cmd/directory/web"
previous = json.loads((web / "android.json").read_text())
src = root / "android/distribution"
if version_code == previous["versionCode"]:
    with zipfile.ZipFile(src / "release.zip") as old:
        if version != previous["version"] or unsigned != old.read("app-release-unsigned.apk"):
            parser.error("increase versionCode for a new Android release")
elif version_code < previous["versionCode"] or version == previous["version"]:
    parser.error("use a higher versionCode and a new versionName")
src.mkdir(exist_ok=True)
(src / "release.zip").write_bytes(release)
(src / "unsigned.json").write_text(json.dumps(dict(run=args.run, revision=args.revision,
        artifact=args.unsigned_digest), indent=2) + "\n")
manifest = dict(revision=args.revision, run=args.run, host=args.host, version=version,
                versionCode=version_code, minSdk=min_sdk,
                sha256=hashlib.sha256(apk).hexdigest(), artifact=args.digest, releaseDex=hashlib.sha256(dex).hexdigest())
(web / name).write_bytes(apk)
(web / "android.json").write_text(json.dumps(manifest, indent=2) + "\n")
