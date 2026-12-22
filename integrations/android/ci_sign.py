"""Sign only the fresh release artifact on the protected GitHub runner."""
import base64
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import zipfile

from release import ROOT, has_endpoints, manifest, sha256
from sign_release import certificate, check_package, unsigned_apk

HOST = "directory.remote.weaccess.pro"


def check_candidate(path, digest):
    if path.is_symlink() or not 0 < path.stat().st_size <= 16_000_000 or sha256(path.read_bytes()) != digest:
        raise ValueError("APK différent du résultat de la compilation")
    gradle = (ROOT / "android/app/build.gradle").read_text()
    version = re.search(r"^\s*versionName '(\d+\.\d+\.\d+)'\s*$", gradle, re.M)
    code = re.search(r"^\s*versionCode (\d+)\s*$", gradle, re.M)
    if not version or not code:
        raise ValueError("version Android invalide")
    build = dict(version=version[1], versionCode=int(code[1]), host=HOST)
    check_package(path, build)
    with zipfile.ZipFile(path) as apk:
        if not has_endpoints(apk.read("classes.dex"), HOST):
            raise ValueError("serveur Android incorrect")
    previous = manifest()
    if build["versionCode"] == previous["versionCode"]:
        if build["version"] != previous["version"] or path.read_bytes() != unsigned_apk(previous):
            raise ValueError("nouvel APK, augmenter le versionCode et la version")
    elif build["versionCode"] < previous["versionCode"] or build["version"] == previous["version"]:
        raise ValueError("version Android antérieure ou déjà utilisée")
    return build


def sign(source, output):
    # Remove secrets before launching any external program. Only apksigner
    # receives the password, on stdin. The keystore is outside the upload path.
    encoded = os.environ.pop("ANDROID_KEYSTORE_B64")
    password = os.environ.pop("ANDROID_KEYSTORE_PASSWORD").encode()
    expected = os.environ["ANDROID_CERT_SHA256"]
    if not encoded or not password or not re.fullmatch("[0-9a-f]{64}", expected):
        raise ValueError("configuration android-production incomplète")
    build = check_candidate(source, os.environ["UNSIGNED_SHA256"])
    output.mkdir(mode=0o700, exist_ok=False)
    target = output / f"WeRemote-Assistance-{build['version']}.apk"
    with tempfile.TemporaryDirectory(dir=output.parent) as temp:
        key = Path(temp) / "android.p12"
        key.write_bytes(base64.b64decode(encoded, validate=True))
        signed = Path(temp) / "signed.apk"
        subprocess.run(["apksigner", "sign", "--ks", str(key), "--ks-key-alias", "weremote",
                        "--ks-pass", "stdin", "--v4-signing-enabled", "false",
                        "--out", str(signed), str(source)], input=password + b"\n", check=True)
        if certificate("apksigner", signed) != expected:
            raise ValueError("le certificat de signature ne correspond pas à la clé WeAccess")
        os.replace(signed, target)
    checksum = f"{sha256(target.read_bytes())}  {target.name}\n"
    (output / "SHA256SUMS").write_text(checksum)
    print(checksum, end="")
    print("Certificat SHA-256", expected)


if __name__ == "__main__":
    os.umask(0o077)
    try:
        runner = Path(os.environ["RUNNER_TEMP"])
        sign(runner / "unsigned/app-release-unsigned.apk", runner / "signed")
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError, zipfile.BadZipFile) as error:
        sys.exit(f"Signature refusée – {error}")
