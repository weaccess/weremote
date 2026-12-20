"""Verify the pilot overlays without publishing ports, DNS writes or public ACME."""
import json
import os
from pathlib import Path
import secrets
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
PROJECT = "weremote-pilot-check-" + secrets.token_hex(5)


def check(directory):
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("COMPOSE_", "WEREMOTE_"))}
    env.update(WEREMOTE_CONTROL_HOST="hs.example.com", WEREMOTE_BASE_DOMAIN="ts.example.com",
               WEREMOTE_DNS_ZONE="example.com", WEREMOTE_DNS_SECRETS=directory)
    for name in ("application-key", "application-secret", "consumer-key"):
        file = Path(directory) / name
        file.write_text("dummy-offline-test")
        file.chmod(0o444)
    Path(directory).chmod(0o755)  # Only synthetic credentials, also readable under rootless Docker.

    def compose(*args):
        return subprocess.check_output(
            ["docker", "compose", "--env-file", "infrastructure/ovh.env.example",
             "-p", PROJECT, *args], cwd=ROOT, env=env, text=True, timeout=70)

    def config():
        return json.loads(compose("config", "--format", "json"))

    def ports(service):
        return {(p["host_ip"], p["published"], p["protocol"]) for p in service["ports"]}

    services = config()["services"]
    hs = services["headscale"]
    assert ports(hs) == {("0.0.0.0", "443", "tcp"), ("0.0.0.0", "3478", "udp")}
    assert all(ip == "127.0.0.1" for ip, _, _ in ports(services["weremote"]))
    assert hs["environment"]["HEADSCALE_TLS_ACME_CHALLENGE_TYPE"] == "TLS-ALPN-01"
    assert hs["environment"]["HEADSCALE_TLS_ACME_HOSTNAME"] == "hs.example.com"
    assert "HEADSCALE_DNS_CHALLENGE_PROVIDER" not in hs["environment"]

    env.update(COMPOSE_FILE="compose.yaml:compose.traefik.yaml", WEREMOTE_TUNNEL_IPV4="10.77.0.2")
    proxy = config()["services"]["headscale"]
    assert ports(proxy) == {("10.77.0.2", "18085", "tcp")}
    assert "HEADSCALE_TLS_ACME_HOSTNAME" not in proxy["environment"]

    env["COMPOSE_FILE"] = "compose.yaml:compose.direct.yaml:compose.cert.yaml:tests/compose.headscale.yaml"
    isolated = config()
    hs = isolated["services"]["headscale"]
    if (hs.get("ports") or set(hs["networks"]) != {"control"}
            or not isolated["networks"]["control"]["internal"]
            or not any(v["target"] == "/var/lib/headscale" and v["type"] == "tmpfs"
                       for v in hs["volumes"])):
        raise RuntimeError("The test requires isolated networking and temporary storage")
    settings = hs["environment"]
    assert settings["HEADSCALE_SERVER_URL"] == "https://hs.example.com"
    assert settings["HEADSCALE_DNS_CERTIFICATES_ENABLED"] == "true"
    assert settings["HEADSCALE_DNS_CHALLENGE_RESOLVERS"].split() == ["8.8.8.8:53", "8.8.4.4:53"]
    env["WEREMOTE_ACME_RESOLVERS"] = "192.0.2.1:53 192.0.2.2:53"
    assert config()["services"]["headscale"]["environment"]["HEADSCALE_DNS_CHALLENGE_RESOLVERS"] == env["WEREMOTE_ACME_RESOLVERS"]
    del env["WEREMOTE_ACME_RESOLVERS"]
    provider = json.loads(settings["HEADSCALE_DNS_CHALLENGE_PROVIDER"])
    assert provider["name"] == "ovh" and provider["endpoint"] == "ovh-eu"
    try:
        compose("up", "-d", "--wait", "--wait-timeout", "40", "headscale")
        compose("exec", "-T", "headscale", "headscale", "debug", "health")
        print("Headscale healthy · OVH test files · no host ports or Internet access")
    finally:
        compose("down", "--timeout", "5")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        check(directory)
