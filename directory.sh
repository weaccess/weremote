#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077
if [ "${1:-}" = init ]; then
  if [ -e .env.directory ]; then echo ".env.directory existe déjà." >&2; exit 1; fi
  if [ "$#" != 2 ]; then echo "Usage: ./directory.sh init nom.dns | pem" >&2; exit 1; fi
  case "$2" in
    pem) tls='DIRECTORY_TLS_DIR=./.secrets/directory' ;;
    ''|*[!a-z0-9.-]*) echo "Nom DNS incorrect." >&2; exit 1 ;;
    *) tls="DIRECTORY_HOST=$2" ;;
  esac
  root=$(openssl rand -hex 32)
  app=$(openssl rand -hex 32)
  set -C
  printf '%s\n' "$tls" "DB_ROOT=$root" "DB_APP=$app" "DIRECTORY_AUTH_KEY=$(openssl rand -hex 32)" >.env.directory
  cat infrastructure/directory.env.example >>.env.directory
  exit
fi
[ -f .env.directory ] || { echo "Lancer ./directory.sh init au préalable." >&2; exit 1; }
compose(){
  # Apply overrides after the base file.
  if grep -q '^DIRECTORY_ANDROID_SHA256=.' .env.directory; then set -- -f compose.directory.android.yaml "$@"; fi
  if grep -q '^DIRECTORY_DB_HOST=' .env.directory; then set -- -f compose.directory.external-db.yaml "$@"; fi
  if grep -q '^DIRECTORY_TLS_DIR=' .env.directory; then set -- -f compose.directory.pem.yaml "$@"; fi
  if [ -n "${WEREMOTE_BUILD_CA:-}" ]; then set -- -f compose.ca.yaml "$@"; fi
  docker compose --env-file .env.directory -f compose.directory.yaml "$@"
}
case "${1:-}" in
  start)
    # Stop before Compose replaces the running controller if a new APK is missing.
    if grep -q '^DIRECTORY_ANDROID_CERT_SHA256=.' .env.directory; then
      python3 integrations/android/receive_release.py --check || {
        echo "Vérifier l’APK signé avant de redémarrer. Voir docs/android.md." >&2
        exit 1
      }
    fi
    # Migrate existing pilots once. Never regenerate a configured key.
    if ! grep -q '^DIRECTORY_AUTH_KEY=' .env.directory; then
      key=$(openssl rand -hex 32)
      printf '\nDIRECTORY_AUTH_KEY=%s\n' "$key" >>.env.directory
    fi
    compose up -d --wait --build ;;
  guests)
    case "${2:-status}" in
      status)
        compose config --format json | python3 infrastructure/directory_guests.py status
        id=$(compose ps -q weremote)
        if [ -n "$id" ]; then
          docker inspect --format '{{json .Config.Env}}' "$id" | python3 infrastructure/directory_guests.py live
        else
          echo "Aucun contrôleur en cours d’exécution."
        fi ;;
      enable|downloads|disable)
        compose config --format json | python3 infrastructure/directory_guests.py "$2" ;;
      *) echo "Usage: ./directory.sh guests status|enable|downloads|disable" >&2; exit 1 ;;
    esac ;;
  stop) compose down ;;
  status) compose ps ;;
  *) echo "Usage: ./directory.sh init nom.dns|pem | start | status | stop | guests [status|enable|downloads|disable]" >&2; exit 1 ;;
esac
