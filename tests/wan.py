"""Check the running loopback WAN pilot with an external foreground agent."""
import json
import os
from pathlib import Path
import shutil
import socket
import ssl
import zipfile

from playwright.sync_api import expect, sync_playwright

from connectivity import compose_link, compose_output, run


def check_package():
    with zipfile.ZipFile(".wan/WeRemote-Mire.zip") as archive:
        files = archive.namelist()
        expected = {"WeRemote-Mire.exe", "probe.exe", "peer.crt",
                    "TAILREMOTE-LICENSE.txt", "OPENSSL-LICENSE.txt"}
        expected.update(f"pattern/{i:02}.{codec}" for i in range(30)
                        for codec in ("h264", "h265"))
        assert set(files) == expected and len(files) == len(expected)
        assert archive.read("peer.crt") == Path(".wan/hub/identity.crt").read_bytes()
        for exe in ("WeRemote-Mire.exe", "probe.exe"):
            assert archive.read(exe).startswith(b"MZ")


def reject_anonymous(port):
    context = ssl.create_default_context(cafile=".wan/hub/identity.crt")
    context.minimum_version = ssl.TLSVersion.TLSv1_3
    with socket.create_connection(("127.0.0.1", port), timeout=5) as conn:
        try:
            with context.wrap_socket(conn, server_hostname="hub.weremote.test") as tls:
                # The TLS 1.3 client may see the alert only on first read.
                tls.sendall(b"GET /v1/mire HTTP/1.1\r\nHost: hub.weremote.test\r\n\r\n")
                tls.recv(1)
        except ssl.SSLError as exc:
            if exc.reason == "TLSV13_ALERT_CERTIFICATE_REQUIRED":
                print("Connexion sans certificat refusée par le serveur")
                return
            raise
    raise AssertionError("missing TLS certificate alert")


def check_late_close(url):
    # Reproduce the race between WebRTC shutdown and the console's DELETE.
    # Release the session on the server before forwarding that same DELETE.
    def release_first(route):
        if route.request.method == "DELETE":
            response = route.fetch()
            assert response.status in (204, 404)
        route.continue_()

    with sync_playwright() as pw:
        browser = pw.chromium.launch(
            executable_path=os.getenv("CHROMIUM") or shutil.which("chromium")
        )
        page = browser.new_page()
        page.route("**/api/session", release_first)
        page.goto(url)
        action = page.locator("#action")
        action.click()
        expect(page.locator("#result")).to_have_attribute("data-outcome", "ok", timeout=25000)
        with page.expect_response(lambda r: r.request.method == "DELETE") as closing:
            action.click()
        assert closing.value.status == 404
        expect(page.locator("#state")).to_have_text("Terminé")
        print("Fermeture d’une session déjà libérée OK")
        browser.close()


if __name__ == "__main__":
    os.chdir(Path(__file__).resolve().parents[1])
    os.environ.update(COMPOSE_FILE="compose.wan.yaml", COMPOSE_PROJECT_NAME="weremote-wan")
    config = json.loads(compose_output("config", "--format", "json"))
    assert set(config["services"]) == {"weremote"}
    endpoint = compose_output("port", "weremote", "8443")
    assert endpoint.startswith("127.0.0.1:"), "Use WEREMOTE_WAN_BIND=127.0.0.1 ./wan.sh start"
    check_package()
    reject_anonymous(int(endpoint.split(":")[1]))
    url, turn = compose_link()
    check_late_close(url)
    run(url, turn)
