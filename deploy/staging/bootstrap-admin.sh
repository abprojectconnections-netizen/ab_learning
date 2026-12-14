#!/usr/bin/env sh
# Creates the FIRST super admin of a fresh staging or production database.
# Refuses if one already exists. Prompts for the password so it is not kept
# in shell history or .env.
#   ./bootstrap-admin.sh owner@example.com
set -eu
cd "$(dirname "$0")"
email="${1:?usage: ./bootstrap-admin.sh <email>}"
printf 'Password for %s (12+ characters): ' "$email"
stty -echo 2>/dev/null || true
read -r password
stty echo 2>/dev/null || true
printf '\n'
docker compose exec -T -e ADMIN_EMAIL="$email" -e ADMIN_PASSWORD="$password" api ab-bootstrap-admin
