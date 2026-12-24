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
windows_sync(){ [ "${DIRECTORY_WINDOWS_AUTO:-}" = preview ] || grep -qx 'DIRECTORY_WINDOWS_AUTO=preview' .env.directory; }
android_sync(){ [ -n "${DIRECTORY_ANDROID_AUTO_CERT:-}" ] || grep -q '^DIRECTORY_ANDROID_AUTO_CERT=.' .env.directory; }
sync_enabled(){ windows_sync || android_sync; }
compose(){
  # Apply overrides after the base file.
  if windows_sync; then
    set -- -f compose.directory.windows-sync.yaml "$@"
  fi
  if [ -n "${DIRECTORY_FIREBASE_DIR:-}" ] || grep -q '^DIRECTORY_FIREBASE_DIR=.' .env.directory; then
    set -- -f compose.directory.firebase.yaml "$@"
  fi
  if android_sync; then
    set -- -f compose.directory.android-sync.yaml "$@"
  elif grep -q '^DIRECTORY_ANDROID_SHA256=.' .env.directory; then
    set -- -f compose.directory.android.yaml "$@"
  fi
  if sync_enabled; then
    if [ -n "${WEREMOTE_BUILD_CA:-}" ]; then set -- -f compose.sync-ca.yaml "$@"; fi
    set -- -f compose.directory.sync.yaml "$@"
  fi
  if grep -q '^DIRECTORY_DB_HOST=' .env.directory; then set -- -f compose.directory.external-db.yaml "$@"; fi
  if grep -q '^DIRECTORY_TLS_DIR=' .env.directory; then set -- -f compose.directory.pem.yaml "$@"; fi
  if [ -n "${WEREMOTE_BUILD_CA:-}" ]; then set -- -f compose.ca.yaml "$@"; fi
  docker compose --env-file .env.directory -f compose.directory.yaml "$@"
}
# Compose keeps removed services as orphans. Retire only the old publishers
# of this project, never unrelated services or their persistent volumes.
retire_old_sync(){
  containers=$(compose ps --all --orphans --format '{{.Service}} {{.ID}}')
  old=$(printf '%s\n' "$containers" | awk '$1 == "android-sync" || $1 == "windows-sync" {print $2}')
  [ -n "$old" ] || return 0
  if [ "$1" = start ] && sync_enabled; then compose build sync; fi
  for id in $old; do
    docker stop "$id" >/dev/null
    docker rm "$id" >/dev/null
  done
}
if [ "${1:-}" = windows-enable ]; then
  if grep -qx 'DIRECTORY_WINDOWS_AUTO=preview' .env.directory; then
    echo "Synchronisation Windows déjà configurée. Vérifier avec ./directory.sh windows-status."
    exit 0
  fi
  echo "Activation des préversions Windows non signées. Vérification des deux fichiers GitHub…"
  export DIRECTORY_WINDOWS_AUTO=preview
  if ! compose run --rm --no-deps --build sync windows-fetch; then
    echo "Activation interrompue, configuration et contrôleur inchangés." >&2
    exit 1
  fi
  printf '\nDIRECTORY_WINDOWS_AUTO=preview\n' >>.env.directory
  set -- start
fi
if [ "${1:-}" = windows-disable ]; then
  if ! grep -qx 'DIRECTORY_WINDOWS_AUTO=preview' .env.directory; then exit 0; fi
  if ! android_sync; then compose rm --stop --force sync; fi
  sed -i '/^DIRECTORY_WINDOWS_AUTO=preview$/d' .env.directory
  unset DIRECTORY_WINDOWS_AUTO
  set -- start
fi
if [ "${1:-}" = android-enable ]; then
  pin="${2:-}"
  if [ "${#pin}" -ne 64 ] || ! printf '%s' "$pin" | grep -Eq '^[0-9a-f]{64}$'; then
    echo "Usage: ./directory.sh android-enable <sha256 du certificat en minuscules>" >&2
    exit 1
  fi
  if ! grep -q '^DIRECTORY_HOST=.' .env.directory || ! grep -q '^DIRECTORY_ORIGIN=https://' .env.directory ||
     ! grep -q '^DIRECTORY_RELAY_HOST=.' .env.directory; then
    echo "Configurer les noms DNS de la console HTTPS, du relais et de l’annuaire sur le port partagé." >&2
    exit 1
  fi
  if grep -E '^DIRECTORY_ANDROID_(AUTO_CERT|CERT_SHA256)=.' .env.directory | grep -qv "=$pin$"; then
    echo "Le certificat diffère de la configuration existante. Activation refusée." >&2
    exit 1
  fi
  export DIRECTORY_ANDROID_AUTO_CERT="$pin"
  if ! grep -q '^DIRECTORY_ANDROID_AUTO_CERT=.' .env.directory; then
    # Check only the new channel, without restarting a running synchronizer.
    if ! compose run --rm --no-deps --build sync android-fetch; then
      echo "Activation interrompue avant le redéploiement de la console." >&2
      exit 1
    fi
    printf '\nDIRECTORY_ANDROID_AUTO_CERT=%s\n' "$pin" >>.env.directory
  fi
  set -- start
fi
case "${1:-}" in
  start)
    # Keep backup settings on the host. Never source the operator file as shell code.
    if [ -f .env.ops ]; then
      if ! OPS_ALERT_EMAIL=$(python3 infrastructure/operations.py signup-recipient); then
        echo "Alertes d’inscription désactivées. Vérifier .env.ops et Python 3." >&2
        OPS_ALERT_EMAIL=
      fi
      export OPS_ALERT_EMAIL
    fi
    # Stop before Compose replaces the running controller if a new APK is missing.
    if grep -q '^DIRECTORY_ANDROID_CERT_SHA256=.' .env.directory && ! grep -q '^DIRECTORY_ANDROID_AUTO_CERT=.' .env.directory; then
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
    retire_old_sync start
    compose up -d --wait --build ;;
  stop) retire_old_sync stop; compose down ;;
  status) compose ps ;;
  signup-status) compose exec -T weremote /directory signup-status ;;
  audit|monitor|dashboard|watch|alert-test|backup|restore-test)
    compose config --format json | python3 infrastructure/operations.py "$@" ;;
  sync-status|android-status|windows-status)
    if ! sync_enabled; then
      echo "Synchronisation automatique désactivée."
    elif [ "$1" = android-status ] && ! android_sync; then
      echo "Synchronisation Android désactivée."
    elif [ "$1" = windows-status ] && ! windows_sync; then
      echo "Windows · fichiers intégrés à la console, synchronisation désactivée."
    else
      compose ps sync
      case "$1" in
        android-status) filter=Android ;;
        windows-status) filter=Windows ;;
        sync-status) filter='Android|Windows' ;;
      esac
      compose logs --tail 40 sync | awk -v filter="$filter" '$0 ~ filter'
    fi ;;
  firebase-check) compose run --rm --no-deps --build weremote firebase-check ;;
  *) echo "Usage: ./directory.sh init nom.dns|pem | start | status | signup-status | stop | sync-status | android-enable sha256 | android-status | windows-enable | windows-status | windows-disable | firebase-check | audit | monitor | dashboard | watch | alert-test | backup | restore-test" >&2; exit 1 ;;
esac
