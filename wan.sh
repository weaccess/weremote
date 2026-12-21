#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077

compose() {
    docker compose --env-file /dev/null -p weremote-wan -f compose.wan.yaml "$@"
}
build() {
    if [ -n "${WEREMOTE_BUILD_CA:-}" ]; then
        set -- --secret "id=build_ca,src=$WEREMOTE_BUILD_CA" "$@"
    fi
    docker build "$@" .
}
prepare() {
    mkdir -p .wan
    chmod 700 .wan
    if [ ! -d .wan/hub ]; then
        tmp=$(mktemp -d .wan/server-XXXXXXXX)
        openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 \
            -nodes -days 30 -subj '/CN=hub.weremote.test' \
            -addext 'subjectAltName=DNS:hub.weremote.test' \
            -addext 'basicConstraints=critical,CA:FALSE' \
            -addext 'extendedKeyUsage=serverAuth' \
            -keyout "$tmp/identity.key" -out "$tmp/identity.crt"
        chmod 755 "$tmp"
        chmod 444 "$tmp"/identity.*
        mv -T "$tmp" .wan/hub
    fi
    openssl x509 -in .wan/hub/identity.crt -noout -checkend 600
    build -t weremote-wan:local
    output=$(mktemp -d .wan/package-XXXXXXXX)
    build --target windows --output "type=local,dest=$output"
    # Allowlist the release files. Neither private keys nor a previous
    # pairing belong in a downloadable package.
    python3 - "$output" <<'PY'
from pathlib import Path
import shutil
import sys
import zipfile

src = Path(sys.argv[1])
with zipfile.ZipFile(".wan/WeRemote-Mire.tmp", "w", zipfile.ZIP_DEFLATED) as archive:
    for name in ("WeRemote-Mire.exe", "probe.exe", "TAILREMOTE-LICENSE.txt", "OPENSSL-LICENSE.txt"):
        archive.write(src / name, name)
    for codec in ("h264", "h265"):
        for i in range(30):
            name = f"pattern/{i:02}.{codec}"
            archive.write(src / name, name)
    archive.write(".wan/hub/identity.crt", "peer.crt")
Path(".wan/WeRemote-Mire.tmp").replace(".wan/WeRemote-Mire.zip")
# Only the fresh mktemp directory used for this export.
shutil.rmtree(src, ignore_errors=True)
PY
    sha256sum .wan/WeRemote-Mire.zip
    echo "Paquet disponible par SCP. Aucun port ouvert par la préparation."
}
start() {
    if [ ! -s .wan/agent.crt ]; then
        echo "Déposer le certificat public du poste dans .wan/agent.crt avant de démarrer." >&2
        exit 1
    fi
    openssl x509 -in .wan/hub/identity.crt -noout -checkend 60
    # Canonicalize exactly one self-signed client leaf. Never trust a CA
    # or copy additional PEM blocks from the incoming file.
    tmp=$(mktemp .wan/client-XXXXXXXX)
    openssl x509 -in .wan/agent.crt -out "$tmp"
    openssl verify -check_ss_sig -purpose sslclient -trusted "$tmp" "$tmp"
    openssl x509 -in "$tmp" -noout -ext basicConstraints | grep -q 'CA:FALSE'
    openssl x509 -in "$tmp" -noout -ext extendedKeyUsage | grep -q 'TLS Web Client Authentication'
    openssl x509 -in "$tmp" -noout -sha256 -fingerprint -checkend 60
    chmod 444 "$tmp"
    mv -f "$tmp" .wan/hub/peer.crt
    if ! compose up -d --no-build --force-recreate --wait --wait-timeout 60; then
        echo "Échec du démarrage. Contrôler les ports (Headscale peut occuper le 443) et les certificats." >&2
        exit 1
    fi
    echo "Lien privé pour le navigateur, à utiliser via les deux redirections SSH"
    compose exec -T weremote cat /run/weremote/url
}
case "${1:-}" in
    prepare) prepare ;;
    start) start ;;
    link) compose exec -T weremote cat /run/weremote/url ;;
    status) compose ps ;;
    stop) compose down ;;
    *) echo "Usage ./wan.sh prepare|start|status|link|stop" >&2; exit 2 ;;
esac
