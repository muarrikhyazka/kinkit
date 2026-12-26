#!/bin/sh
# Volumes created by older (root) images are root-owned: hand them over, then drop privileges.
set -e
if [ "$(id -u)" = 0 ]; then
  chown -R kinkit:kinkit "${DATA_DIR:-/app/data}"
  exec su-exec kinkit "$@"
fi
exec "$@"
