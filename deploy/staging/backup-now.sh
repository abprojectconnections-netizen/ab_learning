#!/usr/bin/env sh
# Runs one backup immediately and lists the backups kept on the VM.
set -eu
cd "$(dirname "$0")"
docker compose exec -T backup sh /usr/local/bin/backup.sh
docker compose exec -T backup ls -lh /backups
