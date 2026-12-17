#!/bin/sh
set -eu

DATA_DIR="${ROBIN_DATA_DIR:-/var/data}"
HOST="${ROBIN_HOST:-0.0.0.0}"
# Render injects PORT at runtime. ROBIN_PORT is a local fallback only.
PORT="${PORT:-${ROBIN_PORT:-8787}}"

case "$PORT" in
  ''|*[!0-9]*)
    echo "Invalid listening port: $PORT" >&2
    exit 1
    ;;
esac

mkdir -p "$DATA_DIR"
# Render mounts persistent disks at runtime; ensure the unprivileged app user
# can read/write the state directory after each mount/redeploy.
chown -R robin:robin "$DATA_DIR"

exec su-exec robin /usr/local/bin/robin2api serve \
  --host "$HOST" \
  --port "$PORT" \
  --data-dir "$DATA_DIR"
