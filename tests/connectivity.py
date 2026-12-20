"""Loopback smoke test. Never log the bootstrap URL, SDP or TURN credentials."""
import os
import shutil
import socket
import subprocess
from pathlib import Path

from playwright.sync_api import sync_playwright, expect


def run(url):
    with sync_playwright() as pw:
        browser = pw.chromium.launch(
            executable_path=os.getenv("CHROMIUM") or shutil.which("chromium")
        )
        page = browser.new_page()
        errors = []
        page.on("pageerror", lambda e: errors.append(type(e).__name__))
        page.goto(url)
        assert "#" not in page.url
        page.locator("#theme").click()
        other = browser.new_page()
        other.goto(url)
        runs = int(os.getenv("RUNS", "2"))
        assert runs > 0
        for i in range(runs):
            page.locator("#action").click()
            result = page.locator("#result")
            try:
                expect(result).to_have_attribute("data-outcome", "ok", timeout=16000)
            except AssertionError:
                print(result.inner_text(), page.locator("dl").inner_text(), errors)
                raise
            assert page.locator("#relay").inner_text() == "TCP → UDP"
            assert page.locator("#codec").inner_text() == "H264"
            assert page.locator("#channels").inner_text() == "2 / 2"
            assert page.locator("#ping").inner_text() == "Reçue"
            assert int(page.locator("#frames").inner_text()) >= 10
            assert page.locator("video").evaluate("v => v.videoWidth") == 640
            if i == 0:
                other.locator("#action").click()
                expect(other.locator("#result")).to_contain_text("déjà ouverte")
                expect(page.locator("#state")).to_have_text("Connecté")
            page.locator("#action").click()
            expect(page.locator("#state")).to_have_text("Terminé")
            print(f"Session {i+1} OK · TURN/TCP → UDP · H264 · DTLS · ping/pong")
        if os.getenv("CHECK_EXPIRY") == "1":
            # Leave the first tab open without running its JS expiration logic.
            with page.expect_response(lambda r: r.status == 201) as opening:
                page.locator("#action").click()
            grant = opening.value.json()
            expect(page.locator("#state")).to_have_text("Connecté", timeout=16000)
            # Pause the viewer so that only the server can expire the session.
            cdp = page.context.new_cdp_session(page)
            cdp.send("Emulation.setScriptExecutionDisabled", {"value": True})
            other.wait_for_timeout(62000)
            addr = grant["ice"]["urls"].split("?")[0].split(":")
            with socket.socket() as sock:
                sock.settimeout(1)
                assert sock.connect_ex((addr[1], int(addr[2]))) != 0
            other.locator("#action").click()
            expect(other.locator("#state")).to_have_text("Connecté", timeout=16000)
            other.locator("#action").click()
            expect(other.locator("#state")).to_have_text("Terminé")
            print("Expiration côté serveur et nouvelle réservation OK")
        assert not errors, errors
        browser.close()


if __name__ == "__main__":
    exe = Path(__file__).resolve().parents[1] / ".build" / "weremote"
    with subprocess.Popen([exe], stdout=subprocess.PIPE, text=True) as server:
        try:
            server.stdout.readline()
            private_url = server.stdout.readline().strip()
            assert private_url.startswith("http://127.0.0.1:")
            run(private_url)
        finally:
            server.terminate()
            server.wait(timeout=8)
