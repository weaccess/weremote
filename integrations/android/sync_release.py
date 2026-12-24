"""Check the public Android channel once. Only verified APKs enter the read-only console volume."""
import hmac
import http.client
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit
from urllib.request import build_opener, HTTPRedirectHandler, Request
import zipfile

from release import dex_hashes, has_endpoints, replace_file, sha256
from sign_release import certificate, package_version

REPO = "weaccess/weremote"
API = f"https://api.github.com/repos/{REPO}/releases?per_page=50"
FEED = Path("/published")
# Private tmpfs, empty on each container start. A live Windows loop alone
# must never make an unverified, persistent APK cache ready for the console.
VERIFIED = Path("/tmp/verified-android.json")
HOST = "directory.remote.weaccess.pro"
MAX_APK = 16_000_000
DIGEST = re.compile("[0-9a-f]{64}")
TAG = re.compile(r"android-v([0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6})")
FAILURES = (OSError, http.client.HTTPException, ValueError, KeyError, TypeError, subprocess.SubprocessError, zipfile.BadZipFile)


class AssetRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        url = urlsplit(newurl)
        if url.scheme != "https" or url.netloc not in {
                "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com"}:
            raise ValueError("redirection GitHub inattendue")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def fetch(url, limit):
    request = Request(url, headers={"User-Agent": "WeRemote-Android-Sync", "Accept": "application/json" if url == API else "application/octet-stream"})
    with build_opener(AssetRedirect).open(request, timeout=30) as resp:
        data = resp.read(limit+1)
        if resp.status != 200 or not data or len(data) > limit:
            raise ValueError("réponse GitHub incorrecte")
        return data


def latest():
    choices = {}
    for entry in json.loads(fetch(API, 2_000_000)):
        tag = TAG.fullmatch(entry["tag_name"])
        if tag and not entry["draft"] and not entry["prerelease"]:
            choices[tuple(map(int, tag[1].split(".")))] = entry
    if not choices:
        raise ValueError("aucune version Android publiée")
    return choices[max(choices)]


def asset(entry, name, limit):
    item, = (a for a in entry["assets"] if a["name"] == name)
    url = f'https://github.com/{REPO}/releases/download/{entry["tag_name"]}/{name}'
    if item["browser_download_url"] != url or not 0 < item["size"] <= limit:
        raise ValueError("fichier de diffusion inattendu")
    data = fetch(url, limit)
    if len(data) != item["size"] or (item.get("digest") and item["digest"] != "sha256:"+sha256(data)):
        raise ValueError("empreinte GitHub incorrecte")
    return data


def inspect(path, pin, version):
    if not DIGEST.fullmatch(pin) or not hmac.compare_digest(certificate("apksigner", path), pin):
        raise ValueError("certificat Android incorrect")
    code, actual = package_version(path)
    sdk = subprocess.check_output(["aapt", "dump", "badging", str(path)], text=True, timeout=30)
    if "sdkVersion:'26'" not in sdk.splitlines() or code <= 0 or actual != version:
        raise ValueError("version Android différente du tag")
    with zipfile.ZipFile(path) as apk:
        dex = dex_hashes(apk)
        if not has_endpoints(apk.read("classes.dex"), HOST, code):
            raise ValueError("serveur Android incorrect")
    return dict(release=True, version=actual, versionCode=code, minSdk=26, host=HOST,
                certificate=pin, sha256=sha256(path.read_bytes()), releaseDex=dex)


def cached(folder, pin, verify=False):
    meta = json.loads((folder/"current.json").read_bytes())
    if not DIGEST.fullmatch(meta["sha256"]) or meta["certificate"] != pin:
        raise ValueError("certificat local différent")
    path = folder / (meta["sha256"] + ".apk")
    if not 0 < path.stat().st_size <= MAX_APK or sha256(path.read_bytes()) != meta["sha256"]:
        raise ValueError("APK local incorrect")
    if verify and inspect(path, pin, meta["version"]) != meta:
        raise ValueError("métadonnées locales incorrectes")
    return meta


