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
parser.add_argument("--host", default="directory.remote.weaccess.pro")
args = parser.parse_args()
root = Path(__file__).resolve().parents[2]
gradle = (root / "android/app/build.gradle").read_text()
version = re.search(r"versionName '([0-9.]+)'", gradle).group(1)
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
web = root / "cmd/directory/web"
manifest = dict(revision=args.revision, run=args.run, host=args.host, version=version, minSdk=min_sdk,
                sha256=hashlib.sha256(apk).hexdigest(), artifact=args.digest)
(web / name).write_bytes(apk)
(web / "android.json").write_text(json.dumps(manifest, indent=2) + "\n")
