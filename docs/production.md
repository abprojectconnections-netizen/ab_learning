# Production readiness

Status: **not deployed.** Production deploy and live payments both need AB's
explicit approval, given after staging sign-off. This page lists what is ready,
what blocks go-live, and the go-live steps. Nothing here has been run against
production.

## 1. What is ready

| Area | State | Where |
|---|---|---|
| Stack | Same Docker stack as staging (MySQL 8, API, Caddy HTTPS, nightly backups) | `deploy/staging/`, [staging.md](staging.md) |
| Config guard | With `APP_ENV=production` the API refuses to start on: a short `JWT_SECRET` or webhook secret, missing `DB_DSN`, `SEED_DEV=true`, `SANDBOX_PAY_ENABLED=true`, a Firebase auth emulator, a CORS origin that is not an explicit `https://` origin, or missing/unencrypted SMTP settings | `backend/internal/config` |
| Payments | Test mode only: `PAYMENT_MODE` must be `sandbox`, and Stripe keys must be `sk_test_`/`rk_test_`. Live keys are refused in code | `config.Validate` |
| Seed | `cmd/seed` refuses production. The first super admin comes from `bootstrap-admin.sh`, which refuses once any super admin exists | `backend/cmd/seed`, `backend/cmd/bootstrap-admin` |
| Migrations | Versioned, applied at API start, tested on MySQL 8 in CI | `backend/db/migrations` |
| Abuse limits | Per client IP (real IP behind the proxy via `TRUSTED_PROXIES`): 120 requests/min overall; 20 failed logins per 15 min; 10 failed logins per account per 15 min; 10 sign-ups per hour; 5 reset requests per 15 min and 3 reset emails per address per hour; 10 bad reset links per 15 min. Over the limit: HTTP 429 with `Retry-After` | `backend/internal/auth/throttle.go`, `internal/clientip` |
| E-mail | Password reset sends a one-hour, single-use link over SMTP (STARTTLS or TLS required in production). Local inbox: Mailpit (`docker compose --profile mail up -d mailpit`) | `backend/internal/mailer` |
| Health | `GET /api/v1/health` returns 200 only when MySQL answers | `cmd/api/main.go` |
| Backups | Nightly dump + uploads, `backup-now.sh`, `restore.sh` | `deploy/staging/` |
| Rollback | `./deploy.sh <previous release tag>` | [staging.md](staging.md) §3 |
| Tests | Go coverage gate 80%, Flutter tests, OpenAPI drift test, govulncheck/gosec/npm audit, browser E2E walk (`e2e/`), k6 load test (`perf/`) | CI, repo |
| Load | 100 concurrent users locally: 681 req/s, read p95 20 ms, 0% errors | [perf/README.md](../perf/README.md) |

## 2. Blocking before go-live

1. **Staging sign-off.** Deploy staging (needs a Linux VM + DNS name) and pass
   the acceptance checklist in [staging.md](staging.md) §6.
2. **Live payments decision.** The code refuses live Stripe keys. Going live
   needs a reviewed change to allow `sk_live_` keys only when
   `APP_ENV=production`, plus a live webhook secret. This is a separate PR, made
   only after AB approves it in writing.
3. **Mail provider account.** Password-reset e-mail is built (SMTP, any
   provider) and the API refuses to start in production without `SMTP_HOST`,
   `SMTP_FROM` and an `https://` `APP_PUBLIC_URL`. AB still has to pick a
   provider (e.g. Amazon SES, SendGrid, Mailgun), verify the sending domain
   (SPF/DKIM) and put its SMTP credentials in the server `.env`.
4. **Domain, TLS and secrets.** Generate production secrets with
   `init-env.sh` on the server. Never reuse staging secrets. Keep `.env` out
   of git.

## 3. Known limits (acceptable for launch, revisit with growth)

- Rate limiting and the login/reset-email limits are per API process (in
  memory). That is fine for one API container, but more instances need a
  shared store (e.g. Redis), and a restart clears the counters.
- An account is locked for 15 minutes after 10 wrong passwords, from any
  address. Someone who knows a user's email can keep that user locked out;
  the user can still reset the password by email.
- Uploads live on the server disk (backed up), not object storage.
- `GET /admin/dashboard` sums all orders per request (~100 ms with 150k orders).
- The Flutter app can still use Firebase as a fallback backend. Decide whether
  to remove it once the Go API is accepted.

## 4. Go-live steps (after approval)

On a fresh VM, in `deploy/staging/` (the same files):

1. `./init-env.sh <domain>`, then set in `.env`:
   - `APP_ENV=production`
   - `SANDBOX_PAY_ENABLED=false`
   - `STAGING_DOMAIN=<production domain>`
   - payment settings agreed in §2.2
   - `CORS_ALLOW_ORIGIN` only if the web app is served from another origin
2. `./deploy.sh`. It builds, migrates, starts and smoke tests. Then create the
   first super admin with `./bootstrap-admin.sh <owner e-mail>`. It prompts for
   the password and refuses once any super admin exists. Do not load demo data;
   `ab-seed` refuses production.
3. Check:
   - `/api/v1/health` returns 200
   - sign in as super admin
   - `docker compose logs api` shows no errors
   - `backup-now.sh` produces a dump, and `restore.sh` restores it into a scratch database
4. Point the uptime monitor at `/api/v1/health` and set an alert e-mail.
5. Keep the previous release tag noted for `./deploy.sh <tag>` rollback.

## 5. Checklist (project standard §12)

- [ ] Staging acceptance passed and signed off
- [ ] Production `.env` reviewed: secrets generated on the server, `APP_ENV=production`
- [ ] Migrations verified on a copy of production-like data
- [ ] Production credentials stored outside git, with access limited to operators
- [ ] Backup taken and restore verified on the production VM
- [ ] Security config verified: HTTPS only, CORS origins, no seed/sandbox flags (the API refuses them anyway)
- [ ] Payment gateway configuration approved; live mode enabled only by explicit approval
- [ ] Rollback rehearsed with the previous release tag
- [ ] Health monitor and alerts active
