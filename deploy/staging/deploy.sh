#!/usr/bin/env sh
# Build and (re)deploy staging from the current checkout, then smoke test.
#   ./deploy.sh            deploy HEAD (images tagged with the commit)
#   ./deploy.sh <release>  roll back to images built earlier, e.g. ./deploy.sh 1a2b3c4
# Migrations are additive and run when the API starts. Take a backup first
# (./backup-now.sh) when a release contains a new migration.
set -eu
cd "$(dirname "$0")"
[ -f .env ] || { echo "missing .env: run ./init-env.sh <domain> first" >&2; exit 1; }
. ./.env

if [ $# -ge 1 ]; then
  RELEASE="$1"
  docker image inspect "ablearning-api:$RELEASE" >/dev/null && docker image inspect "ablearning-web:$RELEASE" >/dev/null
  export RELEASE
  docker compose up -d --no-build
else
  RELEASE="$(git rev-parse --short HEAD)"
  export RELEASE
  docker compose build
  docker compose up -d
fi
echo "$RELEASE" >> releases.log

echo "waiting for the API..."
i=0
until docker compose exec -T api wget -qO- http://127.0.0.1:8080/api/v1/health 2>/dev/null | grep -q ok; do
  i=$((i + 1)); [ "$i" -lt 60 ] || { docker compose logs --tail 80 api; exit 1; }
  sleep 2
done

BASE="https://$STAGING_DOMAIN"
# localhost (a local rehearsal) uses Caddy's internal CA, which curl doesn't trust.
K=""; [ "$STAGING_DOMAIN" = "localhost" ] && K="-k"
curl -fsS $K "$BASE/api/v1/health" | grep -q '"status":"ok"'
curl -fsS $K "$BASE/api/v1/courses" >/dev/null
curl -fsS $K "$BASE/" | grep -qi '<html'
echo "staging $RELEASE is up: $BASE"
