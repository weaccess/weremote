#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077
# The private parent stays 0700. Each unprivileged container sees only its
# own read-only subdirectory. Do not copy the other peer's private key.
if [ ! -e .autonomous ]; then
    tmp=$(mktemp -d .autonomous-XXXXXXXX)
    for role in hub agent; do
        usage=clientAuth
        if [ "$role" = hub ]; then usage=serverAuth; fi
        mkdir "$tmp/$role"
        openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 \
            -nodes -days 30 -subj "/CN=$role.weremote.test" \
            -addext "subjectAltName=DNS:$role.weremote.test" \
            -addext 'basicConstraints=critical,CA:FALSE' \
            -addext "extendedKeyUsage=$usage" \
            -keyout "$tmp/$role/identity.key" -out "$tmp/$role/identity.crt"
    done
    cp "$tmp/hub/identity.crt" "$tmp/agent/peer.crt"
    cp "$tmp/agent/identity.crt" "$tmp/hub/peer.crt"
    chmod 755 "$tmp"/hub "$tmp"/agent
    chmod 444 "$tmp"/*/*
    mv -T "$tmp" .autonomous
fi
for role in hub agent; do
    openssl x509 -in ".autonomous/$role/identity.crt" -noout -checkend 60 >/dev/null
    test -s ".autonomous/$role/identity.key"
    test -s ".autonomous/$role/peer.crt"
done
case "${1:-}" in
    --network-test) exec python3 tests/network.py ;;
    "") ;;
    *) echo "Usage ./autonomous.sh [--network-test]" >&2; exit 2 ;;
esac
set -- -p weremote-autonomous -f compose.autonomous.yaml
if [ -n "${WEREMOTE_BUILD_CA:-}" ]; then set -- "$@" -f compose.ca.yaml; fi
docker compose "$@" build weremote
docker compose "$@" up --no-build -d --wait --wait-timeout 60
printf '\nLien privé du prototype autonome\n'
docker compose "$@" exec -T weremote cat /run/weremote/url
