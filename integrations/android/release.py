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
