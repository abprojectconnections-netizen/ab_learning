# AB Learning API

Go API backed by MySQL for the AB Learning Flutter application. It provides
JWT authentication, role protected dashboards, course management and the
Instructor, Corporate, Employer, and Administration MVP workflows.

## Run locally

```bash
make up          # creates .env with random secrets, starts MySQL + API (MinIO: --profile minio)
make smoke       # health, login, /me, public catalog against the running API
```

Configuration lives in `.env` (git-ignored). Templates for every environment
are in `env/` (`local`, `test`, `staging`, `production`). Docker Compose refuses
to start when a required value is missing, so no secret is hardcoded.

The schema is created only by the versioned migrations in `db/migrations`
(applied by the API at startup). `SEED_DEV=true` (local/test only) adds demo
accounts; they all use the password `Password123!`:

| Role | Email |
|---|---|
| Learner | `learner@ablearning.co` |
| Instructor | `instructor@ablearning.co` |
| Corporate Admin | `corpadmin@ablearning.co` |
| Corporate Manager | `corpmanager@ablearning.co` |
| Employer | `employer@ablearning.co` |
| Administration | `admin@ablearning.co` |
| Super Admin | `superadmin@ablearning.co` |

These accounts are for local development only. The API refuses `SEED_DEV` in
staging and production.

## API reference

`api/openapi.yaml` (OpenAPI 3.0) documents every route: request bodies,
query parameters, status codes, and for protected routes the allowed roles
(`x-roles`) and the permission they need (`x-permission`). Open it in any
OpenAPI viewer (e.g. the Swagger Editor or the VS Code OpenAPI extension).

`go test ./api` fails when a route is added or removed without updating the
spec, or when the spec names a permission no route checks; CI also validates
the file with `openapi-spec-validator`.

## Local-only helpers (APP_ENV dev/test)

- `POST /api/v1/sandbox/orders/{id}/pay` `{"result":"success"|"failed"}`:
  finishes the caller's pending checkout through the same code path as a
  signed `payment.succeeded`/`payment.failed` webhook (order, payment,
  enrollment, `payment_events`). Only with `PAYMENT_PROVIDER=sandbox` and
  APP_ENV dev/test; the app shows the buttons on the order status page.
- `GET|POST /api/v1/me/instructor-application` `{"experience":"..."}`: a
  learner applies (20-2000 characters, once); approving it in the admin
  dashboard grants the INSTRUCTOR role (sign in again to pick it up).

## Admin catalog management

- `GET|POST /api/v1/admin/categories`, `PUT|DELETE /api/v1/admin/categories/{id}`
  (ADMIN/SUPER_ADMIN): `{"name_th","name_en","slug"}`; an empty slug is
  derived from `name_en`. Deleting is refused (409) while courses use the
  category; every change is audited.
- `GET /api/v1/admin/reviews?q=&max_rating=` lists the newest reviews for
  moderation; `DELETE /api/v1/admin/reviews/{id}` removes one and recomputes
  the course rating.
- `PUT /api/v1/employer/jobs/{id}` also accepts `{"title","location","description"}`
  and `PUT /api/v1/corporate/learning-paths/{id}` also accepts
  `{"name","goal","deadline","course_ids"}`; sending only `status` works as before.

## Roles, permissions and settings

Routes check the caller's role **and** a permission from `role_permissions`
(`middleware.Guard.RequirePermission`), so the super admin can revoke an
action per role and it takes effect on the next request. SUPER_ADMIN always
passes the permission check.

| Permission | Routes |
|---|---|
| `course.create` / `course.submit` | instructor course, curriculum, quiz and upload writes / submit for review |
| `payout.read` | instructor revenue, sales, payout requests |
| `org.manage` | corporate employee and learning-path writes |
| `job.manage` | employer dashboard, jobs, applications |
| `instructor.approve`, `course.approve`, `user.read`, `user.manage` | admin approvals and users |
| `payment.read`, `payment.refund`, `payout.manage`, `category.manage`, `review.moderate`, `audit.read` | admin tabs |
| `settings.manage`, `role.manage` | the two endpoints below (SUPER_ADMIN by default) |

- `GET /api/v1/admin/roles` lists roles, their permissions and user counts;
  `PUT /api/v1/admin/roles/{code}/permissions` `{"permissions":[...]}`
  replaces a role's permissions and audits what was added/removed. The
  SUPER_ADMIN role cannot be edited (409) and `role.manage` cannot be granted
  (422), so nobody can escalate their own access.
