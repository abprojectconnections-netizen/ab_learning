#!/usr/bin/env sh
# Restores a staging database backup made by backup.sh:
#   ./restore.sh db_ablearning_20261209_010000.sql.gz
# This REPLACES the current staging data. The API is stopped during restore.
set -eu
cd "$(dirname "$0")"
file="${1:?usage: ./restore.sh <db_*.sql.gz in the backups volume>}"
printf 'Replace ALL staging data with %s? Type "restore": ' "$file"
read -r answer
[ "$answer" = "restore" ] || { echo "cancelled"; exit 1; }
docker compose exec -T backup sh -c "gzip -t /backups/$file"
docker compose stop api
docker compose exec -T backup sh -c "gzip -dc /backups/$file | mysql -h mysql -uroot \"\$MYSQL_DATABASE\""
docker compose start api
echo "restored $file"
