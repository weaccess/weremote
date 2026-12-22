"""Public metadata shared by the trusted signing workstation and the VPS."""
import hashlib
import json
import os
from pathlib import Path
import tempfile

ROOT = Path(__file__).resolve().parents[2]


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def manifest():
    return json.loads((ROOT / "cmd/directory/web/android.json").read_text())


def check_update(previous, current):
    if previous["certificate"] != current["certificate"]:
        raise ValueError("certificat différent, réutiliser la clé de signature d’origine")
    if previous["host"] != current["host"]:
        raise ValueError("changement de serveur Android")
    if current["versionCode"] < previous["versionCode"] or (
            current["versionCode"] == previous["versionCode"] and current != previous):
        raise ValueError("augmenter le versionCode pour publier un APK différent")


def replace_file(path, data, mode=0o600):
    with tempfile.TemporaryDirectory(dir=path.parent) as folder:
        tmp = Path(folder) / path.name
        with tmp.open("wb") as file:
            file.write(data)
            file.flush()
            os.fsync(file.fileno())
        tmp.chmod(mode)
        os.replace(tmp, path)


def has_endpoints(dex, host):
    """The socket host and its two paths are separate constants in Session."""
    endpoints = (f"wss://{host}", f"https://{host}/v1/guest/",
                 "/v1/android/assist", "/v1/guest/android/assist")
    return all(endpoint.encode("ascii") + bytes(1) in dex for endpoint in endpoints)


def dex_hashes(archive, prefix=""):
    """Match every DEX in the release APK and its Play bundle, including multidex."""
    result = {}
    remaining = 16_000_000
    for entry in archive.infolist():
        if not entry.filename.endswith(".dex"):
            continue
        name = entry.filename.removeprefix(prefix)
        remaining -= entry.file_size
        if (not entry.filename.startswith(prefix) or "/" in name or name in result
                or remaining < 0):
            raise ValueError("archive DEX non conforme")
        result[name] = sha256(archive.read(entry))
    if "classes.dex" not in result:
        raise ValueError("code Android manquant")
    return result
