#!/usr/bin/env sh
# Loads acceptance-test data (demo catalog + *@ablearning.co accounts, all
# with SEED_PASSWORD from .env) into the STAGING database. Runs once; never
# use it against production (the seed command refuses APP_ENV=production).
set -eu
cd "$(dirname "$0")"
. ./.env
[ -n "${SEED_PASSWORD:-}" ] || { echo "SEED_PASSWORD is empty in .env" >&2; exit 1; }
docker compose exec -T -e ALLOW_STAGING_SEED=yes -e SEED_PASSWORD="$SEED_PASSWORD" \
  -e DEMO_SEED_FILE=/app/db/seed/demo_data.sql -e MAIN_SEED_FILE=/app/db/seed/main_accounts_data.sql \
  -w /app api ab-seed
