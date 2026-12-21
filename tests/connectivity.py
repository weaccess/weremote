"""Loopback smoke test. Never log the bootstrap URL, SDP or TURN credentials."""
import argparse
import os
import shutil
import socket
import subprocess
from pathlib import Path

from playwright.sync_api import sync_playwright, expect


def compose_output(*args):
    return subprocess.check_output(["docker", "compose", *args], text=True).strip()


def compose_link():
    link = compose_output("exec", "-T", "weremote", "cat", "/run/weremote/url")
    host = compose_output("port", "weremote", "8080")
    turn = compose_output("port", "weremote", "3478")
    assert host.startswith("127.0.0.1:") and turn.startswith("127.0.0.1:")
    assert link.startswith(f"http://{host}/#")
    secret = link.split("#", 1)[1]
    assert secret and secret not in compose_output("logs", "--no-color", "weremote")
    return link, f"turn:{turn}?transport=tcp"


def check_codec_preferences(page):
    # Exercise both paths even on machines without a WebRTC HEVC decoder.
    choices = page.evaluate("""async () => {
        const {videoPreferences} = await import('/video.js');
        const avc = {mimeType: 'video/H264'};
        const main = {mimeType: 'video/H265', sdpFmtpLine: 'profile-id=1;level-id=63;tx-mode=SRST'};
        const main10 = {...main, sdpFmtpLine: 'profile-id=2'};
        const small = {...main, sdpFmtpLine: 'profile-id=1;level-id=60'};
        const codecs = [avc, main10, small, main];
        const describe = ({preferred, canRetry, codecs}) =>
            [preferred, canRetry, codecs.map(c => c.mimeType)];
        return [
            describe(videoPreferences(codecs)),
            describe(videoPreferences(codecs, true)),
            describe(videoPreferences([avc, main10, small])),
            describe(videoPreferences([main])),
        ];
    }""")
    assert choices == [
        ["H265", True, ["video/H265", "video/H264"]],
        ["H264", False, ["video/H264"]],
        ["H264", False, ["video/H264"]],
        ["H265", False, ["video/H265"]],
    ], choices


def run(url, expected_turn=None):
    with sync_playwright() as pw:
        browser = pw.chromium.launch(
            executable_path=os.getenv("CHROMIUM") or shutil.which("chromium")
        )
        page = browser.new_page()
        errors = []
        page.on("pageerror", lambda e: errors.append(type(e).__name__))
        page.goto(url)
        assert "#" not in page.url
        check_codec_preferences(page)
        page.locator("#theme").click()
        other = browser.new_page()
        other.goto(url)
        runs = int(os.getenv("RUNS", "2"))
        assert runs > 0
        for i in range(runs):
            with page.expect_response(lambda r: r.request.method == "POST") as opening:
                page.locator("#action").click()
            assert opening.value.status == 201
            if expected_turn:
                assert opening.value.json()["ice"]["urls"] == expected_turn
            result = page.locator("#result")
            try:
                expect(result).to_have_attribute("data-outcome", "ok", timeout=26000)
            except AssertionError:
                print(result.inner_text(), page.locator("dl").inner_text(), errors)
                raise
            assert page.locator("#relay").inner_text() == "TCP → UDP"
            codec = page.locator("#codec").inner_text()
            assert codec in {"H264", "H265"}
            if os.getenv("EXPECT_CODEC"):
                assert codec == os.environ["EXPECT_CODEC"], codec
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
            print(f"Session {i+1} OK · TURN/TCP → UDP · {codec} · DTLS · ping/pong")
        if os.getenv("CHECK_EXPIRY") == "1":
            # Leave the first tab open without running its JS expiration logic.
            with page.expect_response(lambda r: r.status == 201) as opening:
                page.locator("#action").click()
            grant = opening.value.json()
            expect(page.locator("#state")).to_have_text("Connecté", timeout=26000)
            # Pause the viewer so that only the server can expire the session.
            cdp = page.context.new_cdp_session(page)
            cdp.send("Emulation.setScriptExecutionDisabled", {"value": True})
            other.wait_for_timeout(62000)
            addr = grant["ice"]["urls"].split("?")[0].split(":")
            with socket.socket() as sock:
                sock.settimeout(1)
                # A Docker port proxy may accept TCP then immediately close.
                if sock.connect_ex((addr[1], int(addr[2]))) == 0:
                    try:
                        assert sock.recv(1) == b""
                    except ConnectionResetError:
                        pass
            other.locator("#action").click()
            expect(other.locator("#state")).to_have_text("Connecté", timeout=26000)
            other.locator("#action").click()
            expect(other.locator("#state")).to_have_text("Terminé")
            print("Expiration côté serveur et nouvelle réservation OK")
        assert not errors, errors
        browser.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--compose", action="store_true", help="test the running Compose service")
    if parser.parse_args().compose:
        run(*compose_link())
        raise SystemExit(0)

    exe = Path(os.environ.get("WEREMOTE_TEST_BUILD", Path(__file__).resolve().parents[1] / ".build")) / "weremote"
    with subprocess.Popen([exe], stdout=subprocess.PIPE, text=True) as server:
        try:
            server.stdout.readline()
            private_url = server.stdout.readline().strip()
            assert private_url.startswith("http://127.0.0.1:")
            run(private_url)
        finally:
            server.terminate()
            server.wait(timeout=8)
