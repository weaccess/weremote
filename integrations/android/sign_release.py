"""Sign the reviewed release offline. No signing material is needed on the controller."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import zipfile

parser = argparse.ArgumentParser()
parser.add_argument("keystore", type=Path)
parser.add_argument("--alias", default="weremote")
parser.add_argument("--output", type=Path)
parser.add_argument("--apksigner", default="apksigner")
args = parser.parse_args()
root = Path(__file__).resolve().parents[2]
src = root / "android/distribution"
manifest = json.loads((root / "cmd/directory/web/android.json").read_text())
build = json.loads((src / "unsigned.json").read_text())
archive = (src / "release.zip").read_bytes()
if (build["run"] != manifest["run"] or build["revision"] != manifest["revision"]
        or build["artifact"] != "sha256:" + hashlib.sha256(archive).hexdigest()):
    parser.error("release archive does not match the reviewed workflow")
version = manifest["version"]
if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
    parser.error("unexpected version")
out = args.output or root / ".android-release"
if root in args.keystore.resolve().parents:
    parser.error("keep the signing keystore outside the repository")
out.mkdir(exist_ok=True)
target = out / f"WeRemote-Assistance-{version}.apk"
with tempfile.TemporaryDirectory(dir=out) as folder:
    raw = Path(folder) / "unsigned.apk"
    signed = Path(folder) / "signed.apk"
    with zipfile.ZipFile(io.BytesIO(archive)) as files:
        raw.write_bytes(files.read("app-release-unsigned.apk"))
    with zipfile.ZipFile(raw) as apk:
        dex = apk.read("classes.dex")
        if hashlib.sha256(dex).hexdigest() != manifest["releaseDex"] or not all(value.encode("ascii") + bytes(1) in dex for value in (
                "pro.weaccess.assist", version, f'wss://{manifest["host"]}/v1/android/assist')):
            parser.error("release identifier, version or destination mismatch")
    subprocess.run([args.apksigner, "sign", "--ks", str(args.keystore), "--ks-key-alias", args.alias,
                    "--v4-signing-enabled", "false", "--out", str(signed), str(raw)], check=True)
    subprocess.run([args.apksigner, "verify", "--verbose", "--print-certs", "--min-sdk-version", "26",
                    str(signed)], check=True)
    digest = hashlib.sha256(signed.read_bytes()).hexdigest()
    signed.chmod(0o644)
    os.replace(signed, target)
print(target)
print("DIRECTORY_ANDROID_SHA256=" + digest)
