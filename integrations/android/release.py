"""Public metadata shared by the trusted signing workstation and the VPS."""
import hashlib
import json
import os
from pathlib import Path
import tempfile

MAX_APK = 32_000_000  # Universal APK, compressed native libraries for four ABIs.
MAX_CODE = 72_000_000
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


def has_endpoints(dex, host, code):
    """Only the authenticated console can initiate an Android session."""
    endpoint = f"wss://{host}/v1/android/assist".encode("ascii") + bytes(1)
    return (endpoint in dex and b"/v1/guest/" not in dex
            and (code < 9 or b"WR1|android|" in dex))


def bytecode(archive):
    """The application can land in a secondary DEX after adding a library."""
    files = [entry for entry in archive.infolist() if entry.filename.endswith(".dex")]
    if sum(f.file_size for f in files) > 16_000_000:
        raise ValueError("archive DEX trop grande")
    return b"\x00".join(archive.read(f) for f in files)


def dex_hashes(archive, prefix="", *, code):
    """Include native code from v17. Earlier stored manifests only cover DEX."""
    result = {}
    remaining = MAX_CODE
    for entry in archive.infolist():
        if entry.filename.endswith(".dex"):
            name = entry.filename.removeprefix(prefix)
            if not entry.filename.startswith(prefix) or "/" in name:
                raise ValueError("archive DEX non conforme")
        elif code >= 17 and entry.filename.endswith(".so"):
            name = entry.filename.removeprefix("base/" if prefix else "")
            if not name.startswith("lib/") or ".." in name:
                raise ValueError("bibliothèque Android non conforme")
        else:
            continue
        remaining -= entry.file_size
        if name in result or remaining < 0:
            raise ValueError("code Android non conforme")
        result[name] = sha256(archive.read(entry))
    if "classes.dex" not in result:
        raise ValueError("code Android manquant")
    return result
