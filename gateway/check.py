"""Vérifie le service HTTPS de TailRemote avec un pair Headscale temporaire sur le VPS pilote."""
import argparse
import contextlib
import fcntl
import http.client
import ipaddress
import json
import os
from pathlib import Path
import re
import secrets
import signal
import socket
import ssl
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
POLICY = ROOT / "infrastructure/headscale/policy.hujson"
DEFAULT = b'''{
  // Registration alone must never grant access to another device.
  "acls": []
}
'''
CONTROL = ["docker", "compose", "--env-file", ".env.pilot"]
GATEWAY = ["docker", "compose", "-p", "weremote-check", "-f", "compose.gateway.yaml"]
TAILNET = ipaddress.ip_network("100.64.0.0/10")


def run(*args, data=None, timeout=20):
    return subprocess.check_output(args, cwd=ROOT, input=data, timeout=timeout, text=True)


def server(*args, data=None):
    return run(*CONTROL, "exec", "-T", "headscale", "headscale", *args, data=data)


def target(name, domain):
    node = json.loads(server("nodes", "get", name, "-o", "json"))
    if (node["fqdn"].rstrip(".") != name + "." + domain
            or node["name"] != name or not node["approved"]
            or node["expired"] or not node["connectedToControl"]):
        raise RuntimeError("Vérifier le nom MagicDNS, la connexion et l’approbation du poste.")
    ips = [ip for ip in node["addresses"] if ipaddress.ip_address(ip) in TAILNET]
    if len(ips) != 1:
        raise RuntimeError("Il faut une IPv4 privée Tailscale unique.")
    return node["fqdn"].rstrip("."), ips[0], node["nodeKey"]


def settings():
    # Only use the two public names. Never print the Compose model or pass it to the peer.
    config = json.loads(run(*CONTROL, "config", "--format", "json"))
    env = config["services"]["headscale"]["environment"]
    container = run(*CONTROL, "ps", "-q", "headscale").strip()
    if not re.fullmatch("[0-9a-f]{12,64}", container):
        raise RuntimeError("Il faut une seule instance Headscale active.")
    info = json.loads(run("docker", "inspect", container))[0]
    active = dict(entry.split("=", 1) for entry in info["Config"]["Env"] if "=" in entry)
    if any(active.get(k) != env[k] for k in ("HEADSCALE_SERVER_URL", "HEADSCALE_DNS_BASE_DOMAIN")):
        raise RuntimeError("Le serveur actif et le fichier de déploiement ne correspondent pas.")
    if not any(m["Destination"] == "/etc/headscale" and Path(m["Source"]) == POLICY.parent.resolve()
               for m in info["Mounts"]):
        raise RuntimeError("Le serveur actif ne monte pas la configuration de ce répertoire.")
    url = env["HEADSCALE_SERVER_URL"]
    domain = env["HEADSCALE_DNS_BASE_DOMAIN"]
    if not re.fullmatch(r"https://[a-z0-9.-]+(?::[0-9]{1,5})?", url) or not re.fullmatch(r"[a-z0-9.-]+", domain):
        raise RuntimeError("URL Headscale ou domaine MagicDNS invalide.")
    return url, domain


def replace_policy(expected, content):
    with tempfile.NamedTemporaryFile(dir=POLICY.parent, delete=False) as tmp:
        tmp.write(content)
        os.fchmod(tmp.fileno(), 0o644)
    try:
        if POLICY.is_symlink() or POLICY.read_bytes() != expected:
            raise RuntimeError("Politique modifiée. Aucune écriture, vérifier Headscale.")
        os.replace(tmp.name, POLICY)
    finally:
        Path(tmp.name).unlink(missing_ok=True)
    server("policy", "reload")
    if server("policy", "get").strip() != content.decode().strip():
        raise RuntimeError("Politique active différente du fichier, vérifier Headscale.")


@contextlib.contextmanager
def grant(tag, address):
    # A unique, unowned tag cannot be requested by other clients. No UDP or wildcard.
    policy = (json.dumps({"tagOwners": {tag: []}, "grants": [
        {"src": [tag], "dst": [address], "ip": ["tcp:7443"]}
    ]}, indent=2) + "\n").encode()
    if (POLICY.is_symlink() or POLICY.read_bytes() != DEFAULT
            or server("policy", "get").strip() != DEFAULT.decode().strip()):
        raise RuntimeError("Politique personnalisée détectée. Test réservé au pilote isolé.")
    server("policy", "set", "--dry-run", "-", data=policy.decode())
    try:
        replace_policy(DEFAULT, policy)
        yield
    finally:
        if POLICY.read_bytes() == policy:
            replace_policy(policy, DEFAULT)
            print("Politique initiale rétablie et vérifiée.")
        elif POLICY.read_bytes() != DEFAULT:
            raise RuntimeError("Politique modifiée pendant le test. Vérifier les droits.")