- `GET /api/v1/admin/settings` lists `app_settings` with where each value comes
  from (`managed_by`: editable, `locked`, `env:NAME` or `code`).
  `PUT /api/v1/admin/settings/{key}` `{"value": <number>}` changes only the
  keys the API reads at runtime (`platform.fee_percent` 0-90,
  `payouts.min_amount`); `payments.mode` and `payments.currency` are locked.
- `GET /api/v1/me/permissions` returns the caller's role and permission codes.

## Sign in with Firebase (optional)

With `FIREBASE_PROJECT_ID` set, the app can sign in with Firebase
Authentication and exchange the Firebase ID token for an API session:

```
POST /api/v1/auth/firebase   {"id_token": "<Firebase ID token>", "first_name": "...", "last_name": "..."}
→ 200 {access_token, refresh_token, user}   (same as /auth/login)
```

- The token is verified against Google's certificates (RS256, `aud`/`iss` =
  the project, `exp`/`iat`/`auth_time`).
- Roles always come from MySQL. A Firebase user already linked
  (`users.firebase_uid`) signs in; otherwise an account with the same email is
  linked **only if Firebase reports the email as verified** (else 403); otherwise
  a new LEARNER account is created.
- 401 invalid token, 403 unverified email / suspended, 409 account linked to a
  different Firebase user, 503 `FIREBASE_PROJECT_ID` not set.
- `FIREBASE_AUTH_EMULATOR_HOST` accepts unsigned Auth Emulator tokens; it is
  refused in staging and production.
- Someone who deleted and re-created their Firebase account gets 409. An admin
  clears the old link with `POST /api/v1/admin/users/{id}/firebase-unlink`
  `{"reason": "..."}` (button on the admin users list; audited with the old
  Firebase UID); the next verified sign-in links the new Firebase user.

Locally on Windows: `powershell -ExecutionPolicy Bypass -File scripts/dev-mysql.ps1`
(add `-SeedFirebaseAccounts -ServiceAccountKey <key>` once to create the
`*@ablearning.co` users in Firebase).

## Connect Flutter

By default, Flutter uses the real API at `http://localhost:8080/api/v1`.
Override it for a device or deployed backend with:

```bash
flutter run --dart-define=API_BASE_URL=https://api.example.com/api/v1
```

Mock mode is opt-in with `--dart-define=USE_MOCK_API=true`.

## Validation

```bash
go test ./...
go vet ./...
```

Role access is checked by the API middleware and domain handlers. The API
does not treat hidden Flutter navigation as an authorization boundary.

## Payments (test mode only)

Payments never move real money. `PAYMENT_MODE` must be `sandbox` in every
environment, and the API refuses to start otherwise.

| `PAYMENT_PROVIDER` | What it does |
|---|---|
| `sandbox` (default) | Built-in simulator. Drive it with signed test webhooks (`scripts/payment-flow.sh`). |
| `stripe` | Stripe **test mode**. `STRIPE_SECRET_KEY` must start with `sk_test_` or `rk_test_`; live keys are refused. |

Stripe test mode locally:

1. In the Stripe Dashboard (test mode) copy the test secret key into `.env` as `STRIPE_SECRET_KEY`, and set `PAYMENT_PROVIDER=stripe`.
2. Run `stripe listen --forward-to localhost:8080/api/v1/webhooks/payments` and put the printed `whsec_...` into `PAYMENT_WEBHOOK_SECRET`.
3. `POST /api/v1/checkout` with `return_url` (e.g. `https://app.example/#/orders/{order_id}`) returns `checkout_url`, a hosted Stripe Checkout page; without it, it returns a PaymentIntent `client_secret`. `return_url` must use an origin from `CHECKOUT_RETURN_ORIGINS` (default `CORS_ALLOW_ORIGIN`). `payment_intent.succeeded` enrolls the learner.
4. Test with Stripe test cards (e.g. `4242 4242 4242 4242`) or `stripe trigger payment_intent.succeeded`.

With `PAYMENT_PROVIDER=stripe`, `POST /api/v1/admin/payments/{id}/refund` refunds through Stripe (test mode) first and records the refund only if Stripe accepted it; a failure returns 502 and records nothing. With the sandbox provider, refunds are recorded in the database only.
