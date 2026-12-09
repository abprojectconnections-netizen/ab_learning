#!/usr/bin/env sh
# Creates deploy/staging/.env with random secrets. Refuses to overwrite.
set -eu
cd "$(dirname "$0")"
[ ! -e .env ] || { echo ".env already exists; edit it instead" >&2; exit 1; }
domain="${1:-}"
[ -n "$domain" ] || { echo "usage: ./init-env.sh staging.your-domain.com" >&2; exit 1; }
rnd() { openssl rand -hex "$1"; }
sed -e "s|^STAGING_DOMAIN=.*|STAGING_DOMAIN=$domain|" \
    -e "s|^MYSQL_PASSWORD=.*|MYSQL_PASSWORD=$(rnd 24)|" \
    -e "s|^MYSQL_ROOT_PASSWORD=.*|MYSQL_ROOT_PASSWORD=$(rnd 24)|" \
    -e "s|^JWT_SECRET=.*|JWT_SECRET=$(rnd 32)|" \
    -e "s|^PAYMENT_WEBHOOK_SECRET=.*|PAYMENT_WEBHOOK_SECRET=$(rnd 32)|" \
    -e "s|^SEED_PASSWORD=.*|SEED_PASSWORD=$(rnd 9)|" \
    .env.example > .env
chmod 600 .env
echo "created deploy/staging/.env for https://$domain (SEED_PASSWORD is in the file)"
