#!/usr/bin/env bash
# Restore a backup made by scripts/backup.sh. This REPLACES the current database.
#
#   scripts/restore.sh backups/kinkit-db-<stamp>.dump [backups/kinkit-data-<stamp>.tar.gz] --yes
#
# Stop the app and the bots first so nothing writes during the restore:
#   docker compose stop app telegram-bot discord-bot slack-bot matrix-bot
# Then restore, then: docker compose up -d
#
# The data folder belongs to the app's user (uid 10001), so photos are unpacked
# through a container; you only need access to docker. Files already there are
# overwritten, others are left alone.
#
# The separate tatadana stack (stop tatadana and tatadana-telegram-bot first):
#   DB_CONTAINER=tatadana-postgres DATA_PATH=~/apps/tatadana-kinkit/data \
#     scripts/restore.sh <db.dump> <data.tar.gz> --yes
set -euo pipefail

DB_CONTAINER="${DB_CONTAINER:-kinkit-postgres}"
DATA_PATH="${DATA_PATH:-./data}"
DATA_UID="${DATA_UID:-10001}"
HELPER_IMAGE="${HELPER_IMAGE:-postgres:16-alpine}"
db="" data="" yes=""
for a in "$@"; do
  case "$a" in
    --yes) yes=1 ;;
    *.dump) db="$a" ;;
    *.tar.gz) data="$a" ;;
    *) echo "unknown argument: $a" >&2; exit 2 ;;
  esac
done
if [ -z "$db" ] || [ -z "$yes" ]; then
  echo "usage: $0 <db.dump> [data.tar.gz] --yes   (replaces the database in $DB_CONTAINER)" >&2
  exit 2
fi

docker exec -i "$DB_CONTAINER" sh -c \
  'pg_restore -U "${POSTGRES_USER:-kinkit}" -d "${POSTGRES_DB:-kinkit}" --clean --if-exists --no-owner --single-transaction --exit-on-error' <"$db"
if [ -n "$data" ]; then
  mkdir -p "$DATA_PATH"
  docker run --rm -i --network none --entrypoint sh -v "$(cd "$DATA_PATH" && pwd):/restore" "$HELPER_IMAGE" \
    -c "tar -C /restore -xzf - && chown -R $DATA_UID:$DATA_UID /restore" <"$data"
fi
echo "restored"
