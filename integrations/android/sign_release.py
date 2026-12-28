"""Sign a release on a trusted workstation. Only the signed APK and public data can be sent."""
import argparse
import io
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import zipfile

from release import MAX_APK, bytecode, ROOT, check_update, dex_hashes, has_endpoints, manifest, replace_file, sha256


def unsigned_apk(build):
    src = ROOT / "android/distribution"
    meta = json.loads((src / "unsigned.json").read_text())
    archive = (src / "release.zip").read_bytes()
    if (meta["run"] != build["run"] or meta["revision"] != build["revision"]
            or meta["artifact"] != "sha256:" + sha256(archive)):
        raise ValueError("archive différente de la compilation validée")
    with zipfile.ZipFile(io.BytesIO(archive)) as files:
        apk = files.read("app-release-unsigned.apk")
    with zipfile.ZipFile(io.BytesIO(apk)) as files:
        dex = bytecode(files)
        if dex_hashes(files, code=build["versionCode"]) != build["releaseDex"] or not has_endpoints(dex, build["host"], build["versionCode"]):
            raise ValueError("code ou serveur Android incorrect")
    return apk


def package_version(apk):
    badging = subprocess.check_output(["aapt", "dump", "badging", str(apk)], text=True)
    package = re.search(r"^package: name='pro\.weaccess\.assist' versionCode='(\d+)' versionName='(\d+\.\d+\.\d+)'", badging, re.M)
    if not package:
        raise ValueError("identifiant ou version Android incorrect")
    return int(package[1]), package[2]


def check_package(apk, build):
    if package_version(apk) != (build["versionCode"], build["version"]):
        raise ValueError("version Android incorrecte")


def certificate(apksigner, apk):
    output = subprocess.check_output([apksigner, "verify", "--verbose", "--print-certs",
                                      "--min-sdk-version", "26", str(apk)], text=True)
    return signing_fingerprint(output)


def signing_fingerprint(output):
    # Build Tools 37 reports a signer per scheme ("V2 Signer:" etc.).
    # Older tools use "Signer #1". All schemes must identify the same certificate.
    digests = {value.lower() for value in re.findall(
        r"^(?:V[0-9.]+ )?Signer[^\r\n]*? certificate SHA-256 digest: ([a-fA-F0-9]{64})$", output, re.M)}
    if (len(digests) != 1 or "Number of signers: 1" not in output.splitlines()
            or "Verified using v2 scheme (APK Signature Scheme v2): true" not in output.splitlines()):
        raise ValueError("un seul certificat de signature compatible avec Android 8 est requis")
    return digests.pop()


def verify_contents(raw, signed):
    # apksigner adds a signing block and, optionally, JAR signature entries.
    # Check every original file, including the manifest and native resources.
    with zipfile.ZipFile(raw) as before, zipfile.ZipFile(signed) as after:
        original, final = set(before.namelist()), set(after.namelist())
        added = final - original
        if (len(final) != len(after.infolist()) or not original <= final or
                any(not re.fullmatch(r"META-INF/(MANIFEST\.MF|[A-Za-z0-9_-]+\.(SF|RSA|DSA|EC))", name) for name in added) or
                any(before.getinfo(name).file_size != after.getinfo(name).file_size or
                    before.read(name) != after.read(name) for name in original)):
            raise ValueError("contenu de l’APK signé différent de la diffusion validée")


def sign(args):
    build = manifest()
    version = build["version"]
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
        raise ValueError("version Android invalide")
    key = args.keystore.expanduser().resolve()
    if ROOT in key.parents or args.output.resolve() in key.parents:
        raise ValueError("conserver la clé hors du dépôt et du dossier de diffusion")
    history = key.parent / "weremote-android.json"
    if key == history:
        raise ValueError("nom de fichier réservé au suivi de la signature")
    if args.init and (key.exists() or history.exists()):
        raise ValueError("signature déjà initialisée, relancer sans --init")
    if args.signed_apk and not history.is_file():
        raise ValueError("restaurer l’historique de signature pour vérifier le certificat GitHub")
    if not (args.init or args.signed_apk) and not key.is_file():
        raise ValueError("clé absente, restaurer la sauvegarde. --init est réservé à la première signature")
    out = args.output
    out.mkdir(parents=True, exist_ok=True)
    target = out / f"WeRemote-Assistance-{version}.apk"
    with tempfile.TemporaryDirectory(dir=out) as folder:
        raw = Path(folder) / "unsigned.apk"
        signed = Path(folder) / "signed.apk"
        raw.write_bytes(unsigned_apk(build))
        check_package(raw, build)
        if args.init:
            key.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            subprocess.run(["keytool", "-genkeypair", "-storetype", "PKCS12", "-keyalg", "RSA",
                            "-keysize", "3072", "-validity", "10000", "-alias", args.alias,
                            "-dname", "CN=WeAccess", "-keystore", str(key)], check=True)
            print(f"Sauvegarder {key} et son mot de passe séparément.", flush=True)
        if args.signed_apk:
            if not 0 < args.signed_apk.stat().st_size <= MAX_APK:
                raise ValueError("taille de l’APK incorrecte")
            signed.write_bytes(args.signed_apk.read_bytes())
        else:
            subprocess.run([args.apksigner, "sign", "--ks", str(key), "--ks-key-alias", args.alias,
                            "--v4-signing-enabled", "false", "--out", str(signed), str(raw)], check=True)
        cert = certificate(args.apksigner, signed)
        if args.signed_apk:
            verify_contents(raw, signed)
        apk = signed.read_bytes()
        current = dict(certificate=cert, versionCode=build["versionCode"], host=build["host"], sha256=sha256(apk))
        if history.exists():
            check_update(json.loads(history.read_text()), current)
        if target.exists() and target.read_bytes() != apk:
            raise ValueError("un autre APK existe déjà pour cette version")
        replace_file(history, (json.dumps(current, indent=2) + "\n").encode())
        signed.chmod(0o644)
        os.replace(signed, target)
    print(target)
    print("Certificat SHA-256", cert)
    print("DIRECTORY_ANDROID_SHA256=" + current["sha256"], flush=True)
    if args.deploy:
        # Only public values are passed to SSH. Do not forward the agent or signing credentials.
        command = "cd /srv/weremote && python3 integrations/android/receive_release.py"
        subprocess.run(["ssh", "-T", "-a", "-p", str(args.port), "--", args.deploy, command],
                       input=json.dumps(current).encode() + b"\n" + apk, check=True)


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("keystore", type=Path, nargs="?", default=Path.home() / ".weremote-signing/android.p12")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--signed-apk", type=Path, help="vérifier et importer un APK déjà signé par GitHub Actions")
    mode.add_argument("--init", action="store_true", help="créer la clé la première fois uniquement")
    parser.add_argument("--alias", default="weremote")
    parser.add_argument("--output", type=Path, default=ROOT / ".android-release")
    parser.add_argument("--apksigner", default="apksigner")
    parser.add_argument("--deploy", metavar="USER@HOST", help="transférer par SSH dans /srv/weremote")
    parser.add_argument("--port", type=int, default=22, help="port SSH")
    try:
        sign(parser.parse_args())
    except (ValueError, KeyError, OSError, zipfile.BadZipFile, subprocess.CalledProcessError) as error:
        parser.error(str(error))
