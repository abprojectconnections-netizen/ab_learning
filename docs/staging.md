# Staging runbook

Staging is a production-like copy of AB Learning for acceptance testing. It
has its **own database and secrets** and **never processes real payments**:
the API refuses to start unless `PAYMENT_MODE=sandbox`, and Stripe keys must
be TEST keys (`sk_test_`). Everything lives in `deploy/staging/`.

```
Internet ──443──> Caddy (web)  ──/api/*, /uploads/*──> api (Go) ──> mysql
                   │                                     │
                   └── Flutter web app (/srv)            └── uploads volume
backup: daily mysqldump + uploads archive -> backups volume (14 days)
```

## 1. What you need (one time)

| Item | Notes |
|---|---|
| A Linux VM | 2 vCPU / 4 GB RAM / 40 GB disk is enough. Ubuntu 24.04 tested with Docker 29. |
| Docker Engine + compose plugin | `curl -fsSL https://get.docker.com \| sh` |
| A DNS name | e.g. `staging.ablearning.example` -> A record to the VM's public IP |
| Firewall | open 80 and 443 only (Caddy needs 80 for the certificate challenge) |
| git access | clone `abprojectconnections-netizen/ab_learning` on the VM |

The Flutter web app is built inside Docker, so the VM does not need Flutter.

## 2. First deploy

```sh
git clone https://github.com/abprojectconnections-netizen/ab_learning.git
cd ab_learning/deploy/staging
./init-env.sh staging.ablearning.example   # writes .env with random secrets (chmod 600)
./deploy.sh                                # builds, starts, waits for health, smoke tests over HTTPS
./seed.sh                                  # optional: acceptance-test accounts + demo catalog
```

`seed.sh` creates `learner@`, `instructor@`, `corpadmin@`, `corpmanager@`,
`employer@`, `admin@` and `superadmin@ablearning.co`, all with the
`SEED_PASSWORD` from `.env` (never the dev password). Run it right after the
first deploy: the accounts are only created while the users table is empty.
Production refuses this command.

Optional in `.env`:
- `PAYMENT_PROVIDER=stripe` + `STRIPE_SECRET_KEY=sk_test_...` to test Stripe's
  hosted checkout (then set the Stripe webhook to `https://<domain>/api/v1/webhooks/payments`
  and put its `whsec_` secret in `PAYMENT_WEBHOOK_SECRET`).
- `SANDBOX_PAY_ENABLED=true` (default) shows "payment succeeded/failed (Sandbox)"
  buttons on the order page so testers can finish checkouts without a provider.
- `FIREBASE_PROJECT_ID` to test Firebase sign-in.

## 3. Updating and rolling back

```sh
git pull && ./deploy.sh        # images are tagged with the commit (see releases.log)
./deploy.sh 1a2b3c4            # roll back to an earlier release's images
```

Migrations run when the API starts and are additive (no drops), so an older
API keeps working on a newer schema. Take a backup before deploying a release
with a new file in `backend/db/migrations/`.

## 4. Backups and restore

- The `backup` container dumps MySQL and archives the uploads every 24 hours
  into the `backups` volume and deletes files older than `BACKUP_KEEP_DAYS`.
  A dump with no tables is rejected, so a bad backup never replaces good ones.
- `./backup-now.sh` runs one immediately and lists what is kept.
- Copy backups off the VM regularly, e.g.
  `docker compose cp backup:/backups ./offsite-$(date +%F)`.
- `./restore.sh db_ablearning_<stamp>.sql.gz` replaces the staging database
  (asks you to type `restore`, stops the API while it runs).

## 5. Monitoring

- Health: `https://<domain>/api/v1/health` returns `{"status":"ok"}` when the API
  can reach MySQL. Point an uptime monitor (e.g. UptimeRobot) at it.
- Logs: `docker compose logs -f api` (one line per request) and `web` (JSON access log).
- Containers restart automatically (`restart: unless-stopped`); `docker compose ps`
  shows health.

## 6. Acceptance checklist (sign-off before production)

Run on a phone and a desktop browser against the staging URL.

- [ ] Every role signs in; wrong password and suspended accounts are refused.
- [ ] Learner: browse, search, buy a course (sandbox), learn, quiz, certificate, review.
- [ ] Instructor: create course, upload video, curriculum, quiz, submit; revenue and payout request.
- [ ] Admin: approve course and instructor, users, payments + refund, reviews, categories, payouts, audit log.
- [ ] Super admin: change a role's permissions (and see it take effect), edit a setting.
- [ ] Corporate admin/manager and employer flows.
- [ ] Password reset, logout everywhere.
- [ ] Backup taken, restored into a scratch database, data present.
- [ ] Rollback to the previous release works.
- [ ] No errors in `docker compose logs api` during the run.

Password-reset e-mails are sent when `SMTP_HOST` is set in `.env` (any SMTP
provider; the link points to `https://$STAGING_DOMAIN`). Without it, testers
cannot reset passwords. Known gap: uploads are stored on the VM disk (backed
up), not object storage.

## 7. Production

Production uses the same stack with its own `.env` (`APP_ENV=production`, `SANDBOX_PAY_ENABLED=false`;
the API refuses seed data and sandbox pay there). It is **not** deployed, and live payments are
**not** enabled, until explicitly approved. See [production.md](production.md).
