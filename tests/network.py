"""Isolated test of the synthetic agent, with a silent WSS outage and no UDP path."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

from playwright.sync_api import expect, sync_playwright
from connectivity import compose_link, compose_output


def run_command(*args, **kwargs):
    subprocess.run(args, check=True, **kwargs)


def check_report(page, directory):
    with page.expect_download() as downloaded:
        page.locator("#export").click()
    dest = directory / "report.json"
    downloaded.value.save_as(dest)
    data = json.loads(dest.read_bytes())
    assert set(data) == {"tests"}
    assert [entry["outcome"] for entry in data["tests"]] == ["interrupted", "validated"]
    for entry in data["tests"]:
        assert set(entry) == {"outcome", "transport", "codec", "durationMs", "validatedMs",
                              "frames", "videoKbps", "iceRttMs", "channels", "pong", "dtls", "turnTcp"}
        assert entry["transport"] == "WSS" and entry["codec"] in ("H264", "H265")
        assert entry["pong"] and entry["frames"] >= 10 and entry["validatedMs"] > 0
        assert all(type(v) in (int, bool, type(None)) for k, v in entry.items()
                   if k not in ("outcome", "transport", "codec"))
    last = data["tests"][-1]
    assert last["channels"] == 2 and last["turnTcp"] and last["dtls"] and last["videoKbps"] > 0
    print(f'Bilan vérifié · {last["codec"]} · {last["videoKbps"]} kbit/s · validation en {last["validatedMs"]} ms')


def exercise(directory):
    model = json.loads(compose_output("config", "--format", "json"))
    services = model["services"]
    assert model["networks"]["link"]["internal"]
    assert set(services["agent"]["networks"]) == {"link"}
    assert set(services["weremote"]["networks"]) == {"default"}
    assert set(services["netpath"]["networks"]) == {"link", "default"}
    assert not any(services[name].get("ports") for name in ("agent", "netpath"))
    assert services["agent"]["environment"]["WEREMOTE_HUB"] == "wss://netpath:443"
    agent = compose_output("ps", "-q", "agent")
    assert agent
    test_browser(directory)
    assert agent == compose_output("ps", "--status", "running", "-q", "agent")


def test_browser(directory):
    url, _ = compose_link()
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM") or shutil.which("chromium"))
        page = browser.new_page()
        page.goto(url)
        ready = page.locator("#availability")
        action = page.locator("#action")
        result = page.locator("#result")
        expect(ready).to_have_text("Agent prêt", timeout=25000)
        for cycle, phase in enumerate(("au repos", "pendant la vidéo"), 1):
            if cycle == 2:
                action.click()
                expect(result).to_have_attribute("data-outcome", "ok", timeout=25000)
                # Cross one full ping period under load.
                page.wait_for_timeout(5500)
                expect(page.locator("#state")).to_have_text("Connecté")
            start = time.monotonic()
            flag = directory / "offline"
            flag.touch()
            if cycle == 2:
                expect(result).to_have_attribute("data-outcome", "error", timeout=15000)
            expect(ready).to_have_text("En attente de l’agent", timeout=16000)
            while True:
                logs = compose_output("logs", "--no-color", "netpath")
                assert "disconnect timeout" not in logs
                if all(logs.count(side + " disconnected independently") >= cycle
                       for side in ("agent", "hub")):
                    break
                assert time.monotonic() - start < 17, "détection de coupure trop lente"
                page.wait_for_timeout(300)
            restore = time.monotonic()
            flag.unlink()
            expect(ready).to_have_text("Agent prêt", timeout=25000)
            print(f"Coupure {phase} détectée en {restore-start:.1f} s · agent prêt en {time.monotonic()-restore:.1f} s")
        # A recovered agent must wait for an explicit new session.
        expect(page.locator("#state")).to_have_text("Interrompu")
        action.click()
        expect(result).to_have_attribute("data-outcome", "ok", timeout=25000)
        expect(page.locator("#rate")).to_contain_text("kbit/s")
        action.click()
        expect(page.locator("#state")).to_have_text("Terminé")
        check_report(page, directory)
        browser.close()


def main():
    os.chdir(Path(__file__).resolve().parents[1])
    Path(".build").mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=".build", prefix="net-") as tmp:
        path = Path(tmp).resolve()
        path.chmod(0o755)
        os.environ.update(COMPOSE_FILE="compose.autonomous.yaml:tests/compose.network.yaml",
                          COMPOSE_PROJECT_NAME="weremote-" + path.name, COMPOSE_DISABLE_ENV_FILE="1",
                          WEREMOTE_SIMULATION=str(path),
                          WEREMOTE_HTTP_PORT="38787", WEREMOTE_TURN_PORT="33478")
        run_command("go", "build", "-o", str(path / "netpath"), "./tests/netpath",
                    env=dict(os.environ, CGO_ENABLED="0", GOOS="linux"))
        (path / "netpath").chmod(0o755)
        cmd = ["docker", "build", "-t", "weremote-network:local"]
        if os.getenv("WEREMOTE_BUILD_CA"):
            cmd.extend(["--secret", "id=build_ca,src=" + os.environ["WEREMOTE_BUILD_CA"]])
        run_command(*cmd, ".")
        try:
            run_command("docker", "compose", "up", "--no-build", "-d", "--wait", "--wait-timeout", "60")
            exercise(path)
        finally:
            run_command("docker", "compose", "down", "--timeout", "4")


if __name__ == "__main__":
    main()
