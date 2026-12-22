"""Stage the APK verified by the signing workstation over an authenticated SSH session."""
import io
import json
import re
import sys
import zipfile

from release import ROOT, check_update, manifest, replace_file, sha256

FIELDS = {
    "DIRECTORY_ANDROID_SHA256": "sha256",
    "DIRECTORY_ANDROID_CERT_SHA256": "certificate",
    "DIRECTORY_ANDROID_VERSION_CODE": "versionCode",
    "DIRECTORY_ANDROID_HOST": "host",
}
MAX_APK = 16_000_000


def settings():
    old, keep = {}, []
    for line in (ROOT / ".env.directory").read_text().splitlines(keepends=True):
        name, _, value = line.partition("=")
        field = FIELDS.get(name)
        if not field:
            keep.append(line)
            continue
        if field in old:
            raise ValueError("variable Android en double dans .env.directory")
        old[field] = int(value) if field == "versionCode" else value.strip()
    return old, "".join(keep).rstrip("\n") + "\n"


def destination(build):
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", build["version"]):
        raise ValueError("version Android invalide")
    return ROOT / ".android-release" / f'WeRemote-Assistance-{build["version"]}.apk'


def validate(build, current, apk):
    if (len(apk) > MAX_APK or current["sha256"] != sha256(apk)
            or not re.fullmatch("[0-9a-f]{64}", current["certificate"])
            or current["versionCode"] != build["versionCode"] or current["host"] != build["host"]):
        raise ValueError("transfert incomplet ou version différente de celle du VPS")
    with zipfile.ZipFile(io.BytesIO(apk)) as files:
        if files.getinfo("classes.dex").file_size > MAX_APK or sha256(files.read("classes.dex")) != build["releaseDex"]:
            raise ValueError("le code de l’APK ne correspond pas à cette console")


def check_installed():
    build = manifest()
    current, _ = settings()
    with destination(build).open("rb") as f:
        validate(build, current, f.read(MAX_APK+1))


def receive(stream):
    build = manifest()
    current = json.loads(stream.readline(2048))
    apk = stream.read(MAX_APK+1)
    validate(build, current, apk)
    # The workstation verifies the certificate. Keep a second pin on the VPS
    # to catch a different signing key even after a change of workstation.
    old, keep = settings()
    if old.get("certificate"):
        check_update(old, current)
    elif old.get("sha256") and old["sha256"] != current["sha256"]:
        raise ValueError("enregistrer d’abord l’APK signé actuellement diffusé")
    updated = keep + "".join(f"{name}={current[field]}\n" for name, field in FIELDS.items())
    target = destination(build)
    target.parent.mkdir(exist_ok=True)
    target.parent.chmod(0o755)
    if target.exists() and target.read_bytes() != apk:
        raise ValueError("un autre APK existe déjà pour cette version sur le VPS")
    replace_file(target, apk, 0o644)
    replace_file(ROOT / ".env.directory", updated.encode())
    print(f"Version {build['version']} prête. Sur le VPS, lancer ./directory.sh start puis ./directory.sh status.")


if __name__ == "__main__":
    try:
        if sys.argv[1:] == ["--check"]:
            check_installed()
        else:
            receive(sys.stdin.buffer)
    except (ValueError, KeyError, OSError, zipfile.BadZipFile) as error:
        sys.exit(f"Diffusion refusée – {error}")
