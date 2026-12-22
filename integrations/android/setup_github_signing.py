"""One-time setup on the key owner's workstation. Never run this script in CI."""
import base64
import getpass
import json
import os
from pathlib import Path
import subprocess
import sys

from release import sha256

REPO = "weaccess/weremote"
ENV = "android-production"
API = f"repos/{REPO}/environments"
TARGET = f"{API}/{ENV}"


def gh(*args, data=None):
    # gh encrypts environment secrets locally. Do not pass their values in argv.
    return subprocess.check_output(["gh", *args], input=data, env={
        **os.environ, "GH_HOST": "github.com", "GH_DEBUG": "", "GH_PROMPT_DISABLED": "1"})


def api(path, method="GET", **body):
    data = json.dumps(body).encode() if body else None
    response = gh("api", "-X", method, path, *(["--input", "-"] if data else []), data=data)
    return json.loads(response)


def restrict_environment():
    environments = api(API + "?per_page=100")
    if not any(item["name"].lower() == ENV for item in environments["environments"]):
        if environments["total_count"] > len(environments["environments"]):
            raise ValueError("vérifier les environnements du dépôt manuellement")
        api(TARGET, "PUT", deployment_branch_policy={
            "protected_branches": False, "custom_branch_policies": True})
    # Never loosen existing protections or replace approval rules.
    policy = api(TARGET)["deployment_branch_policy"]
    if not policy or not policy["custom_branch_policies"] or policy["protected_branches"]:
        raise ValueError("limiter android-production à la seule branche main dans Settings → Environments")
    rules = TARGET + "/deployment-branch-policies"
    result = api(rules)
    if result["total_count"] == 0:
        api(rules, "POST", type="branch", name="main")
        result = api(rules)
    branches = [(item["type"], item["name"]) for item in result["branch_policies"]]
    if result["total_count"] != 1 or branches != [("branch", "main")]:
        raise ValueError("android-production doit autoriser uniquement la branche main, sans tag")


def setup():
    if not sys.stdin.isatty() or os.environ.get("GITHUB_ACTIONS"):
        raise ValueError("lancer cette commande dans le terminal du poste de signature")
    folder = Path.home() / ".weremote-signing"
    key = folder / "android.p12"
    history = folder / "weremote-android.json"
    if not key.is_file() or not history.is_file():
        raise ValueError("restaurer la clé et son historique, ou initialiser la première signature")
    expected = json.loads(history.read_text())
    if expected["host"] != "directory.remote.weaccess.pro":
        raise ValueError("la clé ne correspond pas au serveur WeRemote attendu")
    restrict_environment()
    existing = api(TARGET + "/variables?per_page=100")
    known = {item["name"]: item["value"] for item in existing["variables"]}
    if existing["total_count"] > len(known) or known.get("ANDROID_CERT_SHA256", expected["certificate"]) != expected["certificate"]:
        raise ValueError("vérifier le certificat déjà enregistré dans GitHub")
    encoded = base64.b64encode(key.read_bytes())
    if len(encoded) > 48 * 1024:
        raise ValueError("le fichier dépasse la limite des secrets GitHub")
    print(f"Destination : github.com/{REPO} · environnement {ENV} · branche main")
    print("Certificat SHA-256", expected["certificate"])
    password = getpass.getpass("Mot de passe de android.p12 pour activer la signature dans GitHub : ").encode()
    if not password or password.strip() != password:
        raise ValueError("mot de passe vide ou avec espaces en début ou fin de ligne")
    certificate = subprocess.check_output([
        "keytool", "-exportcert", "-keystore", str(key), "-alias", "weremote",
        "-storetype", "PKCS12"], input=password + b"\n")
    if sha256(certificate) != expected["certificate"]:
        raise ValueError("la clé ne correspond pas à l’historique local")
    # The opt-in repository switch is set last. Both secrets are environment-scoped.
    scope = ["--repo", REPO, "--env", ENV]
    gh("variable", "set", "ANDROID_CERT_SHA256", *scope, data=expected["certificate"].encode())
    gh("secret", "set", "ANDROID_KEYSTORE_B64", *scope, data=encoded)
    gh("secret", "set", "ANDROID_KEYSTORE_PASSWORD", *scope, data=password)
    gh("variable", "set", "ANDROID_SIGNING_ENABLED", "--repo", REPO, data=b"true")
    print("Signature activée pour les prochaines compilations Android de main.")


if __name__ == "__main__":
    try:
        setup()
    except (OSError, KeyError, ValueError, subprocess.CalledProcessError) as error:
        sys.exit(f"Configuration interrompue – {error}")
