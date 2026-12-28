"""French, per-platform release notes. The CLI writes Markdown to stdout."""
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
TAG = re.compile(r"(android|windows)-v([0-9]+\.[0-9]+\.[0-9]+)")
REPO = "https://github.com/weaccess/weremote"


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def changes(tag, changelog=None):
    match = TAG.fullmatch(tag)
    if not match:
        raise ValueError("Invalid release tag")
    if changelog is None:
        changelog = (ROOT / "CHANGELOG.md").read_text(encoding="utf-8")
    headings = re.split(r"^## (.+)$", changelog, flags=re.MULTILINE)
    entries = [v.strip() for k, v in zip(headings[1::2], headings[2::2]) if k == tag]
    if len(entries) > 1:
        raise ValueError("Duplicate changelog entry")
    if entries and entries[0]:
        return entries[0]

    # Don't block distribution when the release editor has not written a summary.
    # Only use changes to the corresponding client, never the other platform.
    channel = match[1]
    tags = git("tag", "--merged", "HEAD", "--sort=-version:refname", "--list",
               channel + "-v*").splitlines()
    prev = next((t for t in tags if TAG.fullmatch(t) and
                 tuple(map(int, t.split("-v")[1].split("."))) < tuple(map(int, match[2].split(".")))), None)
    paths = (["android", "integrations/android"] if channel == "android" else
             ["integrations/tailremote", "cmd/directory/web/windows.json"])
    lines = git("log", "--no-merges", "-12", "--format=%s", prev+"..HEAD" if prev else "HEAD",
                "--", *paths).splitlines()
    if not lines:
        lines = ["Nouvelle compilation du client " + channel.capitalize() + "."]
    return "\n".join("- " + line for line in lines)


def notes(tag, run_id, revision=None):
    if not str(run_id).isdigit():
        raise ValueError("Invalid run id")
    body = changes(tag)
    if tag.startswith("android-"):
        intro = (f"APK signé de WeRemote Assistance pour Android 8 ou ultérieur.\n\n"
                 f"[Guide Android]({REPO}/blob/{tag}/docs/android.md) · "
                 f"[Licences WebRTC et Opus]({REPO}/blob/{tag}/docs/android-licenses.txt)")
    else:
        if not re.fullmatch("[0-9a-f]{40}", revision or ""):
            raise ValueError("Invalid Windows revision")
        intro = f"""**Préversion Windows x64 non signée.** L’EXE et le MSI ne portent pas de signature Authenticode. Windows peut afficher un avertissement. Vérifiez le fichier choisi avec `Get-FileHash -Algorithm SHA256` et comparez le résultat à `WeRemote-SHA256SUMS`.

- **WeRemote.exe** est le client portable.
- **WeRemote-x64.msi** installe le client et le service Windows. Le déverrouillage à distance est désactivé par défaut.
- Les anciens synchroniseurs utilisent encore `TailRemote.exe` et `SHA256SUMS`. Les deux EXE sont identiques.

[Guide Windows]({REPO}/blob/{tag}/docs/windows-service.md) · [Sources du client et licence AGPL-3.0](https://github.com/weaccess/tailremote/tree/{revision}) · [Licences des dépendances]({REPO}/blob/{tag}/cmd/directory/web/THIRD_PARTY_LICENSES.md)"""
    return f"{intro}\n\n## Nouveautés\n\n{body}\n\n[Compilation et essais]({REPO}/actions/runs/{run_id})\n"


if __name__ == "__main__":
    print(notes(*sys.argv[1:]), end="")