def check_manual_floor(meta):
    # A previous automatic volume can survive a temporary switch to manual publication.
    floor = int(os.getenv("ANDROID_MIN_CODE") or "0")
    old_sha = os.getenv("ANDROID_MIN_SHA256", "")
    code = meta["versionCode"]
    # On a self-hosted installation, an old volume must not pass the
    # readiness check until it has an APK that can select the right server.
    target = os.getenv("ANDROID_DIRECTORY_HOST", HOST)
    web = urlsplit(os.getenv("ANDROID_WEB_ORIGIN", "https://remote.weaccess.pro"))
    if code < 9 and (target != HOST or web.port not in (None, 443)):
        raise ValueError("cet annuaire nécessite WeRemote Android 0.8.0 ou ultérieur")
    if code < floor or (code == floor and old_sha and meta["sha256"] != old_sha):
        raise ValueError("version antérieure ou différente de la diffusion manuelle")


def sync(folder, pin, baseline):
    previous = cached(folder, pin) if (folder/"current.json").exists() else None
    entry = latest()
    version = TAG.fullmatch(entry["tag_name"])[1]
    name = f"WeRemote-Assistance-{version}.apk"
    checksum = asset(entry, "SHA256SUMS", 256).decode("ascii")
    digest = checksum[:64]
    if not DIGEST.fullmatch(digest) or checksum != f"{digest}  {name}\n":
        raise ValueError("fichier SHA256SUMS incorrect")
    if previous and previous["version"] == version:
        if previous["sha256"] != digest:
            raise ValueError("remplacement interdit pour une version déjà installée")
        check_manual_floor(previous)
        return previous
    data = asset(entry, name, MAX_APK)
    if sha256(data) != digest:
        raise ValueError("SHA-256 de l’APK incorrect")
    with tempfile.TemporaryDirectory() as temp:
        path = Path(temp)/name
        path.write_bytes(data)
        current = inspect(path, pin, version)
    code = current["versionCode"]
    if previous and code <= previous["versionCode"]:
        raise ValueError("retour de version interdit")
    if code < baseline["versionCode"] or (code == baseline["versionCode"] and (
            current["releaseDex"] != baseline["releaseDex"] or version != baseline["version"])):
        raise ValueError("version incompatible avec la console")
    check_manual_floor(current)
    # Keep one previous file for readers that were already opening it.
    replace_file(folder/(digest+".apk"), data, 0o644)
    replace_file(folder/"current.json", json.dumps(current, sort_keys=True).encode(), 0o644)
    for old in folder.glob("*.apk"):
        if DIGEST.fullmatch(old.stem) and old.stem not in {digest, (previous or {}).get("sha256")}:
            old.unlink()
    return current


def main():
    pin = os.environ["ANDROID_CERT_SHA256"]
    if not DIGEST.fullmatch(pin):
        sys.exit("Empreinte du certificat Android invalide")
    if sys.argv[1:] == ["--health"]:
        current = cached(FEED, pin)
        if not VERIFIED.exists() or json.loads(VERIFIED.read_bytes()) != current:
            sys.exit("Android en attente de vérification")
        check_manual_floor(current)
        return
    baseline = json.loads((Path(__file__).parent / "android.json").read_text())
    if (FEED/"current.json").exists():
        # A previously verified version remains usable while GitHub is offline.
        previous = cached(FEED, pin, verify=True)
        replace_file(VERIFIED, json.dumps(previous).encode())
    current = sync(FEED, pin, baseline)
    replace_file(VERIFIED, json.dumps(current).encode())
    print(f"Android {current['version']} vérifié · SHA-256 {current['sha256']}", flush=True)


if __name__ == "__main__":
    os.umask(0o077)
    try:
        main()
    except FAILURES as exc:
        # Never log redirect tokens or a server's response body.
        reason = str(exc) if type(exc) is ValueError else type(exc).__name__
        sys.exit(f"Synchronisation Android refusée · {reason}")
