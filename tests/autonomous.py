"""Run after ./autonomous.sh. Stops and restarts only the synthetic agent."""
import json
import os
from pathlib import Path
import shutil

from playwright.sync_api import sync_playwright, expect
from connectivity import compose_link, compose_output, run


def interruption(url):
    with sync_playwright() as pw:
        browser = pw.chromium.launch(
            executable_path=os.getenv("CHROMIUM") or shutil.which("chromium")
        )
        page = browser.new_page()
        page.goto(url)
        expect(page.locator(".label")).to_contain_text("Agent autonome")
        action = page.locator("#action")
        result = page.locator("#result")
        action.click()
        expect(result).to_have_attribute("data-outcome", "ok", timeout=25000)
        try:
            compose_output("stop", "-t", "4", "agent")
            expect(result).to_have_attribute("data-outcome", "error", timeout=13000)
            # If the server quietly substituted its local probe, this would succeed.
            action.click()
            expect(result).to_contain_text("Agent indisponible", timeout=14000)
        finally:
            compose_output("start", "agent")
        action.click()
        expect(result).to_have_attribute("data-outcome", "ok", timeout=25000)
        action.click()
        expect(page.locator("#state")).to_have_text("Terminé")
        print("Agent coupé, absence de repli local et reconnexion vérifiées")
        browser.close()


if __name__ == "__main__":
    os.chdir(Path(__file__).resolve().parents[1])
    os.environ.update(COMPOSE_FILE="compose.autonomous.yaml", COMPOSE_PROJECT_NAME="weremote-autonomous")
    model = json.loads(compose_output("config", "--format", "json"))
    assert set(model["services"]) == {"weremote", "agent"}
    assert model["networks"]["link"]["internal"]
    agent = model["services"]["agent"]
    assert set(agent["networks"]) == {"link"} and not agent.get("ports")
    url, turn = compose_link()
    run(url, turn)
    interruption(url)