@contextlib.contextmanager
def peer():
    ident = "wr-check-" + secrets.token_hex(6)
    container = run(*GATEWAY, "run", "--rm", "-d", "--no-deps", "--name", ident,
                    "gateway", timeout=240).strip()
    if not re.fullmatch("[0-9a-f]{64}", container):
        raise RuntimeError("Impossible d’identifier la passerelle temporaire.")
    cli = ["docker", "exec", "-i", container, "tailscale"]
    try:
        for _ in range(40):
            if subprocess.run(["docker", "exec", container, "test", "-S",
                               "/var/run/tailscale/tailscaled.sock"], timeout=4).returncode == 0:
                break
            time.sleep(.25)
        else:
            raise RuntimeError("Le client de la passerelle ne démarre pas.")
        yield ident, cli
    finally:
        run("docker", "stop", "-t", "3", container)


def connect(cli, ident, url, tag, node):
    # Never put the enrollment key in argv, the environment or a file.
    key = server("auth", "keys", "create", tag, "--ephemeral", "--preapproved", "--expiry", "2m")
    run(*cli, "up", "--hostname=" + ident, "--auth-key=file:/dev/stdin",
        "--login-server=" + url, "--accept-dns=false", "--timeout=30s", data=key, timeout=40)
    fqdn, address, node_key = node
    for _ in range(20):
        status = json.loads(run(*cli, "status", "--json"))
        for item in (status.get("Peer") or {}).values():
            if (item["DNSName"].rstrip(".") == fqdn and address in item["TailscaleIPs"]
                    and item["PublicKey"] == node_key):
                return
        time.sleep(.5)
    raise RuntimeError("Le poste attendu est absent de la carte réseau de la passerelle.")


@contextlib.contextmanager
def tunnel(cli, address):
    # docker exec without a TTY is a byte stream. TLS terminates here on the VPS.
    local, remote = socket.socketpair()
    with local, remote, subprocess.Popen([*cli, "nc", address, "7443"],
                                        stdin=remote, stdout=remote) as proc:
        remote.close()
        local.settimeout(35)
        try:
            yield local
        finally:
            if proc.poll() is None:
                proc.terminate()


def inspect_host(cli, fqdn, address):
    authority = fqdn + ":7443"
    context = ssl.create_default_context()
    with tunnel(cli, address) as sock, context.wrap_socket(sock, server_hostname=fqdn) as tls:
        print(f"Certificat {fqdn} vérifié · {tls.version()}")
        tls.sendall(f"GET /api/status HTTP/1.1\r\nHost: {authority}\r\n\r\n".encode())
        with http.client.HTTPResponse(tls) as response:
            response.begin()
            if response.status != 200:
                raise RuntimeError(f"TailRemote répond HTTP {response.status}. Vérifier Serve et le mode Tailscale.")
            body = response.read(1024 * 1024 + 1)
            if len(body) > 1024 * 1024:
                raise RuntimeError("Réponse trop volumineuse.")
            status = json.loads(body)
    if (not isinstance(status, dict) or status.get("platform") != "windows" or status.get("url") != "https://" + authority
            or status.get("sameDevice") is not False):
        raise RuntimeError("Réponse incompatible avec un hôte Windows TailRemote distant.")
    screens = status.get("displays")
    if not isinstance(screens, list) or not screens or status.get("screenRecording") is not True:
        raise RuntimeError("TailRemote est joignable mais aucun écran n’est disponible.")
    offered = status.get("codecs")
    codecs = [c for c in ("H265", "H264") if isinstance(offered, list) and c in offered]
    if not codecs:
        raise RuntimeError("Aucun codec vidéo compatible annoncé.")
    plural = "s" if len(screens) > 1 else ""
    print(f"TailRemote Windows · {len(screens)} écran{plural} · codecs annoncés {', '.join(codecs)}")


def check(name):
    url, domain = settings()
    node = target(name, domain)
    print("Cible vérifiée dans Headscale", node[0], node[1], flush=True)
    with peer() as (ident, cli):
        tag = "tag:" + ident
        with grant(tag, node[1]):
            connect(cli, ident, url, tag, node)
            inspect_host(cli, node[0], node[1])
    print("Test HTTPS réussi. Aucune session de bureau ouverte.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("poste", help="Nom court MagicDNS, par exemple win10-test")
    args = parser.parse_args()
    if not re.fullmatch("[a-z0-9][a-z0-9-]{0,62}", args.poste):
        parser.error("Nom de poste invalide.")
    for sig in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, signal.default_int_handler)
    try:
        with (ROOT / ".env.pilot").open() as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            check(args.poste)
    except (OSError, RuntimeError, subprocess.SubprocessError, http.client.HTTPException,
            ValueError, KeyError) as err:
        sys.exit(f"Échec du test HTTPS · {err}")
