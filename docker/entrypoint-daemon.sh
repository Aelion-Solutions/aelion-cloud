#!/bin/sh
# Auto-register on first start when AELION_TOKEN is set, then run aelion-daemon.
set -e

DATA_ROOT="${AELION_DATA_DIR:-/app/data}"
CREDS="${DATA_ROOT}/daemon/daemon-credentials.ae"
PANEL="${AELION_PANEL_URL:-http://localhost:80}"

if [ "$#" -eq 0 ]; then
  set -- aelion-daemon
fi

# Pass through daemonctl, shell, or other one-off commands.
if [ "$1" != "aelion-daemon" ]; then
  exec "$@"
fi

if [ ! -f "$CREDS" ]; then
  if [ -z "${AELION_TOKEN:-}" ]; then
    echo "[entrypoint] Not registered and AELION_TOKEN is unset." >&2
    echo "[entrypoint] Create a node in the panel, then either:" >&2
    echo "[entrypoint]   - set AELION_TOKEN and restart the container" >&2
    echo "[entrypoint]   - docker compose run --rm daemon daemonctl register --token <token> --panel-url <url>" >&2
    exit 1
  fi
  echo "[entrypoint] Registering with ${PANEL} ..."
  daemonctl register --token "$AELION_TOKEN" --panel-url "$PANEL" --force
fi

exec aelion-daemon
