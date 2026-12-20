"""Check the upstream TailRemote Serve contract without contacting a CA or DNS provider."""
import ipaddress
import json
import os
from pathlib import Path
import secrets
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
DOMAIN = "probe.lab.example.com"
TARGET = "http://127.0.0.1:17581"
PROJECT = "weremote-check-" + secrets.token_hex(6)
ENV = {
    **os.environ,
    "WEREMOTE_CONTROL_URL": "https://control.example.com",
    "WEREMOTE_BASE_DOMAIN": "lab.example.com",
    "WEREMOTE_DNS_ZONE": "example.com",
    "WEREMOTE_DNS_PROVIDER": '{"name":"cloudflare","api_token":"file:/run/dns/token"}',
    "WEREMOTE_DNS_SECRETS": "./tests/fixtures/dns",
}


def compose(*args, data=None, timeout=60):
    return subprocess.check_output(
        ["docker", "compose", "-p", PROJECT, "-f", "compose.yaml",
         "-f", "compose.cert.yaml", "-f", "tests/compose.headscale.yaml",
         "--profile", "headscale", *args],
        cwd=ROOT, env=ENV, text=True, input=data, timeout=timeout,
    )


def server(*args):
    return compose("exec", "-T", "headscale", "headscale", *args)


def client(*args, data=None):
    return compose("exec", "-T", "node", "tailscale", *args, data=data, timeout=30)


def check():
    config = json.loads(compose("config", "--format", "json"))
    hs = config["services"]["headscale"]
    if (not config["networks"]["control"]["internal"] or hs.get("ports")
            or not any(v["target"] == "/var/lib/headscale" and v["type"] == "tmpfs"
                       for v in hs["volumes"])):
        raise RuntimeError("The test requires isolated networking and temporary storage")
    compose("up", "-d", "--wait", "--wait-timeout", "45", "headscale", "node", timeout=240)
    server("check", "all", "/etc/headscale/config.yaml")
    server("debug", "health")
    print(server("version").splitlines()[0], "· client", client("version").splitlines()[0])
    server("users", "create", "lab")
    # Single-use lab key on stdin. The node shares only this test server's network namespace.
    key = server("auth", "keys", "create", "lab", "--expiry", "2m", "--preapproved")
    client("up", "--auth-key=file:/dev/stdin", "--hostname=probe",
           "--login-server=http://127.0.0.1:8080", "--accept-dns=false", "--timeout=15s", data=key)
    for _ in range(20):
        status = json.loads(client("status", "--json"))
        if status["Self"].get("Online") and status.get("CertDomains"):
            break
        time.sleep(0.25)
    assert status["BackendState"] == "Running" and status["Self"]["Online"]
    assert status["Self"]["DNSName"].rstrip(".") == DOMAIN
    assert DOMAIN in status["CertDomains"]
    assert any(ipaddress.ip_address(ip) in ipaddress.ip_network("100.64.0.0/10")
               for ip in status["Self"]["TailscaleIPs"])
    client("serve", "--bg", "--https=7443", TARGET)
    routes = json.loads(client("serve", "status", "--json"))
    assert routes["TCP"]["7443"]["HTTPS"]
    assert routes["Web"][DOMAIN + ":7443"]["Handlers"]["/"]["Proxy"] == TARGET
    assert not any((routes.get("AllowFunnel") or {}).values())
    print("CertDomains et configuration HTTPS de Serve sur 7443 validés. Aucun certificat demandé.")


if __name__ == "__main__":
    try:
        check()
    finally:
        compose("down", "--timeout", "5")
