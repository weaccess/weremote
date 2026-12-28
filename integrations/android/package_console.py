"""Install the verified pilot artifact from the Android assistance workflow."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import re
import zipfile

from release import MAX_APK, bytecode, dex_hashes, has_endpoints

parser = argparse.ArgumentParser()
parser.add_argument("archive", type=Path)
parser.add_argument("digest", help="sha256:… supplied by the GitHub Actions artifact API")
parser.add_argument("revision", help="commit built by the workflow")
parser.add_argument("run", type=int)
parser.add_argument("--unsigned", type=Path, required=True)
parser.add_argument("--unsigned-digest", required=True)
parser.add_argument("--bundle", type=Path, required=True)
parser.add_argument("--bundle-digest", required=True)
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
    if package.namelist() != [name] or package.getinfo(name).file_size > MAX_APK:
        parser.error("unexpected artifact contents")
    apk = package.read(name)
with zipfile.ZipFile(io.BytesIO(apk)) as app:
    if not {"AndroidManifest.xml", "classes.dex"} <= set(app.namelist()):
        parser.error("unexpected APK contents")
    dex = bytecode(app)
    expected = (version.encode("ascii"), b"pro.weaccess.assist.pilot", b"WeRemote Android v2 ")
    if not all(value + bytes(1) in dex for value in expected):
        parser.error("unexpected pilot version, package or protocol")
    if not has_endpoints(dex, args.host, version_code):
        parser.error("unexpected Android directory endpoint")
release = args.unsigned.read_bytes()
if args.unsigned_digest != "sha256:" + hashlib.sha256(release).hexdigest():
    parser.error("unexpected release digest")
with zipfile.ZipFile(io.BytesIO(release)) as package:
    unsigned = package.read("app-release-unsigned.apk")
with zipfile.ZipFile(io.BytesIO(unsigned)) as app:
    release_dex = dex_hashes(app, code=version_code)
    dex = bytecode(app)
    expected = (version.encode("ascii"), b"pro.weaccess.assist")
    if not has_endpoints(dex, args.host, version_code) or not all(value + bytes(1) in dex for value in expected):
        parser.error("unexpected release version, package or host")
play = args.bundle.read_bytes()
if args.bundle_digest != "sha256:" + hashlib.sha256(play).hexdigest():
    parser.error("unexpected Play artifact digest")
with zipfile.ZipFile(io.BytesIO(play)) as package:
    if package.namelist() != ["app-release.aab"] or package.getinfo("app-release.aab").file_size > MAX_APK:
        parser.error("unexpected Play artifact contents")
    bundle = package.read("app-release.aab")
with zipfile.ZipFile(io.BytesIO(bundle)) as aab:
    play_manifest = aab.read("base/manifest/AndroidManifest.xml")
    if (b"android.permission.INTERNET" not in play_manifest or
            b"android.permission.RECORD_AUDIO" not in play_manifest or
            b"android.permission.BIND_ACCESSIBILITY_SERVICE" in play_manifest or
            b"android.permission.REQUEST_IGNORE_BATTERY_OPTIMIZATIONS" in play_manifest):
        parser.error("unexpected Google Play manifest permissions")
    if dex_hashes(aab, "base/dex/", code=version_code) != release_dex:
        parser.error("Play bundle code differs from the release APK")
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
(src / "play.zip").write_bytes(play)
(src / "unsigned.json").write_text(json.dumps(dict(run=args.run, revision=args.revision,
        artifact=args.unsigned_digest, play=args.bundle_digest, bundleSha256=hashlib.sha256(bundle).hexdigest()), indent=2) + "\n")
manifest = dict(revision=args.revision, run=args.run, host=args.host, version=version,
                versionCode=version_code, minSdk=min_sdk,
                sha256=hashlib.sha256(apk).hexdigest(), artifact=args.digest, releaseDex=release_dex)
(web / name).write_bytes(apk)
(web / "android.json").write_text(json.dumps(manifest, indent=2) + "\n")
