#!/usr/bin/env bash
# Back up a running Kinkit: the Postgres database and the data folder (receipt and chore photos).
#
#   scripts/backup.sh [destination]        # default ./backups
#   DB_CONTAINER=tatadana-postgres APP_CONTAINER=tatadana scripts/backup.sh ~/apps/backups/kinkit-nightly/tatadana
# Use one destination folder per stack: file names don't say which stack they came from.
#
# Backups older than KEEP_DAYS (default 14) are deleted. Copy the folder off this
# machine too, and keep .env somewhere safe: it is not part of the backup.
# Cron, nightly at 02:30:  30 2 * * * /path/to/kinkit/scripts/backup.sh /path/to/backups
set -euo pipefail
umask 077

DEST="${1:-./backups}"
DB_CONTAINER="${DB_CONTAINER:-kinkit-postgres}"
APP_CONTAINER="${APP_CONTAINER:-kinkit}"
KEEP_DAYS="${KEEP_DAYS:-14}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"

mkdir -p "$DEST"
chmod 700 "$DEST"
db="$DEST/kinkit-db-$STAMP.dump"
data="$DEST/kinkit-data-$STAMP.tar.gz"
trap 'rm -f "$db.tmp" "$data.tmp"' EXIT

docker exec "$DB_CONTAINER" sh -c 'pg_dump -U "${POSTGRES_USER:-kinkit}" -Fc "${POSTGRES_DB:-kinkit}"' >"$db.tmp"
# a truncated dump fails to list
docker exec -i "$DB_CONTAINER" pg_restore --list <"$db.tmp" >/dev/null
docker exec "$APP_CONTAINER" tar -C /app/data -czf - . >"$data.tmp"
tar -tzf "$data.tmp" >/dev/null
mv "$db.tmp" "$db"
mv "$data.tmp" "$data"

find "$DEST" -maxdepth 1 \( -name 'kinkit-db-*.dump' -o -name 'kinkit-data-*.tar.gz' \) -mtime +"$KEEP_DAYS" -delete
echo "$db"
echo "$data"
