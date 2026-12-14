#!/usr/bin/env bash
# Fills a THROWAWAY database with synthetic volume for load tests.
# Usage: perf/seed-perf.sh <database> [mysql options...]
#   e.g. perf/seed-perf.sh ablearning_perf -uab -p
# The database must already be migrated and dev-seeded (start the API once
# with APP_ENV=dev SEED_DEV=true pointing at it). Refuses any database whose
# name does not end in _perf, so it cannot touch dev, staging or production data.
set -euo pipefail
db="${1:-}"; shift || true
if [[ ! "$db" =~ _perf$ ]]; then
  echo "refusing: database name must end in _perf (got '${db}')" >&2
  exit 1
fi
mysql "$@" "$db" < "$(dirname "$0")/scale.sql"
