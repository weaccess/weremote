#!/bin/sh
set -eu
cd "$(dirname "$0")"

case "$*" in
    '') set -- -f compose.yaml ;;
    --headscale) set -- -f compose.yaml --profile headscale ;;
    --cert) set -- -f compose.yaml -f compose.cert.yaml --profile headscale ;;
    *) echo "Usage: ./start.sh [--headscale|--cert]" >&2; exit 2 ;;
esac
if [ -n "${WEREMOTE_BUILD_CA:-}" ]; then
    set -- "$@" -f compose.ca.yaml
fi
docker compose "$@" up --build -d --wait --wait-timeout 60
printf '\nLien privé WeRemote à ouvrir dans Chromium sur ce poste\n'
docker compose exec -T weremote cat /run/weremote/url
