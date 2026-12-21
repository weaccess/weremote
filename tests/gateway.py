"""Two disposable Tailscale nodes, real TLS, simulated TailRemote. No public ports."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import ssl
import headscale as h

sys.path.insert(0, str(h.ROOT / "gateway"))
import check as gateway

HOST = "win10-test.lab.example.com"
FIXTURE = """
import http.server, ssl, json
class Status(http.server.BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'
    def do_GET(self):
        if self.path != '/api/status' or self.headers['Host'] != 'win10-test.lab.example.com:7443':
            return self.send_error(403)
        payload = json.dumps(dict(platform='windows',sameDevice=False,
            screenRecording=True,displays=[{}],codecs=['H264','H265'],
            url='https://win10-test.lab.example.com:7443')).encode()
        self.send_response(200)
        self.send_header('Content-Length', str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)
app = http.server.HTTPServer(('127.0.0.1',18443),Status)
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.load_cert_chain('/fixtures/cert','/fixtures/key')
app.socket = ctx.wrap_socket(app.socket,server_side=True)
app.serve_forever()
"""


def test(base):
    conf = base / "conf"
    conf.mkdir()
    conf.chmod(0o755)
    for name in ("config.yaml", "policy.hujson"):
        shutil.copy(h.ROOT / "infrastructure/headscale" / name, conf / name)
    gateway.POLICY = conf / "policy.hujson"
    assert gateway.POLICY.read_bytes() == gateway.DEFAULT
    subprocess.run(["openssl", "req", "-x509", "-nodes", "-newkey", "ec",
                    "-pkeyopt", "ec_paramgen_curve:prime256v1", "-days", "1",
                    "-subj", "/CN=" + HOST, "-addext", "subjectAltName=DNS:" + HOST + ",DNS:headscale",
                    "-keyout", "key", "-out", "cert"], cwd=base, check=True)
    (base / 'fixture.py').write_text(FIXTURE)
    # Only for this ephemeral Docker fixture, including rootless engines.
    base.chmod(0o755)
    for name in ('key','cert','fixture.py'):
        (base / name).chmod(0o444)
    overlay = base / "compose.yaml"
    overlay.write_text(f"""
services:
  headscale:
    environment:
      HEADSCALE_SERVER_URL: https://headscale:8080
      HEADSCALE_TLS_CERT_PATH: /fixtures/cert
      HEADSCALE_TLS_KEY_PATH: /fixtures/key
    volumes:
      - {base}:/fixtures:ro
      - {conf}:/etc/headscale:ro
  fixture:
    image: golang:1.26-bookworm
    network_mode: service:headscale
    volumes:
      - {base}:/fixtures:ro
    command: ["python3","/fixtures/fixture.py"]
  node:
    volumes:
      - {base}/cert:/tmp/ca.crt:ro
    environment: &client
      SSL_CERT_FILE: /tmp/ca.crt
      NO_PROXY: headscale
      no_proxy: headscale
  gateway:
    volumes:
      - {base}/cert:/tmp/ca.crt:ro
    environment: *client
    network_mode: {h.PROJECT}_control
""")
    gateway.CONTROL = ["docker", "compose", "-p", h.PROJECT, "-f", "compose.yaml",
                       "-f", "compose.cert.yaml", "-f", "tests/compose.headscale.yaml",
                       "-f", "compose.gateway.yaml", "-f", str(overlay), "--profile", "headscale"]
    gateway.GATEWAY = gateway.CONTROL
    os.environ.update(h.ENV)
    model = json.loads(gateway.run(*gateway.CONTROL,"config","--format","json"))
    assert model["networks"]["control"]["internal"]
    assert not model["services"]["headscale"].get("ports")
    assert model["services"]["gateway"]["network_mode"] == h.PROJECT + "_control"
    try:
        gateway.run(*gateway.CONTROL,"up","--wait","-d","headscale","node","fixture",timeout=180)
        assert gateway.settings() == ("https://headscale:8080", "lab.example.com")
        h.server("users","create","lab")
        key = h.server("auth","keys","create","lab","--preapproved","--expiry","2m")
        h.client("up","--hostname=win10-test","--login-server=https://headscale:8080",
                 "--auth-key=file:/dev/stdin","--accept-dns=false","--timeout=15s",data=key)
        h.client("serve","--bg","--tcp=7443","tcp://127.0.0.1:18443")
        os.environ["SSL_CERT_FILE"] = str(base / "cert")
        gateway.check("win10-test")
        assert gateway.POLICY.read_bytes() == gateway.DEFAULT
        del os.environ["SSL_CERT_FILE"]
        try:
            gateway.check("win10-test")
        except ssl.SSLCertVerificationError:
            print("Untrusted certificate rejected")
        else:
            raise AssertionError("untrusted certificate accepted")
        assert gateway.POLICY.read_bytes() == gateway.DEFAULT
        assert h.server("policy","get").strip() == gateway.DEFAULT.decode().strip()
    finally:
        gateway.run(*gateway.CONTROL,"down","--timeout","3",timeout=45)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        test(Path(tmp))
