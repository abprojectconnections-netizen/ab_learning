# Load tests (local only)

k6 script for the Go API's main paths, run against a throwaway MySQL database
with synthetic volume. It never targets staging or production, and payments use
the local sandbox gateway only.

## Run

1. Create an empty database whose name ends in `_perf`, then start the API on it
   once so it migrates and dev-seeds (`APP_ENV=dev SEED_DEV=true PORT=8081
   DB_DSN=.../ablearning_perf RATE_LIMIT_REQUESTS=10000000`).
2. Add volume (≈50k learners, 5k courses, 75k lessons, 300k enrollments,
   150k paid orders, 100k reviews; ~15 s):
   ```sh
   perf/seed-perf.sh ablearning_perf -uab -p
   ```
3. Run k6 (Docker image, no install needed):
   ```sh
   docker run --rm --network host -v "$PWD/perf:/perf" -e VUS=100 -e DURATION=90s \
     grafana/k6 run /perf/k6-api.js
   ```
   Mix: 60% anonymous catalog browsing, 30% signed-in learners (home, my
   courses, lessons, orders), 10% instructor/admin dashboards, plus 5
   checkouts + sandbox payments per second. Thresholds: error rate < 1%,
   read p95 < 300 ms, write p95 < 800 ms; k6 exits non-zero if one fails.

## Results (2026-12-14, sandbox VM, API and MySQL 8 on the same machine)

| Run | VUs | req/s | read p95 | write p95 | errors |
|---|---|---|---|---|---|
| Before migration 008 | 50 | 297 | 124 ms | 264 ms | 0% |
| After migration 008 + home query fix | 50 | 342 | 17 ms | 43 ms | 0% |
| After, double load | 100 | 681 | 20 ms | 42 ms | 0% |

What changed (migration `008_performance_indexes.sql`, `home.Recommended`):
- `payments.provider_ref` had no index, so payment webhooks and sandbox pay
  ran `SELECT … FOR UPDATE` as a full table scan and locked every payment
  row. Sandbox pay p95 dropped from 322 ms to 15 ms at 50 VUs.
- Catalog list/search/category: indexes in sort order; `GET /courses` p95
  135 ms → 16 ms.
- Home recommendations: index on rating plus STRAIGHT_JOIN; the query went
  from 9.8 ms (sorting every published course) to 0.2 ms.

Known limit: `GET /admin/dashboard` sums all payments and orders on each
request (covering indexes, ~100 ms p50 at 100 VUs with 150k orders). It grows
with the order count; cache it for a short time if it becomes a problem.
